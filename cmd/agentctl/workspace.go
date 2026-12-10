package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/workspace"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	*s = append(*s, val)
	return nil
}

func runWorkspace(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	if len(args) == 0 {
		printWorkspaceUsage(ioCfg.stderr)
		return 2
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "-h", "--help", "help":
		printWorkspaceUsage(ioCfg.stdout)
		return 0
	case "init":
		return runWorkspaceInit(ctx, g, rest, ioCfg)
	case "join":
		return runWorkspaceJoin(ctx, g, rest, ioCfg)
	case "link":
		return runWorkspaceLink(ctx, g, rest, ioCfg)
	case "unlink":
		return runWorkspaceUnlink(ctx, g, rest, ioCfg)
	case "rm":
		return runWorkspaceRemove(ctx, g, rest, ioCfg)
	case "status":
		return runWorkspaceStatus(g, rest, ioCfg)
	default:
		_, _ = fmt.Fprintf(ioCfg.stderr, "unknown workspace command %q\n", sub)
		printWorkspaceUsage(ioCfg.stderr)
		return 2
	}
}

func runWorkspaceInit(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace init", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var pathOverride, remote, localRules, pushContext, issueTarget string
	var repoIDs stringSliceFlag
	var forceHooks bool
	fs.StringVar(&pathOverride, "path", "", "override workspace repository path")
	fs.StringVar(&remote, "remote", "", "optional origin remote URL")
	fs.Var(&repoIDs, "repo-id", "repository identity associated with workspace")
	fs.StringVar(&localRules, "local-rules", "", "override local rules markdown path")
	fs.StringVar(&pushContext, "push-context", "ask", "push grant: allow, ask, or deny")
	fs.StringVar(&issueTarget, "issue-target", "local", "issue grant: local, github, linear, or jira")
	fs.BoolVar(&forceHooks, "force-hooks", false, "replace existing core.hooksPath")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace init <id> [flags]")
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedPath, err := resolveCLIPath(pathOverride)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedLocal, err := resolveCLIPath(localRules)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	res, err := workspace.Init(ctx, workspace.InitOptions{
		AgentHome:   agentHome,
		HomeDir:     homeDir,
		ID:          fs.Arg(0),
		Path:        resolvedPath,
		Remote:      remote,
		RepoIDs:     repoIDs,
		LocalRules:  resolvedLocal,
		PushContext: pushContext,
		IssueTarget: issueTarget,
		ForceHooks:  forceHooks,
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(ioCfg.stdout, "initialized workspace %s at %s\n", res.Workspace.ID, res.Workspace.Path)
	printPlanHuman(ioCfg.stdout, res.Report.Actions, res.Report.Summary)
	if res.Report.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runWorkspaceJoin(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace join", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var pathOverride, localRules, pushContext, issueTarget string
	var repoIDs stringSliceFlag
	var forceHooks bool
	fs.StringVar(&pathOverride, "path", "", "override workspace repository path")
	fs.Var(&repoIDs, "repo-id", "repository identity associated with workspace")
	fs.StringVar(&localRules, "local-rules", "", "override local rules markdown path")
	fs.StringVar(&pushContext, "push-context", "ask", "push grant: allow, ask, or deny")
	fs.StringVar(&issueTarget, "issue-target", "local", "issue grant: local, github, linear, or jira")
	fs.BoolVar(&forceHooks, "force-hooks", false, "replace existing core.hooksPath")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace join <id> <remote> [flags]")
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedPath, err := resolveCLIPath(pathOverride)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedLocal, err := resolveCLIPath(localRules)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	res, err := workspace.Join(ctx, workspace.JoinOptions{
		AgentHome:   agentHome,
		HomeDir:     homeDir,
		ID:          fs.Arg(0),
		Remote:      fs.Arg(1),
		Path:        resolvedPath,
		RepoIDs:     repoIDs,
		LocalRules:  resolvedLocal,
		PushContext: pushContext,
		IssueTarget: issueTarget,
		ForceHooks:  forceHooks,
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(ioCfg.stdout, "joined workspace %s at %s\n", res.Workspace.ID, res.Workspace.Path)
	printPlanHuman(ioCfg.stdout, res.Report.Actions, res.Report.Summary)
	if res.Report.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runWorkspaceLink(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace link", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace link <id> <dir>")
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedRoot, err := resolveCLIPath(fs.Arg(1))
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	rep, err := workspace.Link(ctx, workspace.LinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        fs.Arg(0),
		CodeRoot:  resolvedRoot,
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	printPlanHuman(ioCfg.stdout, rep.Actions, rep.Summary)
	if rep.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runWorkspaceUnlink(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace unlink", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var force bool
	fs.BoolVar(&force, "force", false, "remove locally edited managed copies")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace unlink <id> <dir> [--force]")
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	resolvedRoot, err := resolveCLIPath(fs.Arg(1))
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	rep, err := workspace.Unlink(ctx, workspace.UnlinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        fs.Arg(0),
		CodeRoot:  resolvedRoot,
		Force:     force,
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	printPlanHuman(ioCfg.stdout, rep.Actions, rep.Summary)
	if rep.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runWorkspaceRemove(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace rm", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var force bool
	fs.BoolVar(&force, "force", false, "remove locally edited managed copies")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace rm <id> [--force]")
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	rep, err := workspace.Remove(ctx, workspace.RemoveOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        fs.Arg(0),
		Force:     force,
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	printPlanHuman(ioCfg.stdout, rep.Actions, rep.Summary)
	if rep.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runWorkspaceStatus(g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("workspace status", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "emit JSON output")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl workspace status [id] [--json]")
		return 2
	}

	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	var filterID string
	if fs.NArg() == 1 {
		filterID = fs.Arg(0)
	}
	statuses, err := workspace.Status(cfg, filterID)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if asJSON {
		if err := writeJSON(ioCfg.stdout, statuses); err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		return 0
	}

	if len(statuses) == 0 {
		_, _ = fmt.Fprintln(ioCfg.stdout, "no registered workspaces")
		return 0
	}
	for _, st := range statuses {
		state := "present"
		if !st.PathExists {
			state = "missing"
		}
		_, _ = fmt.Fprintf(
			ioCfg.stdout,
			"%s (%s) path=%s code_roots=%d skills=%d grants=%s/%s\n",
			st.ID, state, st.Path, len(st.CodeRoots), st.SkillCount, st.Grants.PushContext, st.Grants.IssueTarget,
		)
	}
	return 0
}

func printWorkspaceUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: agentctl workspace <command> [args]

Commands:
  init <id> [flags]           Create standalone workspace repo and register it
  join <id> <remote> [flags]  Clone workspace repo and register it
  link <id> <dir>             Attach a code root to workspace
  unlink <id> <dir> [--force] Detach code root and clean managed files
  rm <id> [--force]           Unregister workspace without deleting its repository
  status [id] [--json]        Show registered workspaces
`)
}

func resolveCLIPath(raw string) (string, error) {
	if raw == "" || raw == "~" || strings.HasPrefix(raw, "~/") ||
		raw == "$AGENT_HOME" || raw == "${AGENT_HOME}" ||
		strings.HasPrefix(raw, "$AGENT_HOME/") || strings.HasPrefix(raw, "${AGENT_HOME}/") ||
		filepath.IsAbs(raw) {
		return raw, nil
	}
	return filepath.Abs(raw)
}
