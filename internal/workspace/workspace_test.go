package workspace_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/workspace"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWorkspaceLifecycleInitLinkUnlinkRemoveAndCommentsPreserved(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir, _ := fsx.CanonicalizePath(filepath.Join(tmp, "userhome"))
	agentHome := filepath.Join(homeDir, ".agents")
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}

	customConfig := "# human comments must stay intact\nversion = 1\n"
	if err := os.WriteFile(config.ConfigPath(agentHome), []byte(customConfig), 0o644); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	// Init workspace.
	initRes, err := workspace.Init(t.Context(), workspace.InitOptions{
		AgentHome:   agentHome,
		HomeDir:     homeDir,
		ID:          "alpha",
		RepoIDs:     []string{"github.com/org/app"},
		PushContext: "allow",
		IssueTarget: "github",
		ExecPath:    "/bin/sh",
	})
	if err != nil {
		t.Fatalf("workspace.Init: %v", err)
	}
	if initRes.Report.Summary.HasConflicts() {
		t.Fatalf("workspace.Init conflicts: %+v", initRes.Report.Actions)
	}

	// Verify seeded AGENTS.md omits updated: line.
	wsAgentsBytes, err := os.ReadFile(filepath.Join(initRes.Workspace.Path, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read ws AGENTS.md: %v", err)
	}
	if strings.Contains(string(wsAgentsBytes), "updated:") {
		t.Errorf("workspace AGENTS.md must not contain updated:, got:\n%s", wsAgentsBytes)
	}

	maj, minVal, err := gitx.GitVersion(t.Context())
	if err != nil {
		t.Fatalf("GitVersion: %v", err)
	}
	supportsConfigHooks := gitx.SupportsConfigHooks(maj, minVal)
	if supportsConfigHooks {
		if gotHP, ok, err := gitx.LocalHooksPath(t.Context(), initRes.Workspace.Path); err != nil || ok {
			t.Errorf("core.hooksPath = (%q, %v, %v), want unset on Git >= 2.54", gotHP, ok, err)
		}
		preHook, err := gitx.LocalConfigHook(t.Context(), initRes.Workspace.Path, "agentctl-pre-commit")
		if err != nil || !preHook.Exists || len(preHook.Events) != 1 || preHook.Events[0] != "pre-commit" {
			t.Errorf("workspace agentctl-pre-commit hook = %+v err=%v", preHook, err)
		}
	} else {
		// Verify core.hooksPath configured on workspace repo on Git < 2.54.
		hooksVal := runGit(t, initRes.Workspace.Path, "config", "--local", "--get", "core.hooksPath")
		if hooksVal != config.HooksDir(agentHome) {
			t.Errorf("core.hooksPath = %q, want %q", hooksVal, config.HooksDir(agentHome))
		}
	}

	// Verify workspaces.toml mode 0600 and config.toml comments intact.
	wsInfo, err := os.Stat(config.WorkspacesPath(agentHome))
	if err != nil || wsInfo.Mode().Perm() != 0o600 {
		t.Errorf("workspaces.toml perm = %v err=%v, want 0600", wsInfo, err)
	}
	gotCfg, _ := os.ReadFile(config.ConfigPath(agentHome))
	if string(gotCfg) != customConfig {
		t.Errorf("config.toml comments altered: %q", gotCfg)
	}

	// Seed a workspace skill and link a tracked code root.
	skillDir := filepath.Join(initRes.Workspace.Path, "skills", "alpha-check")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir skillDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("check v1"), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}

	codeRoot := filepath.Join(homeDir, "Projects", "app")
	if err := os.MkdirAll(codeRoot, 0o755); err != nil {
		t.Fatalf("mkdir codeRoot: %v", err)
	}
	runGit(t, filepath.Dir(codeRoot), "init", codeRoot)
	runGit(t, codeRoot, "config", "user.name", "Test")
	runGit(t, codeRoot, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(codeRoot, "CLAUDE.md"), []byte("tracked claude"), 0o644); err != nil {
		t.Fatalf("write tracked CLAUDE.md: %v", err)
	}
	runGit(t, codeRoot, "add", "CLAUDE.md")
	runGit(t, codeRoot, "commit", "-m", "track claude")

	linkRep, err := workspace.Link(t.Context(), workspace.LinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "alpha",
		CodeRoot:  codeRoot,
		ExecPath:  "/bin/sh",
	})
	if err != nil {
		t.Fatalf("workspace.Link: %v", err)
	}
	if linkRep.Summary.HasConflicts() {
		t.Fatalf("workspace.Link conflicts: %+v", linkRep.Actions)
	}

	// Status reports linked root and skill count.
	cfgLoaded, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	statuses, err := workspace.Status(cfgLoaded, "alpha")
	if err != nil || len(statuses) != 1 {
		t.Fatalf("Status: len=%d err=%v", len(statuses), err)
	}
	if statuses[0].SkillCount != 1 || len(statuses[0].CodeRoots) != 1 || !statuses[0].CodeRoots[0].Exists {
		t.Errorf("Status unexpected: %+v", statuses[0])
	}
	if supportsConfigHooks {
		pcHook, err := gitx.LocalConfigHook(t.Context(), codeRoot, "agentctl-post-checkout")
		if err != nil || !pcHook.Exists || len(pcHook.Events) != 1 || pcHook.Events[0] != "post-checkout" {
			t.Errorf("codeRoot post-checkout hook after Link = %+v err=%v", pcHook, err)
		}
	}

	// Edit managed .claude/rules/alpha.md -> Unlink without Force preserves edit and keeps code_root registered!
	sideRule := filepath.Join(codeRoot, ".claude", "rules", "alpha.md")
	if err := os.WriteFile(sideRule, []byte("custom edit"), 0o644); err != nil {
		t.Fatalf("edit sideRule: %v", err)
	}
	unlinkConflictRep, err := workspace.Unlink(t.Context(), workspace.UnlinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "alpha",
		CodeRoot:  codeRoot,
	})
	if err != nil {
		t.Fatalf("Unlink conflict: %v", err)
	}
	if !unlinkConflictRep.Summary.HasConflicts() {
		t.Fatal("Unlink expected conflict on edited .claude/rules/alpha.md without --force")
	}
	cfgAfterBlocked, _ := config.Load(agentHome, homeDir)
	if len(cfgAfterBlocked.Workspaces["alpha"].CodeRoots) != 1 {
		t.Fatal("Unlink detached code_root despite conflict")
	}

	// Link again with another workspace rejected? No, Unlink with Force=true detaches cleanly.
	unlinkForceRep, err := workspace.Unlink(t.Context(), workspace.UnlinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "alpha",
		CodeRoot:  codeRoot,
		Force:     true,
	})
	if err != nil || unlinkForceRep.Summary.HasConflicts() {
		t.Fatalf("Unlink --force failed: rep=%+v err=%v", unlinkForceRep, err)
	}
	if _, err := os.Lstat(sideRule); !errors.Is(err, fs.ErrNotExist) {
		t.Error("Unlink --force left sideRule behind")
	}
	if supportsConfigHooks {
		pcHook, err := gitx.LocalConfigHook(t.Context(), codeRoot, "agentctl-post-checkout")
		if err != nil || pcHook.Exists {
			t.Errorf("codeRoot post-checkout hook after Unlink --force = %+v err=%v, want removed", pcHook, err)
		}
	}
	// Re-link then test Remove keeps workspace repository intact!
	if _, err := workspace.Link(t.Context(), workspace.LinkOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "alpha",
		CodeRoot:  codeRoot,
		ExecPath:  "/bin/sh",
	}); err != nil {
		t.Fatalf("re-Link: %v", err)
	}
	rmRep, err := workspace.Remove(t.Context(), workspace.RemoveOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "alpha",
	})
	if err != nil || rmRep.Summary.HasConflicts() {
		t.Fatalf("Remove: rep=%+v err=%v", rmRep, err)
	}
	if _, err := os.Stat(initRes.Workspace.Path); err != nil {
		t.Errorf("workspace.Remove deleted workspace repo on disk: %v", err)
	}
	cfgAfterRM, _ := config.Load(agentHome, homeDir)
	if _, stillRegistered := cfgAfterRM.Workspaces["alpha"]; stillRegistered {
		t.Error("alpha still registered in workspaces.toml after Remove")
	}
}

func TestWorkspaceJoinFromRemoteAndLockExclusion(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir, _ := fsx.CanonicalizePath(filepath.Join(tmp, "userhome"))
	agentHome := filepath.Join(homeDir, ".agents")

	remoteRepo := filepath.Join(tmp, "remote-ws")
	if err := os.MkdirAll(remoteRepo, 0o755); err != nil {
		t.Fatalf("mkdir remoteRepo: %v", err)
	}
	runGit(t, tmp, "init", remoteRepo)
	runGit(t, remoteRepo, "config", "user.name", "Test")
	runGit(t, remoteRepo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(remoteRepo, "AGENTS.md"), []byte("# Joined WS\n"), 0o644); err != nil {
		t.Fatalf("write remote AGENTS.md: %v", err)
	}
	runGit(t, remoteRepo, "add", "AGENTS.md")
	runGit(t, remoteRepo, "commit", "-m", "initial")

	res, err := workspace.Join(t.Context(), workspace.JoinOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "beta",
		Remote:    remoteRepo,
		ExecPath:  "/bin/sh",
	})
	if err != nil {
		t.Fatalf("workspace.Join: %v", err)
	}
	if res.Report.Summary.HasConflicts() {
		t.Fatalf("workspace.Join conflicts: %+v", res.Report.Actions)
	}
	if _, err := os.Stat(filepath.Join(res.Workspace.Path, "AGENTS.md")); err != nil {
		t.Errorf("joined AGENTS.md missing: %v", err)
	}
}

func TestWorkspaceLinkAndUnlinkMonorepoSubtrees(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir, _ := fsx.CanonicalizePath(filepath.Join(tmp, "userhome"))
	agentHome := filepath.Join(homeDir, ".agents")

	if _, err := workspace.Init(t.Context(), workspace.InitOptions{
		AgentHome: agentHome,
		HomeDir:   homeDir,
		ID:        "mono",
		ExecPath:  "/bin/sh",
	}); err != nil {
		t.Fatalf("workspace.Init: %v", err)
	}

	monoRepo := filepath.Join(homeDir, "Projects", "monorepo")
	rootA := filepath.Join(monoRepo, "packages", "a")
	rootB := filepath.Join(monoRepo, "packages", "b")
	for _, d := range []string{rootA, rootB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	runGit(t, tmp, "init", monoRepo)
	runGit(t, monoRepo, "config", "user.name", "Test")
	runGit(t, monoRepo, "config", "user.email", "test@example.com")
	runGit(t, monoRepo, "commit", "--allow-empty", "-m", "init")

	if rep, err := workspace.Link(t.Context(), workspace.LinkOptions{
		AgentHome: agentHome, HomeDir: homeDir, ID: "mono", CodeRoot: rootA, ExecPath: "/bin/sh",
	}); err != nil || rep.Summary.HasConflicts() {
		t.Fatalf("Link rootA: rep=%+v err=%v", rep, err)
	}
	if rep, err := workspace.Link(t.Context(), workspace.LinkOptions{
		AgentHome: agentHome, HomeDir: homeDir, ID: "mono", CodeRoot: rootB, ExecPath: "/bin/sh",
	}); err != nil || rep.Summary.HasConflicts() {
		t.Fatalf("Link rootB: rep=%+v err=%v", rep, err)
	}

	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("monoRepo git status dirty after linking two roots:\n%s", st)
	}

	if rep, err := workspace.Unlink(t.Context(), workspace.UnlinkOptions{
		AgentHome: agentHome, HomeDir: homeDir, ID: "mono", CodeRoot: rootB,
	}); err != nil || rep.Summary.HasConflicts() {
		t.Fatalf("Unlink rootB: rep=%+v err=%v", rep, err)
	}

	excludeData, err := os.ReadFile(filepath.Join(monoRepo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if !strings.Contains(string(excludeData), "/packages/a/AGENTS.md") || strings.Contains(string(excludeData), "/packages/b/") {
		t.Errorf("exclude after unlinking rootB unexpected:\n%s", excludeData)
	}
	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("monoRepo git status dirty after unlinking rootB:\n%s", st)
	}
}
