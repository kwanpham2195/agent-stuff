package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/review"
)

const (
	claudeAgentTool    = "Agent"
	t3DelegateTool     = "mcp__t3-code__delegate_task"
	reviewConfigOffMsg = "agentctl: config.toml failed to load; the review check is off"

	// Codex names MCP tools mcp__<server>__<tool> with hyphens turned into underscores.
	// T3 Code registers its server as t3-code or t3-code-direct.
	codexT3DelegateTool       = "mcp__t3_code__delegate_task"
	codexT3DirectDelegateTool = "mcp__t3_code_direct__delegate_task"

	agySubagentTool = "invoke_subagent"
	agyMCPTool      = "call_mcp_tool"
)

// revPattern matches a git short or full hash, or the output of `agentctl review rev`.
var revPattern = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

type reviewToolInput struct {
	Prompt          string `json:"prompt"`
	Task            string `json:"task"`
	Role            string `json:"role"`
	ClientRequestID string `json:"clientRequestId"`
}

type agySubagent struct {
	Prompt string `json:"Prompt"`
	Role   string `json:"Role"`
}

// agySubagentArgs holds either a Subagents array, which launches every entry, or
// one subagent's fields at the top level.
type agySubagentArgs struct {
	agySubagent
	Subagents []agySubagent `json:"Subagents"`
}

type agyMCPArgs struct {
	ServerName string          `json:"ServerName"`
	ToolName   string          `json:"ToolName"`
	Arguments  json.RawMessage `json:"Arguments"`
}

// reviewCall is one delegation call, normalized across harnesses.
type reviewCall struct {
	Tool      string
	Briefs    []reviewBrief // one for each agent the call launches
	RequestID string
	Session   string
}

type reviewBrief struct {
	Text string
	Role string
}

// reviewRouteTool returns the delegation tool name in payload when the review check
// covers it, or "" otherwise. It reads only tool names, so it is safe on a payload
// whose arguments are malformed. Codex's own spawn_agent is not covered: its hook
// payload carries the brief encrypted.
func reviewRouteTool(harnessName string, payload agentHookPayload) string {
	switch harnessName {
	case "claude":
		if payload.ToolName == claudeAgentTool || payload.ToolName == t3DelegateTool {
			return payload.ToolName
		}
	case "codex":
		if payload.ToolName == codexT3DelegateTool || payload.ToolName == codexT3DirectDelegateTool {
			return payload.ToolName
		}
	case "antigravity":
		if payload.ToolCall != nil && (payload.ToolCall.Name == agySubagentTool || payload.ToolCall.Name == agyMCPTool) {
			return payload.ToolCall.Name
		}
	}
	return ""
}

// parseReviewCall reads the briefs, roles and request ID from a covered delegation call.
// ok is false when the call is not a delegation the check covers, such as an
// Antigravity MCP call to another server.
func parseReviewCall(harnessName string, payload agentHookPayload) (call reviewCall, ok bool, err error) {
	tool := reviewRouteTool(harnessName, payload)
	if tool == "" {
		return reviewCall{}, false, nil
	}
	call = reviewCall{Tool: tool, Session: strings.TrimSpace(payload.SessionID)}
	var raw json.RawMessage
	switch tool {
	case agySubagentTool:
		call.Session = payload.agySession()
		var args agySubagentArgs
		if err := unmarshalArgs(payload.ToolCall.Args, &args); err != nil {
			return call, true, err
		}
		entries := args.Subagents
		if len(entries) == 0 {
			entries = []agySubagent{args.agySubagent}
		}
		for _, e := range entries {
			call.Briefs = append(call.Briefs, reviewBrief{Text: e.Prompt, Role: e.Role})
		}
		return call, true, nil
	case agyMCPTool:
		call.Session = payload.agySession()
		var args agyMCPArgs
		if err := unmarshalArgs(payload.ToolCall.Args, &args); err != nil {
			return call, true, err
		}
		if (args.ServerName != "t3-code" && args.ServerName != "t3-code-direct") || args.ToolName != "delegate_task" {
			return reviewCall{}, false, nil
		}
		call.Tool = "mcp:" + args.ServerName + ":" + args.ToolName
		raw = args.Arguments
	default:
		raw = payload.ToolInput
	}
	var in reviewToolInput
	if err := unmarshalArgs(raw, &in); err != nil {
		return call, true, err
	}
	brief := reviewBrief{Text: in.Task, Role: in.Role}
	if tool == claudeAgentTool {
		brief.Text = in.Prompt
	}
	call.Briefs, call.RequestID = []reviewBrief{brief}, in.ClientRequestID
	return call, true, nil
}

// unmarshalArgs decodes raw into v and treats empty input as an empty object.
func unmarshalArgs(raw json.RawMessage, v any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// handleReviewLaunch counts a review launch and denies it past the ceiling.
// Every caught error lets the call through with a visible warning, regardless of
// hooks.pre_tool_on_failure. It returns handled=false when the call is not a
// delegation the check covers, so the caller can run its other checks.
func handleReviewLaunch(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) (code int, handled bool) {
	// A Go panic exits 2, which Claude Code and Codex read as a block. Fail open instead.
	defer func() {
		if r := recover(); r != nil {
			code, handled = warnPreToolUse(opts, fmt.Sprintf("agentctl: review check skipped: internal error: %v", r)), true
		}
	}()
	call, ok, err := parseReviewCall(opts.Harness, payload)
	if !ok {
		return 0, false
	}
	if err != nil {
		return warnPreToolUse(opts, "agentctl: review check skipped: "+err.Error()), true
	}
	return countReviewLaunch(ctx, opts, call, cwd), true
}

// plannedLaunch is one review brief resolved to the store it counts against.
type plannedLaunch struct {
	path, target, rev string
	work              string // empty when it counts against the session
}

// countReviewLaunch counts every review brief of one call, or none of them when
// any would be refused.
func countReviewLaunch(ctx context.Context, opts AgentOptions, call reviewCall, cwd string) int {
	var briefs []reviewBrief
	for _, b := range call.Briefs {
		if _, hasRef := review.ParseRef(b.Text); hasRef || strings.EqualFold(strings.TrimSpace(b.Role), "review") {
			briefs = append(briefs, b)
		}
	}
	if len(briefs) == 0 {
		return 0
	}
	if opts.Config.AgentHome == "" {
		return warnPreToolUse(opts, "agentctl: review check skipped: agent home is unknown")
	}

	var warnings []string
	warn := func(msg string) {
		if !slices.Contains(warnings, msg) {
			warnings = append(warnings, msg)
		}
	}
	wsID, wsDir := "", ""
	if opts.ResolveWorkspace != nil {
		res, err := opts.ResolveWorkspace(ctx, opts.Config, cwd)
		switch {
		case err == nil:
			wsID, wsDir = res.WorkspaceID, res.WorkspaceDir
		case !errors.Is(err, ErrNoWorkspaceMatch):
			// Fail open: an unresolved workspace must not consume rounds or deny.
			return warnPreToolUse(opts, reviewWarning([]string{"review check skipped: workspace not resolved: " + err.Error()}))
		}
	}
	dir := review.Dir(opts.Config.AgentHome, wsID)

	session := call.Session
	var plans []plannedLaunch
	var paths []string
	for _, b := range briefs {
		plan := plannedLaunch{target: review.SessionTarget}
		ref, hasRef := review.ParseRef(b.Text)
		if !hasRef {
			warn(missingRefWarning)
		} else {
			plan.rev = ref.Rev
			if plan.rev != "" && !revPattern.MatchString(plan.rev) {
				warn(fmt.Sprintf("rev %q is not a commit hash; each launch opens its own round. Use the commit hash, or `agentctl review rev <file>` for an uncommitted file", plan.rev))
				plan.rev = ""
			}
			if workExists(wsDir, ref.Work) {
				plan.work, plan.target = ref.Work, ref.Target
				plan.path = review.WorkPath(dir, ref.Work)
			} else {
				warn(fmt.Sprintf("work item %q not found in this workspace; counting against the session", ref.Work))
			}
		}
		if plan.work == "" {
			if session == "" {
				warn("no session id; this review was not counted")
				continue
			}
			plan.path = review.SessionPath(dir, session)
		}
		plans = append(plans, plan)
		paths = append(paths, plan.path)
	}

	launch := review.Launch{Tool: call.Tool, Session: session, At: time.Now().UTC()}
	if call.RequestID != "" {
		id := call.RequestID
		launch.Request = &id
	}
	var decision review.Decision
	err := review.UpdateAll(ctx, paths, func(files map[string]*review.File) error {
		for _, plan := range plans {
			f := files[plan.path]
			if f.Workspace == "" {
				f.Workspace = wsID
			}
			if plan.work != "" {
				f.Work = plan.work
			} else {
				f.Session = session
			}
			decision = review.Check(f, plan.target, plan.rev, launch, plan.work != "")
			if !decision.Allowed {
				return errDenied
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, errDenied):
		return denyPreToolUse(opts, "agentctl: "+decision.Reason)
	case err != nil:
		warnings = append(warnings, "review check skipped: "+err.Error())
	}
	if len(warnings) > 0 {
		return warnPreToolUse(opts, reviewWarning(warnings))
	}
	return 0
}

var errDenied = errors.New("review denied")

const missingRefWarning = "this review has no `review-of: <work-id> target=<artifact> rev=<commit>` line, so it counts against this session only. Start each review brief with that line. rev is the commit hash, or `agentctl review rev <file>` for an uncommitted file"

func workExists(wsDir, workID string) bool {
	if wsDir == "" || !review.ValidWorkID(workID) {
		return false
	}
	info, err := os.Stat(filepath.Join(wsDir, "work", workID))
	return err == nil && info.IsDir()
}

func reviewWarning(warnings []string) string {
	return "agentctl: " + strings.Join(warnings, "; ")
}

// warnPreToolUse lets the call through and shows msg to the model and the user.
// It sets no permission decision, so the usual permission checks still apply.
// Claude Code and Codex read systemMessage (user) and additionalContext (model).
// Antigravity's PreToolUse output has no field that reaches the model on an
// allowed call, so the warning goes to stderr, its hook log.
func warnPreToolUse(opts AgentOptions, msg string) int {
	if opts.Harness == "antigravity" {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintln(opts.Stderr, msg)
		}
		return 0
	}
	if opts.Stdout == nil {
		return 0
	}
	out := map[string]any{
		"systemMessage": msg,
		"hookSpecificOutput": map[string]string{
			"hookEventName":     "PreToolUse",
			"additionalContext": msg,
		},
	}
	enc := json.NewEncoder(opts.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil && opts.Stderr != nil {
		_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (encode warning): %v\n", err)
	}
	return 0
}

func writeSystemMessage(opts AgentOptions, msg string) {
	if opts.Stdout == nil {
		return
	}
	enc := json.NewEncoder(opts.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]string{"systemMessage": msg}); err != nil && opts.Stderr != nil {
		_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (encode warning): %v\n", err)
	}
}

// isCoveredReviewCall reports whether payload is a delegation call the review check
// covers, including one whose arguments fail to parse.
func isCoveredReviewCall(harnessName string, payload agentHookPayload) bool {
	_, ok, _ := parseReviewCall(harnessName, payload)
	return ok
}
