package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
	"github.com/gin-gonic/gin"
)

func GetGatewayPolicyConfig(c *gin.Context) {
	common.ApiSuccess(c, gin.H{
		"config":   gateway_policy_setting.GetConfig(),
		"can_edit": c.GetInt("role") >= common.RoleRootUser,
	})
}

func UpdateGatewayPolicyConfig(c *gin.Context) {
	var req gateway_policy_setting.Config
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	normalized, err := gateway_policy_setting.NormalizeAndValidate(req)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	encoded, err := common.Marshal(normalized)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateOption(gateway_policy_setting.ConfigOption, string(encoded)); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"config": gateway_policy_setting.GetConfig(),
	})
}

func GetGatewayPolicyStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{
		"active_cooldowns": service.ListActiveChannelCooldowns(),
		"limits_stats":     service.GetGatewayLimitsRuntimeStats(),
	})
}

type resetChannelCooldownRequest struct {
	ChannelID int `json:"channel_id"`
}

func ResetGatewayChannelCooldown(c *gin.Context) {
	var req resetChannelCooldownRequest
	if c.Request != nil && c.Request.ContentLength > 0 {
		if err := common.DecodeJson(c.Request.Body, &req); err != nil {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
			return
		}
	}
	cleared := service.ResetChannelCooldown(req.ChannelID)
	common.ApiSuccess(c, gin.H{
		"cleared": cleared,
	})
}
