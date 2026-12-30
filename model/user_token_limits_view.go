package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
)

type UserDailyTokenLimitView struct {
	Enabled         bool  `json:"enabled"`
	Limit           int64 `json:"limit"`
	UsedTokens      int64 `json:"used_tokens"`
	RemainingTokens int64 `json:"remaining_tokens"`
	Exempt          bool  `json:"exempt"`
	Limited         bool  `json:"limited"`
	ResetAt         int64 `json:"reset_at"`
}

type SiteDailyTokenLimitView struct {
	Enabled         bool  `json:"enabled"`
	Limit           int64 `json:"limit"`
	UsedTokens      int64 `json:"used_tokens"`
	RemainingTokens int64 `json:"remaining_tokens"`
	Limited         bool  `json:"limited"`
	ResetAt         int64 `json:"reset_at"`
}

type UserModelDailyTokenLimitView struct {
	Model           string `json:"model"`
	Limit           int64  `json:"limit"`
	UsedTokens      int64  `json:"used_tokens"`
	RemainingTokens int64  `json:"remaining_tokens"`
	Exempt          bool   `json:"exempt"`
	Limited         bool   `json:"limited"`
	ResetAt         int64  `json:"reset_at"`
}

type SiteModelTokenLimitView struct {
	Model           string `json:"model"`
	Limit           int64  `json:"limit"`
	UsedTokens      int64  `json:"used_tokens"`
	RemainingTokens int64  `json:"remaining_tokens"`
	StartedAt       int64  `json:"started_at"`
	ResetAt         int64  `json:"reset_at"`
	Limited         bool   `json:"limited"`
}

type UserTokenLimitsOverview struct {
	Enabled    bool                           `json:"enabled"`
	Date       string                         `json:"date"`
	ResetAt    int64                          `json:"reset_at"`
	UserDaily  UserDailyTokenLimitView        `json:"user_daily"`
	SiteDaily  SiteDailyTokenLimitView        `json:"site_daily"`
	UserModels []UserModelDailyTokenLimitView `json:"user_models"`
	SiteModels []SiteModelTokenLimitView      `json:"site_models"`
}

// GetUserTokenLimitsOverview returns the caller's own token limit usage and
// remaining quota when the site enables user-facing limit display.
func GetUserTokenLimitsOverview(ctx context.Context, userId int, now time.Time) (*UserTokenLimitsOverview, error) {
	if !common.UserTokenLimitsDisplayEnabled {
		return &UserTokenLimitsOverview{Enabled: false}, nil
	}
	_, _, userEnd := common.DailyCycleBounds(now, common.UserDailyTokenResetTime)
	_, siteStart, siteEnd := common.DailyCycleBounds(now, common.SiteDailyTokenResetTime)
	userModelDate, _, userModelEnd := common.DailyCycleBounds(now, common.UserModelDailyTokenResetTime)
	userResetAt := userEnd.UnixMilli()
	siteResetAt := siteEnd.UnixMilli()
	userModelResetAt := userModelEnd.UnixMilli()

	overview := &UserTokenLimitsOverview{
		Enabled:    true,
		Date:       siteStart.Format("2006-01-02"),
		ResetAt:    siteResetAt,
		UserModels: []UserModelDailyTokenLimitView{},
		SiteModels: []SiteModelTokenLimitView{},
	}

	if common.UserDailyTokenLimitEnabled || common.SiteDailyTokenLimitEnabled {
		userUsed, siteUsed, err := currentDailyTokens(userId)
		if err != nil {
			return nil, err
		}
		if common.UserDailyTokenLimitEnabled {
			exempt := common.IsUserDailyTokenExempt(userId)
			overview.UserDaily = UserDailyTokenLimitView{
				Enabled:         true,
				Limit:           common.UserDailyTokenLimit,
				UsedTokens:      userUsed,
				RemainingTokens: max(0, common.UserDailyTokenLimit-userUsed),
				Exempt:          exempt,
				Limited:         !exempt && userUsed >= common.UserDailyTokenLimit,
				ResetAt:         userResetAt,
			}
		}
		if common.SiteDailyTokenLimitEnabled {
			overview.SiteDaily = SiteDailyTokenLimitView{
				Enabled:         true,
				Limit:           common.SiteDailyTokenLimit,
				UsedTokens:      siteUsed,
				RemainingTokens: max(0, common.SiteDailyTokenLimit-siteUsed),
				Limited:         siteUsed >= common.SiteDailyTokenLimit,
				ResetAt:         siteResetAt,
			}
		}
	}

	if ruleSet := userModelDailyTokenRules.Load(); ruleSet != nil && len(ruleSet.rules) > 0 {
		exempt := common.IsUserModelDailyTokenExempt(userId)
		overview.UserModels = make([]UserModelDailyTokenLimitView, 0, len(ruleSet.rules))
		if common.RedisEnabled {
			for _, rule := range ruleSet.rules {
				used, err := redisDailyTokens(dailyUserModelTokenKey(userModelDate, userId, rule.key))
				if err != nil {
					return nil, err
				}
				overview.UserModels = append(overview.UserModels, UserModelDailyTokenLimitView{
					Model:           rule.model,
					Limit:           rule.limit,
					UsedTokens:      used,
					RemainingTokens: max(0, rule.limit-used),
					Exempt:          exempt,
					Limited:         !exempt && used >= rule.limit,
					ResetAt:         userModelResetAt,
				})
			}
		} else {
			userModelDailyState.Lock()
			ensureUserModelDailyStateLocked(now, ruleSet.limits)
			perUser := userModelDailyState.usage[userId]
			for _, rule := range ruleSet.rules {
				used := perUser[rule.key]
				overview.UserModels = append(overview.UserModels, UserModelDailyTokenLimitView{
					Model:           rule.model,
					Limit:           rule.limit,
					UsedTokens:      used,
					RemainingTokens: max(0, rule.limit-used),
					Exempt:          exempt,
					Limited:         !exempt && used >= rule.limit,
					ResetAt:         userModelResetAt,
				})
			}
			userModelDailyState.Unlock()
		}
	}

	siteModels, err := ListSiteModelTokenLimitStatuses(ctx, now)
	if err != nil {
		return nil, err
	}
	overview.SiteModels = make([]SiteModelTokenLimitView, 0, len(siteModels))
	for _, item := range siteModels {
		overview.SiteModels = append(overview.SiteModels, SiteModelTokenLimitView{
			Model:           item.Model,
			Limit:           item.Limit,
			UsedTokens:      item.UsedTokens,
			RemainingTokens: max(0, item.Limit-item.UsedTokens),
			StartedAt:       item.StartedAt,
			ResetAt:         item.ResetAt,
			Limited:         item.Limited,
		})
	}

	return overview, nil
}
