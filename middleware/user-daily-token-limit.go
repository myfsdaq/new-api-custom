package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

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
