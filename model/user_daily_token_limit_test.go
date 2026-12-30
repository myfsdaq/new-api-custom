package model

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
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
	common.UserDailyTokenResetTime = "00:00"
	common.SiteDailyTokenResetTime = "00:00"
	common.UserModelDailyTokenResetTime = "00:00"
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
	dailyTokenState.siteDate = ""
	dailyTokenState.siteLoaded = false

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
	dailyTokenState.siteDate = "2000-01-01"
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

func TestSiteModelTokenLimitValidation(t *testing.T) {
	for _, invalid := range []string{
		`null`, `{}`, `[{"model":" ","limit":5}]`, `[{"model":"a","limit":0}]`,
		`[{"model":"a","limit":1.5}]`, `[{"model":"a","limit":1000000000001}]`,
		`[{"model":"a@effort:max","limit":5}]`, `[{"model":"a","limit":1},{"model":" A ","limit":2}]`,
	} {
		assert.Error(t, validateOptionValue(siteModelTokenLimitsOption, invalid), invalid)
	}
	assert.NoError(t, validateOptionValue(siteModelTokenLimitsOption, `[]`))
	assert.NoError(t, validateOptionValue(siteModelTokenLimitsOption, `[{"model":"@cf/a","limit":1000000000000}]`))
	assert.Error(t, validateOptionValue(userModelDailyTokenLimitsOption, `[{"model":"a","limit":0}]`))
	assert.NoError(t, validateOptionValue(userModelDailyTokenLimitsOption, `[{"model":"a","limit":100}]`))
	assert.Error(t, validateOptionValue("UserModelDailyTokenLimitExemptions", `0`))
	assert.NoError(t, validateOptionValue("UserModelDailyTokenLimitExemptions", `1, 42`))
}

func TestSiteModelTokenLimitDatabaseMatrix(t *testing.T) {
	settings := saveDailyTokenSettings()
	oldDB, oldPath, oldLog := DB, common.SQLitePath, common.LogConsumeEnabled
	oldLimits, oldOptions := siteModelTokenLimits.Load(), common.OptionMap
	t.Cleanup(func() {
		DB, common.SQLitePath, common.LogConsumeEnabled = oldDB, oldPath, oldLog
		common.OptionMap = oldOptions
		siteModelTokenLimits.Store(oldLimits)
		restoreDailyTokenSettings(t, settings)
	})
	common.OptionMap = make(map[string]string)
	common.UserDailyTokenLimitEnabled, common.SiteDailyTokenLimitEnabled = false, false
	common.LogConsumeEnabled = false // The shared budget must not rely on log retention.
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			if dialect == "sqlite" {
				dsn = "local"
				common.SQLitePath = ":memory:"
			} else if dsn == "" {
				t.Skip("test database DSN is not configured")
			}
			t.Setenv("MODEL_LIMIT_TEST_DSN", dsn)
			db, _, err := chooseDB("MODEL_LIMIT_TEST_DSN", false)
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
			if dialect == "sqlite" {
				sqlDB.SetMaxOpenConns(1)
			}
			db.Config.NamingStrategy = schema.NamingStrategy{TablePrefix: "limit_test_"}
			require.NoError(t, db.AutoMigrate(&siteModelTokenWindow{}, &Log{}, &User{}))
			tx := db.Begin()
			require.NoError(t, tx.Error)
			oldLogDB := LOG_DB
			DB = tx
			LOG_DB = tx
			t.Cleanup(func() {
				LOG_DB = oldLogDB
				assert.NoError(t, tx.Rollback().Error)
			})
			const config = `[{"model":" A ","limit":100},{"model":"b","limit":1}]`
			require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, config))
			start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
			end := start.Add(24 * time.Hour)
			assertStatuses := func(at time.Time, want []SiteModelTokenLimitStatus) {
				t.Helper()
				got, err := ListSiteModelTokenLimitStatuses(t.Context(), at)
				require.NoError(t, err)
				require.Equal(t, want, got)
			}
			assertStatuses(start, []SiteModelTokenLimitStatus{
				{Model: "A", Limit: 100},
				{Model: "b", Limit: 1},
			})
			request := func(name string, at, wantReset time.Time) *gin.Context {
				t.Helper()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
				reset, err := CheckSiteModelTokenLimit(c, name, at)
				require.NoError(t, err)
				require.True(t, reset.Equal(wantReset), "%s at %s: reset %s, want %s", name, at, reset, wantReset)
				return c
			}
			var allowed time.Time
			first := request("a@effort:high", start, allowed)
			second := request("A", start.Add(time.Hour), allowed)
			late := request("a", start.Add(2*time.Hour), allowed)
			canceled, cancel := context.WithCancel(t.Context())
			cancel()
			first.Request = first.Request.WithContext(canceled)
			// A disconnect after consumption must not discard already reported usage.
			var wg sync.WaitGroup
			wg.Go(func() { RecordConsumeLog(first, 1, RecordConsumeLogParams{PromptTokens: 30, CompletionTokens: 10}) })
			wg.Go(func() { RecordConsumeLog(second, 2, RecordConsumeLogParams{PromptTokens: 50, CompletionTokens: 10}) })
			wg.Wait()
			request("a", start.Add(14*time.Hour), end) // Local midnight cannot reset the model.
			assertStatuses(start.Add(14*time.Hour), []SiteModelTokenLimitStatus{
				{Model: "A", Limit: 100, UsedTokens: 100, StartedAt: start.UnixMilli(), ResetAt: end.UnixMilli(), Limited: true},
				{Model: "b", Limit: 1},
			})
			request("other", start.Add(15*time.Hour), allowed)
			b := request("b", start.Add(16*time.Hour), allowed)
			RecordConsumeLog(b, 1, RecordConsumeLogParams{CompletionTokens: 1})
			require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, `[{"model":"a","limit":101}]`))
			assertStatuses(start.Add(17*time.Hour), []SiteModelTokenLimitStatus{
				{Model: "a", Limit: 101, UsedTokens: 100, StartedAt: start.UnixMilli(), ResetAt: end.UnixMilli(), Limited: false},
			})
			request("a", start.Add(17*time.Hour), allowed)
			require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, `[{"model":"a","limit":50}]`))
			assertStatuses(start.Add(17*time.Hour), []SiteModelTokenLimitStatus{
				{Model: "a", Limit: 50, UsedTokens: 100, StartedAt: start.UnixMilli(), ResetAt: end.UnixMilli(), Limited: true},
			})
			require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, config))
			request("a", end.Add(-time.Millisecond), end)
			// Adjusting usage mid-window preserves started_at and updates enforcement immediately.
			adjusted, err := UpdateSiteModelTokenLimitUsedTokens(t.Context(), " A ", 60, end.Add(-time.Millisecond))
			require.NoError(t, err)
			require.Equal(t, &SiteModelTokenLimitStatus{
				Model: "A", Limit: 100, UsedTokens: 60, StartedAt: start.UnixMilli(), ResetAt: end.UnixMilli(), Limited: false,
			}, adjusted)
			request("a", end.Add(-time.Millisecond), allowed)
			adjusted, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", 100, end.Add(-time.Millisecond))
			require.NoError(t, err)
			require.True(t, adjusted.Limited)
			require.Equal(t, start.UnixMilli(), adjusted.StartedAt)
			request("a", end.Add(-time.Millisecond), end)
			// Adjusting an expired window to 0 stays inactive.
			adjusted, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", 0, end)
			require.NoError(t, err)
			require.Equal(t, &SiteModelTokenLimitStatus{Model: "A", Limit: 100}, adjusted)
			assertStatuses(end, []SiteModelTokenLimitStatus{
				{Model: "A", Limit: 100},
				{Model: "b", Limit: 1, UsedTokens: 1, StartedAt: start.Add(16 * time.Hour).UnixMilli(), ResetAt: end.Add(16 * time.Hour).UnixMilli(), Limited: true},
			})
			// Adjusting an expired window to a positive value opens a fresh 24h window.
			adjusted, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", 25, end)
			require.NoError(t, err)
			require.Equal(t, &SiteModelTokenLimitStatus{
				Model: "A", Limit: 100, UsedTokens: 25, StartedAt: end.UnixMilli(), ResetAt: end.Add(24 * time.Hour).UnixMilli(), Limited: false,
			}, adjusted)
			_, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "missing", 1, end)
			assert.ErrorIs(t, err, ErrSiteModelTokenLimitNotFound)
			_, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", -1, end)
			assert.ErrorIs(t, err, ErrInvalidSiteModelTokenUsedValue)
			_, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", maxModelTokenLimit+1, end)
			assert.ErrorIs(t, err, ErrInvalidSiteModelTokenUsedValue)
			// Adjusting reset_at on an active window preserves used_tokens and moves started_at.
			customReset := end.Add(-4 * time.Hour)
			adjusted, err = UpdateSiteModelTokenLimitResetAt(t.Context(), " A ", customReset.UnixMilli(), end.Add(-12*time.Hour))
			require.NoError(t, err)
			require.Equal(t, &SiteModelTokenLimitStatus{
				Model:      "A",
				Limit:      100,
				UsedTokens: 25,
				StartedAt:  customReset.Add(-24 * time.Hour).UnixMilli(),
				ResetAt:    customReset.UnixMilli(),
				Limited:    false,
			}, adjusted)
			// Adjusting reset_at on an expired window activates a fresh window with used_tokens=0.
			nextReset := end.Add(18 * time.Hour)
			adjusted, err = UpdateSiteModelTokenLimitResetAt(t.Context(), "a", nextReset.UnixMilli(), end)
			require.NoError(t, err)
			require.Equal(t, &SiteModelTokenLimitStatus{
				Model:      "A",
				Limit:      100,
				UsedTokens: 0,
				StartedAt:  nextReset.Add(-24 * time.Hour).UnixMilli(),
				ResetAt:    nextReset.UnixMilli(),
				Limited:    false,
			}, adjusted)
			_, err = UpdateSiteModelTokenLimitResetAt(t.Context(), "missing", nextReset.UnixMilli(), end)
			assert.ErrorIs(t, err, ErrSiteModelTokenLimitNotFound)
			_, err = UpdateSiteModelTokenLimitResetAt(t.Context(), "a", end.UnixMilli(), end)
			assert.ErrorIs(t, err, ErrInvalidSiteModelTokenResetTime)
			_, err = UpdateSiteModelTokenLimitResetAt(t.Context(), "a", end.Add(24*time.Hour+time.Second).UnixMilli(), end)
			assert.ErrorIs(t, err, ErrInvalidSiteModelTokenResetTime)
			// Restore window state for the subsequent lifecycle assertions.
			_, err = UpdateSiteModelTokenLimitResetAt(t.Context(), "a", end.Add(24*time.Hour).UnixMilli(), end)
			require.NoError(t, err)
			// Active window reset to 0 keeps started_at; late stream still settles against original window.
			adjusted, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "a", 0, end)
			require.NoError(t, err)
			require.Equal(t, end.UnixMilli(), adjusted.StartedAt)
			require.EqualValues(t, 0, adjusted.UsedTokens)
			request("a", end, allowed)
			RecordConsumeLog(late, 2, RecordConsumeLogParams{PromptTokens: 100})
			request("a", end.Add(time.Second), allowed)
			request("b", end, end.Add(16*time.Hour))
			// If the model goes idle, the next request starts a fresh full day.
			next := end.Add(48*time.Hour + 3*time.Minute)
			third := request("a", next, allowed)
			RecordConsumeLog(third, 3, RecordConsumeLogParams{PromptTokens: 100})
			request("a", next.Add(time.Minute), next.Add(24*time.Hour))
			// Verify daily usage summary SQL across SQLite/MySQL/PostgreSQL.
			common.LogConsumeEnabled = true
			require.NoError(t, tx.Create(&User{Id: 42, Username: "alice", DisplayName: "Alice", Password: "password123", AffCode: "alice42"}).Error)
			require.NoError(t, tx.Create(&Log{UserId: 42, Type: LogTypeConsume, CreatedAt: time.Now().Unix(), PromptTokens: 12, CompletionTokens: 8}).Error)
			summary, err := GetDailyTokenUsageSummary(t.Context(), time.Now())
			require.NoError(t, err)
			require.EqualValues(t, 20, summary.SiteUsed)
			require.Equal(t, []DailyTokenUserUsage{{UserID: 42, Username: "alice", DisplayName: "Alice", UsedTokens: 20}}, summary.Users)
			// Verify per-user daily model token status SQL across SQLite/MySQL/PostgreSQL.
			require.NoError(t, updateOptionMap(userModelDailyTokenLimitsOption, `[{"model":"kimi-test","limit":50}]`))
			require.NoError(t, tx.Create(&Log{UserId: 42, ModelName: "kimi-test@effort:high", Type: LogTypeConsume, CreatedAt: time.Now().Unix(), PromptTokens: 30, CompletionTokens: 25}).Error)
			userModelStatuses, err := GetUserModelDailyTokenLimitStatuses(t.Context(), time.Now())
			require.NoError(t, err)
			require.Len(t, userModelStatuses, 1)
			assert.Equal(t, "kimi-test", userModelStatuses[0].Model)
			assert.EqualValues(t, 50, userModelStatuses[0].Limit)
			assert.Equal(t, 1, userModelStatuses[0].ActiveUsers)
			assert.Equal(t, 1, userModelStatuses[0].LimitedUsers)
			require.Equal(t, []UserModelDailyTokenUserUsage{{UserID: 42, Username: "alice", DisplayName: "Alice", UsedTokens: 55, Limited: true}}, userModelStatuses[0].Users)
			require.NoError(t, updateOptionMap(userModelDailyTokenLimitsOption, `[]`))
			common.LogConsumeEnabled = false
			// Fail closed if a configured counter cannot be read. An unlisted
			// model still works without consulting the database.
			_, err = CheckSiteModelTokenLimit(first, "a", next)
			assert.ErrorIs(t, err, context.Canceled)
			_, err = ListSiteModelTokenLimitStatuses(canceled, next)
			assert.ErrorIs(t, err, context.Canceled)
			_, err = CheckSiteModelTokenLimit(first, "other", next)
			assert.NoError(t, err)
			require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, `[]`))
			request("a", next.Add(time.Minute), allowed)
			assertStatuses(next.Add(time.Minute), []SiteModelTokenLimitStatus{})
		})
	}
}

func TestDailyTokenUsageBackfillsFromLogs(t *testing.T) {
	settings := saveDailyTokenSettings()
	previousDB, previousLogDB, previousLogEnabled := DB, LOG_DB, common.LogConsumeEnabled
	t.Cleanup(func() {
		restoreDailyTokenSettings(t, settings)
		DB = previousDB
		LOG_DB = previousLogDB
		common.LogConsumeEnabled = previousLogEnabled
		dailyTokenState.Lock()
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.siteDate = ""
		dailyTokenState.siteLoaded = false
		dailyTokenState.Unlock()
	})

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&Log{}, &User{}))
	DB = db
	LOG_DB = db
	common.LogConsumeEnabled = true

	require.NoError(t, db.Create(&[]User{
		{Id: 42, Username: "alice", DisplayName: "Alice", Password: "password123", AffCode: "alice42"},
		{Id: 43, Username: "bob", Password: "password123", AffCode: "bob43"},
	}).Error)

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	dayEnd := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
	entries := []Log{
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayStart, PromptTokens: 60, CompletionTokens: 10},
		{UserId: 42, Type: LogTypeConsume, CreatedAt: dayEnd - 1, PromptTokens: 30, CompletionTokens: 10},
		{UserId: 43, Type: LogTypeConsume, CreatedAt: dayStart + 10, PromptTokens: 80, CompletionTokens: 10},
		{UserId: 44, Type: LogTypeConsume, CreatedAt: dayStart + 12, PromptTokens: 15, CompletionTokens: 0},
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
	require.NoError(t, common.SetUserDailyTokenLimitExemptions("42"))

	resetState := func() {
		dailyTokenState.Lock()
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.siteDate = ""
		dailyTokenState.siteLoaded = false
		dailyTokenState.Unlock()
	}

	resetState()
	LoadDailyTokenUsage()
	assert.EqualValues(t, 110, dailyTokenState.users[42])
	assert.EqualValues(t, 90, dailyTokenState.users[43])
	assert.EqualValues(t, 15, dailyTokenState.users[44])
	assert.EqualValues(t, 215, dailyTokenState.site)

	// Summary includes profiles, deleted-user fallback, exemption, and pool limit state.
	common.UserDailyTokenLimit = 90
	summary, err := GetDailyTokenUsageSummary(t.Context(), now)
	require.NoError(t, err)
	assert.Equal(t, now.Format("2006-01-02"), summary.Date)
	assert.Equal(t, dayEnd*1000, summary.ResetAt)
	assert.EqualValues(t, 215, summary.SiteUsed)
	assert.True(t, summary.SiteLimited)
	assert.Equal(t, 3, summary.ActiveUsers)
	assert.Equal(t, 1, summary.LimitedUsers)
	assert.Equal(t, []DailyTokenUserUsage{
		{UserID: 42, Username: "alice", DisplayName: "Alice", UsedTokens: 110, Exempt: true, Limited: false},
		{UserID: 43, Username: "bob", UsedTokens: 90, Exempt: false, Limited: true},
		{UserID: 44, UsedTokens: 15, Exempt: false, Limited: false},
	}, summary.Users)

	// When site pool limit is disabled, logs still supply live pool usage.
	common.SiteDailyTokenLimitEnabled = false
	common.UserDailyTokenLimit = 100
	require.NoError(t, common.SetUserDailyTokenLimitExemptions(""))
	summary, err = GetDailyTokenUsageSummary(t.Context(), now)
	require.NoError(t, err)
	assert.EqualValues(t, 215, summary.SiteUsed)
	assert.False(t, summary.SiteLimited)
	assert.Equal(t, 1, summary.LimitedUsers)

	// When consume logs are disabled, fall back to in-memory counters.
	common.LogConsumeEnabled = false
	summary, err = GetDailyTokenUsageSummary(t.Context(), now)
	require.NoError(t, err)
	assert.EqualValues(t, 215, summary.SiteUsed)
	assert.Equal(t, 3, summary.ActiveUsers)
	common.LogConsumeEnabled = true
	common.SiteDailyTokenLimitEnabled = true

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
	assert.EqualValues(t, 225, dailyTokenState.site)

	// Crossing midnight after startup clears counters without re-reading DB.
	dailyTokenState.Lock()
	dailyTokenState.date = "2000-01-01"
	dailyTokenState.siteDate = "2000-01-01"
	dailyTokenState.Unlock()
	recordDailyTokenUsage(42, 1, 1)
	assert.EqualValues(t, 2, dailyTokenState.users[42])
	assert.EqualValues(t, 2, dailyTokenState.site)
}

func TestUserModelDailyTokenLimit(t *testing.T) {
	settings := saveDailyTokenSettings()
	previousDB, previousLogDB, previousLogEnabled := DB, LOG_DB, common.LogConsumeEnabled
	oldRules, oldOptions := userModelDailyTokenRules.Load(), common.OptionMap
	oldExempt := common.UserModelDailyTokenLimitExemptions
	resetState := func() {
		userModelDailyState.Lock()
		userModelDailyState.date = ""
		userModelDailyState.loaded = false
		userModelDailyState.rulesDirty = false
		userModelDailyState.usage = make(map[int]map[string]int64)
		userModelDailyState.Unlock()
	}
	t.Cleanup(func() {
		restoreDailyTokenSettings(t, settings)
		DB, LOG_DB, common.LogConsumeEnabled = previousDB, previousLogDB, previousLogEnabled
		common.OptionMap = oldOptions
		userModelDailyTokenRules.Store(oldRules)
		common.UserModelDailyTokenLimitExemptions = oldExempt
		require.NoError(t, common.SetUserModelDailyTokenLimitExemptions(oldExempt))
		resetState()
	})

	common.OptionMap = make(map[string]string)
	common.RedisEnabled = false
	common.LogConsumeEnabled = true
	require.NoError(t, common.SetUserModelDailyTokenLimitExemptions(""))
	resetState()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&Log{}, &User{}))
	DB, LOG_DB = db, db

	require.NoError(t, db.Create(&[]User{
		{Id: 1, Username: "root", DisplayName: "Admin", Password: "password123", AffCode: "root1"},
		{Id: 42, Username: "alice", DisplayName: "Alice", Password: "password123", AffCode: "alice42"},
		{Id: 43, Username: "bob", Password: "password123", AffCode: "bob43"},
	}).Error)

	current := time.Now()
	now := time.Date(current.Year(), current.Month(), current.Day(), 12, 0, 0, 0, current.Location())
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	require.NoError(t, db.Create(&[]Log{
		{UserId: 42, ModelName: "kimi-k3.2@effort:high", Type: LogTypeConsume, CreatedAt: dayStart + 10, PromptTokens: 60, CompletionTokens: 10},
		{UserId: 42, ModelName: "kimi-k3.2", Type: LogTypeConsume, CreatedAt: dayStart - 1, PromptTokens: 500},
		{UserId: 43, ModelName: "kimi-k3.2", Type: LogTypeConsume, CreatedAt: dayStart + 20, PromptTokens: 40},
		{UserId: 1, ModelName: "kimi-k3.2", Type: LogTypeConsume, CreatedAt: dayStart + 30, PromptTokens: 120},
		{UserId: 42, ModelName: "other", Type: LogTypeConsume, CreatedAt: dayStart + 40, PromptTokens: 999},
	}).Error)

	require.NoError(t, updateOptionMap(userModelDailyTokenLimitsOption, `[{"model":"Kimi-K3.2","limit":100}]`))
	require.NoError(t, updateOptionMap("UserModelDailyTokenLimitExemptions", "1"))

	makeCtx := func(uid int) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("id", uid)
		return c
	}

	// Adding a rule mid-day backfills earlier consume logs.
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(1), "kimi-k3.2", now), "exempt user bypasses limit")
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(42), "KIMI-K3.2", now))
	c42 := makeCtx(42)
	assert.Empty(t, CheckUserModelDailyTokenLimit(c42, "kimi-k3.2@effort:low", now))
	assert.Empty(t, CheckUserModelDailyTokenLimit(nil, "kimi-k3.2", now))

	// Live recording pushes only user 42 on kimi-k3.2 over the cap; other models and users continue.
	recordUserModelDailyTokenUsage(c42, 42, "upstream-alias", 20, 10)
	assert.Equal(t, "Kimi-K3.2", CheckUserModelDailyTokenLimit(makeCtx(42), "kimi-k3.2", now))
	assert.Equal(t, "Kimi-K3.2", CheckUserModelDailyTokenLimit(makeCtx(42), "kimi-k3.2@effort:high", now))
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(42), "other", now))
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(43), "kimi-k3.2", now))

	// Status merges logs and live counters, flags exempt and limited users accurately.
	statuses, err := GetUserModelDailyTokenLimitStatuses(t.Context(), now)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.Equal(t, "Kimi-K3.2", statuses[0].Model)
	assert.Equal(t, 3, statuses[0].ActiveUsers)
	assert.Equal(t, 1, statuses[0].LimitedUsers)
	assert.Equal(t, []UserModelDailyTokenUserUsage{
		{UserID: 1, Username: "root", DisplayName: "Admin", UsedTokens: 120, Exempt: true, Limited: false},
		{UserID: 42, Username: "alice", DisplayName: "Alice", UsedTokens: 100, Exempt: false, Limited: true},
		{UserID: 43, Username: "bob", UsedTokens: 40, Exempt: false, Limited: false},
	}, statuses[0].Users)

	// Disabling consume logs keeps live in-memory counters intact.
	common.LogConsumeEnabled = false
	statuses, err = GetUserModelDailyTokenLimitStatuses(t.Context(), now)
	require.NoError(t, err)
	assert.Equal(t, 3, statuses[0].ActiveUsers)

	// Next local day resets counters.
	tomorrow := now.Add(24 * time.Hour)
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(42), "kimi-k3.2", tomorrow))

	// Redis mode tracks and enforces per-user per-model keys independently.
	server := miniredis.RunT(t)
	defer server.Close()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	common.RDB = client
	common.RedisEnabled = true
	cRedis := makeCtx(42)
	assert.Empty(t, CheckUserModelDailyTokenLimit(cRedis, "kimi-k3.2", now))
	recordUserModelDailyTokenUsage(cRedis, 42, "kimi-k3.2", 80, 20)
	redisVal, err := server.Get(dailyUserModelTokenKey(time.Now().Format("2006-01-02"), 42, "kimi-k3.2"))
	require.NoError(t, err)
	assert.Equal(t, "100", redisVal)
	assert.Equal(t, "Kimi-K3.2", CheckUserModelDailyTokenLimit(makeCtx(42), "kimi-k3.2", time.Now()))
	assert.Empty(t, CheckUserModelDailyTokenLimit(makeCtx(43), "kimi-k3.2", time.Now()))
}

func TestUserTokenLimitsOverview(t *testing.T) {
	settings := saveDailyTokenSettings()
	previousDB, previousLogDB, previousLogEnabled := DB, LOG_DB, common.LogConsumeEnabled
	oldSiteLimits, oldUserRules, oldOptions := siteModelTokenLimits.Load(), userModelDailyTokenRules.Load(), common.OptionMap
	oldUserModelExempt := common.UserModelDailyTokenLimitExemptions
	oldDisplay := common.UserTokenLimitsDisplayEnabled
	resetStates := func() {
		dailyTokenState.Lock()
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.siteDate = ""
		dailyTokenState.siteLoaded = false
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.Unlock()
		userModelDailyState.Lock()
		userModelDailyState.date = ""
		userModelDailyState.loaded = false
		userModelDailyState.rulesDirty = false
		userModelDailyState.usage = make(map[int]map[string]int64)
		userModelDailyState.Unlock()
	}
	t.Cleanup(func() {
		restoreDailyTokenSettings(t, settings)
		DB, LOG_DB, common.LogConsumeEnabled = previousDB, previousLogDB, previousLogEnabled
		common.OptionMap = oldOptions
		siteModelTokenLimits.Store(oldSiteLimits)
		userModelDailyTokenRules.Store(oldUserRules)
		common.UserModelDailyTokenLimitExemptions = oldUserModelExempt
		require.NoError(t, common.SetUserModelDailyTokenLimitExemptions(oldUserModelExempt))
		common.UserTokenLimitsDisplayEnabled = oldDisplay
		resetStates()
	})

	common.OptionMap = make(map[string]string)
	common.RedisEnabled = false
	common.LogConsumeEnabled = true
	resetStates()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&siteModelTokenWindow{}, &Log{}, &User{}))
	DB, LOG_DB = db, db

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	dayEnd := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).UnixMilli()

	require.NoError(t, db.Create(&[]Log{
		{UserId: 42, ModelName: "kimi-k3.2", Type: LogTypeConsume, CreatedAt: dayStart + 10, PromptTokens: 70, CompletionTokens: 10},
		{UserId: 43, ModelName: "kimi-k3.2", Type: LogTypeConsume, CreatedAt: dayStart + 20, PromptTokens: 90, CompletionTokens: 30},
	}).Error)

	common.UserDailyTokenLimitEnabled = true
	common.UserDailyTokenLimit = 100
	common.SiteDailyTokenLimitEnabled = true
	common.SiteDailyTokenLimit = 250
	require.NoError(t, common.SetUserDailyTokenLimitExemptions("1"))
	require.NoError(t, updateOptionMap(userModelDailyTokenLimitsOption, `[{"model":"kimi-k3.2","limit":100}]`))
	require.NoError(t, updateOptionMap("UserModelDailyTokenLimitExemptions", "1"))
	require.NoError(t, updateOptionMap(siteModelTokenLimitsOption, `[{"model":"kimi-k3.2","limit":500}]`))
	_, err = UpdateSiteModelTokenLimitUsedTokens(t.Context(), "kimi-k3.2", 320, now)
	require.NoError(t, err)

	// Disabled by default: hides all limit details.
	common.UserTokenLimitsDisplayEnabled = false
	disabledView, err := GetUserTokenLimitsOverview(t.Context(), 42, now)
	require.NoError(t, err)
	assert.False(t, disabledView.Enabled)
	assert.Empty(t, disabledView.UserModels)
	assert.Empty(t, disabledView.SiteModels)

	// Enabled: returns caller's own usage, remaining tokens, and site pools without leaking other users.
	require.NoError(t, updateOptionMap("UserTokenLimitsDisplayEnabled", "true"))
	aliceView, err := GetUserTokenLimitsOverview(t.Context(), 42, now)
	require.NoError(t, err)
	assert.True(t, aliceView.Enabled)
	assert.Equal(t, dayEnd, aliceView.ResetAt)
	assert.Equal(t, UserDailyTokenLimitView{
		Enabled: true, Limit: 100, UsedTokens: 80, RemainingTokens: 20, Exempt: false, Limited: false, ResetAt: dayEnd,
	}, aliceView.UserDaily)
	assert.Equal(t, SiteDailyTokenLimitView{
		Enabled: true, Limit: 250, UsedTokens: 200, RemainingTokens: 50, Limited: false, ResetAt: dayEnd,
	}, aliceView.SiteDaily)
	require.Len(t, aliceView.UserModels, 1)
	assert.Equal(t, UserModelDailyTokenLimitView{
		Model: "kimi-k3.2", Limit: 100, UsedTokens: 80, RemainingTokens: 20, Exempt: false, Limited: false, ResetAt: dayEnd,
	}, aliceView.UserModels[0])
	require.Len(t, aliceView.SiteModels, 1)
	assert.EqualValues(t, 320, aliceView.SiteModels[0].UsedTokens)
	assert.EqualValues(t, 180, aliceView.SiteModels[0].RemainingTokens)
	assert.False(t, aliceView.SiteModels[0].Limited)

	// User 43 sees their own limited state (remaining clamped to 0).
	bobView, err := GetUserTokenLimitsOverview(t.Context(), 43, now)
	require.NoError(t, err)
	assert.EqualValues(t, 120, bobView.UserDaily.UsedTokens)
	assert.EqualValues(t, 0, bobView.UserDaily.RemainingTokens)
	assert.True(t, bobView.UserDaily.Limited)
	require.Len(t, bobView.UserModels, 1)
	assert.EqualValues(t, 120, bobView.UserModels[0].UsedTokens)
	assert.EqualValues(t, 0, bobView.UserModels[0].RemainingTokens)
	assert.True(t, bobView.UserModels[0].Limited)

	// Exempt user is flagged exempt and never limited.
	adminView, err := GetUserTokenLimitsOverview(t.Context(), 1, now)
	require.NoError(t, err)
	assert.True(t, adminView.UserDaily.Exempt)
	assert.False(t, adminView.UserDaily.Limited)
	require.Len(t, adminView.UserModels, 1)
	assert.True(t, adminView.UserModels[0].Exempt)
	assert.False(t, adminView.UserModels[0].Limited)
}

func TestDailyResetTimeValidationAndCycleBounds(t *testing.T) {
	settings := saveDailyTokenSettings()
	oldDB, oldLogDB, oldLogEnabled := DB, LOG_DB, common.LogConsumeEnabled
	oldOptions, oldRules := common.OptionMap, userModelDailyTokenRules.Load()
	t.Cleanup(func() {
		restoreDailyTokenSettings(t, settings)
		DB, LOG_DB, common.LogConsumeEnabled = oldDB, oldLogDB, oldLogEnabled
		common.OptionMap = oldOptions
		userModelDailyTokenRules.Store(oldRules)
		dailyTokenState.Lock()
		dailyTokenState.date = ""
		dailyTokenState.loaded = false
		dailyTokenState.siteDate = ""
		dailyTokenState.siteLoaded = false
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
		dailyTokenState.Unlock()
		userModelDailyState.Lock()
		userModelDailyState.date = ""
		userModelDailyState.loaded = false
		userModelDailyState.rulesDirty = false
		userModelDailyState.usage = make(map[int]map[string]int64)
		userModelDailyState.Unlock()
	})

	for _, valid := range []string{"", "00:00", "08:00", "23:59"} {
		assert.NoError(t, validateOptionValue("UserDailyTokenResetTime", valid), valid)
		assert.NoError(t, validateOptionValue("SiteDailyTokenResetTime", valid), valid)
		assert.NoError(t, validateOptionValue("UserModelDailyTokenResetTime", valid), valid)
	}
	for _, invalid := range []string{"8:00", "24:00", "12:60", "ab:cd", "08:00:00"} {
		assert.Error(t, validateOptionValue("UserDailyTokenResetTime", invalid), invalid)
	}

	loc := time.FixedZone("CST", 8*3600)
	before := time.Date(2026, 12, 30, 7, 59, 0, 0, loc)
	key, start, end := common.DailyCycleBounds(before, "08:00")
	assert.Equal(t, "2026-12-29@08:00", key)
	assert.Equal(t, time.Date(2026, 12, 29, 8, 0, 0, 0, loc), start)
	assert.Equal(t, time.Date(2026, 12, 30, 8, 0, 0, 0, loc), end)

	at := time.Date(2026, 12, 30, 8, 0, 0, 0, loc)
	key, start, end = common.DailyCycleBounds(at, "08:00")
	assert.Equal(t, "2026-12-30@08:00", key)
	assert.Equal(t, at, start)
	assert.Equal(t, time.Date(2026, 12, 31, 8, 0, 0, 0, loc), end)

	midKey, _, _ := common.DailyCycleBounds(at, "00:00")
	assert.Equal(t, "2026-12-30", midKey)

	// Independent reset times filter logs per cycle accurately.
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&siteModelTokenWindow{}, &Log{}, &User{}))
	DB, LOG_DB = db, db
	common.OptionMap = make(map[string]string)
	common.RedisEnabled = false
	common.LogConsumeEnabled = true
	common.UserDailyTokenLimitEnabled = true
	common.UserDailyTokenLimit = 100
	common.SiteDailyTokenLimitEnabled = true
	common.SiteDailyTokenLimit = 500
	common.UserTokenLimitsDisplayEnabled = true

	require.NoError(t, db.Create(&User{Id: 42, Username: "alice", Password: "password123", AffCode: "alice42"}).Error)
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, loc)
	require.NoError(t, db.Create(&[]Log{
		{UserId: 42, ModelName: "m-a", Type: LogTypeConsume, CreatedAt: time.Date(2026, 12, 30, 7, 30, 0, 0, loc).Unix(), PromptTokens: 100},
		{UserId: 42, ModelName: "m-a", Type: LogTypeConsume, CreatedAt: time.Date(2026, 12, 30, 8, 30, 0, 0, loc).Unix(), PromptTokens: 30},
	}).Error)

	require.NoError(t, updateOptionMap("UserDailyTokenResetTime", "08:00"))
	require.NoError(t, updateOptionMap("SiteDailyTokenResetTime", "00:00"))
	require.NoError(t, updateOptionMap("UserModelDailyTokenResetTime", "08:00"))
	require.NoError(t, updateOptionMap(userModelDailyTokenLimitsOption, `[{"model":"m-a","limit":50}]`))

	summary, err := GetDailyTokenUsageSummary(t.Context(), now)
	require.NoError(t, err)
	assert.Equal(t, "08:00", summary.UserResetTime)
	assert.Equal(t, "00:00", summary.SiteResetTime)
	assert.Equal(t, time.Date(2026, 12, 31, 8, 0, 0, 0, loc).UnixMilli(), summary.UserResetAt)
	assert.Equal(t, time.Date(2026, 12, 31, 0, 0, 0, 0, loc).UnixMilli(), summary.ResetAt)
	assert.EqualValues(t, 130, summary.SiteUsed)
	require.Equal(t, []DailyTokenUserUsage{{UserID: 42, Username: "alice", UsedTokens: 30}}, summary.Users)

	statuses, err := GetUserModelDailyTokenLimitStatuses(t.Context(), now)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.Equal(t, "08:00", statuses[0].ResetTime)
	assert.Equal(t, time.Date(2026, 12, 31, 8, 0, 0, 0, loc).UnixMilli(), statuses[0].ResetAt)
	require.Equal(t, []UserModelDailyTokenUserUsage{{UserID: 42, Username: "alice", UsedTokens: 30}}, statuses[0].Users)
}
