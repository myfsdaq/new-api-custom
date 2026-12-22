package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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
	dailyTokenState.loaded = false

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

func TestDailyTokenUsageBackfillsFromLogs(t *testing.T) {
	settings := saveDailyTokenSettings()
	previousLogDB := LOG_DB
	t.Cleanup(func() {
		restoreDailyTokenSettings(t, settings)
		LOG_DB = previousLogDB
		dailyTokenState.Lock()
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.Unlock()
	})

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&Log{}))
	LOG_DB = db

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	dayEnd := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
	entries := []Log{
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayStart, PromptTokens: 60, CompletionTokens: 10},
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayEnd - 1, PromptTokens: 30, CompletionTokens: 10},
		{UserId: 43, Type: LogTypeConsume, CreatedAt: dayStart + 10, PromptTokens: 80, CompletionTokens: 10},
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayStart - 1, PromptTokens: 500, CompletionTokens: 0},
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayEnd, PromptTokens: 500, CompletionTokens: 0},
		{UserId: 42, Type: LogTypeError, CreatedAt: dayStart + 5, PromptTokens: 500, CompletionTokens: 0},
	}
	require.NoError(t, db.Create(&entries).Error)

	common.RedisEnabled = false
	common.UserDailyTokenLimitEnabled = true
	common.UserDailyTokenLimit = 100
	common.SiteDailyTokenLimitEnabled = true
	common.SiteDailyTokenLimit = 200

	resetState := func() {
		dailyTokenState.Lock()
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.Unlock()
	}

	resetState()
	LoadDailyTokenUsage()
	assert.EqualValues(t, 110, dailyTokenState.users[42])
	assert.EqualValues(t, 90, dailyTokenState.users[43])
	assert.EqualValues(t, 200, dailyTokenState.site)

	// Lazy backfill on CheckDailyTokenLimit after restart.
	resetState()
	allowed, _ := CheckDailyTokenLimit(42)
	assert.False(t, allowed)
	allowed, _ = CheckDailyTokenLimit(43)
	assert.False(t, allowed)

	// Lazy backfill on recordDailyTokenUsage must add the current request once.
	resetState()
	recordDailyTokenUsage(42, 5, 5)
	assert.EqualValues(t, 120, dailyTokenState.users[42])
	assert.EqualValues(t, 210, dailyTokenState.site)

	// Crossing midnight after startup clears counters without re-reading DB.
	dailyTokenState.Lock()
	dailyTokenState.date = "2000-01-01"
	dailyTokenState.Unlock()
	recordDailyTokenUsage(42, 1, 1)
	assert.EqualValues(t, 2, dailyTokenState.users[42])
	assert.EqualValues(t, 2, dailyTokenState.site)
}
