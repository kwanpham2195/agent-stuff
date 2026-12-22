package hook_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

type reviewEnv struct {
	cfg        config.Config
	wsDir      string
	agentHome  string
	resolveErr error
}

func newReviewEnv(t *testing.T, onFailure string) reviewEnv {
	t.Helper()
	home := t.TempDir()
	agentHome := filepath.Join(home, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	if err := os.MkdirAll(filepath.Join(wsDir, "work", "20261221-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return reviewEnv{
		cfg:       config.Config{HomeDir: home, AgentHome: agentHome, Hooks: config.HooksConfig{PreToolOnFailure: onFailure}},
		wsDir:     wsDir,
		agentHome: agentHome,
	}
}

func (e reviewEnv) run(t *testing.T, payload map[string]any, cfgErr error) (int, string, string) {
	t.Helper()
	return e.runAs(t, "claude", payload, cfgErr)
}

func (e reviewEnv) runAs(t *testing.T, harnessName string, payload map[string]any, cfgErr error) (int, string, string) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
		Harness:   harnessName,
		Event:     "pre-tool",
		Config:    e.cfg,
		ConfigErr: cfgErr,
		Stdin:     bytes.NewReader(raw),
		Stdout:    &out,
		Stderr:    &errBuf,
		ResolveWorkspace: func(context.Context, config.Config, string) (hook.ResolvedWorkspace, error) {
			if e.resolveErr != nil {
				return hook.ResolvedWorkspace{}, e.resolveErr
			}
			return hook.ResolvedWorkspace{WorkspaceID: "demo", WorkspaceDir: e.wsDir}, nil
		},
	})
	return code, out.String(), errBuf.String()
}

func agentCall(prompt string) map[string]any {
	return map[string]any{
		"cwd":        "/tmp",
		"session_id": "sess-1",
		"tool_name":  "Agent",
		"tool_input": map[string]any{"description": "review", "prompt": prompt},
	}
}

func delegateCall(role, task, requestID, session string) map[string]any {
	in := map[string]any{"task": task, "role": role}
	if requestID != "" {
		in["clientRequestId"] = requestID
	}
	return map[string]any{"cwd": "/tmp", "session_id": session, "tool_name": "mcp__t3-code__delegate_task", "tool_input": in}
}

func systemMessage(t *testing.T, stdout string) string {
	t.Helper()
	var out struct {
		SystemMessage string `json:"systemMessage"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout is not a systemMessage: %q (%v)", stdout, err)
	}
	return out.SystemMessage
}

func TestReviewHookCeilingAndRetry(t *testing.T) {
	t.Parallel()
	e := newReviewEnv(t, "")
	for _, rev := range []string{"abcdef1", "abcdef1", "abcdef2", "abcdef3"} {
		code, stdout, stderr := e.run(t, agentCall("Check it.\nreview-of: 20261221-x target=design-draft rev="+rev), nil)
		if code != 0 || stdout != "" {
			t.Fatalf("rev %s: exit=%d stdout=%q stderr=%q", rev, code, stdout, stderr)
		}
	}
	code, _, stderr := e.run(t, agentCall("review-of: 20261221-x target=design-draft rev=abcdef4"), nil)
	if code != 2 || !strings.Contains(stderr, "review ceiling reached: 3 of 3 rounds for design-draft") {
		t.Fatalf("fourth revision: exit=%d stderr=%q", code, stderr)
	}
	// Another artifact has its own count.
	if code, _, _ := e.run(t, agentCall("review-of: 20261221-x target=pr-7 rev=abcdef1"), nil); code != 0 {
		t.Fatalf("other target exit=%d", code)
	}
	store := filepath.Join(e.agentHome, "local", "demo", "reviews", "20261221-x.json")
	if _, err := os.Stat(store); err != nil {
		t.Fatalf("work store missing: %v", err)
	}
}

func TestReviewHookIgnoresResearchAndCountsSessionReviews(t *testing.T) {
	t.Parallel()
	e := newReviewEnv(t, "")
	if code, stdout, _ := e.run(t, delegateCall("research", "Read the API docs.", "", "sess-2"), nil); code != 0 || stdout != "" {
		t.Fatalf("research call: exit=%d stdout=%q", code, stdout)
	}
	if code, stdout, _ := e.run(t, agentCall("Summarize the docs."), nil); code != 0 || stdout != "" {
		t.Fatalf("plain Agent call: exit=%d stdout=%q", code, stdout)
	}
	if _, err := os.Stat(filepath.Join(e.agentHome, "local")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("non-review calls wrote a store: %v", err)
	}
	for i, req := range []string{"a", "b", "c", "b"} {
		code, stdout, stderr := e.run(t, delegateCall("review", "Review the diff.", req, "sess-2"), nil)
		if code != 0 {
			t.Fatalf("session review %d: exit=%d stderr=%q", i, code, stderr)
		}
		var out struct {
			SystemMessage      string `json:"systemMessage"`
			HookSpecificOutput struct {
				HookEventName      string `json:"hookEventName"`
				AdditionalContext  string `json:"additionalContext"`
				PermissionDecision string `json:"permissionDecision"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("session review %d stdout %q: %v", i, stdout, err)
		}
		h := out.HookSpecificOutput
		if !strings.Contains(h.AdditionalContext, "no `review-of:") || h.HookEventName != "PreToolUse" || h.PermissionDecision != "" || out.SystemMessage != h.AdditionalContext {
			t.Fatalf("session review %d warning = %+v", i, out)
		}
	}
	code, _, stderr := e.run(t, delegateCall("review", "Review the diff.", "d", "sess-2"), nil)
	if code != 2 || !strings.Contains(stderr, "review-of:") {
		t.Fatalf("fourth session review: exit=%d stderr=%q", code, stderr)
	}
	// A different session starts its own count.
	if code, _, _ := e.run(t, delegateCall("review", "Review the diff.", "e", "sess-3"), nil); code != 0 {
		t.Fatalf("new session exit=%d", code)
	}
}

func TestReviewHookWarnsAndAllows(t *testing.T) {
	t.Parallel()
	e := newReviewEnv(t, "block")

	code, stdout, _ := e.run(t, delegateCall("review", "Review.", "", ""), nil)
	if code != 0 || !strings.Contains(systemMessage(t, stdout), "no session id") {
		t.Fatalf("no session id: exit=%d stdout=%q", code, stdout)
	}

	code, stdout, _ = e.run(t, agentCall("review-of: 20261299-missing target=t rev=abcdef1"), nil)
	if code != 0 || !strings.Contains(systemMessage(t, stdout), `work item "20261299-missing" not found`) {
		t.Fatalf("unknown work id: exit=%d stdout=%q", code, stdout)
	}

	code, stdout, _ = e.run(t, agentCall("review-of: ../../etc target=t rev=abcdef1"), nil)
	if code != 0 || !strings.Contains(systemMessage(t, stdout), "not found") {
		t.Fatalf("unsafe work id: exit=%d stdout=%q", code, stdout)
	}

	store := filepath.Join(e.agentHome, "local", "demo", "reviews", "20261221-x.json")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = e.run(t, agentCall("review-of: 20261221-x target=t rev=abcdef1"), nil)
	if code != 0 || !strings.Contains(systemMessage(t, stdout), "review check skipped") {
		t.Fatalf("corrupt store under block: exit=%d stdout=%q", code, stdout)
	}
}

func TestReviewHookConfigError(t *testing.T) {
	t.Parallel()
	e := newReviewEnv(t, "block")
	broken := errors.New("broken toml")

	code, stdout, _ := e.run(t, agentCall("review-of: 20261221-x target=t rev=abcdef1"), broken)
	if code != 0 || !strings.Contains(systemMessage(t, stdout), "review check is off") {
		t.Fatalf("review route with config error: exit=%d stdout=%q", code, stdout)
	}
	bash := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}}
	if code, _, stderr := e.run(t, bash, broken); code != 2 || !strings.Contains(stderr, "(config)") {
		t.Fatalf("shell route with config error under block: exit=%d stderr=%q", code, stderr)
	}

	var out bytes.Buffer
	code = hook.DispatchAgent(t.Context(), hook.AgentOptions{
		Harness: "claude", Event: "session-start", Config: e.cfg, ConfigErr: broken,
		Stdin: strings.NewReader(`{}`), Stdout: &out, Stderr: &bytes.Buffer{},
	})
	if code != 0 || !strings.Contains(systemMessage(t, out.String()), "review check is off") {
		t.Fatalf("session start with config error: exit=%d stdout=%q", code, out.String())
	}
}

func TestReviewHookNonHashRevCannotHideRounds(t *testing.T) {
	t.Parallel()
	e := newReviewEnv(t, "")
	for i := range 3 {
		code, stdout, _ := e.run(t, agentCall("review-of: 20261221-x target=t rev=uncommitted"), nil)
		if code != 0 || !strings.Contains(systemMessage(t, stdout), "not a commit hash") {
			t.Fatalf("launch %d: exit=%d stdout=%q", i+1, code, stdout)
		}
	}
	if code, _, stderr := e.run(t, agentCall("review-of: 20261221-x target=t rev=uncommitted"), nil); code != 2 {
		t.Fatalf("fourth constant-rev launch: exit=%d stderr=%q, want denied", code, stderr)
	}
}
