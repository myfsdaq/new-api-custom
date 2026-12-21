package service

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
)

const (
	tokenConcurrencyKeyTTL     = time.Hour
	rollingShortBucketSeconds  = 300   // 5-minute buckets for rolling short window (up to 24h)
	rollingWeeklyBucketSeconds = 3600  // 1-hour buckets for rolling 7-day window
	rollingMonthlyBucketSec    = 86400 // 1-day buckets for rolling 30-day window
)

type GatewayLimitRejection struct {
	Code       string
	MessageKey string
	Params     map[string]any
}

type GatewayLimitsRuntimeStats struct {
	TrackedRollingUsers int `json:"tracked_rolling_users"`
	TrackedTokens       int `json:"tracked_tokens"`
	ActiveTokenInFlight int `json:"active_token_in_flight"`
}

type rollingUserBuckets struct {
	hydrated      bool
	shortBuckets  map[int64]int64 // bucket(ts/300) -> quota
	weeklyBuckets map[int64]int64 // bucket(ts/3600) -> quota
	monthBuckets  map[int64]int64 // bucket(ts/86400) -> quota
	baseShort     int64           // cold-start hydrated baseline from historical logs
	baseWeekly    int64
	baseMonthly   int64
	hydratedAt    int64
	lastSeen      int64
}

type tokenTokenSample struct {
	ts     int64
	tokens int64
}

type tokenLimitState struct {
	rpmTimes   []int64
	tpmSamples []tokenTokenSample
	dailyDate  string
	dailyQuota int64
	lastSeen   int64
}

type gatewayLimitsManager struct {
	mu            sync.Mutex
	nowFn         func() time.Time
	rollingUsers  map[int]*rollingUserBuckets
	tokens        map[int]*tokenLimitState
	tokenInFlight map[int]int
	lastCleanupAt int64
}

var defaultGatewayLimits = newGatewayLimitsManager()

func newGatewayLimitsManager() *gatewayLimitsManager {
	return &gatewayLimitsManager{
		nowFn:         time.Now,
		rollingUsers:  make(map[int]*rollingUserBuckets),
		tokens:        make(map[int]*tokenLimitState),
		tokenInFlight: make(map[int]int),
	}
}

func (m *gatewayLimitsManager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func addSaturatedInt64(a, b int64) int64 {
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// CheckRollingQuotaLimit checks whether userID (in group) has exceeded any
// configured rolling 5h/weekly/monthly quota window.
func CheckRollingQuotaLimit(userID int, username string, group string) *GatewayLimitRejection {
	return defaultGatewayLimits.checkRollingQuota(userID, username, group)
}

func (m *gatewayLimitsManager) checkRollingQuota(userID int, username string, group string) *GatewayLimitRejection {
	active, shortHours, limits := gateway_policy_setting.ResolveRollingQuotaLimits(userID, group)
	if !active {
		return nil
	}
	nowTime := m.now()
	now := nowTime.Unix()

	m.mu.Lock()
	m.maybeCleanupLocked(now)
	state := m.rollingUsers[userID]
	needHydrate := (state == nil || !state.hydrated) && model.LOG_DB != nil && username != ""
	if state == nil {
		state = &rollingUserBuckets{
			shortBuckets:  make(map[int64]int64),
			weeklyBuckets: make(map[int64]int64),
			monthBuckets:  make(map[int64]int64),
			lastSeen:      now,
		}
		m.rollingUsers[userID] = state
	}
	state.lastSeen = now
	m.mu.Unlock()

	if needHydrate {
		var baseShort, baseWeekly, baseMonthly int64
		if limits.ShortWindowQuota > 0 {
			if stat, err := model.SumUsedQuota(model.LogTypeConsume, now-int64(shortHours)*3600, now, "", username, "", 0, ""); err == nil {
				baseShort = int64(max(0, stat.Quota))
			}
		}
		if limits.WeeklyQuota > 0 {
			if stat, err := model.SumUsedQuota(model.LogTypeConsume, now-7*86400, now, "", username, "", 0, ""); err == nil {
				baseWeekly = int64(max(0, stat.Quota))
			}
		}
		if limits.MonthlyQuota > 0 {
			if stat, err := model.SumUsedQuota(model.LogTypeConsume, now-30*86400, now, "", username, "", 0, ""); err == nil {
				baseMonthly = int64(max(0, stat.Quota))
			}
		}
		m.mu.Lock()
		if cur := m.rollingUsers[userID]; cur != nil && !cur.hydrated {
			cur.hydrated = true
			cur.hydratedAt = now
			cur.baseShort = baseShort
			cur.baseWeekly = baseWeekly
			cur.baseMonthly = baseMonthly
		}
		m.mu.Unlock()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	state = m.rollingUsers[userID]
	if state == nil {
		return nil
	}

	shortUsed := sumRollingBuckets(state.shortBuckets, now-int64(shortHours)*3600, rollingShortBucketSeconds)
	if state.hydrated && now-state.hydratedAt < int64(shortHours)*3600 {
		shortUsed = addSaturatedInt64(shortUsed, state.baseShort)
	}
	if limits.ShortWindowQuota > 0 && shortUsed >= limits.ShortWindowQuota {
		return &GatewayLimitRejection{
			Code:       "rolling_quota_limit_exceeded",
			MessageKey: i18n.MsgRollingShortQuotaLimitReached,
			Params:     map[string]any{"Hours": shortHours},
		}
	}

	weeklyUsed := sumRollingBuckets(state.weeklyBuckets, now-7*86400, rollingWeeklyBucketSeconds)
	if state.hydrated && now-state.hydratedAt < 7*86400 {
		weeklyUsed = addSaturatedInt64(weeklyUsed, state.baseWeekly)
	}
	if limits.WeeklyQuota > 0 && weeklyUsed >= limits.WeeklyQuota {
		return &GatewayLimitRejection{
			Code:       "rolling_quota_limit_exceeded",
			MessageKey: i18n.MsgRollingWeeklyQuotaLimitReached,
		}
	}

	monthlyUsed := sumRollingBuckets(state.monthBuckets, now-30*86400, rollingMonthlyBucketSec)
	if state.hydrated && now-state.hydratedAt < 30*86400 {
		monthlyUsed = addSaturatedInt64(monthlyUsed, state.baseMonthly)
	}
	if limits.MonthlyQuota > 0 && monthlyUsed >= limits.MonthlyQuota {
		return &GatewayLimitRejection{
			Code:       "rolling_quota_limit_exceeded",
			MessageKey: i18n.MsgRollingMonthlyQuotaLimitReached,
		}
	}

	return nil
}

// AcquireTokenLimits checks per-token daily quota, TPM, RPM, and concurrency.
// When allowed is true and release != nil, the caller MUST invoke release() on completion.
func AcquireTokenLimits(tokenID int) (func(), *GatewayLimitRejection) {
	return defaultGatewayLimits.acquireTokenLimits(tokenID)
}

func (m *gatewayLimitsManager) acquireTokenLimits(tokenID int) (func(), *GatewayLimitRejection) {
	active, rule := gateway_policy_setting.ResolveTokenLimits(tokenID)
	if !active {
		return nil, nil
	}

	nowTime := m.now()
	now := nowTime.Unix()
	today := nowTime.Format("2006-01-02")

	m.mu.Lock()
	m.maybeCleanupLocked(now)
	st := m.getOrCreateTokenLocked(tokenID, today, now)

	// 1. Daily quota check
	if rule.DailyQuota > 0 && st.dailyQuota >= rule.DailyQuota {
		m.mu.Unlock()
		return nil, &GatewayLimitRejection{
			Code:       "token_daily_quota_limit_exceeded",
			MessageKey: i18n.MsgTokenDailyQuotaLimitReached,
		}
	}

	// 2. TPM check (sliding 60s window)
	if rule.TPM > 0 {
		cutoff := now - 60
		st.tpmSamples = pruneTokenSamples(st.tpmSamples, cutoff)
		var usedTokens int64
		for _, s := range st.tpmSamples {
			usedTokens = addSaturatedInt64(usedTokens, s.tokens)
		}
		if usedTokens >= rule.TPM {
			m.mu.Unlock()
			return nil, &GatewayLimitRejection{
				Code:       "token_tpm_limit_exceeded",
				MessageKey: i18n.MsgTokenTPMLimitReached,
				Params:     map[string]any{"Limit": rule.TPM},
			}
		}
	}

	// 3. RPM check (sliding 60s window)
	if rule.RPM > 0 {
		cutoff := now - 60
		st.rpmTimes = pruneInt64Slice(st.rpmTimes, cutoff)
		if len(st.rpmTimes) >= rule.RPM {
			m.mu.Unlock()
			return nil, &GatewayLimitRejection{
				Code:       "token_rpm_limit_exceeded",
				MessageKey: i18n.MsgTokenRPMLimitReached,
				Params:     map[string]any{"Limit": rule.RPM},
			}
		}
	}
	m.mu.Unlock()

	// 4. Concurrency check (acquire before committing RPM timestamp so rejected
	// concurrency attempts do not consume RPM budget)
	var release func()
	if rule.MaxConcurrency > 0 {
		if !m.acquireTokenConcurrency(tokenID, rule.MaxConcurrency) {
			return nil, &GatewayLimitRejection{
				Code:       "token_concurrency_limit_exceeded",
				MessageKey: i18n.MsgTokenConcurrencyLimitReached,
				Params:     map[string]any{"Max": rule.MaxConcurrency},
			}
		}
		release = func() {
			m.releaseTokenConcurrency(tokenID)
		}
	}

	if rule.RPM > 0 {
		m.mu.Lock()
		st = m.getOrCreateTokenLocked(tokenID, today, now)
		st.rpmTimes = append(st.rpmTimes, now)
		m.mu.Unlock()
	}

	return release, nil
}

func (m *gatewayLimitsManager) acquireTokenConcurrency(tokenID int, limit int) bool {
	if common.RedisEnabled && common.RDB != nil {
		key := fmt.Sprintf("tokenConcurrencyLimit:%d", tokenID)
		ctx := context.Background()
		count, err := common.RDB.Incr(ctx, key).Result()
		if err != nil {
			common.SysLog(common.LogText("failed to acquire token concurrency slot for token %d: %v", tokenID, err))
			return true
		}
		if count > int64(limit) {
			m.releaseTokenConcurrency(tokenID)
			return false
		}
		common.RDB.Expire(ctx, key, tokenConcurrencyKeyTTL)
		return true
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tokenInFlight[tokenID] >= limit {
		return false
	}
	m.tokenInFlight[tokenID]++
	return true
}

func (m *gatewayLimitsManager) releaseTokenConcurrency(tokenID int) {
	if common.RedisEnabled && common.RDB != nil {
		key := fmt.Sprintf("tokenConcurrencyLimit:%d", tokenID)
		ctx := context.Background()
		count, err := common.RDB.Decr(ctx, key).Result()
		if err != nil {
			common.SysLog(common.LogText("failed to release token concurrency slot for token %d: %v", tokenID, err))
			return
		}
		if count <= 0 {
			common.RDB.Del(ctx, key)
		}
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tokenInFlight[tokenID] <= 1 {
		delete(m.tokenInFlight, tokenID)
		return
	}
	m.tokenInFlight[tokenID]--
}

func (m *gatewayLimitsManager) observeConsume(obs model.RiskLogObservation) {
	if obs.IsError {
		return
	}
	nowTime := m.now()
	ts := obs.Timestamp
	if ts <= 0 {
		ts = nowTime.Unix()
	}
	today := time.Unix(ts, 0).Format("2006-01-02")
	quota := int64(max(0, obs.Quota))
	tokens := addSaturatedInt64(int64(max(0, obs.PromptTokens)), int64(max(0, obs.CompletionTokens)))

	m.mu.Lock()
	defer m.mu.Unlock()
	m.maybeCleanupLocked(ts)

	if obs.UserId > 0 && quota > 0 {
		u := m.rollingUsers[obs.UserId]
		if u == nil {
			u = &rollingUserBuckets{
				shortBuckets:  make(map[int64]int64),
				weeklyBuckets: make(map[int64]int64),
				monthBuckets:  make(map[int64]int64),
			}
			m.rollingUsers[obs.UserId] = u
		}
		u.lastSeen = ts
		sb := ts / rollingShortBucketSeconds
		wb := ts / rollingWeeklyBucketSeconds
		mb := ts / rollingMonthlyBucketSec
		u.shortBuckets[sb] = addSaturatedInt64(u.shortBuckets[sb], quota)
		u.weeklyBuckets[wb] = addSaturatedInt64(u.weeklyBuckets[wb], quota)
		u.monthBuckets[mb] = addSaturatedInt64(u.monthBuckets[mb], quota)
	}

	if obs.TokenId > 0 && (quota > 0 || tokens > 0) {
		st := m.getOrCreateTokenLocked(obs.TokenId, today, ts)
		if quota > 0 {
			st.dailyQuota = addSaturatedInt64(st.dailyQuota, quota)
		}
		if tokens > 0 {
			st.tpmSamples = append(st.tpmSamples, tokenTokenSample{ts: ts, tokens: tokens})
			if len(st.tpmSamples) > 2000 {
				st.tpmSamples = pruneTokenSamples(st.tpmSamples, ts-60)
			}
		}
	}
}

func (m *gatewayLimitsManager) getOrCreateTokenLocked(tokenID int, today string, now int64) *tokenLimitState {
	st := m.tokens[tokenID]
	if st == nil {
		st = &tokenLimitState{dailyDate: today, lastSeen: now}
		m.tokens[tokenID] = st
		return st
	}
	if st.dailyDate != today {
		st.dailyDate = today
		st.dailyQuota = 0
	}
	st.lastSeen = now
	return st
}

func (m *gatewayLimitsManager) maybeCleanupLocked(now int64) {
	if now-m.lastCleanupAt < 300 {
		return
	}
	m.lastCleanupAt = now
	for uid, u := range m.rollingUsers {
		pruneQuotaBuckets(u.shortBuckets, (now-24*3600)/rollingShortBucketSeconds)
		pruneQuotaBuckets(u.weeklyBuckets, (now-7*86400)/rollingWeeklyBucketSeconds)
		pruneQuotaBuckets(u.monthBuckets, (now-30*86400)/rollingMonthlyBucketSec)
		if now-u.lastSeen > 31*86400 {
			delete(m.rollingUsers, uid)
		}
	}
	for tid, st := range m.tokens {
		st.rpmTimes = pruneInt64Slice(st.rpmTimes, now-60)
		st.tpmSamples = pruneTokenSamples(st.tpmSamples, now-60)
		if now-st.lastSeen > 2*86400 && len(st.rpmTimes) == 0 && len(st.tpmSamples) == 0 {
			delete(m.tokens, tid)
		}
	}
}

func sumRollingBuckets(buckets map[int64]int64, since int64, bucketSeconds int64) int64 {
	minBucket := since / bucketSeconds
	var total int64
	for b, v := range buckets {
		if b >= minBucket {
			total = addSaturatedInt64(total, v)
		}
	}
	return total
}

func pruneQuotaBuckets(buckets map[int64]int64, minBucket int64) {
	for b := range buckets {
		if b < minBucket {
			delete(buckets, b)
		}
	}
}

func pruneTokenSamples(samples []tokenTokenSample, cutoff int64) []tokenTokenSample {
	if len(samples) == 0 {
		return samples
	}
	kept := samples[:0]
	for _, s := range samples {
		if s.ts >= cutoff {
			kept = append(kept, s)
		}
	}
	return kept
}

func GetGatewayLimitsRuntimeStats() GatewayLimitsRuntimeStats {
	defaultGatewayLimits.mu.Lock()
	defer defaultGatewayLimits.mu.Unlock()
	activeInFlight := 0
	for _, n := range defaultGatewayLimits.tokenInFlight {
		activeInFlight += n
	}
	return GatewayLimitsRuntimeStats{
		TrackedRollingUsers: len(defaultGatewayLimits.rollingUsers),
		TrackedTokens:       len(defaultGatewayLimits.tokens),
		ActiveTokenInFlight: activeInFlight,
	}
}
