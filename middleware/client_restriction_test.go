package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetClientRestriction(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		common.SetClientRestrictionEnabled(false)
		require.NoError(t, common.SetClientRestrictionMode("block"))
		require.NoError(t, common.SetClientRestrictionPresets(""))
		require.NoError(t, common.SetClientRestrictionPatterns(""))
		require.NoError(t, common.SetClientRestrictionExemptions(""))
		common.UserConcurrencyLimitEnabled = false
	})
}

func runClientRestrictionRequest(userId int, headers map[string]string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if userId > 0 {
			c.Set("id", userId)
		}
		c.Next()
	})
	engine.GET("/v1/models", ClientRestriction(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	return recorder
}

func TestClientRestrictionBlockAndAllowModes(t *testing.T) {
	resetClientRestriction(t)
	common.UserConcurrencyLimitEnabled = false

	t.Run("disabled allows matched agents", func(t *testing.T) {
		require.NoError(t, common.SetClientRestrictionPresets("claude-code"))
		common.SetClientRestrictionEnabled(false)
		recorder := runClientRestrictionRequest(10, map[string]string{"User-Agent": "claude-cli/2.1.0"})
		assert.Equal(t, http.StatusOK, recorder.Code)
	})

	t.Run("empty rules allow requests even in allow mode", func(t *testing.T) {
		require.NoError(t, common.SetClientRestrictionMode("allow"))
		require.NoError(t, common.SetClientRestrictionPresets(""))
		require.NoError(t, common.SetClientRestrictionPatterns(""))
		common.SetClientRestrictionEnabled(true)
		recorder := runClientRestrictionRequest(10, map[string]string{"User-Agent": "curl/8.0"})
		assert.Equal(t, http.StatusOK, recorder.Code)
	})

	t.Run("block mode blocks preset UA, preset headers, and custom rules", func(t *testing.T) {
		require.NoError(t, common.SetClientRestrictionMode("block"))
		require.NoError(t, common.SetClientRestrictionPresets("claude-code,sillytavern"))
		require.NoError(t, common.SetClientRestrictionPatterns("# comment\nmy-agent\nheader:X-Custom-Client=bot\nheader:X-Bot-Flag"))
		require.NoError(t, common.SetClientRestrictionExemptions("42"))
		common.SetClientRestrictionEnabled(true)

		blocked := []map[string]string{
			{"User-Agent": "claude-cli/2.1.251 (external, cli)"},
			{"User-Agent": "OpenAI/JS", "x-claude-code-session-id": "sess-1"},
			{"User-Agent": "OpenAI/JS", "x-app": "cli"},
			{"User-Agent": "SillyTavern/1.12.0"},
			{"User-Agent": "My-Agent/0.1"},
			{"User-Agent": "curl/8.0", "X-Custom-Client": "qq-bot"},
			{"User-Agent": "curl/8.0", "X-Bot-Flag": "1"},
		}
		for _, headers := range blocked {
			recorder := runClientRestrictionRequest(10, headers)
			assert.Equal(t, http.StatusForbidden, recorder.Code, "%v", headers)
			assert.Contains(t, recorder.Body.String(), `"code":"client_restricted"`)
		}

		assert.Equal(t, http.StatusOK, runClientRestrictionRequest(10, map[string]string{"User-Agent": "curl/8.0"}).Code)
		assert.Equal(t, http.StatusOK, runClientRestrictionRequest(42, map[string]string{"User-Agent": "claude-cli/2.1.251"}).Code)
	})

	t.Run("allow mode permits only matched clients and exempt UIDs", func(t *testing.T) {
		require.NoError(t, common.SetClientRestrictionMode("allow"))
		require.NoError(t, common.SetClientRestrictionPresets("cursor,codex"))
		require.NoError(t, common.SetClientRestrictionPatterns(""))
		require.NoError(t, common.SetClientRestrictionExemptions("7"))
		common.SetClientRestrictionEnabled(true)

		assert.Equal(t, http.StatusOK, runClientRestrictionRequest(10, map[string]string{"User-Agent": "Cursor/1.0"}).Code)
		assert.Equal(t, http.StatusOK, runClientRestrictionRequest(10, map[string]string{"User-Agent": "openai-codex/0.1"}).Code)
		assert.Equal(t, http.StatusOK, runClientRestrictionRequest(7, map[string]string{"User-Agent": "curl/8.0"}).Code)
		assert.Equal(t, http.StatusForbidden, runClientRestrictionRequest(10, map[string]string{"User-Agent": "claude-cli/2.1.0"}).Code)
	})
}

func TestClientRestrictionValidation(t *testing.T) {
	assert.NoError(t, common.ValidateClientRestrictionMode("block"))
	assert.NoError(t, common.ValidateClientRestrictionMode("allow"))
	assert.Error(t, common.ValidateClientRestrictionMode("deny"))

	assert.NoError(t, common.ValidateClientRestrictionPresets("claude-code, codex, sillytavern"))
	assert.Error(t, common.ValidateClientRestrictionPresets("unknown-client"))

	assert.NoError(t, common.ValidateClientRestrictionPatterns("# note\nmy-client\nheader:X-Test=abc\nheader:X-Only"))
	assert.Error(t, common.ValidateClientRestrictionPatterns("header:"))
	assert.Error(t, common.ValidateClientRestrictionPatterns("header:X-Test="))
}
