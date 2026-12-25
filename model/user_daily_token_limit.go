package model

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/go-redis/redis/v8"
)

const (
	maxDailyTokenUsageUsers   = 500
	dailyTokenUserLookupBatch = 500
)

// DailyTokenUserUsage holds one user's token consumption for the current local day.
type DailyTokenUserUsage struct {
	UserID      int    `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UsedTokens  int64  `json:"used_tokens"`
	Exempt      bool   `json:"exempt"`
	Limited     bool   `json:"limited"`
}

// DailyTokenUsageSummary exposes today's per-user and site-wide token pool usage.
type DailyTokenUsageSummary struct {
	Date         string                `json:"date"`
	ResetAt      int64                 `json:"reset_at"`
	UserEnabled  bool                  `json:"user_enabled"`
	UserLimit    int64                 `json:"user_limit"`
	SiteEnabled  bool                  `json:"site_enabled"`
	SiteLimit    int64                 `json:"site_limit"`
	SiteUsed     int64                 `json:"site_used"`
	SiteLimited  bool                  `json:"site_limited"`
	ActiveUsers  int                   `json:"active_users"`
	LimitedUsers int                   `json:"limited_users"`
	Users        []DailyTokenUserUsage `json:"users"`
}

var dailyTokenState = struct {
	sync.Mutex
	date   string
	loaded bool
	users  map[int]int64
	site   int64
}{users: make(map[int]int64)}

func dailyTokenDate() string { return time.Now().Format("2006-01-02") }

func dailyUserTokenKey(date string, userId int) string {
	return "userDailyTokenLimit:" + date + ":" + strconv.Itoa(userId)
}

const dailySiteTokenKey = "siteDailyTokenLimit:"

func queryDailyTokenUsageFromLogs(ctx context.Context, now time.Time) (map[int]int64, int64, error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	dayEnd := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
	var rows []struct {
		UserId           int
		PromptTokens     int64
		CompletionTokens int64
	}
	err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Select("user_id, COALESCE(sum(prompt_tokens), 0) AS prompt_tokens, COALESCE(sum(completion_tokens), 0) AS completion_tokens").
		Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, dayStart, dayEnd).
		Group("user_id").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	users := make(map[int]int64, len(rows))
	var site int64
	for _, row := range rows {
		tokens := int64(0)
		if row.PromptTokens > 0 {
			tokens = row.PromptTokens
		}
		if row.CompletionTokens > 0 {
			tokens = addDailyTokens(tokens, row.CompletionTokens)
		}
		if tokens <= 0 {
			continue
		}
		if row.UserId > 0 {
			users[row.UserId] = addDailyTokens(users[row.UserId], tokens)
		}
		site = addDailyTokens(site, tokens)
	}
	return users, site, nil
}

func ensureDailyTokenStateLocked(now time.Time) {
	date := now.Format("2006-01-02")
	if dailyTokenState.loaded && dailyTokenState.date == date {
		return
	}
	needLoad := !dailyTokenState.loaded && LOG_DB != nil
	dailyTokenState.date = date
	dailyTokenState.users = make(map[int]int64)
	dailyTokenState.site = 0
	dailyTokenState.loaded = true
	if !needLoad {
		return
	}
	users, site, err := queryDailyTokenUsageFromLogs(context.Background(), now)
	if err != nil {
		common.SysError(common.LogText("failed to load daily token usage for %s: %v", date, err))
		return
	}
	dailyTokenState.users = users
	dailyTokenState.site = site
	common.SysLog(common.LogText("loaded daily token usage for %s: %d users, %d total tokens", date, len(dailyTokenState.users), dailyTokenState.site))
}

// GetDailyTokenUsageSummary returns today's per-user token usage and the
// site-wide token pool usage, combining consume logs with live limit counters.
func GetDailyTokenUsageSummary(ctx context.Context, now time.Time) (*DailyTokenUsageSummary, error) {
	date := now.Format("2006-01-02")
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	resetAt := dayStart.AddDate(0, 0, 1).UnixMilli()

	logsAvailable := LOG_DB != nil && common.LogConsumeEnabled
	userTotals := make(map[int]int64)
	var siteTotal int64
	if logsAvailable {
		var err error
		userTotals, siteTotal, err = queryDailyTokenUsageFromLogs(ctx, now)
		if err != nil {
			return nil, err
		}
	}

	if !common.RedisEnabled && (common.UserDailyTokenLimitEnabled || common.SiteDailyTokenLimitEnabled) {
		dailyTokenState.Lock()
		ensureDailyTokenStateLocked(now)
		if common.UserDailyTokenLimitEnabled {
			for uid, tokens := range dailyTokenState.users {
				if tokens > userTotals[uid] {
					userTotals[uid] = tokens
				}
			}
		}
		if common.SiteDailyTokenLimitEnabled && dailyTokenState.site > siteTotal {
			siteTotal = dailyTokenState.site
		}
		dailyTokenState.Unlock()
	} else if common.RedisEnabled && common.SiteDailyTokenLimitEnabled {
		redisSite, err := redisDailyTokens(dailySiteTokenKey + date)
		if err != nil {
			if !logsAvailable {
				return nil, err
			}
		} else if redisSite > siteTotal {
			siteTotal = redisSite
		}
	}

	var userSum int64
	limitedUsers := 0
	users := make([]DailyTokenUserUsage, 0, len(userTotals))
	for uid, used := range userTotals {
		if used <= 0 {
			continue
		}
		userSum = addDailyTokens(userSum, used)
		exempt := common.IsUserDailyTokenExempt(uid)
		limited := common.UserDailyTokenLimitEnabled && !exempt && used >= common.UserDailyTokenLimit
		if limited {
			limitedUsers++
		}
		users = append(users, DailyTokenUserUsage{
			UserID:     uid,
			UsedTokens: used,
			Exempt:     exempt,
			Limited:    limited,
		})
	}
	if userSum > siteTotal {
		siteTotal = userSum
	}

	slices.SortFunc(users, func(a, b DailyTokenUserUsage) int {
		if c := cmp.Compare(b.UsedTokens, a.UsedTokens); c != 0 {
			return c
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
	activeUsers := len(users)
	if len(users) > maxDailyTokenUsageUsers {
		users = users[:maxDailyTokenUsageUsers]
	}

	if len(users) > 0 && DB != nil {
		ids := make([]int, len(users))
		for i, u := range users {
			ids[i] = u.UserID
		}
		profiles := make(map[int]User, len(ids))
		db := DB.WithContext(ctx)
		// Batch IN lookups to stay below SQLite's historical 999 bind parameter limit.
		for start := 0; start < len(ids); start += dailyTokenUserLookupBatch {
			end := min(start+dailyTokenUserLookupBatch, len(ids))
			var found []User
			if err := db.Model(&User{}).Select("id, username, display_name").Where("id IN ?", ids[start:end]).Find(&found).Error; err != nil {
				return nil, err
			}
			for _, u := range found {
				profiles[u.Id] = u
			}
		}
		for i := range users {
			if profile, ok := profiles[users[i].UserID]; ok {
				users[i].Username = profile.Username
				users[i].DisplayName = profile.DisplayName
			}
		}
	}

	return &DailyTokenUsageSummary{
		Date:         date,
		ResetAt:      resetAt,
		UserEnabled:  common.UserDailyTokenLimitEnabled,
		UserLimit:    common.UserDailyTokenLimit,
		SiteEnabled:  common.SiteDailyTokenLimitEnabled,
		SiteLimit:    common.SiteDailyTokenLimit,
		SiteUsed:     siteTotal,
		SiteLimited:  common.SiteDailyTokenLimitEnabled && siteTotal >= common.SiteDailyTokenLimit,
		ActiveUsers:  activeUsers,
		LimitedUsers: limitedUsers,
		Users:        users,
	}, nil
}

// LoadDailyTokenUsage backfills today's in-memory daily token counters from
// consume logs when Redis is disabled so restarts do not reset limits.
func LoadDailyTokenUsage() {
	if common.RedisEnabled || (!common.UserDailyTokenLimitEnabled && !common.SiteDailyTokenLimitEnabled) {
		return
	}
	dailyTokenState.Lock()
	defer dailyTokenState.Unlock()
	ensureDailyTokenStateLocked(time.Now())
}

func addDailyTokens(current int64, tokens int64) int64 {
	if tokens > math.MaxInt64-current {
		return math.MaxInt64
	}
	return current + tokens
}

func redisDailyTokens(key string) (int64, error) {
	value, err := common.RDB.Get(context.Background(), key).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	return value, err
}

func currentDailyTokens(userId int) (int64, int64, error) {
	date := dailyTokenDate()
	if common.RedisEnabled {
		var userTokens, siteTokens int64
		var err error
		if common.UserDailyTokenLimitEnabled && userId > 0 {
			userTokens, err = redisDailyTokens(dailyUserTokenKey(date, userId))
			if err != nil {
				return 0, 0, err
			}
		}
		if common.SiteDailyTokenLimitEnabled {
			siteTokens, err = redisDailyTokens(dailySiteTokenKey + date)
			if err != nil {
				return 0, 0, err
			}
		}
		return userTokens, siteTokens, nil
	}
	dailyTokenState.Lock()
	defer dailyTokenState.Unlock()
	ensureDailyTokenStateLocked(time.Now())
	return dailyTokenState.users[userId], dailyTokenState.site, nil
}

func CheckDailyTokenLimit(userId int) (bool, string) {
	if !common.UserDailyTokenLimitEnabled && !common.SiteDailyTokenLimitEnabled {
		return true, ""
	}
	userTokens, siteTokens, err := currentDailyTokens(userId)
	if err != nil {
		common.SysLog(common.LogText("failed to read daily token usage for user %d: %v", userId, err))
		return true, ""
	}
	if common.UserDailyTokenLimitEnabled && userId > 0 && !common.IsUserDailyTokenExempt(userId) && userTokens >= common.UserDailyTokenLimit {
		return false, i18n.MsgUserDailyTokenLimitReached
	}
	if common.SiteDailyTokenLimitEnabled && siteTokens >= common.SiteDailyTokenLimit {
		return false, i18n.MsgSiteDailyTokenLimitReached
	}
	return true, ""
}

func recordDailyTokenUsage(userId int, promptTokens int, completionTokens int) {
	if !common.UserDailyTokenLimitEnabled && !common.SiteDailyTokenLimitEnabled {
		return
	}
	tokens := int64(0)
	if promptTokens > 0 {
		tokens = int64(promptTokens)
	}
	if completionTokens > 0 {
		if tokens > math.MaxInt64-int64(completionTokens) {
			tokens = math.MaxInt64
		} else {
			tokens += int64(completionTokens)
		}
	}
	if tokens <= 0 {
		return
	}
	date := dailyTokenDate()
	if common.RedisEnabled {
		ctx := context.Background()
		if common.UserDailyTokenLimitEnabled && userId > 0 {
			key := dailyUserTokenKey(date, userId)
			if err := common.RDB.IncrBy(ctx, key, tokens).Err(); err != nil {
				common.SysLog(common.LogText("failed to record daily token usage for user %d: %v", userId, err))
			} else {
				common.RDB.Expire(ctx, key, 48*time.Hour)
			}
		}
		if common.SiteDailyTokenLimitEnabled {
			key := dailySiteTokenKey + date
			if err := common.RDB.IncrBy(ctx, key, tokens).Err(); err != nil {
				common.SysLog(common.LogText("failed to record site daily token usage: %v", err))
			} else {
				common.RDB.Expire(ctx, key, 48*time.Hour)
			}
		}
		return
	}
	dailyTokenState.Lock()
	defer dailyTokenState.Unlock()
	ensureDailyTokenStateLocked(time.Now())
	if common.UserDailyTokenLimitEnabled && userId > 0 {
		dailyTokenState.users[userId] = addDailyTokens(dailyTokenState.users[userId], tokens)
	}
	if common.SiteDailyTokenLimitEnabled {
		dailyTokenState.site = addDailyTokens(dailyTokenState.site, tokens)
	}
}
