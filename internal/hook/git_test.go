package hook_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestRenderGitShimFallbackPathAndMissingBinary(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	fakeBinDir := filepath.Join(tmp, "custom bin")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("mkdir fakeBinDir: %v", err)
	}
	fakeBin := filepath.Join(fakeBinDir, "agentctl")
	binScript := "#!/bin/sh\nprintf 'called:%s\\n' \"$*\"\n"
	if err := os.WriteFile(fakeBin, []byte(binScript), 0o755); err != nil {
		t.Fatalf("write fakeBin: %v", err)
	}

	shimPath := filepath.Join(tmp, "pre-commit")
	shimContent := hook.RenderGitShim("pre-commit", fakeBin)
	if !hook.HasGitShimMarker(shimContent) {
		t.Fatal("RenderGitShim missing marker")
	}
	if err := os.WriteFile(shimPath, shimContent, 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}

	cmd := exec.CommandContext(t.Context(), shimPath, "--extra")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shim with PATH=/usr/bin:/bin failed: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "called:hook git pre-commit --extra" {
		t.Errorf("shim output = %q, want %q", strings.TrimSpace(string(out)), "called:hook git pre-commit --extra")
	}

	// Missing binary must fail closed on pre-commit and pre-push, and fail open on post-merge.
	for _, tc := range []struct {
		event    string
		wantCode int
	}{
		{event: "pre-commit", wantCode: 1},
		{event: "pre-push", wantCode: 1},
		{event: "post-merge", wantCode: 0},
	} {
		missingShim := filepath.Join(tmp, tc.event+"-missing")
		if err := os.WriteFile(missingShim, hook.RenderGitShim(tc.event, filepath.Join(tmp, "absent-agentctl")), 0o755); err != nil {
			t.Fatalf("write %s: %v", missingShim, err)
		}
		c := exec.CommandContext(t.Context(), missingShim)
		c.Env = []string{"PATH=/usr/bin:/bin"}
		err := c.Run()
		gotCode := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				gotCode = exitErr.ExitCode()
			} else {
				t.Fatalf("%s unexpected run err: %v", tc.event, err)
			}
		}
		if gotCode != tc.wantCode {
			t.Errorf("missing binary %s exit code = %d, want %d", tc.event, gotCode, tc.wantCode)
		}
	}
}

func TestDispatchGitForwardsStdinExitCodeAndPostMergeSync(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	runGit(t, filepath.Dir(wsDir), "init", wsDir)

	canonAgent, _ := fsx.CanonicalizePath(agentHome)
	canonWS, _ := fsx.CanonicalizePath(wsDir)
	if err := config.SaveWorkspaces(canonAgent, map[config.WorkspaceID]config.WorkspaceConfig{
		"demo": {ID: "demo", Path: canonWS},
	}); err != nil {
		t.Fatalf("SaveWorkspaces: %v", err)
	}

	// Repo-local pre-push hook verifies stdin is forwarded and non-zero exit code preserved.
	prePushHook := filepath.Join(wsDir, ".git", "hooks", "pre-push")
	if err := os.MkdirAll(filepath.Dir(prePushHook), 0o755); err != nil {
		t.Fatalf("mkdir hooks: %v", err)
	}
	hookScript := "#!/bin/sh\nin=$(cat)\nprintf 'stdin=%s args=%s\\n' \"$in\" \"$*\"\nexit 7\n"
	if err := os.WriteFile(prePushHook, []byte(hookScript), 0o755); err != nil {
		t.Fatalf("write pre-push hook: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWS,
		Event:     "pre-push",
		Args:      []string{"origin", "git@example:repo"},
		Stdin:     strings.NewReader("refs/heads/main 111 refs/heads/main 000\n"),
		Stdout:    &stdout,
		Stderr:    &stderr,
	})
	if code != 7 {
		t.Fatalf("DispatchGit(pre-push) code = %d, want 7 (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "stdin=refs/heads/main 111 refs/heads/main 000") ||
		!strings.Contains(stdout.String(), "args=origin git@example:repo") {
		t.Errorf("forwarded output unexpected: %q", stdout.String())
	}

	// post-merge / post-checkout / post-rewrite trigger workspace sync callback.
	for _, ev := range []string{"post-merge", "post-checkout", "post-rewrite"} {
		var synced []config.WorkspaceID
		stderr.Reset()
		code := hook.DispatchGit(t.Context(), hook.GitOptions{
			AgentHome: canonAgent,
			HomeDir:   homeDir,
			WorkDir:   canonWS,
			Event:     ev,
			Stdout:    &stdout,
			Stderr:    &stderr,
			SyncWorkspace: func(_ context.Context, _ config.Config, wsID config.WorkspaceID) error {
				synced = append(synced, wsID)
				return nil
			},
		})
		if code != 0 {
			t.Errorf("DispatchGit(%s) code = %d, want 0 (stderr=%s)", ev, code, stderr.String())
		}
		if len(synced) != 1 || synced[0] != "demo" {
			t.Errorf("DispatchGit(%s) synced = %v, want [demo]", ev, synced)
		}
	}
}

func TestDispatchGitPreCommitAndPrePushCallbacksBlockBeforeLocalHookAndForwardStdin(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	if err := os.MkdirAll(filepath.Join(wsDir, ".git", "hooks"), 0o755); err != nil {
		t.Fatalf("mkdir hooks: %v", err)
	}
	runGit(t, filepath.Dir(wsDir), "init", wsDir)

	canonAgent, _ := fsx.CanonicalizePath(agentHome)
	canonWS, _ := fsx.CanonicalizePath(wsDir)
	marker := filepath.Join(tmp, "local-ran")

	for _, ev := range []string{"pre-commit", "pre-push"} {
		hookPath := filepath.Join(wsDir, ".git", "hooks", ev)
		script := "#!/bin/sh\nin=$(cat)\nprintf '%s:%s' '" + ev + "' \"$in\" > '" + marker + "'\nexit 9\n"
		if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
			t.Fatalf("write local %s hook: %v", ev, err)
		}
	}

	// Failing CheckStaged stops before repo-local pre-commit runs.
	var stdout, stderr bytes.Buffer
	code := hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWS,
		Event:     "pre-commit",
		Stdout:    &stdout,
		Stderr:    &stderr,
		CheckStaged: func(_ context.Context, top string, _, se io.Writer) int {
			if top != canonWS {
				t.Errorf("CheckStaged top = %q, want %q", top, canonWS)
			}
			_, _ = se.Write([]byte("staged check failed\n"))
			return 1
		},
	})
	if code != 1 {
		t.Fatalf("DispatchGit failing pre-commit code = %d, want 1", code)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repo-local pre-commit ran despite failing CheckStaged")
	}

	// Passing CheckStaged forwards to repo-local pre-commit and returns its exit code (9).
	code = hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWS,
		Event:     "pre-commit",
		Stdout:    &stdout,
		Stderr:    &stderr,
		CheckStaged: func(_ context.Context, _ string, _, _ io.Writer) int {
			return 0
		},
	})
	if code != 9 {
		t.Fatalf("DispatchGit passing pre-commit code = %d, want 9", code)
	}
	_ = os.Remove(marker)

	// Failing CheckPush reads stdin and stops before repo-local pre-push runs.
	pushPayload := "refs/heads/main 111 refs/heads/main 000\n"
	code = hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWS,
		Event:     "pre-push",
		Stdin:     strings.NewReader(pushPayload),
		Stdout:    &stdout,
		Stderr:    &stderr,
		CheckPush: func(_ context.Context, top string, stdin io.Reader, _, _ io.Writer) int {
			if top != canonWS {
				t.Errorf("CheckPush top = %q, want %q", top, canonWS)
			}
			got, _ := io.ReadAll(stdin)
			if string(got) != pushPayload {
				t.Errorf("CheckPush stdin = %q, want %q", got, pushPayload)
			}
			return 1
		},
	})
	if code != 1 {
		t.Fatalf("DispatchGit failing pre-push code = %d, want 1", code)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repo-local pre-push ran despite failing CheckPush")
	}

	// Passing CheckPush still forwards identical stdin to repo-local pre-push.
	code = hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWS,
		Event:     "pre-push",
		Stdin:     strings.NewReader(pushPayload),
		Stdout:    &stdout,
		Stderr:    &stderr,
		CheckPush: func(_ context.Context, _ string, stdin io.Reader, _, _ io.Writer) int {
			got, _ := io.ReadAll(stdin)
			if string(got) != pushPayload {
				t.Errorf("CheckPush pass stdin = %q, want %q", got, pushPayload)
			}
			return 0
		},
	})
	if code != 9 {
		t.Fatalf("DispatchGit passing pre-push code = %d, want 9", code)
	}
	recorded, err := os.ReadFile(marker)
	if err != nil || !strings.Contains(string(recorded), pushPayload[:len(pushPayload)-1]) {
		t.Fatalf("repo-local pre-push did not receive forwarded stdin: recorded=%q err=%v", recorded, err)
	}
}
