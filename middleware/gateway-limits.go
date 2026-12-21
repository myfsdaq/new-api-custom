package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// GatewayLimits enforces rolling time-window quota limits (5h / weekly / monthly)
// and per-token RPM, TPM, concurrency, and daily quota limits.
func GatewayLimits() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetInt("id")
		username := c.GetString("username")
		usingGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
		if rej := service.CheckRollingQuotaLimit(userID, username, usingGroup); rej != nil {
			abortGatewayLimit(c, rej)
			return
		}

		tokenID := c.GetInt("token_id")
		release, rej := service.AcquireTokenLimits(tokenID)
		if rej != nil {
			abortGatewayLimit(c, rej)
			return
		}
		if release != nil {
			defer release()
		}

		c.Next()
	}
}

func abortGatewayLimit(c *gin.Context, rej *service.GatewayLimitRejection) {
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
		"error": gin.H{
			"message": common.TranslateMessage(c, rej.MessageKey, rej.Params),
			"type":    "new_api_error",
			"code":    rej.Code,
		},
	})
}
