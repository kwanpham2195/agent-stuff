package hook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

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
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	SyncWorkspace func(ctx context.Context, cfg config.Config, wsID config.WorkspaceID) error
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
		if inRepo && opts.SyncWorkspace != nil {
			syncWorkspaceFromHook(ctx, opts, info.TopLevel, stderr)
		}
	}

	if !inRepo {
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

func syncWorkspaceFromHook(ctx context.Context, opts GitOptions, topLevel string, stderr io.Writer) {
	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s warning: load config: %v\n", opts.Event, err)
		return
	}

	var matched config.WorkspaceID
	for id, ws := range cfg.Workspaces {
		canonWS, err := fsx.CanonicalizePath(ws.Path)
		if err != nil {
			continue
		}
		if canonWS == topLevel {
			matched = id
			break
		}
	}
	if matched == "" {
		return
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(cfg.AgentHome))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s warning: lock workspace sync: %v\n", opts.Event, err)
		return
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			_, _ = fmt.Fprintf(stderr, "agentctl %s warning: unlock: %v\n", opts.Event, unlockErr)
		}
	}()

	if err := opts.SyncWorkspace(ctx, cfg, matched); err != nil {
		_, _ = fmt.Fprintf(stderr, "agentctl %s warning: sync workspace %s: %v\n", opts.Event, matched, err)
	}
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
