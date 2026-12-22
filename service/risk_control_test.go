package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/risk_control_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func withRiskConfig(t *testing.T, cfg risk_control_setting.Config) {
	t.Helper()
	prev := risk_control_setting.GetConfig()
	require.NoError(t, risk_control_setting.SetConfig(cfg))
	t.Cleanup(func() {
		require.NoError(t, risk_control_setting.SetConfig(prev))
	})
}

func hasTriggerRule(triggers []RiskTrigger, rule string) bool {
	for _, tr := range triggers {
		if tr.Rule == rule {
			return true
		}
	}
	return false
}

func TestRiskControlProbingAndDistributionDetectors(t *testing.T) {
	cfg := risk_control_setting.DefaultConfig()
	cfg.Rules.ModelsProbe.MinCount = 5
	cfg.Rules.ModelSweep.MinDistinctModels = 4
	cfg.Rules.ModelSweep.MaxAvgTokens = 100
	cfg.Rules.TinyProbeRatio.MinRequests = 5
	cfg.Rules.TinyProbeRatio.MaxTokensPerReq = 60
	cfg.Rules.TinyProbeRatio.MinRatioPercent = 80
	cfg.Rules.ErrorBurst.MinErrors = 5
	cfg.Rules.ErrorBurst.MinErrorRatePercent = 60
	cfg.Rules.MultiIP.MinDistinctIPs = 2
	cfg.Rules.MultiUA.MinDistinctUAs = 3
	cfg.Rules.RelayProxy.MinRequests = 6
	cfg.Rules.RelayProxy.MinDistinctModels = 3
	cfg.Rules.SustainedRelay.MinActiveHours = 4
	cfg.Rules.SustainedRelay.MinRequests = 6
	cfg.Rules.SustainedRelay.MinDistinctModels = 3
	cfg.WindowMinutes = 240
	cfg.Rules.PolicyViolationBurst.MinViolations = 3
	cfg.Rules.SameIPMultiAccount.MinDistinctUsers = 3
	withRiskConfig(t, cfg)

	baseTime := time.Unix(1_760_000_000, 0)
	engine := newRiskControlEngine()
	engine.nowFn = func() time.Time { return baseTime }

	// User 101: Liveness probe (/v1/models burst + model sweep + tiny probes)
	for i := range 6 {
		allowed, block := engine.checkAndObserveRequest(101, "prober", common.RoleCommonUser, 11, "probe-key", "10.0.0.1", "curl/8.5.0", "/v1/models")
		require.True(t, allowed)
		require.Nil(t, block)
		engine.observeLog(model.RiskLogObservation{
			UserId:           101,
			Username:         "prober",
			UserRole:         common.RoleCommonUser,
			TokenId:          11,
			TokenName:        "probe-key",
			ModelName:        fmt.Sprintf("model-%d", i),
			PromptTokens:     10,
			CompletionTokens: 5,
			ClientIP:         "10.0.0.1",
			UserAgent:        "curl/8.5.0",
			Timestamp:        baseTime.Unix() + int64(i),
		})
	}

	// User 102: Multi-IP & Multi-UA distribution on a single token
	uas := []string{"CherryStudio/1.2", "OpenAI/Python 1.60", "SillyTavern/1.12", "Claude-Code/2.1"}
	for i := range 4 {
		ip := fmt.Sprintf("198.51.100.%d", i+1)
		allowed, _ := engine.checkAndObserveRequest(102, "sharer", common.RoleCommonUser, 12, "shared-key", ip, uas[i], "/v1/chat/completions")
		require.True(t, allowed)
	}

	// User 103: Relay UA traffic exercises the independent relay signature rule.
	for i := range 6 {
		ts := baseTime.Unix() - int64(i)*3600
		engine.observeLog(model.RiskLogObservation{
			UserId:           103,
			Username:         "reseller",
			UserRole:         common.RoleCommonUser,
			TokenId:          13,
			TokenName:        "relay-key",
			ModelName:        fmt.Sprintf("claude-sonnet-%d", i%4),
			PromptTokens:     1200,
			CompletionTokens: 400,
			ClientIP:         fmt.Sprintf("203.0.113.%d", i%2+9),
			UserAgent:        "new-api/1.0 (Go-http-client/2.0)",
			Timestamp:        ts,
		})
	}

	// User 104: Error burst + repeated moderation/client violations
	for range 5 {
		engine.observeLog(model.RiskLogObservation{
			UserId:    104,
			Username:  "abuser",
			UserRole:  common.RoleCommonUser,
			TokenId:   14,
			TokenName: "abuse-key",
			ModelName: "gpt-4o",
			IsError:   true,
			ClientIP:  "192.0.2.50",
			Timestamp: baseTime.Unix(),
		})
	}
	for range 3 {
		engine.recordViolation(104, "abuser", common.RoleCommonUser, 14, "abuse-key", "192.0.2.50", "SillyTavern/1.12", "moderation.flagged", "tavern")
	}

	// Users 201, 202, 203: Same-IP multi-account cluster
	for i, uid := range []int{201, 202, 203} {
		engine.checkAndObserveRequest(uid, fmt.Sprintf("farm-%d", i+1), common.RoleCommonUser, 20+i, "k", "203.0.113.77", "Mozilla/5.0", "/v1/chat/completions")
	}

	// User 105: Multi-IP shared token; UA is not a required distribution signal.
	for i, ua := range []string{"omp/19.8.6", "omp/19.8.6"} {
		engine.checkAndObserveRequest(105, "multi-ip", common.RoleCommonUser, 15, "shared", fmt.Sprintf("203.0.113.%d", 100+i), ua, "/v1/chat/completions")
		engine.observeLog(model.RiskLogObservation{
			UserId: 105, Username: "multi-ip", TokenId: 15, ModelName: fmt.Sprintf("gpt-%d", i),
			ClientIP: fmt.Sprintf("203.0.113.%d", 100+i), UserAgent: ua, Timestamp: baseTime.Unix(),
		})
	}

	// User 301: Legitimate coding user with single curl request (must not false-positive)
	engine.checkAndObserveRequest(301, "legit-dev", common.RoleCommonUser, 31, "dev-key", "192.0.2.10", "curl/8.5.0", "/v1/chat/completions")
	engine.observeLog(model.RiskLogObservation{
		UserId:           301,
		Username:         "legit-dev",
		UserRole:         common.RoleCommonUser,
		TokenId:          31,
		TokenName:        "dev-key",
		ModelName:        "claude-sonnet-4",
		PromptTokens:     2500,
		CompletionTokens: 900,
		ClientIP:         "192.0.2.10",
		UserAgent:        "curl/8.5.0",
		Timestamp:        baseTime.Unix(),
	})

	overview, err := engine.buildOverview(context.Background(), RiskOverviewQuery{Hours: 24})
	require.NoError(t, err)
	require.NotNil(t, overview)

	usersByID := make(map[int]RiskUserItem, len(overview.Users))
	for _, u := range overview.Users {
		usersByID[u.UserID] = u
	}

	// Verify prober
	prober, ok := usersByID[101]
	require.True(t, ok, "prober should be flagged")
	assert.True(t, hasTriggerRule(prober.Triggers, risk_control_setting.RuleModelsProbe))
	assert.True(t, hasTriggerRule(prober.Triggers, risk_control_setting.RuleModelSweep))
	assert.True(t, hasTriggerRule(prober.Triggers, risk_control_setting.RuleTinyProbeRatio))
	assert.Equal(t, "high", prober.Level)

	// Verify distributor
	sharer, ok := usersByID[102]
	require.True(t, ok, "sharer should be flagged")
	assert.True(t, hasTriggerRule(sharer.Triggers, risk_control_setting.RuleMultiIP))
	assert.True(t, hasTriggerRule(sharer.Triggers, risk_control_setting.RuleMultiUA))
	assert.Equal(t, 4, sharer.Stats.DistinctIPs)
	assert.Equal(t, 4, sharer.Stats.DistinctUAs)

	// Verify relay-signature traffic.
	reseller, ok := usersByID[103]
	require.True(t, ok, "reseller should be flagged")
	assert.True(t, hasTriggerRule(reseller.Triggers, risk_control_setting.RuleRelayProxy))
	assert.Contains(t, reseller.Categories, risk_control_setting.CategoryRelay)

	// Verify multi-IP sharing without relying on User-Agent.
	shared, ok := usersByID[105]
	require.True(t, ok)
	assert.True(t, hasTriggerRule(shared.Triggers, risk_control_setting.RuleMultiIP))

	// Verify violation & error abuser
	abuser, ok := usersByID[104]
	require.True(t, ok, "abuser should be flagged")
	assert.True(t, hasTriggerRule(abuser.Triggers, risk_control_setting.RuleErrorBurst))
	assert.True(t, hasTriggerRule(abuser.Triggers, risk_control_setting.RulePolicyViolationBurst))

	// Verify same-IP cluster
	require.Len(t, overview.IPClusters, 1)
	assert.Equal(t, "203.0.113.77", overview.IPClusters[0].IP)
	assert.Equal(t, 3, overview.IPClusters[0].DistinctUsers)
	assert.Contains(t, usersByID, 201)
	assert.True(t, hasTriggerRule(usersByID[201].Triggers, risk_control_setting.RuleSameIPMultiAccount))

	// Verify legitimate user is not flagged
	assert.NotContains(t, usersByID, 301)

	// Verify filter queries work
	probeOnly, err := engine.buildOverview(context.Background(), RiskOverviewQuery{Hours: 24, Category: risk_control_setting.CategoryProbe})
	require.NoError(t, err)
	for _, u := range probeOnly.Users {
		assert.Contains(t, u.Categories, risk_control_setting.CategoryProbe)
	}
}

func TestRiskControlSustainedMultiIPWithoutUA(t *testing.T) {
	cfg := risk_control_setting.DefaultConfig()
	cfg.WindowMinutes = 240
	cfg.Rules.SustainedRelay.MinActiveHours = 3
	cfg.Rules.SustainedRelay.MinRequests = 6
	cfg.Rules.SustainedRelay.MinDistinctModels = 3
	withRiskConfig(t, cfg)
	now := time.Unix(1_760_000_000, 0)
	engine := newRiskControlEngine()
	engine.nowFn = func() time.Time { return now }
	for i := range 6 {
		ts := now.Unix() - int64(i)*1800
		engine.observeLog(model.RiskLogObservation{
			UserId: 105, Username: "shared", TokenId: 15, ModelName: fmt.Sprintf("gpt-%d", i%3),
			ClientIP: fmt.Sprintf("203.0.113.%d", i%2+9), UserAgent: "omp/19.8.6", Timestamp: ts,
		})
	}
	overview, err := engine.buildOverview(context.Background(), RiskOverviewQuery{Hours: 24})
	require.NoError(t, err)
	require.Len(t, overview.Users, 1)
	assert.True(t, hasTriggerRule(overview.Users[0].Triggers, risk_control_setting.RuleSustainedRelay), fmt.Sprintf("stats=%+v triggers=%+v", overview.Users[0].Stats, overview.Users[0].Triggers))
}

func TestRiskControlAutoEnforcementExemptionAndAdminImmunity(t *testing.T) {
	cfg := risk_control_setting.DefaultConfig()
	cfg.TempBlockMinutes = 10
	cfg.ExemptUserIDs = "999"
	cfg.Rules.ModelsProbe.MinCount = 3
	cfg.Rules.ModelsProbe.Action = risk_control_setting.ActionTempBlock
	cfg.Rules.MultiIP.MinDistinctIPs = 2
	cfg.Rules.MultiIP.Action = risk_control_setting.ActionDisableToken
	cfg.Rules.PolicyViolationBurst.MinViolations = 2
	cfg.Rules.PolicyViolationBurst.Action = risk_control_setting.ActionDisableUser
	withRiskConfig(t, cfg)

	now := time.Unix(1_760_100_000, 0)
	engine := newRiskControlEngine()
	engine.nowFn = func() time.Time { return now }

	disabledUsers := []int{}
	disabledTokens := []int{}
	engine.disableUserFn = func(userID int) error {
		disabledUsers = append(disabledUsers, userID)
		return nil
	}
	engine.disableTokenFn = func(tokenID int) error {
		disabledTokens = append(disabledTokens, tokenID)
		return nil
	}

	// 1. Exempt user is never blocked or flagged
	for range 5 {
		allowed, block := engine.checkAndObserveRequest(999, "vip", common.RoleCommonUser, 91, "vip-key", "10.0.0.9", "curl/8.0", "/v1/models")
		assert.True(t, allowed)
		assert.Nil(t, block)
	}

	// 2. Admin user is never auto-blocked even when exceeding threshold
	for range 4 {
		allowed, block := engine.checkAndObserveRequest(1, "admin", common.RoleAdminUser, 1, "admin-key", "10.0.0.1", "curl/8.0", "/v1/models")
		assert.True(t, allowed)
		assert.Nil(t, block)
	}

	// 3. Regular user hitting /v1/models threshold gets auto temp-blocked
	allowed1, _ := engine.checkAndObserveRequest(50, "bob", common.RoleCommonUser, 501, "bob-key", "10.0.0.5", "curl/8.0", "/v1/models")
	allowed2, _ := engine.checkAndObserveRequest(50, "bob", common.RoleCommonUser, 501, "bob-key", "10.0.0.5", "curl/8.0", "/v1/models")
	allowed3, block3 := engine.checkAndObserveRequest(50, "bob", common.RoleCommonUser, 501, "bob-key", "10.0.0.5", "curl/8.0", "/v1/models")
	assert.True(t, allowed1)
	assert.True(t, allowed2)
	assert.False(t, allowed3)
	require.NotNil(t, block3)
	assert.Equal(t, risk_control_setting.RuleModelsProbe, block3.Rule)

	// Subsequent chat request stays blocked until expiry or manual unblock
	allowed4, _ := engine.checkAndObserveRequest(50, "bob", common.RoleCommonUser, 501, "bob-key", "10.0.0.5", "Mozilla/5.0", "/v1/chat/completions")
	assert.False(t, allowed4)

	// Manual unblock restores access immediately
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{
		Action: "unblock_user",
		UserID: 50,
	}))
	allowed5, _ := engine.checkAndObserveRequest(50, "bob", common.RoleCommonUser, 501, "bob-key", "10.0.0.5", "Mozilla/5.0", "/v1/chat/completions")
	assert.True(t, allowed5)

	// 4. Token multi-IP auto-disables token (and blocks offending request immediately)
	allowedT1, _ := engine.checkAndObserveRequest(51, "alice", common.RoleCommonUser, 510, "alice-key", "198.51.100.1", "Mozilla/5.0", "/v1/chat/completions")
	allowedT2, _ := engine.checkAndObserveRequest(51, "alice", common.RoleCommonUser, 510, "alice-key", "198.51.100.2", "Mozilla/5.0", "/v1/chat/completions")
	assert.True(t, allowedT1)
	assert.False(t, allowedT2)
	assert.Equal(t, []int{510}, disabledTokens)

	// 5. Policy violation burst auto-disables user once (respecting cooldown)
	engine.recordViolation(52, "mallory", common.RoleCommonUser, 520, "m-key", "198.51.100.9", "SillyTavern", "moderation.flagged", "tavern")
	engine.recordViolation(52, "mallory", common.RoleCommonUser, 520, "m-key", "198.51.100.9", "SillyTavern", "moderation.flagged", "tavern")
	engine.recordViolation(52, "mallory", common.RoleCommonUser, 520, "m-key", "198.51.100.9", "SillyTavern", "moderation.flagged", "tavern")
	assert.Equal(t, []int{52}, disabledUsers)

	// 6. Dismiss clears flagged entity until new activity arrives
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{
		Action: "dismiss",
		UserID: 52,
	}))
	overview, err := engine.buildOverview(context.Background(), RiskOverviewQuery{Hours: 24})
	require.NoError(t, err)
	for _, u := range overview.Users {
		assert.NotEqual(t, 52, u.UserID)
	}
}

func TestRiskControlUnblockRestartsAllMetrics(t *testing.T) {
	cfg := risk_control_setting.DefaultConfig()
	cfg.WindowMinutes = 240
	cfg.TempBlockMinutes = 1
	cfg.Rules.MultiIP.MinDistinctIPs = 3
	cfg.Rules.MultiIP.Action = risk_control_setting.ActionTempBlock
	cfg.Rules.MultiUA.MinDistinctUAs = 3
	cfg.Rules.MultiUA.Action = risk_control_setting.ActionAlert
	cfg.Rules.RelayProxy.MinRequests = 2
	cfg.Rules.RelayProxy.MinDistinctModels = 2
	cfg.Rules.RelayProxy.Action = risk_control_setting.ActionAlert
	withRiskConfig(t, cfg)

	now := time.Unix(1_760_200_000, 0)
	engine := newRiskControlEngine()
	engine.nowFn = func() time.Time { return now }
	for i := range 3 {
		allowed, _ := engine.checkAndObserveRequest(60, "fresh", common.RoleCommonUser, 600, "fresh-key", fmt.Sprintf("203.0.113.%d", i+1), fmt.Sprintf("client-%d", i), "/v1/chat/completions")
		if i < 2 {
			assert.True(t, allowed)
		} else {
			assert.False(t, allowed, "IPs before unblock: %#v", engine.users[60].ipSeen)
		}
		engine.observeLog(model.RiskLogObservation{
			UserId: 60, Username: "fresh", TokenId: 600, ModelName: fmt.Sprintf("model-%d", i),
			ClientIP: fmt.Sprintf("203.0.113.%d", i+1), UserAgent: fmt.Sprintf("client-%d", i), Timestamp: now.Unix(),
		})
	}

	now = now.Add(2 * time.Minute)
	allowed, block := engine.checkAndObserveRequest(60, "fresh", common.RoleCommonUser, 600, "fresh-key", "203.0.113.1", "client-0", "/v1/chat/completions")
	assert.True(t, allowed)
	assert.Nil(t, block)
	engine.mu.Lock()
	win := engine.users[60]
	assert.Len(t, win.ipSeen, 1)
	assert.Len(t, win.uaSeen, 1)
	assert.Empty(t, win.modelSeen)
	engine.mu.Unlock()
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{Action: "unblock_user", UserID: 60}))

	now = now.Add(time.Second)
	allowed, _ = engine.checkAndObserveRequest(60, "fresh", common.RoleCommonUser, 600, "fresh-key", "203.0.113.2", "client-1", "/v1/chat/completions")
	assert.True(t, allowed)
	now = now.Add(time.Second)
	allowed, _ = engine.checkAndObserveRequest(60, "fresh", common.RoleCommonUser, 600, "fresh-key", "203.0.113.3", "client-2", "/v1/chat/completions")
	assert.True(t, allowed)
	now = now.Add(time.Second)
	allowed, _ = engine.checkAndObserveRequest(60, "fresh", common.RoleCommonUser, 600, "fresh-key", "203.0.113.4", "client-3", "/v1/chat/completions")
	assert.False(t, allowed, "IPs after unblock: %#v", engine.users[60].ipSeen)
	now = now.Add(2 * time.Minute)
	engine.tokenBlocks[600] = &RiskTempBlock{TargetType: "token", TargetID: 600, ExpiresAt: now.Unix() + 60}
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{Action: "unblock_user", UserID: 60}))
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{Action: "unblock_token", TokenID: 600}))
	assert.Equal(t, now.Unix(), engine.dismissedUsers[60])
	assert.Equal(t, now.Unix(), engine.dismissedTokens[600])
	assert.NotContains(t, engine.users, 60)
	assert.NotContains(t, engine.tokens, 600)
}

func TestRiskControlConfigValidation(t *testing.T) {
	cfg := risk_control_setting.DefaultConfig()
	normalized, exempt, err := risk_control_setting.NormalizeAndValidate(cfg)
	require.NoError(t, err)
	assert.Empty(t, exempt)
	assert.True(t, normalized.Enabled)

	badWindow := cfg
	badWindow.WindowMinutes = 0
	_, _, err = risk_control_setting.NormalizeAndValidate(badWindow)
	assert.Error(t, err)

	badAction := cfg
	badAction.Rules.SameIPMultiAccount.Action = risk_control_setting.ActionDisableToken
	_, _, err = risk_control_setting.NormalizeAndValidate(badAction)
	assert.Error(t, err)

	badUIDs := cfg
	badUIDs.ExemptUserIDs = "12,abc"
	_, _, err = risk_control_setting.NormalizeAndValidate(badUIDs)
	assert.Error(t, err)

	badAutoDisable := cfg
	badAutoDisable.AutoDisableAfterBlocks = -1
	_, _, err = risk_control_setting.NormalizeAndValidate(badAutoDisable)
	assert.Error(t, err)
	badAutoDisable.AutoDisableAfterBlocks = 1001
	_, _, err = risk_control_setting.NormalizeAndValidate(badAutoDisable)
	assert.Error(t, err)
	validAutoDisable := cfg
	validAutoDisable.AutoDisableAfterBlocks = 3
	normalized, _, err = risk_control_setting.NormalizeAndValidate(validAutoDisable)
	require.NoError(t, err)
	assert.Equal(t, 3, normalized.AutoDisableAfterBlocks)

	appended, err := risk_control_setting.AppendExemptUserID("10, 2", 5)
	require.NoError(t, err)
	assert.Equal(t, "2,5,10", appended)
}

func TestRiskControlAutoDisableAfterTempBlocks(t *testing.T) {
	previousLogDB := model.LOG_DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.AuditLog{}))
	model.LOG_DB = db
	t.Cleanup(func() {
		model.LOG_DB = previousLogDB
		assert.NoError(t, sqlDB.Close())
	})

	cfg := risk_control_setting.DefaultConfig()
	cfg.WindowMinutes = 60
	cfg.ScanHours = 24
	cfg.TempBlockMinutes = 1
	cfg.AutoDisableAfterBlocks = 3
	cfg.Rules.MultiIP.MinDistinctIPs = 2
	cfg.Rules.MultiIP.Action = risk_control_setting.ActionTempBlock
	withRiskConfig(t, cfg)

	now := time.Now().Add(-10 * time.Minute)
	disabledUsers := make([]int, 0)
	newEngine := func() *riskControlEngine {
		e := newRiskControlEngine()
		e.nowFn = func() time.Time { return now }
		e.disableUserFn = func(userID int) error {
			disabledUsers = append(disabledUsers, userID)
			return nil
		}
		return e
	}
	triggerBlock := func(e *riskControlEngine, userID int, ipPrefix string) {
		allowed, _ := e.checkAndObserveRequest(userID, "repeat-offender", common.RoleCommonUser, 700, "k", ipPrefix+".1", "ua-1", "/v1/chat/completions")
		assert.True(t, allowed)
		allowed, _ = e.checkAndObserveRequest(userID, "repeat-offender", common.RoleCommonUser, 700, "k", ipPrefix+".2", "ua-1", "/v1/chat/completions")
		assert.False(t, allowed)
	}

	engine := newEngine()
	// 1st auto temp block
	triggerBlock(engine, 77, "198.51.100")
	assert.Empty(t, disabledUsers)

	// Temp block expiry and manual unblock must not reset escalation count.
	now = now.Add(2 * time.Minute)
	require.NoError(t, engine.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{Action: "unblock_user", UserID: 77}))

	// 2nd auto temp block
	triggerBlock(engine, 77, "198.51.101")
	assert.Empty(t, disabledUsers)

	// Simulate process restart: new engine relies on audit_logs history.
	now = now.Add(2 * time.Minute)
	restarted := newEngine()
	triggerBlock(restarted, 77, "198.51.102")
	require.Equal(t, []int{77}, disabledUsers)
	restarted.mu.Lock()
	assert.NotContains(t, restarted.userBlocks, 77)
	require.NotEmpty(t, restarted.events)
	lastEvent := restarted.events[len(restarted.events)-1]
	restarted.mu.Unlock()
	assert.Equal(t, "auto_disable_after_blocks", lastEvent.Rule)
	assert.Equal(t, risk_control_setting.ActionDisableUser, lastEvent.Action)

	// Re-enabling the user resets escalation count so the next block does not immediately disable.
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.UserSession{}))
	t.Cleanup(func() {
		_ = model.DB.Migrator().DropTable(&model.UserSession{})
		_ = model.DB.Migrator().DropTable(&model.User{})
	})
	require.NoError(t, model.DB.Create(&model.User{Id: 77, Username: "repeat-offender", Role: common.RoleCommonUser, Status: common.UserStatusDisabled}).Error)
	require.NoError(t, restarted.executeAdminAction(nil, common.RoleAdminUser, RiskActionRequest{Action: "enable_user", UserID: 77}))

	disabledUsers = nil
	now = now.Add(2 * time.Minute)
	triggerBlock(restarted, 77, "198.51.103")
	assert.Empty(t, disabledUsers)

	// Setting threshold to 0 disables escalation.
	cfg.AutoDisableAfterBlocks = 0
	require.NoError(t, risk_control_setting.SetConfig(cfg))
	now = now.Add(2 * time.Minute)
	triggerBlock(restarted, 77, "198.51.104")
	now = now.Add(2 * time.Minute)
	triggerBlock(restarted, 77, "198.51.105")
	assert.Empty(t, disabledUsers)
}
