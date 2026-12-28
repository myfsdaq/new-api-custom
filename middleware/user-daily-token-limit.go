package middleware

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// CheckSiteModelTokenLimit applies to each HTTP request or Responses WebSocket create.
func CheckSiteModelTokenLimit(c *gin.Context, modelName string) *types.NewAPIError {
	resetAt, err := model.CheckSiteModelTokenLimit(c, modelName, time.Now())
	if err != nil {
		logger.LogError(c, common.LogText("failed to check site model token usage: %s", err.Error()))
		return types.NewErrorWithStatusCode(errors.New(i18n.T(c, i18n.MsgSiteModelTokenLimitUnavailable)), "model_token_limit_unavailable", http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
	}
	if resetAt.IsZero() {
		return nil
	}
	seconds := max(1, int64((time.Until(resetAt)+time.Second-1)/time.Second))
	c.Header("Retry-After", strconv.FormatInt(seconds, 10))
	message := i18n.T(c, i18n.MsgSiteModelTokenLimitReached, map[string]any{"ResetAt": resetAt.Format(time.RFC3339Nano)})
	return types.NewErrorWithStatusCode(errors.New(message), "model_token_limit_exceeded", http.StatusTooManyRequests, types.ErrOptionWithSkipRetry())
}

// CheckUserModelDailyTokenLimit enforces per-user daily token budgets for configured models.
func CheckUserModelDailyTokenLimit(c *gin.Context, modelName string) *types.NewAPIError {
	now := time.Now()
	limitedModel := model.CheckUserModelDailyTokenLimit(c, modelName, now)
	if limitedModel == "" {
		return nil
	}
	nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	seconds := max(1, int64((nextMidnight.Sub(now)+time.Second-1)/time.Second))
	c.Header("Retry-After", strconv.FormatInt(seconds, 10))
	message := i18n.T(c, i18n.MsgUserModelDailyTokenLimitReached, map[string]any{"Model": limitedModel})
	return types.NewErrorWithStatusCode(errors.New(message), "user_model_daily_token_limit_exceeded", http.StatusTooManyRequests, types.ErrOptionWithSkipRetry())
}

// UserDailyTokenLimit rejects new requests after a daily token budget is used.
// In-flight requests finish normally and are counted by RecordConsumeLog.
func UserDailyTokenLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, messageKey := model.CheckDailyTokenLimit(c.GetInt("id"))
		if !allowed {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": gin.H{"message": common.TranslateMessage(c, messageKey), "type": "new_api_error", "code": "daily_token_limit_exceeded"},
			})
			return
		}
		GatewayLimits()(c)
	}
}
