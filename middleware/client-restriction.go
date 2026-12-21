package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
)

// ClientRestriction enforces the configured client allow/block policy before
// consuming concurrency slots or forwarding upstream.
func ClientRestriction() gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, _ := common.CheckClientRestriction(c.GetInt("id"), c.Request.Header)
		if !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": gin.H{
					"message": common.TranslateMessage(c, i18n.MsgClientRestricted),
					"type":    "new_api_error",
					"code":    "client_restricted",
				},
			})
			return
		}
		UserConcurrencyLimit()(c)
	}
}
