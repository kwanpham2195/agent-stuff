package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/review"
	"github.com/kwanpham2195/agent-stuff/internal/workspace"
)

const reviewUsage = `usage:
  agentctl review grant <work-id> <target> --quote "<user's words>"
  agentctl review status <work-id>
  agentctl review rev <file>`

func runReview(ctx context.Context, g globalOpts, args []string, ioCfg cliIO) int {
	if len(args) < 1 {
		_, _ = fmt.Fprintln(ioCfg.stderr, reviewUsage)
		return 2
	}
	switch args[0] {
	case "rev":
		if len(args) != 2 {
			_, _ = fmt.Fprintln(ioCfg.stderr, reviewUsage)
			return 2
		}
		rev, err := review.FileRev(args[1])
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintln(ioCfg.stdout, rev)
		return 0
	case "grant", "status":
	default:
		_, _ = fmt.Fprintf(ioCfg.stderr, "unknown review command %q\n%s\n", args[0], reviewUsage)
		return 2
	}

	fsFlags := flag.NewFlagSet("review "+args[0], flag.ContinueOnError)
	fsFlags.SetOutput(ioCfg.stderr)
	var quote string
	if args[0] == "grant" {
		fsFlags.StringVar(&quote, "quote", "", "the user's words approving one more round")
	}
	if err := parseFlexibleFlags(fsFlags, args[1:]); err != nil {
		return 2
	}
	pos := fsFlags.Args()
	if (args[0] == "grant" && len(pos) != 2) || (args[0] == "status" && len(pos) != 1) {
		_, _ = fmt.Fprintln(ioCfg.stderr, reviewUsage)
		return 2
	}
	workID := pos[0]

	path, code := reviewStorePath(ctx, g, workID, ioCfg)
	if code != 0 {
		return code
	}
	if args[0] == "status" {
		f, err := review.Read(path)
		if err != nil {
			_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
			return 1
		}
		printReviewStatus(ioCfg, workID, f)
		return 0
	}

	target := pos[1]
	err := review.Update(ctx, path, func(f *review.File) error {
		f.Work = workID
		return review.AddGrant(f, target, quote, time.Now())
	})
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(ioCfg.stdout, "granted one more review round for %s %s\n", workID, target)
	return 0
}

// reviewStorePath resolves the current directory to its workspace and returns the
// store path for workID, which must name an existing work item there.
func reviewStorePath(ctx context.Context, g globalOpts, workID string, ioCfg cliIO) (string, int) {
	cfg, err := loadConfig(g)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return "", 2
	}
	wd, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: resolve working directory: %v\n", err)
		return "", 2
	}
	res, err := workspace.Resolve(ctx, cfg, wd)
	if err != nil {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: %v\n", err)
		return "", 1
	}
	if !review.ValidWorkID(workID) {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: invalid work id %q\n", workID)
		return "", 2
	}
	if info, statErr := os.Stat(filepath.Join(res.WorkspaceDir, "work", workID)); statErr != nil || !info.IsDir() {
		_, _ = fmt.Fprintf(ioCfg.stderr, "error: work item %q not found in workspace %s\n", workID, res.WorkspaceID)
		return "", 1
	}
	return review.WorkPath(review.Dir(cfg.AgentHome, res.WorkspaceID), workID), 0
}

func printReviewStatus(ioCfg cliIO, workID string, f *review.File) {
	if len(f.Targets) == 0 {
		_, _ = fmt.Fprintf(ioCfg.stdout, "%s: no reviews recorded\n", workID)
		return
	}
	names := make([]string, 0, len(f.Targets))
	for name := range f.Targets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t := f.Targets[name]
		if t == nil {
			continue
		}
		_, _ = fmt.Fprintf(ioCfg.stdout, "%s %s: %d of %d rounds\n", workID, name, len(t.Rounds), t.Limit(true))
		for i, r := range t.Rounds {
			rev := r.Rev
			if rev == "" {
				rev = "(no rev)"
			}
			_, _ = fmt.Fprintf(ioCfg.stdout, "  round %d: rev %s, %d launches\n", i+1, rev, len(r.Launches))
		}
		for _, gr := range t.Grants {
			_, _ = fmt.Fprintf(ioCfg.stdout, "  grant %s: %q\n", gr.At.Format(time.RFC3339), gr.Quote)
		}
	}
}
