package model

import (
	"encoding/hex"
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
	siteModelTokenLimitsOption       = "SiteModelTokenLimits"
	maxModelTokenLimit         int64 = 1_000_000_000_000
)

// One durable window per configured model, shared by all users and nodes.
// The digest keeps distinct names independent of the database collation.
type siteModelTokenWindow struct {
	ModelKey   string `gorm:"type:varchar(64);primaryKey"`
	StartedAt  int64  `gorm:"not null"` // Unix milliseconds, not a calendar day
	UsedTokens int64  `gorm:"not null"`
}

var siteModelTokenLimits atomic.Pointer[map[string]int64]

func parseSiteModelTokenLimits(value string) (map[string]int64, error) {
	var rules []struct {
		Model string `json:"model"`
		Limit int64  `json:"limit"`
	}
	if err := common.UnmarshalJsonStr(value, &rules); err != nil || rules == nil || len(rules) > 1000 {
		return nil, common.NewMessage("Invalid model token limits")
	}
	limits := make(map[string]int64, len(rules))
	for _, rule := range rules {
		name := strings.TrimSpace(rule.Model)
		key := strings.ToLower(name)
		if name == "" || len(name) > 191 || strings.ContainsFunc(name, unicode.IsControl) ||
			kitreasoning.ParseModelModifiers(name).HasModifiers() || limits[key] != 0 || rule.Limit < 1 || rule.Limit > maxModelTokenLimit {
			return nil, common.NewMessage("Invalid model token limits")
		}
		limits[key] = rule.Limit
	}
	return limits, nil
}

// CheckSiteModelTokenLimit returns the reset time only for a rejected request.
// Pin the admission window, not the upstream alias or the completion time, to
// the request: a late stream must never debit the following 24-hour window.
func CheckSiteModelTokenLimit(c *gin.Context, modelName string, now time.Time) (time.Time, error) {
	limits := siteModelTokenLimits.Load()
	if limits == nil || len(*limits) == 0 {
		return time.Time{}, nil
	}
	name := strings.ToLower(strings.TrimSpace(modelName))
	if (*limits)[name] == 0 {
		base := kitreasoning.ParseModelModifiers(name).Base
		if (*limits)[base] > 0 {
			name = base
		} else {
			name = reasoning.BaseModelName(name)
		}
	}
	limit := (*limits)[name]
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
	if result.RowsAffected == 0 || window.StartedAt <= now.Add(-24*time.Hour).UnixMilli() {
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
		return time.UnixMilli(window.StartedAt).Add(24 * time.Hour), nil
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
