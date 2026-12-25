package hook_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/review"
)

func codexDelegateCall(tool, task, session string) map[string]any {
	return map[string]any{
		"cwd": "/tmp", "session_id": session, "hook_event_name": "PreToolUse",
		"tool_name": tool, "tool_input": map[string]any{"role": "review", "task": task},
	}
}

func agyCall(name string, args map[string]any, conversation, root string) map[string]any {
	return map[string]any{
		"cwd": "/tmp", "hookEventName": "PreToolUse",
		"conversationId": conversation, "rootConversationId": root,
		"toolCall": map[string]any{"id": "call_1", "name": name, "args": args},
	}
}

func agySubagent(prompt, conversation, root string) map[string]any {
	return agyCall("invoke_subagent", map[string]any{"Prompt": prompt, "Role": "README Reviewer", "TypeName": "research"}, conversation, root)
}

func agyDelegate(server, task, conversation string) map[string]any {
	return agyCall("call_mcp_tool", map[string]any{
		"ServerName": server, "ToolName": "delegate_task",
		"Arguments": map[string]any{"role": "review", "task": task},
	}, conversation, "")
}

func ref(rev string) string {
	return "review-of: 20261221-x target=design.md rev=" + rev + "\nReview the design."
}

func agyDecision(t *testing.T, stdout string) (decision, reason string) {
	t.Helper()
	var out struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout %q is not a decision: %v", stdout, err)
	}
	return out.Decision, out.Reason
}

// Both names Codex gives T3 Code's delegate_task share one ceiling per work item.
func TestReviewHookCodexDelegateCeiling(t *testing.T) {
	env := newReviewEnv(t, "")
	tools := []string{"mcp__t3_code__delegate_task", "mcp__t3_code_direct__delegate_task", "mcp__t3_code__delegate_task"}
	for i, tool := range tools {
		code, out, stderr := env.runAs(t, "codex", codexDelegateCall(tool, ref("abcdef"+string(rune('1'+i))), "codex-sess"), nil)
		if code != 0 || out != "" {
			t.Fatalf("launch %d: code=%d out=%q stderr=%q", i+1, code, out, stderr)
		}
	}
	code, _, stderr := env.runAs(t, "codex", codexDelegateCall("mcp__t3_code__delegate_task", ref("abcdef4"), "codex-sess"), nil)
	if code != 2 || !strings.Contains(stderr, "review ceiling reached: 3 of 3") {
		t.Fatalf("4th launch: code=%d stderr=%q", code, stderr)
	}
}

// Codex's spawn_agent carries its brief encrypted, so the check cannot read it.
func TestReviewHookCodexSpawnAgentNotCovered(t *testing.T) {
	env := newReviewEnv(t, "")
	payload := map[string]any{
		"cwd": "/tmp", "session_id": "codex-sess", "tool_name": "collaborationspawn_agent",
		"tool_input": map[string]any{"task_name": "review", "message": "gAAAAAB-encrypted"},
	}
	for range 5 {
		if code, out, stderr := env.runAs(t, "codex", payload, nil); code != 0 || out != "" || stderr != "" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(env.agentHome, "local")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("spawn_agent wrote a review store: %v", err)
	}
}

func TestReviewHookCodexWarningReachesModel(t *testing.T) {
	env := newReviewEnv(t, "")
	code, out, _ := env.runAs(t, "codex", codexDelegateCall("mcp__t3_code__delegate_task", "Review the design.", "codex-sess"), nil)
	if code != 0 || !strings.Contains(out, `"additionalContext"`) || !strings.Contains(out, "review-of:") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

// Antigravity's own subagents and T3 Code's delegate_task share one ceiling. A
// subagent's calls count against the root conversation, and denial is a JSON
// decision with exit 0.
func TestReviewHookAntigravityCeiling(t *testing.T) {
	env := newReviewEnv(t, "")
	calls := []map[string]any{
		agySubagent(ref("abcdef1"), "conv-1", "conv-1"),
		agySubagent(ref("abcdef2"), "child-1", "conv-1"),
		agyDelegate("t3-code", ref("abcdef3"), "conv-1"),
	}
	for i, c := range calls {
		if code, out, stderr := env.runAs(t, "antigravity", c, nil); code != 0 || out != "" {
			t.Fatalf("launch %d: code=%d out=%q stderr=%q", i+1, code, out, stderr)
		}
	}
	code, out, _ := env.runAs(t, "antigravity", agyDelegate("t3-code-direct", ref("abcdef4"), "conv-1"), nil)
	decision, reason := agyDecision(t, out)
	if code != 0 || decision != "deny" || !strings.Contains(reason, "review ceiling reached: 3 of 3") {
		t.Fatalf("4th launch: code=%d out=%q", code, out)
	}
}

func TestReviewHookAntigravitySessionFromRootConversation(t *testing.T) {
	env := newReviewEnv(t, "")
	for i, conv := range []string{"conv-1", "child-a", "child-b"} {
		root := "conv-1"
		if i == 0 {
			root = ""
		}
		if code, out, _ := env.runAs(t, "antigravity", agySubagent("Review the design.", conv, root), nil); code != 0 || out != "" {
			t.Fatalf("launch %d: code=%d out=%q", i+1, code, out)
		}
	}
	// Role "README Reviewer" is not "review", so a launch without a ref is not a review.
	matches, _ := filepath.Glob(filepath.Join(env.agentHome, "local", "*", "reviews", "*.json"))
	if len(matches) != 0 {
		t.Fatalf("non-review launches were counted: %v", matches)
	}
	review := agyCall("invoke_subagent", map[string]any{"Prompt": "Review the design.", "Role": "Review"}, "child-c", "conv-1")
	for range 3 {
		if code, out, _ := env.runAs(t, "antigravity", review, nil); code != 0 || out != "" {
			t.Fatalf("review launch denied early: code=%d out=%q", code, out)
		}
	}
	code, out, _ := env.runAs(t, "antigravity", agyCall("invoke_subagent", map[string]any{"Prompt": "Review again.", "Role": "review"}, "child-d", "conv-1"), nil)
	if decision, _ := agyDecision(t, out); code != 0 || decision != "deny" {
		t.Fatalf("4th session review: code=%d out=%q", code, out)
	}
}

// agySubagents is one invoke_subagent call in the Subagents array form, one
// entry per prompt.
func agySubagents(role string, prompts ...string) map[string]any {
	var entries []map[string]any
	for _, prompt := range prompts {
		entries = append(entries, map[string]any{"Prompt": prompt, "Role": role, "TypeName": "research"})
	}
	return agyCall("invoke_subagent", map[string]any{"Subagents": entries}, "conv-1", "")
}

// Every entry of a Subagents call counts, and one refused entry refuses the whole
// call without consuming rounds for the others.
func TestReviewHookAntigravitySubagentsArray(t *testing.T) {
	env := newReviewEnv(t, "")
	other := "review-of: 20261221-x target=other rev=abcdef1"
	allow := func(c map[string]any) {
		t.Helper()
		if code, out, stderr := env.runAs(t, "antigravity", c, nil); code != 0 || out != "" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
		}
	}
	deny := func(c map[string]any, want string) {
		t.Helper()
		code, out, _ := env.runAs(t, "antigravity", c, nil)
		if decision, reason := agyDecision(t, out); code != 0 || decision != "deny" || !strings.Contains(reason, want) {
			t.Fatalf("code=%d out=%q, want denial with %q", code, out, want)
		}
	}
	allow(agySubagents("Researcher", ref("abcdef1"), ref("abcdef2"), "Look around."))
	// Entry 1 would open a third round on "other"; entry 3 is past the design ceiling.
	deny(agySubagents("Researcher", other, ref("abcdef3"), ref("abcdef4")), "3 of 3 rounds for design.md")
	store, err := review.Read(filepath.Join(env.agentHome, "local", "demo", "reviews", "20261221-x.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(store.Targets["design.md"].Rounds); got != 2 || store.Targets["other"] != nil {
		t.Fatalf("refused call consumed rounds: design.md=%d other=%v", got, store.Targets["other"])
	}
	// Two entries on one revision share its round as two launches.
	allow(agySubagents("Researcher", ref("abcdef3"), ref("abcdef3")))
	store, err = review.Read(filepath.Join(env.agentHome, "local", "demo", "reviews", "20261221-x.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Targets["design.md"].Rounds; len(got) != 3 || len(got[2].Launches) != 2 {
		t.Fatalf("rounds = %+v, want 3 with two launches in the last", got)
	}
	// Entries without a ref count against the session, and a full work item
	// must not let them consume session rounds.
	sessionReview := agySubagents("review", "Review A.", "Review B.")
	deny(agySubagents("review", "Review A.", ref("abcdef4")), "3 of 3 rounds for design.md")
	allow(sessionReview)
	deny(sessionReview, "3 of 3 rounds for session")
	allow(agySubagents("review", "Review C."))
}

// MCP calls to other servers pass through untouched.
func TestReviewHookAntigravityOtherToolsUnchanged(t *testing.T) {
	env := newReviewEnv(t, "")
	other := agyCall("call_mcp_tool", map[string]any{"ServerName": "deepwiki", "ToolName": "ask_question", "Arguments": map[string]any{"role": "review"}}, "conv-1", "")
	for range 5 {
		if code, out, stderr := env.runAs(t, "antigravity", other, nil); code != 0 || out != "" || stderr != "" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
		}
	}
	code, out, stderr := env.runAs(t, "antigravity", agyCall("call_mcp_tool", map[string]any{"ServerName": "t3-code", "ToolName": "delegate_task", "Arguments": "bad"}, "conv-1", ""), nil)
	if code != 0 || out != "" || !strings.Contains(stderr, "review check skipped") {
		t.Fatalf("malformed delegate: code=%d out=%q stderr=%q", code, out, stderr)
	}
}

// Widening the Antigravity matcher to call_mcp_tool must not make a broken config
// block unrelated MCP calls under pre_tool_on_failure = "block".
func TestReviewHookConfigErrorPassesOtherTools(t *testing.T) {
	env := newReviewEnv(t, "block")
	cfgErr := errors.New("workspaces.toml: parse error")
	other := agyCall("call_mcp_tool", map[string]any{"ServerName": "deepwiki", "ToolName": "ask_question"}, "conv-1", "")
	if code, out, _ := env.runAs(t, "antigravity", other, cfgErr); code != 0 || out != "" {
		t.Fatalf("unrelated MCP call: code=%d out=%q", code, out)
	}
	shell := agyCall("run_command", map[string]any{"CommandLine": "ls"}, "conv-1", "")
	if _, out, _ := env.runAs(t, "antigravity", shell, cfgErr); !strings.Contains(out, `"deny"`) {
		t.Fatalf("shell call under block should still fail closed: out=%q", out)
	}
}

// A brief over the 1 MiB shell cap is still a review: counted, never failed closed.
// Other large non-shell calls pass at any size; large shell calls still fail closed.
func TestReviewHookLargeBriefFailsOpen(t *testing.T) {
	env := newReviewEnv(t, "block")
	big := ref("abcdef1") + strings.Repeat("x", 3<<19)
	code, out, stderr := env.runAs(t, "codex", codexDelegateCall("mcp__t3_code__delegate_task", big, "codex-sess"), nil)
	if code != 0 || out != "" {
		t.Fatalf("large review: code=%d out=%q stderr=%q", code, out, stderr)
	}
	if _, err := os.Stat(filepath.Join(env.agentHome, "local", "demo", "reviews", "20261221-x.json")); err != nil {
		t.Fatalf("large review was not counted: %v", err)
	}
	huge := agyCall("call_mcp_tool", map[string]any{"ServerName": "deepwiki", "ToolName": "ask_question", "Arguments": map[string]any{"q": strings.Repeat("x", 17<<20)}}, "conv-1", "")
	if code, out, _ := env.runAs(t, "antigravity", huge, nil); code != 0 || out != "" {
		t.Fatalf("17 MiB unrelated MCP call: code=%d out=%q", code, out)
	}
	for _, size := range []int{3 << 19, 17 << 20} {
		bash := map[string]any{"cwd": "/tmp", "session_id": "codex-sess", "tool_name": "Bash", "tool_input": map[string]any{"command": strings.Repeat("x", size)}}
		if code, _, _ := env.runAs(t, "codex", bash, nil); code != 2 {
			t.Fatalf("oversize shell call (%d bytes) under block: code=%d, want 2", size, code)
		}
	}
}

// An unresolved workspace skips the check: no rounds consumed, no denial.
func TestReviewHookResolveErrorFailsOpen(t *testing.T) {
	env := newReviewEnv(t, "block")
	env.resolveErr = fmt.Errorf("%w: two workspaces claim /tmp", hook.ErrAmbiguousWorkspace)
	for i := range 5 {
		code, out, _ := env.runAs(t, "codex", codexDelegateCall("mcp__t3_code__delegate_task", "Review the design.", "codex-sess"), nil)
		if code != 0 || !strings.Contains(out, "review check skipped: workspace not resolved") {
			t.Fatalf("launch %d: code=%d out=%q", i+1, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(env.agentHome, "local")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unresolved workspace wrote a review store: %v", err)
	}
}

// The stdin deadline must leave the hook time to answer before the harness
// timeout, or a fail-closed decision is lost.
func TestStdinReadTimeoutFitsHookTimeout(t *testing.T) {
	limit := time.Duration(harness.AgentHookTimeoutSeconds)*time.Second - time.Second
	if got := hook.StdinReadTimeout(); got <= 0 || got > limit {
		t.Fatalf("stdin read timeout %s, want in (0, %s]", got, limit)
	}
}

// Shell input whose stdin never closes, oversized or arriving slowly, still gets
// the fail-closed decision before the deadline.
func TestStdinLeftOpenFailsClosedInTime(t *testing.T) {
	defer hook.SetStdinReadTimeout(100 * time.Millisecond)()
	env := newReviewEnv(t, "block")
	for _, size := range []int{3 << 19, 1 << 10} {
		raw, err := json.Marshal(map[string]any{"cwd": "/tmp", "session_id": "s", "tool_name": "Bash", "tool_input": map[string]any{"command": strings.Repeat("x", size)}})
		if err != nil {
			t.Fatal(err)
		}
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		go func() { _, _ = pw.Write(raw[:len(raw)-1]) }()
		var out, errBuf bytes.Buffer
		type res struct{ code int }
		done := make(chan res, 1)
		go func() {
			done <- res{hook.DispatchAgent(t.Context(), hook.AgentOptions{
				Harness: "codex", Event: "pre-tool", Config: env.cfg,
				Stdin: pr, Stdout: &out, Stderr: &errBuf,
			})}
		}()
		select {
		case r := <-done:
			if r.code != 2 || !strings.Contains(errBuf.String(), "did not end within") {
				t.Fatalf("size %d: code=%d stderr=%q", size, r.code, errBuf.String())
			}
		case <-time.After(2 * time.Second):
			_ = pw.Close()
			t.Fatalf("size %d: no decision within 2s", size)
		}
	}
}
