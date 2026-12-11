package hook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

// GitOptions configures DispatchGit execution for one Git hook invocation.
type GitOptions struct {
	AgentHome     string
	HomeDir       string
	WorkDir       string
	Event         string
	Args          []string
	NoForward     bool
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	SyncWorkspace func(ctx context.Context, cfg config.Config, wsID config.WorkspaceID) error
	SyncCodeRoot  func(ctx context.Context, cfg config.Config, wsID config.WorkspaceID, codeRoot string) error
	CheckStaged   func(ctx context.Context, topLevel string, stdout, stderr io.Writer) int
	CheckPush     func(ctx context.Context, topLevel string, stdin io.Reader, stdout, stderr io.Writer) int
}

// DispatchGit handles a workspace Git hook event and chains any repo-local
// .git/hooks/<event> executable while forwarding stdin and preserving exit codes.
func DispatchGit(ctx context.Context, opts GitOptions) int {
	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	if !IsManagedGitEvent(opts.Event) {
		_, _ = fmt.Fprintf(stderr, "unsupported git hook event: %s\n", opts.Event)
		return 2
	}

	workDir := opts.WorkDir
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "resolve working directory: %v\n", err)
			return hookErrorCode(opts.Event)
		}
	}

	info, inRepo, err := gitx.RepoInfo(ctx, workDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "inspect git repo for hook %s: %v\n", opts.Event, err)
		return hookErrorCode(opts.Event)
	}

	forwardStdin := opts.Stdin
	var pushUpdates []byte
	if opts.Event == "pre-push" {
		if opts.Stdin != nil {
			rawUpdates, err := io.ReadAll(opts.Stdin)
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "read pre-push stdin: %v\n", err)
				return 1
			}
			pushUpdates = rawUpdates
		}
		forwardStdin = bytes.NewReader(pushUpdates)
	}

	switch opts.Event {
	case "pre-commit":
		if inRepo && opts.CheckStaged != nil {
			if code := opts.CheckStaged(ctx, info.TopLevel, stdout, stderr); code != 0 {
				return code
			}
		}
	case "pre-push":
		if inRepo && opts.CheckPush != nil {
			if code := opts.CheckPush(ctx, info.TopLevel, bytes.NewReader(pushUpdates), stdout, stderr); code != 0 {
				return code
			}
		}
	case "post-merge", "post-checkout", "post-rewrite":
		if inRepo && (opts.SyncWorkspace != nil || opts.SyncCodeRoot != nil) {
			syncFromPostHook(ctx, opts, info, stderr)
		}
	}

	if !inRepo || opts.NoForward {
		return 0
	}

	code, err := forwardRepoLocalHook(ctx, info.CommonDir, opts.AgentHome, opts.Event, workDir, opts.Args, forwardStdin, stdout, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "forward repo hook %s: %v\n", opts.Event, err)
		return hookErrorCode(opts.Event)
	}
	return code
}

func hookErrorCode(event string) int {
	if isFailClosedEvent(event) {
		return 1
	}
	return 0
}

type codeRootSyncTarget struct {
	wsID config.WorkspaceID
	dir  string
}

func isNewCheckoutArgs(args []string) bool {
	if len(args) < 3 || args[2] != "1" {
		return false
	}
	return len(args[0]) >= 40 && strings.Trim(args[0], "0") == ""
}

func syncFromPostHook(ctx context.Context, opts GitOptions, info gitx.Info, stderr io.Writer) {
	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s warning: load config: %v\n", opts.Event, err)
		return
	}

	var matchedWS config.WorkspaceID
	for _, id := range slices.Sorted(maps.Keys(cfg.Workspaces)) {
		ws := cfg.Workspaces[id]
		canonWS, err := fsx.CanonicalizePath(ws.Path)
		if err != nil {
			continue
		}
		if canonWS == info.TopLevel {
			matchedWS = id
			break
		}
	}

	cleanCtx := gitx.WithCleanRepoEnv(ctx)

	if matchedWS != "" {
		if opts.SyncWorkspace == nil {
			return
		}
		runWithConfigLock(ctx, cfg.AgentHome, opts.Event, stderr, func() {
			if err := opts.SyncWorkspace(cleanCtx, cfg, matchedWS); err != nil {
				_, _ = fmt.Fprintf(stderr, "agentctl %s warning: sync workspace %s: %v\n", opts.Event, matchedWS, err)
			}
		})
		return
	}

	if opts.Event != "post-checkout" || opts.SyncCodeRoot == nil || !isNewCheckoutArgs(opts.Args) {
		return
	}

	var targets []codeRootSyncTarget
	seen := make(map[codeRootSyncTarget]bool)
	for _, id := range slices.Sorted(maps.Keys(cfg.Workspaces)) {
		ws := cfg.Workspaces[id]
		for _, root := range ws.CodeRoots {
			rootInfo, ok, err := gitx.RepoInfo(cleanCtx, root)
			if err != nil || !ok || rootInfo.CommonDir != info.CommonDir {
				continue
			}
			rel, err := filepath.Rel(rootInfo.TopLevel, root)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			targetDir := info.TopLevel
			if rel != "." {
				targetDir = filepath.Join(info.TopLevel, rel)
			}
			if canon, err := fsx.CanonicalizePath(targetDir); err == nil {
				targetDir = canon
			} else {
				targetDir = filepath.Clean(targetDir)
			}
			dirInfo, err := os.Stat(targetDir)
			if err != nil || !dirInfo.IsDir() {
				continue
			}
			target := codeRootSyncTarget{wsID: id, dir: targetDir}
			if seen[target] {
				continue
			}
			seen[target] = true
			targets = append(targets, target)
		}
	}

	if len(targets) == 0 {
		return
	}

	runWithConfigLock(ctx, cfg.AgentHome, opts.Event, stderr, func() {
		for _, t := range targets {
			if err := opts.SyncCodeRoot(cleanCtx, cfg, t.wsID, t.dir); err != nil {
				_, _ = fmt.Fprintf(stderr, "agentctl %s warning: sync code root %s (%s): %v\n", opts.Event, t.dir, t.wsID, err)
			}
		}
	})
}

func runWithConfigLock(ctx context.Context, agentHome, event string, stderr io.Writer, fn func()) {
	unlock, err := fsx.AcquireLock(ctx, config.LockPath(agentHome))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s warning: lock workspace sync: %v\n", event, err)
		return
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			_, _ = fmt.Fprintf(stderr, "agentctl %s warning: unlock: %v\n", event, unlockErr)
		}
	}()
	fn()
}

func forwardRepoLocalHook(
	ctx context.Context,
	commonDir, agentHome, event, workDir string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, error) {
	repoHook := filepath.Join(commonDir, "hooks", event)
	repoInfo, err := os.Stat(repoHook)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if repoInfo.IsDir() || repoInfo.Mode().Perm()&0o111 == 0 {
		return 0, nil
	}

	if agentHome != "" {
		sharedHook := filepath.Join(config.HooksDir(agentHome), event)
		if sharedInfo, err := os.Stat(sharedHook); err == nil && os.SameFile(repoInfo, sharedInfo) {
			return 0, nil
		}
	}

	cmd := exec.CommandContext(ctx, repoHook, args...)
	cmd.Dir = workDir
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
