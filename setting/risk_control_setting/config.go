package risk_control_setting

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// ConfigOption is the options table key storing the risk control configuration JSON.
const ConfigOption = "risk_control_setting.config"

const (
	ActionAlert        = "alert"
	ActionTempBlock    = "temp_block"
	ActionDisableToken = "disable_token"
	ActionDisableUser  = "disable_user"
)

const (
	CategoryProbe        = "probe"
	CategoryDistribution = "distribution"
	CategoryRelay        = "relay"
	CategoryViolation    = "violation"
)

const (
	RuleModelsProbe          = "models_probe"
	RuleModelSweep           = "model_sweep"
	RuleTinyProbeRatio       = "tiny_probe_ratio"
	RuleErrorBurst           = "error_burst"
	RuleMultiIP              = "multi_ip"
	RuleMultiUA              = "multi_ua"
	RuleRelayProxy           = "relay_proxy"
	RuleSustainedRelay       = "sustained_relay"
	RulePolicyViolationBurst = "policy_violation_burst"
	RuleSameIPMultiAccount   = "same_ip_multi_account"
)

type ModelsProbeRule struct {
	Enabled  bool   `json:"enabled"`
	Action   string `json:"action"`
	Weight   int    `json:"weight"`
	MinCount int    `json:"min_count"`
}

type ModelSweepRule struct {
	Enabled           bool   `json:"enabled"`
	Action            string `json:"action"`
	Weight            int    `json:"weight"`
	MinDistinctModels int    `json:"min_distinct_models"`
	MaxAvgTokens      int    `json:"max_avg_tokens"`
}

type TinyProbeRatioRule struct {
	Enabled         bool   `json:"enabled"`
	Action          string `json:"action"`
	Weight          int    `json:"weight"`
	MinRequests     int    `json:"min_requests"`
	MaxTokensPerReq int    `json:"max_tokens_per_req"`
	MinRatioPercent int    `json:"min_ratio_percent"`
}

type ErrorBurstRule struct {
	Enabled             bool   `json:"enabled"`
	Action              string `json:"action"`
	Weight              int    `json:"weight"`
	MinErrors           int    `json:"min_errors"`
	MinErrorRatePercent int    `json:"min_error_rate_percent"`
}

type MultiIPRule struct {
	Enabled        bool   `json:"enabled"`
	Action         string `json:"action"`
	Weight         int    `json:"weight"`
	MinDistinctIPs int    `json:"min_distinct_ips"`
}

type MultiUARule struct {
	Enabled        bool   `json:"enabled"`
	Action         string `json:"action"`
	Weight         int    `json:"weight"`
	MinDistinctUAs int    `json:"min_distinct_uas"`
}

type RelayProxyRule struct {
	Enabled           bool   `json:"enabled"`
	Action            string `json:"action"`
	Weight            int    `json:"weight"`
	MinRequests       int    `json:"min_requests"`
	MinDistinctModels int    `json:"min_distinct_models"`
}

type SustainedRelayRule struct {
	Enabled           bool   `json:"enabled"`
	Action            string `json:"action"`
	Weight            int    `json:"weight"`
	MinActiveHours    int    `json:"min_active_hours"`
	MinRequests       int    `json:"min_requests"`
	MinDistinctModels int    `json:"min_distinct_models"`
	// MinDistinctIPs measures source spread without trusting User-Agent.
	MinDistinctIPs int `json:"min_distinct_ips"`
}

type PolicyViolationBurstRule struct {
	Enabled       bool   `json:"enabled"`
	Action        string `json:"action"`
	Weight        int    `json:"weight"`
	MinViolations int    `json:"min_violations"`
}

type SameIPMultiAccountRule struct {
	Enabled          bool   `json:"enabled"`
	Action           string `json:"action"`
	Weight           int    `json:"weight"`
	MinDistinctUsers int    `json:"min_distinct_users"`
}

type RulesConfig struct {
	ModelsProbe          ModelsProbeRule          `json:"models_probe"`
	ModelSweep           ModelSweepRule           `json:"model_sweep"`
	TinyProbeRatio       TinyProbeRatioRule       `json:"tiny_probe_ratio"`
	ErrorBurst           ErrorBurstRule           `json:"error_burst"`
	MultiIP              MultiIPRule              `json:"multi_ip"`
	MultiUA              MultiUARule              `json:"multi_ua"`
	RelayProxy           RelayProxyRule           `json:"relay_proxy"`
	SustainedRelay       SustainedRelayRule       `json:"sustained_relay"`
	PolicyViolationBurst PolicyViolationBurstRule `json:"policy_violation_burst"`
	SameIPMultiAccount   SameIPMultiAccountRule   `json:"same_ip_multi_account"`
}

type Config struct {
	Enabled                bool        `json:"enabled"`
	WindowMinutes          int         `json:"window_minutes"`
	ScanHours              int         `json:"scan_hours"`
	TempBlockMinutes       int         `json:"temp_block_minutes"`
	AutoDisableAfterBlocks int         `json:"auto_disable_after_blocks"`
	ExemptUserIDs          string      `json:"exempt_user_ids"`
	RelayUserAgents        []string    `json:"relay_user_agents"`
	Rules                  RulesConfig `json:"rules"`
}

var defaultRelayUserAgents = []string{
	"new-api",
	"one-api",
	"one-hub",
	"veloera",
	"litellm",
	"sub2api",
	"openai-forward",
	"nextchat",
	"lobechat",
	"go-http-client",
	"python-requests",
	"aiohttp",
	"httpx",
	"curl/",
}

func DefaultConfig() Config {
	return Config{
		Enabled:          true,
		WindowMinutes:    15,
		ScanHours:        24,
		TempBlockMinutes: 30,
		ExemptUserIDs:    "",
		RelayUserAgents:  append([]string{}, defaultRelayUserAgents...),
		Rules: RulesConfig{
			ModelsProbe: ModelsProbeRule{
				Enabled:  true,
				Action:   ActionAlert,
				Weight:   30,
				MinCount: 15,
			},
			ModelSweep: ModelSweepRule{
				Enabled:           true,
				Action:            ActionAlert,
				Weight:            35,
				MinDistinctModels: 8,
				MaxAvgTokens:      120,
			},
			TinyProbeRatio: TinyProbeRatioRule{
				Enabled:         true,
				Action:          ActionAlert,
				Weight:          25,
				MinRequests:     12,
				MaxTokensPerReq: 80,
				MinRatioPercent: 75,
			},
			ErrorBurst: ErrorBurstRule{
				Enabled:             true,
				Action:              ActionAlert,
				Weight:              25,
				MinErrors:           15,
				MinErrorRatePercent: 60,
			},
			MultiIP: MultiIPRule{
				Enabled:        true,
				Action:         ActionAlert,
				Weight:         40,
				MinDistinctIPs: 2,
			},
			MultiUA: MultiUARule{
				Enabled:        true,
				Action:         ActionAlert,
				Weight:         30,
				MinDistinctUAs: 4,
			},
			RelayProxy: RelayProxyRule{
				Enabled:           true,
				Action:            ActionAlert,
				Weight:            40,
				MinRequests:       40,
				MinDistinctModels: 4,
			},
			SustainedRelay: SustainedRelayRule{
				Enabled:           true,
				Action:            ActionAlert,
				Weight:            35,
				MinActiveHours:    16,
				MinRequests:       150,
				MinDistinctModels: 5,
				MinDistinctIPs:    2,
			},
			PolicyViolationBurst: PolicyViolationBurstRule{
				Enabled:       true,
				Action:        ActionAlert,
				Weight:        45,
				MinViolations: 5,
			},
			SameIPMultiAccount: SameIPMultiAccountRule{
				Enabled:          true,
				Action:           ActionAlert,
				Weight:           35,
				MinDistinctUsers: 3,
			},
		},
	}
}

type StoredConfig struct {
	Config
}

type RiskControlSetting struct {
	Config StoredConfig `json:"config"`
}

var (
	configMu           sync.RWMutex
	riskControlSetting = RiskControlSetting{Config: StoredConfig{Config: DefaultConfig()}}
	exemptUserSet      = map[int]bool{}
	relayUAPatterns    = normalizePatterns(defaultRelayUserAgents)
)

func init() {
	config.GlobalConfig.Register("risk_control_setting", &riskControlSetting)
}

func (s *StoredConfig) UnmarshalJSON(data []byte) error {
	cfg := DefaultConfig()
	if len(data) > 0 && string(data) != "null" {
		if err := common.Unmarshal(data, &cfg); err != nil {
			return err
		}
	}
	normalized, exempt, err := NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	configMu.Lock()
	s.Config = normalized
	exemptUserSet = exempt
	relayUAPatterns = normalizePatterns(normalized.RelayUserAgents)
	configMu.Unlock()
	return nil
}

func (s StoredConfig) MarshalJSON() ([]byte, error) {
	configMu.RLock()
	cfg := s.Config.Clone()
	configMu.RUnlock()
	return common.Marshal(cfg)
}

func (c Config) Clone() Config {
	copied := c
	copied.RelayUserAgents = append([]string{}, c.RelayUserAgents...)
	return copied
}

func GetConfig() Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return riskControlSetting.Config.Config.Clone()
}

// SetConfig updates the in-memory snapshot directly (used by tests and after validation).
func SetConfig(cfg Config) error {
	normalized, exempt, err := NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	configMu.Lock()
	riskControlSetting.Config.Config = normalized
	exemptUserSet = exempt
	relayUAPatterns = normalizePatterns(normalized.RelayUserAgents)
	configMu.Unlock()
	return nil
}

func IsUserExempt(userID int) bool {
	if userID <= 0 {
		return false
	}
	configMu.RLock()
	defer configMu.RUnlock()
	return exemptUserSet[userID]
}

func MatchesRelayUserAgent(userAgent string) (bool, string) {
	ua := strings.ToLower(strings.TrimSpace(userAgent))
	if ua == "" {
		return false, ""
	}
	configMu.RLock()
	patterns := relayUAPatterns
	configMu.RUnlock()
	for _, pat := range patterns {
		if strings.Contains(ua, pat) {
			return true, pat
		}
	}
	return false, ""
}

// AppendExemptUserID returns an updated ExemptUserIDs string with userID included once.
func AppendExemptUserID(existing string, userID int) (string, error) {
	if userID <= 0 {
		return "", common.NewMessage("Invalid user ID")
	}
	set, err := common.ParseUserIDSet(existing)
	if err != nil {
		return "", err
	}
	set[userID] = true
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.Itoa(id))
	}
	return strings.Join(parts, ","), nil
}

func NormalizeAndValidate(cfg Config) (Config, map[int]bool, error) {
	if cfg.WindowMinutes < 1 || cfg.WindowMinutes > 1440 {
		return Config{}, nil, common.NewMessage("Risk control window must be between 1 and 1440 minutes")
	}
	if cfg.ScanHours < 1 || cfg.ScanHours > 168 {
		return Config{}, nil, common.NewMessage("Risk control scan range must be between 1 and 168 hours")
	}
	if cfg.TempBlockMinutes < 1 || cfg.TempBlockMinutes > 10080 {
		return Config{}, nil, common.NewMessage("Temporary block duration must be between 1 and 10080 minutes")
	}
	if cfg.AutoDisableAfterBlocks < 0 || cfg.AutoDisableAfterBlocks > 1000 {
		return Config{}, nil, common.NewMessage("Auto disable threshold must be between 0 and 1000")
	}
	cfg.ExemptUserIDs = strings.TrimSpace(cfg.ExemptUserIDs)
	exempt, err := common.ParseUserIDSet(cfg.ExemptUserIDs)
	if err != nil {
		return Config{}, nil, common.NewMessage("Exempt UIDs must be positive integers separated by commas or whitespace")
	}
	cfg.RelayUserAgents = normalizePatterns(cfg.RelayUserAgents)
	if len(cfg.RelayUserAgents) > 100 {
		return Config{}, nil, common.NewMessage("Relay User-Agent signatures cannot exceed 100 entries")
	}

	if err := validateAction(cfg.Rules.ModelsProbe.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.ModelsProbe.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.ModelsProbe.MinCount < 2 || cfg.Rules.ModelsProbe.MinCount > 100000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.ModelSweep.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.ModelSweep.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.ModelSweep.MinDistinctModels < 2 || cfg.Rules.ModelSweep.MinDistinctModels > 1000 || cfg.Rules.ModelSweep.MaxAvgTokens < 0 || cfg.Rules.ModelSweep.MaxAvgTokens > 100000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.TinyProbeRatio.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.TinyProbeRatio.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.TinyProbeRatio.MinRequests < 2 || cfg.Rules.TinyProbeRatio.MinRequests > 100000 ||
		cfg.Rules.TinyProbeRatio.MaxTokensPerReq < 1 || cfg.Rules.TinyProbeRatio.MaxTokensPerReq > 100000 ||
		cfg.Rules.TinyProbeRatio.MinRatioPercent < 10 || cfg.Rules.TinyProbeRatio.MinRatioPercent > 100 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.ErrorBurst.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.ErrorBurst.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.ErrorBurst.MinErrors < 2 || cfg.Rules.ErrorBurst.MinErrors > 100000 ||
		cfg.Rules.ErrorBurst.MinErrorRatePercent < 10 || cfg.Rules.ErrorBurst.MinErrorRatePercent > 100 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.MultiIP.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.MultiIP.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.MultiIP.MinDistinctIPs < 2 || cfg.Rules.MultiIP.MinDistinctIPs > 10000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.MultiUA.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.MultiUA.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.MultiUA.MinDistinctUAs < 2 || cfg.Rules.MultiUA.MinDistinctUAs > 1000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.RelayProxy.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.RelayProxy.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.RelayProxy.MinRequests < 2 || cfg.Rules.RelayProxy.MinRequests > 1000000 ||
		cfg.Rules.RelayProxy.MinDistinctModels < 1 || cfg.Rules.RelayProxy.MinDistinctModels > 1000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.SustainedRelay.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.SustainedRelay.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.SustainedRelay.MinActiveHours < 2 || cfg.Rules.SustainedRelay.MinActiveHours > 168 ||
		cfg.Rules.SustainedRelay.MinRequests < 5 || cfg.Rules.SustainedRelay.MinRequests > 10000000 ||
		cfg.Rules.SustainedRelay.MinDistinctModels < 1 || cfg.Rules.SustainedRelay.MinDistinctModels > 1000 ||
		cfg.Rules.SustainedRelay.MinDistinctIPs < 1 || cfg.Rules.SustainedRelay.MinDistinctIPs > 10000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.PolicyViolationBurst.Action, true); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.PolicyViolationBurst.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.PolicyViolationBurst.MinViolations < 1 || cfg.Rules.PolicyViolationBurst.MinViolations > 10000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	if err := validateAction(cfg.Rules.SameIPMultiAccount.Action, false); err != nil {
		return Config{}, nil, err
	}
	if err := validateWeight(cfg.Rules.SameIPMultiAccount.Weight); err != nil {
		return Config{}, nil, err
	}
	if cfg.Rules.SameIPMultiAccount.MinDistinctUsers < 2 || cfg.Rules.SameIPMultiAccount.MinDistinctUsers > 1000 {
		return Config{}, nil, common.NewMessage("Rule threshold out of range")
	}

	return cfg, exempt, nil
}

func validateAction(action string, allowDisableToken bool) error {
	switch action {
	case ActionAlert, ActionTempBlock, ActionDisableUser:
		return nil
	case ActionDisableToken:
		if allowDisableToken {
			return nil
		}
	}
	return common.NewMessage("Invalid risk control rule action")
}

func validateWeight(weight int) error {
	if weight < 1 || weight > 100 {
		return common.NewMessage("Rule weight must be between 1 and 100")
	}
	return nil
}

func normalizePatterns(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" || seen[p] {
			continue
		}
		if len(p) > 128 {
			p = p[:128]
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
