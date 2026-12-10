package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

func runCheck(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fsFlags := flag.NewFlagSet("check", flag.ContinueOnError)
	fsFlags.SetOutput(ioCfg.stderr)
	var staged, push, all, skills, asJSON bool
	var wsFlag string
	fsFlags.BoolVar(&staged, "staged", false, "check staged Git blobs")
	fsFlags.BoolVar(&push, "push", false, "check outgoing commits from ref updates on stdin")
	fsFlags.BoolVar(&all, "all", false, "check tracked files in the working tree")
	fsFlags.BoolVar(&skills, "skills", false, "lint skill bundles in a directory or staged snapshot")
	fsFlags.StringVar(&wsFlag, "workspace", "", "override workspace ID for workspace checks")
	fsFlags.BoolVar(&asJSON, "json", false, "emit JSON output")
	if err := parseFlexibleFlags(fsFlags, args); err != nil {
		return 2
	}

	if err := validateCheckFlags(staged, push, all, skills, fsFlags.Args()); err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	var overrideWS config.WorkspaceID
	if wsFlag != "" {
		overrideWS, err = config.ParseWorkspaceID(wsFlag)
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
	}

	globalSkills, err := loadGlobalSkillSet(cfg.AgentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	wd, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: resolve working directory: %v\n", err)
		return 2
	}

	var rep check.Report
	switch {
	case skills && !staged:
		skillsDir, err := resolveSkillsCheckDir(ctx, wd, cfg.HomeDir, cfg.AgentHome, fsFlags.Args())
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		wsID := matchWorkspaceForDir(cfg, filepath.Dir(skillsDir), overrideWS)
		if wsID == "" {
			if raw, readErr := os.ReadFile(filepath.Join(filepath.Dir(skillsDir), "AGENTS.md")); readErr == nil {
				wsID = check.DetectWorkspaceIDFromAgents(raw)
			}
		}
		findings, err := check.CheckSkills(ctx, check.NewDirSkillTree(skillsDir), check.SkillsOptions{
			WorkspaceID:  wsID,
			GlobalSkills: globalSkills,
		})
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		rep = buildSkillsReport(findings)
	case skills && staged:
		snap, err := gitx.LoadStagedSnapshot(ctx, wd, cfg.Check.MaxBlobBytes)
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		wsID := matchWorkspaceForDir(cfg, snap.RepoRoot, overrideWS)
		if wsID == "" {
			if data, ok, _ := snap.ReadIndexBlob(ctx, "AGENTS.md"); ok {
				wsID = check.DetectWorkspaceIDFromAgents(data)
			}
		}
		findings, err := check.CheckSkills(ctx, check.NewSnapshotSkillTree(snap, "skills"), check.SkillsOptions{
			WorkspaceID:  wsID,
			GlobalSkills: globalSkills,
		})
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		rep = buildSkillsReport(findings)
	default:
		var snap *gitx.Snapshot
		var mode check.Mode
		switch {
		case staged:
			mode = check.ModeStaged
			snap, err = gitx.LoadStagedSnapshot(ctx, wd, cfg.Check.MaxBlobBytes)
		case push:
			mode = check.ModePush
			snap, err = gitx.LoadPushSnapshot(ctx, wd, ioCfg.stdin, cfg.Check.MaxBlobBytes)
		case all:
			mode = check.ModeAll
			snap, err = gitx.LoadAllSnapshot(ctx, wd, cfg.Check.MaxBlobBytes)
		default:
			mode = check.ModePaths
			snap, err = gitx.LoadPathsSnapshot(ctx, wd, fsFlags.Args(), cfg.Check.MaxBlobBytes)
		}
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		wsID := matchWorkspaceForDir(cfg, snap.RepoRoot, overrideWS)
		rep, err = check.Run(ctx, snap, check.Request{
			WorkspaceID:  wsID,
			Mode:         mode,
			GlobalSkills: globalSkills,
			Config:       cfg.Check,
			WorkDir:      wd,
		})
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
	}

	if asJSON {
		if err := writeJSON(ioCfg.stdout, rep); err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
	} else if len(rep.Findings) == 0 {
		_, _ = fmt.Fprintf(ioCfg.stdout, "check (%s): ok\n", rep.Mode)
	} else {
		printCheckFindings(ioCfg.stdout, rep.Findings)
	}

	if !rep.Passed {
		return 1
	}
	return 0
}

func validateCheckFlags(staged, push, all, skills bool, posArgs []string) error {
	if push && (staged || all || skills) {
		return errors.New("--push cannot be combined with other mode flags")
	}
	if all && (staged || push || skills) {
		return errors.New("--all cannot be combined with other mode flags")
	}
	if staged && skills && len(posArgs) > 0 {
		return errors.New("--staged --skills takes no positional path arguments")
	}
	if (staged || push || all) && len(posArgs) > 0 {
		return errors.New("positional paths cannot be combined with --staged, --push, or --all")
	}
	if skills && !staged && len(posArgs) > 1 {
		return errors.New("--skills accepts at most one directory argument")
	}
	if !staged && !push && !all && !skills && len(posArgs) == 0 {
		return errors.New("specify --staged, --push, --all, --skills [dir], or explicit file paths")
	}
	return nil
}

func resolveSkillsCheckDir(ctx context.Context, wd, homeDir, agentHome string, posArgs []string) (string, error) {
	if len(posArgs) == 1 {
		raw := posArgs[0]
		expanded, err := fsx.ExpandPath(raw, homeDir, agentHome)
		if err == nil {
			raw = expanded
		}
		if !filepath.IsAbs(raw) {
			raw = filepath.Join(wd, raw)
		}
		canon, err := fsx.CanonicalizePath(raw)
		if err != nil {
			return "", fmt.Errorf("resolve skills path %s: %w", posArgs[0], err)
		}
		info, err := os.Stat(canon)
		if err != nil {
			return "", fmt.Errorf("stat skills path %s: %w", canon, err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("skills path %s is not a directory", canon)
		}
		return canon, nil
	}

	localSkills := filepath.Join(wd, "skills")
	if info, err := os.Stat(localSkills); err == nil && info.IsDir() {
		return fsx.CanonicalizePath(localSkills)
	}
	if info, inRepo, err := gitx.RepoInfo(ctx, wd); err == nil && inRepo {
		repoSkills := filepath.Join(info.TopLevel, "skills")
		if st, sErr := os.Stat(repoSkills); sErr == nil && st.IsDir() {
			return fsx.CanonicalizePath(repoSkills)
		}
	}
	return "", fmt.Errorf("no skills directory found from %s (pass a directory argument)", wd)
}

func buildSkillsReport(findings []check.Finding) check.Report {
	passed := true
	for i := range findings {
		findings[i].Path = check.RedactPath(findings[i].Path)
		if findings[i].Severity == check.SeverityError {
			passed = false
		}
	}
	return check.Report{
		Mode:     check.ModeSkills,
		Passed:   passed,
		Findings: findings,
	}
}

func matchWorkspaceForDir(cfg config.Config, dir string, override config.WorkspaceID) config.WorkspaceID {
	if override != "" {
		return override
	}
	canonDir, err := fsx.CanonicalizePath(dir)
	if err != nil {
		return ""
	}
	for id, ws := range cfg.Workspaces {
		canonWS, err := fsx.CanonicalizePath(ws.Path)
		if err != nil {
			continue
		}
		if canonDir == canonWS || canonDir == filepath.Join(canonWS, "skills") {
			return id
		}
	}
	return ""
}

func loadGlobalSkillSet(agentHome string) (map[string]struct{}, error) {
	if _, err := os.Stat(agentHome); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	m, err := harness.ListGlobalSkills(agentHome)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(m))
	for k := range m {
		out[k] = struct{}{}
	}
	return out, nil
}

func printCheckFindings(w io.Writer, findings []check.Finding) {
	for _, f := range findings {
		if f.Line > 0 {
			_, _ = fmt.Fprintf(w, "%s: %s:%d: [%s/%s] %s\n", f.Severity, f.Path, f.Line, f.Checker, f.Rule, f.Message)
		} else {
			_, _ = fmt.Fprintf(w, "%s: %s: [%s/%s] %s\n", f.Severity, f.Path, f.Checker, f.Rule, f.Message)
		}
	}
}

func runGitCheckFromHook(
	ctx context.Context,
	agentHome, homeDir, topLevel string,
	mode check.Mode,
	stdin io.Reader,
	stderr io.Writer,
) int {
	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s error: load config: %v\n", mode, err)
		return 2
	}
	globalSkills, err := loadGlobalSkillSet(cfg.AgentHome)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s error: list global skills: %v\n", mode, err)
		return 2
	}
	wsID := matchWorkspaceForDir(cfg, topLevel, "")

	var snap *gitx.Snapshot
	switch mode {
	case check.ModeStaged:
		snap, err = gitx.LoadStagedSnapshot(ctx, topLevel, cfg.Check.MaxBlobBytes)
	case check.ModePush:
		snap, err = gitx.LoadPushSnapshot(ctx, topLevel, stdin, cfg.Check.MaxBlobBytes)
	default:
		_, _ = fmt.Fprintf(stderr, "agentctl hook error: unsupported check mode %q\n", mode)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s error: %v\n", mode, err)
		return 2
	}

	rep, err := check.Run(ctx, snap, check.Request{
		WorkspaceID:  wsID,
		Mode:         mode,
		GlobalSkills: globalSkills,
		Config:       cfg.Check,
		WorkDir:      topLevel,
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s error: %v\n", mode, err)
		return 2
	}

	if len(rep.Findings) > 0 {
		printCheckFindings(stderr, rep.Findings)
	}
	if !rep.Passed {
		return 1
	}
	return 0
}
