package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type generateRegistrationCodesRequest struct {
	Count         int `json:"count"`
	MaxUses       int `json:"max_uses"`
	ExpiresInDays int `json:"expires_in_days"`
}

func GetRegistrationCodes(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	if pageInfo.PageSize <= 0 {
		pageInfo.PageSize = 10
	}
	if pageInfo.PageSize > 100 {
		pageInfo.PageSize = 100
	}
	status, _ := strconv.Atoi(c.Query("status"))
	codes, total, err := model.GetRegistrationCodes(pageInfo, model.RegistrationCodeQuery{
		Keyword: c.Query("keyword"),
		Status:  status,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(codes)
	common.ApiSuccess(c, pageInfo)
}

func GenerateRegistrationCodes(c *gin.Context) {
	var req generateRegistrationCodesRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if req.Count == 0 {
		req.Count = 1
	}
	if req.MaxUses == 0 {
		req.MaxUses = 1
	}
	if req.Count < 1 || req.Count > 100 || req.MaxUses < 1 || req.MaxUses > 1000 || req.ExpiresInDays < 0 || req.ExpiresInDays > 3650 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	expiresAt := int64(0)
	if req.ExpiresInDays > 0 {
		expiresAt = common.GetTimestamp() + int64(req.ExpiresInDays)*86400
	}
	codes, err := model.GenerateRegistrationCodes(req.Count, req.MaxUses, expiresAt, c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, codes)
}

func setRegistrationCodeStatus(c *gin.Context, status int) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.UpdateRegistrationCodeStatus(id, status); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func EnableRegistrationCode(c *gin.Context) {
	setRegistrationCodeStatus(c, model.RegistrationCodeStatusEnabled)
}

func DisableRegistrationCode(c *gin.Context) {
	setRegistrationCodeStatus(c, model.RegistrationCodeStatusDisabled)
}

func DeleteRegistrationCode(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.DeleteRegistrationCode(id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
