package reconcile_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
)

func TestDoctorCodexHookTrust(t *testing.T) {
	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	hooksPath := filepath.Join(cfg.Harnesses.Paths.Codex, "hooks.json")
	managed := func(event, trust string, enabled bool) harness.CodexHook {
		return harness.CodexHook{EventName: event, Command: `b=$(command -v agentctl); exec "$b" hook agent codex pre-tool`, SourcePath: hooksPath, TrustStatus: trust, Enabled: enabled}
	}
	other := harness.CodexHook{EventName: "stop", Command: "echo mine", TrustStatus: "untrusted", Enabled: true}
	elsewhere := managed("stop", "untrusted", true)
	elsewhere.SourcePath = filepath.Join(cfg.Harnesses.Paths.Codex, "config.toml")
	cases := []struct {
		name  string
		hooks []harness.CodexHook
		err   error
		want  string // "" means no finding
	}{
		{"trusted, and another tool's untrusted hook", []harness.CodexHook{managed("preToolUse", "trusted", true), other}, nil, ""},
		{"user hook in another file that calls agentctl", []harness.CodexHook{managed("preToolUse", "trusted", true), elsewhere}, nil, ""},
		{"no trust recorded yet", nil, harness.ErrNoCodexTrustState, "has not trusted any hook yet"},
		{"changed since trusted", []harness.CodexHook{managed("preToolUse", "modified", true)}, nil, `preToolUse hook: trust status is "modified"`},
		{"never trusted", []harness.CodexHook{managed("sessionStart", "untrusted", true)}, nil, `trust status is "untrusted"`},
		{"disabled", []harness.CodexHook{managed("preToolUse", "trusted", false)}, nil, "it is disabled"},
		{"not listed", []harness.CodexHook{other}, nil, "lists no agentctl hook"},
		{"query failed", nil, errors.New("boom"), "could not check Codex hook trust: boom"},
		{"codex not installed", nil, harness.ErrCodexNotInstalled, ""},
	}
	cfg.Hooks.GitHooks = false
	cfg.Hooks.AgentHooks = []string{"codex"}
	opts := reconcile.Options{ExecPath: "/opt/bin/agentctl"}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts.ListCodexHooks = func(_ context.Context, home string) ([]harness.CodexHook, error) {
				if home != cfg.Harnesses.Paths.Codex {
					t.Errorf("queried %q", home)
				}
				return tc.hooks, tc.err
			}
			rep, err := reconcile.RunDoctor(t.Context(), cfg, opts)
			if err != nil {
				t.Fatal(err)
			}
			c := hooksDoctorCheck(t, rep)
			if tc.want == "" {
				if c.Status != reconcile.StatusOK {
					t.Fatalf("status = %s (%+v), want ok", c.Status, c.Findings)
				}
				return
			}
			if c.Status != reconcile.StatusWarn || len(c.Findings) != 1 || !strings.Contains(c.Findings[0].Message, tc.want) {
				t.Fatalf("status = %s (%+v), want one warning with %q", c.Status, c.Findings, tc.want)
			}
		})
	}
}
