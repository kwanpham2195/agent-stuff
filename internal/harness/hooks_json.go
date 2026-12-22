package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
)

const (
	// AgentHookTimeoutSeconds bounds SessionStart and PreToolUse hook execution.
	AgentHookTimeoutSeconds = 5

	// SessionStartMatcher triggers SessionStart across startup, resume, clear, compact, and fork.
	SessionStartMatcher = "startup|resume|clear|compact|fork"
	// ClaudePreToolMatcher restricts Claude PreToolUse to shell calls and the
	// delegation tools the review check covers.
	ClaudePreToolMatcher = "Bash|Agent|mcp__t3-code__delegate_task"
	// CodexPreToolMatcher restricts Codex PreToolUse to shell-execution tools and
	// T3 Code's delegate_task, which the review check counts.
	CodexPreToolMatcher = "Bash|shell|exec_command|local_shell|mcp__t3_code__delegate_task|mcp__t3_code_direct__delegate_task"
	// AntigravityHookKey is the top-level named hook key owned by agentctl in hooks.json.
	AntigravityHookKey = "agentctl"
	// AntigravityPreToolMatcher restricts Antigravity PreToolUse to run_command calls,
	// plus invoke_subagent and call_mcp_tool, which the review check counts.
	AntigravityPreToolMatcher = "run_command|invoke_subagent|call_mcp_tool"
)

type agentHookSpec struct {
	jsonEvent string
	cliEvent  string
	matcher   string
}

// AgentHookTargetPath returns the settings/hooks JSON file path managed for harnessName.
func AgentHookTargetPath(cfg config.Config, harnessName string) (string, bool) {
	switch harnessName {
	case "claude":
		if cfg.Harnesses.Paths.Claude == "" {
			return "", false
		}
		return filepath.Join(cfg.Harnesses.Paths.Claude, "settings.json"), true
	case "codex":
		if cfg.Harnesses.Paths.Codex == "" {
			return "", false
		}
		return filepath.Join(cfg.Harnesses.Paths.Codex, "hooks.json"), true
	case "antigravity":
		if cfg.Harnesses.Paths.Antigravity == "" {
			return "", false
		}
		return filepath.Join(cfg.Harnesses.Paths.Antigravity, "hooks.json"), true
	default:
		return "", false
	}
}

// PreToolMatcher returns the tool matcher regex for harnessName's shell PreToolUse hook.
func PreToolMatcher(harnessName string) string {
	switch harnessName {
	case "claude":
		return ClaudePreToolMatcher
	case "codex":
		return CodexPreToolMatcher
	case "antigravity":
		return AntigravityPreToolMatcher
	default:
		return ""
	}
}

// missingBinaryMessage is what a session start prints when agentctl is gone.
const missingBinaryMessage = "agentctl is missing: the Git and review guards are off. Tell the user to reinstall agentctl."

// SessionStartOutput encodes msg as the session start context harnessName reads.
func SessionStartOutput(harnessName, msg string) ([]byte, error) {
	out := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": msg,
		},
	}
	if harnessName == "antigravity" {
		out = map[string]any{
			"injectSteps": []any{
				map[string]any{
					"systemMessage": map[string]any{
						"systemMessage": msg,
					},
				},
			},
		}
	}
	return encodeJSON(out, "")
}

// BuildAgentHookCommand returns a POSIX shell command string that prefers PATH agentctl
// with an executable fallback path and fails open (exit 0) if the binary is absent.
// A session start then says so. Keep the pre-tool string stable: Codex skips a
// changed hook until the user trusts it again.
func BuildAgentHookCommand(execPath, harnessName, cliEvent string) string {
	args := fmt.Sprintf("hook agent %s %s", harnessName, cliEvent)
	absent := "exit 0"
	if cliEvent == "session-start" {
		// Encoding a map of strings cannot fail.
		out, _ := SessionStartOutput(harnessName, missingBinaryMessage)
		absent = fmt.Sprintf("{ printf '%%s\\n' %s; exit 0; }", shellSingleQuote(strings.TrimSuffix(string(out), "\n")))
	}
	if execPath == "" {
		return fmt.Sprintf("b=$(command -v agentctl 2>/dev/null || true); [ -n \"$b\" ] || %s; exec \"$b\" %s", absent, args)
	}
	return fmt.Sprintf(
		"b=$(command -v agentctl 2>/dev/null || true); [ -n \"$b\" ] || b=%s; [ -x \"$b\" ] || %s; exec \"$b\" %s",
		shellSingleQuote(execPath),
		absent,
		args,
	)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func expectedAgentHookSpecs(harnessName string) ([]agentHookSpec, error) {
	matcher := PreToolMatcher(harnessName)
	if matcher == "" {
		return nil, fmt.Errorf("unsupported agent hook harness %q", harnessName)
	}
	return []agentHookSpec{
		{
			jsonEvent: "SessionStart",
			cliEvent:  "session-start",
			matcher:   SessionStartMatcher,
		},
		{
			jsonEvent: "PreToolUse",
			cliEvent:  "pre-tool",
			matcher:   matcher,
		},
	}, nil
}

// MergeAgentHooksJSON updates SessionStart and PreToolUse hook entries for harnessName
// while preserving unrelated top-level keys, events, and custom hook entries.
func MergeAgentHooksJSON(existing []byte, harnessName, execPath string) ([]byte, bool, error) {
	if harnessName == "antigravity" {
		return mergeAntigravityHooksJSON(existing, execPath)
	}
	specs, err := expectedAgentHookSpecs(harnessName)
	if err != nil {
		return nil, false, err
	}

	root, err := decodeJSONObject(existing)
	if err != nil {
		return nil, false, err
	}

	hooksObj, err := extractHooksObject(root)
	if err != nil {
		return nil, false, err
	}
	if structErrs := validateStandardHooksEntries(hooksObj); len(structErrs) > 0 {
		return nil, false, fmt.Errorf("refusing to overwrite malformed hook config: %s", strings.Join(structErrs, "; "))
	}

	if len(bytes.TrimSpace(existing)) > 0 && agentHooksConverged(hooksObj, harnessName, execPath, specs) {
		return existing, false, nil
	}

	for eventName, rawList := range hooksObj {
		entries, ok := rawList.([]any)
		if !ok {
			return nil, false, fmt.Errorf("hooks.%s must be a JSON array", eventName)
		}
		hooksObj[eventName] = stripManagedAgentHooks(entries, harnessName)
	}

	for _, spec := range specs {
		var existingEntries []any
		if raw, exists := hooksObj[spec.jsonEvent]; exists {
			existingEntries, _ = raw.([]any)
		}
		entry := map[string]any{
			"matcher": spec.matcher,
			"hooks": []any{
				map[string]any{
					"type":    "command",
					"command": BuildAgentHookCommand(execPath, harnessName, spec.cliEvent),
					"timeout": AgentHookTimeoutSeconds,
				},
			},
		}
		hooksObj[spec.jsonEvent] = append(existingEntries, entry)
	}

	root["hooks"] = hooksObj
	out, err := encodeJSONObject(root)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// CheckAgentHooksJSON verifies that existing contains valid JSON and intact
// SessionStart and PreToolUse agentctl hook entries for harnessName.
func CheckAgentHooksJSON(existing []byte, harnessName string) []string {
	if harnessName == "antigravity" {
		return checkAntigravityHooksJSON(existing)
	}
	specs, err := expectedAgentHookSpecs(harnessName)
	if err != nil {
		return []string{err.Error()}
	}
	if len(bytes.TrimSpace(existing)) == 0 {
		return []string{"hook configuration file is empty"}
	}

	root, err := decodeJSONObject(existing)
	if err != nil {
		return []string{err.Error()}
	}
	hooksObj, err := extractHooksObject(root)
	if err != nil {
		return []string{err.Error()}
	}

	problems := validateStandardHooksEntries(hooksObj)
	for _, spec := range specs {
		raw, exists := hooksObj[spec.jsonEvent]
		if !exists {
			problems = append(problems, fmt.Sprintf("missing hooks.%s entry for %s", spec.jsonEvent, harnessName))
			continue
		}
		entries, ok := raw.([]any)
		if !ok {
			continue
		}

		matchedCount := 0
		managedCount := 0
		for _, item := range entries {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			matcher, _ := block["matcher"].(string)
			innerHooks, ok := block["hooks"].([]any)
			if !ok {
				continue
			}
			m, mg := countManagedHandlers(innerHooks, harnessName, spec.cliEvent, matcher, spec.matcher)
			matchedCount += m
			managedCount += mg
		}

		if matchedCount == 0 {
			problems = append(problems, fmt.Sprintf("missing or outdated agentctl hooks.%s entry (want matcher %q)", spec.jsonEvent, spec.matcher))
		} else if managedCount > 1 {
			problems = append(problems, fmt.Sprintf("duplicate agentctl entries in hooks.%s (%d found)", spec.jsonEvent, managedCount))
		}
	}
	return problems
}

func decodeJSONObject(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return make(map[string]any), nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid JSON: unexpected trailing data")
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("top-level JSON value must be an object")
	}
	return obj, nil
}

func extractHooksObject(root map[string]any) (map[string]any, error) {
	rawHooks, exists := root["hooks"]
	if !exists || rawHooks == nil {
		return make(map[string]any), nil
	}
	obj, ok := rawHooks.(map[string]any)
	if !ok {
		return nil, errors.New(`top-level "hooks" must be a JSON object`)
	}
	return obj, nil
}

func agentHooksConverged(hooksObj map[string]any, harnessName, execPath string, specs []agentHookSpec) bool {
	specByEvent := make(map[string]agentHookSpec, len(specs))
	exactMatchCount := make(map[string]int, len(specs))
	for _, spec := range specs {
		specByEvent[spec.jsonEvent] = spec
	}

	for eventName, rawList := range hooksObj {
		entries, ok := rawList.([]any)
		if !ok {
			return false
		}
		spec, managedEvent := specByEvent[eventName]
		wantCmd := ""
		if managedEvent {
			wantCmd = BuildAgentHookCommand(execPath, harnessName, spec.cliEvent)
		}
		for _, item := range entries {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			matcher, _ := block["matcher"].(string)
			innerHooks, ok := block["hooks"].([]any)
			if !ok {
				continue
			}
			for _, h := range innerHooks {
				hm, ok := h.(map[string]any)
				if !ok {
					continue
				}
				cmd, _ := hm["command"].(string)
				if !isManagedAgentHookCommand(cmd, harnessName) {
					continue
				}
				if !managedEvent {
					return false
				}
				typ, _ := hm["type"].(string)
				timeout, hasTimeout := jsonNumberValue(hm["timeout"])
				if typ != "command" || matcher != spec.matcher || cmd != wantCmd || !hasTimeout || timeout != AgentHookTimeoutSeconds {
					return false
				}
				exactMatchCount[eventName]++
			}
		}
	}

	for _, spec := range specs {
		if exactMatchCount[spec.jsonEvent] != 1 {
			return false
		}
	}
	return true
}

func stripManagedAgentHooks(entries []any, harnessName string) []any {
	out := make([]any, 0, len(entries))
	for _, item := range entries {
		block, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		innerHooks, ok := block["hooks"].([]any)
		if !ok {
			out = append(out, item)
			continue
		}
		var keptHooks []any
		removedAny := false
		for _, h := range innerHooks {
			hm, ok := h.(map[string]any)
			if ok {
				if cmd, _ := hm["command"].(string); isManagedAgentHookCommand(cmd, harnessName) {
					removedAny = true
					continue
				}
			}
			keptHooks = append(keptHooks, h)
		}
		if removedAny && len(keptHooks) == 0 {
			continue
		}
		if removedAny {
			cloned := make(map[string]any, len(block))
			for k, v := range block {
				cloned[k] = v
			}
			cloned["hooks"] = keptHooks
			out = append(out, cloned)
			continue
		}
		out = append(out, item)
	}
	return out
}

func isManagedAgentHookCommand(cmd, harnessName string) bool {
	return strings.Contains(cmd, "command -v agentctl") &&
		strings.Contains(cmd, "hook agent "+harnessName+" ")
}

func jsonNumberValue(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}

func mergeAntigravityHooksJSON(existing []byte, execPath string) ([]byte, bool, error) {
	root, err := decodeJSONObject(existing)
	if err != nil {
		return nil, false, err
	}
	if structErrs := validateAntigravityHooksEntries(root); len(structErrs) > 0 {
		return nil, false, fmt.Errorf("refusing to overwrite malformed hook config: %s", strings.Join(structErrs, "; "))
	}
	if len(bytes.TrimSpace(existing)) > 0 && antigravityHooksConverged(root, execPath) {
		return existing, false, nil
	}
	root[AntigravityHookKey] = wantAntigravityHookEntry(execPath)
	out, err := encodeJSONObject(root)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func wantAntigravityHookEntry(execPath string) map[string]any {
	return map[string]any{
		"SessionStart": []any{
			map[string]any{
				"type":    "command",
				"command": BuildAgentHookCommand(execPath, "antigravity", "session-start"),
				"timeout": AgentHookTimeoutSeconds,
			},
		},
		"PreToolUse": []any{
			map[string]any{
				"matcher": AntigravityPreToolMatcher,
				"hooks": []any{
					map[string]any{
						"type":    "command",
						"command": BuildAgentHookCommand(execPath, "antigravity", "pre-tool"),
						"timeout": AgentHookTimeoutSeconds,
					},
				},
			},
		},
	}
}

func antigravityHooksConverged(root map[string]any, execPath string) bool {
	rawEntry, ok := root[AntigravityHookKey]
	if !ok {
		return false
	}
	entry, ok := rawEntry.(map[string]any)
	if !ok || len(entry) != 2 {
		return false
	}
	ssList, ok := entry["SessionStart"].([]any)
	if !ok || len(ssList) != 1 {
		return false
	}
	ssHandler, ok := ssList[0].(map[string]any)
	wantSS := BuildAgentHookCommand(execPath, "antigravity", "session-start")
	if !ok || !isExactCommandHandler(ssHandler, wantSS) {
		return false
	}
	preList, ok := entry["PreToolUse"].([]any)
	if !ok || len(preList) != 1 {
		return false
	}
	preBlock, ok := preList[0].(map[string]any)
	if !ok || len(preBlock) != 2 {
		return false
	}
	matcher, _ := preBlock["matcher"].(string)
	if matcher != AntigravityPreToolMatcher {
		return false
	}
	preHooks, ok := preBlock["hooks"].([]any)
	if !ok || len(preHooks) != 1 {
		return false
	}
	preHandler, ok := preHooks[0].(map[string]any)
	wantPre := BuildAgentHookCommand(execPath, "antigravity", "pre-tool")
	return ok && isExactCommandHandler(preHandler, wantPre)
}

func isExactCommandHandler(hm map[string]any, wantCmd string) bool {
	if len(hm) != 3 {
		return false
	}
	typ, _ := hm["type"].(string)
	cmd, _ := hm["command"].(string)
	timeout, hasTimeout := jsonNumberValue(hm["timeout"])
	return typ == "command" && cmd == wantCmd && hasTimeout && timeout == AgentHookTimeoutSeconds
}

func checkAntigravityHooksJSON(existing []byte) []string {
	if len(bytes.TrimSpace(existing)) == 0 {
		return []string{"hook configuration file is empty"}
	}
	root, err := decodeJSONObject(existing)
	if err != nil {
		return []string{err.Error()}
	}
	rawEntry, exists := root[AntigravityHookKey]
	if !exists {
		return []string{fmt.Sprintf("missing top-level %q hook entry for antigravity", AntigravityHookKey)}
	}
	entry, ok := rawEntry.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("top-level %q entry must be a JSON object", AntigravityHookKey)}
	}

	problems := validateAntigravityHooksEntries(root)
	if enabled, ok := entry["enabled"].(bool); ok && !enabled {
		problems = append(problems, "antigravity agentctl hook is disabled (enabled=false)")
	}

	if rawSS, exists := entry["SessionStart"]; !exists {
		problems = append(problems, fmt.Sprintf("missing %s.SessionStart entry for antigravity", AntigravityHookKey))
	} else if ssEntries, ok := rawSS.([]any); ok {
		matchedCount, managedCount := countManagedHandlers(ssEntries, "antigravity", "session-start", "", "")
		if matchedCount == 0 {
			problems = append(problems, fmt.Sprintf("missing or outdated agentctl %s.SessionStart entry", AntigravityHookKey))
		} else if managedCount > 1 {
			problems = append(problems, fmt.Sprintf("duplicate agentctl entries in %s.SessionStart (%d found)", AntigravityHookKey, managedCount))
		}
	}

	if rawPre, exists := entry["PreToolUse"]; !exists {
		problems = append(problems, fmt.Sprintf("missing %s.PreToolUse entry for antigravity", AntigravityHookKey))
	} else if preEntries, ok := rawPre.([]any); ok {
		matchedCount := 0
		managedCount := 0
		for _, item := range preEntries {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			matcher, _ := block["matcher"].(string)
			innerHooks, ok := block["hooks"].([]any)
			if !ok {
				continue
			}
			m, mg := countManagedHandlers(innerHooks, "antigravity", "pre-tool", matcher, AntigravityPreToolMatcher)
			matchedCount += m
			managedCount += mg
		}
		if matchedCount == 0 {
			problems = append(problems, fmt.Sprintf("missing or outdated agentctl %s.PreToolUse entry (want matcher %q)", AntigravityHookKey, AntigravityPreToolMatcher))
		} else if managedCount > 1 {
			problems = append(problems, fmt.Sprintf("duplicate agentctl entries in %s.PreToolUse (%d found)", AntigravityHookKey, managedCount))
		}
	}

	return problems
}

func validateStandardHooksEntries(hooksObj map[string]any) []string {
	var errs []string
	for _, eventName := range slices.Sorted(maps.Keys(hooksObj)) {
		rawList := hooksObj[eventName]
		basePath := "hooks." + eventName
		entries, ok := rawList.([]any)
		if !ok {
			errs = append(errs, basePath+" must be a JSON array")
			continue
		}
		for i, item := range entries {
			errs = append(errs, validateHookMatcherBlock(fmt.Sprintf("%s[%d]", basePath, i), item)...)
		}
	}
	return errs
}

func validateAntigravityHooksEntries(root map[string]any) []string {
	rawEntry, exists := root[AntigravityHookKey]
	if !exists {
		return nil
	}
	entry, ok := rawEntry.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s must be a JSON object", AntigravityHookKey)}
	}
	var errs []string
	if rawEnabled, hasEnabled := entry["enabled"]; hasEnabled {
		if _, ok := rawEnabled.(bool); !ok {
			errs = append(errs, fmt.Sprintf("%s.enabled must be a boolean", AntigravityHookKey))
		}
	}
	if rawSS, hasSS := entry["SessionStart"]; hasSS {
		ssPath := AntigravityHookKey + ".SessionStart"
		if ssEntries, ok := rawSS.([]any); !ok {
			errs = append(errs, ssPath+" must be a JSON array")
		} else {
			for i, item := range ssEntries {
				errs = append(errs, validateHookHandler(fmt.Sprintf("%s[%d]", ssPath, i), item)...)
			}
		}
	}
	if rawPre, hasPre := entry["PreToolUse"]; hasPre {
		prePath := AntigravityHookKey + ".PreToolUse"
		if preEntries, ok := rawPre.([]any); !ok {
			errs = append(errs, prePath+" must be a JSON array")
		} else {
			for i, item := range preEntries {
				errs = append(errs, validateHookMatcherBlock(fmt.Sprintf("%s[%d]", prePath, i), item)...)
			}
		}
	}
	return errs
}

func validateHookMatcherBlock(path string, item any) []string {
	block, ok := item.(map[string]any)
	if !ok {
		return []string{path + " must be a JSON object"}
	}
	var errs []string
	if rawMatcher, hasMatcher := block["matcher"]; hasMatcher {
		if _, ok := rawMatcher.(string); !ok {
			errs = append(errs, path+".matcher must be a string")
		}
	}
	rawHooks, hasHooks := block["hooks"]
	if !hasHooks {
		return append(errs, path+".hooks is missing")
	}
	innerHooks, ok := rawHooks.([]any)
	if !ok {
		return append(errs, path+".hooks must be a JSON array")
	}
	for j, h := range innerHooks {
		errs = append(errs, validateHookHandler(fmt.Sprintf("%s.hooks[%d]", path, j), h)...)
	}
	return errs
}

func validateHookHandler(path string, item any) []string {
	hm, ok := item.(map[string]any)
	if !ok {
		return []string{path + " must be a JSON object"}
	}
	var errs []string
	typ, ok := hm["type"].(string)
	if !ok || strings.TrimSpace(typ) == "" {
		errs = append(errs, path+".type must be a non-empty string")
	} else if typ == "command" {
		cmd, ok := hm["command"].(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			errs = append(errs, path+".command must be a non-empty string")
		}
	}
	if rawTimeout, hasTimeout := hm["timeout"]; hasTimeout {
		timeout, ok := jsonPositiveInt(rawTimeout)
		if !ok || timeout <= 0 {
			errs = append(errs, path+".timeout must be a positive integer")
		}
	}
	return errs
}

func jsonPositiveInt(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), i > 0
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 || f != math.Trunc(f) || f > float64(math.MaxInt) {
			return 0, false
		}
		return int(f), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n != math.Trunc(n) || n > float64(math.MaxInt) {
			return 0, false
		}
		return int(n), true
	case int:
		return n, n > 0
	case int64:
		return int(n), n > 0
	default:
		return 0, false
	}
}

func countManagedHandlers(entries []any, harnessName, cliEvent, actualMatcher, wantMatcher string) (matchedCount, managedCount int) {
	wantFragment := fmt.Sprintf("hook agent %s %s", harnessName, cliEvent)
	matcherOK := wantMatcher == "" || actualMatcher == wantMatcher
	for _, item := range entries {
		hm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := hm["command"].(string)
		if !isManagedAgentHookCommand(cmd, harnessName) {
			continue
		}
		managedCount++
		typ, _ := hm["type"].(string)
		timeout, hasTimeout := jsonNumberValue(hm["timeout"])
		if typ == "command" && matcherOK && strings.Contains(cmd, wantFragment) && hasTimeout && timeout > 0 {
			matchedCount++
		}
	}
	return matchedCount, managedCount
}

func encodeJSONObject(root map[string]any) ([]byte, error) {
	return encodeJSON(root, "  ")
}

func encodeJSON(root map[string]any, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return buf.Bytes(), nil
}
