package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type dailyTokenTestSettings struct {
	userEnabled bool
	userLimit   int64
	siteEnabled bool
	siteLimit   int64
	redis       bool
	rdb         *redis.Client
}

func saveDailyTokenSettings() dailyTokenTestSettings {
	return dailyTokenTestSettings{common.UserDailyTokenLimitEnabled, common.UserDailyTokenLimit, common.SiteDailyTokenLimitEnabled, common.SiteDailyTokenLimit, common.RedisEnabled, common.RDB}
}

func restoreDailyTokenSettings(t *testing.T, s dailyTokenTestSettings) {
	t.Helper()
	common.UserDailyTokenLimitEnabled = s.userEnabled
	common.UserDailyTokenLimit = s.userLimit
	common.SiteDailyTokenLimitEnabled = s.siteEnabled
	common.SiteDailyTokenLimit = s.siteLimit
	common.RedisEnabled = s.redis
	common.RDB = s.rdb
	require.NoError(t, common.SetUserDailyTokenLimitExemptions(""))
}

func TestDailyTokenUsageUserSiteAndReset(t *testing.T) {
	settings := saveDailyTokenSettings()
	t.Cleanup(func() { restoreDailyTokenSettings(t, settings) })
	common.UserDailyTokenLimitEnabled = true
	common.UserDailyTokenLimit = 100
	common.SiteDailyTokenLimitEnabled = true
	common.SiteDailyTokenLimit = 200
	common.RedisEnabled = false
	dailyTokenState.users = make(map[int]int64)
	dailyTokenState.site = 0
	dailyTokenState.date = ""

	recordDailyTokenUsage(42, 60, 50)
	allowed, _ := CheckDailyTokenLimit(42)
	assert.False(t, allowed)
	recordDailyTokenUsage(43, 90, 0)
	allowed, _ = CheckDailyTokenLimit(43)
	assert.False(t, allowed, "site-wide budget must also reject new requests")

	common.SiteDailyTokenLimitEnabled = false
	require.NoError(t, common.SetUserDailyTokenLimitExemptions("42"))
	allowed, _ = CheckDailyTokenLimit(42)
	assert.True(t, allowed, "exempt UID bypasses only the per-user limit")

	common.SiteDailyTokenLimitEnabled = true
	dailyTokenState.date = "2000-01-01"
	dailyTokenState.users[42] = 100
	dailyTokenState.site = 1000
	recordDailyTokenUsage(42, 1, 1)
	assert.EqualValues(t, 2, dailyTokenState.users[42])
	assert.EqualValues(t, 2, dailyTokenState.site)
}

func TestDailyTokenUsageRedis(t *testing.T) {
	settings := saveDailyTokenSettings()
	t.Cleanup(func() { restoreDailyTokenSettings(t, settings) })
	server := miniredis.RunT(t)
	defer server.Close()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	common.RDB = client
	common.RedisEnabled = true
	common.UserDailyTokenLimitEnabled = true
	common.UserDailyTokenLimit = 100
	common.SiteDailyTokenLimitEnabled = true
	common.SiteDailyTokenLimit = 200

	recordDailyTokenUsage(42, 60, 50)
	userValue, err := server.Get(dailyUserTokenKey(dailyTokenDate(), 42))
	require.NoError(t, err)
	assert.Equal(t, "110", userValue)
	siteValue, err := server.Get(dailySiteTokenKey + dailyTokenDate())
	require.NoError(t, err)
	assert.Equal(t, "110", siteValue)
	allowed, _ := CheckDailyTokenLimit(42)
	assert.False(t, allowed)
}
