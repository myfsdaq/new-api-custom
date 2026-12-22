package model

import (
	"context"
	"errors"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/go-redis/redis/v8"
)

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
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	dayEnd := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
	var rows []struct {
		UserId           int
		PromptTokens     int64
		CompletionTokens int64
	}
	err := LOG_DB.Model(&Log{}).
		Select("user_id, COALESCE(sum(prompt_tokens), 0) AS prompt_tokens, COALESCE(sum(completion_tokens), 0) AS completion_tokens").
		Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, dayStart, dayEnd).
		Group("user_id").
		Scan(&rows).Error
	if err != nil {
		common.SysError(common.LogText("failed to load daily token usage for %s: %v", date, err))
		return
	}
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
			dailyTokenState.users[row.UserId] = addDailyTokens(dailyTokenState.users[row.UserId], tokens)
		}
		dailyTokenState.site = addDailyTokens(dailyTokenState.site, tokens)
	}
	common.SysLog(common.LogText("loaded daily token usage for %s: %d users, %d total tokens", date, len(dailyTokenState.users), dailyTokenState.site))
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
