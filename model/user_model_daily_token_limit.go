package model

import (
	"cmp"
	"context"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
)

const userModelDailyTokenLimitsOption = "UserModelDailyTokenLimits"

type userModelDailyRuleSet struct {
	rules   []siteModelTokenLimitRule
	limits  map[string]int64
	display map[string]string
}

// UserModelDailyTokenUserUsage holds one user's daily token usage for a model.
type UserModelDailyTokenUserUsage struct {
	UserID      int    `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UsedTokens  int64  `json:"used_tokens"`
	Exempt      bool   `json:"exempt"`
	Limited     bool   `json:"limited"`
}

// UserModelDailyTokenLimitStatus exposes today's per-user usage for a configured model.
type UserModelDailyTokenLimitStatus struct {
	Model        string                         `json:"model"`
	Limit        int64                          `json:"limit"`
	Date         string                         `json:"date"`
	ResetAt      int64                          `json:"reset_at"`
	ResetTime    string                         `json:"reset_time"`
	ActiveUsers  int                            `json:"active_users"`
	LimitedUsers int                            `json:"limited_users"`
	Users        []UserModelDailyTokenUserUsage `json:"users"`
}

var (
	userModelDailyTokenRules atomic.Pointer[userModelDailyRuleSet]
	userModelDailyState      = struct {
		sync.Mutex
		date       string
		loaded     bool
		rulesDirty bool
		usage      map[int]map[string]int64
	}{usage: make(map[int]map[string]int64)}
)

func buildUserModelDailyRuleSet(value string) (*userModelDailyRuleSet, error) {
	rules, err := parseSiteModelTokenLimitRules(value)
	if err != nil {
		return nil, err
	}
	limits := make(map[string]int64, len(rules))
	display := make(map[string]string, len(rules))
	for _, rule := range rules {
		limits[rule.key] = rule.limit
		display[rule.key] = rule.model
	}
	return &userModelDailyRuleSet{
		rules:   rules,
		limits:  limits,
		display: display,
	}, nil
}

func dailyUserModelTokenKey(date string, userId int, modelKey string) string {
	return "userDailyModelTokenLimit:" + date + ":" + strconv.Itoa(userId) + ":" + hex.EncodeToString(common.Sha256Raw([]byte(modelKey)))
}

func queryUserModelDailyUsageFromLogs(ctx context.Context, start time.Time, end time.Time, limits map[string]int64) (map[int]map[string]int64, error) {
	usage := make(map[int]map[string]int64)
	if len(limits) == 0 {
		return usage, nil
	}
	var rows []struct {
		UserId           int
		ModelName        string
		PromptTokens     int64
		CompletionTokens int64
	}
	err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Select("user_id, model_name, COALESCE(sum(prompt_tokens), 0) AS prompt_tokens, COALESCE(sum(completion_tokens), 0) AS completion_tokens").
		Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, start.Unix(), end.Unix()).
		Group("user_id, model_name").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.UserId <= 0 {
			continue
		}
		modelKey, limit := matchModelTokenLimitKey(limits, row.ModelName)
		if limit == 0 {
			continue
		}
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
		perUser := usage[row.UserId]
		if perUser == nil {
			perUser = make(map[string]int64)
			usage[row.UserId] = perUser
		}
		perUser[modelKey] = addDailyTokens(perUser[modelKey], tokens)
	}
	return usage, nil
}

func ensureUserModelDailyStateLocked(now time.Time, limits map[string]int64) {
	date, start, end := common.DailyCycleBounds(now, common.UserModelDailyTokenResetTime)
	if userModelDailyState.date != date {
		userModelDailyState.date = date
		userModelDailyState.usage = make(map[int]map[string]int64)
		userModelDailyState.loaded = false
		userModelDailyState.rulesDirty = false
	}
	if userModelDailyState.loaded && !userModelDailyState.rulesDirty {
		return
	}
	userModelDailyState.loaded = true
	userModelDailyState.rulesDirty = false
	if LOG_DB == nil || !common.LogConsumeEnabled || len(limits) == 0 {
		return
	}
	loaded, err := queryUserModelDailyUsageFromLogs(context.Background(), start, end, limits)
	if err != nil {
		common.SysError(common.LogText("failed to load per-user daily model token usage for %s: %v", date, err))
		return
	}
	for uid, models := range loaded {
		perUser := userModelDailyState.usage[uid]
		if perUser == nil {
			perUser = make(map[string]int64, len(models))
			userModelDailyState.usage[uid] = perUser
		}
		for modelKey, tokens := range models {
			if tokens > perUser[modelKey] {
				perUser[modelKey] = tokens
			}
		}
	}
}

// CheckUserModelDailyTokenLimit checks the requesting user's local-day budget
// for modelName. It returns the configured model display name only when rejected.
func CheckUserModelDailyTokenLimit(c *gin.Context, modelName string, now time.Time) string {
	ruleSet := userModelDailyTokenRules.Load()
	if ruleSet == nil || len(ruleSet.limits) == 0 {
		return ""
	}
	modelKey, limit := matchModelTokenLimitKey(ruleSet.limits, modelName)
	if limit == 0 {
		return ""
	}
	if c != nil {
		common.SetContextKey(c, constant.ContextKeyUserModelDailyTokenKey, modelKey)
	}
	userId := 0
	if c != nil {
		userId = c.GetInt("id")
	}
	if userId <= 0 || common.IsUserModelDailyTokenExempt(userId) {
		return ""
	}
	var used int64
	if common.RedisEnabled {
		date, _, _ := common.DailyCycleBounds(now, common.UserModelDailyTokenResetTime)
		var err error
		used, err = redisDailyTokens(dailyUserModelTokenKey(date, userId, modelKey))
		if err != nil {
			common.SysLog(common.LogText("failed to read per-user daily model token usage for user %d model %s: %v", userId, modelKey, err))
			return ""
		}
	} else {
		userModelDailyState.Lock()
		ensureUserModelDailyStateLocked(now, ruleSet.limits)
		used = userModelDailyState.usage[userId][modelKey]
		userModelDailyState.Unlock()
	}
	if used >= limit {
		return ruleSet.display[modelKey]
	}
	return ""
}

func recordUserModelDailyTokenUsage(c *gin.Context, userId int, modelName string, promptTokens int, completionTokens int) {
	if userId <= 0 {
		return
	}
	ruleSet := userModelDailyTokenRules.Load()
	modelKey := ""
	if c != nil {
		modelKey = common.GetContextKeyString(c, constant.ContextKeyUserModelDailyTokenKey)
	}
	if modelKey == "" && ruleSet != nil {
		var limit int64
		modelKey, limit = matchModelTokenLimitKey(ruleSet.limits, modelName)
		if limit == 0 {
			return
		}
	}
	if modelKey == "" {
		return
	}
	tokens := int64(0)
	if promptTokens > 0 {
		tokens = int64(promptTokens)
	}
	if completionTokens > 0 {
		tokens = addDailyTokens(tokens, int64(completionTokens))
	}
	if tokens <= 0 {
		return
	}
	now := time.Now()
	if common.RedisEnabled {
		date, _, _ := common.DailyCycleBounds(now, common.UserModelDailyTokenResetTime)
		key := dailyUserModelTokenKey(date, userId, modelKey)
		ctx := context.Background()
		if err := common.RDB.IncrBy(ctx, key, tokens).Err(); err != nil {
			common.SysLog(common.LogText("failed to record per-user daily model token usage for user %d model %s: %v", userId, modelKey, err))
		} else {
			common.RDB.Expire(ctx, key, 48*time.Hour)
		}
		return
	}
	userModelDailyState.Lock()
	var limits map[string]int64
	if ruleSet != nil {
		limits = ruleSet.limits
	}
	ensureUserModelDailyStateLocked(now, limits)
	perUser := userModelDailyState.usage[userId]
	if perUser == nil {
		perUser = make(map[string]int64)
		userModelDailyState.usage[userId] = perUser
	}
	perUser[modelKey] = addDailyTokens(perUser[modelKey], tokens)
	userModelDailyState.Unlock()
}

// GetUserModelDailyTokenLimitStatuses returns today's per-user token usage for
// every configured per-user daily model limit rule.
func GetUserModelDailyTokenLimitStatuses(ctx context.Context, now time.Time) ([]UserModelDailyTokenLimitStatus, error) {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[userModelDailyTokenLimitsOption]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return []UserModelDailyTokenLimitStatus{}, nil
	}
	ruleSet, err := buildUserModelDailyRuleSet(raw)
	if err != nil {
		return nil, err
	}
	if len(ruleSet.rules) == 0 {
		return []UserModelDailyTokenLimitStatus{}, nil
	}

	date, start, end := common.DailyCycleBounds(now, common.UserModelDailyTokenResetTime)
	resetAt := end.UnixMilli()
	resetTime, _ := common.NormalizeDailyResetTime(common.UserModelDailyTokenResetTime)
	logsAvailable := LOG_DB != nil && common.LogConsumeEnabled

	byModel := make(map[string]map[int]int64, len(ruleSet.rules))
	if logsAvailable {
		logged, err := queryUserModelDailyUsageFromLogs(ctx, start, end, ruleSet.limits)
		if err != nil {
			return nil, err
		}
		for uid, models := range logged {
			for modelKey, tokens := range models {
				perModel := byModel[modelKey]
				if perModel == nil {
					perModel = make(map[int]int64)
					byModel[modelKey] = perModel
				}
				perModel[uid] = tokens
			}
		}
	}

	if !common.RedisEnabled {
		userModelDailyState.Lock()
		ensureUserModelDailyStateLocked(now, ruleSet.limits)
		for uid, models := range userModelDailyState.usage {
			for modelKey, tokens := range models {
				if ruleSet.limits[modelKey] == 0 {
					continue
				}
				perModel := byModel[modelKey]
				if perModel == nil {
					perModel = make(map[int]int64)
					byModel[modelKey] = perModel
				}
				if tokens > perModel[uid] {
					perModel[uid] = tokens
				}
			}
		}
		userModelDailyState.Unlock()
	} else {
		for _, rule := range ruleSet.rules {
			perModel := byModel[rule.key]
			for uid, tokens := range perModel {
				redisTokens, err := redisDailyTokens(dailyUserModelTokenKey(date, uid, rule.key))
				if err == nil && redisTokens > tokens {
					perModel[uid] = redisTokens
				}
			}
		}
	}

	statuses := make([]UserModelDailyTokenLimitStatus, 0, len(ruleSet.rules))
	userIDSet := make(map[int]struct{})
	for _, rule := range ruleSet.rules {
		perModel := byModel[rule.key]
		users := make([]UserModelDailyTokenUserUsage, 0, len(perModel))
		limitedUsers := 0
		for uid, used := range perModel {
			if used <= 0 {
				continue
			}
			exempt := common.IsUserModelDailyTokenExempt(uid)
			limited := !exempt && used >= rule.limit
			if limited {
				limitedUsers++
			}
			users = append(users, UserModelDailyTokenUserUsage{
				UserID:     uid,
				UsedTokens: used,
				Exempt:     exempt,
				Limited:    limited,
			})
		}
		slices.SortFunc(users, func(a, b UserModelDailyTokenUserUsage) int {
			if c := cmp.Compare(b.UsedTokens, a.UsedTokens); c != 0 {
				return c
			}
			return cmp.Compare(a.UserID, b.UserID)
		})
		activeUsers := len(users)
		if len(users) > maxDailyTokenUsageUsers {
			users = users[:maxDailyTokenUsageUsers]
		}
		for _, u := range users {
			userIDSet[u.UserID] = struct{}{}
		}
		statuses = append(statuses, UserModelDailyTokenLimitStatus{
			Model:        rule.model,
			Limit:        rule.limit,
			Date:         start.Format("2006-01-02"),
			ResetAt:      resetAt,
			ResetTime:    resetTime,
			ActiveUsers:  activeUsers,
			LimitedUsers: limitedUsers,
			Users:        users,
		})
	}

	if len(userIDSet) > 0 && DB != nil {
		ids := make([]int, 0, len(userIDSet))
		for uid := range userIDSet {
			ids = append(ids, uid)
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
		for i := range statuses {
			for j := range statuses[i].Users {
				if profile, ok := profiles[statuses[i].Users[j].UserID]; ok {
					statuses[i].Users[j].Username = profile.Username
					statuses[i].Users[j].DisplayName = profile.DisplayName
				}
			}
		}
	}

	return statuses, nil
}
