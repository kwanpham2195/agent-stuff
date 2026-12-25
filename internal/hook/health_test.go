package hook_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

func TestSessionStartNamesMissingMainFiles(t *testing.T) {
	t.Parallel()
	agentHome := t.TempDir()
	long := filepath.Join(agentHome, strings.Repeat("w", 200))
	run := func(harnessName string, matched bool) string {
		var out bytes.Buffer
		hook.DispatchAgent(t.Context(), hook.AgentOptions{
			Harness: harnessName,
			Event:   "session-start",
			Config:  config.Config{HomeDir: t.TempDir(), AgentHome: agentHome},
			Stdin:   strings.NewReader(`{"cwd":".","source":"resume"}`),
			Stdout:  &out,
			ResolveWorkspace: func(context.Context, config.Config, string) (hook.ResolvedWorkspace, error) {
				if !matched {
					return hook.ResolvedWorkspace{}, hook.ErrNoWorkspaceMatch
				}
				return hook.ResolvedWorkspace{WorkspaceID: "demo", WorkspaceDir: long}, nil
			},
		})
		return out.String()
	}

	const want = "missing: AGENTS.md, skills/references, model-policy.yaml; run agentctl doctor"
	for _, harnessName := range []string{"claude", "codex", "antigravity"} {
		for _, matched := range []bool{false, true} {
			if got := run(harnessName, matched); !strings.Contains(got, want) || len(got) >= 500 {
				t.Errorf("%s matched=%t: %d bytes %q", harnessName, matched, len(got), got)
			}
		}
	}

	seedMainFiles(t, agentHome)
	if got := run("claude", false); got != "" {
		t.Errorf("healthy, no workspace: %q", got)
	}
	got := run("claude", true)
	if strings.Contains(got, "missing:") || !strings.Contains(got, "logged decisions that affect the task") {
		t.Errorf("healthy, workspace: %q", got)
	}
}

// seedMainFiles writes the shared files whose absence a session start reports.
func seedMainFiles(t *testing.T, agentHome string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(agentHome, "skills", "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AGENTS.md", "model-policy.yaml"} {
		if err := os.WriteFile(filepath.Join(agentHome, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
