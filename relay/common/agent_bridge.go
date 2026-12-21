package common

import (
	"net/http"
	"slices"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/gateway_policy_setting"
	"github.com/gin-gonic/gin"
)

const agentBridgeMaxTokensCap = 1000000

// ApplyAgentBridgeRules applies Coding Agent protocol bridging presets and
// declarative body/header rewrite rules to an outbound JSON request body.
func ApplyAgentBridgeRules(c *gin.Context, info *RelayInfo, jsonData []byte) ([]byte, error) {
	cfg := gateway_policy_setting.GetConfig().AgentBridge
	if !cfg.Enabled || len(jsonData) == 0 {
		return jsonData, nil
	}

	var headers http.Header
	if c != nil && c.Request != nil {
		headers = c.Request.Header
	}
	format := normalizeBridgeFormat(info)
	modelName := ""
	group := ""
	channelID := 0
	if info != nil {
		modelName = info.UpstreamModelName
		if modelName == "" {
			modelName = info.OriginModelName
		}
		group = info.UsingGroup
		channelID = info.ChannelId
	}

	before := jsonData
	doc := ojson.NewDoc(jsonData)
	modified := false

	// 1. Built-in Coding Agent protocol bridge presets
	if cfg.StripThinkingOnNonThinkingModels && matchesAnyGlob(modelName, cfg.StripThinkingModelPatterns) {
		for _, field := range []string{"thinking", "reasoning", "reasoning_effort", "generationConfig.thinkingConfig"} {
			if doc.Get(field).Exists() {
				doc.Delete(field)
				modified = true
			}
		}
	}

	if cfg.NormalizeOpenAIResponsesTools && format == "openai_responses" {
		for _, field := range []string{"store", "service_tier", "prompt_cache_key", "safety_identifier"} {
			if doc.Get(field).Exists() {
				doc.Delete(field)
				modified = true
			}
		}
	}

	if cfg.ForceStreamIncludeUsage && format == "openai" && doc.Get("stream").Bool() {
		if !doc.Get("stream_options.include_usage").Exists() {
			if err := doc.Set("stream_options.include_usage", true); err == nil {
				modified = true
			}
		}
	}

	if cfg.EnsureAnthropicPromptCache && format == "claude" {
		if updated, ok := ensureClaudeSystemPromptCache(doc.Bytes()); ok {
			doc = ojson.NewDoc(updated)
			modified = true
		}
	}

	if cfg.StripAnthropicBetaHeaders && len(cfg.BlockedBetaHeaders) > 0 && headers != nil {
		stripAnthropicBetaFlags(headers, cfg.BlockedBetaHeaders)
	}

	// 2. Declarative custom rewrite rules
	for _, rule := range cfg.Rules {
		if !rule.Enabled {
			continue
		}
		if !matchesBridgeRule(rule, headers, group, channelID, modelName, format) {
			continue
		}
		for _, path := range rule.RemoveFields {
			if path != "" && doc.Get(path).Exists() {
				doc.Delete(path)
				modified = true
			}
		}
		for path, val := range rule.DefaultFields {
			if path == "" || doc.Get(path).Exists() {
				continue
			}
			safeVal := sanitizeBridgeFieldValue(path, val)
			if err := doc.Set(path, safeVal); err == nil {
				modified = true
			}
		}
		for path, val := range rule.SetFields {
			if path == "" {
				continue
			}
			safeVal := sanitizeBridgeFieldValue(path, val)
			if err := doc.Set(path, safeVal); err == nil {
				modified = true
			}
		}
		if len(rule.RemoveHeaders) > 0 {
			applyBridgeHeaderRemovals(headers, info, rule.RemoveHeaders)
		}
		if len(rule.SetHeaders) > 0 {
			applyBridgeHeaderSets(headers, info, rule.SetHeaders)
		}
	}

	if !modified {
		return jsonData, nil
	}
	after := doc.Bytes()
	syncReasoningEffortAfterParamOverride(info, before, after)
	return after, nil
}

func normalizeBridgeFormat(info *RelayInfo) string {
	if info == nil {
		return ""
	}
	switch info.GetFinalRequestRelayFormat() {
	case types.RelayFormatClaude:
		return "claude"
	case types.RelayFormatOpenAIResponses:
		return "openai_responses"
	case types.RelayFormatGemini:
		return "gemini"
	case types.RelayFormatOpenAI:
		return "openai"
	default:
		return strings.ToLower(string(info.GetFinalRequestRelayFormat()))
	}
}

func matchesBridgeRule(rule gateway_policy_setting.AgentRewriteRule, headers http.Header, group string, channelID int, modelName string, format string) bool {
	if len(rule.ClientPresets) > 0 {
		if ok, _ := common.MatchesAnyClientPreset(rule.ClientPresets, headers); !ok {
			return false
		}
	}
	if len(rule.Groups) > 0 && !slices.Contains(rule.Groups, group) {
		return false
	}
	if len(rule.ChannelIDs) > 0 && !slices.Contains(rule.ChannelIDs, channelID) {
		return false
	}
	if len(rule.Formats) > 0 && !slices.Contains(rule.Formats, format) {
		return false
	}
	if len(rule.Models) > 0 && !matchesAnyGlob(modelName, rule.Models) {
		return false
	}
	return true
}

func matchesAnyGlob(value string, patterns []string) bool {
	if value == "" || len(patterns) == 0 {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(value))
	for _, raw := range patterns {
		pat := strings.ToLower(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		if wildcardMatch(pat, target) {
			return true
		}
	}
	return false
}

func wildcardMatch(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return s == pattern
	}
	if parts[0] != "" && !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	last := parts[len(parts)-1]
	if last != "" && !strings.HasSuffix(s, last) {
		return false
	}
	if last != "" {
		s = s[:len(s)-len(last)]
	}
	for _, mid := range parts[1 : len(parts)-1] {
		if mid == "" {
			continue
		}
		idx := strings.Index(s, mid)
		if idx < 0 {
			return false
		}
		s = s[idx+len(mid):]
	}
	return true
}

func ensureClaudeSystemPromptCache(raw []byte) ([]byte, bool) {
	var body map[string]any
	if err := common.Unmarshal(raw, &body); err != nil {
		return raw, false
	}
	sysVal, exists := body["system"]
	if !exists || sysVal == nil {
		return raw, false
	}
	switch sys := sysVal.(type) {
	case string:
		if strings.TrimSpace(sys) == "" {
			return raw, false
		}
		body["system"] = []map[string]any{
			{
				"type":          "text",
				"text":          sys,
				"cache_control": map[string]string{"type": "ephemeral"},
			},
		}
	case []any:
		if len(sys) == 0 {
			return raw, false
		}
		last, ok := sys[len(sys)-1].(map[string]any)
		if !ok {
			return raw, false
		}
		if _, hasCache := last["cache_control"]; hasCache {
			return raw, false
		}
		last["cache_control"] = map[string]string{"type": "ephemeral"}
		sys[len(sys)-1] = last
		body["system"] = sys
	default:
		return raw, false
	}
	encoded, err := common.Marshal(body)
	if err != nil {
		return raw, false
	}
	return encoded, true
}

func stripAnthropicBetaFlags(headers http.Header, blocked []string) {
	if headers == nil || len(blocked) == 0 {
		return
	}
	rawValues := headers.Values("anthropic-beta")
	if len(rawValues) == 0 {
		return
	}
	blockedSet := make(map[string]bool, len(blocked))
	for _, b := range blocked {
		b = strings.ToLower(strings.TrimSpace(b))
		if b != "" {
			blockedSet[b] = true
		}
	}
	kept := make([]string, 0)
	for _, line := range rawValues {
		for token := range strings.SplitSeq(line, ",") {
			token = strings.TrimSpace(token)
			if token == "" {
				continue
			}
			if blockedSet[strings.ToLower(token)] {
				continue
			}
			kept = append(kept, token)
		}
	}
	headers.Del("anthropic-beta")
	if len(kept) > 0 {
		headers.Set("anthropic-beta", strings.Join(kept, ","))
	}
}

func applyBridgeHeaderRemovals(headers http.Header, info *RelayInfo, removals []string) {
	var betaDrops []string
	for _, raw := range removals {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if flag, ok := strings.CutPrefix(strings.ToLower(item), "anthropic-beta:"); ok {
			if flag = strings.TrimSpace(flag); flag != "" {
				betaDrops = append(betaDrops, flag)
			}
			continue
		}
		if headers != nil {
			headers.Del(item)
		}
		if info != nil && len(info.HeadersOverride) > 0 {
			for k := range info.HeadersOverride {
				if strings.EqualFold(k, item) {
					delete(info.HeadersOverride, k)
				}
			}
		}
	}
	if len(betaDrops) > 0 && headers != nil {
		stripAnthropicBetaFlags(headers, betaDrops)
	}
}

func applyBridgeHeaderSets(headers http.Header, info *RelayInfo, sets map[string]string) {
	if len(sets) == 0 {
		return
	}
	if info != nil {
		if info.HeadersOverride == nil {
			info.HeadersOverride = make(map[string]any, len(sets))
		}
		for k, v := range sets {
			info.HeadersOverride[k] = v
		}
	}
	if headers != nil {
		for k, v := range sets {
			if strings.EqualFold(k, "anthropic-beta") {
				headers.Set(k, v)
			}
		}
	}
}

// sanitizeBridgeFieldValue preserves billing safety bounds on max_tokens and n.
func sanitizeBridgeFieldValue(path string, val any) any {
	lower := strings.ToLower(strings.TrimSpace(path))
	switch lower {
	case "max_tokens", "max_completion_tokens", "max_output_tokens":
		switch n := val.(type) {
		case float64:
			if n < 1 {
				return 1
			}
			if n > agentBridgeMaxTokensCap {
				return agentBridgeMaxTokensCap
			}
		case int:
			if n < 1 {
				return 1
			}
			if n > agentBridgeMaxTokensCap {
				return agentBridgeMaxTokensCap
			}
		}
	case "n":
		switch n := val.(type) {
		case float64:
			if n < 1 {
				return 1
			}
			if n > 10 {
				return 10
			}
		case int:
			if n < 1 {
				return 1
			}
			if n > 10 {
				return 10
			}
		}
	}
	return val
}
