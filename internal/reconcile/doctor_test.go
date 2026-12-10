package reconcile_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
)

func TestDoctorThresholdsZeroWritesAndStatuses(t *testing.T) {
	cfg, wsDir, _ := seedGlobalAndWorkspace(t, true)
	opts := reconcile.Options{ExecPath: "/bin/sh"}

	// Before apply: doctor reports fail (drift) and exits unhealthy without writing anything.
	docBefore, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor before apply: %v", err)
	}
	if docBefore.Healthy {
		t.Error("RunDoctor before apply healthy = true, want false due to pending reconcile actions")
	}
	if _, err := os.Lstat(filepath.Join(cfg.Harnesses.Paths.Codex, "AGENTS.md")); err == nil {
		t.Fatal("RunDoctor mutated filesystem")
	}

	// Apply cleanly first.
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// Tracked AGENTS.md + CLAUDE.md + soft size warnings (20,500 B expanded Antigravity & 33 KiB Codex) -> warn only, Healthy=true (exit 0).
	ws := cfg.Workspaces["demo"]
	if err := os.WriteFile(ws.LocalRules, []byte(strings.Repeat("x", 20500)), 0o644); err != nil {
		t.Fatalf("write soft-warn local rules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "AGENTS.md"), []byte("@[local rules](AGENTS.local.md)\n"), 0o644); err != nil {
		t.Fatalf("write include AGENTS.md: %v", err)
	}
	// Sync updated AGENTS.md into .claude/rules/demo.md so reconcile check stays clean (SkipTracked-only).
	pSync, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan sync: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), pSync, opts); err != nil {
		t.Fatalf("Execute sync: %v", err)
	}

	// Set global AGENTS.md > 33 KiB to trigger Codex 32 KiB soft warning as well.
	if err := os.Chmod(filepath.Join(cfg.AgentHome, "AGENTS.md"), 0o644); err != nil {
		t.Fatalf("chmod global AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.AgentHome, "AGENTS.md"), []byte(strings.Repeat("a ", 17000)), 0o444); err != nil {
		t.Fatalf("write large global AGENTS.md: %v", err)
	}

	docWarnOnly, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor warn-only: %v", err)
	}
	if !docWarnOnly.Healthy {
		t.Fatalf("RunDoctor warn-only Healthy = false, want true (checks=%+v)", docWarnOnly.Checks)
	}

	// Exceed Antigravity 24,000 B hard cap -> Healthy=false (exit 1).
	if err := os.WriteFile(ws.LocalRules, []byte(strings.Repeat("y", 24500)), 0o644); err != nil {
		t.Fatalf("write hard-fail local rules: %v", err)
	}
	docHardFail, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor hard fail: %v", err)
	}
	if docHardFail.Healthy {
		t.Fatal("RunDoctor >24000B expanded rules Healthy = true, want false")
	}

	// Reset local rules below soft cap, break core.hooksPath and enable format with missing oxfmt on PATH -> both fail.
	if err := os.WriteFile(ws.LocalRules, []byte("# ok\n"), 0o644); err != nil {
		t.Fatalf("reset local rules: %v", err)
	}
	runGit(t, wsDir, "config", "--local", "--unset", "core.hooksPath")
	cfg.Check.Format = true
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath git: %v", err)
	}
	binDir := t.TempDir()
	if err := os.Symlink(gitBin, filepath.Join(binDir, "git")); err != nil {
		t.Fatalf("symlink git: %v", err)
	}
	t.Setenv("PATH", binDir)

	docHooksAndFmt, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor hooks+fmt: %v", err)
	}
	if docHooksAndFmt.Healthy {
		t.Fatal("RunDoctor unset hooksPath + missing oxfmt Healthy = true, want false")
	}
	var hooksStatus, fmtStatus reconcile.DoctorStatus
	for _, c := range docHooksAndFmt.Checks {
		if c.Name == "hooks" {
			hooksStatus = c.Status
		}
		if c.Name == "formatter" {
			fmtStatus = c.Status
		}
	}
	if hooksStatus != reconcile.StatusFail || fmtStatus != reconcile.StatusFail {
		t.Errorf("hooks=%s formatter=%s, want both fail", hooksStatus, fmtStatus)
	}
}

func TestDoctorHandlesMissingDirectoriesWithoutCrashing(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	cfg, err := config.DefaultConfig(filepath.Join(tmp, "agents"), filepath.Join(tmp, "home"))
	if err != nil {
		t.Fatalf("DefaultConfig: %v", err)
	}
	cfg.Workspaces = map[config.WorkspaceID]config.WorkspaceConfig{
		"missing": {
			ID:                 "missing",
			Path:               filepath.Join(tmp, "absent-ws"),
			CodeRoots:          []string{filepath.Join(tmp, "absent-root")},
			ExtraDirs:          []string{filepath.Join(tmp, "absent-extra")},
			LocalRules:         filepath.Join(tmp, "absent-local.md"),
			LocalRulesExplicit: true,
		},
	}

	rep, err := reconcile.RunDoctor(t.Context(), cfg, reconcile.Options{ExecPath: "/bin/sh"})
	if err != nil {
		t.Fatalf("RunDoctor missing dirs errored: %v", err)
	}
	if rep.Healthy {
		t.Fatal("RunDoctor missing dirs Healthy = true, want false")
	}
}
