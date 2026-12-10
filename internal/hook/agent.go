package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	maxHookStdinBytes  = 1 << 20 // 1 MiB cap per F5
	maxSessionJSONSize = 499     // strict < 500 B SessionStart capsule envelope
)

var (
	// ValidAgentHarnesses enumerates harnesses supported by `agentctl hook agent`.
	ValidAgentHarnesses = []string{"claude", "codex"}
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
	CWD       string          `json:"cwd"`
	Source    string          `json:"source"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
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

// DispatchAgent handles Claude Code and Codex SessionStart and PreToolUse JSON hooks.
// JSON, IO, or configuration errors fail open (exit 0) so users are never locked out;
// shell hook-bypass detections in PreToolUse exit 2.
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
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (config): %v\n", opts.ConfigErr)
		}
		return 0
	}

	raw, ok := readBoundedHookStdin(opts.Stdin, opts.Stderr)
	if !ok {
		return 0
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return 0
	}

	var payload agentHookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (json): %v\n", err)
		}
		return 0
	}

	cwd := strings.TrimSpace(payload.CWD)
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

func readBoundedHookStdin(r io.Reader, stderr io.Writer) ([]byte, bool) {
	if r == nil {
		return nil, true
	}
	data, err := io.ReadAll(io.LimitReader(r, maxHookStdinBytes+1))
	if err != nil {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "agentctl hook fail-open (io): %v\n", err)
		}
		return nil, false
	}
	if len(data) > maxHookStdinBytes {
		if stderr != nil {
			_, _ = fmt.Fprintln(stderr, "agentctl hook fail-open: stdin exceeds 1 MiB limit")
		}
		return nil, false
	}
	return data, true
}

func handleSessionStart(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) int {
	if opts.ResolveWorkspace == nil {
		return 0
	}
	res, err := opts.ResolveWorkspace(ctx, opts.Config, cwd)
	if err != nil {
		if opts.Stderr != nil && !errors.Is(err, ErrNoWorkspaceMatch) {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (resolve): %v\n", err)
		}
		return 0
	}

	envelope, err := buildSessionStartEnvelope(opts, payload.Source, cwd, res)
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

func buildSessionStartEnvelope(opts AgentOptions, source, cwd string, res ResolvedWorkspace) ([]byte, error) {
	homeDir := opts.Config.HomeDir
	wsDisp := harness.DisplayPath(res.WorkspaceDir, homeDir)
	agentsDisp := harness.DisplayPath(filepath.Join(res.WorkspaceDir, "AGENTS.md"), homeDir)

	loadedAtCWD := isLoadedAtCWD(opts.Harness, cwd, res.WorkspaceDir, res.WorkspaceID)

	var lines []string
	lines = append(lines, fmt.Sprintf("workspace: %s (%s)", res.WorkspaceID, wsDisp))
	lines = append(lines, "agents_md: "+agentsDisp)
	lines = append(lines, fmt.Sprintf("grants: push_context=%s, issue_target=%s", res.PushContext, res.IssueTarget))
	lines = append(lines, fmt.Sprintf("loaded_at_cwd: %t", loadedAtCWD))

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
		recallLine = "recall: resume/compact detected; check workspace index.md & decisions.md"
		lines = append(lines, recallLine)
	}

	encode := func(ls []string) ([]byte, error) {
		msg := strings.Join(ls, "\n")
		out := map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "SessionStart",
				"additionalContext": msg,
			},
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(out); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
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
	default:
		return false
	}
}

func handlePreToolUse(ctx context.Context, opts AgentOptions, payload agentHookPayload, cwd string) int {
	if !isShellToolName(opts.Harness, payload.ToolName) {
		return 0
	}
	if len(bytes.TrimSpace(payload.ToolInput)) == 0 {
		return 0
	}

	var input shellToolInput
	if err := json.Unmarshal(payload.ToolInput, &input); err != nil {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl hook fail-open (tool_input): %v\n", err)
		}
		return 0
	}

	cmdCWD := expandAndJoinDir("", cwd, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	if w := strings.TrimSpace(input.Workdir); w != "" {
		cmdCWD = expandAndJoinDir(cmdCWD, w, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	} else if c := strings.TrimSpace(input.CWD); c != "" {
		cmdCWD = expandAndJoinDir(cmdCWD, c, opts.Config.HomeDir, opts.Config.AgentHome, nil)
	}

	inWorkspaceRepo := func(checkCtx context.Context, dir string) bool {
		if opts.ResolveWorkspace == nil || strings.TrimSpace(dir) == "" {
			return false
		}
		res, err := opts.ResolveWorkspace(checkCtx, opts.Config, dir)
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

	shellOpts := ShellOptions{
		CWD:         cmdCWD,
		HomeDir:     opts.Config.HomeDir,
		AgentHome:   opts.Config.AgentHome,
		InWorkspace: inWorkspaceRepo,
	}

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
		if opts.Stderr != nil {
			_, _ = fmt.Fprintln(opts.Stderr, "agentctl hook fail-open (unsupported command field)")
		}
		return 0
	case input.Cmd != "":
		reason = InspectShellCommand(ctx, input.Cmd, shellOpts)
	default:
		return 0
	}

	if reason != "" {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "agentctl: blocked git hook bypass: %s\n", reason)
		}
		return 2
	}
	return 0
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
	default:
		return false
	}
}
