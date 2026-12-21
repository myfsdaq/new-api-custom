package gateway_policy_setting

import (
	"crypto/rand"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// ConfigOption is the options table key storing the gateway policy JSON config.
const ConfigOption = "gateway_policy_setting.config"

const (
	ScopeGroup   = "group"
	ScopeToken   = "token"
	ScopeChannel = "channel"

	ClientActionBlock         = "block"
	ClientActionFallbackGroup = "fallback_group"
)

type ScopedClientRule struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Enabled       bool     `json:"enabled"`
	ScopeType     string   `json:"scope_type"` // "group" | "token" | "channel"
	Target        string   `json:"target"`     // group name, token id, or channel id
	Mode          string   `json:"mode"`       // "allow" | "block"
	Presets       []string `json:"presets"`
	Patterns      string   `json:"patterns"`
	Action        string   `json:"action"` // "block" | "fallback_group"
	FallbackGroup string   `json:"fallback_group"`
	ExemptUserIDs string   `json:"exempt_user_ids"`
}

type ScopedClientRestrictionConfig struct {
	Enabled bool               `json:"enabled"`
	Rules   []ScopedClientRule `json:"rules"`
}

type RollingQuotaLimits struct {
	ShortWindowQuota int64 `json:"short_window_quota"` // quota units in ShortWindowHours (default 5h); 0 = unlimited
	WeeklyQuota      int64 `json:"weekly_quota"`       // quota units in rolling 7 days; 0 = unlimited
	MonthlyQuota     int64 `json:"monthly_quota"`      // quota units in rolling 30 days; 0 = unlimited
}

type GroupRollingQuotaRule struct {
	Group            string `json:"group"`
	Enabled          bool   `json:"enabled"`
	ShortWindowQuota int64  `json:"short_window_quota"`
	WeeklyQuota      int64  `json:"weekly_quota"`
	MonthlyQuota     int64  `json:"monthly_quota"`
}

type RollingQuotaConfig struct {
	Enabled          bool                    `json:"enabled"`
	ShortWindowHours int                     `json:"short_window_hours"` // default 5 (1..24)
	ExemptUserIDs    string                  `json:"exempt_user_ids"`
	Global           RollingQuotaLimits      `json:"global"`
	GroupRules       []GroupRollingQuotaRule `json:"group_rules"`
}

type TokenLimitRule struct {
	RPM            int   `json:"rpm"`             // requests per minute; 0 = unlimited
	TPM            int64 `json:"tpm"`             // tokens per minute; 0 = unlimited
	MaxConcurrency int   `json:"max_concurrency"` // max in-flight requests per token; 0 = unlimited
	DailyQuota     int64 `json:"daily_quota"`     // daily consumed quota units per token; 0 = unlimited
}

type TokenLimitOverride struct {
	TokenID        int    `json:"token_id"`
	Note           string `json:"note"`
	Enabled        bool   `json:"enabled"`
	RPM            int    `json:"rpm"`
	TPM            int64  `json:"tpm"`
	MaxConcurrency int    `json:"max_concurrency"`
	DailyQuota     int64  `json:"daily_quota"`
}

type TokenLimitsConfig struct {
	Enabled   bool                 `json:"enabled"`
	Default   TokenLimitRule       `json:"default"`
	Overrides []TokenLimitOverride `json:"overrides"`
}

type ChannelCooldownConfig struct {
	Enabled                      bool  `json:"enabled"`
	CooldownStatusCodes          []int `json:"cooldown_status_codes"`
	ImmediateOn429               bool  `json:"immediate_on_429"`
	FailureThreshold             int   `json:"failure_threshold"`
	FailureWindowSeconds         int   `json:"failure_window_seconds"`
	BaseCooldownSeconds          int   `json:"base_cooldown_seconds"`
	MaxCooldownSeconds           int   `json:"max_cooldown_seconds"`
	PreventPermanentDisableOn429 bool  `json:"prevent_permanent_disable_on_429"`
	FallbackWhenAllCooling       bool  `json:"fallback_when_all_cooling"`
}

type AgentRewriteRule struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Enabled       bool              `json:"enabled"`
	ClientPresets []string          `json:"client_presets"`
	Groups        []string          `json:"groups"`
	ChannelIDs    []int             `json:"channel_ids"`
	Models        []string          `json:"models"`
	Formats       []string          `json:"formats"` // openai | claude | openai_responses | gemini
	RemoveFields  []string          `json:"remove_fields"`
	SetFields     map[string]any    `json:"set_fields"`
	DefaultFields map[string]any    `json:"default_fields"`
	RemoveHeaders []string          `json:"remove_headers"`
	SetHeaders    map[string]string `json:"set_headers"`
}

type AgentBridgeConfig struct {
	Enabled                          bool               `json:"enabled"`
	StripThinkingOnNonThinkingModels bool               `json:"strip_thinking_on_non_thinking_models"`
	StripThinkingModelPatterns       []string           `json:"strip_thinking_model_patterns"`
	EnsureAnthropicPromptCache       bool               `json:"ensure_anthropic_prompt_cache"`
	StripAnthropicBetaHeaders        bool               `json:"strip_anthropic_beta_headers"`
	BlockedBetaHeaders               []string           `json:"blocked_beta_headers"`
	NormalizeOpenAIResponsesTools    bool               `json:"normalize_openai_responses_tools"`
	ForceStreamIncludeUsage          bool               `json:"force_stream_include_usage"`
	Rules                            []AgentRewriteRule `json:"rules"`
}

type Config struct {
	ScopedClientRestriction ScopedClientRestrictionConfig `json:"scoped_client_restriction"`
	RollingQuota            RollingQuotaConfig            `json:"rolling_quota"`
	TokenLimits             TokenLimitsConfig             `json:"token_limits"`
	ChannelCooldown         ChannelCooldownConfig         `json:"channel_cooldown"`
	AgentBridge             AgentBridgeConfig             `json:"agent_bridge"`
}

func DefaultConfig() Config {
	return Config{
		ScopedClientRestriction: ScopedClientRestrictionConfig{
			Enabled: false,
			Rules:   []ScopedClientRule{},
		},
		RollingQuota: RollingQuotaConfig{
			Enabled:          false,
			ShortWindowHours: 5,
			ExemptUserIDs:    "",
			Global:           RollingQuotaLimits{},
			GroupRules:       []GroupRollingQuotaRule{},
		},
		TokenLimits: TokenLimitsConfig{
			Enabled:   false,
			Default:   TokenLimitRule{},
			Overrides: []TokenLimitOverride{},
		},
		ChannelCooldown: ChannelCooldownConfig{
			Enabled:                      true,
			CooldownStatusCodes:          []int{429, 502, 503, 504, 529},
			ImmediateOn429:               true,
			FailureThreshold:             2,
			FailureWindowSeconds:         60,
			BaseCooldownSeconds:          30,
			MaxCooldownSeconds:           600,
			PreventPermanentDisableOn429: true,
			FallbackWhenAllCooling:       true,
		},
		AgentBridge: AgentBridgeConfig{
			Enabled:                          false,
			StripThinkingOnNonThinkingModels: false,
			StripThinkingModelPatterns: []string{
				"*haiku*",
				"*gpt-4o*",
				"*gpt-4.1*",
				"*deepseek-chat*",
			},
			EnsureAnthropicPromptCache:    false,
			StripAnthropicBetaHeaders:     false,
			BlockedBetaHeaders:            []string{"context-1m-2025-08-07", "fine-grained-tool-streaming-2025-05-14"},
			NormalizeOpenAIResponsesTools: false,
			ForceStreamIncludeUsage:       false,
			Rules:                         []AgentRewriteRule{},
		},
	}
}

type compiledRuntime struct {
	cfg                Config
	rollingExempt      map[int]bool
	ruleExemptByID     map[string]map[int]bool
	groupRollingByName map[string]GroupRollingQuotaRule
	tokenOverrideByID  map[int]TokenLimitOverride
	cooldownStatusSet  map[int]bool
}

type StoredConfig struct {
	Config
}

type GatewayPolicySetting struct {
	Config StoredConfig `json:"config"`
}

var (
	policyMu             sync.RWMutex
	gatewayPolicySetting = GatewayPolicySetting{Config: StoredConfig{Config: DefaultConfig()}}
	runtimeSnapshot      = compileRuntime(DefaultConfig())
)

func init() {
	config.GlobalConfig.Register("gateway_policy_setting", &gatewayPolicySetting)
}

func (s *StoredConfig) UnmarshalJSON(data []byte) error {
	cfg := DefaultConfig()
	if len(data) > 0 && string(data) != "null" {
		if err := common.Unmarshal(data, &cfg); err != nil {
			return err
		}
	}
	normalized, err := NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	compiled := compileRuntime(normalized)
	policyMu.Lock()
	s.Config = normalized
	runtimeSnapshot = compiled
	policyMu.Unlock()
	return nil
}

func (s StoredConfig) MarshalJSON() ([]byte, error) {
	policyMu.RLock()
	cfg := s.Config.Clone()
	policyMu.RUnlock()
	return common.Marshal(cfg)
}

func GetConfig() Config {
	policyMu.RLock()
	defer policyMu.RUnlock()
	return gatewayPolicySetting.Config.Config.Clone()
}

func SetConfig(cfg Config) error {
	normalized, err := NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	compiled := compileRuntime(normalized)
	policyMu.Lock()
	gatewayPolicySetting.Config.Config = normalized
	runtimeSnapshot = compiled
	policyMu.Unlock()
	return nil
}

func (c Config) Clone() Config {
	out := c
	out.ScopedClientRestriction.Rules = make([]ScopedClientRule, len(c.ScopedClientRestriction.Rules))
	for i, r := range c.ScopedClientRestriction.Rules {
		r.Presets = append([]string{}, r.Presets...)
		out.ScopedClientRestriction.Rules[i] = r
	}
	out.RollingQuota.GroupRules = append([]GroupRollingQuotaRule{}, c.RollingQuota.GroupRules...)
	out.TokenLimits.Overrides = append([]TokenLimitOverride{}, c.TokenLimits.Overrides...)
	out.ChannelCooldown.CooldownStatusCodes = append([]int{}, c.ChannelCooldown.CooldownStatusCodes...)
	out.AgentBridge.StripThinkingModelPatterns = append([]string{}, c.AgentBridge.StripThinkingModelPatterns...)
	out.AgentBridge.BlockedBetaHeaders = append([]string{}, c.AgentBridge.BlockedBetaHeaders...)
	out.AgentBridge.Rules = make([]AgentRewriteRule, len(c.AgentBridge.Rules))
	for i, r := range c.AgentBridge.Rules {
		r.ClientPresets = append([]string{}, r.ClientPresets...)
		r.Groups = append([]string{}, r.Groups...)
		r.ChannelIDs = append([]int{}, r.ChannelIDs...)
		r.Models = append([]string{}, r.Models...)
		r.Formats = append([]string{}, r.Formats...)
		r.RemoveFields = append([]string{}, r.RemoveFields...)
		r.RemoveHeaders = append([]string{}, r.RemoveHeaders...)
		if r.SetFields != nil {
			copied := make(map[string]any, len(r.SetFields))
			for k, v := range r.SetFields {
				copied[k] = v
			}
			r.SetFields = copied
		}
		if r.DefaultFields != nil {
			copied := make(map[string]any, len(r.DefaultFields))
			for k, v := range r.DefaultFields {
				copied[k] = v
			}
			r.DefaultFields = copied
		}
		if r.SetHeaders != nil {
			copied := make(map[string]string, len(r.SetHeaders))
			for k, v := range r.SetHeaders {
				copied[k] = v
			}
			r.SetHeaders = copied
		}
		out.AgentBridge.Rules[i] = r
	}
	return out
}

func compileRuntime(cfg Config) *compiledRuntime {
	rollingExempt, _ := common.ParseUserIDSet(cfg.RollingQuota.ExemptUserIDs)
	ruleExempt := make(map[string]map[int]bool, len(cfg.ScopedClientRestriction.Rules))
	for _, r := range cfg.ScopedClientRestriction.Rules {
		if set, err := common.ParseUserIDSet(r.ExemptUserIDs); err == nil && len(set) > 0 {
			ruleExempt[r.ID] = set
		}
	}
	groupRolling := make(map[string]GroupRollingQuotaRule, len(cfg.RollingQuota.GroupRules))
	for _, r := range cfg.RollingQuota.GroupRules {
		if r.Enabled && r.Group != "" {
			groupRolling[r.Group] = r
		}
	}
	tokenOverrides := make(map[int]TokenLimitOverride, len(cfg.TokenLimits.Overrides))
	for _, ov := range cfg.TokenLimits.Overrides {
		if ov.Enabled && ov.TokenID > 0 {
			tokenOverrides[ov.TokenID] = ov
		}
	}
	statusSet := make(map[int]bool, len(cfg.ChannelCooldown.CooldownStatusCodes))
	for _, code := range cfg.ChannelCooldown.CooldownStatusCodes {
		statusSet[code] = true
	}
	return &compiledRuntime{
		cfg:                cfg,
		rollingExempt:      rollingExempt,
		ruleExemptByID:     ruleExempt,
		groupRollingByName: groupRolling,
		tokenOverrideByID:  tokenOverrides,
		cooldownStatusSet:  statusSet,
	}
}

func getRuntime() *compiledRuntime {
	policyMu.RLock()
	defer policyMu.RUnlock()
	return runtimeSnapshot
}

// ScopedClientDecision describes the outcome of token/group-scoped client restriction checks.
type ScopedClientDecision struct {
	Allowed       bool
	FallbackGroup string
	RuleName      string
	Reason        string
}

// EvaluateTokenAndGroupClientRestriction checks enabled token-scoped rules first,
// then group-scoped rules. A mismatched rule either blocks or rewrites to a fallback group.
func EvaluateTokenAndGroupClientRestriction(userID int, tokenID int, group string, headers http.Header) ScopedClientDecision {
	rt := getRuntime()
	if !rt.cfg.ScopedClientRestriction.Enabled || len(rt.cfg.ScopedClientRestriction.Rules) == 0 {
		return ScopedClientDecision{Allowed: true}
	}
	tokenTarget := ""
	if tokenID > 0 {
		tokenTarget = strconv.Itoa(tokenID)
	}
	// Evaluate token rules first, then group rules.
	for _, targetScope := range []string{ScopeToken, ScopeGroup} {
		for _, rule := range rt.cfg.ScopedClientRestriction.Rules {
			if !rule.Enabled || rule.ScopeType != targetScope {
				continue
			}
			if targetScope == ScopeToken && (tokenTarget == "" || rule.Target != tokenTarget) {
				continue
			}
			if targetScope == ScopeGroup && (group == "" || rule.Target != group) {
				continue
			}
			if userID > 0 && rt.ruleExemptByID[rule.ID][userID] {
				continue
			}
			allowed, reason := common.EvaluateClientRestrictionRule(rule.Mode, rule.Presets, rule.Patterns, headers)
			if allowed {
				continue
			}
			if rule.Action == ClientActionFallbackGroup && rule.FallbackGroup != "" && rule.FallbackGroup != group {
				return ScopedClientDecision{
					Allowed:       true,
					FallbackGroup: rule.FallbackGroup,
					RuleName:      rule.Name,
					Reason:        reason,
				}
			}
			return ScopedClientDecision{
				Allowed:  false,
				RuleName: rule.Name,
				Reason:   reason,
			}
		}
	}
	return ScopedClientDecision{Allowed: true}
}

// ChannelAllowsClient reports whether channelID allows a request from userID with headers
// under channel-scoped client restriction rules.
func ChannelAllowsClient(channelID int, userID int, headers http.Header) bool {
	rt := getRuntime()
	if !rt.cfg.ScopedClientRestriction.Enabled || channelID <= 0 || len(rt.cfg.ScopedClientRestriction.Rules) == 0 {
		return true
	}
	target := strconv.Itoa(channelID)
	for _, rule := range rt.cfg.ScopedClientRestriction.Rules {
		if !rule.Enabled || rule.ScopeType != ScopeChannel || rule.Target != target {
			continue
		}
		if userID > 0 && rt.ruleExemptByID[rule.ID][userID] {
			continue
		}
		allowed, _ := common.EvaluateClientRestrictionRule(rule.Mode, rule.Presets, rule.Patterns, headers)
		if !allowed {
			return false
		}
	}
	return true
}

// ResolveRollingQuotaLimits returns effective 5h/weekly/monthly quota limits for userID & group.
func ResolveRollingQuotaLimits(userID int, group string) (bool, int, RollingQuotaLimits) {
	rt := getRuntime()
	if !rt.cfg.RollingQuota.Enabled || userID <= 0 || rt.rollingExempt[userID] {
		return false, rt.cfg.RollingQuota.ShortWindowHours, RollingQuotaLimits{}
	}
	limits := rt.cfg.RollingQuota.Global
	if rule, ok := rt.groupRollingByName[group]; ok {
		limits = RollingQuotaLimits{
			ShortWindowQuota: rule.ShortWindowQuota,
			WeeklyQuota:      rule.WeeklyQuota,
			MonthlyQuota:     rule.MonthlyQuota,
		}
	}
	if limits.ShortWindowQuota <= 0 && limits.WeeklyQuota <= 0 && limits.MonthlyQuota <= 0 {
		return false, rt.cfg.RollingQuota.ShortWindowHours, RollingQuotaLimits{}
	}
	return true, rt.cfg.RollingQuota.ShortWindowHours, limits
}

// ResolveTokenLimits returns effective RPM/TPM/concurrency/daily-quota limits for tokenID.
func ResolveTokenLimits(tokenID int) (bool, TokenLimitRule) {
	rt := getRuntime()
	if !rt.cfg.TokenLimits.Enabled || tokenID <= 0 {
		return false, TokenLimitRule{}
	}
	rule := rt.cfg.TokenLimits.Default
	if ov, ok := rt.tokenOverrideByID[tokenID]; ok {
		if ov.RPM > 0 {
			rule.RPM = ov.RPM
		}
		if ov.TPM > 0 {
			rule.TPM = ov.TPM
		}
		if ov.MaxConcurrency > 0 {
			rule.MaxConcurrency = ov.MaxConcurrency
		}
		if ov.DailyQuota > 0 {
			rule.DailyQuota = ov.DailyQuota
		}
	}
	if rule.RPM <= 0 && rule.TPM <= 0 && rule.MaxConcurrency <= 0 && rule.DailyQuota <= 0 {
		return false, TokenLimitRule{}
	}
	return true, rule
}

// IsCooldownStatusCode reports whether statusCode triggers channel cooldown tracking.
func IsCooldownStatusCode(statusCode int) bool {
	rt := getRuntime()
	return rt.cooldownStatusSet[statusCode]
}

// NormalizeAndValidate validates and normalizes a full gateway policy configuration.
func NormalizeAndValidate(cfg Config) (Config, error) {
	// 1. Scoped client restrictions
	if len(cfg.ScopedClientRestriction.Rules) > 200 {
		return Config{}, common.NewMessage("Scoped client restriction rules cannot exceed 200 entries")
	}
	seenClientRuleIDs := make(map[string]bool, len(cfg.ScopedClientRestriction.Rules))
	normClientRules := make([]ScopedClientRule, 0, len(cfg.ScopedClientRestriction.Rules))
	for _, r := range cfg.ScopedClientRestriction.Rules {
		r.ID = strings.TrimSpace(r.ID)
		if r.ID == "" || seenClientRuleIDs[r.ID] {
			r.ID = "cr_" + strings.ToLower(rand.Text()[:8])
		}
		seenClientRuleIDs[r.ID] = true
		r.Name = strings.TrimSpace(r.Name)
		r.ScopeType = strings.TrimSpace(r.ScopeType)
		r.Target = strings.TrimSpace(r.Target)
		r.Mode = strings.TrimSpace(r.Mode)
		r.Action = strings.TrimSpace(r.Action)
		r.FallbackGroup = strings.TrimSpace(r.FallbackGroup)
		r.ExemptUserIDs = strings.TrimSpace(r.ExemptUserIDs)

		if r.Target == "" {
			return Config{}, common.NewMessage("Scoped client restriction target is required")
		}
		switch r.ScopeType {
		case ScopeGroup:
		case ScopeToken, ScopeChannel:
			id, err := strconv.Atoi(r.Target)
			if err != nil || id <= 0 {
				return Config{}, common.NewMessage("Token or channel restriction target must be a positive integer ID")
			}
			r.Target = strconv.Itoa(id)
		default:
			return Config{}, common.NewMessage("Invalid client restriction scope type")
		}
		if err := common.ValidateClientRestrictionMode(r.Mode); err != nil {
			return Config{}, common.NewMessage("Invalid client restriction mode")
		}
		if r.Action == "" {
			r.Action = ClientActionBlock
		}
		switch r.Action {
		case ClientActionBlock:
		case ClientActionFallbackGroup:
			if r.ScopeType == ScopeChannel {
				return Config{}, common.NewMessage("Fallback group action is only supported for group or token scopes")
			}
			if r.FallbackGroup == "" {
				return Config{}, common.NewMessage("Fallback group is required when using fallback group action")
			}
		default:
			return Config{}, common.NewMessage("Invalid client restriction action")
		}
		cleanPresets := make([]string, 0, len(r.Presets))
		for _, p := range r.Presets {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			if !common.IsValidClientRestrictionPreset(p) {
				return Config{}, common.NewMessage("Unknown client restriction preset")
			}
			if !slices.Contains(cleanPresets, p) {
				cleanPresets = append(cleanPresets, p)
			}
		}
		r.Presets = cleanPresets
		if err := common.ValidateClientRestrictionPatterns(r.Patterns); err != nil {
			return Config{}, common.NewMessage("Invalid client restriction pattern")
		}
		if err := common.ValidateUserConcurrencyLimitExemptions(r.ExemptUserIDs); err != nil {
			return Config{}, common.NewMessage("Exempt UIDs must be positive integers separated by commas or whitespace")
		}
		if r.Name == "" {
			r.Name = r.ScopeType + ":" + r.Target
		}
		normClientRules = append(normClientRules, r)
	}
	cfg.ScopedClientRestriction.Rules = normClientRules

	// 2. Rolling quota windows
	if cfg.RollingQuota.ShortWindowHours == 0 {
		cfg.RollingQuota.ShortWindowHours = 5
	}
	if cfg.RollingQuota.ShortWindowHours < 1 || cfg.RollingQuota.ShortWindowHours > 24 {
		return Config{}, common.NewMessage("Rolling short window must be between 1 and 24 hours")
	}
	cfg.RollingQuota.ExemptUserIDs = strings.TrimSpace(cfg.RollingQuota.ExemptUserIDs)
	if err := common.ValidateUserConcurrencyLimitExemptions(cfg.RollingQuota.ExemptUserIDs); err != nil {
		return Config{}, common.NewMessage("Exempt UIDs must be positive integers separated by commas or whitespace")
	}
	if cfg.RollingQuota.Global.ShortWindowQuota < 0 || cfg.RollingQuota.Global.WeeklyQuota < 0 || cfg.RollingQuota.Global.MonthlyQuota < 0 {
		return Config{}, common.NewMessage("Quota limits cannot be negative")
	}
	if len(cfg.RollingQuota.GroupRules) > 200 {
		return Config{}, common.NewMessage("Rolling quota group rules cannot exceed 200 entries")
	}
	normGroupRules := make([]GroupRollingQuotaRule, 0, len(cfg.RollingQuota.GroupRules))
	seenGroups := make(map[string]bool)
	for _, r := range cfg.RollingQuota.GroupRules {
		r.Group = strings.TrimSpace(r.Group)
		if r.Group == "" || seenGroups[r.Group] {
			continue
		}
		if r.ShortWindowQuota < 0 || r.WeeklyQuota < 0 || r.MonthlyQuota < 0 {
			return Config{}, common.NewMessage("Quota limits cannot be negative")
		}
		seenGroups[r.Group] = true
		normGroupRules = append(normGroupRules, r)
	}
	cfg.RollingQuota.GroupRules = normGroupRules

	// 3. Per-token limits
	if err := validateTokenLimitNumbers(cfg.TokenLimits.Default.RPM, cfg.TokenLimits.Default.TPM, cfg.TokenLimits.Default.MaxConcurrency, cfg.TokenLimits.Default.DailyQuota); err != nil {
		return Config{}, err
	}
	if len(cfg.TokenLimits.Overrides) > 500 {
		return Config{}, common.NewMessage("Token limit overrides cannot exceed 500 entries")
	}
	normOverrides := make([]TokenLimitOverride, 0, len(cfg.TokenLimits.Overrides))
	seenTokenIDs := make(map[int]bool)
	for _, ov := range cfg.TokenLimits.Overrides {
		if ov.TokenID <= 0 {
			return Config{}, common.NewMessage("Token override ID must be a positive integer")
		}
		if seenTokenIDs[ov.TokenID] {
			continue
		}
		if err := validateTokenLimitNumbers(ov.RPM, ov.TPM, ov.MaxConcurrency, ov.DailyQuota); err != nil {
			return Config{}, err
		}
		ov.Note = strings.TrimSpace(ov.Note)
		seenTokenIDs[ov.TokenID] = true
		normOverrides = append(normOverrides, ov)
	}
	cfg.TokenLimits.Overrides = normOverrides

	// 4. Channel cooldown
	if cfg.ChannelCooldown.FailureThreshold < 1 || cfg.ChannelCooldown.FailureThreshold > 100 {
		return Config{}, common.NewMessage("Cooldown failure threshold must be between 1 and 100")
	}
	if cfg.ChannelCooldown.FailureWindowSeconds < 5 || cfg.ChannelCooldown.FailureWindowSeconds > 3600 {
		return Config{}, common.NewMessage("Cooldown failure window must be between 5 and 3600 seconds")
	}
	if cfg.ChannelCooldown.BaseCooldownSeconds < 5 || cfg.ChannelCooldown.BaseCooldownSeconds > 3600 {
		return Config{}, common.NewMessage("Base cooldown duration must be between 5 and 3600 seconds")
	}
	if cfg.ChannelCooldown.MaxCooldownSeconds < cfg.ChannelCooldown.BaseCooldownSeconds || cfg.ChannelCooldown.MaxCooldownSeconds > 86400 {
		return Config{}, common.NewMessage("Max cooldown duration must be at least base cooldown and at most 86400 seconds")
	}
	cleanCodes := make([]int, 0, len(cfg.ChannelCooldown.CooldownStatusCodes))
	for _, code := range cfg.ChannelCooldown.CooldownStatusCodes {
		if code >= 400 && code <= 599 && !slices.Contains(cleanCodes, code) {
			cleanCodes = append(cleanCodes, code)
		}
	}
	if len(cleanCodes) == 0 {
		cleanCodes = []int{429, 502, 503, 504, 529}
	}
	slices.Sort(cleanCodes)
	cfg.ChannelCooldown.CooldownStatusCodes = cleanCodes

	// 5. Coding Agent protocol bridge & body rewriter
	cfg.AgentBridge.StripThinkingModelPatterns = normalizeStringSlice(cfg.AgentBridge.StripThinkingModelPatterns, 100)
	cfg.AgentBridge.BlockedBetaHeaders = normalizeStringSlice(cfg.AgentBridge.BlockedBetaHeaders, 100)
	if len(cfg.AgentBridge.Rules) > 200 {
		return Config{}, common.NewMessage("Agent bridge rewrite rules cannot exceed 200 entries")
	}
	seenBridgeIDs := make(map[string]bool)
	normBridgeRules := make([]AgentRewriteRule, 0, len(cfg.AgentBridge.Rules))
	for _, r := range cfg.AgentBridge.Rules {
		r.ID = strings.TrimSpace(r.ID)
		if r.ID == "" || seenBridgeIDs[r.ID] {
			r.ID = "ab_" + strings.ToLower(rand.Text()[:8])
		}
		seenBridgeIDs[r.ID] = true
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			r.Name = r.ID
		}
		cleanPresets := make([]string, 0, len(r.ClientPresets))
		for _, p := range r.ClientPresets {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			if !common.IsValidClientRestrictionPreset(p) {
				return Config{}, common.NewMessage("Unknown client restriction preset")
			}
			if !slices.Contains(cleanPresets, p) {
				cleanPresets = append(cleanPresets, p)
			}
		}
		r.ClientPresets = cleanPresets
		r.Groups = normalizeStringSlice(r.Groups, 50)
		r.Models = normalizeStringSlice(r.Models, 100)
		r.Formats = normalizeFormats(r.Formats)
		r.RemoveFields = normalizeStringSlice(r.RemoveFields, 100)
		r.RemoveHeaders = normalizeStringSlice(r.RemoveHeaders, 100)
		cleanChannelIDs := make([]int, 0, len(r.ChannelIDs))
		for _, id := range r.ChannelIDs {
			if id > 0 && !slices.Contains(cleanChannelIDs, id) {
				cleanChannelIDs = append(cleanChannelIDs, id)
			}
		}
		r.ChannelIDs = cleanChannelIDs
		if r.SetFields == nil {
			r.SetFields = map[string]any{}
		}
		if r.DefaultFields == nil {
			r.DefaultFields = map[string]any{}
		}
		if r.SetHeaders == nil {
			r.SetHeaders = map[string]string{}
		}
		normBridgeRules = append(normBridgeRules, r)
	}
	cfg.AgentBridge.Rules = normBridgeRules

	return cfg, nil
}

func validateTokenLimitNumbers(rpm int, tpm int64, maxConc int, dailyQuota int64) error {
	if rpm < 0 || rpm > 1000000 {
		return common.NewMessage("Token RPM limit must be between 0 and 1000000")
	}
	if tpm < 0 || tpm > 1000000000000 {
		return common.NewMessage("Token TPM limit must be non-negative")
	}
	if maxConc < 0 || maxConc > 10000 {
		return common.NewMessage("Token concurrency limit must be between 0 and 10000")
	}
	if dailyQuota < 0 {
		return common.NewMessage("Quota limits cannot be negative")
	}
	return nil
}

func normalizeStringSlice(items []string, maxLen int) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) >= maxLen {
			break
		}
	}
	return out
}

func normalizeFormats(items []string) []string {
	out := make([]string, 0, len(items))
	for _, raw := range items {
		f := strings.ToLower(strings.TrimSpace(raw))
		switch f {
		case "openai", "claude", "openai_responses", "gemini":
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}
