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
