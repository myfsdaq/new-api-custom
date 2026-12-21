package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
	"github.com/gin-gonic/gin"
)

// ClientRestriction enforces the global and scoped (token/group) client allow/block
// policies (including fallback-group routing) before consuming concurrency slots.
func ClientRestriction() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetInt("id")
		allowed, reason := common.CheckClientRestriction(userID, c.Request.Header)
		if !allowed {
			abortClientRestricted(c, reason)
			return
		}

		tokenID := c.GetInt("token_id")
		usingGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
		decision := gateway_policy_setting.EvaluateTokenAndGroupClientRestriction(userID, tokenID, usingGroup, c.Request.Header)
		if !decision.Allowed {
			abortClientRestricted(c, decision.Reason)
			return
		}
		if decision.FallbackGroup != "" {
			logger.LogDebug(c, "client restriction rule %q rerouted group %q -> %q", decision.RuleName, usingGroup, decision.FallbackGroup)
			common.SetContextKey(c, constant.ContextKeyUsingGroup, decision.FallbackGroup)
			common.SetContextKey(c, constant.ContextKeyTokenGroup, decision.FallbackGroup)
			c.Set("group", decision.FallbackGroup)
		}

		UserConcurrencyLimit()(c)
	}
}

func abortClientRestricted(c *gin.Context, reason string) {
	ip, ua := "", ""
	if c.Request != nil {
		ip = c.ClientIP()
		ua = c.Request.UserAgent()
	}
	service.RecordRiskViolation(
		c.GetInt("id"),
		c.GetString("username"),
		c.GetInt("role"),
		c.GetInt("token_id"),
		c.GetString("token_name"),
		ip,
		ua,
		"client_restricted",
		reason,
	)
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"error": gin.H{
			"message": common.TranslateMessage(c, i18n.MsgClientRestricted),
			"type":    "new_api_error",
			"code":    "client_restricted",
		},
	})
}
