package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/workspace"
)

func runResolve(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fsFlags := flag.NewFlagSet("resolve", flag.ContinueOnError)
	fsFlags.SetOutput(ioCfg.stderr)
	var asJSON bool
	fsFlags.BoolVar(&asJSON, "json", false, "emit JSON output")
	if err := parseFlexibleFlags(fsFlags, args); err != nil {
		return 2
	}

	pos := fsFlags.Args()
	if len(pos) > 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl resolve [dir] [--json]")
		return 2
	}

	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	targetDir, err := resolveTargetDirArg(pos, cfg.HomeDir, cfg.AgentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	res, err := workspace.Resolve(ctx, cfg, targetDir)
	if err != nil {
		if errors.Is(err, workspace.ErrNoWorkspaceMatch) {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if asJSON {
		if err := writeJSON(ioCfg.stdout, res); err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: write json: %v\n", err)
			return 2
		}
		return 0
	}

	matchedDisp := res.MatchedRoot
	if strings.HasPrefix(matchedDisp, "/") {
		matchedDisp = harness.DisplayPath(matchedDisp, cfg.HomeDir)
	}
	_, _ = fmt.Fprintf(ioCfg.stdout, "workspace: %s\n", res.WorkspaceID)
	_, _ = fmt.Fprintf(ioCfg.stdout, "workspace_dir: %s\n", harness.DisplayPath(res.WorkspaceDir, cfg.HomeDir))
	_, _ = fmt.Fprintf(ioCfg.stdout, "match_kind: %s\n", res.MatchKind)
	if matchedDisp != "" {
		_, _ = fmt.Fprintf(ioCfg.stdout, "matched_root: %s\n", matchedDisp)
	}
	_, _ = fmt.Fprintf(ioCfg.stdout, "grants: push_context=%s issue_target=%s\n", res.Grants.PushContext, res.Grants.IssueTarget)
	return 0
}

func resolveTargetDirArg(pos []string, homeDir, agentHome string) (string, error) {
	if len(pos) == 0 || pos[0] == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
		return wd, nil
	}
	raw := pos[0]
	if raw == "~" || strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, "$AGENT_HOME") || strings.HasPrefix(raw, "${AGENT_HOME}") {
		return fsx.ExpandPath(raw, homeDir, agentHome)
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", raw, err)
	}
	return abs, nil
}

func adaptWorkspaceResolver() hook.ResolveWorkspaceFunc {
	return func(ctx context.Context, cfg config.Config, dir string) (hook.ResolvedWorkspace, error) {
		res, err := workspace.Resolve(ctx, cfg, dir)
		if err != nil {
			switch {
			case errors.Is(err, workspace.ErrNoWorkspaceMatch):
				return hook.ResolvedWorkspace{}, hook.ErrNoWorkspaceMatch
			case errors.Is(err, workspace.ErrAmbiguousMatch):
				return hook.ResolvedWorkspace{}, fmt.Errorf("%w: %v", hook.ErrAmbiguousWorkspace, err)
			default:
				return hook.ResolvedWorkspace{}, err
			}
		}
		return hook.ResolvedWorkspace{
			WorkspaceID:  res.WorkspaceID,
			WorkspaceDir: res.WorkspaceDir,
			MatchKind:    res.MatchKind,
			MatchedRoot:  res.MatchedRoot,
			LocalRules:   res.LocalRules,
			PushContext:  res.Grants.PushContext,
			IssueTarget:  res.Grants.IssueTarget,
		}, nil
	}
}
