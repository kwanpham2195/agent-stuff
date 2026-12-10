package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
)

const (
	// AgentHookTimeoutSeconds bounds SessionStart and PreToolUse hook execution.
	AgentHookTimeoutSeconds = 5

	// SessionStartMatcher triggers SessionStart across startup, resume, clear, compact, and fork.
	SessionStartMatcher = "startup|resume|clear|compact|fork"
	// ClaudePreToolMatcher restricts Claude PreToolUse to shell tool calls.
	ClaudePreToolMatcher = "Bash"
	// CodexPreToolMatcher restricts Codex PreToolUse to shell-execution tools.
	CodexPreToolMatcher = "Bash|shell|exec_command|local_shell"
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
	default:
		return ""
	}
}

// BuildAgentHookCommand returns a POSIX shell command string that prefers PATH agentctl
// with an executable fallback path and fails open (exit 0) if the binary is absent.
func BuildAgentHookCommand(execPath, harnessName, cliEvent string) string {
	args := fmt.Sprintf("hook agent %s %s", harnessName, cliEvent)
	if execPath == "" {
		return fmt.Sprintf("b=$(command -v agentctl 2>/dev/null || true); [ -n \"$b\" ] || exit 0; exec \"$b\" %s", args)
	}
	return fmt.Sprintf(
		"b=$(command -v agentctl 2>/dev/null || true); [ -n \"$b\" ] || b=%s; [ -x \"$b\" ] || exit 0; exec \"$b\" %s",
		shellSingleQuote(execPath),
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

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return nil, false, fmt.Errorf("encode JSON: %w", err)
	}
	return buf.Bytes(), true, nil
}

// CheckAgentHooksJSON verifies that existing contains valid JSON and intact
// SessionStart and PreToolUse agentctl hook entries for harnessName.
func CheckAgentHooksJSON(existing []byte, harnessName string) []string {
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

	var problems []string
	for _, spec := range specs {
		raw, exists := hooksObj[spec.jsonEvent]
		if !exists {
			problems = append(problems, fmt.Sprintf("missing hooks.%s entry for %s", spec.jsonEvent, harnessName))
			continue
		}
		entries, ok := raw.([]any)
		if !ok {
			problems = append(problems, fmt.Sprintf("hooks.%s must be a JSON array", spec.jsonEvent))
			continue
		}

		matchedCount := 0
		managedCount := 0
		wantFragment := fmt.Sprintf("hook agent %s %s", harnessName, spec.cliEvent)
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
				managedCount++
				typ, _ := hm["type"].(string)
				timeout, hasTimeout := jsonNumberValue(hm["timeout"])
				if typ == "command" && matcher == spec.matcher && strings.Contains(cmd, wantFragment) && hasTimeout && timeout > 0 {
					matchedCount++
				}
			}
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
