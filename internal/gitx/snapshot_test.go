package gitx_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func TestLoadStagedSnapshotUnbornRenameSymlinkAndPreload(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("---\nshared: false\n---\n# WS\n"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "skills", "demo-s"), 0o755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "skills", "demo-s", "SKILL.md"), []byte("skill\n"), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	runGitTest(t, repo, "add", "AGENTS.md", "skills/demo-s/SKILL.md")

	// Unborn HEAD: HasHEAD == false, staged files loaded.
	unbornSnap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot (unborn): %v", err)
	}
	if unbornSnap.HasHEAD {
		t.Fatal("unbornSnap.HasHEAD = true, want false")
	}
	if !unbornSnap.HasPathOrDir("skills/demo-s") || !unbornSnap.HasPathOrDir("skills/demo-s/SKILL.md") {
		t.Fatal("HasPathOrDir missed staged dir/file")
	}
	if got := string(unbornSnap.Changed["AGENTS.md"].Data); !strings.Contains(got, "# WS") {
		t.Fatalf("unborn staged AGENTS.md Data = %q", got)
	}

	runGitTest(t, repo, "commit", "-m", "initial")

	// Add parent/child work files, rename a file, add a symlink, and stage .privacy-allow.
	if err := os.MkdirAll(filepath.Join(repo, "work", "alpha"), 0o755); err != nil {
		t.Fatalf("mkdir work/alpha: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "work", "alpha", "note.md"), []byte("# Note\n"), 0o644); err != nil {
		t.Fatalf("write note.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("---\nshared: true\nschema: 1\n---\n# WS\n"), 0o644); err != nil {
		t.Fatalf("update AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".privacy-allow"), []byte("*.bin\n"), 0o644); err != nil {
		t.Fatalf("write .privacy-allow: %v", err)
	}
	if err := os.Symlink("../target.txt", filepath.Join(repo, "work", "alpha", "sym")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	runGitTest(t, repo, "add", "work/alpha/note.md", "AGENTS.md", ".privacy-allow", "work/alpha/sym")
	runGitTest(t, repo, "commit", "-m", "add files")

	// Now stage a pure rename plus a new file while AGENTS.md is untouched.
	runGitTest(t, repo, "mv", "work/alpha/note.md", "work/alpha/renamed.md")
	if err := os.WriteFile(filepath.Join(repo, "work", "alpha", "new.md"), []byte("fresh\n"), 0o644); err != nil {
		t.Fatalf("write new.md: %v", err)
	}
	runGitTest(t, repo, "add", "work/alpha/new.md")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	if !snap.HasHEAD {
		t.Fatal("snap.HasHEAD = false, want true")
	}
	if !snap.HeadPaths["work/alpha"] || !snap.HeadPaths["work/alpha/note.md"] {
		t.Errorf("HeadPaths missing prefixes: %v", snap.HeadPaths)
	}
	if snap.HeadIndexPath != "AGENTS.md" || !strings.Contains(string(snap.HeadIndexData), "shared: true") {
		t.Errorf("HeadIndex = (%q, %q)", snap.HeadIndexPath, snap.HeadIndexData)
	}

	ren := snap.Changed["work/alpha/renamed.md"]
	if ren == nil || ren.Status != gitx.StatusRenamed || ren.OldPath != "work/alpha/note.md" || ren.OldSHA != ren.SHA {
		t.Fatalf("renamed entry unexpected: %+v", ren)
	}
	if allow, ok, err := snap.ReadIndexBlob(t.Context(), ".privacy-allow"); err != nil || !ok || string(allow) != "*.bin\n" {
		t.Fatalf("ReadIndexBlob(.privacy-allow) = (%q, %v, %v)", allow, ok, err)
	}
	if err := snap.PreloadPrefix(t.Context(), "skills"); err != nil {
		t.Fatalf("PreloadPrefix(skills): %v", err)
	}
	if sk, ok, err := snap.ReadIndexBlob(t.Context(), "skills/demo-s/SKILL.md"); err != nil || !ok || string(sk) != "skill\n" {
		t.Fatalf("ReadIndexBlob(SKILL.md) = (%q, %v, %v)", sk, ok, err)
	}
}

func TestLoadStagedSnapshotDetectsUnmergedEntries(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	if err := os.WriteFile(filepath.Join(repo, "conflict.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write base: %v", err)
	}
	runGitTest(t, repo, "add", "conflict.md")
	runGitTest(t, repo, "commit", "-m", "base")
	runGitTest(t, repo, "checkout", "-b", "side")
	if err := os.WriteFile(filepath.Join(repo, "conflict.md"), []byte("side\n"), 0o644); err != nil {
		t.Fatalf("write side: %v", err)
	}
	runGitTest(t, repo, "commit", "-am", "side")
	runGitTest(t, repo, "checkout", "-")
	if err := os.WriteFile(filepath.Join(repo, "conflict.md"), []byte("main\n"), 0o644); err != nil {
		t.Fatalf("write main: %v", err)
	}
	runGitTest(t, repo, "commit", "-am", "main")

	cmd := execMergeConflict(t, repo, "side")
	if cmd == nil {
		t.Fatal("expected merge conflict, merge succeeded cleanly")
	}

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot with conflict: %v", err)
	}
	if !slices.Contains(snap.Unmerged, "conflict.md") {
		t.Fatalf("Unmerged = %v, want conflict.md", snap.Unmerged)
	}
}

func execMergeConflict(t *testing.T, repo, branch string) error {
	t.Helper()
	_, err := gitx.RunBytes(t.Context(), repo, "merge", branch)
	return err
}

func TestLoadPushSnapshotMergeCommitsMessagesSymlinksAndDeleteSkip(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	remote := filepath.Join(tmp, "remote.git")
	runGitTest(t, tmp, "init", "--bare", "--initial-branch=main", remote)

	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)
	runGitTest(t, repo, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("---\nshared: true\n---\n# Base\n"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	runGitTest(t, repo, "add", "AGENTS.md")
	runGitTest(t, repo, "commit", "-m", "init")
	baseOID := strings.TrimSpace(runGitTest(t, repo, "rev-parse", "HEAD"))
	runGitTest(t, repo, "push", remote, "main")

	// Create branch commits and merge with --no-ff to exercise multi-parent diff-tree dedup.
	runGitTest(t, repo, "checkout", "-b", "feat")
	if err := os.Symlink("/"+"opt/secret", filepath.Join(repo, "badlink")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".privacy-allow"), []byte("*.bin\n"), 0o644); err != nil {
		t.Fatalf("write allow: %v", err)
	}
	runGitTest(t, repo, "add", "badlink", ".privacy-allow")
	runGitTest(t, repo, "commit", "-m", "feat body\nsecond line")

	runGitTest(t, repo, "checkout", "main")
	if err := os.WriteFile(filepath.Join(repo, "other.md"), []byte("clean\n"), 0o644); err != nil {
		t.Fatalf("write other: %v", err)
	}
	runGitTest(t, repo, "add", "other.md")
	runGitTest(t, repo, "commit", "-m", "main change")
	runGitTest(t, repo, "merge", "--no-ff", "feat", "-m", "merge feat")
	headOID := strings.TrimSpace(runGitTest(t, repo, "rev-parse", "HEAD"))

	zero := strings.Repeat("0", 40)
	updates := strings.NewReader(
		"refs/heads/gone " + zero + " refs/heads/gone " + baseOID + "\n" +
			"refs/heads/main " + headOID + " refs/heads/main " + baseOID + "\n",
	)
	snap, err := gitx.LoadPushSnapshot(t.Context(), repo, updates, 0)
	if err != nil {
		t.Fatalf("LoadPushSnapshot: %v", err)
	}
	if len(snap.PushCommits) != 3 {
		t.Fatalf("PushCommits len = %d, want 3", len(snap.PushCommits))
	}

	var foundSymlink bool
	for _, pc := range snap.PushCommits {
		// ChangedOrder must contain no duplicate paths even for merge commits.
		dedup := slices.Clone(pc.ChangedOrder)
		slices.Sort(dedup)
		dedup = slices.Compact(dedup)
		if len(dedup) != len(pc.ChangedOrder) {
			t.Errorf("commit %s has duplicate ChangedOrder: %v", pc.SHA, pc.ChangedOrder)
		}
		if e, ok := pc.Changed["badlink"]; ok {
			foundSymlink = true
			if e.Mode != "120000" || !e.DataLoaded || string(e.Data) != "/opt/secret" {
				t.Errorf("badlink entry unexpected: %+v", e)
			}
			if string(pc.PrivacyAllow) != "*.bin\n" {
				t.Errorf("PrivacyAllow = %q, want *.bin", pc.PrivacyAllow)
			}
		}
	}
	if !foundSymlink {
		t.Error("LoadPushSnapshot missed badlink symlink entry")
	}

	// Malformed OID returns error.
	if _, err := gitx.LoadPushSnapshot(t.Context(), repo, strings.NewReader("refs/heads/main bad refs/heads/main "+baseOID+"\n"), 0); err == nil {
		t.Fatal("LoadPushSnapshot expected error for malformed OID")
	}
}

func TestLoadAllAndLoadPathsSnapshots(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initTestRepo(t, repo)

	sub := filepath.Join(repo, "docs")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Root\n"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "keep.md"), []byte("keep\n"), 0o644); err != nil {
		t.Fatalf("write keep.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "drop.md"), []byte("drop\n"), 0o644); err != nil {
		t.Fatalf("write drop.md: %v", err)
	}
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-m", "init")

	// Edit keep.md and remove drop.md from working tree.
	if err := os.WriteFile(filepath.Join(sub, "keep.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatalf("edit keep.md: %v", err)
	}
	if err := os.Remove(filepath.Join(sub, "drop.md")); err != nil {
		t.Fatalf("rm drop.md: %v", err)
	}

	allSnap, err := gitx.LoadAllSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadAllSnapshot: %v", err)
	}
	if _, ok := allSnap.Changed["docs/drop.md"]; ok {
		t.Error("LoadAllSnapshot included deleted working-tree file")
	}
	if got := string(allSnap.Changed["docs/keep.md"].Data); got != "edited\n" {
		t.Errorf("LoadAllSnapshot keep.md Data = %q, want edited", got)
	}

	pathsSnap, err := gitx.LoadPathsSnapshot(t.Context(), sub, []string{"keep.md"}, 0)
	if err != nil {
		t.Fatalf("LoadPathsSnapshot: %v", err)
	}
	if !bytes.Equal(pathsSnap.Changed["docs/keep.md"].Data, []byte("edited\n")) {
		t.Errorf("LoadPathsSnapshot data = %q", pathsSnap.Changed["docs/keep.md"].Data)
	}

	outside := filepath.Join(tmp, "outside.md")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if _, err := gitx.LoadPathsSnapshot(t.Context(), repo, []string{outside}, 0); err == nil {
		t.Fatal("LoadPathsSnapshot expected error for path outside repo")
	}
}
