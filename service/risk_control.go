package service

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/risk_control_setting"
	"github.com/gin-gonic/gin"
)

const (
	riskMaxTrackedUsers       = 3000
	riskMaxTrackedTokens      = 5000
	riskMaxTrackedIPs         = 5000
	riskMaxSamplesPerEntity   = 1000
	riskMaxDistinctKeys       = 64
	riskMaxDistinctModels     = 128
	riskMaxRecentEvents       = 300
	riskAutoCooldownSeconds   = 300
	riskMinCleanupIntervalSec = 60
)

type RiskTrigger struct {
	Rule      string `json:"rule"`
	Category  string `json:"category"`
	Weight    int    `json:"weight"`
	Action    string `json:"action"`
	Value     string `json:"value"`
	Threshold string `json:"threshold"`
	Detail    string `json:"detail,omitempty"`
}

type RiskTempBlock struct {
	TargetType string `json:"target_type"` // "user" | "token"
	TargetID   int    `json:"target_id"`
	UserID     int    `json:"user_id"`
	Username   string `json:"username"`
	TokenName  string `json:"token_name,omitempty"`
	Rule       string `json:"rule"`
	Reason     string `json:"reason"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  int64  `json:"expires_at"`
	Auto       bool   `json:"auto"`
}

type RiskEvent struct {
	ID         string `json:"id"`
	Timestamp  int64  `json:"timestamp"`
	TargetType string `json:"target_type"` // "user" | "token" | "ip"
	TargetID   int    `json:"target_id"`
	UserID     int    `json:"user_id"`
	Username   string `json:"username"`
	TokenID    int    `json:"token_id,omitempty"`
	TokenName  string `json:"token_name,omitempty"`
	IP         string `json:"ip,omitempty"`
	Rule       string `json:"rule"`
	Category   string `json:"category"`
	Action     string `json:"action"`
	Score      int    `json:"score"`
	Auto       bool   `json:"auto"`
	Detail     string `json:"detail"`
}

type riskReqSample struct {
	ts      int64
	tokens  int
	isError bool
}

type riskViolationSample struct {
	ts     int64
	code   string
	detail string
}

type riskEntityWindow struct {
	userID           int
	username         string
	userRole         int
	tokenID          int
	tokenName        string
	lastSeen         int64
	ipSeen           map[string]int64
	uaSeen           map[string]int64
	relayUASeen      map[string]int64
	scanRelayUASeen  map[string]int64
	modelSeen        map[string]int64
	scanModelSeen    map[string]int64
	activeHours      map[int64]int
	modelsProbeTimes []int64
	requestEvents    []riskReqSample
	violationEvents  []riskViolationSample
}

type riskIPUserRef struct {
	userID   int
	username string
	count    int
	lastSeen int64
}

type riskEvalMetrics struct {
	Requests             int
	ErrorCount           int
	TinyCount            int
	TotalTokens          int64
	ModelsProbeCount     int
	DistinctModels       int
	DistinctIPs          int
	DistinctUAs          int
	RelayMatches         int
	ActiveHours          int
	SustainedRequests    int
	SustainedModels      int
	Violations           int
	SameIPMaxUsers       int
	SameIPAddress        string
	SampleRelayUAs       []string
	SampleViolationCodes []string
}

type riskControlEngine struct {
	mu               sync.Mutex
	nowFn            func() time.Time
	lastCleanupAt    int64
	users            map[int]*riskEntityWindow
	tokens           map[int]*riskEntityWindow
	ipUsers          map[string]map[int]*riskIPUserRef
	userBlocks       map[int]*RiskTempBlock
	tokenBlocks      map[int]*RiskTempBlock
	userBlockTimes   map[int][]int64
	userBlockResetAt map[int]int64
	cooldowns        map[string]int64
	dismissedUsers   map[int]int64
	dismissedTokens  map[int]int64
	events           []RiskEvent
	eventSeq         int64
	disableUserFn    func(userID int) error
	disableTokenFn   func(tokenID int) error
}

var defaultRiskEngine = newRiskControlEngine()

func init() {
	model.RegisterRiskLogObserver(func(obs model.RiskLogObservation) {
		defaultRiskEngine.observeLog(obs)
		defaultGatewayLimits.observeConsume(obs)
	})
}

func newRiskControlEngine() *riskControlEngine {
	return &riskControlEngine{
		nowFn:            time.Now,
		users:            make(map[int]*riskEntityWindow),
		tokens:           make(map[int]*riskEntityWindow),
		ipUsers:          make(map[string]map[int]*riskIPUserRef),
		userBlocks:       make(map[int]*RiskTempBlock),
		tokenBlocks:      make(map[int]*RiskTempBlock),
		userBlockTimes:   make(map[int][]int64),
		userBlockResetAt: make(map[int]int64),
		cooldowns:        make(map[string]int64),
		dismissedUsers:   make(map[int]int64),
		dismissedTokens:  make(map[int]int64),
		disableUserFn:    defaultDisableUserByRisk,
		disableTokenFn:   defaultDisableTokenByRisk,
	}
}

func (e *riskControlEngine) nowUnix() int64 {
	if e.nowFn != nil {
		return e.nowFn().Unix()
	}
	return time.Now().Unix()
}

func defaultDisableUserByRisk(userID int) error {
	if model.DB == nil || userID <= 0 {
		return nil
	}
	user, err := model.GetUserById(userID, false)
	if err != nil {
		return err
	}
	if user.Role >= common.RoleAdminUser {
		return nil
	}
	if user.Status == common.UserStatusDisabled {
		return nil
	}
	user.Status = common.UserStatusDisabled
	if err := user.Update(false); err != nil {
		return err
	}
	if err := model.InvalidateUserTokensCache(user.Id); err != nil {
		common.SysLog(common.LogText("risk control: failed to invalidate tokens cache for user %d: %s", user.Id, err.Error()))
	}
	return nil
}

func defaultDisableTokenByRisk(tokenID int) error {
	if model.DB == nil || tokenID <= 0 {
		return nil
	}
	token, err := model.GetTokenById(tokenID)
	if err != nil {
		return err
	}
	if user, uErr := model.GetUserCache(token.UserId); uErr == nil && user.Role >= common.RoleAdminUser {
		return nil
	}
	if token.Status == common.TokenStatusDisabled {
		return nil
	}
	token.Status = common.TokenStatusDisabled
	return token.SelectUpdate()
}

// CheckAndObserveRiskRequest records live request metadata (IP, User-Agent,
// /v1/models probes, IP->user mapping) and returns whether the request is allowed.
func CheckAndObserveRiskRequest(userID int, username string, userRole int, tokenID int, tokenName string, clientIP string, userAgent string, path string) (bool, *RiskTempBlock) {
	return defaultRiskEngine.checkAndObserveRequest(userID, username, userRole, tokenID, tokenName, clientIP, userAgent, path)
}

// RecordRiskViolation records an explicit policy block (content-moderation,
// request-filter, client-restriction, etc.) into the risk engine.
func RecordRiskViolation(userID int, username string, userRole int, tokenID int, tokenName string, clientIP string, userAgent string, code string, detail string) {
	defaultRiskEngine.recordViolation(userID, username, userRole, tokenID, tokenName, clientIP, userAgent, code, detail)
}

func isModelsEndpointPath(path string) bool {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(path)), "/")
	switch trimmed {
	case "/v1/models", "/v1beta/models", "/v1beta/openai/models":
		return true
	default:
		return strings.HasPrefix(trimmed, "/v1/models/")
	}
}

func normalizeUserAgent(raw string) string {
	ua := strings.TrimSpace(raw)
	if ua == "" {
		return ""
	}
	if len(ua) > 128 {
		ua = ua[:128]
	}
	return ua
}

func (e *riskControlEngine) checkAndObserveRequest(userID int, username string, userRole int, tokenID int, tokenName string, clientIP string, userAgent string, path string) (bool, *RiskTempBlock) {
	cfg := risk_control_setting.GetConfig()
	if !cfg.Enabled || userID <= 0 || risk_control_setting.IsUserExempt(userID) {
		return true, nil
	}

	now := e.nowUnix()
	windowSec := int64(cfg.WindowMinutes) * 60
	ip := strings.TrimSpace(clientIP)
	ua := normalizeUserAgent(userAgent)
	isModels := isModelsEndpointPath(path)

	var pendingActions []pendingEnforcement

	e.mu.Lock()
	e.maybeCleanupLocked(now, windowSec)

	// Admins/root are never blocked by temporary blocks.
	if userRole < common.RoleAdminUser {
		userBlocked, tokenBlocked := e.userBlocks[userID] != nil, e.tokenBlocks[tokenID] != nil
		if block := e.activeBlockLocked(e.userBlocks, userID, now); block != nil {
			copied := *block
			e.mu.Unlock()
			return false, &copied
		}
		if userBlocked {
			e.resetUserStatsLocked(userID, now)
		}
		if tokenID > 0 {
			if block := e.activeBlockLocked(e.tokenBlocks, tokenID, now); block != nil {
				copied := *block
				e.mu.Unlock()
				return false, &copied
			}
			if tokenBlocked {
				e.resetTokenStatsLocked(tokenID, now)
			}
		}
	}

	userWin := e.getOrCreateEntityLocked(e.users, userID, riskMaxTrackedUsers, now)
	userWin.userID = userID
	if username != "" {
		userWin.username = username
	}
	if userRole > 0 {
		userWin.userRole = userRole
	}
	userWin.lastSeen = now
	recordNetworkSignals(userWin, ip, ua, isModels, now)

	var tokenWin *riskEntityWindow
	if tokenID > 0 {
		tokenWin = e.getOrCreateEntityLocked(e.tokens, tokenID, riskMaxTrackedTokens, now)
		tokenWin.userID = userID
		if username != "" {
			tokenWin.username = username
		}
		if userRole > 0 {
			tokenWin.userRole = userRole
		}
		tokenWin.tokenID = tokenID
		if tokenName != "" {
			tokenWin.tokenName = tokenName
		}
		tokenWin.lastSeen = now
		recordNetworkSignals(tokenWin, ip, ua, isModels, now)
	}

	sameIPCount := 0
	if ip != "" {
		sameIPCount = e.recordIPUserLocked(ip, userID, username, now, windowSec)
	}

	pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, userWin, false, sameIPCount, ip, now, windowSec)...)
	if tokenWin != nil {
		pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, tokenWin, true, 0, "", now, windowSec)...)
	}

	var newlyBlocked *RiskTempBlock
	if userRole < common.RoleAdminUser {
		if block := e.activeBlockLocked(e.userBlocks, userID, now); block != nil {
			copied := *block
			newlyBlocked = &copied
		} else if tokenID > 0 {
			if block := e.activeBlockLocked(e.tokenBlocks, tokenID, now); block != nil {
				copied := *block
				newlyBlocked = &copied
			}
		}
	}
	e.mu.Unlock()

	e.executePendingEnforcements(pendingActions)
	if newlyBlocked != nil {
		return false, newlyBlocked
	}
	if userRole < common.RoleAdminUser {
		for _, item := range pendingActions {
			if item.action == risk_control_setting.ActionDisableUser || item.action == risk_control_setting.ActionDisableToken {
				return false, &RiskTempBlock{
					TargetType: "user",
					TargetID:   userID,
					UserID:     userID,
					Username:   username,
					TokenName:  tokenName,
					Rule:       item.rule,
					Reason:     item.detail,
					CreatedAt:  now,
					ExpiresAt:  now,
					Auto:       true,
				}
			}
		}
	}
	return true, nil
}

func (e *riskControlEngine) observeLog(obs model.RiskLogObservation) {
	cfg := risk_control_setting.GetConfig()
	if !cfg.Enabled || obs.UserId <= 0 || risk_control_setting.IsUserExempt(obs.UserId) {
		return
	}

	now := obs.Timestamp
	if now <= 0 {
		now = e.nowUnix()
	}
	windowSec := int64(cfg.WindowMinutes) * 60
	ip := strings.TrimSpace(obs.ClientIP)
	ua := normalizeUserAgent(obs.UserAgent)
	violationCode := detectLogViolationCode(obs.Content, obs.Other)

	var pendingActions []pendingEnforcement

	e.mu.Lock()
	e.maybeCleanupLocked(now, windowSec)

	userWin := e.getOrCreateEntityLocked(e.users, obs.UserId, riskMaxTrackedUsers, now)
	userWin.userID = obs.UserId
	if obs.Username != "" {
		userWin.username = obs.Username
	}
	if obs.UserRole > 0 {
		userWin.userRole = obs.UserRole
	}
	userWin.lastSeen = max(userWin.lastSeen, now)
	recordLogSignals(userWin, obs, ip, ua, violationCode, now)

	var tokenWin *riskEntityWindow
	if obs.TokenId > 0 {
		tokenWin = e.getOrCreateEntityLocked(e.tokens, obs.TokenId, riskMaxTrackedTokens, now)
		tokenWin.userID = obs.UserId
		if obs.Username != "" {
			tokenWin.username = obs.Username
		}
		if obs.UserRole > 0 {
			tokenWin.userRole = obs.UserRole
		}
		tokenWin.tokenID = obs.TokenId
		if obs.TokenName != "" {
			tokenWin.tokenName = obs.TokenName
		}
		tokenWin.lastSeen = max(tokenWin.lastSeen, now)
		recordLogSignals(tokenWin, obs, ip, ua, violationCode, now)
	}

	sameIPCount := 0
	if ip != "" {
		sameIPCount = e.recordIPUserLocked(ip, obs.UserId, obs.Username, now, windowSec)
	}

	pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, userWin, false, sameIPCount, ip, now, windowSec)...)
	if tokenWin != nil {
		pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, tokenWin, true, 0, "", now, windowSec)...)
	}
	e.mu.Unlock()

	e.executePendingEnforcements(pendingActions)
}

func (e *riskControlEngine) recordViolation(userID int, username string, userRole int, tokenID int, tokenName string, clientIP string, userAgent string, code string, detail string) {
	cfg := risk_control_setting.GetConfig()
	if !cfg.Enabled || userID <= 0 || risk_control_setting.IsUserExempt(userID) {
		return
	}
	now := e.nowUnix()
	windowSec := int64(cfg.WindowMinutes) * 60
	ip := strings.TrimSpace(clientIP)
	ua := normalizeUserAgent(userAgent)
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		cleanCode = "policy_rejected"
	}

	var pendingActions []pendingEnforcement

	e.mu.Lock()
	e.maybeCleanupLocked(now, windowSec)

	userWin := e.getOrCreateEntityLocked(e.users, userID, riskMaxTrackedUsers, now)
	userWin.userID = userID
	if username != "" {
		userWin.username = username
	}
	if userRole > 0 {
		userWin.userRole = userRole
	}
	userWin.lastSeen = now
	if ip != "" {
		setBoundedTimestamp(userWin.ipSeen, ip, now, riskMaxDistinctKeys)
	}
	if ua != "" {
		setBoundedTimestamp(userWin.uaSeen, ua, now, riskMaxDistinctKeys)
	}
	userWin.violationEvents = appendBounded(userWin.violationEvents, riskViolationSample{ts: now, code: cleanCode, detail: truncateRiskText(detail, 120)}, riskMaxSamplesPerEntity)

	var tokenWin *riskEntityWindow
	if tokenID > 0 {
		tokenWin = e.getOrCreateEntityLocked(e.tokens, tokenID, riskMaxTrackedTokens, now)
		tokenWin.userID = userID
		if username != "" {
			tokenWin.username = username
		}
		if userRole > 0 {
			tokenWin.userRole = userRole
		}
		tokenWin.tokenID = tokenID
		if tokenName != "" {
			tokenWin.tokenName = tokenName
		}
		tokenWin.lastSeen = now
		if ip != "" {
			setBoundedTimestamp(tokenWin.ipSeen, ip, now, riskMaxDistinctKeys)
		}
		if ua != "" {
			setBoundedTimestamp(tokenWin.uaSeen, ua, now, riskMaxDistinctKeys)
		}
		tokenWin.violationEvents = appendBounded(tokenWin.violationEvents, riskViolationSample{ts: now, code: cleanCode, detail: truncateRiskText(detail, 120)}, riskMaxSamplesPerEntity)
	}

	pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, userWin, false, 0, "", now, windowSec)...)
	if tokenWin != nil {
		pendingActions = append(pendingActions, e.evaluateRealtimeLocked(cfg, tokenWin, true, 0, "", now, windowSec)...)
	}
	e.mu.Unlock()

	e.executePendingEnforcements(pendingActions)
}

func recordNetworkSignals(win *riskEntityWindow, ip string, ua string, isModels bool, now int64) {
	if ip != "" {
		setBoundedTimestamp(win.ipSeen, ip, now, riskMaxDistinctKeys)
	}
	if ua != "" {
		setBoundedTimestamp(win.uaSeen, ua, now, riskMaxDistinctKeys)
		if matched, sig := risk_control_setting.MatchesRelayUserAgent(ua); matched {
			setBoundedTimestamp(win.relayUASeen, sig, now, 16)
			setBoundedTimestamp(win.scanRelayUASeen, sig, now, 16)
		}
	}
	if isModels {
		win.modelsProbeTimes = appendBounded(win.modelsProbeTimes, now, riskMaxSamplesPerEntity)
	}
}

func recordLogSignals(win *riskEntityWindow, obs model.RiskLogObservation, ip string, ua string, violationCode string, now int64) {
	if ip != "" {
		setBoundedTimestamp(win.ipSeen, ip, now, riskMaxDistinctKeys)
	}
	if ua != "" {
		setBoundedTimestamp(win.uaSeen, ua, now, riskMaxDistinctKeys)
		if matched, sig := risk_control_setting.MatchesRelayUserAgent(ua); matched {
			setBoundedTimestamp(win.relayUASeen, sig, now, 16)
			setBoundedTimestamp(win.scanRelayUASeen, sig, now, 16)
		}
	}
	if obs.ModelName != "" {
		setBoundedTimestamp(win.modelSeen, obs.ModelName, now, riskMaxDistinctModels)
		setBoundedTimestamp(win.scanModelSeen, obs.ModelName, now, riskMaxDistinctModels)
	}
	hourBucket := now / 3600
	if win.activeHours == nil {
		win.activeHours = make(map[int64]int)
	}
	if len(win.activeHours) < 168 || win.activeHours[hourBucket] > 0 {
		win.activeHours[hourBucket]++
	}
	tokens := max(0, obs.PromptTokens) + max(0, obs.CompletionTokens)
	win.requestEvents = appendBounded(win.requestEvents, riskReqSample{
		ts:      now,
		tokens:  tokens,
		isError: obs.IsError,
	}, riskMaxSamplesPerEntity)
	if violationCode != "" {
		// Avoid duplicating if RecordRiskViolation already logged this exact violation within 2 seconds.
		duplicate := false
		for i := len(win.violationEvents) - 1; i >= 0; i-- {
			if now-win.violationEvents[i].ts > 2 {
				break
			}
			if win.violationEvents[i].code == violationCode {
				duplicate = true
				break
			}
		}
		if !duplicate {
			win.violationEvents = appendBounded(win.violationEvents, riskViolationSample{ts: now, code: violationCode}, riskMaxSamplesPerEntity)
		}
	}
}

func detectLogViolationCode(content string, other string) string {
	combined := strings.ToLower(content + " " + other)
	switch {
	case strings.Contains(combined, "moderation.flagged"), strings.Contains(combined, "content-moderation"):
		return "moderation.flagged"
	case strings.Contains(combined, "client_restricted"):
		return "client_restricted"
	case strings.Contains(combined, "request_rejected"):
		return "request_rejected"
	default:
		return ""
	}
}

type pendingEnforcement struct {
	action    string
	userID    int
	username  string
	userRole  int
	tokenID   int
	tokenName string
	rule      string
	category  string
	score     int
	detail    string
}

func (e *riskControlEngine) evaluateRealtimeLocked(cfg risk_control_setting.Config, win *riskEntityWindow, isToken bool, sameIPCount int, sameIP string, now int64, windowSec int64) []pendingEnforcement {
	cutoff := now - windowSec
	pruneEntityLocked(win, cutoff, now-int64(cfg.ScanHours)*3600)

	metrics := computeEntityWindowMetrics(win, cfg, sameIPCount, sameIP)
	score, _, _, triggers := evaluateRiskRules(cfg, metrics, isToken)
	if len(triggers) == 0 {
		return nil
	}

	targetType := "user"
	targetID := win.userID
	if isToken {
		targetType = "token"
		targetID = win.tokenID
	}

	var pending []pendingEnforcement
	for _, tr := range triggers {
		// Scope automatic actions cleanly so a single user+token request does not
		// emit duplicate events or create overlapping user+token temp blocks.
		if isToken && tr.Action != risk_control_setting.ActionDisableToken {
			continue
		}
		if !isToken && tr.Action == risk_control_setting.ActionDisableToken {
			continue
		}

		cooldownKey := fmt.Sprintf("%s:%d:%s", targetType, targetID, tr.Rule)
		if lastAt, ok := e.cooldowns[cooldownKey]; ok && now-lastAt < riskAutoCooldownSeconds {
			continue
		}
		e.cooldowns[cooldownKey] = now

		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: targetType,
			TargetID:   targetID,
			UserID:     win.userID,
			Username:   win.username,
			TokenID:    win.tokenID,
			TokenName:  win.tokenName,
			IP:         sameIP,
			Rule:       tr.Rule,
			Category:   tr.Category,
			Action:     tr.Action,
			Score:      score,
			Auto:       true,
			Detail:     tr.Detail,
		})

		if tr.Action == risk_control_setting.ActionAlert || win.userRole >= common.RoleAdminUser {
			continue
		}

		switch tr.Action {
		case risk_control_setting.ActionTempBlock:
			expiresAt := now + int64(cfg.TempBlockMinutes)*60
			if existing := e.userBlocks[win.userID]; existing != nil && existing.ExpiresAt > now {
				continue
			}
			e.userBlocks[win.userID] = &RiskTempBlock{
				TargetType: "user",
				TargetID:   win.userID,
				UserID:     win.userID,
				Username:   win.username,
				TokenName:  win.tokenName,
				Rule:       tr.Rule,
				Reason:     tr.Detail,
				CreatedAt:  now,
				ExpiresAt:  expiresAt,
				Auto:       true,
			}
			e.userBlockTimes[win.userID] = appendBounded(e.userBlockTimes[win.userID], now, riskMaxSamplesPerEntity)
			pending = append(pending, pendingEnforcement{
				action:    risk_control_setting.ActionTempBlock,
				userID:    win.userID,
				username:  win.username,
				userRole:  win.userRole,
				tokenID:   win.tokenID,
				tokenName: win.tokenName,
				rule:      tr.Rule,
				category:  tr.Category,
				score:     score,
				detail:    tr.Detail,
			})
		case risk_control_setting.ActionDisableToken:
			if win.tokenID > 0 {
				pending = append(pending, pendingEnforcement{
					action:    risk_control_setting.ActionDisableToken,
					userID:    win.userID,
					username:  win.username,
					userRole:  win.userRole,
					tokenID:   win.tokenID,
					tokenName: win.tokenName,
					rule:      tr.Rule,
					category:  tr.Category,
					score:     score,
					detail:    tr.Detail,
				})
			}
		case risk_control_setting.ActionDisableUser:
			pending = append(pending, pendingEnforcement{
				action:    risk_control_setting.ActionDisableUser,
				userID:    win.userID,
				username:  win.username,
				userRole:  win.userRole,
				tokenID:   win.tokenID,
				tokenName: win.tokenName,
				rule:      tr.Rule,
				category:  tr.Category,
				score:     score,
				detail:    tr.Detail,
			})
		}
	}
	return pending
}

func (e *riskControlEngine) executePendingEnforcements(items []pendingEnforcement) {
	for _, item := range items {
		switch item.action {
		case risk_control_setting.ActionDisableToken:
			if e.disableTokenFn != nil {
				if err := e.disableTokenFn(item.tokenID); err != nil {
					common.SysError(common.LogText("risk control: auto disable token %d failed: %s", item.tokenID, err.Error()))
					continue
				}
			}
			recordRiskAuditLog(nil, common.RoleRootUser, item.userID, "risk_control.auto_disable_token", map[string]any{
				"user_id":    item.userID,
				"username":   item.username,
				"token_id":   item.tokenID,
				"token_name": item.tokenName,
				"rule":       item.rule,
				"score":      item.score,
				"detail":     item.detail,
			})
		case risk_control_setting.ActionDisableUser:
			if e.disableUserFn != nil {
				if err := e.disableUserFn(item.userID); err != nil {
					common.SysError(common.LogText("risk control: auto disable user %d failed: %s", item.userID, err.Error()))
					continue
				}
			}
			recordRiskAuditLog(nil, common.RoleRootUser, item.userID, "risk_control.auto_disable_user", map[string]any{
				"user_id":  item.userID,
				"username": item.username,
				"rule":     item.rule,
				"score":    item.score,
				"detail":   item.detail,
			})
		case risk_control_setting.ActionTempBlock:
			recordRiskAuditLog(nil, common.RoleRootUser, item.userID, "risk_control.auto_temp_block", map[string]any{
				"user_id":    item.userID,
				"username":   item.username,
				"token_id":   item.tokenID,
				"token_name": item.tokenName,
				"rule":       item.rule,
				"score":      item.score,
				"detail":     item.detail,
			})
			cfg := risk_control_setting.GetConfig()
			if cfg.AutoDisableAfterBlocks <= 0 {
				continue
			}
			now := e.nowUnix()
			blockCount := e.countAutoTempBlocks(item.userID, cfg, now)
			if blockCount < cfg.AutoDisableAfterBlocks {
				continue
			}
			detail := fmt.Sprintf("Auto-disabled after %d temporary blocks (%s)", blockCount, item.detail)
			if e.disableUserFn != nil {
				if err := e.disableUserFn(item.userID); err != nil {
					common.SysError(common.LogText("risk control: auto disable user %d failed: %s", item.userID, err.Error()))
					continue
				}
			}
			e.mu.Lock()
			delete(e.userBlocks, item.userID)
			e.appendEventLocked(RiskEvent{
				Timestamp:  now,
				TargetType: "user",
				TargetID:   item.userID,
				UserID:     item.userID,
				Username:   item.username,
				TokenID:    item.tokenID,
				TokenName:  item.tokenName,
				Rule:       "auto_disable_after_blocks",
				Category:   item.category,
				Action:     risk_control_setting.ActionDisableUser,
				Score:      item.score,
				Auto:       true,
				Detail:     detail,
			})
			e.mu.Unlock()
			recordRiskAuditLog(nil, common.RoleRootUser, item.userID, "risk_control.auto_disable_user", map[string]any{
				"user_id":     item.userID,
				"username":    item.username,
				"rule":        "auto_disable_after_blocks",
				"score":       item.score,
				"block_count": blockCount,
				"detail":      detail,
			})
		}
	}
}

func recordRiskAuditLog(c *gin.Context, actorRole int, targetUserID int, action string, params map[string]any) {
	if model.LOG_DB == nil {
		return
	}
	content := action
	if detail, ok := params["detail"].(string); ok && detail != "" {
		content = action + ": " + detail
	}
	var adminInfo *model.AuditAdminInfo
	if c != nil {
		adminInfo = &model.AuditAdminInfo{
			AdminID:       c.GetInt("id"),
			AdminUsername: c.GetString("username"),
			AdminRole:     c.GetInt("role"),
		}
		common.SetContextKey(c, constant.ContextKeyAuditLogged, true)
		model.RecordOperationAuditLog(targetUserID, actorRole, content, c.ClientIP(), action, params, adminInfo, nil, c)
		return
	}
	model.RecordOperationAuditLog(targetUserID, actorRole, content, "", action, params, nil, nil)
}

func computeEntityWindowMetrics(win *riskEntityWindow, cfg risk_control_setting.Config, sameIPCount int, sameIP string) riskEvalMetrics {
	sustainedReqs := 0
	for _, cnt := range win.activeHours {
		sustainedReqs += cnt
	}
	m := riskEvalMetrics{
		ModelsProbeCount:  len(win.modelsProbeTimes),
		DistinctModels:    len(win.modelSeen),
		DistinctIPs:       len(win.ipSeen),
		DistinctUAs:       len(win.uaSeen),
		RelayMatches:      len(win.relayUASeen),
		ActiveHours:       len(win.activeHours),
		SustainedRequests: sustainedReqs,
		SustainedModels:   len(win.scanModelSeen),
		Violations:        len(win.violationEvents),
		SameIPMaxUsers:    sameIPCount,
		SameIPAddress:     sameIP,
	}
	maxTiny := cfg.Rules.TinyProbeRatio.MaxTokensPerReq
	for _, sample := range win.requestEvents {
		m.Requests++
		if sample.isError {
			m.ErrorCount++
		} else {
			m.TotalTokens += int64(sample.tokens)
			if sample.tokens <= maxTiny {
				m.TinyCount++
			}
		}
	}
	m.SustainedRequests = max(m.SustainedRequests, m.Requests)
	m.SustainedModels = max(m.SustainedModels, m.DistinctModels)
	if len(win.relayUASeen) > 0 {
		m.SampleRelayUAs = sortedTopKeys(win.relayUASeen, 5)
	} else if len(win.scanRelayUASeen) > 0 {
		m.SampleRelayUAs = sortedTopKeys(win.scanRelayUASeen, 5)
	}
	if len(win.violationEvents) > 0 {
		codeCounts := make(map[string]int64)
		for _, v := range win.violationEvents {
			codeCounts[v.code]++
		}
		m.SampleViolationCodes = sortedTopKeys(codeCounts, 5)
	}
	return m
}

func evaluateRiskRules(cfg risk_control_setting.Config, m riskEvalMetrics, isToken bool) (int, string, []string, []RiskTrigger) {
	var triggers []RiskTrigger
	catSet := make(map[string]bool)
	addTrigger := func(rule, category, action string, weight int, value, threshold, detail string) {
		triggers = append(triggers, RiskTrigger{
			Rule:      rule,
			Category:  category,
			Weight:    weight,
			Action:    action,
			Value:     value,
			Threshold: threshold,
			Detail:    detail,
		})
		catSet[category] = true
	}

	if r := cfg.Rules.ModelsProbe; r.Enabled && m.ModelsProbeCount >= r.MinCount {
		addTrigger(
			risk_control_setting.RuleModelsProbe,
			risk_control_setting.CategoryProbe,
			r.Action,
			r.Weight,
			strconv.Itoa(m.ModelsProbeCount),
			fmt.Sprintf(">=%d", r.MinCount),
			fmt.Sprintf("/v1/models probed %d times", m.ModelsProbeCount),
		)
	}

	successReqs := m.Requests - m.ErrorCount
	avgTokens := 0
	if successReqs > 0 {
		avgTokens = int(m.TotalTokens / int64(successReqs))
	}
	if r := cfg.Rules.ModelSweep; r.Enabled && m.DistinctModels >= r.MinDistinctModels && (r.MaxAvgTokens == 0 || (successReqs > 0 && avgTokens <= r.MaxAvgTokens)) {
		addTrigger(
			risk_control_setting.RuleModelSweep,
			risk_control_setting.CategoryProbe,
			r.Action,
			r.Weight,
			fmt.Sprintf("%d models (avg %d tok)", m.DistinctModels, avgTokens),
			fmt.Sprintf(">=%d models, <=%d avg tok", r.MinDistinctModels, r.MaxAvgTokens),
			fmt.Sprintf("Swept %d distinct models with avg %d tokens", m.DistinctModels, avgTokens),
		)
	}

	if r := cfg.Rules.TinyProbeRatio; r.Enabled && successReqs >= r.MinRequests {
		ratio := m.TinyCount * 100 / successReqs
		if ratio >= r.MinRatioPercent {
			addTrigger(
				risk_control_setting.RuleTinyProbeRatio,
				risk_control_setting.CategoryProbe,
				r.Action,
				r.Weight,
				fmt.Sprintf("%d/%d (%d%%)", m.TinyCount, successReqs, ratio),
				fmt.Sprintf(">=%d reqs, >=%d%% <=%d tok", r.MinRequests, r.MinRatioPercent, r.MaxTokensPerReq),
				fmt.Sprintf("%d%% of %d requests used <=%d tokens", ratio, successReqs, r.MaxTokensPerReq),
			)
		}
	}

	if r := cfg.Rules.ErrorBurst; r.Enabled && m.ErrorCount >= r.MinErrors && m.Requests > 0 {
		errRate := m.ErrorCount * 100 / m.Requests
		if errRate >= r.MinErrorRatePercent {
			addTrigger(
				risk_control_setting.RuleErrorBurst,
				risk_control_setting.CategoryProbe,
				r.Action,
				r.Weight,
				fmt.Sprintf("%d/%d (%d%%)", m.ErrorCount, m.Requests, errRate),
				fmt.Sprintf(">=%d errs, >=%d%%", r.MinErrors, r.MinErrorRatePercent),
				fmt.Sprintf("%d errors (%d%% error rate)", m.ErrorCount, errRate),
			)
		}
	}

	if r := cfg.Rules.MultiIP; r.Enabled && m.DistinctIPs >= r.MinDistinctIPs {
		addTrigger(
			risk_control_setting.RuleMultiIP,
			risk_control_setting.CategoryDistribution,
			r.Action,
			r.Weight,
			strconv.Itoa(m.DistinctIPs),
			fmt.Sprintf(">=%d IPs", r.MinDistinctIPs),
			fmt.Sprintf("Accessed from %d distinct IPs", m.DistinctIPs),
		)
	}

	if r := cfg.Rules.MultiUA; r.Enabled && m.DistinctUAs >= r.MinDistinctUAs {
		addTrigger(
			risk_control_setting.RuleMultiUA,
			risk_control_setting.CategoryDistribution,
			r.Action,
			r.Weight,
			strconv.Itoa(m.DistinctUAs),
			fmt.Sprintf(">=%d UAs", r.MinDistinctUAs),
			fmt.Sprintf("Used %d distinct User-Agents", m.DistinctUAs),
		)
	}

	if r := cfg.Rules.RelayProxy; r.Enabled && m.RelayMatches > 0 && m.Requests >= r.MinRequests && m.DistinctModels >= r.MinDistinctModels {
		sigText := strings.Join(m.SampleRelayUAs, ", ")
		addTrigger(
			risk_control_setting.RuleRelayProxy,
			risk_control_setting.CategoryRelay,
			r.Action,
			r.Weight,
			fmt.Sprintf("%d reqs / %d models", m.Requests, m.DistinctModels),
			fmt.Sprintf("Relay UA + >=%d reqs + >=%d models", r.MinRequests, r.MinDistinctModels),
			fmt.Sprintf("Matched relay UA (%s) across %d requests and %d models", sigText, m.Requests, m.DistinctModels),
		)
	}

	sustainedReqs := max(m.SustainedRequests, m.Requests)
	sustainedModels := max(m.SustainedModels, m.DistinctModels)
	if r := cfg.Rules.SustainedRelay; r.Enabled && m.ActiveHours >= r.MinActiveHours && sustainedReqs >= r.MinRequests && sustainedModels >= r.MinDistinctModels && m.DistinctIPs >= r.MinDistinctIPs {
		addTrigger(
			risk_control_setting.RuleSustainedRelay,
			risk_control_setting.CategoryRelay,
			r.Action,
			r.Weight,
			fmt.Sprintf("%dh / %d IPs / %d reqs / %d models", m.ActiveHours, m.DistinctIPs, sustainedReqs, sustainedModels),
			fmt.Sprintf(">=%dh, >=%d IPs, >=%d reqs, >=%d models", r.MinActiveHours, r.MinDistinctIPs, r.MinRequests, r.MinDistinctModels),
			fmt.Sprintf("Active across %d hours from %d IPs with %d requests and %d models", m.ActiveHours, m.DistinctIPs, sustainedReqs, sustainedModels),
		)
	}

	if r := cfg.Rules.PolicyViolationBurst; r.Enabled && m.Violations >= r.MinViolations {
		codes := strings.Join(m.SampleViolationCodes, ", ")
		detail := fmt.Sprintf("Triggered %d policy blocks", m.Violations)
		if codes != "" {
			detail = fmt.Sprintf("Triggered %d policy blocks (%s)", m.Violations, codes)
		}
		addTrigger(
			risk_control_setting.RulePolicyViolationBurst,
			risk_control_setting.CategoryViolation,
			r.Action,
			r.Weight,
			strconv.Itoa(m.Violations),
			fmt.Sprintf(">=%d blocks", r.MinViolations),
			detail,
		)
	}

	if !isToken {
		if r := cfg.Rules.SameIPMultiAccount; r.Enabled && m.SameIPMaxUsers >= r.MinDistinctUsers {
			detail := fmt.Sprintf("Shared IP with %d accounts", m.SameIPMaxUsers)
			if m.SameIPAddress != "" {
				detail = fmt.Sprintf("IP %s shared by %d accounts", m.SameIPAddress, m.SameIPMaxUsers)
			}
			addTrigger(
				risk_control_setting.RuleSameIPMultiAccount,
				risk_control_setting.CategoryViolation,
				r.Action,
				r.Weight,
				strconv.Itoa(m.SameIPMaxUsers),
				fmt.Sprintf(">=%d accounts", r.MinDistinctUsers),
				detail,
			)
		}
	}

	score := 0
	for _, tr := range triggers {
		score += tr.Weight
	}
	if score > 100 {
		score = 100
	}
	level := "low"
	switch {
	case score >= 70:
		level = "high"
	case score >= 35:
		level = "medium"
	case score == 0:
		level = ""
	}
	categories := make([]string, 0, len(catSet))
	for _, cat := range []string{
		risk_control_setting.CategoryProbe,
		risk_control_setting.CategoryDistribution,
		risk_control_setting.CategoryRelay,
		risk_control_setting.CategoryViolation,
	} {
		if catSet[cat] {
			categories = append(categories, cat)
		}
	}
	return score, level, categories, triggers
}

func (e *riskControlEngine) resetUserStatsLocked(userID int, now int64) {
	delete(e.users, userID)
	e.dismissedUsers[userID] = now
	for key := range e.cooldowns {
		if strings.HasPrefix(key, fmt.Sprintf("user:%d:", userID)) {
			delete(e.cooldowns, key)
		}
	}
}

func (e *riskControlEngine) resetTokenStatsLocked(tokenID int, now int64) {
	delete(e.tokens, tokenID)
	e.dismissedTokens[tokenID] = now
	for key := range e.cooldowns {
		if strings.HasPrefix(key, fmt.Sprintf("token:%d:", tokenID)) {
			delete(e.cooldowns, key)
		}
	}
}

func (e *riskControlEngine) resetUserBlockCountLocked(userID int, now int64) {
	delete(e.userBlockTimes, userID)
	e.userBlockResetAt[userID] = now
}

// ResetRiskUserBlockCount clears the escalation count for automatic disables
// when an administrator re-enables a user through user management.
func ResetRiskUserBlockCount(userID int) {
	if userID <= 0 {
		return
	}
	e := defaultRiskEngine
	e.mu.Lock()
	e.resetUserBlockCountLocked(userID, e.nowUnix())
	e.mu.Unlock()
}

func (e *riskControlEngine) countAutoTempBlocks(userID int, cfg risk_control_setting.Config, now int64) int {
	if userID <= 0 {
		return 0
	}
	windowCutoff := now - int64(cfg.ScanHours)*3600
	cutoff := windowCutoff
	e.mu.Lock()
	if resetAt := e.userBlockResetAt[userID]; resetAt > cutoff {
		cutoff = resetAt
	}
	memCount := 0
	kept := e.userBlockTimes[userID][:0]
	for _, ts := range e.userBlockTimes[userID] {
		if ts >= windowCutoff {
			kept = append(kept, ts)
			if ts >= cutoff {
				memCount++
			}
		}
	}
	if len(kept) == 0 {
		delete(e.userBlockTimes, userID)
	} else {
		e.userBlockTimes[userID] = kept
	}
	e.mu.Unlock()

	if model.LOG_DB == nil {
		return memCount
	}
	var lastEnable int64
	if err := model.LOG_DB.Model(&model.AuditLog{}).
		Select("COALESCE(MAX(created_at), 0)").
		Where("user_id = ? AND action = ? AND created_at >= ?", userID, "risk_control.enable_user", windowCutoff).
		Scan(&lastEnable).Error; err != nil {
		common.SysError(common.LogText("risk control: failed to check re-enable history for user %d: %s", userID, err.Error()))
	}
	query := model.LOG_DB.Model(&model.AuditLog{}).
		Where("user_id = ? AND action = ?", userID, "risk_control.auto_temp_block")
	if lastEnable > 0 && lastEnable >= cutoff {
		// Strictly greater avoids re-counting pre-enable blocks in the same second;
		// memCount still captures any new block recorded after re-enable.
		query = query.Where("created_at > ?", lastEnable)
	} else {
		query = query.Where("created_at >= ?", cutoff)
	}
	var dbCount int64
	if err := query.Count(&dbCount).Error; err != nil {
		common.SysError(common.LogText("risk control: failed to count temp blocks for user %d: %s", userID, err.Error()))
		return memCount
	}
	return max(memCount, int(dbCount))
}

// ResetRiskTokenStats starts fresh risk observations when a disabled token is
// enabled again through token management.
func ResetRiskTokenStats(tokenID int) {
	if tokenID <= 0 {
		return
	}
	e := defaultRiskEngine
	e.mu.Lock()
	e.resetTokenStatsLocked(tokenID, e.nowUnix())
	e.mu.Unlock()
}

func (e *riskControlEngine) activeBlockLocked(blocks map[int]*RiskTempBlock, id int, now int64) *RiskTempBlock {
	block, ok := blocks[id]
	if !ok || block == nil {
		return nil
	}
	if block.ExpiresAt <= now {
		delete(blocks, id)
		return nil
	}
	return block
}

func (e *riskControlEngine) getOrCreateEntityLocked(store map[int]*riskEntityWindow, id int, maxSize int, now int64) *riskEntityWindow {
	if win, ok := store[id]; ok {
		return win
	}
	if len(store) >= maxSize {
		// Evict oldest seen entity to keep memory bounded.
		oldestID := 0
		var oldestTs int64 = 1<<62 - 1
		for k, v := range store {
			if v.lastSeen < oldestTs {
				oldestTs = v.lastSeen
				oldestID = k
			}
		}
		if oldestID != 0 {
			delete(store, oldestID)
		}
	}
	win := &riskEntityWindow{
		lastSeen:        now,
		ipSeen:          make(map[string]int64),
		uaSeen:          make(map[string]int64),
		relayUASeen:     make(map[string]int64),
		scanRelayUASeen: make(map[string]int64),
		modelSeen:       make(map[string]int64),
		scanModelSeen:   make(map[string]int64),
		activeHours:     make(map[int64]int),
	}
	store[id] = win
	return win
}

func (e *riskControlEngine) recordIPUserLocked(ip string, userID int, username string, now int64, windowSec int64) int {
	users := e.ipUsers[ip]
	if users == nil {
		if len(e.ipUsers) >= riskMaxTrackedIPs {
			for k, v := range e.ipUsers {
				if len(v) <= 1 {
					delete(e.ipUsers, k)
					break
				}
			}
		}
		users = make(map[int]*riskIPUserRef)
		e.ipUsers[ip] = users
	}
	cutoff := now - windowSec
	for uid, ref := range users {
		if ref.lastSeen < cutoff {
			delete(users, uid)
		}
	}
	ref, ok := users[userID]
	if !ok {
		ref = &riskIPUserRef{userID: userID}
		users[userID] = ref
	}
	if username != "" {
		ref.username = username
	}
	ref.count++
	ref.lastSeen = now
	return len(users)
}

func (e *riskControlEngine) appendEventLocked(ev RiskEvent) {
	e.eventSeq++
	ev.ID = fmt.Sprintf("re_%d_%d", ev.Timestamp, e.eventSeq)
	e.events = append(e.events, ev)
	if len(e.events) > riskMaxRecentEvents {
		e.events = e.events[len(e.events)-riskMaxRecentEvents:]
	}
}

func (e *riskControlEngine) maybeCleanupLocked(now int64, windowSec int64) {
	if now-e.lastCleanupAt < riskMinCleanupIntervalSec {
		return
	}
	e.lastCleanupAt = now
	cutoff := now - windowSec
	for id, block := range e.userBlocks {
		if block.ExpiresAt <= now {
			delete(e.userBlocks, id)
			e.resetUserStatsLocked(id, now)
		}
	}
	for id, block := range e.tokenBlocks {
		if block.ExpiresAt <= now {
			delete(e.tokenBlocks, id)
			e.resetTokenStatsLocked(id, now)
		}
	}
	blockRetentionCutoff := now - 168*3600
	for id, times := range e.userBlockTimes {
		kept := times[:0]
		for _, ts := range times {
			if ts >= blockRetentionCutoff {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(e.userBlockTimes, id)
		} else {
			e.userBlockTimes[id] = kept
		}
	}
	for id, ts := range e.userBlockResetAt {
		if ts < blockRetentionCutoff {
			delete(e.userBlockResetAt, id)
		}
	}
	for k, ts := range e.cooldowns {
		if now-ts > riskAutoCooldownSeconds*2 {
			delete(e.cooldowns, k)
		}
	}
	staleCutoff := now - max(windowSec*2, 3600)
	for id, win := range e.users {
		if win.lastSeen < staleCutoff {
			delete(e.users, id)
		}
	}
	for id, win := range e.tokens {
		if win.lastSeen < staleCutoff {
			delete(e.tokens, id)
		}
	}
	for ip, refs := range e.ipUsers {
		for uid, ref := range refs {
			if ref.lastSeen < cutoff {
				delete(refs, uid)
			}
		}
		if len(refs) == 0 {
			delete(e.ipUsers, ip)
		}
	}
}

func pruneEntityLocked(win *riskEntityWindow, cutoff int64, scanCutoff int64) {
	pruneTimestampMap(win.ipSeen, cutoff)
	pruneTimestampMap(win.uaSeen, cutoff)
	pruneTimestampMap(win.relayUASeen, cutoff)
	pruneTimestampMap(win.scanRelayUASeen, scanCutoff)
	pruneTimestampMap(win.modelSeen, cutoff)
	pruneTimestampMap(win.scanModelSeen, scanCutoff)
	minHour := scanCutoff / 3600
	for h := range win.activeHours {
		if h < minHour {
			delete(win.activeHours, h)
		}
	}
	win.modelsProbeTimes = pruneInt64Slice(win.modelsProbeTimes, cutoff)
	win.requestEvents = pruneReqSlice(win.requestEvents, cutoff)
	win.violationEvents = pruneViolationSlice(win.violationEvents, cutoff)
}

func pruneTimestampMap(m map[string]int64, cutoff int64) {
	for k, ts := range m {
		if ts < cutoff {
			delete(m, k)
		}
	}
}

func pruneInt64Slice(items []int64, cutoff int64) []int64 {
	if len(items) == 0 {
		return items
	}
	kept := items[:0]
	for _, ts := range items {
		if ts >= cutoff {
			kept = append(kept, ts)
		}
	}
	return kept
}

func pruneReqSlice(items []riskReqSample, cutoff int64) []riskReqSample {
	if len(items) == 0 {
		return items
	}
	kept := items[:0]
	for _, item := range items {
		if item.ts >= cutoff {
			kept = append(kept, item)
		}
	}
	return kept
}

func pruneViolationSlice(items []riskViolationSample, cutoff int64) []riskViolationSample {
	if len(items) == 0 {
		return items
	}
	kept := items[:0]
	for _, item := range items {
		if item.ts >= cutoff {
			kept = append(kept, item)
		}
	}
	return kept
}

func setBoundedTimestamp(m map[string]int64, key string, ts int64, maxKeys int) {
	if _, ok := m[key]; ok {
		m[key] = ts
		return
	}
	if len(m) >= maxKeys {
		oldestKey := ""
		var oldestTs int64 = 1<<62 - 1
		for k, v := range m {
			if v < oldestTs {
				oldestTs = v
				oldestKey = k
			}
		}
		if oldestKey != "" {
			delete(m, oldestKey)
		}
	}
	m[key] = ts
}

func appendBounded[T any](items []T, item T, limit int) []T {
	items = append(items, item)
	if len(items) > limit {
		items = append([]T{}, items[len(items)-limit:]...)
	}
	return items
}

func sortedTopKeys(m map[string]int64, limit int) []string {
	type kv struct {
		k string
		v int64
	}
	pairs := make([]kv, 0, len(m))
	for k, v := range m {
		pairs = append(pairs, kv{k: k, v: v})
	}
	slices.SortFunc(pairs, func(a, b kv) int {
		if a.v != b.v {
			if a.v > b.v {
				return -1
			}
			return 1
		}
		return strings.Compare(a.k, b.k)
	})
	if len(pairs) > limit {
		pairs = pairs[:limit]
	}
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p.k
	}
	return out
}

func truncateRiskText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
