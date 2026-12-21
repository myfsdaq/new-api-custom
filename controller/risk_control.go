package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/risk_control_setting"
	"github.com/gin-gonic/gin"
)

func GetRiskControlOverview(c *gin.Context) {
	hours, _ := strconv.Atoi(c.Query("hours"))
	overview, err := service.BuildRiskOverview(c.Request.Context(), service.RiskOverviewQuery{
		Hours:    hours,
		Category: c.Query("category"),
		Level:    c.Query("level"),
		Search:   c.Query("search"),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

func GetRiskControlConfig(c *gin.Context) {
	common.ApiSuccess(c, gin.H{
		"config":   risk_control_setting.GetConfig(),
		"can_edit": c.GetInt("role") >= common.RoleRootUser,
	})
}

func UpdateRiskControlConfig(c *gin.Context) {
	var req risk_control_setting.Config
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := service.PersistRiskControlConfig(req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"config": risk_control_setting.GetConfig(),
	})
}

func ExecuteRiskControlAction(c *gin.Context) {
	var req service.RiskActionRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := service.ExecuteRiskAction(c, c.GetInt("role"), req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiSuccess(c, gin.H{"ok": true})
}
