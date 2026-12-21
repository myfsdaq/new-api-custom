package service

import (
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withGatewayPolicy(t *testing.T, cfg gateway_policy_setting.Config) {
	t.Helper()
	prev := gateway_policy_setting.GetConfig()
	require.NoError(t, gateway_policy_setting.SetConfig(cfg))
	t.Cleanup(func() {
		require.NoError(t, gateway_policy_setting.SetConfig(prev))
	})
}

func TestScopedClientRestrictionGroupTokenChannelAndFallback(t *testing.T) {
	cfg := gateway_policy_setting.DefaultConfig()
	cfg.ScopedClientRestriction = gateway_policy_setting.ScopedClientRestrictionConfig{
		Enabled: true,
		Rules: []gateway_policy_setting.ScopedClientRule{
			{
				ID:            "group-cc",
				Name:          "Claude Code VIP Fallback",
				Enabled:       true,
				ScopeType:     gateway_policy_setting.ScopeGroup,
				Target:        "vip-coding",
				Mode:          common.ClientRestrictionModeAllow,
				Presets:       []string{"claude-code"},
				Action:        gateway_policy_setting.ClientActionFallbackGroup,
				FallbackGroup: "standard",
			},
			{
				ID:        "token-block",
				Name:      "Token Block SillyTavern",
				Enabled:   true,
				ScopeType: gateway_policy_setting.ScopeToken,
				Target:    "99",
				Mode:      common.ClientRestrictionModeBlock,
				Presets:   []string{"sillytavern"},
				Action:    gateway_policy_setting.ClientActionBlock,
			},
			{
				ID:        "channel-cc-only",
				Name:      "Channel 7 Claude Code Only",
				Enabled:   true,
				ScopeType: gateway_policy_setting.ScopeChannel,
				Target:    "7",
				Mode:      common.ClientRestrictionModeAllow,
				Presets:   []string{"claude-code"},
				Action:    gateway_policy_setting.ClientActionBlock,
			},
		},
	}
	withGatewayPolicy(t, cfg)

	ccHeaders := http.Header{"User-Agent": []string{"claude-cli/2.1.0"}}
	cursorHeaders := http.Header{"User-Agent": []string{"Cursor/0.49"}}
	tavernHeaders := http.Header{"User-Agent": []string{"SillyTavern/1.12"}}

	// 1. Group-scoped allow + fallback_group
	decAllowed := gateway_policy_setting.EvaluateTokenAndGroupClientRestriction(10, 1, "vip-coding", ccHeaders)
	assert.True(t, decAllowed.Allowed)
	assert.Empty(t, decAllowed.FallbackGroup)

	decFallback := gateway_policy_setting.EvaluateTokenAndGroupClientRestriction(10, 1, "vip-coding", cursorHeaders)
	assert.True(t, decFallback.Allowed)
	assert.Equal(t, "standard", decFallback.FallbackGroup)

	// 2. Token-scoped block takes precedence over group
	decBlocked := gateway_policy_setting.EvaluateTokenAndGroupClientRestriction(10, 99, "standard", tavernHeaders)
	assert.False(t, decBlocked.Allowed)

	// 3. Channel-scoped filter integrates with model.ChannelSatisfiesFilters
	ch7 := &model.Channel{Id: 7, Status: common.ChannelStatusEnabled}
	ch8 := &model.Channel{Id: 8, Status: common.ChannelStatusEnabled}
	ok7CC, _ := model.ChannelSatisfiesFilters(ch7, "claude-sonnet-4", []dto.ChannelFilter{
		{Kind: dto.FilterClientRestriction, UserID: 10, RequestHeaders: ccHeaders},
	})
	assert.True(t, ok7CC)

	ok7Cursor, kind := model.ChannelSatisfiesFilters(ch7, "claude-sonnet-4", []dto.ChannelFilter{
		{Kind: dto.FilterClientRestriction, UserID: 10, RequestHeaders: cursorHeaders},
	})
	assert.False(t, ok7Cursor)
	assert.Equal(t, dto.FilterClientRestriction, kind)

	ok8Cursor, _ := model.ChannelSatisfiesFilters(ch8, "claude-sonnet-4", []dto.ChannelFilter{
		{Kind: dto.FilterClientRestriction, UserID: 10, RequestHeaders: cursorHeaders},
	})
	assert.True(t, ok8Cursor)
}

func TestRollingQuotaAndPerTokenLimits(t *testing.T) {
	cfg := gateway_policy_setting.DefaultConfig()
	cfg.RollingQuota = gateway_policy_setting.RollingQuotaConfig{
		Enabled:          true,
		ShortWindowHours: 5,
		ExemptUserIDs:    "999",
		Global: gateway_policy_setting.RollingQuotaLimits{
			ShortWindowQuota: 1000,
			WeeklyQuota:      3000,
			MonthlyQuota:     5000,
		},
		GroupRules: []gateway_policy_setting.GroupRollingQuotaRule{
			{
				Group:            "pro",
				Enabled:          true,
				ShortWindowQuota: 2000,
				WeeklyQuota:      10000,
				MonthlyQuota:     20000,
			},
		},
	}
	cfg.TokenLimits = gateway_policy_setting.TokenLimitsConfig{
		Enabled: true,
		Default: gateway_policy_setting.TokenLimitRule{
			RPM:            2,
			TPM:            1000,
			MaxConcurrency: 1,
			DailyQuota:     500,
		},
		Overrides: []gateway_policy_setting.TokenLimitOverride{
			{
				TokenID:        77,
				Enabled:        true,
				RPM:            10,
				TPM:            5000,
				MaxConcurrency: 2,
				DailyQuota:     10000,
			},
		},
	}
	withGatewayPolicy(t, cfg)

	now := time.Unix(1_760_500_000, 0)
	mgr := newGatewayLimitsManager()
	mgr.nowFn = func() time.Time { return now }

	// 1. Rolling 5-hour window limit + group override + rolling expiry
	assert.Nil(t, mgr.checkRollingQuota(10, "alice", "default"))
	mgr.observeConsume(model.RiskLogObservation{UserId: 10, Quota: 1000, Timestamp: now.Unix()})
	rej := mgr.checkRollingQuota(10, "alice", "default")
	require.NotNil(t, rej)
	assert.Equal(t, "rolling_quota_limit_exceeded", rej.Code)
	// Same usage is still allowed in "pro" group (limit 2000)
	assert.Nil(t, mgr.checkRollingQuota(10, "alice", "pro"))
	// Exempt user bypasses rolling quota
	mgr.observeConsume(model.RiskLogObservation{UserId: 999, Quota: 99999, Timestamp: now.Unix()})
	assert.Nil(t, mgr.checkRollingQuota(999, "vip", "default"))
	// After 5h + 5m, 5h window rolls over while weekly still tracks
	now = now.Add(5*time.Hour + 5*time.Minute)
	assert.Nil(t, mgr.checkRollingQuota(10, "alice", "default"))

	// 2. Per-token concurrency, RPM, TPM, and daily quota
	rel1, rej1 := mgr.acquireTokenLimits(55)
	require.Nil(t, rej1)
	require.NotNil(t, rel1)
	// Second concurrent request exceeds MaxConcurrency=1
	_, rejConc := mgr.acquireTokenLimits(55)
	require.NotNil(t, rejConc)
	assert.Equal(t, "token_concurrency_limit_exceeded", rejConc.Code)
	rel1()

	// Second request within same minute succeeds (RPM=2), third hits RPM
	rel2, rej2 := mgr.acquireTokenLimits(55)
	require.Nil(t, rej2)
	rel2()
	_, rejRPM := mgr.acquireTokenLimits(55)
	require.NotNil(t, rejRPM)
	assert.Equal(t, "token_rpm_limit_exceeded", rejRPM.Code)

	// Token override (token 77) allows higher concurrency & RPM
	relO1, rejO1 := mgr.acquireTokenLimits(77)
	require.Nil(t, rejO1)
	relO2, rejO2 := mgr.acquireTokenLimits(77)
	require.Nil(t, rejO2)
	relO1()
	relO2()

	// Next minute: TPM & DailyQuota checks
	now = now.Add(65 * time.Second)
	mgr.observeConsume(model.RiskLogObservation{TokenId: 55, PromptTokens: 700, CompletionTokens: 400, Quota: 200, Timestamp: now.Unix()})
	_, rejTPM := mgr.acquireTokenLimits(55)
	require.NotNil(t, rejTPM)
	assert.Equal(t, "token_tpm_limit_exceeded", rejTPM.Code)

	now = now.Add(65 * time.Second)
	mgr.observeConsume(model.RiskLogObservation{TokenId: 55, Quota: 350, Timestamp: now.Unix()})
	_, rejDaily := mgr.acquireTokenLimits(55)
	require.NotNil(t, rejDaily)
	assert.Equal(t, "token_daily_quota_limit_exceeded", rejDaily.Code)
}

func TestChannelCooldownAnd429AutoRecovery(t *testing.T) {
	cfg := gateway_policy_setting.DefaultConfig()
	cfg.ChannelCooldown = gateway_policy_setting.ChannelCooldownConfig{
		Enabled:                      true,
		CooldownStatusCodes:          []int{429, 503},
		ImmediateOn429:               true,
		FailureThreshold:             2,
		FailureWindowSeconds:         60,
		BaseCooldownSeconds:          30,
		MaxCooldownSeconds:           300,
		PreventPermanentDisableOn429: true,
		FallbackWhenAllCooling:       true,
	}
	withGatewayPolicy(t, cfg)

	now := time.Unix(1_760_600_000, 0)
	mgr := newChannelCooldownManager()
	mgr.nowFn = func() time.Time { return now }

	// 1. 429 should not permanently disable channel when cooldown handles 429
	prevAutoDisable := common.AutomaticDisableChannelEnabled
	common.AutomaticDisableChannelEnabled = true
	t.Cleanup(func() { common.AutomaticDisableChannelEnabled = prevAutoDisable })
	err429 := types.NewErrorWithStatusCode(assert.AnError, types.ErrorCodeBadResponseStatusCode, http.StatusTooManyRequests)
	assert.False(t, ShouldDisableChannel(err429))

	// 2. Single 429 immediately triggers cooldown (30s base; Retry-After: 45s honored)
	tripped := mgr.recordFailure(11, "ch-11", http.StatusTooManyRequests, "rate limit exceeded, retry-after: 45s")
	assert.True(t, tripped)
	cooling, until := mgr.checkCooldown(11)
	assert.True(t, cooling)
	assert.Equal(t, now.Unix()+45, until)
	assert.Len(t, mgr.listActive(), 1)

	// 3. Half-open recovery after cooldown expires + success resets backoff
	now = now.Add(46 * time.Second)
	cooling, _ = mgr.checkCooldown(11)
	assert.False(t, cooling)
	mgr.recordSuccess(11)
	assert.Empty(t, mgr.listActive())

	// 4. Non-429 (503) requires FailureThreshold=2 failures, then exponential backoff escalates
	assert.False(t, mgr.recordFailure(12, "ch-12", http.StatusServiceUnavailable, "upstream 503"))
	assert.True(t, mgr.recordFailure(12, "ch-12", http.StatusServiceUnavailable, "upstream 503"))
	cooling12, until1 := mgr.checkCooldown(12)
	assert.True(t, cooling12)
	assert.Equal(t, now.Unix()+30, until1)

	// Half-open probe fails again -> 2nd trip doubles cooldown to 60s
	now = now.Add(35 * time.Second)
	assert.False(t, mgr.recordFailure(12, "ch-12", http.StatusServiceUnavailable, "still 503"))
	assert.True(t, mgr.recordFailure(12, "ch-12", http.StatusServiceUnavailable, "still 503"))
	_, until2 := mgr.checkCooldown(12)
	assert.Equal(t, now.Unix()+60, until2)

	// Manual reset clears cooldown immediately
	assert.Equal(t, 1, mgr.reset(12))
	cooling12, _ = mgr.checkCooldown(12)
	assert.False(t, cooling12)
}
