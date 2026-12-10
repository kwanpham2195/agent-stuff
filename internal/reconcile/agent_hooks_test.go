package reconcile_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
)

func hooksDoctorCheck(t *testing.T, rep reconcile.DoctorReport) reconcile.DoctorCheck {
	t.Helper()
	for _, c := range rep.Checks {
		if c.Name == "hooks" {
			return c
		}
	}
	t.Fatalf("doctor report missing hooks check: %+v", rep.Checks)
	return reconcile.DoctorCheck{}
}

func TestAgentHooksJSONMergeBackupAndDoctorCheck5(t *testing.T) {
	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	cfg.Hooks.GitHooks = false
	cfg.Hooks.AgentHooks = []string{"claude", "codex"}

	claudeSettingsPath := filepath.Join(cfg.Harnesses.Paths.Claude, "settings.json")
	codexHooksPath := filepath.Join(cfg.Harnesses.Paths.Codex, "hooks.json")
	for _, dir := range []string{filepath.Dir(claudeSettingsPath), filepath.Dir(codexHooksPath)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	// Seed pre-existing Claude settings with custom top-level keys and custom Stop hook (K3).
	initialClaude := `{
  "theme": "light",
  "permissions": {"allow": ["Read"]},
  "hooks": {
    "Stop": [{"matcher": "", "hooks": [{"type": "command", "command": "echo keep-stop"}]}],
    "PreToolUse": [{"matcher": "Write", "hooks": [{"type": "command", "command": "echo keep-write"}]}]
  }
}
`
	if err := os.WriteFile(claudeSettingsPath, []byte(initialClaude), 0o600); err != nil {
		t.Fatalf("seed claude settings: %v", err)
	}

	// Seed pre-existing Codex hooks with custom user hook (K3).
	initialCodex := `{
  "extraSetting": true,
  "hooks": {
    "PostToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo keep-post"}]}]
  }
}
`
	if err := os.WriteFile(codexHooksPath, []byte(initialCodex), 0o644); err != nil {
		t.Fatalf("seed codex hooks: %v", err)
	}

	// Before apply, doctor Check 5 must fail even when GitHooks == false.
	rep, err := reconcile.RunDoctor(t.Context(), cfg, reconcile.Options{})
	if err != nil {
		t.Fatalf("RunDoctor pre-apply: %v", err)
	}
	if hooksCheck := hooksDoctorCheck(t, rep); hooksCheck.Status != reconcile.StatusFail {
		t.Fatalf("pre-apply hooks status = %s, want fail (%+v)", hooksCheck.Status, hooksCheck.Findings)
	}

	opts := reconcile.Options{ExecPath: "/opt/bin/agentctl"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan #1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute #1: %v", err)
	}

	// One-time .agentctl.bak preserves exact initial contents; permissions retained.
	bakBytes, err := os.ReadFile(claudeSettingsPath + ".agentctl.bak")
	if err != nil {
		t.Fatalf("read claude backup: %v", err)
	}
	if string(bakBytes) != initialClaude {
		t.Errorf("claude backup mismatch:\ngot:  %q\nwant: %q", string(bakBytes), initialClaude)
	}

	// Unrelated keys and custom hooks remain intact alongside agentctl entries.
	gotClaude, err := os.ReadFile(claudeSettingsPath)
	if err != nil {
		t.Fatalf("read merged claude settings: %v", err)
	}
	var claudeObj map[string]any
	if err := json.Unmarshal(gotClaude, &claudeObj); err != nil {
		t.Fatalf("parse merged claude settings: %v", err)
	}
	if claudeObj["theme"] != "light" {
		t.Errorf("lost top-level theme key: %v", claudeObj["theme"])
	}
	if !strings.Contains(string(gotClaude), "echo keep-stop") || !strings.Contains(string(gotClaude), "echo keep-write") {
		t.Errorf("lost user hooks in merged claude settings:\n%s", gotClaude)
	}
	if !strings.Contains(string(gotClaude), "hook agent claude session-start") || !strings.Contains(string(gotClaude), "hook agent claude pre-tool") {
		t.Errorf("missing agentctl hooks in merged claude settings:\n%s", gotClaude)
	}

	// Doctor Check 5 and overall report health pass now.
	rep, err = reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor post-apply: %v", err)
	}
	if !rep.Healthy {
		t.Fatalf("post-apply doctor Healthy=false: %+v", rep.Checks)
	}
	if hooksCheck := hooksDoctorCheck(t, rep); hooksCheck.Status != reconcile.StatusOK {
		t.Fatalf("post-apply hooks status = %s, findings=%+v", hooksCheck.Status, hooksCheck.Findings)
	}

	// Empty harnesses.enabled = [] must disable JSON hook planning and Check 5 cleanly.
	cfgNoHarnesses := cfg
	cfgNoHarnesses.Harnesses.Enabled = []string{}
	cfgNoHarnesses.Harnesses.Paths.Codex = filepath.Join(filepath.Dir(codexHooksPath), "absent-codex")
	planNone, err := reconcile.BuildPlan(t.Context(), cfgNoHarnesses, opts)
	if err != nil {
		t.Fatalf("BuildPlan empty enabled: %v", err)
	}
	for _, a := range planNone.Actions {
		if strings.HasSuffix(a.Path, "settings.json") || strings.HasSuffix(a.Path, "hooks.json") {
			t.Errorf("unexpected JSON hook action when harnesses.enabled=[]: %+v", a)
		}
	}
	repNone, err := reconcile.RunDoctor(t.Context(), cfgNoHarnesses, opts)
	if err != nil {
		t.Fatalf("RunDoctor empty enabled: %v", err)
	}
	if hooksCheck := hooksDoctorCheck(t, repNone); hooksCheck.Status != reconcile.StatusOK {
		t.Errorf("empty enabled hooks status = %s, want ok (%+v)", hooksCheck.Status, hooksCheck.Findings)
	}

	// Verify duplicate/stale managed hook cleanup and non-array hooks.<event> rejection.
	dupJSON := `{
  "hooks": {
    "SessionStart": [
      {"matcher": "startup|resume|clear|compact|fork", "hooks": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent claude session-start", "timeout": 5}]},
      {"matcher": "startup|resume|clear|compact|fork", "hooks": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent claude session-start", "timeout": 5}]}
    ]
  }
}`
	if probs := harness.CheckAgentHooksJSON([]byte(dupJSON), "claude"); len(probs) == 0 {
		t.Errorf("expected duplicate/missing problems from CheckAgentHooksJSON")
	}
	deduped, changed, err := harness.MergeAgentHooksJSON([]byte(dupJSON), "claude", "/opt/bin/agentctl")
	if err != nil || !changed {
		t.Fatalf("MergeAgentHooksJSON duplicate repair err=%v changed=%v", err, changed)
	}
	if probs := harness.CheckAgentHooksJSON(deduped, "claude"); len(probs) != 0 {
		t.Errorf("repaired JSON still has problems: %v", probs)
	}
	if _, _, err := harness.MergeAgentHooksJSON([]byte(`{"hooks":{"PreToolUse":{}}}`), "claude", "/opt/bin/agentctl"); err == nil {
		t.Error("expected error when hooks.PreToolUse is not an array")
	}

	// Second apply is idempotent and does not overwrite .agentctl.bak or mutate JSON files.
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan #2: %v", err)
	}
	for _, a := range plan2.Actions {
		if (a.Path == claudeSettingsPath || a.Path == codexHooksPath) && a.Kind != reconcile.ActionKeep {
			t.Errorf("second plan non-keep action on %s: %+v", a.Path, a)
		}
	}

	// Corrupt Codex hooks.json and verify doctor flags it and BuildPlan refuses with Conflict.
	if err := os.WriteFile(codexHooksPath, []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("corrupt codex hooks: %v", err)
	}
	rep, err = reconcile.RunDoctor(t.Context(), cfg, reconcile.Options{})
	if err != nil {
		t.Fatalf("RunDoctor corrupt: %v", err)
	}
	if hooksCheck := hooksDoctorCheck(t, rep); hooksCheck.Status != reconcile.StatusFail {
		t.Fatalf("corrupt hooks status = %s, want fail", hooksCheck.Status)
	}
	planCorrupt, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan corrupt: %v", err)
	}
	if planCorrupt.Summary.Conflict == 0 {
		t.Fatalf("expected Conflict when overwriting corrupt JSON, got %+v", planCorrupt.Summary)
	}
}
