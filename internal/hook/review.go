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
	"strings"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/review"
)

const (
	claudeAgentTool    = "Agent"
	t3DelegateTool     = "mcp__t3-code__delegate_task"
	reviewConfigOffMsg = "agentctl: config.toml failed to load; the review check is off"
)

// revPattern matches a git short or full hash, or the output of `agentctl review rev`.
var revPattern = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

type reviewToolInput struct {
	Prompt          string `json:"prompt"`
	Task            string `json:"task"`
	Role            string `json:"role"`
	ClientRequestID string `json:"clientRequestId"`
}

// isReviewRoute reports whether toolName is a delegation tool the review check covers.
// Only Claude Code routes are covered in this trial.
func isReviewRoute(harnessName, toolName string) bool {
	return harnessName == "claude" && (toolName == claudeAgentTool || toolName == t3DelegateTool)
}

// handleReviewLaunch counts a review launch and denies it past the ceiling.
// Every caught error lets the call through with a visible warning, regardless of
// hooks.pre_tool_on_failure.
func handleReviewLaunch(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) (code int) {
	// A Go panic exits 2, which Claude Code reads as a block. Fail open instead.
	defer func() {
		if r := recover(); r != nil {
			code = warnPreToolUse(opts, fmt.Sprintf("agentctl: review check skipped: internal error: %v", r))
		}
	}()
	if len(bytes.TrimSpace(payload.ToolInput)) == 0 {
		return 0
	}
	var in reviewToolInput
	if err := json.Unmarshal(payload.ToolInput, &in); err != nil {
		return warnPreToolUse(opts, "agentctl: review check skipped: "+err.Error())
	}
	text := in.Task
	if payload.ToolName == claudeAgentTool {
		text = in.Prompt
	}
	ref, hasRef := review.ParseRef(text)
	if !hasRef && in.Role != "review" {
		return 0
	}
	if opts.Config.AgentHome == "" {
		return warnPreToolUse(opts, "agentctl: review check skipped: agent home is unknown")
	}

	var warnings []string
	wsID, wsDir := "", ""
	if opts.ResolveWorkspace != nil {
		res, err := opts.ResolveWorkspace(ctx, opts.Config, cwd)
		switch {
		case err == nil:
			wsID, wsDir = res.WorkspaceID, res.WorkspaceDir
		case !errors.Is(err, ErrNoWorkspaceMatch):
			warnings = append(warnings, "workspace not resolved: "+err.Error())
		}
	}
	dir := review.Dir(opts.Config.AgentHome, wsID)

	byWork := false
	path, target, rev := "", review.SessionTarget, ""
	if !hasRef {
		warnings = append(warnings, missingRefWarning)
	}
	if hasRef {
		rev = ref.Rev
		if rev != "" && !revPattern.MatchString(rev) {
			warnings = append(warnings, fmt.Sprintf("rev %q is not a commit hash; each launch opens its own round. Use the commit hash, or `agentctl review rev <file>` for an uncommitted file", rev))
			rev = ""
		}
		if workExists(wsDir, ref.Work) {
			byWork = true
			path, target = review.WorkPath(dir, ref.Work), ref.Target
		} else {
			warnings = append(warnings, fmt.Sprintf("work item %q not found in this workspace; counting against the session", ref.Work))
		}
	}
	session := strings.TrimSpace(payload.SessionID)
	if !byWork {
		if session == "" {
			warnings = append(warnings, "no session id; this review was not counted")
			return warnPreToolUse(opts, reviewWarning(warnings))
		}
		path = review.SessionPath(dir, session)
	}

	launch := review.Launch{Tool: payload.ToolName, Session: session, At: time.Now().UTC()}
	if in.ClientRequestID != "" {
		id := in.ClientRequestID
		launch.Request = &id
	}
	var decision review.Decision
	err := review.Update(ctx, path, func(f *review.File) error {
		if f.Workspace == "" {
			f.Workspace = wsID
		}
		if byWork {
			f.Work = ref.Work
		} else {
			f.Session = session
		}
		decision = review.Check(f, target, rev, launch, byWork)
		if !decision.Allowed {
			return errDenied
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

// warnPreToolUse lets the call through and shows msg to the user (systemMessage)
// and to the model (additionalContext). It sets no permission decision, so the
// usual permission checks still apply.
func warnPreToolUse(opts AgentOptions, msg string) int {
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
