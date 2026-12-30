package model

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/QuantumNous/new-api/setting/reasoning"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	siteModelTokenLimitsOption         = "SiteModelTokenLimits"
	maxModelTokenLimit           int64 = 1_000_000_000_000
	siteModelTokenWindowDuration       = 24 * time.Hour
	siteModelTokenQueryBatchSize       = 500
)

// One durable window per configured model, shared by all users and nodes.
// The digest keeps distinct names independent of the database collation.
type siteModelTokenWindow struct {
	ModelKey   string `gorm:"type:varchar(64);primaryKey"`
	StartedAt  int64  `gorm:"not null"` // Unix milliseconds, not a calendar day
	UsedTokens int64  `gorm:"not null"`
}

type siteModelTokenLimitRule struct {
	model string
	key   string
	limit int64
}

// SiteModelTokenLimitStatus exposes the live window state for a configured model.
type SiteModelTokenLimitStatus struct {
	Model      string `json:"model"`
	Limit      int64  `json:"limit"`
	UsedTokens int64  `json:"used_tokens"`
	StartedAt  int64  `json:"started_at"`
	ResetAt    int64  `json:"reset_at"`
	Limited    bool   `json:"limited"`
}

var (
	siteModelTokenLimits              atomic.Pointer[map[string]int64]
	ErrSiteModelTokenLimitNotFound    = errors.New("model token limit not found")
	ErrInvalidSiteModelTokenUsedValue = errors.New("invalid used tokens value")
	ErrInvalidSiteModelTokenResetTime = errors.New("invalid reset time")
)

func parseSiteModelTokenLimitRules(value string) ([]siteModelTokenLimitRule, error) {
	var rawRules []struct {
		Model string `json:"model"`
		Limit int64  `json:"limit"`
	}
	if err := common.UnmarshalJsonStr(value, &rawRules); err != nil || rawRules == nil || len(rawRules) > 1000 {
		return nil, common.NewMessage("Invalid model token limits")
	}
	rules := make([]siteModelTokenLimitRule, 0, len(rawRules))
	seen := make(map[string]struct{}, len(rawRules))
	for _, rule := range rawRules {
		name := strings.TrimSpace(rule.Model)
		key := strings.ToLower(name)
		_, duplicate := seen[key]
		if name == "" || len(name) > 191 || strings.ContainsFunc(name, unicode.IsControl) ||
			kitreasoning.ParseModelModifiers(name).HasModifiers() || duplicate || rule.Limit < 1 || rule.Limit > maxModelTokenLimit {
			return nil, common.NewMessage("Invalid model token limits")
		}
		seen[key] = struct{}{}
		rules = append(rules, siteModelTokenLimitRule{
			model: name,
			key:   key,
			limit: rule.Limit,
		})
	}
	return rules, nil
}

func parseSiteModelTokenLimits(value string) (map[string]int64, error) {
	rules, err := parseSiteModelTokenLimitRules(value)
	if err != nil {
		return nil, err
	}
	limits := make(map[string]int64, len(rules))
	for _, rule := range rules {
		limits[rule.key] = rule.limit
	}
	return limits, nil
}

// ListSiteModelTokenLimitStatuses returns the active 24-hour window state for
// each configured model without creating or resetting any window.
func ListSiteModelTokenLimitStatuses(ctx context.Context, now time.Time) ([]SiteModelTokenLimitStatus, error) {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[siteModelTokenLimitsOption]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return []SiteModelTokenLimitStatus{}, nil
	}
	rules, err := parseSiteModelTokenLimitRules(raw)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return []SiteModelTokenLimitStatus{}, nil
	}

	modelKeys := make([]string, len(rules))
	for i, rule := range rules {
		modelKeys[i] = hex.EncodeToString(common.Sha256Raw([]byte(rule.key)))
	}
	db := DB.WithContext(ctx)
	windowsByKey := make(map[string]siteModelTokenWindow, len(rules))
	// Batch IN lookups to stay below SQLite's historical 999 bind parameter limit.
	for start := 0; start < len(modelKeys); start += siteModelTokenQueryBatchSize {
		end := min(start+siteModelTokenQueryBatchSize, len(modelKeys))
		var windows []siteModelTokenWindow
		if err := db.Where("model_key IN ?", modelKeys[start:end]).Find(&windows).Error; err != nil {
			return nil, err
		}
		for _, window := range windows {
			windowsByKey[window.ModelKey] = window
		}
	}

	expiredBefore := now.Add(-siteModelTokenWindowDuration).UnixMilli()
	statuses := make([]SiteModelTokenLimitStatus, 0, len(rules))
	for i, rule := range rules {
		status := SiteModelTokenLimitStatus{
			Model: rule.model,
			Limit: rule.limit,
		}
		if window, ok := windowsByKey[modelKeys[i]]; ok && window.StartedAt > expiredBefore {
			status.UsedTokens = window.UsedTokens
			status.StartedAt = window.StartedAt
			status.ResetAt = time.UnixMilli(window.StartedAt).Add(siteModelTokenWindowDuration).UnixMilli()
			status.Limited = window.UsedTokens >= rule.limit
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// UpdateSiteModelTokenLimitUsedTokens adjusts the durable used_tokens counter
// for a configured model. Active windows keep their original started_at.
func UpdateSiteModelTokenLimitUsedTokens(ctx context.Context, modelName string, usedTokens int64, now time.Time) (*SiteModelTokenLimitStatus, error) {
	if usedTokens < 0 || usedTokens > maxModelTokenLimit {
		return nil, ErrInvalidSiteModelTokenUsedValue
	}
	targetKey := strings.ToLower(strings.TrimSpace(modelName))
	if targetKey == "" {
		return nil, ErrSiteModelTokenLimitNotFound
	}

	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[siteModelTokenLimitsOption]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return nil, ErrSiteModelTokenLimitNotFound
	}
	rules, err := parseSiteModelTokenLimitRules(raw)
	if err != nil {
		return nil, err
	}
	var matched *siteModelTokenLimitRule
	for i := range rules {
		if rules[i].key == targetKey {
			matched = &rules[i]
			break
		}
	}
	if matched == nil {
		return nil, ErrSiteModelTokenLimitNotFound
	}

	key := hex.EncodeToString(common.Sha256Raw([]byte(matched.key)))
	db := DB.WithContext(ctx)
	var window siteModelTokenWindow
	result := db.Where("model_key = ?", key).Limit(1).Find(&window)
	if result.Error != nil {
		return nil, result.Error
	}
	expiredBefore := now.Add(-siteModelTokenWindowDuration).UnixMilli()
	active := result.RowsAffected > 0 && window.StartedAt > expiredBefore
	if active {
		if err := db.Model(&siteModelTokenWindow{}).
			Where("model_key = ? AND started_at = ?", key, window.StartedAt).
			UpdateColumn("used_tokens", usedTokens).Error; err != nil {
			return nil, err
		}
	} else if usedTokens == 0 {
		if result.RowsAffected > 0 {
			if err := db.Model(&siteModelTokenWindow{}).
				Where("model_key = ? AND started_at = ?", key, window.StartedAt).
				UpdateColumn("used_tokens", 0).Error; err != nil {
				return nil, err
			}
		}
		return &SiteModelTokenLimitStatus{
			Model: matched.model,
			Limit: matched.limit,
		}, nil
	} else {
		newWindow := siteModelTokenWindow{
			ModelKey:   key,
			StartedAt:  now.UnixMilli(),
			UsedTokens: usedTokens,
		}
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "model_key"}},
			DoUpdates: clause.AssignmentColumns([]string{"started_at", "used_tokens"}),
		}).Create(&newWindow).Error; err != nil {
			return nil, err
		}
	}

	if err := db.Where("model_key = ?", key).Take(&window).Error; err != nil {
		return nil, err
	}
	status := &SiteModelTokenLimitStatus{
		Model: matched.model,
		Limit: matched.limit,
	}
	if window.StartedAt > expiredBefore {
		status.UsedTokens = window.UsedTokens
		status.StartedAt = window.StartedAt
		status.ResetAt = time.UnixMilli(window.StartedAt).Add(siteModelTokenWindowDuration).UnixMilli()
		status.Limited = window.UsedTokens >= matched.limit
	}
	return status, nil
}

// UpdateSiteModelTokenLimitResetAt adjusts the active 24-hour window reset
// timestamp for a configured model. Active windows preserve used_tokens.
func UpdateSiteModelTokenLimitResetAt(ctx context.Context, modelName string, resetAtMs int64, now time.Time) (*SiteModelTokenLimitStatus, error) {
	nowMs := now.UnixMilli()
	maxResetMs := now.Add(siteModelTokenWindowDuration).UnixMilli()
	if resetAtMs <= nowMs || resetAtMs > maxResetMs {
		return nil, ErrInvalidSiteModelTokenResetTime
	}
	targetKey := strings.ToLower(strings.TrimSpace(modelName))
	if targetKey == "" {
		return nil, ErrSiteModelTokenLimitNotFound
	}
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[siteModelTokenLimitsOption]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return nil, ErrSiteModelTokenLimitNotFound
	}
	rules, err := parseSiteModelTokenLimitRules(raw)
	if err != nil {
		return nil, err
	}
	var matched *siteModelTokenLimitRule
	for i := range rules {
		if rules[i].key == targetKey {
			matched = &rules[i]
			break
		}
	}
	if matched == nil {
		return nil, ErrSiteModelTokenLimitNotFound
	}

	key := hex.EncodeToString(common.Sha256Raw([]byte(matched.key)))
	startedAtMs := resetAtMs - siteModelTokenWindowDuration.Milliseconds()
	db := DB.WithContext(ctx)
	var window siteModelTokenWindow
	result := db.Where("model_key = ?", key).Limit(1).Find(&window)
	if result.Error != nil {
		return nil, result.Error
	}
	expiredBefore := now.Add(-siteModelTokenWindowDuration).UnixMilli()
	active := result.RowsAffected > 0 && window.StartedAt > expiredBefore
	if active {
		if err := db.Model(&siteModelTokenWindow{}).
			Where("model_key = ?", key).
			UpdateColumn("started_at", startedAtMs).Error; err != nil {
			return nil, err
		}
	} else {
		newWindow := siteModelTokenWindow{
			ModelKey:   key,
			StartedAt:  startedAtMs,
			UsedTokens: 0,
		}
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "model_key"}},
			DoUpdates: clause.AssignmentColumns([]string{"started_at", "used_tokens"}),
		}).Create(&newWindow).Error; err != nil {
			return nil, err
		}
	}
	if err := db.Where("model_key = ?", key).Take(&window).Error; err != nil {
		return nil, err
	}
	return &SiteModelTokenLimitStatus{
		Model:      matched.model,
		Limit:      matched.limit,
		UsedTokens: window.UsedTokens,
		StartedAt:  window.StartedAt,
		ResetAt:    time.UnixMilli(window.StartedAt).Add(siteModelTokenWindowDuration).UnixMilli(),
		Limited:    window.UsedTokens >= matched.limit,
	}, nil
}

func matchModelTokenLimitKey(limits map[string]int64, modelName string) (string, int64) {
	if len(limits) == 0 {
		return "", 0
	}
	name := strings.ToLower(strings.TrimSpace(modelName))
	if limit := limits[name]; limit > 0 {
		return name, limit
	}
	base := kitreasoning.ParseModelModifiers(name).Base
	if limit := limits[base]; limit > 0 {
		return base, limit
	}
	base = reasoning.BaseModelName(name)
	if limit := limits[base]; limit > 0 {
		return base, limit
	}
	return "", 0
}

// CheckSiteModelTokenLimit returns the reset time only for a rejected request.
// Pin the admission window, not the upstream alias or the completion time, to
// the request: a late stream must never debit the following 24-hour window.
func CheckSiteModelTokenLimit(c *gin.Context, modelName string, now time.Time) (time.Time, error) {
	limits := siteModelTokenLimits.Load()
	if limits == nil || len(*limits) == 0 {
		return time.Time{}, nil
	}
	name, limit := matchModelTokenLimitKey(*limits, modelName)
	if limit == 0 {
		return time.Time{}, nil
	}

	key := hex.EncodeToString(common.Sha256Raw([]byte(name)))
	db := DB.WithContext(c.Request.Context())
	var window siteModelTokenWindow
	result := db.Where("model_key = ?", key).Limit(1).Find(&window)
	if result.Error != nil {
		return time.Time{}, result.Error
	}
	if result.RowsAffected == 0 || window.StartedAt <= now.Add(-siteModelTokenWindowDuration).UnixMilli() {
		// Concurrent first requests may race. Only the first insert or the
		// conditional rollover wins. Always read back that winner's window.
		if result.RowsAffected == 0 {
			result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&siteModelTokenWindow{ModelKey: key, StartedAt: now.UnixMilli()})
		} else {
			result = db.Model(&siteModelTokenWindow{}).Where("model_key = ? AND started_at = ?", key, window.StartedAt).
				Updates(map[string]any{"started_at": now.UnixMilli(), "used_tokens": 0})
		}
		if result.Error != nil {
			return time.Time{}, result.Error
		}
		if err := db.Where("model_key = ?", key).Take(&window).Error; err != nil {
			return time.Time{}, err
		}
	}
	if window.UsedTokens >= limit {
		return time.UnixMilli(window.StartedAt).Add(siteModelTokenWindowDuration), nil
	}
	common.SetContextKey(c, constant.ContextKeySiteModelTokenWindow, window)
	return time.Time{}, nil
}

func recordSiteModelTokenUsage(c *gin.Context, prompt, completion int) {
	window, ok := common.GetContextKeyType[siteModelTokenWindow](c, constant.ContextKeySiteModelTokenWindow)
	if !ok {
		return
	}
	// Saturate at the largest configurable threshold, not the current one:
	// raising a limit mid-window must not lose usage already settled.
	tokens := min(maxModelTokenLimit, addDailyTokens(int64(max(0, prompt)), int64(max(0, completion))))
	if tokens == 0 {
		return
	}
	// Do not tie accounting to a client connection that may have closed.
	err := DB.Model(&siteModelTokenWindow{}).Where("model_key = ? AND started_at = ?", window.ModelKey, window.StartedAt).
		UpdateColumn("used_tokens", gorm.Expr("CASE WHEN used_tokens >= ? THEN ? ELSE used_tokens + ? END", maxModelTokenLimit-tokens, maxModelTokenLimit, tokens)).Error
	if err != nil {
		logger.LogError(c, common.LogText("failed to record site model token usage: %s", err.Error()))
	}
}
