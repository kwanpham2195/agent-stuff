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

func TestAntigravityHooksJSONMergeBackupDoctorAndAbsentDir(t *testing.T) {
	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	cfg.Hooks.GitHooks = false
	cfg.Hooks.AgentHooks = []string{"antigravity"}

	agHooksPath := filepath.Join(cfg.Harnesses.Paths.Antigravity, "hooks.json")
	if err := os.MkdirAll(filepath.Dir(agHooksPath), 0o755); err != nil {
		t.Fatalf("mkdir antigravity config dir: %v", err)
	}

	initialAgy := `{
  "custom-lint": {
    "PostToolUse": [
      {
        "matcher": "write_to_file",
        "hooks": [{"type": "command", "command": "./lint.sh", "timeout": 10}]
      }
    ]
  }
}
`
	if err := os.WriteFile(agHooksPath, []byte(initialAgy), 0o600); err != nil {
		t.Fatalf("seed antigravity hooks.json: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/opt/bin/agentctl"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan #1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute #1: %v", err)
	}

	bakBytes, err := os.ReadFile(agHooksPath + ".agentctl.bak")
	if err != nil {
		t.Fatalf("read antigravity backup: %v", err)
	}
	if string(bakBytes) != initialAgy {
		t.Errorf("antigravity backup mismatch:\ngot:  %q\nwant: %q", string(bakBytes), initialAgy)
	}

	gotBytes, err := os.ReadFile(agHooksPath)
	if err != nil {
		t.Fatalf("read merged antigravity hooks.json: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(gotBytes, &root); err != nil {
		t.Fatalf("parse merged hooks.json: %v", err)
	}
	if _, ok := root["custom-lint"]; !ok {
		t.Errorf("lost custom-lint top-level key in %s", gotBytes)
	}
	agentctlEntry, ok := root[harness.AntigravityHookKey].(map[string]any)
	if !ok {
		t.Fatalf("missing top-level %q entry in %s", harness.AntigravityHookKey, gotBytes)
	}
	if ss, ok := agentctlEntry["SessionStart"].([]any); !ok || len(ss) != 1 {
		t.Fatalf("SessionStart = %#v, want flat 1-element array", agentctlEntry["SessionStart"])
	}
	if pre, ok := agentctlEntry["PreToolUse"].([]any); !ok || len(pre) != 1 {
		t.Fatalf("PreToolUse = %#v, want grouped 1-element array", agentctlEntry["PreToolUse"])
	}

	rep, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor post-apply: %v", err)
	}
	if !rep.Healthy {
		t.Fatalf("post-apply doctor unhealthy: %+v", rep.Checks)
	}

	// Second apply stays Keep / idempotent.
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan #2: %v", err)
	}
	for _, a := range plan2.Actions {
		if a.Path == agHooksPath && a.Kind != reconcile.ActionKeep {
			t.Errorf("second plan non-keep on %s: %+v", a.Path, a)
		}
	}

	// CheckAgentHooksJSON must reject empty matcher "" and disabled=false, and MergeAgentHooksJSON must heal both.
	badMatcherJSON := `{
  "agentctl": {
    "SessionStart": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent antigravity session-start", "timeout": 5}],
    "PreToolUse": [{"matcher": "", "hooks": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent antigravity pre-tool", "timeout": 5}]}]
  }
}`
	if probs := harness.CheckAgentHooksJSON([]byte(badMatcherJSON), "antigravity"); len(probs) == 0 {
		t.Error("expected CheckAgentHooksJSON to reject empty PreToolUse matcher")
	}
	healed, changed, err := harness.MergeAgentHooksJSON([]byte(badMatcherJSON), "antigravity", "/opt/bin/agentctl")
	if err != nil || !changed {
		t.Fatalf("MergeAgentHooksJSON heal bad matcher err=%v changed=%v", err, changed)
	}
	if probs := harness.CheckAgentHooksJSON(healed, "antigravity"); len(probs) != 0 {
		t.Errorf("healed JSON still has problems: %v", probs)
	}

	disabledJSON := `{
  "custom-lint": {"Stop": []},
  "agentctl": {
    "enabled": false,
    "SessionStart": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent antigravity session-start", "timeout": 5}],
    "PreToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "b=$(command -v agentctl || true); exec \"$b\" hook agent antigravity pre-tool", "timeout": 5}]}]
  }
}`
	if probs := harness.CheckAgentHooksJSON([]byte(disabledJSON), "antigravity"); len(probs) == 0 {
		t.Error("expected CheckAgentHooksJSON to report enabled=false")
	}
	healedDisabled, changed, err := harness.MergeAgentHooksJSON([]byte(disabledJSON), "antigravity", "/opt/bin/agentctl")
	if err != nil || !changed {
		t.Fatalf("MergeAgentHooksJSON heal disabled err=%v changed=%v", err, changed)
	}
	if !strings.Contains(string(healedDisabled), "custom-lint") {
		t.Errorf("healing dropped custom-lint:\n%s", healedDisabled)
	}
	if probs := harness.CheckAgentHooksJSON(healedDisabled, "antigravity"); len(probs) != 0 {
		t.Errorf("healed disabled JSON still has problems: %v", probs)
	}

	// Corrupt hooks.json triggers Conflict and fails doctor.
	if err := os.WriteFile(agHooksPath, []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write corrupt hooks.json: %v", err)
	}
	repCorrupt, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor corrupt: %v", err)
	}
	if hooksDoctorCheck(t, repCorrupt).Status != reconcile.StatusFail {
		t.Fatalf("corrupt antigravity hooks status = %s, want fail", hooksDoctorCheck(t, repCorrupt).Status)
	}
	planCorrupt, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan corrupt: %v", err)
	}
	if planCorrupt.Summary.Conflict == 0 {
		t.Fatalf("expected Conflict on corrupt hooks.json, got %+v", planCorrupt.Summary)
	}

	// Absent ~/.gemini/config directory skips planning and passes doctor cleanly.
	cfgAbsent := cfg
	cfgAbsent.Harnesses.Paths.Antigravity = filepath.Join(t.TempDir(), "missing-gemini-config")
	planAbsent, err := reconcile.BuildPlan(t.Context(), cfgAbsent, opts)
	if err != nil {
		t.Fatalf("BuildPlan absent dir: %v", err)
	}
	for _, a := range planAbsent.Actions {
		if strings.HasSuffix(a.Path, "hooks.json") {
			t.Errorf("unexpected hooks.json action for absent dir: %+v", a)
		}
	}
	repAbsent, err := reconcile.RunDoctor(t.Context(), cfgAbsent, opts)
	if err != nil {
		t.Fatalf("RunDoctor absent dir: %v", err)
	}
	if hooksCheck := hooksDoctorCheck(t, repAbsent); hooksCheck.Status != reconcile.StatusOK {
		t.Errorf("absent antigravity dir hooks status = %s, want ok (%+v)", hooksCheck.Status, hooksCheck.Findings)
	}
}

func TestAgentHooksJSONPathDiagnosticsAndSafeRefusal(t *testing.T) {
	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	cfg.Hooks.GitHooks = false
	cfg.Hooks.AgentHooks = []string{"claude", "antigravity"}

	claudeSettingsPath := filepath.Join(cfg.Harnesses.Paths.Claude, "settings.json")
	agHooksPath := filepath.Join(cfg.Harnesses.Paths.Antigravity, "hooks.json")
	for _, dir := range []string{filepath.Dir(claudeSettingsPath), filepath.Dir(agHooksPath)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	// Claude settings with structurally invalid hook timeout (string instead of positive int).
	malformedClaude := `{
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "echo ok", "timeout": "five"}]}
    ]
  }
}
`
	if err := os.WriteFile(claudeSettingsPath, []byte(malformedClaude), 0o600); err != nil {
		t.Fatalf("write malformed claude settings: %v", err)
	}

	// Antigravity hooks with structurally invalid SessionStart handler (missing command).
	malformedAgy := `{
  "agentctl": {
    "SessionStart": [{"type": "command", "timeout": 5}],
    "PreToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "echo hi", "timeout": 0}]}]
  }
}
`
	if err := os.WriteFile(agHooksPath, []byte(malformedAgy), 0o600); err != nil {
		t.Fatalf("write malformed antigravity hooks: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/opt/bin/agentctl"}

	// Doctor must report exact JSON paths for both files.
	rep, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor: %v", err)
	}
	hooksCheck := hooksDoctorCheck(t, rep)
	if hooksCheck.Status != reconcile.StatusFail {
		t.Fatalf("hooks doctor status = %s, want fail", hooksCheck.Status)
	}
	var allMsgs []string
	for _, f := range hooksCheck.Findings {
		allMsgs = append(allMsgs, f.Message)
	}
	joined := strings.Join(allMsgs, "\n")
	for _, wantPath := range []string{
		"hooks.PreToolUse[0].hooks[0].timeout",
		"agentctl.SessionStart[0].command",
		"agentctl.PreToolUse[0].hooks[0].timeout",
	} {
		if !strings.Contains(joined, wantPath) {
			t.Errorf("doctor findings missing JSON path %q:\n%s", wantPath, joined)
		}
	}

	// BuildPlan + Execute must refuse to overwrite either malformed file (Conflict + bytes intact).
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	conflicts := map[string]bool{}
	for _, a := range plan.Actions {
		if a.Kind == reconcile.ActionConflict {
			conflicts[a.Path] = true
		}
	}
	if !conflicts[claudeSettingsPath] || !conflicts[agHooksPath] {
		t.Fatalf("expected ActionConflict on both malformed hook configs, got %+v", plan.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	gotClaude, _ := os.ReadFile(claudeSettingsPath)
	if string(gotClaude) != malformedClaude {
		t.Errorf("malformed claude settings was overwritten:\n%s", gotClaude)
	}
	gotAgy, _ := os.ReadFile(agHooksPath)
	if string(gotAgy) != malformedAgy {
		t.Errorf("malformed antigravity hooks was overwritten:\n%s", gotAgy)
	}
}

// An entry installed with an old shell-only matcher shows as drift, and apply
// rewrites it to cover the review routes without touching user hooks.
func TestPreToolMatcherUpgrade(t *testing.T) {
	cases := []struct {
		harness, file, oldMatcher, user string
	}{
		{"claude", "settings.json", "Bash", `{"hooks":{"PreToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"echo keep-write"}]}]}}`},
		{"codex", "hooks.json", "Bash|shell|exec_command|local_shell", `{"hooks":{"PreToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"echo keep-write"}]}]}}`},
		{"antigravity", "hooks.json", "run_command", `{"mine":{"PreToolUse":[{"matcher":"write_file","hooks":[{"type":"command","command":"echo keep-write"}]}]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.harness, func(t *testing.T) {
			cfg, _, _ := seedGlobalAndWorkspace(t, false)
			cfg.Hooks.GitHooks = false
			cfg.Hooks.AgentHooks = []string{tc.harness}
			dir := map[string]string{
				"claude":      cfg.Harnesses.Paths.Claude,
				"codex":       cfg.Harnesses.Paths.Codex,
				"antigravity": cfg.Harnesses.Paths.Antigravity,
			}[tc.harness]
			path := filepath.Join(dir, tc.file)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.user), 0o600); err != nil {
				t.Fatal(err)
			}
			opts := reconcile.Options{ExecPath: "/opt/bin/agentctl"}
			apply := func() {
				t.Helper()
				plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
				if err != nil {
					t.Fatalf("BuildPlan: %v", err)
				}
				if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
					t.Fatalf("Execute: %v", err)
				}
			}
			apply()

			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := `"matcher": "` + harness.PreToolMatcher(tc.harness) + `"`
			if !strings.Contains(string(data), want) {
				t.Fatalf("installed hooks lack %s:\n%s", want, data)
			}
			oldEntry := `"matcher": "` + tc.oldMatcher + `"`
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), want, oldEntry, 1)), 0o600); err != nil {
				t.Fatal(err)
			}

			rep, err := reconcile.RunDoctor(t.Context(), cfg, opts)
			if err != nil {
				t.Fatalf("RunDoctor: %v", err)
			}
			if c := hooksDoctorCheck(t, rep); c.Status != reconcile.StatusFail {
				t.Fatalf("old matcher hooks status = %s, want fail (%+v)", c.Status, c.Findings)
			}

			apply()
			data, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)
			if strings.Count(got, "hook agent "+tc.harness+" pre-tool") != 1 || !strings.Contains(got, want) || strings.Contains(got, oldEntry) {
				t.Fatalf("apply did not rewrite the old matcher to one managed entry:\n%s", got)
			}
			if !strings.Contains(got, "echo keep-write") {
				t.Fatalf("apply dropped the user hook:\n%s", got)
			}
			rep, err = reconcile.RunDoctor(t.Context(), cfg, opts)
			if err != nil {
				t.Fatalf("RunDoctor after apply: %v", err)
			}
			if c := hooksDoctorCheck(t, rep); c.Status != reconcile.StatusOK {
				t.Fatalf("hooks status after apply = %s (%+v)", c.Status, c.Findings)
			}
		})
	}
}
