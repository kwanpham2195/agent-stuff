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
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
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
	shimContent := hook.RenderGitShim("pre-commit", fakeBin, "")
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

	// Custom agentHome containing spaces and single quotes forwards --agent-home cleanly.
	customHome := `/tmp/custom 'agent' home`
	customShimPath := filepath.Join(tmp, "pre-commit-custom-home")
	if err := os.WriteFile(customShimPath, hook.RenderGitShim("pre-commit", fakeBin, customHome), 0o755); err != nil {
		t.Fatalf("write customShim: %v", err)
	}
	customCmd := exec.CommandContext(t.Context(), customShimPath, "--extra")
	customCmd.Env = []string{"PATH=/usr/bin:/bin"}
	customOut, err := customCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("customHome shim failed: %v\n%s", err, customOut)
	}
	wantCustom := "called:--agent-home " + customHome + " hook git pre-commit --extra"
	if strings.TrimSpace(string(customOut)) != wantCustom {
		t.Errorf("customHome shim output = %q, want %q", strings.TrimSpace(string(customOut)), wantCustom)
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
		if err := os.WriteFile(missingShim, hook.RenderGitShim(tc.event, filepath.Join(tmp, "absent-agentctl"), ""), 0o755); err != nil {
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

func TestRenderConfigHookCommand(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin dir")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir binDir: %v", err)
	}
	fakeBin := filepath.Join(binDir, "agentctl")
	script := "#!/bin/sh\nprintf 'called:%s\\n' \"$*\"\nexit 7\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fakeBin: %v", err)
	}

	preCmd := hook.RenderConfigHookCommand("pre-commit", fakeBin, "")
	// Git appends `"$@"` when executing hook.<name>.command under sh -c.
	c1 := exec.CommandContext(t.Context(), "sh", "-c", preCmd+` "$@"`, "sh", "arg1", "arg 2")
	c1.Env = []string{"PATH=/usr/bin:/bin"}
	out1, err1 := c1.CombinedOutput()
	var exitErr1 *exec.ExitError
	if !errors.As(err1, &exitErr1) || exitErr1.ExitCode() != 7 {
		t.Fatalf("pre-commit wrapper err=%v out=%q, want exit 7", err1, out1)
	}
	if !strings.Contains(string(out1), "called:hook git --no-forward pre-commit arg1 arg 2") {
		t.Errorf("pre-commit wrapper output = %q", out1)
	}

	customHome := `/tmp/custom 'agent' home`
	customPostCmd := hook.RenderConfigHookCommand("post-checkout", fakeBin, customHome)
	cCustom := exec.CommandContext(t.Context(), "sh", "-c", customPostCmd+` "$@"`, "sh", "0", "1", "1")
	cCustom.Env = []string{"PATH=/usr/bin:/bin"}
	outCustom, errCustom := cCustom.CombinedOutput()
	if errCustom != nil {
		t.Fatalf("custom post-checkout wrapper err=%v out=%q", errCustom, outCustom)
	}
	wantCustomPost := "called:--agent-home " + customHome + " hook git --no-forward post-checkout 0 1 1"
	if !strings.Contains(string(outCustom), wantCustomPost) {
		t.Errorf("custom post-checkout output = %q, want %q", outCustom, wantCustomPost)
	}

	postCmd := hook.RenderConfigHookCommand("post-checkout", fakeBin, "")
	c2 := exec.CommandContext(t.Context(), "sh", "-c", postCmd+` "$@"`, "sh", "arg1", "arg 2")
	c2.Env = []string{"PATH=/usr/bin:/bin"}
	out2, err2 := c2.CombinedOutput()
	if err2 != nil {
		t.Fatalf("post-checkout wrapper must fail open even when binary exits 7: err=%v out=%q", err2, out2)
	}
	if !strings.Contains(string(out2), "called:hook git --no-forward post-checkout arg1 arg 2") {
		t.Errorf("post-checkout wrapper output = %q", out2)
	}

	if maj, minVal, err := gitx.GitVersion(t.Context()); err == nil && gitx.SupportsConfigHooks(maj, minVal) {
		repo := filepath.Join(tmp, "hook-repo")
		runGit(t, tmp, "init", repo)
		if err := gitx.SetConfigHook(t.Context(), repo, "agentctl-post-checkout", "post-checkout", postCmd); err != nil {
			t.Fatalf("SetConfigHook: %v", err)
		}
		cmdGit := exec.CommandContext(t.Context(), "git", "-C", repo, "hook", "run", "post-checkout", "--", "arg1", "arg 2")
		cmdGit.Env = []string{"PATH=/usr/bin:/bin"}
		outGit, errGit := cmdGit.CombinedOutput()
		if errGit != nil {
			t.Fatalf("git hook run post-checkout err=%v out=%q", errGit, outGit)
		}
		if !strings.Contains(string(outGit), "called:hook git --no-forward post-checkout arg1 arg 2") {
			t.Errorf("git hook run output = %q", outGit)
		}
	}

	// Missing binary fails closed on pre-commit and fails open on post-checkout.
	absent := filepath.Join(tmp, "missing-agentctl")
	missingPre := exec.CommandContext(t.Context(), "sh", "-c", hook.RenderConfigHookCommand("pre-commit", absent, ""), "sh")
	missingPre.Env = []string{"PATH=/usr/bin:/bin"}
	if err := missingPre.Run(); err == nil {
		t.Fatal("missing binary pre-commit expected non-zero exit")
	}
	missingPost := exec.CommandContext(t.Context(), "sh", "-c", hook.RenderConfigHookCommand("post-checkout", absent, ""), "sh")
	missingPost.Env = []string{"PATH=/usr/bin:/bin"}
	if err := missingPost.Run(); err != nil {
		t.Fatalf("missing binary post-checkout expected exit 0, got %v", err)
	}
}

func TestDispatchGitNoForwardAndPostCheckoutCodeRootSync(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	codeRoot := filepath.Join(tmp, "repo")
	subRoot := filepath.Join(codeRoot, "packages", "web")
	wtDir := filepath.Join(tmp, "repo-wt")

	for _, d := range []string{wsDir, subRoot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	runGit(t, tmp, "init", wsDir)
	runGit(t, tmp, "init", codeRoot)
	runGit(t, codeRoot, "config", "user.name", "Test User")
	runGit(t, codeRoot, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(subRoot, "app.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write app.txt: %v", err)
	}
	runGit(t, codeRoot, "add", ".")
	runGit(t, codeRoot, "commit", "-m", "initial")
	runGit(t, codeRoot, "worktree", "add", wtDir, "-b", "wt-branch")

	canonAgent, _ := fsx.CanonicalizePath(agentHome)
	canonWS, _ := fsx.CanonicalizePath(wsDir)
	canonRoot, _ := fsx.CanonicalizePath(codeRoot)
	canonSub, _ := fsx.CanonicalizePath(subRoot)
	canonWT, _ := fsx.CanonicalizePath(wtDir)

	if err := config.SaveWorkspaces(canonAgent, map[config.WorkspaceID]config.WorkspaceConfig{
		"demo": {
			ID:        "demo",
			Path:      canonWS,
			CodeRoots: []string{canonRoot, canonSub},
		},
	}); err != nil {
		t.Fatalf("SaveWorkspaces: %v", err)
	}

	// NoForward: true must skip .git/hooks/<event> even if executable.
	marker := filepath.Join(tmp, "local-ran")
	localPreCommit := filepath.Join(codeRoot, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(localPreCommit, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 8\n"), 0o755); err != nil {
		t.Fatalf("write local pre-commit: %v", err)
	}
	code := hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonRoot,
		Event:     "pre-commit",
		NoForward: true,
	})
	if code != 0 {
		t.Fatalf("DispatchGit NoForward pre-commit code = %d, want 0", code)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("NoForward: true invoked repo-local pre-commit hook")
	}

	zeroOID := strings.Repeat("0", 40)
	nonZeroOID := strings.Repeat("a", 40)
	var synced []string
	var stderr bytes.Buffer
	code = hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWT,
		Event:     "post-checkout",
		Args:      []string{zeroOID, nonZeroOID, "1"},
		NoForward: true,
		Stderr:    &stderr,
		SyncCodeRoot: func(_ context.Context, _ config.Config, wsID config.WorkspaceID, root string) error {
			synced = append(synced, string(wsID)+":"+root)
			return nil
		},
	})
	if code != 0 {
		t.Fatalf("DispatchGit post-checkout worktree code = %d, want 0 (stderr=%s)", code, stderr.String())
	}
	wantWTSub := filepath.Join(canonWT, "packages", "web")
	if len(synced) != 2 || synced[0] != "demo:"+canonWT || synced[1] != "demo:"+wantWTSub {
		t.Errorf("synced code roots = %v, want [demo:%s demo:%s]", synced, canonWT, wantWTSub)
	}

	// Normal branch switch (non-zero prev OID), file checkout (flag 0), and short prev OID do not trigger SyncCodeRoot;
	// 64-zero SHA-256 zero OID does trigger SyncCodeRoot.
	zeroSHA256 := strings.Repeat("0", 64)
	var count256 int
	code = hook.DispatchGit(t.Context(), hook.GitOptions{
		AgentHome: canonAgent,
		HomeDir:   homeDir,
		WorkDir:   canonWT,
		Event:     "post-checkout",
		Args:      []string{zeroSHA256, strings.Repeat("b", 64), "1"},
		NoForward: true,
		SyncCodeRoot: func(_ context.Context, _ config.Config, _ config.WorkspaceID, _ string) error {
			count256++
			return nil
		},
	})
	if code != 0 || count256 != 2 {
		t.Errorf("sha256 zero OID post-checkout: code=%d count=%d, want 0/2", code, count256)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "branch switch", args: []string{nonZeroOID, nonZeroOID, "1"}},
		{name: "file checkout", args: []string{zeroOID, nonZeroOID, "0"}},
		{name: "short oid", args: []string{"000", nonZeroOID, "1"}},
	} {
		var count int
		code := hook.DispatchGit(t.Context(), hook.GitOptions{
			AgentHome: canonAgent,
			HomeDir:   homeDir,
			WorkDir:   canonWT,
			Event:     "post-checkout",
			Args:      tc.args,
			NoForward: true,
			SyncCodeRoot: func(_ context.Context, _ config.Config, _ config.WorkspaceID, _ string) error {
				count++
				return nil
			},
		})
		if code != 0 || count != 0 {
			t.Errorf("%s: code=%d count=%d, want 0/0", tc.name, code, count)
		}
	}
}

func TestDispatchGitPostCheckoutIgnoresInheritedGitDir(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	wsDemo := filepath.Join(agentHome, "workspaces", "demo")
	wsOther := filepath.Join(agentHome, "workspaces", "other")
	codeRoot := filepath.Join(tmp, "repo")
	subRoot := filepath.Join(codeRoot, "packages", "web")
	otherRepo := filepath.Join(tmp, "other-repo")
	wtDir := filepath.Join(tmp, "repo-wt")

	for _, d := range []string{wsDemo, wsOther, subRoot, otherRepo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	runGit(t, tmp, "init", wsDemo)
	runGit(t, tmp, "init", wsOther)
	runGit(t, tmp, "init", codeRoot)
	runGit(t, codeRoot, "config", "user.name", "Test User")
	runGit(t, codeRoot, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(subRoot, "app.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write app.txt: %v", err)
	}
	runGit(t, codeRoot, "add", ".")
	runGit(t, codeRoot, "commit", "-m", "initial")
	runGit(t, codeRoot, "worktree", "add", wtDir, "-b", "wt-branch")

	runGit(t, tmp, "init", otherRepo)
	runGit(t, otherRepo, "config", "user.name", "Test User")
	runGit(t, otherRepo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(otherRepo, "README.md"), []byte("other"), 0o644); err != nil {
		t.Fatalf("write other README: %v", err)
	}
	runGit(t, otherRepo, "add", ".")
	runGit(t, otherRepo, "commit", "-m", "other init")

	canonAgent, _ := fsx.CanonicalizePath(agentHome)
	canonDemo, _ := fsx.CanonicalizePath(wsDemo)
	canonOther, _ := fsx.CanonicalizePath(wsOther)
	canonRoot, _ := fsx.CanonicalizePath(codeRoot)
	canonSub, _ := fsx.CanonicalizePath(subRoot)
	canonOtherRepo, _ := fsx.CanonicalizePath(otherRepo)
	canonWT, _ := fsx.CanonicalizePath(wtDir)

	if err := config.SaveWorkspaces(canonAgent, map[config.WorkspaceID]config.WorkspaceConfig{
		"demo":  {ID: "demo", Path: canonDemo, CodeRoots: []string{canonRoot, canonSub}},
		"other": {ID: "other", Path: canonOther, CodeRoots: []string{canonOtherRepo}},
	}); err != nil {
		t.Fatalf("SaveWorkspaces: %v", err)
	}

	zeroOID := strings.Repeat("0", 40)
	nonZeroOID := strings.Repeat("a", 40)
	wantSubWT := filepath.Join(canonWT, "packages", "web")

	// Case 1: Absolute GIT_DIR inherited from hook env must not contaminate unrelated workspace `other`.
	t.Run("absolute GIT_DIR", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(canonRoot, ".git"))
		t.Setenv("GIT_WORK_TREE", canonWT)
		var syncedAbs []string
		var stderr bytes.Buffer
		code := hook.DispatchGit(t.Context(), hook.GitOptions{
			AgentHome: canonAgent,
			HomeDir:   homeDir,
			WorkDir:   canonWT,
			Event:     "post-checkout",
			Args:      []string{zeroOID, nonZeroOID, "1"},
			NoForward: true,
			Stderr:    &stderr,
			SyncCodeRoot: func(_ context.Context, _ config.Config, wsID config.WorkspaceID, root string) error {
				syncedAbs = append(syncedAbs, string(wsID)+":"+root)
				return nil
			},
		})
		if code != 0 || stderr.Len() > 0 {
			t.Fatalf("abs GIT_DIR DispatchGit code=%d stderr=%q, want 0/empty", code, stderr.String())
		}
		if len(syncedAbs) != 2 || syncedAbs[0] != "demo:"+canonWT || syncedAbs[1] != "demo:"+wantSubWT {
			t.Errorf("abs GIT_DIR synced = %v, want only demo (%s and %s)", syncedAbs, canonWT, wantSubWT)
		}
	})

	// Case 2: Relative GIT_DIR=.git must not cause git -C <subpath> to fail.
	t.Run("relative GIT_DIR", func(t *testing.T) {
		t.Setenv("GIT_DIR", ".git")
		var syncedRel []string
		var stderr bytes.Buffer
		code := hook.DispatchGit(t.Context(), hook.GitOptions{
			AgentHome: canonAgent,
			HomeDir:   homeDir,
			WorkDir:   canonWT,
			Event:     "post-checkout",
			Args:      []string{zeroOID, nonZeroOID, "1"},
			NoForward: true,
			Stderr:    &stderr,
			SyncCodeRoot: func(_ context.Context, _ config.Config, wsID config.WorkspaceID, root string) error {
				syncedRel = append(syncedRel, string(wsID)+":"+root)
				return nil
			},
		})
		if code != 0 || stderr.Len() > 0 {
			t.Fatalf("rel GIT_DIR DispatchGit code=%d stderr=%q, want 0/empty", code, stderr.String())
		}
		if len(syncedRel) != 2 || syncedRel[0] != "demo:"+canonWT || syncedRel[1] != "demo:"+wantSubWT {
			t.Errorf("rel GIT_DIR synced = %v, want demo (%s and %s)", syncedRel, canonWT, wantSubWT)
		}
	})
}
