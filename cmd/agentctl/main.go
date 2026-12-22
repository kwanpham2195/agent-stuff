// Binary agentctl reconciles shared agent files, workspaces, hooks, and health checks.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
	"github.com/kwanpham2195/agent-stuff/internal/source"
)

var version = "dev"

type cliIO struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

type globalOpts struct {
	agentHome string
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], cliIO{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr})
	cancel()
	os.Exit(code)
}

func run(ctx context.Context, args []string, ioCfg cliIO) int {
	g, rest, err := extractGlobalFlags(args)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	if len(rest) == 0 {
		printRootUsage(ioCfg.stderr)
		return 2
	}

	sub := rest[0]
	subArgs := rest[1:]

	switch sub {
	case "-h", "--help", "help":
		printRootUsage(ioCfg.stdout)
		return 0
	case "-v", "--version", "version":
		_, _ = fmt.Fprintf(ioCfg.stdout, "agentctl %s\n", version)
		return 0
	case "setup":
		return runSyncAndApply(ctx, g, subArgs, true, ioCfg)
	case "update":
		return runSyncAndApply(ctx, g, subArgs, false, ioCfg)
	case "apply":
		return runApply(ctx, g, subArgs, ioCfg)
	case "diff":
		return runDiff(ctx, g, subArgs, ioCfg)
	case "doctor":
		return runDoctor(ctx, g, subArgs, ioCfg)
	case "workspace":
		return runWorkspace(ctx, g, subArgs, ioCfg)
	case "check":
		return runCheck(ctx, g, subArgs, ioCfg)
	case "hook":
		return runHook(ctx, g, subArgs, ioCfg)
	case "resolve":
		return runResolve(ctx, g, subArgs, ioCfg)
	case "review":
		return runReview(ctx, g, subArgs, ioCfg)
	default:
		_, _ = fmt.Fprintf(ioCfg.stderr, "unknown subcommand %q\n", sub)
		printRootUsage(ioCfg.stderr)
		return 2
	}
}

func extractGlobalFlags(args []string) (globalOpts, []string, error) {
	var g globalOpts
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if arg == "--agent-home" {
			if i+1 >= len(args) {
				return globalOpts{}, nil, errors.New("--agent-home requires a value")
			}
			g.agentHome = args[i+1]
			i++
			continue
		}
		if val, ok := strings.CutPrefix(arg, "--agent-home="); ok {
			g.agentHome = val
			continue
		}
		rest = append(rest, arg)
	}
	return g, rest, nil
}

// parseFlexibleFlags allows flags anywhere before or after positional arguments
// using standard flag.FlagSet definitions.
func parseFlexibleFlags(fs *flag.FlagSet, args []string) error {
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			posArgs = append(posArgs, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			flagArgs = append(flagArgs, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		type boolFlagger interface {
			IsBoolFlag() bool
		}
		if bf, ok := f.Value.(boolFlagger); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			flagArgs = append(flagArgs, args[i+1])
			i++
		}
	}
	return fs.Parse(append(flagArgs, posArgs...))
}

func loadConfig(g globalOpts) (config.Config, error) {
	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		return config.Config{}, err
	}
	return config.Load(agentHome, homeDir)
}

func runSyncAndApply(ctx context.Context, g globalOpts, args []string, isSetup bool, ioCfg cliIO) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var force, forceHooks, dryRun bool
	var cacheDir string
	fs.BoolVar(&force, "force", false, "overwrite locally edited managed copies")
	fs.BoolVar(&forceHooks, "force-hooks", false, "replace foreign git core.hooksPath on workspace repos")
	fs.BoolVar(&dryRun, "dry-run", false, "preview pending changes without writing files")
	fs.StringVar(&cacheDir, "cache-dir", "", "override source clone cache directory")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(ioCfg.stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if !dryRun {
		unlock, err := fsx.AcquireLock(ctx, config.LockPath(agentHome))
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		defer func() {
			_ = unlock()
		}()

		if isSetup {
			created, err := config.WriteDefaultConfigIfMissing(agentHome)
			if err != nil {
				_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
				return 2
			}
			if created {
				_, _ = fmt.Fprintf(ioCfg.stdout, "created %s\n", config.ConfigPath(agentHome))
			}
		}
	}

	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if !dryRun {
		syncRes, err := source.Sync(ctx, source.SyncOptions{
			CacheDir:   cacheDir,
			AgentHome:  cfg.AgentHome,
			SourceRepo: cfg.Home.SourceRepo,
			PinnedRef:  cfg.Home.PinnedRef,
		})
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			if errors.Is(err, source.ErrCollision) {
				return 1
			}
			return 2
		}
		_, _ = fmt.Fprintf(
			ioCfg.stdout,
			"synced %s (%s): written=%d unchanged=%d removed=%d\n",
			cfg.Home.PinnedRef, syncRes.CommitSHA, syncRes.Written, syncRes.Unchanged, syncRes.Removed,
		)
	}

	opts := reconcile.Options{Force: force, ForceHooks: forceHooks}
	plan, err := reconcile.BuildPlan(ctx, cfg, opts)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	if dryRun {
		printPlanHuman(ioCfg.stdout, plan.Actions, plan.Summary)
		if plan.Summary.HasDrift() || plan.Summary.HasConflicts() {
			return 1
		}
		return 0
	}

	rep, err := reconcile.Execute(ctx, plan, opts)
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

func runApply(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var force, forceHooks, dryRun bool
	fs.BoolVar(&force, "force", false, "overwrite locally edited managed copies")
	fs.BoolVar(&forceHooks, "force-hooks", false, "replace foreign git core.hooksPath on workspace repos")
	fs.BoolVar(&dryRun, "dry-run", false, "preview plan without modifying files")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(ioCfg.stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}

	agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if !dryRun {
		unlock, err := fsx.AcquireLock(ctx, config.LockPath(agentHome))
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		defer func() {
			_ = unlock()
		}()
	}

	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	opts := reconcile.Options{Force: force, ForceHooks: forceHooks}
	plan, err := reconcile.BuildPlan(ctx, cfg, opts)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}
	if dryRun {
		printPlanHuman(ioCfg.stdout, plan.Actions, plan.Summary)
		if plan.Summary.HasDrift() || plan.Summary.HasConflicts() {
			return 1
		}
		return 0
	}

	rep, err := reconcile.Execute(ctx, plan, opts)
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

func runDiff(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "emit JSON output")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(ioCfg.stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}

	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	plan, err := reconcile.BuildPlan(ctx, cfg, reconcile.Options{})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if asJSON {
		if err := writeJSON(ioCfg.stdout, plan); err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
	} else {
		printPlanHuman(ioCfg.stdout, plan.Actions, plan.Summary)
	}

	if plan.Summary.HasDrift() || plan.Summary.HasConflicts() {
		return 1
	}
	return 0
}

func runDoctor(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(ioCfg.stderr)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "emit JSON output")
	if err := parseFlexibleFlags(fs, args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(ioCfg.stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}

	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	rep, err := reconcile.RunDoctor(ctx, cfg, reconcile.Options{ListCodexHooks: harness.ListCodexHooks, BuildRevision: buildRevision()})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 2
	}

	if asJSON {
		if err := writeJSON(ioCfg.stdout, rep); err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
	} else {
		printDoctorHuman(ioCfg.stdout, rep)
	}

	if !rep.Healthy {
		return 1
	}
	return 0
}

var pseudoVersionRevision = regexp.MustCompile(`[-.]\d{14}-([0-9a-f]{12})(\+.*)?$`)

// buildRevision returns the commit this binary was built from, or "".
func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return revisionOf(info)
}

func revisionOf(info *debug.BuildInfo) string {
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	if m := pseudoVersionRevision.FindStringSubmatch(info.Main.Version); m != nil {
		return m[1]
	}
	return ""
}

func runHook(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	if len(args) < 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl hook <git|agent> ...")
		return 2
	}
	switch args[0] {
	case "git":
		noForward := false
		gitArgs := args[1:]
		for len(gitArgs) > 0 {
			if gitArgs[0] == "--no-forward" {
				noForward = true
				gitArgs = gitArgs[1:]
				continue
			}
			if gitArgs[0] == "--" {
				gitArgs = gitArgs[1:]
				break
			}
			break
		}
		if len(gitArgs) < 1 {
			_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl hook git [--no-forward] <event> [args...]")
			return 2
		}
		agentHome, homeDir, err := config.ResolvePaths(g.agentHome)
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 2
		}
		wd, _ := os.Getwd()
		runSync := func(syncCtx context.Context, cfg config.Config, opts reconcile.Options, targetDesc string) error {
			plan, err := reconcile.BuildPlan(syncCtx, cfg, opts)
			if err != nil {
				return err
			}
			rep, err := reconcile.Execute(syncCtx, plan, opts)
			if err != nil {
				return err
			}
			if rep.Summary.HasConflicts() {
				return fmt.Errorf("%d reconciliation conflicts in %s", rep.Summary.Conflict, targetDesc)
			}
			return nil
		}
		return hook.DispatchGit(ctx, hook.GitOptions{
			AgentHome: agentHome,
			HomeDir:   homeDir,
			WorkDir:   wd,
			Event:     gitArgs[0],
			Args:      gitArgs[1:],
			NoForward: noForward,
			Stdin:     ioCfg.stdin,
			Stdout:    ioCfg.stdout,
			Stderr:    ioCfg.stderr,
			SyncWorkspace: func(syncCtx context.Context, cfg config.Config, wsID config.WorkspaceID) error {
				return runSync(syncCtx, cfg, reconcile.Options{OnlyWorkspace: wsID}, "workspace "+string(wsID))
			},
			SyncCodeRoot: func(syncCtx context.Context, cfg config.Config, wsID config.WorkspaceID, codeRoot string) error {
				return runSync(syncCtx, cfg, reconcile.Options{OnlyWorkspace: wsID, OnlyCodeRoot: codeRoot}, codeRoot)
			},
			CheckStaged: func(hookCtx context.Context, topLevel string, _, hookStderr io.Writer) int {
				return runGitCheckFromHook(hookCtx, agentHome, homeDir, topLevel, check.ModeStaged, nil, hookStderr)
			},
			CheckPush: func(hookCtx context.Context, topLevel string, hookStdin io.Reader, _, hookStderr io.Writer) int {
				return runGitCheckFromHook(hookCtx, agentHome, homeDir, topLevel, check.ModePush, hookStdin, hookStderr)
			},
		})
	case "agent":
		if len(args) != 3 {
			_, _ = fmt.Fprintln(ioCfg.stderr, "usage: agentctl hook agent <claude|codex|antigravity> <session-start|pre-tool>")
			return 2
		}
		cfg, cfgErr := loadConfig(g)
		if cfgErr != nil {
			if agentHome, _, pathErr := config.ResolvePaths(g.agentHome); pathErr == nil {
				cfg.Hooks.PreToolOnFailure = config.PeekPreToolOnFailure(agentHome)
			}
		}
		return hook.DispatchAgent(ctx, hook.AgentOptions{
			Harness:          args[1],
			Event:            args[2],
			Config:           cfg,
			ConfigErr:        cfgErr,
			Stdin:            ioCfg.stdin,
			Stdout:           ioCfg.stdout,
			Stderr:           ioCfg.stderr,
			ResolveWorkspace: adaptWorkspaceResolver(),
		})
	default:
		_, _ = fmt.Fprintf(ioCfg.stderr, "unknown hook kind %q\n", args[0])
		return 2
	}
}

func printPlanHuman(w io.Writer, actions []reconcile.Action, summary reconcile.Summary) {
	for _, a := range actions {
		if a.Kind == reconcile.ActionKeep {
			continue
		}
		if a.Target != "" {
			_, _ = fmt.Fprintf(w, "%-11s %s -> %s (%s)\n", a.Kind, a.Path, a.Target, a.Reason)
		} else if a.Reason != "" {
			_, _ = fmt.Fprintf(w, "%-11s %s (%s)\n", a.Kind, a.Path, a.Reason)
		} else {
			_, _ = fmt.Fprintf(w, "%-11s %s\n", a.Kind, a.Path)
		}
	}
	_, _ = fmt.Fprintf(
		w,
		"summary: create=%d update=%d remove=%d keep=%d skip_tracked=%d conflict=%d\n",
		summary.Create, summary.Update, summary.Remove, summary.Keep, summary.SkipTracked, summary.Conflict,
	)
}

func printDoctorHuman(w io.Writer, rep reconcile.DoctorReport) {
	for _, c := range rep.Checks {
		_, _ = fmt.Fprintf(w, "[%-4s] %s\n", c.Status, c.Name)
		for _, f := range c.Findings {
			if f.Path != "" {
				_, _ = fmt.Fprintf(w, "  %s: %s: %s\n", f.Severity, f.Path, f.Message)
			} else {
				_, _ = fmt.Fprintf(w, "  %s: %s\n", f.Severity, f.Message)
			}
		}
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printRootUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: agentctl [--agent-home DIR] <command> [flags]

Commands:
  setup [--force] [--force-hooks] [--dry-run]   Seed config.toml, sync public files, run apply
  update [--force] [--force-hooks] [--dry-run]  Pull pinned ref, sync files, run apply
  apply [--dry-run] [--force] [--force-hooks]   Reconcile global harnesses, hooks, and code roots
  diff [--json]                                 Show pending reconciler actions without writes
  doctor [--json]                               Run read-only health checks
  workspace <init|join|link|unlink|rm|status>   Manage workspaces and code roots
  check [--staged|--push|--all|--skills]        Run safety, frontmatter, and skill checks
  resolve [dir] [--json]                        Resolve directory to owning workspace
  hook <git|agent> ...                          Dispatch Git shims or harness agent hooks
  review <grant|status|rev> ...                 Grant, show or fingerprint review rounds
  version                                       Print agentctl version
`)
}
