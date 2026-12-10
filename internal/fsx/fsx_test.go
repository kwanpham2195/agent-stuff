package fsx_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

func TestExpandPath(t *testing.T) {
	t.Parallel()

	homeDir := "/srv/users/alice"
	agentHome := "/srv/users/alice/.agents"

	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "tilde", raw: "~", want: "/srv/users/alice"},
		{name: "tilde subpath", raw: "~/Projects/app/", want: "/srv/users/alice/Projects/app"},
		{name: "agent home", raw: "$AGENT_HOME", want: "/srv/users/alice/.agents"},
		{name: "agent home braced", raw: "${AGENT_HOME}/workspaces/demo", want: "/srv/users/alice/.agents/workspaces/demo"},
		{name: "absolute cleaned", raw: "/opt/tools/../repo", want: "/opt/repo"},
		{name: "relative rejected", raw: "relative/path", wantErr: true},
		{name: "dot rejected", raw: ".", wantErr: true},
		{name: "empty rejected", raw: "", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := fsx.ExpandPath(tc.raw, homeDir, agentHome)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ExpandPath(%q) succeeded (%q), want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ExpandPath(%q) returned unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("ExpandPath(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestCanonicalizePath(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	realDir := filepath.Join(tmp, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("mkdir realDir: %v", err)
	}
	linkDir := filepath.Join(tmp, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink linkDir: %v", err)
	}

	resolvedReal, err := fsx.CanonicalizePath(realDir)
	if err != nil {
		t.Fatalf("CanonicalizePath(realDir): %v", err)
	}

	got, err := fsx.CanonicalizePath(filepath.Join(linkDir, "missing", "child"))
	if err != nil {
		t.Fatalf("CanonicalizePath(linkDir/missing/child): %v", err)
	}
	want := filepath.Join(resolvedReal, "missing", "child")
	if got != want {
		t.Errorf("CanonicalizePath = %q, want %q", got, want)
	}

	if _, err := fsx.CanonicalizePath("relative/path"); err == nil {
		t.Error("CanonicalizePath accepted relative path")
	}
}

func TestRemoveReadOnlyTreePreservesSymlinkTargets(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	outsideTarget := filepath.Join(tmp, "outside.txt")
	if err := os.WriteFile(outsideTarget, []byte("keep"), 0o444); err != nil {
		t.Fatalf("write outsideTarget: %v", err)
	}

	tree := filepath.Join(tmp, "tree")
	subDir := filepath.Join(tree, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir subDir: %v", err)
	}
	roFile := filepath.Join(subDir, "readonly.txt")
	if err := os.WriteFile(roFile, []byte("data"), 0o444); err != nil {
		t.Fatalf("write roFile: %v", err)
	}
	exeFile := filepath.Join(subDir, "tool.sh")
	if err := os.WriteFile(exeFile, []byte("#!/bin/sh\n"), 0o555); err != nil {
		t.Fatalf("write exeFile: %v", err)
	}
	if err := os.Symlink(outsideTarget, filepath.Join(subDir, "ext-link")); err != nil {
		t.Fatalf("symlink ext-link: %v", err)
	}
	if err := os.Chmod(subDir, 0o555); err != nil {
		t.Fatalf("chmod subDir: %v", err)
	}

	if err := fsx.RemoveReadOnlyTree(tree); err != nil {
		t.Fatalf("RemoveReadOnlyTree: %v", err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("tree still exists after RemoveReadOnlyTree: err=%v", err)
	}

	info, err := os.Stat(outsideTarget)
	if err != nil {
		t.Fatalf("stat outsideTarget: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o444 {
		t.Errorf("outsideTarget perm = %#o, want 0444", perm)
	}
}

func TestWriteFileAtomicOverReadOnly(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	target := filepath.Join(tmp, "nested", "file.txt")
	if err := fsx.WriteFileAtomic(target, []byte("v1"), 0o444); err != nil {
		t.Fatalf("WriteFileAtomic v1: %v", err)
	}
	if err := fsx.WriteFileAtomic(target, []byte("v2"), 0o555); err != nil {
		t.Fatalf("WriteFileAtomic v2: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != "v2" {
		t.Errorf("target content = %q, want %q", got, "v2")
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o555 {
		t.Errorf("target perm = %#o, want 0555", perm)
	}
}

func TestSymlinkHelpers(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	link := filepath.Join(tmp, "sub", "AGENTS.local.md")
	missingTarget := filepath.Join(tmp, "local", "AGENTS.local.md")

	if err := fsx.ReplaceSymlinkAtomic(link, missingTarget); err != nil {
		t.Fatalf("ReplaceSymlinkAtomic: %v", err)
	}
	same, err := fsx.SameSymlinkTarget(link, missingTarget)
	if err != nil {
		t.Fatalf("SameSymlinkTarget(missing): %v", err)
	}
	if !same {
		t.Error("SameSymlinkTarget(missing) = false, want true")
	}

	otherTarget := filepath.Join(tmp, "other.md")
	if err := fsx.ReplaceSymlinkAtomic(link, otherTarget); err != nil {
		t.Fatalf("ReplaceSymlinkAtomic replace: %v", err)
	}
	same, err = fsx.SameSymlinkTarget(link, otherTarget)
	if err != nil {
		t.Fatalf("SameSymlinkTarget(other): %v", err)
	}
	if !same {
		t.Error("SameSymlinkTarget(other) = false, want true")
	}
}

func TestTreeSHA256AndSwapDirAtomic(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(filepath.Join(src, "scripts"), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	script := filepath.Join(src, "scripts", "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write run.sh: %v", err)
	}
	if err := os.Symlink("../SKILL.md", filepath.Join(src, "scripts", "ref.md")); err != nil {
		t.Fatalf("symlink ref.md: %v", err)
	}

	d1, err := fsx.TreeSHA256(src, ".agentctl-managed.json")
	if err != nil {
		t.Fatalf("TreeSHA256 d1: %v", err)
	}

	// Copy with marker omitted from digest.
	dst := filepath.Join(tmp, "dst")
	if err := fsx.CopyTree(src, dst, ".agentctl-managed.json", []byte(`{"digest":"`+d1+`"}`)); err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	d2, err := fsx.TreeSHA256(dst, ".agentctl-managed.json")
	if err != nil {
		t.Fatalf("TreeSHA256 d2: %v", err)
	}
	if d1 != d2 {
		t.Errorf("TreeSHA256 copied mismatch: got %s, want %s", d2, d1)
	}

	// Exec bit flip must change digest.
	if err := os.Chmod(filepath.Join(dst, "scripts", "run.sh"), 0o644); err != nil {
		t.Fatalf("chmod run.sh: %v", err)
	}
	d3, err := fsx.TreeSHA256(dst, ".agentctl-managed.json")
	if err != nil {
		t.Fatalf("TreeSHA256 d3: %v", err)
	}
	if d3 == d1 {
		t.Error("TreeSHA256 did not detect exec-bit change")
	}

	// Swap directory over existing read-only target.
	parent := filepath.Join(tmp, "skills")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("mkdir parent: %v", err)
	}
	if err := fsx.CopyTree(src, filepath.Join(parent, "ws-skill"), ".agentctl-managed.json", []byte("old")); err != nil {
		t.Fatalf("CopyTree existing: %v", err)
	}
	if err := os.Chmod(filepath.Join(parent, "ws-skill", "SKILL.md"), 0o444); err != nil {
		t.Fatalf("chmod SKILL.md: %v", err)
	}
	staged := filepath.Join(parent, ".agentctl-tmp-ws-skill")
	if err := fsx.CopyTree(src, staged, ".agentctl-managed.json", []byte("new")); err != nil {
		t.Fatalf("CopyTree staged: %v", err)
	}
	if err := fsx.SwapDirAtomic(parent, "ws-skill", staged); err != nil {
		t.Fatalf("SwapDirAtomic: %v", err)
	}
	markerBytes, err := os.ReadFile(filepath.Join(parent, "ws-skill", ".agentctl-managed.json"))
	if err != nil {
		t.Fatalf("read swapped marker: %v", err)
	}
	if string(markerBytes) != "new" {
		t.Errorf("swapped marker = %q, want %q", markerBytes, "new")
	}
}

func TestAcquireLockExclusionAndCancel(t *testing.T) {
	t.Parallel()

	lockPath := filepath.Join(t.TempDir(), ".agentctl.lock")
	unlock, err := fsx.AcquireLock(t.Context(), lockPath)
	if err != nil {
		t.Fatalf("AcquireLock 1: %v", err)
	}

	waitCtx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
	defer cancel()
	if _, err := fsx.AcquireLock(waitCtx, lockPath); err == nil {
		_ = unlock()
		t.Fatal("AcquireLock 2 succeeded while lock held")
	}

	if err := unlock(); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	unlock2, err := fsx.AcquireLock(t.Context(), lockPath)
	if err != nil {
		t.Fatalf("AcquireLock after unlock: %v", err)
	}
	if err := unlock2(); err != nil {
		t.Fatalf("unlock2: %v", err)
	}
}
