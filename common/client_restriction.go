package common

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	ClientRestrictionModeBlock = "block"
	ClientRestrictionModeAllow = "allow"

	maxClientRestrictionPatterns = 200
	maxClientRestrictionLineLen  = 256
)

type clientPresetMatcher struct {
	uaSubstrings []string
	headerExists []string
	headerEquals map[string]string
}

type clientPatternMatcher struct {
	isHeader bool
	header   string
	value    string
}

type clientRestrictionSnapshot struct {
	enabled  bool
	mode     string
	presets  []string
	patterns []clientPatternMatcher
	exempt   map[int]bool
}

var clientPresetMatchers = map[string]clientPresetMatcher{
	"claude-code": {
		uaSubstrings: []string{"claude-cli", "claude-code", "claudecode"},
		headerExists: []string{"x-claude-code-session-id"},
		headerEquals: map[string]string{"x-app": "cli"},
	},
	"codex": {
		uaSubstrings: []string{"codex", "openai-codex"},
	},
	"gemini-cli": {
		uaSubstrings: []string{"gemini-cli", "geminicli", "google-genai-cli"},
	},
	"cursor": {
		uaSubstrings: []string{"cursor"},
	},
	"cline": {
		uaSubstrings: []string{"cline"},
	},
	"roo-code": {
		uaSubstrings: []string{"roo-code", "roocode", "roo code"},
	},
	"windsurf": {
		uaSubstrings: []string{"windsurf", "codeium"},
	},
	"aider": {
		uaSubstrings: []string{"aider"},
	},
	"opencode": {
		uaSubstrings: []string{"opencode", "open-code"},
	},
	"sillytavern": {
		uaSubstrings: []string{"sillytavern", "tavern"},
	},
}

var (
	clientRestrictionMu       sync.Mutex
	clientRestrictionCompiled atomic.Pointer[clientRestrictionSnapshot]
)

func ValidateClientRestrictionMode(value string) error {
	switch strings.TrimSpace(value) {
	case ClientRestrictionModeBlock, ClientRestrictionModeAllow:
		return nil
	default:
		return errors.New("client restriction mode must be block or allow")
	}
}

func parseClientRestrictionPresets(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var presets []string
	for part := range strings.FieldsFuncSeq(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	}) {
		preset := strings.ToLower(strings.TrimSpace(part))
		if preset == "" {
			continue
		}
		if _, ok := clientPresetMatchers[preset]; !ok {
			return nil, errors.New("unknown client restriction preset: " + preset)
		}
		if !slices.Contains(presets, preset) {
			presets = append(presets, preset)
		}
	}
	return presets, nil
}

func ValidateClientRestrictionPresets(value string) error {
	_, err := parseClientRestrictionPresets(value)
	return err
}

func parseClientRestrictionPatterns(value string) ([]clientPatternMatcher, error) {
	var patterns []clientPatternMatcher
	for rawLine := range strings.SplitSeq(value, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) > maxClientRestrictionLineLen {
			return nil, errors.New("client restriction rule is too long")
		}
		if len(patterns) >= maxClientRestrictionPatterns {
			return nil, errors.New("too many client restriction rules")
		}
		if rest, ok := strings.CutPrefix(strings.ToLower(line), "header:"); ok {
			headerName, headerVal, hasEquals := strings.Cut(rest, "=")
			headerName = strings.TrimSpace(headerName)
			headerVal = strings.TrimSpace(headerVal)
			if headerName == "" || (hasEquals && headerVal == "") {
				return nil, errors.New("invalid header rule in client restriction")
			}
			patterns = append(patterns, clientPatternMatcher{
				isHeader: true,
				header:   headerName,
				value:    headerVal,
			})
			continue
		}
		patterns = append(patterns, clientPatternMatcher{
			value: strings.ToLower(line),
		})
	}
	return patterns, nil
}

func ValidateClientRestrictionPatterns(value string) error {
	_, err := parseClientRestrictionPatterns(value)
	return err
}

func rebuildClientRestrictionSnapshotLocked() {
	mode := strings.TrimSpace(ClientRestrictionMode)
	if mode != ClientRestrictionModeAllow {
		mode = ClientRestrictionModeBlock
	}
	presets, _ := parseClientRestrictionPresets(ClientRestrictionPresets)
	patterns, _ := parseClientRestrictionPatterns(ClientRestrictionPatterns)
	exemptIDs, _ := parseUserConcurrencyExemptions(ClientRestrictionExemptions)
	var exempt map[int]bool
	if len(exemptIDs) > 0 {
		exempt = make(map[int]bool, len(exemptIDs))
		for _, id := range exemptIDs {
			exempt[id] = true
		}
	}
	clientRestrictionCompiled.Store(&clientRestrictionSnapshot{
		enabled:  ClientRestrictionEnabled,
		mode:     mode,
		presets:  presets,
		patterns: patterns,
		exempt:   exempt,
	})
}

func SetClientRestrictionEnabled(enabled bool) {
	clientRestrictionMu.Lock()
	defer clientRestrictionMu.Unlock()
	ClientRestrictionEnabled = enabled
	rebuildClientRestrictionSnapshotLocked()
}

func SetClientRestrictionMode(value string) error {
	if err := ValidateClientRestrictionMode(value); err != nil {
		return err
	}
	clientRestrictionMu.Lock()
	defer clientRestrictionMu.Unlock()
	ClientRestrictionMode = strings.TrimSpace(value)
	rebuildClientRestrictionSnapshotLocked()
	return nil
}

func SetClientRestrictionPresets(value string) error {
	if err := ValidateClientRestrictionPresets(value); err != nil {
		return err
	}
	clientRestrictionMu.Lock()
	defer clientRestrictionMu.Unlock()
	ClientRestrictionPresets = value
	rebuildClientRestrictionSnapshotLocked()
	return nil
}

func SetClientRestrictionPatterns(value string) error {
	if err := ValidateClientRestrictionPatterns(value); err != nil {
		return err
	}
	clientRestrictionMu.Lock()
	defer clientRestrictionMu.Unlock()
	ClientRestrictionPatterns = value
	rebuildClientRestrictionSnapshotLocked()
	return nil
}

func SetClientRestrictionExemptions(value string) error {
	if err := ValidateUserConcurrencyLimitExemptions(value); err != nil {
		return err
	}
	clientRestrictionMu.Lock()
	defer clientRestrictionMu.Unlock()
	ClientRestrictionExemptions = value
	rebuildClientRestrictionSnapshotLocked()
	return nil
}

func matchClientPreset(preset string, uaLower string, headers http.Header) bool {
	matcher, ok := clientPresetMatchers[preset]
	if !ok {
		return false
	}
	for _, sub := range matcher.uaSubstrings {
		if strings.Contains(uaLower, sub) {
			return true
		}
	}
	for _, name := range matcher.headerExists {
		if strings.TrimSpace(headers.Get(name)) != "" {
			return true
		}
	}
	for name, expected := range matcher.headerEquals {
		if strings.EqualFold(strings.TrimSpace(headers.Get(name)), expected) {
			return true
		}
	}
	return false
}

func matchClientPattern(pattern clientPatternMatcher, uaLower string, headers http.Header) bool {
	if !pattern.isHeader {
		return strings.Contains(uaLower, pattern.value)
	}
	val := headers.Get(pattern.header)
	if pattern.value == "" {
		return strings.TrimSpace(val) != ""
	}
	for _, item := range headers.Values(pattern.header) {
		if strings.Contains(strings.ToLower(item), pattern.value) {
			return true
		}
	}
	return false
}

// IsValidClientRestrictionPreset reports whether preset is a recognized built-in client preset.
func IsValidClientRestrictionPreset(preset string) bool {
	_, ok := clientPresetMatchers[strings.ToLower(strings.TrimSpace(preset))]
	return ok
}

// MatchesAnyClientPreset checks whether headers match any of the given client preset IDs.
func MatchesAnyClientPreset(presets []string, headers http.Header) (bool, string) {
	if len(presets) == 0 || headers == nil {
		return false, ""
	}
	uaLower := strings.ToLower(headers.Get("User-Agent"))
	for _, raw := range presets {
		preset := strings.ToLower(strings.TrimSpace(raw))
		if preset == "" {
			continue
		}
		if matchClientPreset(preset, uaLower, headers) {
			return true, preset
		}
	}
	return false, ""
}

// EvaluateClientRestrictionRule evaluates a standalone allow/block client policy against request headers.
func EvaluateClientRestrictionRule(mode string, presets []string, patternsRaw string, headers http.Header) (bool, string) {
	patterns, err := parseClientRestrictionPatterns(patternsRaw)
	if err != nil {
		return true, ""
	}
	if len(presets) == 0 && len(patterns) == 0 {
		return true, ""
	}
	if headers == nil {
		if mode == ClientRestrictionModeAllow {
			return false, "not_allowed"
		}
		return true, ""
	}
	uaLower := strings.ToLower(headers.Get("User-Agent"))
	matched := ""
	for _, raw := range presets {
		preset := strings.ToLower(strings.TrimSpace(raw))
		if preset != "" && matchClientPreset(preset, uaLower, headers) {
			matched = preset
			break
		}
	}
	if matched == "" {
		for _, pattern := range patterns {
			if matchClientPattern(pattern, uaLower, headers) {
				if pattern.isHeader {
					matched = "header:" + pattern.header
				} else {
					matched = "pattern"
				}
				break
			}
		}
	}
	if mode == ClientRestrictionModeAllow {
		if matched != "" {
			return true, matched
		}
		return false, "not_allowed"
	}
	if matched != "" {
		return false, matched
	}
	return true, ""
}

// CheckClientRestriction evaluates whether a request from userId with headers
// is allowed under the configured client restriction policy. When enabled with
// no rules configured, requests pass so an empty configuration cannot lock out
// the entire site.
func CheckClientRestriction(userId int, headers http.Header) (bool, string) {
	snapshot := clientRestrictionCompiled.Load()
	if snapshot == nil || !snapshot.enabled {
		return true, ""
	}
	if len(snapshot.presets) == 0 && len(snapshot.patterns) == 0 {
		return true, ""
	}
	if userId > 0 && snapshot.exempt[userId] {
		return true, ""
	}
	uaLower := strings.ToLower(headers.Get("User-Agent"))
	matched := ""
	for _, preset := range snapshot.presets {
		if matchClientPreset(preset, uaLower, headers) {
			matched = preset
			break
		}
	}
	if matched == "" {
		for _, pattern := range snapshot.patterns {
			if matchClientPattern(pattern, uaLower, headers) {
				if pattern.isHeader {
					matched = "header:" + pattern.header
				} else {
					matched = "pattern"
				}
				break
			}
		}
	}
	if snapshot.mode == ClientRestrictionModeAllow {
		if matched != "" {
			return true, matched
		}
		return false, "not_allowed"
	}
	if matched != "" {
		return false, matched
	}
	return true, ""
}
