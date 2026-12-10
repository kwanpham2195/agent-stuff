package source_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/source"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func seedUpstreamRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "context", "templates"), 0o755); err != nil {
		t.Fatalf("mkdir templates: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatalf("mkdir scripts: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "references"), 0o755); err != nil {
		t.Fatalf("mkdir skills/references: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "alpha", "scripts"), 0o755); err != nil {
		t.Fatalf("mkdir skills/alpha/scripts: %v", err)
	}

	files := map[string]struct {
		content string
		mode    fs.FileMode
	}{
		"AGENTS.md":                     {content: "# Global Agents\n", mode: 0o644},
		"model-policy.yaml":             {content: "t3:\n  max_thinking: high\n", mode: 0o644},
		"context/templates/work.md":     {content: "# Work\n", mode: 0o644},
		"scripts/find-sessions.py":      {content: "#!/usr/bin/env python3\nprint('ok')\n", mode: 0o644},
		"skills/references/guide.md":    {content: "# Ref Guide\n", mode: 0o644},
		"skills/alpha/SKILL.md":         {content: "---\nname: alpha\ndescription: alpha\n---\n", mode: 0o644},
		"skills/alpha/scripts/probe.sh": {content: "#!/bin/sh\necho ok\n", mode: 0o755},
		"skills/__pycache__/skip.pyc":   {content: "ignored", mode: 0o644},
		"skills/.DS_Store":              {content: "ignored", mode: 0o644},
	}

	runGit(t, filepath.Dir(dir), "init", dir)
	runGit(t, dir, "checkout", "-b", "main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")

	for rel, spec := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(spec.content), spec.mode); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "initial")
}

func TestSyncLifecycleCrashRecoveryAndPrivatePreservation(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	upstream := filepath.Join(tmp, "upstream")
	seedUpstreamRepo(t, upstream)

	cacheDir := filepath.Join(tmp, "cache")
	agentHome := filepath.Join(tmp, "agent-home")
	if err := os.MkdirAll(filepath.Join(agentHome, "skills", "private-skill"), 0o755); err != nil {
		t.Fatalf("mkdir private-skill: %v", err)
	}
	userMD := filepath.Join(agentHome, "USER.md")
	localPolicy := filepath.Join(agentHome, "model-policy.local.yaml")
	privateSkill := filepath.Join(agentHome, "skills", "private-skill", "SKILL.md")
	for _, f := range []string{userMD, localPolicy, privateSkill} {
		if err := os.WriteFile(f, []byte("keep-private"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}

	opts := source.SyncOptions{
		CacheDir:   cacheDir,
		AgentHome:  agentHome,
		SourceRepo: upstream,
		PinnedRef:  "main",
	}
	res1, err := source.Sync(t.Context(), opts)
	if err != nil {
		t.Fatalf("Sync 1: %v", err)
	}
	if res1.Written != 7 || res1.Removed != 0 {
		t.Errorf("Sync 1 result = %+v, want Written=7 Removed=0", res1)
	}

	// Verify 0444 / 0555 modes, skills/references, context/templates, and ignored files.
	modeChecks := map[string]fs.FileMode{
		"AGENTS.md":                     0o444,
		"model-policy.yaml":             0o444,
		"context/templates/work.md":     0o444,
		"skills/references/guide.md":    0o444,
		"skills/alpha/SKILL.md":         0o444,
		"scripts/find-sessions.py":      0o555,
		"skills/alpha/scripts/probe.sh": 0o555,
	}
	for rel, wantMode := range modeChecks {
		info, err := os.Stat(filepath.Join(agentHome, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("stat %s: %v", rel, err)
		}
		if got := info.Mode().Perm(); got != wantMode {
			t.Errorf("%s mode = %#o, want %#o", rel, got, wantMode)
		}
	}
	if _, err := os.Lstat(filepath.Join(agentHome, "skills", ".DS_Store")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected .DS_Store to be ignored")
	}

	// Corrupt permission of AGENTS.md to 0644 and re-run: mode drift must be repaired.
	if err := os.Chmod(filepath.Join(agentHome, "AGENTS.md"), 0o644); err != nil {
		t.Fatalf("chmod AGENTS.md: %v", err)
	}
	res2, err := source.Sync(t.Context(), opts)
	if err != nil {
		t.Fatalf("Sync 2: %v", err)
	}
	if res2.Written != 1 || res2.Unchanged != 6 {
		t.Errorf("Sync 2 result = %+v, want Written=1 Unchanged=6", res2)
	}

	// Update upstream: remove skills/alpha and update AGENTS.md.
	if err := os.WriteFile(filepath.Join(upstream, "AGENTS.md"), []byte("# Updated\n"), 0o644); err != nil {
		t.Fatalf("update AGENTS.md: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(upstream, "skills", "alpha")); err != nil {
		t.Fatalf("remove skills/alpha: %v", err)
	}
	runGit(t, upstream, "add", "-A")
	runGit(t, upstream, "commit", "-m", "drop alpha")

	// Simulate crash mid-sync: leave extra stale entry in phase-1 union state alongside partial file on disk.
	st, ok, err := source.LoadState(agentHome)
	if err != nil || !ok {
		t.Fatalf("LoadState: ok=%v err=%v", ok, err)
	}
	ghostRel := "skills/ghost/SKILL.md"
	ghostDest := filepath.Join(agentHome, filepath.FromSlash(ghostRel))
	if err := fsx.WriteFileAtomic(ghostDest, []byte("partial"), 0o444); err != nil {
		t.Fatalf("write ghostDest: %v", err)
	}
	st.Owned[ghostRel] = source.OwnedFile{Mode: "0444", SHA256: fsx.BytesSHA256([]byte("partial"))}
	data, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal crash state: %v", err)
	}
	if err := os.WriteFile(source.StatePath(agentHome), data, 0o644); err != nil {
		t.Fatalf("write crash state: %v", err)
	}

	res3, err := source.Sync(t.Context(), opts)
	if err != nil {
		t.Fatalf("Sync 3 crash recovery: %v", err)
	}
	if res3.Removed != 3 || res3.Written != 1 {
		t.Errorf("Sync 3 result = %+v, want Written=1 Removed=3", res3)
	}
	if _, err := os.Lstat(ghostDest); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected crashed ghost file to be cleaned up")
	}
	if _, err := os.Lstat(filepath.Join(agentHome, "skills", "alpha")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected empty skills/alpha parent to be pruned")
	}

	// Private unmanaged files remain untouched.
	for _, f := range []string{userMD, localPolicy, privateSkill} {
		got, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read private file %s: %v", f, err)
		}
		if string(got) != "keep-private" {
			t.Errorf("private file %s modified: %q", f, got)
		}
	}
}

func TestSyncRejectsSkillCollisionsWithoutPartialWrites(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	upstream := filepath.Join(tmp, "upstream")
	seedUpstreamRepo(t, upstream)

	agentHome := filepath.Join(tmp, "agent-home")
	conflictFile := filepath.Join(agentHome, "skills", "alpha", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(conflictFile), 0o755); err != nil {
		t.Fatalf("mkdir conflict: %v", err)
	}
	if err := os.WriteFile(conflictFile, []byte("private alpha"), 0o644); err != nil {
		t.Fatalf("write conflict: %v", err)
	}

	_, err := source.Sync(t.Context(), source.SyncOptions{
		CacheDir:   filepath.Join(tmp, "cache"),
		AgentHome:  agentHome,
		SourceRepo: upstream,
		PinnedRef:  "main",
	})
	if !errors.Is(err, source.ErrCollision) {
		t.Fatalf("Sync collision err = %v, want ErrCollision", err)
	}
	if _, statErr := os.Lstat(filepath.Join(agentHome, "AGENTS.md")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Error("Sync wrote AGENTS.md despite preflight collision")
	}
}
