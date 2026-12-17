package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserConcurrencyLimitReleasesAndExemptsUID(t *testing.T) {
	oldEnabled, oldMax, oldRedis := common.UserConcurrencyLimitEnabled, common.UserConcurrencyLimitMax, common.RedisEnabled
	common.UserConcurrencyLimitEnabled = true
	common.UserConcurrencyLimitMax = 1
	common.RedisEnabled = false
	require.NoError(t, common.SetUserConcurrencyLimitExemptions(""))
	userConcurrencyCounter.inFlight = make(map[int]int)
	t.Cleanup(func() {
		common.UserConcurrencyLimitEnabled, common.UserConcurrencyLimitMax, common.RedisEnabled = oldEnabled, oldMax, oldRedis
		require.NoError(t, common.SetUserConcurrencyLimitExemptions(""))
		userConcurrencyCounter.inFlight = make(map[int]int)
	})

	gin.SetMode(gin.TestMode)
	entered := make(chan int, 4)
	release := make(chan struct{})
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("id", 42) }, UserConcurrencyLimit())
	router.GET("/", func(c *gin.Context) {
		entered <- c.GetInt("id")
		if c.GetHeader("X-Block") == "1" {
			<-release
		}
		c.Status(http.StatusOK)
	})

	firstDone := make(chan struct{})
	go func() {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Block", "1")
		router.ServeHTTP(httptest.NewRecorder(), req)
		close(firstDone)
	}()
	<-entered

	limited := httptest.NewRecorder()
	router.ServeHTTP(limited, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusTooManyRequests, limited.Code)

	require.NoError(t, common.SetUserConcurrencyLimitExemptions("42"))
	exempt := httptest.NewRecorder()
	router.ServeHTTP(exempt, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusOK, exempt.Code)
	require.NoError(t, common.SetUserConcurrencyLimitExemptions(""))

	close(release)
	<-firstDone
	afterRelease := httptest.NewRecorder()
	router.ServeHTTP(afterRelease, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusOK, afterRelease.Code)
}

func TestUserConcurrencyRedisCounter(t *testing.T) {
	server := miniredis.RunT(t)
	defer server.Close()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	oldRedis, oldDB := common.RedisEnabled, common.RDB
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() { common.RedisEnabled, common.RDB = oldRedis, oldDB })

	require.True(t, acquireUserConcurrency(42, 1))
	assert.Positive(t, server.TTL("userConcurrencyLimit:42"))
	assert.False(t, acquireUserConcurrency(42, 1))
	releaseUserConcurrency(42)
	require.True(t, acquireUserConcurrency(42, 1))
	releaseUserConcurrency(42)
	assert.False(t, server.Exists("userConcurrencyLimit:42"))
}
