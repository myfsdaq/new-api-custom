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
	date  string
	users map[int]int64
	site  int64
}{users: make(map[int]int64)}

func dailyTokenDate() string { return time.Now().Format("2006-01-02") }

func dailyUserTokenKey(date string, userId int) string {
	return "userDailyTokenLimit:" + date + ":" + strconv.Itoa(userId)
}

const dailySiteTokenKey = "siteDailyTokenLimit:"

func resetDailyTokenStateLocked(date string) {
	if dailyTokenState.date != date {
		dailyTokenState.date = date
		dailyTokenState.users = make(map[int]int64)
		dailyTokenState.site = 0
	}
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
	resetDailyTokenStateLocked(date)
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
	resetDailyTokenStateLocked(date)
	if common.UserDailyTokenLimitEnabled && userId > 0 {
		dailyTokenState.users[userId] = addDailyTokens(dailyTokenState.users[userId], tokens)
	}
	if common.SiteDailyTokenLimitEnabled {
		dailyTokenState.site = addDailyTokens(dailyTokenState.site, tokens)
	}
}
