package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestResetStatusCode(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		statusCode       int
		statusCodeConfig string
		expectedCode     int
	}{
		{
			name:             "map string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"503"}`,
			expectedCode:     503,
		},
		{
			name:             "map int value",
			statusCode:       429,
			statusCodeConfig: `{"429":503}`,
			expectedCode:     503,
		},
		{
			name:             "skip invalid string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"bad-code"}`,
			expectedCode:     429,
		},
		{
			name:             "skip status code 200",
			statusCode:       200,
			statusCodeConfig: `{"200":503}`,
			expectedCode:     200,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			newAPIError := &types.NewAPIError{
				StatusCode: tc.statusCode,
			}
			ResetStatusCode(newAPIError, tc.statusCodeConfig)
			require.Equal(t, tc.expectedCode, newAPIError.StatusCode)
		})
	}
}

func TestRelayErrorHandlerTruncatesInvalidJSONBodyInLog(t *testing.T) {
	withDebugEnabled(t, false)

	body := strings.Repeat("b", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, "bad response status code 500", newAPIError.Error())
	require.Contains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), fmt.Sprintf("original_length=%d", len(body)))
	require.NotContains(t, logBuffer.String(), strings.Repeat("b", common.LocalLogContentLimit+1))
}

func TestRelayErrorHandlerKeepsStructuredErrorMessage(t *testing.T) {
	message := strings.Repeat("c", common.LocalLogContentLimit+256)
	body := `{"message":"` + message + `"}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsOpenAIErrorMessage(t *testing.T) {
	message := strings.Repeat("d", common.LocalLogContentLimit+256)
	body := `{"error":{"message":"` + message + `","type":"server_error","code":"server_error"}}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsInvalidJSONBodyInDebugLog(t *testing.T) {
	withDebugEnabled(t, true)

	body := strings.Repeat("e", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.NotContains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), body)
}

func withDebugEnabled(t *testing.T, enabled bool) {
	t.Helper()

	oldDebug := common.DebugEnabled
	common.DebugEnabled = enabled
	t.Cleanup(func() {
		common.DebugEnabled = oldDebug
	})
}

func TestHideUpstreamErrorDetailsSanitizesResponsesAndUserLogs(t *testing.T) {
	oldHide := common.HideUpstreamErrorDetails
	oldErrorLog := constant.ErrorLogEnabled
	oldLogDB := model.LOG_DB
	common.HideUpstreamErrorDetails = true
	constant.ErrorLogEnabled = true
	t.Cleanup(func() {
		common.HideUpstreamErrorDetails = oldHide
		constant.ErrorLogEnabled = oldErrorLog
		model.LOG_DB = oldLogDB
	})

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&model.Log{}))
	model.LOG_DB = db

	rawBody := `{"code":81101,"credentialScope":"model","message":"上游返回 429：{\"error\":{\"code\":\"ModelArts.81101\",\"message\":\"Your account org-3c75b4784258400ca99e6e54c9a4ae40 / proj-66674102b0c64791b3c84eaad53c6e83 <ak-fedwp1or96oi11h3hom1> request reached project (kimi-k3.1-pro-highspeed) Concurrency rate limit, limit: 10, see https://platform.moonshot.cn/docs/pricing/limits\",\"param\":null,\"type\":\"rate_limit_reached_error\"},\"error_code\":\"ModelArts.81101\",\"error_msg\":\"...\",\"span_id\":\"4555f224a5b370fba2b59624f1ebed10\"}","providerCode":"officeace_model_error","upstreamCode":81101}`
	upstreamErr := RelayErrorHandler(context.Background(), &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Body:       io.NopCloser(strings.NewReader(rawBody)),
	}, false)
	require.True(t, IsUpstreamError(upstreamErr))

	// Downstream response hides every upstream detail while preserving request id.
	clientErr := FormatClientError(upstreamErr, "req-hide-1")
	oai := clientErr.ToOpenAIError()
	assert.Equal(t, http.StatusTooManyRequests, clientErr.StatusCode)
	assert.Equal(t, "Rate limit exceeded. Please try again later. (request id: req-hide-1)", oai.Message)
	assert.Equal(t, "rate_limit_error", oai.Type)
	assert.Equal(t, types.ErrorCodeBadResponseStatusCode, oai.Code)
	for _, leaked := range []string{"ModelArts", "officeace_model_error", "org-3c75b478", "proj-66674102", "ak-fedwp1", "kimi-k3.1-pro-highspeed", "moonshot.cn", "span_id", "上游返回"} {
		assert.NotContains(t, oai.Message, leaked)
	}

	// Local errors keep their exact message even when HideUpstreamErrorDetails is on.
	localErr := types.NewErrorWithStatusCode(io.EOF, types.ErrorCodeInsufficientUserQuota, http.StatusForbidden)
	assert.False(t, IsUpstreamError(localErr))
	assert.Equal(t, "EOF (request id: req-local)", FormatClientError(localErr, "req-local").ToOpenAIError().Message)

	// User error logs hide raw upstream details; admin_info retains raw_error.
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set("id", 7)
	c.Set("token_name", "k")
	c.Set("original_model", "kimi")
	c.Set("token_id", 1)
	c.Set("group", "default")
	RecordRelayErrorLog(c, 1, upstreamErr, nil)

	var stored model.Log
	require.NoError(t, db.First(&stored).Error)
	assert.Equal(t, "status_code=429, Rate limit exceeded. Please try again later.", stored.Content)
	storedOther, err := common.StrToMap(stored.Other)
	require.NoError(t, err)
	assert.Equal(t, "rate_limit_error", storedOther["error_type"])
	assert.Equal(t, string(types.ErrorCodeBadResponseStatusCode), storedOther["error_code"])
	adminInfo, ok := storedOther["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, adminInfo["raw_error"], "ModelArts.81101")
	assert.Equal(t, string(types.ErrorCodeBadResponseStatusCode), adminInfo["raw_error_code"])

	userLogs, total, err := model.GetUserLogs(7, model.LogFilter{Type: model.LogTypeError}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	assert.Equal(t, "status_code=429, Rate limit exceeded. Please try again later.", userLogs[0].Content)
	userOther, err := common.StrToMap(userLogs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userOther, "admin_info")

	// When disabled, upstream error details pass through as before.
	common.HideUpstreamErrorDetails = false
	passThrough := FormatClientError(upstreamErr, "req-pass")
	assert.Contains(t, passThrough.ToOpenAIError().Message, "ModelArts.81101")
}
