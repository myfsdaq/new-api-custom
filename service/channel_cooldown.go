package service

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
)

type ChannelCooldownSnapshot struct {
	ChannelID           int    `json:"channel_id"`
	ChannelName         string `json:"channel_name"`
	StatusCode          int    `json:"status_code"`
	Reason              string `json:"reason"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	TripCount           int    `json:"trip_count"`
	TrippedAt           int64  `json:"tripped_at"`
	CooldownUntil       int64  `json:"cooldown_until"`
	RemainingSeconds    int64  `json:"remaining_seconds"`
}

type channelCooldownEntry struct {
	channelID           int
	channelName         string
	statusCode          int
	reason              string
	failureTimes        []int64
	consecutiveFailures int
	tripCount           int
	trippedAt           int64
	cooldownUntil       int64
}

type channelCooldownManager struct {
	mu      sync.Mutex
	nowFn   func() time.Time
	entries map[int]*channelCooldownEntry
}

var (
	defaultChannelCooldown = newChannelCooldownManager()
	retryAfterSecondsRe    = regexp.MustCompile(`(?i)(?:retry[-_ ]after|try again in|wait)\s*[:=]?\s*(\d+)\s*(?:s|sec|seconds)?`)
)

func init() {
	model.RegisterChannelCooldownChecker(func(channelID int) (bool, int64) {
		return defaultChannelCooldown.checkCooldown(channelID)
	})
}

func newChannelCooldownManager() *channelCooldownManager {
	return &channelCooldownManager{
		nowFn:   time.Now,
		entries: make(map[int]*channelCooldownEntry),
	}
}

func (m *channelCooldownManager) nowUnix() int64 {
	if m.nowFn != nil {
		return m.nowFn().Unix()
	}
	return time.Now().Unix()
}

// ShouldPreventPermanentDisableOn429 reports whether HTTP 429 should be handled
// by temporary cooldown + auto-recovery instead of permanently disabling the channel.
func ShouldPreventPermanentDisableOn429(statusCode int) bool {
	if statusCode != http.StatusTooManyRequests {
		return false
	}
	cfg := gateway_policy_setting.GetConfig().ChannelCooldown
	return cfg.Enabled && cfg.PreventPermanentDisableOn429
}

// RecordChannelFailure updates circuit-breaker failure counters and activates
// exponential-backoff temporary cooldown when thresholds are reached.
func RecordChannelFailure(channelID int, channelName string, statusCode int, reason string) bool {
	return defaultChannelCooldown.recordFailure(channelID, channelName, statusCode, reason)
}

// RecordChannelSuccess marks a channel healthy, closing any half-open/active cooldown.
func RecordChannelSuccess(channelID int) {
	defaultChannelCooldown.recordSuccess(channelID)
}

// ListActiveChannelCooldowns returns all currently cooling-down channels.
func ListActiveChannelCooldowns() []ChannelCooldownSnapshot {
	return defaultChannelCooldown.listActive()
}

// ResetChannelCooldown clears cooldown for channelID (or all channels when channelID <= 0).
func ResetChannelCooldown(channelID int) int {
	return defaultChannelCooldown.reset(channelID)
}

func (m *channelCooldownManager) recordFailure(channelID int, channelName string, statusCode int, reason string) bool {
	if channelID <= 0 {
		return false
	}
	cfg := gateway_policy_setting.GetConfig().ChannelCooldown
	if !cfg.Enabled || !gateway_policy_setting.IsCooldownStatusCode(statusCode) {
		return false
	}

	now := m.nowUnix()
	cutoff := now - int64(cfg.FailureWindowSeconds)

	m.mu.Lock()
	defer m.mu.Unlock()

	entry := m.entries[channelID]
	if entry == nil {
		entry = &channelCooldownEntry{channelID: channelID}
		m.entries[channelID] = entry
	}
	if channelName != "" {
		entry.channelName = channelName
	}
	entry.statusCode = statusCode
	entry.reason = truncateRiskText(reason, 180)
	entry.failureTimes = append(pruneInt64Slice(entry.failureTimes, cutoff), now)
	entry.consecutiveFailures++

	shouldTrip := len(entry.failureTimes) >= cfg.FailureThreshold
	if statusCode == http.StatusTooManyRequests && cfg.ImmediateOn429 {
		shouldTrip = true
	}
	if !shouldTrip {
		return false
	}

	entry.tripCount++
	entry.trippedAt = now
	cooldownSec := computeBackoffSeconds(cfg.BaseCooldownSeconds, cfg.MaxCooldownSeconds, entry.tripCount, reason)
	entry.cooldownUntil = now + int64(cooldownSec)
	entry.failureTimes = entry.failureTimes[:0]

	common.SysLog(common.LogText(
		"channel #%d (%s) entered temporary cooldown for %ds after HTTP %d (trip #%d)",
		channelID,
		entry.channelName,
		cooldownSec,
		statusCode,
		entry.tripCount,
	))
	return true
}

func (m *channelCooldownManager) recordSuccess(channelID int) {
	if channelID <= 0 {
		return
	}
	m.mu.Lock()
	entry, ok := m.entries[channelID]
	if ok {
		wasTripped := entry.tripCount > 0
		name := entry.channelName
		delete(m.entries, channelID)
		m.mu.Unlock()
		if wasTripped {
			common.SysLog(common.LogText("channel #%d (%s) auto-recovered after cooldown probe succeeded", channelID, name))
		}
		return
	}
	m.mu.Unlock()
}

func (m *channelCooldownManager) checkCooldown(channelID int) (bool, int64) {
	if channelID <= 0 {
		return false, 0
	}
	cfg := gateway_policy_setting.GetConfig().ChannelCooldown
	if !cfg.Enabled {
		return false, 0
	}
	now := m.nowUnix()

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[channelID]
	if !ok || entry.cooldownUntil == 0 {
		return false, 0
	}
	if now >= entry.cooldownUntil {
		// Half-open state: allow probe traffic through; success will reset tripCount,
		// while another failure escalates exponential backoff.
		return false, 0
	}
	return true, entry.cooldownUntil
}

func (m *channelCooldownManager) listActive() []ChannelCooldownSnapshot {
	now := m.nowUnix()
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]ChannelCooldownSnapshot, 0)
	for _, entry := range m.entries {
		if entry.cooldownUntil <= now {
			continue
		}
		out = append(out, ChannelCooldownSnapshot{
			ChannelID:           entry.channelID,
			ChannelName:         entry.channelName,
			StatusCode:          entry.statusCode,
			Reason:              entry.reason,
			ConsecutiveFailures: entry.consecutiveFailures,
			TripCount:           entry.tripCount,
			TrippedAt:           entry.trippedAt,
			CooldownUntil:       entry.cooldownUntil,
			RemainingSeconds:    entry.cooldownUntil - now,
		})
	}
	slices.SortFunc(out, func(a, b ChannelCooldownSnapshot) int {
		if a.RemainingSeconds != b.RemainingSeconds {
			if a.RemainingSeconds > b.RemainingSeconds {
				return -1
			}
			return 1
		}
		return a.ChannelID - b.ChannelID
	})
	return out
}

func (m *channelCooldownManager) reset(channelID int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if channelID <= 0 {
		count := len(m.entries)
		clear(m.entries)
		return count
	}
	if _, ok := m.entries[channelID]; ok {
		delete(m.entries, channelID)
		return 1
	}
	return 0
}

func computeBackoffSeconds(base int, maxSec int, tripCount int, reason string) int {
	if base < 1 {
		base = 30
	}
	if maxSec < base {
		maxSec = base
	}
	shift := max(0, min(tripCount-1, 10))
	delay := base * (1 << shift)
	if parsed := parseRetryAfterSeconds(reason); parsed > delay {
		delay = parsed
	}
	if delay > maxSec {
		delay = maxSec
	}
	return delay
}

func parseRetryAfterSeconds(reason string) int {
	if reason == "" {
		return 0
	}
	match := retryAfterSecondsRe.FindStringSubmatch(reason)
	if len(match) < 2 {
		return 0
	}
	n, err := strconv.Atoi(match[1])
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
