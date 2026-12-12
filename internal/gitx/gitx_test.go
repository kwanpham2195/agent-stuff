package gitx_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := gitx.Init(t.Context(), dir); err != nil {
		t.Fatalf("gitx.Init: %v", err)
	}
	runGitTest(t, dir, "config", "user.name", "Test User")
	runGitTest(t, dir, "config", "user.email", "test@example.com")
}

func TestRepoInfoWorktreeAndTrackedSet(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	nonGit := filepath.Join(tmp, "plain")
	if err := os.MkdirAll(nonGit, 0o755); err != nil {
		t.Fatalf("mkdir nonGit: %v", err)
	}
	if _, ok, err := gitx.RepoInfo(t.Context(), nonGit); err != nil || ok {
		t.Fatalf("RepoInfo(nonGit) = (_, %v, %v), want ok=false", ok, err)
	}

	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	trackedFile := filepath.Join(repo, "AGENTS.md")
	stagedFile := filepath.Join(repo, "CLAUDE.md")
	untrackedFile := filepath.Join(repo, "GEMINI.md")
	if err := os.WriteFile(trackedFile, []byte("tracked"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	runGitTest(t, repo, "add", "AGENTS.md")
	runGitTest(t, repo, "commit", "-m", "initial")

	if err := os.WriteFile(stagedFile, []byte("staged"), 0o644); err != nil {
		t.Fatalf("write CLAUDE.md: %v", err)
	}
	runGitTest(t, repo, "add", "CLAUDE.md")
	if err := os.WriteFile(untrackedFile, []byte("untracked"), 0o644); err != nil {
		t.Fatalf("write GEMINI.md: %v", err)
	}

	subDir := filepath.Join(repo, "packages", "web")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir subDir: %v", err)
	}

	info, ok, err := gitx.RepoInfo(t.Context(), subDir)
	if err != nil || !ok {
		t.Fatalf("RepoInfo(subDir) ok=%v err=%v", ok, err)
	}
	canonRepo, err := fsx.CanonicalizePath(repo)
	if err != nil {
		t.Fatalf("CanonicalizePath: %v", err)
	}
	if info.TopLevel != canonRepo {
		t.Errorf("TopLevel = %q, want %q", info.TopLevel, canonRepo)
	}

	// Linked worktree resolves its own toplevel and common git dir.
	wt := filepath.Join(tmp, "wt")
	runGitTest(t, repo, "worktree", "add", wt, "-b", "wt-branch")
	wtInfo, ok, err := gitx.RepoInfo(t.Context(), wt)
	if err != nil || !ok {
		t.Fatalf("RepoInfo(wt) ok=%v err=%v", ok, err)
	}
	canonWT, _ := fsx.CanonicalizePath(wt)
	if wtInfo.TopLevel != canonWT {
		t.Errorf("wt TopLevel = %q, want %q", wtInfo.TopLevel, canonWT)
	}
	if wtInfo.CommonDir != info.CommonDir {
		t.Errorf("wt CommonDir = %q, want %q", wtInfo.CommonDir, info.CommonDir)
	}

	outsideFile := filepath.Join(tmp, "outside.md")
	trackedLink := filepath.Join(repo, "LINK.md")
	if err := os.Symlink("AGENTS.md", trackedLink); err != nil {
		t.Fatalf("symlink LINK.md: %v", err)
	}
	runGitTest(t, repo, "add", "LINK.md")
	runGitTest(t, repo, "commit", "-m", "track symlink")

	set, err := gitx.TrackedSet(t.Context(), repo, []string{trackedFile, stagedFile, untrackedFile, trackedLink, outsideFile})
	if err != nil {
		t.Fatalf("TrackedSet: %v", err)
	}
	canonTracked, _ := fsx.CanonicalizeLocation(trackedFile)
	canonStaged, _ := fsx.CanonicalizeLocation(stagedFile)
	canonUntracked, _ := fsx.CanonicalizeLocation(untrackedFile)
	canonLink, _ := fsx.CanonicalizeLocation(trackedLink)
	if !set[canonTracked] || !set[canonStaged] || !set[canonLink] {
		t.Errorf("TrackedSet missing committed/staged/symlink files: %v", set)
	}
	if set[canonUntracked] {
		t.Errorf("TrackedSet included untracked file: %v", set)
	}
}

func TestHooksPathConfig(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "repo")
	initTestRepo(t, repo)

	if _, ok, err := gitx.LocalHooksPath(t.Context(), repo); err != nil || ok {
		t.Fatalf("initial LocalHooksPath = (_, %v, %v), want unset", ok, err)
	}
	want := "/opt/agents/hooks"
	if err := gitx.SetHooksPath(t.Context(), repo, want); err != nil {
		t.Fatalf("SetHooksPath: %v", err)
	}
	got, ok, err := gitx.LocalHooksPath(t.Context(), repo)
	if err != nil || !ok {
		t.Fatalf("LocalHooksPath after set: ok=%v err=%v", ok, err)
	}
	if got != want {
		t.Errorf("LocalHooksPath = %q, want %q", got, want)
	}
}

func TestEnsureBareCacheListTreeAndReadBlobs(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin")
	initTestRepo(t, origin)
	runGitTest(t, origin, "checkout", "-b", "main")

	if err := os.MkdirAll(filepath.Join(origin, "scripts"), 0o755); err != nil {
		t.Fatalf("mkdir scripts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(origin, "AGENTS.md"), []byte("# v1\n"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(origin, "scripts", "run.sh"), []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatalf("write run.sh: %v", err)
	}
	runGitTest(t, origin, "add", ".")
	runGitTest(t, origin, "commit", "-m", "v1")
	runGitTest(t, origin, "tag", "v1.0.0")

	cacheDir := filepath.Join(tmp, "cache", "agent-stuff.git")
	sha1, err := gitx.EnsureBareCache(t.Context(), origin, cacheDir, "v1.0.0")
	if err != nil {
		t.Fatalf("EnsureBareCache v1.0.0: %v", err)
	}

	entries, err := gitx.ListTree(t.Context(), cacheDir, sha1, "AGENTS.md", "scripts/run.sh")
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ListTree len = %d, want 2 (%+v)", len(entries), entries)
	}

	shas := make([]string, len(entries))
	for i, e := range entries {
		shas[i] = e.SHA
		if e.Path == "scripts/run.sh" && e.Mode != "100755" {
			t.Errorf("scripts/run.sh mode = %s, want 100755", e.Mode)
		}
	}
	blobs, err := gitx.ReadBlobs(t.Context(), cacheDir, shas)
	if err != nil {
		t.Fatalf("ReadBlobs: %v", err)
	}
	if string(blobs[entries[0].SHA]) == "" || string(blobs[entries[1].SHA]) == "" {
		t.Errorf("ReadBlobs returned empty payload: %v", blobs)
	}

	// Update origin main and ensure bare cache fetches update cleanly.
	if err := os.WriteFile(filepath.Join(origin, "AGENTS.md"), []byte("# v2\n"), 0o644); err != nil {
		t.Fatalf("update AGENTS.md: %v", err)
	}
	runGitTest(t, origin, "add", "AGENTS.md")
	runGitTest(t, origin, "commit", "-m", "v2")

	sha2, err := gitx.EnsureBareCache(t.Context(), origin, cacheDir, "main")
	if err != nil {
		t.Fatalf("EnsureBareCache main: %v", err)
	}
	if sha2 == sha1 {
		t.Errorf("EnsureBareCache did not advance commit SHA (%s)", sha2)
	}
}

func TestReadBlobsMissingObjectDoesNotDeadlock(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	payload := bytes.Repeat([]byte("A"), 128*1024)
	for _, name := range []string{"big1.bin", "big2.bin"} {
		if err := os.WriteFile(filepath.Join(repo, name), payload, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-m", "big blobs")

	entries, err := gitx.ListTree(t.Context(), repo, "HEAD")
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ListTree len = %d, want 2", len(entries))
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, err = gitx.ReadBlobs(ctx, repo, []string{
		"0000000000000000000000000000000000000000",
		entries[0].SHA,
		entries[1].SHA,
	})
	if err == nil {
		t.Fatal("ReadBlobs expected error for missing object, got nil")
	}
	if ctx.Err() != nil {
		t.Fatalf("ReadBlobs hung until context deadline: %v", ctx.Err())
	}
}

func TestParseGitVersionAndConfigHooks(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		raw         string
		wantMajor   int
		wantMinor   int
		wantOK      bool
		wantSupport bool
	}{
		{raw: "git version 2.54.0 (Apple Git-157)", wantMajor: 2, wantMinor: 54, wantOK: true, wantSupport: true},
		{raw: "git version 2.54.0-rc0", wantMajor: 2, wantMinor: 54, wantOK: true, wantSupport: true},
		{raw: "git version 3.0.0", wantMajor: 3, wantMinor: 0, wantOK: true, wantSupport: true},
		{raw: "git version 2.53.1", wantMajor: 2, wantMinor: 53, wantOK: true, wantSupport: false},
		{raw: "invalid", wantOK: false, wantSupport: false},
	} {
		maj, minVal, ok := gitx.ParseGitVersion(tc.raw)
		if ok != tc.wantOK || maj != tc.wantMajor || minVal != tc.wantMinor {
			t.Errorf("ParseGitVersion(%q) = (%d, %d, %v), want (%d, %d, %v)", tc.raw, maj, minVal, ok, tc.wantMajor, tc.wantMinor, tc.wantOK)
		}
		if gotSupport := ok && gitx.SupportsConfigHooks(maj, minVal); gotSupport != tc.wantSupport {
			t.Errorf("SupportsConfigHooks(%q) = %v, want %v", tc.raw, gotSupport, tc.wantSupport)
		}
	}

	repo := filepath.Join(t.TempDir(), "repo")
	initTestRepo(t, repo)

	if err := gitx.UnsetLocalHooksPath(t.Context(), repo); err != nil {
		t.Fatalf("UnsetLocalHooksPath when unset: %v", err)
	}
	if err := gitx.SetHooksPath(t.Context(), repo, ".husky"); err != nil {
		t.Fatalf("SetHooksPath: %v", err)
	}
	if err := gitx.UnsetLocalHooksPath(t.Context(), repo); err != nil {
		t.Fatalf("UnsetLocalHooksPath when set: %v", err)
	}
	if _, ok, err := gitx.LocalHooksPath(t.Context(), repo); err != nil || ok {
		t.Fatalf("LocalHooksPath after unset = (_, %v, %v), want unset", ok, err)
	}

	const hookName = "agentctl-pre-commit"
	gotEmpty, err := gitx.LocalConfigHook(t.Context(), repo, hookName)
	if err != nil {
		t.Fatalf("LocalConfigHook initial: %v", err)
	}
	if gotEmpty.Exists {
		t.Fatalf("initial ConfigHook.Exists = true, want false: %+v", gotEmpty)
	}

	wantCmd := "agentctl_git_hook() { echo ok; }; agentctl_git_hook"
	if err := gitx.SetConfigHook(t.Context(), repo, hookName, "pre-commit", wantCmd); err != nil {
		t.Fatalf("SetConfigHook: %v", err)
	}
	gotSet, err := gitx.LocalConfigHook(t.Context(), repo, hookName)
	if err != nil {
		t.Fatalf("LocalConfigHook after set: %v", err)
	}
	if !gotSet.Exists || len(gotSet.Events) != 1 || gotSet.Events[0] != "pre-commit" || len(gotSet.Commands) != 1 || gotSet.Commands[0] != wantCmd {
		t.Fatalf("LocalConfigHook after set = %+v, want event pre-commit + command %q", gotSet, wantCmd)
	}

	maj, minVal, err := gitx.GitVersion(t.Context())
	if err != nil {
		t.Fatalf("GitVersion: %v", err)
	}
	if gitx.SupportsConfigHooks(maj, minVal) {
		state, err := gitx.ConfigHookStatus(t.Context(), repo, "pre-commit", hookName)
		if err != nil || state != gitx.ConfigHookEnabled {
			t.Fatalf("ConfigHookStatus enabled = (%q, %v), want (%q, nil)", state, err, gitx.ConfigHookEnabled)
		}

		runGitTest(t, repo, "config", "--local", "hook."+hookName+".enabled", "false")
		state, err = gitx.ConfigHookStatus(t.Context(), repo, "pre-commit", hookName)
		if err != nil || state != gitx.ConfigHookDisabled {
			t.Fatalf("ConfigHookStatus disabled = (%q, %v), want (%q, nil)", state, err, gitx.ConfigHookDisabled)
		}

		missingState, err := gitx.ConfigHookStatus(t.Context(), repo, "pre-push", hookName)
		if err != nil || missingState != gitx.ConfigHookMissing {
			t.Fatalf("ConfigHookStatus missing = (%q, %v), want (%q, nil)", missingState, err, gitx.ConfigHookMissing)
		}
	}

	// Single empty-string event value (Git's reset syntax) must preserve Exists=true.
	runGitTest(t, repo, "config", "--local", "--unset-all", "hook."+hookName+".command")
	runGitTest(t, repo, "config", "--local", "hook."+hookName+".event", "")
	gotReset, err := gitx.LocalConfigHook(t.Context(), repo, hookName)
	if err != nil {
		t.Fatalf("LocalConfigHook empty event: %v", err)
	}
	if !gotReset.Exists || len(gotReset.Events) != 1 || gotReset.Events[0] != "" {
		t.Fatalf("LocalConfigHook empty event = %+v, want Exists=true with Events=[\"\"]", gotReset)
	}

	if err := gitx.RemoveConfigHook(t.Context(), repo, hookName); err != nil {
		t.Fatalf("RemoveConfigHook: %v", err)
	}
	if err := gitx.RemoveConfigHook(t.Context(), repo, hookName); err != nil {
		t.Fatalf("RemoveConfigHook idempotent: %v", err)
	}
	gotAfterRemove, err := gitx.LocalConfigHook(t.Context(), repo, hookName)
	if err != nil {
		t.Fatalf("LocalConfigHook after remove: %v", err)
	}
	if gotAfterRemove.Exists {
		t.Fatalf("ConfigHook.Exists after remove = true, want false: %+v", gotAfterRemove)
	}
}

func TestTrackedSetLexicalSymlinkSubdirAndLiteralPathspecs(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	subFile := filepath.Join(repo, "sub", "tracked.txt")
	if err := os.MkdirAll(filepath.Dir(subFile), 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.WriteFile(subFile, []byte("tracked\n"), 0o644); err != nil {
		t.Fatalf("write subFile: %v", err)
	}
	literalFile := filepath.Join(repo, ":(literal)", "file.txt")
	if err := os.MkdirAll(filepath.Dir(literalFile), 0o755); err != nil {
		t.Fatalf("mkdir :(literal): %v", err)
	}
	if err := os.WriteFile(literalFile, []byte("lit\n"), 0o644); err != nil {
		t.Fatalf("write literalFile: %v", err)
	}
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-m", "track sub and literal dir")

	// Replace tracked sub/ locally with a symlink pointing outside the repo.
	if err := os.RemoveAll(filepath.Join(repo, "sub")); err != nil {
		t.Fatalf("remove sub: %v", err)
	}
	outside := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "sub")); err != nil {
		t.Fatalf("symlink sub: %v", err)
	}
	linkRepo := filepath.Join(tmp, "link-repo")
	if err := os.Symlink(repo, linkRepo); err != nil {
		t.Fatalf("symlink linkRepo: %v", err)
	}

	canonRepo, err := fsx.CanonicalizePath(repo)
	if err != nil {
		t.Fatalf("CanonicalizePath(repo): %v", err)
	}

	set, err := gitx.TrackedSet(t.Context(), repo, []string{
		subFile,
		filepath.Join(linkRepo, "sub", "tracked.txt"),
		literalFile,
		filepath.Join(repo, ":(invalid)", "AGENTS.md"),
	})
	if err != nil {
		t.Fatalf("TrackedSet: %v", err)
	}
	if !set[filepath.Join(canonRepo, "sub", "tracked.txt")] {
		t.Errorf("TrackedSet missed tracked child under replaced symlinked subdir: %v", set)
	}
	if !set[filepath.Join(canonRepo, ":(literal)", "file.txt")] {
		t.Errorf("TrackedSet missed literal pathspec dir: %v", set)
	}
	if set[filepath.Join(canonRepo, ":(invalid)", "AGENTS.md")] {
		t.Errorf("TrackedSet unexpectedly marked absent :(invalid) path: %v", set)
	}
}
