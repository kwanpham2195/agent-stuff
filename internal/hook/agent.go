package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

var (
	// ErrNoWorkspaceMatch indicates no registered workspace owns the target directory.
	ErrNoWorkspaceMatch = errors.New("no matching workspace")
	// ErrAmbiguousWorkspace indicates multiple distinct workspaces match equally well.
	ErrAmbiguousWorkspace = errors.New("ambiguous workspace match")
)

const (
	// maxHookStdinBytes caps payloads the shell check inspects, and payloads that
	// do not parse. Larger payloads for other tools, such as a long delegation
	// brief, are read in full if they end within stdinReadTimeout: the harness
	// already holds them in memory, and a cap that dropped them unread could not
	// tell a shell call from another tool.
	maxHookStdinBytes  = 1 << 20 // 1 MiB cap per F5
	maxSessionJSONSize = 499     // strict < 500 B SessionStart capsule envelope
)

var (
	// ValidAgentHarnesses enumerates harnesses supported by `agentctl hook agent`.
	ValidAgentHarnesses = []string{"claude", "codex", "antigravity"}
	// ValidAgentEvents enumerates hook events supported by `agentctl hook agent`.
	ValidAgentEvents = []string{"session-start", "pre-tool"}
)

// ResolvedWorkspace carries resolved workspace metadata without importing internal/workspace.
type ResolvedWorkspace struct {
	WorkspaceID  string
	WorkspaceDir string
	MatchKind    string
	MatchedRoot  string
	LocalRules   string
	PushContext  string
	IssueTarget  string
}

// ResolveWorkspaceFunc resolves a directory to its owning workspace.
type ResolveWorkspaceFunc func(ctx context.Context, cfg config.Config, dir string) (ResolvedWorkspace, error)

// AgentOptions configures execution of `agentctl hook agent <harness> <event>`.
type AgentOptions struct {
	Harness          string
	Event            string
	Config           config.Config
	ConfigErr        error
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
	ResolveWorkspace ResolveWorkspaceFunc
}

type agentHookPayload struct {
	CWD            string          `json:"cwd"`
	SessionID      string          `json:"session_id"`
	WorkspacePaths []string        `json:"workspacePaths"`
	Source         string          `json:"source"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	ToolCall       *agyToolCall    `json:"toolCall"`
	// Antigravity names the session by conversation. A subagent's calls carry
	// its parent's ID in rootConversationId.
	ConversationID     string `json:"conversationId"`
	RootConversationID string `json:"rootConversationId"`
}

// agySession returns the Antigravity conversation that owns the call.
func (p agentHookPayload) agySession() string {
	if id := strings.TrimSpace(p.RootConversationID); id != "" {
		return id
	}
	return strings.TrimSpace(p.ConversationID)
}

type agyToolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type agyShellToolArgs struct {
	CommandLine string `json:"CommandLine"`
	CWD         string `json:"Cwd"`
	Workdir     string `json:"workdir"`
}

type shellToolInput struct {
	Command json.RawMessage `json:"command"`
	Cmd     string          `json:"cmd"`
	Workdir string          `json:"workdir"`
	CWD     string          `json:"cwd"`
}

// IsValidAgentHarness reports whether name supports `agentctl hook agent`.
func IsValidAgentHarness(name string) bool {
	return slices.Contains(ValidAgentHarnesses, name)
}

// IsValidAgentEvent reports whether event supports `agentctl hook agent`.
func IsValidAgentEvent(event string) bool {
	return slices.Contains(ValidAgentEvents, event)
}

// DispatchAgent handles Claude Code, Codex, and Antigravity SessionStart and PreToolUse JSON hooks.
// SessionStart always fails open (exit 0) so users are never locked out of starting a session.
// PreToolUse fails open by default and fails closed when hooks.pre_tool_on_failure = "block";
// denials exit 2 for Claude/Codex or emit decision=deny (exit 0) for Antigravity.
func DispatchAgent(ctx context.Context, opts AgentOptions) int {
	if !IsValidAgentHarness(opts.Harness) {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "unsupported agent hook harness %q\n", opts.Harness)
		}
		return 2
	}
	if !IsValidAgentEvent(opts.Event) {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "unsupported agent hook event %q\n", opts.Event)
		}
		return 2
	}

	if opts.ConfigErr != nil {
		return handleConfigError(opts)
	}

	raw, failKind, failDetail := readHookStdin(opts.Stdin)
	if failKind != "" {
		return handleHookFailure(opts, failKind, failDetail)
	}
	if len(raw) > maxHookStdinBytes && !isParsedNonShellCall(opts.Harness, raw) {
		return handleHookFailure(opts, "stdin", "stdin exceeds 1 MiB limit")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if preToolFailClosed(opts) {
			return denyPreToolUse(opts, "agentctl: blocked pre-tool hook (empty stdin)")
		}
		return 0
	}

	var payload agentHookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return handleHookFailure(opts, "json", err.Error())
	}

	cwd := strings.TrimSpace(payload.CWD)
	if cwd == "" && opts.Harness == "antigravity" {
		for _, p := range payload.WorkspacePaths {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				cwd = trimmed
				break
			}
		}
	}
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}

	switch opts.Event {
	case "session-start":
		return handleSessionStart(ctx, opts, payload, cwd)
	case "pre-tool":
		return handlePreToolUse(ctx, opts, payload, cwd)
	default:
		return 2
	}
}

// stdinReadTimeout bounds the whole stdin read, from hook start. It sits inside
// the harness hook timeout with room to decide, so input that arrives slowly or
// never ends still gets the configured failure decision in time.
var stdinReadTimeout = 3 * time.Second

// readHookStdin reads stdin to EOF. If EOF does not arrive within
// stdinReadTimeout, the read fails, so pre-tool can apply the configured failure
// behavior before the harness gives up on the hook.
func readHookStdin(r io.Reader) (data []byte, failKind, failDetail string) {
	if r == nil {
		return nil, "", ""
	}
	type result struct {
		raw []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		raw, err := io.ReadAll(r)
		done <- result{raw, err}
	}()
	timer := time.NewTimer(stdinReadTimeout)
	defer timer.Stop()
	select {
	case res := <-done:
		if res.err != nil {
			return nil, "io", res.err.Error()
		}
		return res.raw, "", ""
	case <-timer.C:
		// The reader goroutine stays blocked until the process exits.
		return nil, "stdin", fmt.Sprintf("stdin did not end within %s", stdinReadTimeout)
	}
}

// hookToolName returns the tool a pre-tool payload names, in the harness's field.
func hookToolName(harnessName string, payload agentHookPayload) string {
	if harnessName == "antigravity" {
		if payload.ToolCall == nil {
			return ""
		}
		return payload.ToolCall.Name
	}
	return payload.ToolName
}

// isParsedNonShellCall reports whether raw parses as a pre-tool payload for a tool
// the shell check does not inspect. Failure handling exists for the shell check,
// so such calls never fail closed.
func isParsedNonShellCall(harnessName string, raw []byte) bool {
	var payload agentHookPayload
	if json.Unmarshal(raw, &payload) != nil {
		return false
	}
	return !isShellToolName(harnessName, hookToolName(harnessName, payload))
}

// handleConfigError fails open with a visible warning where the review check is
// affected: a Claude session start, and a review route in any harness. Other
// calls to tools the shell check does not inspect pass silently. Shell calls and
// other events keep the configured failure behavior.
func handleConfigError(opts AgentOptions) int {
	detail := opts.ConfigErr.Error()
	if opts.Event == "session-start" {
		if opts.Harness != "claude" {
			return handleHookFailure(opts, "config", detail)
		}
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (config): %s\n", detail)
		}
		writeSystemMessage(opts, reviewConfigOffMsg)
		return 0
	}
	raw, failKind, _ := readHookStdin(opts.Stdin)
	var payload agentHookPayload
	if failKind == "" && json.Unmarshal(raw, &payload) == nil {
		if isCoveredReviewCall(opts.Harness, payload) {
			return warnPreToolUse(opts, reviewConfigOffMsg)
		}
		if !isShellToolName(opts.Harness, hookToolName(opts.Harness, payload)) {
			return 0
		}
	}
	return handleHookFailure(opts, "config", detail)
}

func preToolFailClosed(opts AgentOptions) bool {
	return opts.Event == "pre-tool" && opts.Config.Hooks.PreToolOnFailure == "block"
}

func handleHookFailure(opts AgentOptions, kind, detail string) int {
	if preToolFailClosed(opts) {
		return denyPreToolUse(opts, fmt.Sprintf("agentctl: blocked pre-tool hook (%s): %s", kind, detail))
	}
	if opts.Stderr != nil {
		_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (%s): %s\n", kind, detail)
	}
	return 0
}

func denyPreToolUse(opts AgentOptions, reason string) int {
	if opts.Harness == "antigravity" {
		if opts.Stdout != nil {
			out := struct {
				Decision string `json:"decision"`
				Reason   string `json:"reason"`
			}{
				Decision: "deny",
				Reason:   reason,
			}
			enc := json.NewEncoder(opts.Stdout)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(out); err != nil && opts.Stderr != nil {
				_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (encode deny): %v\n", err)
			}
		}
		// User/workspace Antigravity PreToolUse hooks fail open on non-zero exit code;
		// blocking requires exit 0 with decision="deny" on stdout.
		return 0
	}
	if opts.Stderr != nil {
		_, _ = fmt.Fprintln(opts.Stderr, reason)
	}
	return 2
}

func handleSessionStart(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) int {
	missing := missingMainFilesLine(opts.Config.AgentHome)
	var envelope []byte
	var res ResolvedWorkspace
	err := ErrNoWorkspaceMatch
	if opts.ResolveWorkspace != nil {
		res, err = opts.ResolveWorkspace(ctx, opts.Config, cwd)
	}
	if err == nil {
		envelope, err = buildSessionStartEnvelope(opts, payload.Source, cwd, missing, res)
	} else {
		if opts.Stderr != nil && !errors.Is(err, ErrNoWorkspaceMatch) {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (resolve): %v\n", err)
		}
		if missing == "" {
			return 0
		}
		envelope, err = harness.SessionStartOutput(opts.Harness, missing)
	}
	if err != nil {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (encode): %v\n", err)
		}
		return 0
	}

	if opts.Stdout != nil {
		_, _ = opts.Stdout.Write(envelope)
	}
	return 0
}

// missingMainFilesLine names the shared files every session needs that are not
// under agentHome, or returns "". It only stats, to stay inside the hook timeout.
func missingMainFilesLine(agentHome string) string {
	if agentHome == "" {
		return ""
	}
	var missing []string
	for _, rel := range []string{"AGENTS.md", "skills/references", "model-policy.yaml"} {
		if _, err := os.Stat(filepath.Join(agentHome, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, rel)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "missing: " + strings.Join(missing, ", ") + "; run agentctl doctor"
}

func buildSessionStartEnvelope(opts AgentOptions, source, cwd, missing string, res ResolvedWorkspace) ([]byte, error) {
	homeDir := opts.Config.HomeDir
	wsDisp := harness.DisplayPath(res.WorkspaceDir, homeDir)
	agentsDisp := harness.DisplayPath(filepath.Join(res.WorkspaceDir, "AGENTS.md"), homeDir)

	loadedAtCWD := isLoadedAtCWD(opts.Harness, cwd, res.WorkspaceDir, res.WorkspaceID)

	var lines []string
	lines = append(lines, fmt.Sprintf("workspace: %s (%s)", res.WorkspaceID, wsDisp))
	lines = append(lines, "agents_md: "+agentsDisp)
	lines = append(lines, fmt.Sprintf("grants: push_context=%s, issue_target=%s", res.PushContext, res.IssueTarget))
	lines = append(lines, fmt.Sprintf("loaded_at_cwd: %t", loadedAtCWD))

	if missing != "" {
		lines = append(lines, missing)
	}

	localRulesLine := ""
	if res.LocalRules != "" {
		if info, err := os.Stat(res.LocalRules); err == nil && info.Mode().IsRegular() {
			localRulesLine = "local_rules: " + harness.DisplayPath(res.LocalRules, homeDir)
			lines = append(lines, localRulesLine)
		}
	}
	skillsDirLine := ""
	if !loadedAtCWD {
		if wsSkills, err := harness.ListWorkspaceSkills(res.WorkspaceDir, config.WorkspaceID(res.WorkspaceID)); err == nil && len(wsSkills) > 0 {
			skillsDir := filepath.Join(res.WorkspaceDir, "skills")
			skillsDirLine = "skills_dir: " + harness.DisplayPath(skillsDir, homeDir)
			lines = append(lines, skillsDirLine)
		}
	}
	recallLine := ""
	if source == "resume" || source == "compact" {
		recallLine = "recall: resume/compact detected; reread active limits in the work record & index.md, and any logged decisions that affect the task"
		lines = append(lines, recallLine)
	}

	encode := func(ls []string) ([]byte, error) {
		return harness.SessionStartOutput(opts.Harness, strings.Join(ls, "\n"))
	}

	encoded, err := encode(lines)
	if err != nil {
		return nil, err
	}
	// Trim optional paths first (preserving recall on resume/compact) if paths exceed <500 B.
	dropLine := func(target string) bool {
		if target == "" {
			return false
		}
		idx := slices.Index(lines, target)
		if idx < 0 {
			return false
		}
		lines = slices.Delete(lines, idx, idx+1)
		return true
	}
	for _, optLine := range []string{skillsDirLine, localRulesLine} {
		if len(encoded) <= maxSessionJSONSize {
			break
		}
		if dropLine(optLine) {
			encoded, err = encode(lines)
			if err != nil {
				return nil, err
			}
		}
	}
	if len(encoded) > maxSessionJSONSize {
		lines[0] = "workspace: " + res.WorkspaceID
		if len(lines) > 1 {
			lines = slices.Delete(lines, 1, 2)
		}
		encoded, err = encode(lines)
		if err != nil {
			return nil, err
		}
	}
	for len(encoded) > maxSessionJSONSize && dropLine(recallLine) {
		encoded, err = encode(lines)
		if err != nil {
			return nil, err
		}
	}
	return encoded, nil
}

func isLoadedAtCWD(harnessName, cwd, wsDir, wsID string) bool {
	if cwd == "" || wsDir == "" {
		return false
	}
	canonCWD, err := fsx.CanonicalizePath(cwd)
	if err != nil {
		return false
	}
	canonWSAgents, err := fsx.CanonicalizePath(filepath.Join(wsDir, "AGENTS.md"))
	if err != nil {
		return false
	}
	if _, statErr := os.Stat(canonWSAgents); statErr != nil {
		return false
	}

	hasGitEntry := func(dir string) bool {
		_, lerr := os.Lstat(filepath.Join(dir, ".git"))
		return lerr == nil
	}
	pointsToWSAgents := func(path string) bool {
		if _, serr := os.Stat(path); serr != nil {
			return false
		}
		canon, cerr := fsx.CanonicalizePath(path)
		return cerr == nil && canon == canonWSAgents
	}

	switch harnessName {
	case "codex":
		for dir := canonCWD; ; {
			overridePath := filepath.Join(dir, "AGENTS.override.md")
			if _, lerr := os.Lstat(overridePath); lerr == nil {
				if pointsToWSAgents(overridePath) {
					return true
				}
			} else if pointsToWSAgents(filepath.Join(dir, "AGENTS.md")) {
				return true
			}
			if hasGitEntry(dir) {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
		return false
	case "claude":
		hitGitCeiling := false
		for dir := canonCWD; ; {
			if pointsToWSAgents(filepath.Join(dir, "CLAUDE.md")) {
				return true
			}
			if !hitGitCeiling && wsID != "" {
				rulePath := filepath.Join(dir, ".claude", "rules", wsID+".md")
				if info, lerr := os.Lstat(rulePath); lerr == nil && info.Mode().IsRegular() {
					if dir == canonCWD || hasGitEntry(dir) {
						return true
					}
				}
				if hasGitEntry(dir) {
					hitGitCeiling = true
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
		return false
	case "antigravity":
		for dir := canonCWD; ; {
			if pointsToWSAgents(filepath.Join(dir, "AGENTS.md")) || pointsToWSAgents(filepath.Join(dir, "GEMINI.md")) {
				return true
			}
			if hasGitEntry(dir) {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
		return false
	default:
		return false
	}
}

func handlePreToolUse(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) int {
	if code, handled := handleReviewLaunch(ctx, opts, payload, cwd); handled {
		return code
	}
	if opts.Harness == "antigravity" {
		return handleAntigravityPreToolUse(ctx, opts, payload, cwd)
	}
	if !isShellToolName(opts.Harness, payload.ToolName) {
		return 0
	}
	if len(bytes.TrimSpace(payload.ToolInput)) == 0 {
		return 0
	}

	var input shellToolInput
	if err := json.Unmarshal(payload.ToolInput, &input); err != nil {
		return handleHookFailure(opts, "tool_input", err.Error())
	}

	shellOpts := buildShellOptions(opts, cwd, input.Workdir, input.CWD)

	var reason string
	switch {
	case len(bytes.TrimSpace(input.Command)) > 0:
		var cmdStr string
		if err := json.Unmarshal(input.Command, &cmdStr); err == nil {
			reason = InspectShellCommand(ctx, cmdStr, shellOpts)
			break
		}
		var argv []string
		if err := json.Unmarshal(input.Command, &argv); err == nil {
			reason = InspectCommandArgv(ctx, argv, shellOpts)
			break
		}
		return handleHookFailure(opts, "command", "unsupported command field")
	case input.Cmd != "":
		reason = InspectShellCommand(ctx, input.Cmd, shellOpts)
	default:
		return 0
	}

	if reason != "" {
		return denyPreToolUse(opts, blockMessage(reason))
	}
	return 0
}

func handleAntigravityPreToolUse(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) int {
	if payload.ToolCall == nil || !isShellToolName("antigravity", payload.ToolCall.Name) {
		return 0
	}
	if len(bytes.TrimSpace(payload.ToolCall.Args)) == 0 {
		return 0
	}

	var args agyShellToolArgs
	if err := json.Unmarshal(payload.ToolCall.Args, &args); err != nil {
		return handleHookFailure(opts, "toolCall.args", err.Error())
	}
	if strings.TrimSpace(args.CommandLine) == "" {
		return 0
	}

	shellOpts := buildShellOptions(opts, cwd, args.Workdir, args.CWD)

	reason := InspectShellCommand(ctx, args.CommandLine, shellOpts)
	if reason == "" {
		return 0
	}

	return denyPreToolUse(opts, blockMessage(reason))
}

func buildShellOptions(opts AgentOptions, baseCWD, workdir, cwdOverride string) ShellOptions {
	cmdCWD := expandAndJoinDir("", baseCWD, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	if w := strings.TrimSpace(workdir); w != "" {
		cmdCWD = expandAndJoinDir(cmdCWD, w, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	} else if c := strings.TrimSpace(cwdOverride); c != "" {
		cmdCWD = expandAndJoinDir(cmdCWD, c, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	}
	return ShellOptions{
		CWD:         cmdCWD,
		HomeDir:     opts.Config.HomeDir,
		AgentHome:   opts.Config.AgentHome,
		InWorkspace: workspaceRepoChecker(opts.ResolveWorkspace, opts.Config),
	}
}

func workspaceRepoChecker(resolve ResolveWorkspaceFunc, cfg config.Config) func(context.Context, string) bool {
	return func(checkCtx context.Context, dir string) bool {
		if resolve == nil || strings.TrimSpace(dir) == "" {
			return false
		}
		res, err := resolve(checkCtx, cfg, dir)
		if err != nil {
			// Ambiguous match across registered workspaces still targets a managed repo.
			return errors.Is(err, ErrAmbiguousWorkspace)
		}
		if res.MatchKind == "workspace_dir" {
			return true
		}
		if res.MatchKind == "worktree" {
			canonRoot, errRoot := fsx.CanonicalizePath(res.MatchedRoot)
			canonWSDir, errWS := fsx.CanonicalizePath(res.WorkspaceDir)
			return errRoot == nil && errWS == nil && canonRoot == canonWSDir
		}
		return false
	}
}

func isShellToolName(harnessName, toolName string) bool {
	if toolName == "" {
		// Defensive fallback if an older/minimal wrapper omits tool_name.
		return true
	}
	switch harnessName {
	case "claude":
		return toolName == "Bash"
	case "codex":
		return toolName == "Bash" || toolName == "shell" || toolName == "exec_command" || toolName == "local_shell"
	case "antigravity":
		return toolName == "run_command"
	default:
		return false
	}
}
