package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/risk_control_setting"
	"github.com/gin-gonic/gin"
)

const maxRiskScanLogs = 50000

var errRiskScanLimitReached = errors.New("risk scan log limit reached")

type RiskEntityStats struct {
	Requests         int   `json:"requests"`
	ErrorCount       int   `json:"error_count"`
	ErrorRatePercent int   `json:"error_rate_percent"`
	TinyCount        int   `json:"tiny_count"`
	TinyRatioPercent int   `json:"tiny_ratio_percent"`
	AvgTokens        int   `json:"avg_tokens"`
	ModelsProbeCount int   `json:"models_probe_count"`
	DistinctModels   int   `json:"distinct_models"`
	DistinctIPs      int   `json:"distinct_ips"`
	DistinctUAs      int   `json:"distinct_uas"`
	ActiveHours      int   `json:"active_hours"`
	Violations       int   `json:"violations"`
	SameIPMaxUsers   int   `json:"same_ip_max_users"`
	TotalQuota       int64 `json:"total_quota"`
}

type RiskUserItem struct {
	UserID           int             `json:"user_id"`
	Username         string          `json:"username"`
	UserStatus       int             `json:"user_status"`
	UserRole         int             `json:"user_role"`
	Score            int             `json:"score"`
	Level            string          `json:"level"`
	Categories       []string        `json:"categories"`
	Triggers         []RiskTrigger   `json:"triggers"`
	Stats            RiskEntityStats `json:"stats"`
	SampleIPs        []string        `json:"sample_ips"`
	SampleUAs        []string        `json:"sample_uas"`
	SampleModels     []string        `json:"sample_models"`
	TempBlockedUntil int64           `json:"temp_blocked_until"`
	LastSeen         int64           `json:"last_seen"`
}

type RiskTokenItem struct {
	TokenID          int             `json:"token_id"`
	TokenName        string          `json:"token_name"`
	TokenStatus      int             `json:"token_status"`
	UserID           int             `json:"user_id"`
	Username         string          `json:"username"`
	Score            int             `json:"score"`
	Level            string          `json:"level"`
	Categories       []string        `json:"categories"`
	Triggers         []RiskTrigger   `json:"triggers"`
	Stats            RiskEntityStats `json:"stats"`
	SampleIPs        []string        `json:"sample_ips"`
	SampleUAs        []string        `json:"sample_uas"`
	SampleModels     []string        `json:"sample_models"`
	TempBlockedUntil int64           `json:"temp_blocked_until"`
	LastSeen         int64           `json:"last_seen"`
}

type RiskIPClusterUser struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	Requests int    `json:"requests"`
}

type RiskIPClusterItem struct {
	IP            string              `json:"ip"`
	DistinctUsers int                 `json:"distinct_users"`
	TotalRequests int                 `json:"total_requests"`
	Users         []RiskIPClusterUser `json:"users"`
	LastSeen      int64               `json:"last_seen"`
}

type RiskOverviewSummary struct {
	Enabled               bool `json:"enabled"`
	WindowMinutes         int  `json:"window_minutes"`
	ScanHours             int  `json:"scan_hours"`
	HighRiskUsers         int  `json:"high_risk_users"`
	MediumRiskUsers       int  `json:"medium_risk_users"`
	TotalRiskUsers        int  `json:"total_risk_users"`
	FlaggedTokens         int  `json:"flagged_tokens"`
	ActiveTempBlocks      int  `json:"active_temp_blocks"`
	SameIPClusters        int  `json:"same_ip_clusters"`
	ProbeFlaggedUsers     int  `json:"probe_flagged_users"`
	DistFlaggedUsers      int  `json:"dist_flagged_users"`
	RelayFlaggedUsers     int  `json:"relay_flagged_users"`
	ViolationFlaggedUsers int  `json:"violation_flagged_users"`
	ScannedLogs           int  `json:"scanned_logs"`
	Truncated             bool `json:"truncated"`
}

type RiskOverviewResponse struct {
	Summary      RiskOverviewSummary `json:"summary"`
	Users        []RiskUserItem      `json:"users"`
	Tokens       []RiskTokenItem     `json:"tokens"`
	IPClusters   []RiskIPClusterItem `json:"ip_clusters"`
	ActiveBlocks []RiskTempBlock     `json:"active_blocks"`
	RecentEvents []RiskEvent         `json:"recent_events"`
}

type RiskOverviewQuery struct {
	Hours    int
	Category string
	Level    string
	Search   string
}

type RiskActionRequest struct {
	Action          string `json:"action"`
	UserID          int    `json:"user_id"`
	TokenID         int    `json:"token_id"`
	DurationMinutes int    `json:"duration_minutes"`
	Reason          string `json:"reason"`
}

type riskCombinedAgg struct {
	userID           int
	username         string
	tokenID          int
	tokenName        string
	lastSeen         int64
	requests         int
	errorCount       int
	tinyCount        int
	totalTokens      int64
	totalQuota       int64
	modelsProbeCount int
	violations       int
	ips              map[string]int64
	uas              map[string]int64
	relayUAs         map[string]int64
	models           map[string]int64
	activeHours      map[int64]int
	violationCodes   map[string]int64
}

func newRiskCombinedAgg(userID int, tokenID int) *riskCombinedAgg {
	return &riskCombinedAgg{
		userID:         userID,
		tokenID:        tokenID,
		ips:            make(map[string]int64),
		uas:            make(map[string]int64),
		relayUAs:       make(map[string]int64),
		models:         make(map[string]int64),
		activeHours:    make(map[int64]int),
		violationCodes: make(map[string]int64),
	}
}

func BuildRiskOverview(ctx context.Context, query RiskOverviewQuery) (*RiskOverviewResponse, error) {
	return defaultRiskEngine.buildOverview(ctx, query)
}

func (e *riskControlEngine) buildOverview(ctx context.Context, query RiskOverviewQuery) (*RiskOverviewResponse, error) {
	cfg := risk_control_setting.GetConfig()
	now := e.nowUnix()
	scanHours := query.Hours
	if scanHours <= 0 {
		scanHours = cfg.ScanHours
	}
	if scanHours < 1 {
		scanHours = 1
	}
	if scanHours > 168 {
		scanHours = 168
	}
	since := now - int64(scanHours)*3600
	windowSec := int64(cfg.WindowMinutes) * 60
	rtCutoff := now - windowSec

	userAggs := make(map[int]*riskCombinedAgg)
	tokenAggs := make(map[int]*riskCombinedAgg)
	ipClusterAgg := make(map[string]map[int]*riskIPUserRef)

	getOrCreateUser := func(uid int) *riskCombinedAgg {
		if a, ok := userAggs[uid]; ok {
			return a
		}
		a := newRiskCombinedAgg(uid, 0)
		userAggs[uid] = a
		return a
	}
	getOrCreateToken := func(tid, uid int) *riskCombinedAgg {
		if a, ok := tokenAggs[tid]; ok {
			return a
		}
		a := newRiskCombinedAgg(uid, tid)
		tokenAggs[tid] = a
		return a
	}
	recordIPCluster := func(ip string, uid int, username string, count int, ts int64) {
		if ip == "" || uid <= 0 || risk_control_setting.IsUserExempt(uid) {
			return
		}
		refs := ipClusterAgg[ip]
		if refs == nil {
			refs = make(map[int]*riskIPUserRef)
			ipClusterAgg[ip] = refs
		}
		ref := refs[uid]
		if ref == nil {
			ref = &riskIPUserRef{userID: uid}
			refs[uid] = ref
		}
		if username != "" {
			ref.username = username
		}
		ref.count += count
		if ts > ref.lastSeen {
			ref.lastSeen = ts
		}
	}

	// Snapshot real-time telemetry, blocks, dismissals, and events under lock.
	e.mu.Lock()
	e.maybeCleanupLocked(now, windowSec)
	dismissedUsers := make(map[int]int64, len(e.dismissedUsers))
	maps.Copy(dismissedUsers, e.dismissedUsers)
	dismissedTokens := make(map[int]int64, len(e.dismissedTokens))
	maps.Copy(dismissedTokens, e.dismissedTokens)

	activeUserBlocks := make(map[int]RiskTempBlock, len(e.userBlocks))
	for uid, b := range e.userBlocks {
		if b != nil && b.ExpiresAt > now {
			activeUserBlocks[uid] = *b
		}
	}
	activeTokenBlocks := make(map[int]RiskTempBlock, len(e.tokenBlocks))
	for tid, b := range e.tokenBlocks {
		if b != nil && b.ExpiresAt > now {
			activeTokenBlocks[tid] = *b
		}
	}

	// Copy real-time user windows
	rtUsers := make(map[int]*riskCombinedAgg, len(e.users))
	for uid, win := range e.users {
		if risk_control_setting.IsUserExempt(uid) {
			continue
		}
		pruneEntityLocked(win, rtCutoff, since)
		rtUsers[uid] = snapshotEntityWindow(win, cfg)
	}
	rtTokens := make(map[int]*riskCombinedAgg, len(e.tokens))
	for tid, win := range e.tokens {
		if risk_control_setting.IsUserExempt(win.userID) {
			continue
		}
		pruneEntityLocked(win, rtCutoff, since)
		rtTokens[tid] = snapshotEntityWindow(win, cfg)
	}
	for ip, refs := range e.ipUsers {
		for uid, ref := range refs {
			if ref.lastSeen >= rtCutoff {
				recordIPCluster(ip, uid, ref.username, ref.count, ref.lastSeen)
			}
		}
	}

	recentEvents := make([]RiskEvent, 0, len(e.events))
	for i := len(e.events) - 1; i >= 0; i-- {
		recentEvents = append(recentEvents, e.events[i])
	}
	e.mu.Unlock()

	// Scan historical logs via existing cross-DB model.StreamAllLogs.
	scannedLogs := 0
	truncated := false
	if model.LOG_DB != nil {
		maxTiny := cfg.Rules.TinyProbeRatio.MaxTokensPerReq
		err := model.StreamAllLogs(ctx, model.LogFilter{
			StartTimestamp: since,
			EndTimestamp:   now,
		}, common.RoleRootUser, func(log *model.Log) error {
			if log.Type != model.LogTypeConsume && log.Type != model.LogTypeError {
				return nil
			}
			scannedLogs++
			if scannedLogs > maxRiskScanLogs {
				return errRiskScanLimitReached
			}
			if log.UserId <= 0 || risk_control_setting.IsUserExempt(log.UserId) {
				return nil
			}
			if dTs := dismissedUsers[log.UserId]; dTs > 0 && log.CreatedAt <= dTs {
				return nil
			}

			ua := getOrCreateUser(log.UserId)
			applyLogToAgg(ua, log, maxTiny)

			if log.TokenId > 0 {
				if dTs := dismissedTokens[log.TokenId]; dTs == 0 || log.CreatedAt > dTs {
					ta := getOrCreateToken(log.TokenId, log.UserId)
					applyLogToAgg(ta, log, maxTiny)
				}
			}
			if log.Ip != "" {
				recordIPCluster(log.Ip, log.UserId, log.Username, 1, log.CreatedAt)
			}
			return nil
		})
		if errors.Is(err, errRiskScanLimitReached) {
			truncated = true
			scannedLogs = maxRiskScanLogs
		} else if err != nil {
			return nil, err
		}
	}

	// Merge real-time telemetry with log scan aggregates without double counting.
	for uid, rt := range rtUsers {
		dst := getOrCreateUser(uid)
		mergeRealtimeIntoAgg(dst, rt)
	}
	for tid, rt := range rtTokens {
		dst := getOrCreateToken(tid, rt.userID)
		mergeRealtimeIntoAgg(dst, rt)
	}

	// Build IP clusters and compute max shared-IP count per user.
	minClusterUsers := cfg.Rules.SameIPMultiAccount.MinDistinctUsers
	ipClusters := make([]RiskIPClusterItem, 0)
	userMaxSharedIPCount := make(map[int]int)
	userMaxSharedIP := make(map[int]string)

	for ip, refs := range ipClusterAgg {
		distinct := len(refs)
		if distinct < 2 {
			continue
		}
		totalReqs := 0
		var lastSeen int64
		clusterUsers := make([]RiskIPClusterUser, 0, distinct)
		for _, ref := range refs {
			totalReqs += ref.count
			if ref.lastSeen > lastSeen {
				lastSeen = ref.lastSeen
			}
			clusterUsers = append(clusterUsers, RiskIPClusterUser{
				UserID:   ref.userID,
				Username: ref.username,
				Requests: ref.count,
			})
			if distinct > userMaxSharedIPCount[ref.userID] {
				userMaxSharedIPCount[ref.userID] = distinct
				userMaxSharedIP[ref.userID] = ip
			}
		}
		if distinct >= minClusterUsers {
			slices.SortFunc(clusterUsers, func(a, b RiskIPClusterUser) int {
				if a.Requests != b.Requests {
					return b.Requests - a.Requests
				}
				return a.UserID - b.UserID
			})
			ipClusters = append(ipClusters, RiskIPClusterItem{
				IP:            ip,
				DistinctUsers: distinct,
				TotalRequests: totalReqs,
				Users:         clusterUsers,
				LastSeen:      lastSeen,
			})
		}
	}
	slices.SortFunc(ipClusters, func(a, b RiskIPClusterItem) int {
		if a.DistinctUsers != b.DistinctUsers {
			return b.DistinctUsers - a.DistinctUsers
		}
		return b.TotalRequests - a.TotalRequests
	})
	if len(ipClusters) > 100 {
		ipClusters = ipClusters[:100]
	}

	// Ensure temp-blocked users/tokens appear even if their logs expired.
	for uid, block := range activeUserBlocks {
		a := getOrCreateUser(uid)
		if a.username == "" {
			a.username = block.Username
		}
		if a.lastSeen == 0 {
			a.lastSeen = block.CreatedAt
		}
	}
	for tid, block := range activeTokenBlocks {
		a := getOrCreateToken(tid, block.UserID)
		if a.username == "" {
			a.username = block.Username
		}
		if a.tokenName == "" {
			a.tokenName = block.TokenName
		}
		if a.lastSeen == 0 {
			a.lastSeen = block.CreatedAt
		}
	}

	summary := RiskOverviewSummary{
		Enabled:          cfg.Enabled,
		WindowMinutes:    cfg.WindowMinutes,
		ScanHours:        scanHours,
		ActiveTempBlocks: len(activeUserBlocks) + len(activeTokenBlocks),
		SameIPClusters:   len(ipClusters),
		ScannedLogs:      scannedLogs,
		Truncated:        truncated,
	}

	users := make([]RiskUserItem, 0)
	flaggedUserIDs := make([]int, 0)
	for uid, agg := range userAggs {
		metrics := aggToEvalMetrics(agg, userMaxSharedIPCount[uid], userMaxSharedIP[uid])
		score, level, categories, triggers := evaluateRiskRules(cfg, metrics, false)
		block, hasBlock := activeUserBlocks[uid]
		if score == 0 && !hasBlock {
			continue
		}
		if score == 0 && hasBlock {
			level = "medium"
		}
		summary.TotalRiskUsers++
		switch level {
		case "high":
			summary.HighRiskUsers++
		case "medium":
			summary.MediumRiskUsers++
		}
		if slices.Contains(categories, risk_control_setting.CategoryProbe) {
			summary.ProbeFlaggedUsers++
		}
		if slices.Contains(categories, risk_control_setting.CategoryDistribution) {
			summary.DistFlaggedUsers++
		}
		if slices.Contains(categories, risk_control_setting.CategoryRelay) {
			summary.RelayFlaggedUsers++
		}
		if slices.Contains(categories, risk_control_setting.CategoryViolation) {
			summary.ViolationFlaggedUsers++
		}
		item := RiskUserItem{
			UserID:       uid,
			Username:     agg.username,
			Score:        score,
			Level:        level,
			Categories:   categories,
			Triggers:     triggers,
			Stats:        buildEntityStats(agg, metrics),
			SampleIPs:    sortedTopKeys(agg.ips, 12),
			SampleUAs:    sortedTopKeys(agg.uas, 10),
			SampleModels: sortedTopKeys(agg.models, 12),
			LastSeen:     agg.lastSeen,
		}
		if hasBlock {
			item.TempBlockedUntil = block.ExpiresAt
		}
		users = append(users, item)
		flaggedUserIDs = append(flaggedUserIDs, uid)
	}

	tokens := make([]RiskTokenItem, 0)
	flaggedTokenIDs := make([]int, 0)
	for tid, agg := range tokenAggs {
		metrics := aggToEvalMetrics(agg, 0, "")
		score, level, categories, triggers := evaluateRiskRules(cfg, metrics, true)
		block, hasBlock := activeTokenBlocks[tid]
		if score == 0 && !hasBlock {
			continue
		}
		if score == 0 && hasBlock {
			level = "medium"
		}
		summary.FlaggedTokens++
		item := RiskTokenItem{
			TokenID:      tid,
			TokenName:    agg.tokenName,
			UserID:       agg.userID,
			Username:     agg.username,
			Score:        score,
			Level:        level,
			Categories:   categories,
			Triggers:     triggers,
			Stats:        buildEntityStats(agg, metrics),
			SampleIPs:    sortedTopKeys(agg.ips, 12),
			SampleUAs:    sortedTopKeys(agg.uas, 10),
			SampleModels: sortedTopKeys(agg.models, 12),
			LastSeen:     agg.lastSeen,
		}
		if hasBlock {
			item.TempBlockedUntil = block.ExpiresAt
		}
		tokens = append(tokens, item)
		flaggedTokenIDs = append(flaggedTokenIDs, tid)
	}

	// Enrich flagged users and tokens with live DB status & usernames.
	if model.DB != nil {
		if len(flaggedUserIDs) > 0 {
			var dbUsers []struct {
				Id       int
				Username string
				Status   int
				Role     int
			}
			if err := model.DB.Table("users").Select("id, username, status, role").Where("id IN ?", flaggedUserIDs).Find(&dbUsers).Error; err == nil {
				userMap := make(map[int]struct {
					Username string
					Status   int
					Role     int
				}, len(dbUsers))
				for _, u := range dbUsers {
					userMap[u.Id] = struct {
						Username string
						Status   int
						Role     int
					}{Username: u.Username, Status: u.Status, Role: u.Role}
				}
				for i := range users {
					if u, ok := userMap[users[i].UserID]; ok {
						if users[i].Username == "" {
							users[i].Username = u.Username
						}
						users[i].UserStatus = u.Status
						users[i].UserRole = u.Role
					}
				}
			}
		}
		if len(flaggedTokenIDs) > 0 {
			var dbTokens []struct {
				Id     int
				Name   string
				Status int
				UserId int
			}
			if err := model.DB.Table("tokens").Select("id, name, status, user_id").Where("id IN ?", flaggedTokenIDs).Find(&dbTokens).Error; err == nil {
				tokenMap := make(map[int]struct {
					Name   string
					Status int
					UserId int
				}, len(dbTokens))
				for _, tk := range dbTokens {
					tokenMap[tk.Id] = struct {
						Name   string
						Status int
						UserId int
					}{Name: tk.Name, Status: tk.Status, UserId: tk.UserId}
				}
				for i := range tokens {
					if tk, ok := tokenMap[tokens[i].TokenID]; ok {
						if tokens[i].TokenName == "" {
							tokens[i].TokenName = tk.Name
						}
						if tokens[i].UserID == 0 {
							tokens[i].UserID = tk.UserId
						}
						tokens[i].TokenStatus = tk.Status
					}
				}
			}
		}
	}

	// Apply query filters.
	filterCat := strings.TrimSpace(query.Category)
	filterLevel := strings.TrimSpace(query.Level)
	filterSearch := strings.ToLower(strings.TrimSpace(query.Search))

	if filterCat != "" || filterLevel != "" || filterSearch != "" {
		filteredUsers := make([]RiskUserItem, 0, len(users))
		for _, u := range users {
			if filterCat != "" && !slices.Contains(u.Categories, filterCat) {
				continue
			}
			if filterLevel != "" && u.Level != filterLevel {
				continue
			}
			if filterSearch != "" && !matchesUserSearch(u, filterSearch) {
				continue
			}
			filteredUsers = append(filteredUsers, u)
		}
		users = filteredUsers

		filteredTokens := make([]RiskTokenItem, 0, len(tokens))
		for _, tk := range tokens {
			if filterCat != "" && !slices.Contains(tk.Categories, filterCat) {
				continue
			}
			if filterLevel != "" && tk.Level != filterLevel {
				continue
			}
			if filterSearch != "" && !matchesTokenSearch(tk, filterSearch) {
				continue
			}
			filteredTokens = append(filteredTokens, tk)
		}
		tokens = filteredTokens
	}

	slices.SortFunc(users, func(a, b RiskUserItem) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if a.LastSeen != b.LastSeen {
			if a.LastSeen > b.LastSeen {
				return -1
			}
			return 1
		}
		return a.UserID - b.UserID
	})
	if len(users) > 200 {
		users = users[:200]
	}

	slices.SortFunc(tokens, func(a, b RiskTokenItem) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if a.LastSeen != b.LastSeen {
			if a.LastSeen > b.LastSeen {
				return -1
			}
			return 1
		}
		return a.TokenID - b.TokenID
	})
	if len(tokens) > 200 {
		tokens = tokens[:200]
	}

	activeBlocks := make([]RiskTempBlock, 0, len(activeUserBlocks)+len(activeTokenBlocks))
	for _, b := range activeUserBlocks {
		activeBlocks = append(activeBlocks, b)
	}
	for _, b := range activeTokenBlocks {
		activeBlocks = append(activeBlocks, b)
	}
	slices.SortFunc(activeBlocks, func(a, b RiskTempBlock) int {
		if a.ExpiresAt != b.ExpiresAt {
			if a.ExpiresAt > b.ExpiresAt {
				return -1
			}
			return 1
		}
		return a.TargetID - b.TargetID
	})

	return &RiskOverviewResponse{
		Summary:      summary,
		Users:        users,
		Tokens:       tokens,
		IPClusters:   ipClusters,
		ActiveBlocks: activeBlocks,
		RecentEvents: recentEvents,
	}, nil
}

// ExecuteRiskAction applies an explicit admin disposal action.
func ExecuteRiskAction(c *gin.Context, actorRole int, req RiskActionRequest) error {
	return defaultRiskEngine.executeAdminAction(c, actorRole, req)
}

func (e *riskControlEngine) executeAdminAction(c *gin.Context, actorRole int, req RiskActionRequest) error {
	cfg := risk_control_setting.GetConfig()
	now := e.nowUnix()
	reason := strings.TrimSpace(req.Reason)

	switch req.Action {
	case "temp_block_user":
		if req.UserID <= 0 {
			return common.NewMessage("Invalid user ID")
		}
		if err := ensureCanManageRiskUser(actorRole, req.UserID); err != nil {
			return err
		}
		duration := req.DurationMinutes
		if duration <= 0 {
			duration = cfg.TempBlockMinutes
		}
		if duration > 10080 {
			duration = 10080
		}
		username := lookupRiskUsername(req.UserID)
		if reason == "" {
			reason = "Manually blocked by administrator"
		}
		e.mu.Lock()
		e.userBlocks[req.UserID] = &RiskTempBlock{
			TargetType: "user",
			TargetID:   req.UserID,
			UserID:     req.UserID,
			Username:   username,
			Rule:       "manual",
			Reason:     reason,
			CreatedAt:  now,
			ExpiresAt:  now + int64(duration)*60,
			Auto:       false,
		}
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "user",
			TargetID:   req.UserID,
			UserID:     req.UserID,
			Username:   username,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "temp_block_user",
			Auto:       false,
			Detail:     fmt.Sprintf("Blocked for %d minutes: %s", duration, reason),
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, req.UserID, "risk_control.temp_block_user", map[string]any{
			"user_id":          req.UserID,
			"username":         username,
			"duration_minutes": duration,
			"detail":           reason,
		})
		return nil

	case "unblock_user":
		if req.UserID <= 0 {
			return common.NewMessage("Invalid user ID")
		}
		username := lookupRiskUsername(req.UserID)
		e.mu.Lock()
		delete(e.userBlocks, req.UserID)
		e.resetUserStatsLocked(req.UserID, now)
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "user",
			TargetID:   req.UserID,
			UserID:     req.UserID,
			Username:   username,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "unblock_user",
			Auto:       false,
			Detail:     "Temporary block removed",
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, req.UserID, "risk_control.unblock_user", map[string]any{
			"user_id":  req.UserID,
			"username": username,
		})
		return nil

	case "temp_block_token":
		if req.TokenID <= 0 {
			return common.NewMessage("Invalid token ID")
		}
		userID, username, tokenName, err := lookupRiskTokenOwner(req.TokenID, req.UserID)
		if err != nil {
			return err
		}
		if userID > 0 {
			if err := ensureCanManageRiskUser(actorRole, userID); err != nil {
				return err
			}
		}
		duration := req.DurationMinutes
		if duration <= 0 {
			duration = cfg.TempBlockMinutes
		}
		if duration > 10080 {
			duration = 10080
		}
		if reason == "" {
			reason = "Manually blocked by administrator"
		}
		e.mu.Lock()
		e.tokenBlocks[req.TokenID] = &RiskTempBlock{
			TargetType: "token",
			TargetID:   req.TokenID,
			UserID:     userID,
			Username:   username,
			TokenName:  tokenName,
			Rule:       "manual",
			Reason:     reason,
			CreatedAt:  now,
			ExpiresAt:  now + int64(duration)*60,
			Auto:       false,
		}
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "token",
			TargetID:   req.TokenID,
			UserID:     userID,
			Username:   username,
			TokenID:    req.TokenID,
			TokenName:  tokenName,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "temp_block_token",
			Auto:       false,
			Detail:     fmt.Sprintf("Blocked token for %d minutes: %s", duration, reason),
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, userID, "risk_control.temp_block_token", map[string]any{
			"user_id":          userID,
			"username":         username,
			"token_id":         req.TokenID,
			"token_name":       tokenName,
			"duration_minutes": duration,
			"detail":           reason,
		})
		return nil

	case "unblock_token":
		if req.TokenID <= 0 {
			return common.NewMessage("Invalid token ID")
		}
		e.mu.Lock()
		var uid int
		var uname, tname string
		if b := e.tokenBlocks[req.TokenID]; b != nil {
			uid, uname, tname = b.UserID, b.Username, b.TokenName
		}
		delete(e.tokenBlocks, req.TokenID)
		e.resetTokenStatsLocked(req.TokenID, now)
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "token",
			TargetID:   req.TokenID,
			UserID:     uid,
			Username:   uname,
			TokenID:    req.TokenID,
			TokenName:  tname,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "unblock_token",
			Auto:       false,
			Detail:     "Temporary token block removed",
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, uid, "risk_control.unblock_token", map[string]any{
			"user_id":    uid,
			"token_id":   req.TokenID,
			"token_name": tname,
		})
		return nil

	case "disable_token":
		if req.TokenID <= 0 {
			return common.NewMessage("Invalid token ID")
		}
		if model.DB == nil {
			return common.NewMessage("Database unavailable")
		}
		token, err := model.GetTokenById(req.TokenID)
		if err != nil {
			return common.NewMessage("Token does not exist")
		}
		if err := ensureCanManageRiskUser(actorRole, token.UserId); err != nil {
			return err
		}
		token.Status = common.TokenStatusDisabled
		if err := token.SelectUpdate(); err != nil {
			return err
		}
		username := lookupRiskUsername(token.UserId)
		e.mu.Lock()
		delete(e.tokenBlocks, token.Id)
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "token",
			TargetID:   token.Id,
			UserID:     token.UserId,
			Username:   username,
			TokenID:    token.Id,
			TokenName:  token.Name,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "disable_token",
			Auto:       false,
			Detail:     "Token disabled by administrator",
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, token.UserId, "risk_control.disable_token", map[string]any{
			"user_id":    token.UserId,
			"username":   username,
			"token_id":   token.Id,
			"token_name": token.Name,
			"detail":     reason,
		})
		return nil

	case "disable_user", "enable_user":
		if req.UserID <= 0 {
			return common.NewMessage("Invalid user ID")
		}
		if model.DB == nil {
			return common.NewMessage("Database unavailable")
		}
		user, err := model.GetUserById(req.UserID, false)
		if err != nil {
			return common.NewMessage("User does not exist")
		}
		if err := ensureCanManageRiskUser(actorRole, user.Id); err != nil {
			return err
		}
		if req.Action == "disable_user" {
			user.Status = common.UserStatusDisabled
		} else {
			user.Status = common.UserStatusEnabled
		}
		if err := user.Update(false); err != nil {
			return err
		}
		if req.Action == "disable_user" {
			if err := model.InvalidateUserTokensCache(user.Id); err != nil {
				common.SysLog(common.LogText("risk control: failed to invalidate tokens cache for user %d: %s", user.Id, err.Error()))
			}
		}
		e.mu.Lock()
		delete(e.userBlocks, user.Id)
		if req.Action == "enable_user" {
			e.resetUserStatsLocked(user.Id, now)
			e.resetUserBlockCountLocked(user.Id, now)
		}
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "user",
			TargetID:   user.Id,
			UserID:     user.Id,
			Username:   user.Username,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     req.Action,
			Auto:       false,
			Detail:     req.Action,
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, user.Id, "risk_control."+req.Action, map[string]any{
			"user_id":  user.Id,
			"username": user.Username,
			"detail":   reason,
		})
		return nil

	case "whitelist_user":
		if req.UserID <= 0 {
			return common.NewMessage("Invalid user ID")
		}
		if actorRole < common.RoleRootUser {
			return common.NewMessage("Only super administrators can modify the risk control whitelist")
		}
		updatedExempt, err := risk_control_setting.AppendExemptUserID(cfg.ExemptUserIDs, req.UserID)
		if err != nil {
			return err
		}
		cfg.ExemptUserIDs = updatedExempt
		if err := PersistRiskControlConfig(cfg); err != nil {
			return err
		}
		username := lookupRiskUsername(req.UserID)
		e.mu.Lock()
		delete(e.userBlocks, req.UserID)
		delete(e.users, req.UserID)
		e.dismissedUsers[req.UserID] = now
		e.appendEventLocked(RiskEvent{
			Timestamp:  now,
			TargetType: "user",
			TargetID:   req.UserID,
			UserID:     req.UserID,
			Username:   username,
			Rule:       "manual",
			Category:   risk_control_setting.CategoryViolation,
			Action:     "whitelist_user",
			Auto:       false,
			Detail:     "Added user to risk control whitelist",
		})
		e.mu.Unlock()
		recordRiskAuditLog(c, actorRole, req.UserID, "risk_control.whitelist_user", map[string]any{
			"user_id":  req.UserID,
			"username": username,
		})
		return nil

	case "dismiss":
		e.mu.Lock()
		if req.TokenID > 0 {
			delete(e.tokens, req.TokenID)
			e.dismissedTokens[req.TokenID] = now
		} else if req.UserID > 0 {
			delete(e.users, req.UserID)
			e.dismissedUsers[req.UserID] = now
		} else {
			e.mu.Unlock()
			return common.NewMessage("Invalid target ID")
		}
		e.mu.Unlock()
		return nil

	default:
		return common.NewMessage("Invalid risk control action")
	}
}

// PersistRiskControlConfig validates and saves risk control settings to options.
func PersistRiskControlConfig(cfg risk_control_setting.Config) error {
	normalized, _, err := risk_control_setting.NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	encoded, err := common.Marshal(normalized)
	if err != nil {
		return err
	}
	if model.DB == nil {
		return risk_control_setting.SetConfig(normalized)
	}
	return model.UpdateOption(risk_control_setting.ConfigOption, string(encoded))
}

func ensureCanManageRiskUser(actorRole int, targetUserID int) error {
	if model.DB == nil {
		return nil
	}
	user, err := model.GetUserById(targetUserID, false)
	if err != nil {
		return common.NewMessage("User does not exist")
	}
	if user.Role == common.RoleRootUser {
		return common.NewMessage("Cannot restrict super administrator user")
	}
	if actorRole <= user.Role && actorRole < common.RoleRootUser {
		return common.NewMessage("No permission to update users of same or higher permission level")
	}
	return nil
}

func lookupRiskUsername(userID int) string {
	if model.DB == nil || userID <= 0 {
		return ""
	}
	username, _ := model.GetUsernameById(userID, false)
	return username
}

func lookupRiskTokenOwner(tokenID int, fallbackUserID int) (int, string, string, error) {
	if model.DB == nil {
		return fallbackUserID, "", "", nil
	}
	token, err := model.GetTokenById(tokenID)
	if err != nil {
		return 0, "", "", common.NewMessage("Token does not exist")
	}
	return token.UserId, lookupRiskUsername(token.UserId), token.Name, nil
}

func snapshotEntityWindow(win *riskEntityWindow, cfg risk_control_setting.Config) *riskCombinedAgg {
	agg := newRiskCombinedAgg(win.userID, win.tokenID)
	agg.username = win.username
	agg.tokenName = win.tokenName
	agg.lastSeen = win.lastSeen
	agg.modelsProbeCount = len(win.modelsProbeTimes)
	agg.violations = len(win.violationEvents)

	maps.Copy(agg.ips, win.ipSeen)
	maps.Copy(agg.uas, win.uaSeen)
	maps.Copy(agg.relayUAs, win.relayUASeen)
	for k, ts := range win.scanRelayUASeen {
		if ts > agg.relayUAs[k] {
			agg.relayUAs[k] = ts
		}
	}
	maps.Copy(agg.models, win.modelSeen)
	for k, ts := range win.scanModelSeen {
		if ts > agg.models[k] {
			agg.models[k] = ts
		}
	}
	maps.Copy(agg.activeHours, win.activeHours)

	maxTiny := cfg.Rules.TinyProbeRatio.MaxTokensPerReq
	for _, s := range win.requestEvents {
		agg.requests++
		if s.isError {
			agg.errorCount++
		} else {
			agg.totalTokens += int64(s.tokens)
			if s.tokens <= maxTiny {
				agg.tinyCount++
			}
		}
	}
	activeHoursSum := 0
	for _, cnt := range win.activeHours {
		activeHoursSum += cnt
	}
	if activeHoursSum > agg.requests {
		agg.requests = activeHoursSum
	}
	for _, v := range win.violationEvents {
		agg.violationCodes[v.code]++
	}
	return agg
}

func applyLogToAgg(agg *riskCombinedAgg, log *model.Log, maxTiny int) {
	if agg.username == "" && log.Username != "" {
		agg.username = log.Username
	}
	if agg.tokenName == "" && log.TokenName != "" {
		agg.tokenName = log.TokenName
	}
	if log.CreatedAt > agg.lastSeen {
		agg.lastSeen = log.CreatedAt
	}
	agg.requests++
	if log.Type == model.LogTypeError {
		agg.errorCount++
		if code := detectLogViolationCode(log.Content, log.Other); code != "" {
			agg.violations++
			agg.violationCodes[code]++
		}
	} else {
		tokens := max(0, log.PromptTokens) + max(0, log.CompletionTokens)
		agg.totalTokens += int64(tokens)
		agg.totalQuota += int64(max(0, log.Quota))
		if tokens <= maxTiny {
			agg.tinyCount++
		}
	}
	if log.ModelName != "" {
		if log.CreatedAt > agg.models[log.ModelName] {
			agg.models[log.ModelName] = log.CreatedAt
		}
	}
	logNetwork := struct {
		Admin struct {
			ClientIP  string `json:"client_ip"`
			UserAgent string `json:"user_agent"`
		} `json:"admin_info"`
	}{}
	if log.Other != "" {
		_ = common.UnmarshalJsonStr(log.Other, &logNetwork)
	}
	ip, ua := logNetwork.Admin.ClientIP, logNetwork.Admin.UserAgent
	if ip == "" {
		ip = log.Ip
	}
	if ip != "" {
		if log.CreatedAt > agg.ips[ip] {
			agg.ips[ip] = log.CreatedAt
		}
	}
	if ua != "" {
		ua = normalizeUserAgent(ua)
		if log.CreatedAt > agg.uas[ua] {
			agg.uas[ua] = log.CreatedAt
		}
		if matched, sig := risk_control_setting.MatchesRelayUserAgent(ua); matched && log.CreatedAt > agg.relayUAs[sig] {
			agg.relayUAs[sig] = log.CreatedAt
		}
	}
	agg.activeHours[log.CreatedAt/3600]++
}

func mergeRealtimeIntoAgg(dst *riskCombinedAgg, rt *riskCombinedAgg) {
	if dst.username == "" {
		dst.username = rt.username
	}
	if dst.tokenName == "" {
		dst.tokenName = rt.tokenName
	}
	if rt.lastSeen > dst.lastSeen {
		dst.lastSeen = rt.lastSeen
	}
	dst.modelsProbeCount = max(dst.modelsProbeCount, rt.modelsProbeCount)
	dst.requests = max(dst.requests, rt.requests)
	dst.errorCount = max(dst.errorCount, rt.errorCount)
	dst.tinyCount = max(dst.tinyCount, rt.tinyCount)
	dst.totalTokens = max(dst.totalTokens, rt.totalTokens)
	dst.violations = max(dst.violations, rt.violations)

	for k, ts := range rt.ips {
		if ts > dst.ips[k] {
			dst.ips[k] = ts
		}
	}
	for k, ts := range rt.uas {
		if ts > dst.uas[k] {
			dst.uas[k] = ts
		}
	}
	for k, ts := range rt.relayUAs {
		if ts > dst.relayUAs[k] {
			dst.relayUAs[k] = ts
		}
	}
	for k, ts := range rt.models {
		if ts > dst.models[k] {
			dst.models[k] = ts
		}
	}
	for h, cnt := range rt.activeHours {
		if cnt > dst.activeHours[h] {
			dst.activeHours[h] = cnt
		}
	}
	for code, cnt := range rt.violationCodes {
		if cnt > dst.violationCodes[code] {
			dst.violationCodes[code] = cnt
		}
	}
}

func aggToEvalMetrics(agg *riskCombinedAgg, sameIPMaxUsers int, sameIP string) riskEvalMetrics {
	activeHoursSum := 0
	for _, cnt := range agg.activeHours {
		activeHoursSum += cnt
	}
	return riskEvalMetrics{
		Requests:             agg.requests,
		ErrorCount:           agg.errorCount,
		TinyCount:            agg.tinyCount,
		TotalTokens:          agg.totalTokens,
		ModelsProbeCount:     agg.modelsProbeCount,
		DistinctModels:       len(agg.models),
		DistinctIPs:          len(agg.ips),
		DistinctUAs:          len(agg.uas),
		RelayMatches:         len(agg.relayUAs),
		ActiveHours:          len(agg.activeHours),
		SustainedRequests:    max(agg.requests, activeHoursSum),
		SustainedModels:      len(agg.models),
		Violations:           agg.violations,
		SameIPMaxUsers:       sameIPMaxUsers,
		SameIPAddress:        sameIP,
		SampleRelayUAs:       sortedTopKeys(agg.relayUAs, 5),
		SampleViolationCodes: sortedTopKeys(agg.violationCodes, 5),
	}
}

func buildEntityStats(agg *riskCombinedAgg, m riskEvalMetrics) RiskEntityStats {
	successReqs := m.Requests - m.ErrorCount
	avgTokens := 0
	tinyRatio := 0
	if successReqs > 0 {
		avgTokens = int(m.TotalTokens / int64(successReqs))
		tinyRatio = m.TinyCount * 100 / successReqs
	}
	errRate := 0
	if m.Requests > 0 {
		errRate = m.ErrorCount * 100 / m.Requests
	}
	return RiskEntityStats{
		Requests:         m.Requests,
		ErrorCount:       m.ErrorCount,
		ErrorRatePercent: errRate,
		TinyCount:        m.TinyCount,
		TinyRatioPercent: tinyRatio,
		AvgTokens:        avgTokens,
		ModelsProbeCount: m.ModelsProbeCount,
		DistinctModels:   m.DistinctModels,
		DistinctIPs:      m.DistinctIPs,
		DistinctUAs:      m.DistinctUAs,
		ActiveHours:      m.ActiveHours,
		Violations:       m.Violations,
		SameIPMaxUsers:   m.SameIPMaxUsers,
		TotalQuota:       agg.totalQuota,
	}
}

func matchesUserSearch(u RiskUserItem, q string) bool {
	if strings.Contains(strings.ToLower(u.Username), q) || strconv.Itoa(u.UserID) == q {
		return true
	}
	for _, ip := range u.SampleIPs {
		if strings.Contains(strings.ToLower(ip), q) {
			return true
		}
	}
	for _, ua := range u.SampleUAs {
		if strings.Contains(strings.ToLower(ua), q) {
			return true
		}
	}
	return false
}

func matchesTokenSearch(tk RiskTokenItem, q string) bool {
	if strings.Contains(strings.ToLower(tk.TokenName), q) ||
		strings.Contains(strings.ToLower(tk.Username), q) ||
		strconv.Itoa(tk.TokenID) == q ||
		strconv.Itoa(tk.UserID) == q {
		return true
	}
	for _, ip := range tk.SampleIPs {
		if strings.Contains(strings.ToLower(ip), q) {
			return true
		}
	}
	return false
}
