package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// CheckRiskControl observes live request signals and enforces active temporary
// or automatic risk blocks before client restriction and concurrency slots.
func CheckRiskControl(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return true
	}
	allowed, _ := service.CheckAndObserveRiskRequest(
		c.GetInt("id"),
		c.GetString("username"),
		c.GetInt("role"),
		c.GetInt("token_id"),
		c.GetString("token_name"),
		c.ClientIP(),
		c.Request.UserAgent(),
		c.Request.URL.Path,
	)
	if !allowed {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": gin.H{
				"message": common.TranslateMessage(c, i18n.MsgRiskControlBlocked),
				"type":    "new_api_error",
				"code":    "risk_control_blocked",
			},
		})
		return false
	}
	return true
}
