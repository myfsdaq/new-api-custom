package middleware

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
)

const userConcurrencyKeyTTL = time.Hour

var userConcurrencyCounter = struct {
	sync.Mutex
	inFlight map[int]int
}{inFlight: make(map[int]int)}

func acquireUserConcurrency(userId int, limit int) bool {
	key := fmt.Sprintf("userConcurrencyLimit:%d", userId)
	if common.RedisEnabled {
		ctx := context.Background()
		count, err := common.RDB.Incr(ctx, key).Result()
		if err != nil {
			// A counter outage must not take down the model API.
			common.SysLog(common.LogText("failed to acquire user concurrency slot for user %d: %v", userId, err))
			return true
		}
		if count > int64(limit) {
			releaseUserConcurrency(userId)
			return false
		}
		common.RDB.Expire(ctx, key, userConcurrencyKeyTTL)
		return true
	}

	userConcurrencyCounter.Lock()
	defer userConcurrencyCounter.Unlock()
	if userConcurrencyCounter.inFlight[userId] >= limit {
		return false
	}
	userConcurrencyCounter.inFlight[userId]++
	return true
}

func releaseUserConcurrency(userId int) {
	key := fmt.Sprintf("userConcurrencyLimit:%d", userId)
	if common.RedisEnabled {
		ctx := context.Background()
		count, err := common.RDB.Decr(ctx, key).Result()
		if err != nil {
			common.SysLog(common.LogText("failed to release user concurrency slot for user %d: %v", userId, err))
			return
		}
		if count <= 0 {
			common.RDB.Del(ctx, key)
		}
		return
	}

	userConcurrencyCounter.Lock()
	defer userConcurrencyCounter.Unlock()
	if userConcurrencyCounter.inFlight[userId] <= 1 {
		delete(userConcurrencyCounter.inFlight, userId)
		return
	}
	userConcurrencyCounter.inFlight[userId]--
}

// UserConcurrencyLimit enforces one in-flight request cap per UID. Exempt UIDs
// bypass it. The slot is released after streaming, errors, and client disconnects.
func UserConcurrencyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !common.UserConcurrencyLimitEnabled || common.UserConcurrencyLimitMax <= 0 {
			UserDailyTokenLimit()(c)
			return
		}
		userId := c.GetInt("id")
		if userId <= 0 || common.IsUserConcurrencyExempt(userId) {
			UserDailyTokenLimit()(c)
			return
		}
		if !acquireUserConcurrency(userId, common.UserConcurrencyLimitMax) {
			abortWithOpenAiMessage(c, http.StatusTooManyRequests, common.TranslateMessage(c, i18n.MsgUserConcurrencyLimitReached, map[string]any{"Max": common.UserConcurrencyLimitMax}))
			return
		}
		defer releaseUserConcurrency(userId)
		UserDailyTokenLimit()(c)
	}
}
