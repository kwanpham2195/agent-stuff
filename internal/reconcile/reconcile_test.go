package reconcile_test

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
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
)

const seedDemoSkillV1 = "---\nname: demo-build\ndescription: Build workspace targets.\n---\nbuild v1\n"

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	runGit(t, filepath.Dir(dir), "init", dir)
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
}

func seedGlobalAndWorkspace(t *testing.T, trackedRepo bool) (config.Config, string, string) {
	t.Helper()
	tmp := t.TempDir()
	homeDir, _ := fsx.CanonicalizePath(filepath.Join(tmp, "userhome"))
	agentHome := filepath.Join(homeDir, ".agents")

	if err := os.MkdirAll(filepath.Join(agentHome, "skills", "commit"), 0o755); err != nil {
		t.Fatalf("mkdir global skill: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(agentHome, "skills", "references"), 0o755); err != nil {
		t.Fatalf("mkdir references: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentHome, "AGENTS.md"), []byte("# Global\n"), 0o444); err != nil {
		t.Fatalf("write global AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentHome, "skills", "commit", "SKILL.md"), []byte("commit"), 0o444); err != nil {
		t.Fatalf("write global SKILL.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentHome, "skills", "references", "ref.md"), []byte("ref"), 0o444); err != nil {
		t.Fatalf("write ref: %v", err)
	}

	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	initGitRepo(t, wsDir)
	if err := os.MkdirAll(filepath.Join(wsDir, "skills", "demo-build"), 0o755); err != nil {
		t.Fatalf("mkdir ws skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "AGENTS.md"), []byte("# Demo Workspace\n"), 0o644); err != nil {
		t.Fatalf("write ws AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "skills", "demo-build", "SKILL.md"), []byte(seedDemoSkillV1), 0o644); err != nil {
		t.Fatalf("write ws skill: %v", err)
	}
	localRules := filepath.Join(agentHome, "local", "demo", "AGENTS.local.md")
	if err := os.MkdirAll(filepath.Dir(localRules), 0o755); err != nil {
		t.Fatalf("mkdir local rules: %v", err)
	}
	if err := os.WriteFile(localRules, []byte("# Local notes\n"), 0o644); err != nil {
		t.Fatalf("write local rules: %v", err)
	}

	codeRoot := filepath.Join(homeDir, "Projects", "app")
	initGitRepo(t, codeRoot)
	if trackedRepo {
		if err := os.WriteFile(filepath.Join(codeRoot, "AGENTS.md"), []byte("repo agents\n"), 0o644); err != nil {
			t.Fatalf("write repo AGENTS.md: %v", err)
		}
		if err := os.WriteFile(filepath.Join(codeRoot, "CLAUDE.md"), []byte("repo claude\n"), 0o644); err != nil {
			t.Fatalf("write repo CLAUDE.md: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(codeRoot, ".claude", "rules"), 0o755); err != nil {
			t.Fatalf("mkdir repo rules: %v", err)
		}
		if err := os.WriteFile(filepath.Join(codeRoot, ".claude", "rules", "team-style.md"), []byte("keep me\n"), 0o644); err != nil {
			t.Fatalf("write team-style.md: %v", err)
		}
		runGit(t, codeRoot, "add", ".")
		runGit(t, codeRoot, "commit", "-m", "track repo rules")
	}

	// Create ~/.gemini/config with a third-party skill to prove K1 preservation.
	agSkills := filepath.Join(homeDir, ".gemini", "config", "skills")
	thirdPartyDir := filepath.Join(agSkills, "cua")
	if err := os.MkdirAll(thirdPartyDir, 0o755); err != nil {
		t.Fatalf("mkdir thirdPartyDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(thirdPartyDir, "SKILL.md"), []byte("third party"), 0o644); err != nil {
		t.Fatalf("write third party skill: %v", err)
	}

	cfg, err := config.DefaultConfig(agentHome, homeDir)
	if err != nil {
		t.Fatalf("DefaultConfig: %v", err)
	}
	cfg.Workspaces = map[config.WorkspaceID]config.WorkspaceConfig{
		"demo": {
			ID:         "demo",
			Path:       wsDir,
			CodeRoots:  []string{codeRoot},
			LocalRules: localRules,
		},
	}
	return cfg, wsDir, codeRoot
}

func TestApplyIdempotencyGlobalAndUntrackedCodeRoot(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	opts := reconcile.Options{ExecPath: "/bin/sh"}

	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 1: %v", err)
	}
	if plan1.Summary.HasConflicts() {
		t.Fatalf("unexpected conflicts in plan1: %+v", plan1.Actions)
	}
	rep1, err := reconcile.Execute(t.Context(), plan1, opts)
	if err != nil {
		t.Fatalf("Execute 1: %v", err)
	}
	if rep1.Summary.Create == 0 {
		t.Fatalf("Execute 1 created nothing: %+v", rep1.Summary)
	}

	// Second BuildPlan makes zero edits.
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 2: %v", err)
	}
	if plan2.Summary.HasDrift() || plan2.Summary.HasConflicts() {
		t.Fatalf("BuildPlan 2 expected zero drift/conflicts, got %+v", plan2.Actions)
	}

	// Verify git status clean in codeRoot and workspace repo.
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("codeRoot git status not clean:\n%s", st)
	}

	// Verify ~/.gemini/config/skills/ references NOT linked, commit linked, cua untouched.
	agSkills := filepath.Join(cfg.Harnesses.Paths.Antigravity, "skills")
	if _, err := os.Lstat(filepath.Join(agSkills, "references")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("references should not be symlinked into antigravity skills")
	}
	same, err := fsx.SameSymlinkTarget(filepath.Join(agSkills, "commit"), filepath.Join(cfg.AgentHome, "skills", "commit"))
	if err != nil || !same {
		t.Errorf("antigravity commit symlink wrong: same=%v err=%v", same, err)
	}
	cuaBytes, err := os.ReadFile(filepath.Join(agSkills, "cua", "SKILL.md"))
	if err != nil || string(cuaBytes) != "third party" {
		t.Errorf("third-party skill altered: %q err=%v", cuaBytes, err)
	}

	// Verify ~/.pi/agent absent -> not created on disk.
	if _, err := os.Lstat(cfg.Harnesses.Paths.Pi); !errors.Is(err, fs.ErrNotExist) {
		t.Error("pi directory should not be created when absent")
	}

	// Verify codeRoot .agents/skills/demo-build is a real managed folder copy (not symlink).
	skillInfo, err := os.Lstat(filepath.Join(codeRoot, ".agents", "skills", "demo-build"))
	if err != nil || skillInfo.Mode()&os.ModeSymlink != 0 || !skillInfo.IsDir() {
		t.Errorf("expected real directory for .agents/skills/demo-build, got mode=%v err=%v", skillInfo, err)
	}

	// Verify deleting local rules prunes dangling AGENTS.local.md and CLAUDE.local.md cleanly.
	if err := os.Remove(cfg.Workspaces["demo"].LocalRules); err != nil {
		t.Fatalf("remove local rules: %v", err)
	}
	plan3, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 3: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan3, opts); err != nil {
		t.Fatalf("Execute 3: %v", err)
	}
	for _, f := range []string{"AGENTS.local.md", "CLAUDE.local.md"} {
		if _, err := os.Lstat(filepath.Join(codeRoot, f)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s dangling link not pruned", f)
		}
	}
	_ = wsDir
}

func TestTrackedRepoSideRulesUntrackTransitionAndEditProtection(t *testing.T) {
	t.Parallel()

	cfg, _, codeRoot := seedGlobalAndWorkspace(t, true)
	opts := reconcile.Options{ExecPath: "/bin/sh"}

	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan tracked: %v", err)
	}
	if plan1.Summary.SkipTracked != 2 {
		t.Fatalf("SkipTracked = %d, want 2 (%+v)", plan1.Summary.SkipTracked, plan1.Actions)
	}
	if plan1.Summary.HasConflicts() {
		t.Fatalf("tracked plan conflicts: %+v", plan1.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute tracked: %v", err)
	}

	// Antigravity GEMINI.md symlink and Claude .claude/rules/demo.md copy exist, git status clean.
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("tracked codeRoot git status dirty:\n%s", st)
	}
	ruleCopy := filepath.Join(codeRoot, ".claude", "rules", "demo.md")
	ruleBytes, err := os.ReadFile(ruleCopy)
	if err != nil || string(ruleBytes) != "# Demo Workspace\n" {
		t.Fatalf(".claude/rules/demo.md = %q err=%v", ruleBytes, err)
	}
	// Existing repo .claude/rules/team-style.md untouched.
	teamBytes, err := os.ReadFile(filepath.Join(codeRoot, ".claude", "rules", "team-style.md"))
	if err != nil || string(teamBytes) != "keep me\n" {
		t.Fatalf("team-style.md altered: %q err=%v", teamBytes, err)
	}

	// F1: Edit managed copies locally (.claude/rules/demo.md and .agents/skills/demo-build/SKILL.md).
	if err := os.WriteFile(ruleCopy, []byte("local edit rule"), 0o644); err != nil {
		t.Fatalf("edit ruleCopy: %v", err)
	}
	skillCopyFile := filepath.Join(codeRoot, ".agents", "skills", "demo-build", "SKILL.md")
	if err := os.WriteFile(skillCopyFile, []byte("local edit skill"), 0o644); err != nil {
		t.Fatalf("edit skillCopyFile: %v", err)
	}

	planEdited, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan edited: %v", err)
	}
	if planEdited.Summary.Conflict != 2 {
		t.Fatalf("edited conflict count = %d, want 2 (%+v)", planEdited.Summary.Conflict, planEdited.Actions)
	}

	// Untrack CLAUDE.md and AGENTS.md without --force: edited ruleCopy preserved as Conflict; GEMINI.md removed cleanly.
	runGit(t, codeRoot, "rm", "--cached", "AGENTS.md", "CLAUDE.md")
	if err := os.Remove(filepath.Join(codeRoot, "AGENTS.md")); err != nil {
		t.Fatalf("rm AGENTS.md: %v", err)
	}
	if err := os.Remove(filepath.Join(codeRoot, "CLAUDE.md")); err != nil {
		t.Fatalf("rm CLAUDE.md: %v", err)
	}

	planUntrack, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan untrack: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planUntrack, opts); err != nil {
		t.Fatalf("Execute untrack: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(codeRoot, "GEMINI.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected stale GEMINI.md to be removed after AGENTS.md untracked")
	}
	gotRule, err := os.ReadFile(ruleCopy)
	if err != nil || string(gotRule) != "local edit rule" {
		t.Errorf("edited claude rule copy was lost during untrack without --force: %q err=%v", gotRule, err)
	}

	// Re-run with Force=true removes stale edited claude side rule and overwrites edited skill copy.
	forceOpts := reconcile.Options{Force: true, ExecPath: "/bin/sh"}
	planForce, err := reconcile.BuildPlan(t.Context(), cfg, forceOpts)
	if err != nil {
		t.Fatalf("BuildPlan force: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planForce, forceOpts); err != nil {
		t.Fatalf("Execute force: %v", err)
	}
	if _, err := os.Lstat(ruleCopy); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected stale edited claude rule to be removed under --force")
	}
	gotSkill, err := os.ReadFile(skillCopyFile)
	if err != nil || string(gotSkill) != seedDemoSkillV1 {
		t.Errorf("edited skill copy not restored under --force: %q err=%v", gotSkill, err)
	}
}

func TestUntrackedToTrackedTransitionAndForeignHooksProtection(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	// Foreign hooksPath on workspace repo must block without --force-hooks.
	runGit(t, wsDir, "config", "--local", "core.hooksPath", ".githooks")

	opts := reconcile.Options{ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeLegacy}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan foreign hooks: %v", err)
	}
	if !plan1.Summary.HasConflicts() {
		t.Fatal("expected Conflict for foreign core.hooksPath without --force-hooks")
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// Replace managed AGENTS.md symlink in codeRoot with a real tracked file and commit (F2).
	if err := os.Remove(filepath.Join(codeRoot, "AGENTS.md")); err != nil {
		t.Fatalf("remove AGENTS.md symlink: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeRoot, "AGENTS.md"), []byte("now tracked"), 0o644); err != nil {
		t.Fatalf("write tracked AGENTS.md: %v", err)
	}
	runGit(t, codeRoot, "add", "-f", "AGENTS.md")
	runGit(t, codeRoot, "commit", "-m", "track AGENTS.md")

	optsForceHooks := reconcile.Options{ForceHooks: true, ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeLegacy}
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, optsForceHooks)
	if err != nil {
		t.Fatalf("BuildPlan after tracking: %v", err)
	}
	if plan2.Summary.HasConflicts() {
		t.Fatalf("expected zero conflicts (SkipTracked + hooks update), got %+v", plan2.Actions)
	}
	if plan2.Summary.SkipTracked != 1 {
		t.Errorf("SkipTracked = %d, want 1", plan2.Summary.SkipTracked)
	}
}

func TestCleanupPreservesForeignAndTrackedFiles(t *testing.T) {
	t.Parallel()

	cfg, _, codeRoot := seedGlobalAndWorkspace(t, true)
	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// Add foreign symlink under .agents/skills/other and foreign GEMINI? No, GEMINI is ours; add foreign user exclude line.
	infoFile := filepath.Join(codeRoot, ".git", "info", "exclude")
	prevExclude, err := os.ReadFile(infoFile)
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if err := os.WriteFile(infoFile, append([]byte("*.tmp\n"), prevExclude...), 0o644); err != nil {
		t.Fatalf("write exclude: %v", err)
	}

	cleanupPlan, err := reconcile.BuildCleanupPlan(t.Context(), cfg.Workspaces["demo"], []string{codeRoot}, opts)
	if err != nil {
		t.Fatalf("BuildCleanupPlan: %v", err)
	}
	if cleanupPlan.Summary.HasConflicts() {
		t.Fatalf("unexpected cleanup conflicts: %+v", cleanupPlan.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), cleanupPlan, opts); err != nil {
		t.Fatalf("Execute cleanup: %v", err)
	}

	// Tracked files and repo .claude/rules/team-style.md and *.tmp exclude line survive.
	for _, survive := range []string{
		filepath.Join(codeRoot, "AGENTS.md"),
		filepath.Join(codeRoot, "CLAUDE.md"),
		filepath.Join(codeRoot, ".claude", "rules", "team-style.md"),
	} {
		if _, err := os.Lstat(survive); err != nil {
			t.Errorf("expected %s to survive cleanup: %v", survive, err)
		}
	}
	for _, removed := range []string{
		filepath.Join(codeRoot, "GEMINI.md"),
		filepath.Join(codeRoot, ".claude", "rules", "demo.md"),
		filepath.Join(codeRoot, ".agents", "workspace"),
		filepath.Join(codeRoot, ".agents", "skills", "demo-build"),
	} {
		if _, err := os.Lstat(removed); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected %s to be removed on cleanup", removed)
		}
	}
	afterExclude, err := os.ReadFile(infoFile)
	if err != nil {
		t.Fatalf("read exclude after cleanup: %v", err)
	}
	if !strings.HasPrefix(string(afterExclude), "*.tmp\n") || strings.Contains(string(afterExclude), "# BEGIN agentctl (demo)") {
		t.Errorf("exclude after cleanup unexpected:\n%s", afterExclude)
	}
}

func TestSubdirAndWorktreeExcludeAnchoring(t *testing.T) {
	t.Parallel()

	cfg, wsDir, _ := seedGlobalAndWorkspace(t, false)
	_ = wsDir
	monoRepo := cfg.Workspaces["demo"].CodeRoots[0]
	runGit(t, monoRepo, "commit", "--allow-empty", "-m", "root commit")

	subRoot := filepath.Join(monoRepo, "packages", "web")
	if err := os.MkdirAll(subRoot, 0o755); err != nil {
		t.Fatalf("mkdir subRoot: %v", err)
	}
	cfg.Workspaces["demo"] = func() config.WorkspaceConfig {
		ws := cfg.Workspaces["demo"]
		ws.CodeRoots = []string{subRoot}
		return ws
	}()

	opts := reconcile.Options{OnlyWorkspace: "demo", OnlyCodeRoot: subRoot, ExecPath: "/bin/sh"}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan subdir: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute subdir: %v", err)
	}

	excludeData, err := os.ReadFile(filepath.Join(monoRepo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if !strings.Contains(string(excludeData), "/packages/web/AGENTS.md") ||
		!strings.Contains(string(excludeData), "/packages/web/.agents/skills/.agentctl-*") {
		t.Errorf("exclude missing subdir root-anchored patterns:\n%s", excludeData)
	}
	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("monoRepo git status dirty after subdir reconcile:\n%s", st)
	}
}

func TestMultiRootMonorepoExcludeIdempotencyAndUnlink(t *testing.T) {
	t.Parallel()

	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	monoRepo := cfg.Workspaces["demo"].CodeRoots[0]
	runGit(t, monoRepo, "commit", "--allow-empty", "-m", "root commit")

	webRoot := filepath.Join(monoRepo, "packages", "web")
	apiRoot := filepath.Join(monoRepo, "packages", "api")
	for _, r := range []string{webRoot, apiRoot} {
		if err := os.MkdirAll(r, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", r, err)
		}
	}
	ws := cfg.Workspaces["demo"]
	ws.CodeRoots = []string{webRoot, apiRoot}
	cfg.Workspaces["demo"] = ws

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan multiroot 1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute multiroot 1: %v", err)
	}

	// Second apply/diff must show zero drift and exclude both subtrees cleanly.
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan multiroot 2: %v", err)
	}
	if plan2.Summary.HasDrift() || plan2.Summary.HasConflicts() {
		t.Fatalf("multiroot second plan drifted: %+v", plan2.Actions)
	}

	// Targeted OnlyCodeRoot link must preserve sibling root excludes too.
	onlyWebOpts := reconcile.Options{OnlyWorkspace: "demo", OnlyCodeRoot: webRoot, ExecPath: "/bin/sh"}
	planTargeted, err := reconcile.BuildPlan(t.Context(), cfg, onlyWebOpts)
	if err != nil {
		t.Fatalf("BuildPlan targeted web: %v", err)
	}
	if planTargeted.Summary.HasDrift() || planTargeted.Summary.HasConflicts() {
		t.Fatalf("targeted web plan clobbered excludes: %+v", planTargeted.Actions)
	}

	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("multiroot git status dirty:\n%s", st)
	}

	// Cleanup webRoot only: must leave apiRoot excluded and git status clean!
	cleanupPlan, err := reconcile.BuildCleanupPlan(t.Context(), ws, []string{webRoot}, opts)
	if err != nil {
		t.Fatalf("BuildCleanupPlan web: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanupPlan, opts); err != nil {
		t.Fatalf("Execute cleanup web: %v", err)
	}
	excludeData, err := os.ReadFile(filepath.Join(monoRepo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if strings.Contains(string(excludeData), "/packages/web/") {
		t.Errorf("exclude still contains unlinked webRoot:\n%s", excludeData)
	}
	if !strings.Contains(string(excludeData), "/packages/api/AGENTS.md") {
		t.Errorf("exclude dropped sibling apiRoot:\n%s", excludeData)
	}
	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("monoRepo git status dirty after web unlink:\n%s", st)
	}
}

func TestHooksPathTildeAndAgentHomeExpansion(t *testing.T) {
	t.Parallel()

	cfg, wsDir, _ := seedGlobalAndWorkspace(t, false)
	opts := reconcile.Options{ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeLegacy}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	for _, rawVal := range []string{"~/.agents/hooks", "$AGENT_HOME/hooks"} {
		runGit(t, wsDir, "config", "--local", "core.hooksPath", rawVal)
		p, err := reconcile.BuildPlan(t.Context(), cfg, opts)
		if err != nil {
			t.Fatalf("BuildPlan(%s): %v", rawVal, err)
		}
		if p.Summary.HasDrift() || p.Summary.HasConflicts() {
			t.Errorf("BuildPlan(%s) expected Keep without conflict, got %+v", rawVal, p.Actions)
		}
		doc, err := reconcile.RunDoctor(t.Context(), cfg, opts)
		if err != nil {
			t.Fatalf("RunDoctor(%s): %v", rawVal, err)
		}
		if !doc.Healthy {
			t.Errorf("RunDoctor(%s) unhealthy: %+v", rawVal, doc.Checks)
		}
	}
}

func TestAntigravityDisableTransitionsCopyToCodexSymlink(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	opts := reconcile.Options{ExecPath: "/bin/sh"}

	// First apply with antigravity + codex enabled -> creates managed folder copy.
	p1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), p1, opts); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}

	skillDest := filepath.Join(codeRoot, ".agents", "skills", "demo-build")
	skillFile := filepath.Join(skillDest, "SKILL.md")

	// Disable antigravity -> keep codex only; locally edited copy must block without --force.
	if err := os.WriteFile(skillFile, []byte("local edit"), 0o644); err != nil {
		t.Fatalf("edit skillFile: %v", err)
	}
	cfg.Harnesses.Enabled = []string{"codex"}

	pConflict, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan conflict: %v", err)
	}
	if pConflict.Summary.Conflict != 1 {
		t.Fatalf("expected 1 conflict converting edited skill copy to symlink, got %+v", pConflict.Actions)
	}
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("git status dirty on blocked conversion:\n%s", st)
	}

	// With --force, directory copy transitions to symlink to ws/skills/demo-build.
	forceOpts := reconcile.Options{Force: true, ExecPath: "/bin/sh"}
	pForce, err := reconcile.BuildPlan(t.Context(), cfg, forceOpts)
	if err != nil {
		t.Fatalf("BuildPlan force convert: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), pForce, forceOpts); err != nil {
		t.Fatalf("Execute force convert: %v", err)
	}
	same, err := fsx.SameSymlinkTarget(skillDest, filepath.Join(wsDir, "skills", "demo-build"))
	if err != nil || !same {
		t.Errorf("expected symlink after conversion, same=%v err=%v", same, err)
	}
	pSteady, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan steady: %v", err)
	}
	if pSteady.Summary.HasDrift() || pSteady.Summary.HasConflicts() {
		t.Errorf("expected zero drift after conversion, got %+v", pSteady.Actions)
	}
}

func TestTrackedClaudeSideRuleCleansManagedManifest(t *testing.T) {
	t.Parallel()

	cfg, _, codeRoot := seedGlobalAndWorkspace(t, true)
	opts := reconcile.Options{ExecPath: "/bin/sh"}
	p1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), p1, opts); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}

	// Force-track .claude/rules/demo.md in Git; next apply should prune .agentctl-managed.json cleanly.
	runGit(t, codeRoot, "add", "-f", ".claude/rules/demo.md")
	runGit(t, codeRoot, "commit", "-m", "track demo.md")

	p2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 2: %v", err)
	}
	if p2.Summary.HasConflicts() {
		t.Fatalf("unexpected conflicts: %+v", p2.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), p2, opts); err != nil {
		t.Fatalf("Execute 2: %v", err)
	}

	if _, err := os.Stat(filepath.Join(codeRoot, ".claude", "rules", "demo.md")); err != nil {
		t.Errorf("tracked .claude/rules/demo.md should survive: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(codeRoot, ".claude", "rules", ".agentctl-managed.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("expected empty .claude/rules/.agentctl-managed.json to be removed")
	}
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("git status dirty after tracking side rule:\n%s", st)
	}
}

func TestSkipTrackedGuardsForClaudeOnlyAndTrackedLocalRules(t *testing.T) {
	t.Parallel()

	cfg, _, codeRoot := seedGlobalAndWorkspace(t, true)
	// Also track AGENTS.local.md and CLAUDE.local.md with local rules present.
	if err := os.WriteFile(filepath.Join(codeRoot, "AGENTS.local.md"), []byte("tracked local\n"), 0o644); err != nil {
		t.Fatalf("write AGENTS.local.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeRoot, "CLAUDE.local.md"), []byte("tracked claude local\n"), 0o644); err != nil {
		t.Fatalf("write CLAUDE.local.md: %v", err)
	}
	runGit(t, codeRoot, "add", "-f", "AGENTS.local.md", "CLAUDE.local.md")
	runGit(t, codeRoot, "commit", "-m", "track local rules")

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	pAll, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan all: %v", err)
	}
	if pAll.Summary.SkipTracked != 4 {
		t.Errorf("SkipTracked (AGENTS, CLAUDE, AGENTS.local, CLAUDE.local) = %d, want 4 (%+v)", pAll.Summary.SkipTracked, pAll.Actions)
	}

	// Claude-only must NOT emit SkipTracked for AGENTS.md or AGENTS.local.md.
	cfg.Harnesses.Enabled = []string{"claude"}
	pClaudeOnly, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan claude-only: %v", err)
	}
	if pClaudeOnly.Summary.SkipTracked != 2 {
		t.Errorf("SkipTracked (claude-only) = %d, want 2 (%+v)", pClaudeOnly.Summary.SkipTracked, pClaudeOnly.Actions)
	}
}

func TestWorktreeAndNestedSubtreeCleanupPreservesSiblingExcludes(t *testing.T) {
	t.Parallel()

	// 1. Linked worktrees sharing <common-dir>/info/exclude.
	cfg, _, mainRepo := seedGlobalAndWorkspace(t, false)
	runGit(t, mainRepo, "commit", "--allow-empty", "-m", "root commit")

	wt := filepath.Join(filepath.Dir(mainRepo), "app-wt")
	runGit(t, mainRepo, "worktree", "add", wt, "-b", "wt-branch")
	canonWT, _ := fsx.CanonicalizePath(wt)

	ws := cfg.Workspaces["demo"]
	ws.CodeRoots = []string{mainRepo, canonWT}
	cfg.Workspaces["demo"] = ws

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	pWT, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan worktree: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), pWT, opts); err != nil {
		t.Fatalf("Execute worktree: %v", err)
	}

	// Unlinking wt while mainRepo stays linked must leave mainRepo excludes intact and git status clean.
	cleanWT, err := reconcile.BuildCleanupPlan(t.Context(), ws, []string{canonWT}, opts)
	if err != nil {
		t.Fatalf("BuildCleanupPlan worktree: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanWT, opts); err != nil {
		t.Fatalf("Execute cleanup worktree: %v", err)
	}
	if st := runGit(t, mainRepo, "status", "--short"); st != "" {
		t.Errorf("mainRepo git status dirty after unlinking shared worktree:\n%s", st)
	}

	// 2. Nested non-root subtrees packages/ and packages/web/ in the same workspace & repo.
	cfg2, _, monoRepo := seedGlobalAndWorkspace(t, false)
	runGit(t, monoRepo, "commit", "--allow-empty", "-m", "root commit")
	parentSub := filepath.Join(monoRepo, "packages")
	childSub := filepath.Join(parentSub, "web")
	if err := os.MkdirAll(childSub, 0o755); err != nil {
		t.Fatalf("mkdir childSub: %v", err)
	}
	ws2 := cfg2.Workspaces["demo"]
	ws2.CodeRoots = []string{parentSub, childSub}
	cfg2.Workspaces["demo"] = ws2

	pNested, err := reconcile.BuildPlan(t.Context(), cfg2, opts)
	if err != nil {
		t.Fatalf("BuildPlan nested: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), pNested, opts); err != nil {
		t.Fatalf("Execute nested: %v", err)
	}

	// Unlink parentSub while childSub stays linked: childSub stays excluded cleanly.
	cleanParent, err := reconcile.BuildCleanupPlan(t.Context(), ws2, []string{parentSub}, opts)
	if err != nil {
		t.Fatalf("BuildCleanupPlan parentSub: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanParent, opts); err != nil {
		t.Fatalf("Execute cleanup parentSub: %v", err)
	}
	excludeData, err := os.ReadFile(filepath.Join(monoRepo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if strings.Contains(string(excludeData), "/packages/AGENTS.md") {
		t.Errorf("exclude still contains detached parentSub:\n%s", excludeData)
	}
	if !strings.Contains(string(excludeData), "/packages/web/AGENTS.md") {
		t.Errorf("exclude dropped nested childSub:\n%s", excludeData)
	}
	if st := runGit(t, monoRepo, "status", "--short"); st != "" {
		t.Errorf("monoRepo git status dirty after unlinking parentSub:\n%s", st)
	}
}

func TestAntigravityPreservesInstallerDirectoryAndFlagsFilesOrForeignSymlinks(t *testing.T) {
	t.Parallel()

	cfg, _, _ := seedGlobalAndWorkspace(t, false)
	agSkills := filepath.Join(cfg.Harnesses.Paths.Antigravity, "skills")

	// Seed a real installer directory matching the public "commit" skill name.
	installerDir := filepath.Join(agSkills, "commit")
	if err := os.MkdirAll(installerDir, 0o755); err != nil {
		t.Fatalf("mkdir installerDir: %v", err)
	}
	installerFile := filepath.Join(installerDir, "SKILL.md")
	if err := os.WriteFile(installerFile, []byte("installer commit skill\n"), 0o644); err != nil {
		t.Fatalf("write installerFile: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.Summary.HasConflicts() {
		t.Fatalf("unexpected conflict for installer skill dir: %+v", plan.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	recheck, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("recheck BuildPlan: %v", err)
	}
	if recheck.Summary.HasDrift() || recheck.Summary.HasConflicts() {
		t.Fatalf("expected clean idempotent recheck, got %+v", recheck.Actions)
	}
	kept := false
	for _, a := range recheck.Actions {
		if a.Path == installerDir && a.Kind == reconcile.ActionKeep {
			kept = true
		}
	}
	if !kept {
		t.Errorf("expected ActionKeep for installer directory %s, got %+v", installerDir, recheck.Actions)
	}
	if got, err := os.ReadFile(installerFile); err != nil || string(got) != "installer commit skill\n" {
		t.Errorf("installer directory modified: %q err=%v", got, err)
	}

	doc, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("RunDoctor: %v", err)
	}
	if !doc.Healthy {
		t.Errorf("RunDoctor expected healthy with installer directory preserved, got %+v", doc.Checks)
	}

	// Regular files or foreign symlinks at a skill destination still report ActionConflict.
	for _, kind := range []string{"file", "foreign-symlink"} {
		extraSkill := filepath.Join(cfg.AgentHome, "skills", "conflict-"+kind)
		if err := os.MkdirAll(extraSkill, 0o755); err != nil {
			t.Fatalf("mkdir extraSkill: %v", err)
		}
		if err := os.WriteFile(filepath.Join(extraSkill, "SKILL.md"), []byte("---\nname: conflict-"+kind+"\n---\n"), 0o644); err != nil {
			t.Fatalf("write extraSkill: %v", err)
		}
		dest := filepath.Join(agSkills, "conflict-"+kind)
		if kind == "file" {
			if err := os.WriteFile(dest, []byte("stray file"), 0o644); err != nil {
				t.Fatalf("write stray file: %v", err)
			}
		} else {
			if err := os.Symlink(filepath.Join(cfg.HomeDir, "elsewhere"), dest); err != nil {
				t.Fatalf("symlink foreign: %v", err)
			}
		}

		p2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
		if err != nil {
			t.Fatalf("BuildPlan(%s): %v", kind, err)
		}
		foundConflict := false
		for _, a := range p2.Actions {
			if a.Path == dest && a.Kind == reconcile.ActionConflict {
				foundConflict = true
			}
		}
		if !foundConflict {
			t.Errorf("expected ActionConflict for %s at %s, got %+v", kind, dest, p2.Actions)
		}
	}
}

func TestGitConfigHooksCoexistenceMigrationWorktreeAndDoctor(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	webRoot := filepath.Join(codeRoot, "packages", "web")
	if err := os.MkdirAll(webRoot, 0o755); err != nil {
		t.Fatalf("mkdir webRoot: %v", err)
	}
	ws := cfg.Workspaces["demo"]
	ws.CodeRoots = append(ws.CodeRoots, webRoot)
	cfg.Workspaces["demo"] = ws

	// Pre-configure a foreign core.hooksPath (.husky) on the workspace repo.
	huskyDir := filepath.Join(wsDir, ".husky")
	if err := os.MkdirAll(huskyDir, 0o755); err != nil {
		t.Fatalf("mkdir huskyDir: %v", err)
	}
	runGit(t, wsDir, "config", "--local", "core.hooksPath", ".husky")

	opts := reconcile.Options{ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeConfig}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan config hooks: %v", err)
	}
	if plan1.Summary.HasConflicts() {
		t.Fatalf("expected zero conflicts with foreign .husky core.hooksPath, got %+v", plan1.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute config hooks: %v", err)
	}

	// Foreign core.hooksPath survives; all 5 workspace config hooks and code-root post-checkout are installed.
	if gotHP, ok, err := gitx.LocalHooksPath(t.Context(), wsDir); err != nil || !ok || gotHP != ".husky" {
		t.Errorf("foreign core.hooksPath = (%q, %v, %v), want (.husky, true, nil)", gotHP, ok, err)
	}
	for _, ev := range hook.WorkspaceConfigHookEvents {
		gotHook, err := gitx.LocalConfigHook(t.Context(), wsDir, hook.GitConfigHookName(ev))
		if err != nil || !gotHook.Exists || len(gotHook.Events) != 1 || gotHook.Events[0] != ev {
			t.Errorf("workspace hook %s missing or invalid: %+v err=%v", ev, gotHook, err)
		}
	}
	gotCRHook, err := gitx.LocalConfigHook(t.Context(), codeRoot, hook.GitConfigHookName("post-checkout"))
	if err != nil || !gotCRHook.Exists || len(gotCRHook.Events) != 1 || gotCRHook.Events[0] != "post-checkout" {
		t.Fatalf("codeRoot post-checkout hook missing: %+v err=%v", gotCRHook, err)
	}

	// Switch workspace repo to legacy $AGENT_HOME/hooks core.hooksPath -> next apply installs/verifies config hooks BEFORE unsetting it.
	runGit(t, wsDir, "config", "--local", "core.hooksPath", config.HooksDir(cfg.AgentHome))
	runGit(t, wsDir, "config", "--local", "--remove-section", "hook.agentctl-pre-commit")
	planMigrate, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan migrate legacy hooksPath: %v", err)
	}
	setHookIdx := -1
	unsetHooksPathIdx := -1
	for i, a := range planMigrate.Actions {
		if a.Path == wsDir+"#hook.agentctl-pre-commit" && a.Kind == reconcile.ActionCreate {
			setHookIdx = i
		}
		if a.Path == wsDir && a.Kind == reconcile.ActionRemove {
			unsetHooksPathIdx = i
		}
	}
	if setHookIdx < 0 || unsetHooksPathIdx <= setHookIdx {
		t.Fatalf("expected hook creation before legacy core.hooksPath removal: setIdx=%d unsetIdx=%d actions=%+v", setHookIdx, unsetHooksPathIdx, planMigrate.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), planMigrate, opts); err != nil {
		t.Fatalf("Execute migrate: %v", err)
	}
	if gotHP, ok, err := gitx.LocalHooksPath(t.Context(), wsDir); err != nil || ok {
		t.Errorf("legacy core.hooksPath still set after migration: (%q, %v, %v)", gotHP, ok, err)
	}

	// Registering another workspace's repo as a code_root of an earlier workspace must not double-plan hook.agentctl-post-checkout.
	cfgCross := cfg
	cfgCross.Workspaces = map[config.WorkspaceID]config.WorkspaceConfig{
		"demo": {
			ID:         ws.ID,
			Path:       ws.Path,
			CodeRoots:  []string{codeRoot, webRoot, filepath.Join(filepath.Dir(wsDir), "zeta")},
			LocalRules: ws.LocalRules,
		},
		"zeta": {
			ID:   "zeta",
			Path: filepath.Join(filepath.Dir(wsDir), "zeta"),
		},
	}
	zetaRepo := cfgCross.Workspaces["zeta"].Path
	initGitRepo(t, zetaRepo)
	if err := os.WriteFile(filepath.Join(zetaRepo, "AGENTS.md"), []byte("# Zeta WS\n"), 0o644); err != nil {
		t.Fatalf("write zeta AGENTS.md: %v", err)
	}
	planCross, err := reconcile.BuildPlan(t.Context(), cfgCross, opts)
	if err != nil {
		t.Fatalf("BuildPlan cross-workspace: %v", err)
	}
	zetaPostCheckoutCount := 0
	for _, a := range planCross.Actions {
		if a.Path == zetaRepo+"#hook.agentctl-post-checkout" {
			zetaPostCheckoutCount++
		}
	}
	if zetaPostCheckoutCount != 1 {
		t.Errorf("zeta post-checkout hook planned %d times, want 1", zetaPostCheckoutCount)
	}

	// Partial cleanup of webRoot preserves shared hook.agentctl-post-checkout; cleaning all roots removes it.
	cleanPartial, err := reconcile.BuildCleanupPlan(t.Context(), ws, []string{webRoot}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan partial: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanPartial, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute partial cleanup: %v", err)
	}
	if afterPartial, err := gitx.LocalConfigHook(t.Context(), codeRoot, hook.GitConfigHookName("post-checkout")); err != nil || !afterPartial.Exists {
		t.Errorf("partial monorepo cleanup removed shared post-checkout hook: %+v err=%v", afterPartial, err)
	}

	cleanAll, err := reconcile.BuildCleanupPlan(t.Context(), ws, []string{codeRoot, webRoot}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan all: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanAll, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute full cleanup: %v", err)
	}
	if afterAll, err := gitx.LocalConfigHook(t.Context(), codeRoot, hook.GitConfigHookName("post-checkout")); err != nil || afterAll.Exists {
		t.Errorf("full cleanup left post-checkout hook behind: %+v err=%v", afterAll, err)
	}

	// Re-apply cleanly and verify Git >= 2.54 doctor + live foreign core.hooksPath coexistence execution.
	planReapply, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan reapply: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planReapply, opts); err != nil {
		t.Fatalf("Execute reapply: %v", err)
	}

	maj, minVal, err := gitx.GitVersion(t.Context())
	if err != nil {
		t.Fatalf("GitVersion: %v", err)
	}
	if gitx.SupportsConfigHooks(maj, minVal) {
		docOK, err := reconcile.RunDoctor(t.Context(), cfg, opts)
		if err != nil {
			t.Fatalf("RunDoctor clean config hooks: %v", err)
		}
		if !docOK.Healthy {
			t.Fatalf("RunDoctor clean config hooks unhealthy: %+v", docOK.Checks)
		}

		// Disabling hook.agentctl-pre-commit makes doctor fail.
		runGit(t, wsDir, "config", "--local", "hook.agentctl-pre-commit.enabled", "false")
		docDisabled, err := reconcile.RunDoctor(t.Context(), cfg, opts)
		if err != nil {
			t.Fatalf("RunDoctor disabled config hook: %v", err)
		}
		if docDisabled.Healthy {
			t.Fatal("RunDoctor reported healthy despite disabled hook.agentctl-pre-commit")
		}
		runGit(t, wsDir, "config", "--local", "--unset", "hook.agentctl-pre-commit.enabled")

		// Real Git commit with foreign .husky/pre-commit + hook.agentctl-pre-commit runs both once!
		logFile := filepath.Join(t.TempDir(), "hook-runs.log")
		fakeBin := filepath.Join(t.TempDir(), "fake-agentctl")
		fakeScript := "#!/bin/sh\necho \"agentctl:$*\" >> '" + logFile + "'\n"
		if err := os.WriteFile(fakeBin, []byte(fakeScript), 0o755); err != nil {
			t.Fatalf("write fakeBin: %v", err)
		}
		huskyPreCommit := filepath.Join(huskyDir, "pre-commit")
		huskyScript := "#!/bin/sh\necho husky >> '" + logFile + "'\n"
		if err := os.WriteFile(huskyPreCommit, []byte(huskyScript), 0o755); err != nil {
			t.Fatalf("write husky pre-commit: %v", err)
		}
		runGit(t, wsDir, "config", "--local", "core.hooksPath", ".husky")
		if err := gitx.SetConfigHook(t.Context(), wsDir, hook.GitConfigHookName("pre-commit"), "pre-commit", hook.RenderConfigHookCommand("pre-commit", fakeBin, "")); err != nil {
			t.Fatalf("SetConfigHook fakeBin pre-commit: %v", err)
		}
		if err := os.WriteFile(filepath.Join(wsDir, "notes.txt"), []byte("hello\n"), 0o644); err != nil {
			t.Fatalf("write notes.txt: %v", err)
		}
		runGit(t, wsDir, "add", "notes.txt")
		commitCmd := exec.CommandContext(t.Context(), "git", "-C", wsDir, "commit", "-m", "coexist commit")
		commitCmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
		if out, err := commitCmd.CombinedOutput(); err != nil {
			t.Fatalf("git commit with husky + config hook failed: %v\n%s", err, out)
		}
		logged, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatalf("read hook log: %v", err)
		}
		logText := string(logged)
		if strings.Count(logText, "husky") != 1 || strings.Count(logText, "agentctl:hook git --no-forward pre-commit") != 1 {
			t.Errorf("unexpected hook invocations (want 1 husky + 1 agentctl):\n%s", logText)
		}
	}
}

func TestTrackedSkillsPreservedAcrossApplyAndCleanup(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	extraSkillDir := filepath.Join(wsDir, "skills", "demo-extra")
	if err := os.MkdirAll(extraSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir demo-extra: %v", err)
	}
	if err := os.WriteFile(filepath.Join(extraSkillDir, "SKILL.md"), []byte("---\nname: demo-extra\ndescription: Extra\n---\nextra v1\n"), 0o644); err != nil {
		t.Fatalf("write demo-extra: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}

	// Track demo-build SKILL.md (leaving .agentctl-managed.json untracked), both files in demo-extra, and claude demo-build symlink.
	// Also track a symlink .agents/skills/demo-link pointing to another managed copy dir whose marker must be preserved.
	extCopy := filepath.Join(t.TempDir(), "other-managed-copy")
	if err := os.MkdirAll(extCopy, 0o755); err != nil {
		t.Fatalf("mkdir extCopy: %v", err)
	}
	extCopyMarker := filepath.Join(extCopy, ".agentctl-managed.json")
	if err := os.WriteFile(extCopyMarker, []byte("{\"managed_by\":\"agentctl\",\"workspace\":\""+wsDir+"\",\"skill\":\"demo-link\",\"digest\":\"abc\"}\n"), 0o644); err != nil {
		t.Fatalf("write extCopyMarker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(extCopy, "SKILL.md"), []byte("---\nname: demo-link\ndescription: Link\n---\n"), 0o644); err != nil {
		t.Fatalf("write extCopy SKILL.md: %v", err)
	}
	if err := os.Symlink(extCopy, filepath.Join(codeRoot, ".agents", "skills", "demo-link")); err != nil {
		t.Fatalf("symlink demo-link: %v", err)
	}
	linkSkillDir := filepath.Join(wsDir, "skills", "demo-link")
	if err := os.MkdirAll(linkSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir ws demo-link: %v", err)
	}
	if err := os.WriteFile(filepath.Join(linkSkillDir, "SKILL.md"), []byte("---\nname: demo-link\ndescription: Link\n---\n"), 0o644); err != nil {
		t.Fatalf("write ws demo-link: %v", err)
	}

	runGit(
		t, codeRoot, "add", "-f",
		".agents/skills/demo-build/SKILL.md",
		".agents/skills/demo-extra",
		".agents/skills/demo-link",
		".claude/skills/demo-build",
	)
	runGit(t, codeRoot, "commit", "-m", "track workspace skills")

	// Update demo-build upstream and remove demo-extra upstream.
	if err := os.WriteFile(filepath.Join(wsDir, "skills", "demo-build", "SKILL.md"), []byte("build v2\n"), 0o644); err != nil {
		t.Fatalf("update demo-build upstream: %v", err)
	}
	if err := os.RemoveAll(extraSkillDir); err != nil {
		t.Fatalf("remove demo-extra upstream: %v", err)
	}

	plan2, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 2: %v", err)
	}
	if plan2.Summary.HasConflicts() {
		t.Fatalf("unexpected conflicts on tracked skills: %+v", plan2.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan2, opts); err != nil {
		t.Fatalf("Execute 2: %v", err)
	}

	// Untracked marker inside demo-build was removed, while tracked SKILL.md stays v1 and extCopy's marker is untouched.
	gotBuild, err := os.ReadFile(filepath.Join(codeRoot, ".agents", "skills", "demo-build", "SKILL.md"))
	if err != nil || string(gotBuild) != seedDemoSkillV1 {
		t.Errorf("tracked demo-build modified: %q err=%v", gotBuild, err)
	}
	if _, err := os.Lstat(filepath.Join(codeRoot, ".agents", "skills", "demo-build", ".agentctl-managed.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected untracked marker in tracked demo-build to be removed, got err=%v", err)
	}
	if _, err := os.Lstat(extCopyMarker); err != nil {
		t.Errorf("apply removed marker through tracked skill symlink demo-link: %v", err)
	}
	// Tracked demo-extra (including tracked marker), demo-link, and claude demo-build remain untouched.
	for _, rel := range []string{
		".agents/skills/demo-extra/SKILL.md",
		".agents/skills/demo-extra/.agentctl-managed.json",
		".agents/skills/demo-link",
		".claude/skills/demo-build",
	} {
		if _, err := os.Lstat(filepath.Join(codeRoot, filepath.FromSlash(rel))); err != nil {
			t.Errorf("tracked path %s missing after apply: %v", rel, err)
		}
	}
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("codeRoot dirty after apply:\n%s", st)
	}

	// Subsequent BuildPlan sees zero drift.
	plan3, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 3: %v", err)
	}
	if plan3.Summary.HasDrift() || plan3.Summary.HasConflicts() {
		t.Fatalf("expected zero drift after tracked skill convergence, got %+v", plan3.Actions)
	}

	// Cleanup (unlink) preserves all tracked skill paths and keeps git status clean.
	cleanPlan, err := reconcile.BuildCleanupPlan(t.Context(), cfg.Workspaces["demo"], []string{codeRoot}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanPlan, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute cleanup: %v", err)
	}
	for _, rel := range []string{
		".agents/skills/demo-build/SKILL.md",
		".agents/skills/demo-extra/SKILL.md",
		".agents/skills/demo-extra/.agentctl-managed.json",
		".agents/skills/demo-link",
		".claude/skills/demo-build",
	} {
		if _, err := os.Lstat(filepath.Join(codeRoot, filepath.FromSlash(rel))); err != nil {
			t.Errorf("tracked path %s removed during cleanup: %v", rel, err)
		}
	}
	if _, err := os.Lstat(extCopyMarker); err != nil {
		t.Errorf("cleanup removed marker through tracked skill symlink demo-link: %v", err)
	}
	if st := runGit(t, codeRoot, "status", "--short"); st != "" {
		t.Errorf("codeRoot dirty after cleanup:\n%s", st)
	}
}

func TestTrackedSkillWithSymlinkedSubdirPreserved(t *testing.T) {
	t.Parallel()

	cfg, wsDir, codeRoot := seedGlobalAndWorkspace(t, false)
	subSkillDir := filepath.Join(wsDir, "skills", "demo-sub", "sub")
	if err := os.MkdirAll(subSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir demo-sub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(subSkillDir), "SKILL.md"), []byte("---\nname: demo-sub\ndescription: Sub\n---\n"), 0o644); err != nil {
		t.Fatalf("write demo-sub SKILL.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subSkillDir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatalf("write demo-sub tracked.txt: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan 1: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}

	// Track only the nested file inside sub/, then replace sub/ locally with a symlink outside codeRoot.
	runGit(t, codeRoot, "add", "-f", ".agents/skills/demo-sub/sub/tracked.txt")
	runGit(t, codeRoot, "commit", "-m", "track nested skill asset")

	destSub := filepath.Join(codeRoot, ".agents", "skills", "demo-sub", "sub")
	if err := fsx.RemoveReadOnlyTree(destSub); err != nil {
		t.Fatalf("RemoveReadOnlyTree destSub: %v", err)
	}
	outsideSub := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideSub, "tracked.txt"), []byte("external\n"), 0o644); err != nil {
		t.Fatalf("write outside tracked.txt: %v", err)
	}
	if err := os.Symlink(outsideSub, destSub); err != nil {
		t.Fatalf("symlink destSub: %v", err)
	}

	// Both forced apply and forced cleanup must recognize demo-sub as tracked by its lexical Git index path and preserve it.
	plan2, err := reconcile.BuildPlan(t.Context(), cfg, reconcile.Options{Force: true, ExecPath: "/bin/sh"})
	if err != nil {
		t.Fatalf("BuildPlan 2: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan2, reconcile.Options{Force: true, ExecPath: "/bin/sh"}); err != nil {
		t.Fatalf("Execute 2: %v", err)
	}
	if info, lerr := os.Lstat(destSub); lerr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("forced apply overwrote tracked skill with symlinked subdir: info=%v err=%v", info, lerr)
	}

	cleanPlan, err := reconcile.BuildCleanupPlan(t.Context(), cfg.Workspaces["demo"], []string{codeRoot}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanPlan, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute cleanup: %v", err)
	}
	if info, lerr := os.Lstat(destSub); lerr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("forced cleanup removed tracked skill with symlinked subdir: info=%v err=%v", info, lerr)
	}
	if _, err := os.Lstat(filepath.Join(outsideSub, "tracked.txt")); err != nil {
		t.Errorf("external symlink target file altered: %v", err)
	}
}

func TestForeignSymlinkedParentDirBlockedInApplyAndCleanup(t *testing.T) {
	t.Parallel()

	// Case 1: .agents in codeRoot is a symlink to external directory.
	cfg1, wsDir1, codeRoot1 := seedGlobalAndWorkspace(t, false)
	extAgents := filepath.Join(t.TempDir(), "external-agents")
	if err := os.MkdirAll(filepath.Join(extAgents, "skills"), 0o755); err != nil {
		t.Fatalf("mkdir extAgents: %v", err)
	}
	if err := os.WriteFile(filepath.Join(extAgents, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write extAgents keep.txt: %v", err)
	}
	if err := os.Symlink(extAgents, filepath.Join(codeRoot1, ".agents")); err != nil {
		t.Fatalf("symlink .agents: %v", err)
	}

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan1, err := reconcile.BuildPlan(t.Context(), cfg1, opts)
	if err != nil {
		t.Fatalf("BuildPlan extAgents: %v", err)
	}
	if !plan1.Summary.HasConflicts() {
		t.Fatalf("expected conflict for symlinked .agents parent, got %+v", plan1.Actions)
	}
	if _, err := reconcile.Execute(t.Context(), plan1, opts); err != nil {
		t.Fatalf("Execute extAgents: %v", err)
	}
	for _, unexpected := range []string{"workspace", filepath.Join("skills", "demo-build")} {
		if _, err := os.Lstat(filepath.Join(extAgents, unexpected)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("wrote %s outside codeRoot through symlinked .agents", unexpected)
		}
	}

	// Pre-populate extAgents/workspace -> wsDir1 and verify BuildCleanupPlan does not delete through symlinked .agents.
	if err := os.Symlink(wsDir1, filepath.Join(extAgents, "workspace")); err != nil {
		t.Fatalf("symlink extAgents/workspace: %v", err)
	}
	clean1, err := reconcile.BuildCleanupPlan(t.Context(), cfg1.Workspaces["demo"], []string{codeRoot1}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan extAgents: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), clean1, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute cleanup extAgents: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(extAgents, "workspace")); err != nil {
		t.Errorf("cleanup deleted symlink inside foreign .agents symlink: %v", err)
	}

	// Case 2: .claude/skills is a symlink to external directory; BuildPlan blocks and BuildCleanupPlan ignores it.
	cfg2, wsDir2, codeRoot2 := seedGlobalAndWorkspace(t, false)
	extClaudeSkills := filepath.Join(t.TempDir(), "external-claude-skills")
	if err := os.MkdirAll(extClaudeSkills, 0o755); err != nil {
		t.Fatalf("mkdir extClaudeSkills: %v", err)
	}
	if err := os.Symlink(filepath.Join(wsDir2, "skills", "demo-build"), filepath.Join(extClaudeSkills, "demo-build")); err != nil {
		t.Fatalf("symlink extClaudeSkills/demo-build: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(codeRoot2, ".claude"), 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	if err := os.Symlink(extClaudeSkills, filepath.Join(codeRoot2, ".claude", "skills")); err != nil {
		t.Fatalf("symlink .claude/skills: %v", err)
	}

	plan2, err := reconcile.BuildPlan(t.Context(), cfg2, opts)
	if err != nil {
		t.Fatalf("BuildPlan extClaudeSkills: %v", err)
	}
	foundClaudeConflict := false
	for _, a := range plan2.Actions {
		if a.Kind == reconcile.ActionConflict && a.Path == filepath.Join(codeRoot2, ".claude", "skills") {
			foundClaudeConflict = true
		}
	}
	if !foundClaudeConflict {
		t.Errorf("expected ActionConflict on .claude/skills, got %+v", plan2.Actions)
	}

	clean2, err := reconcile.BuildCleanupPlan(t.Context(), cfg2.Workspaces["demo"], []string{codeRoot2}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan extClaudeSkills: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), clean2, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute cleanup extClaudeSkills: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(extClaudeSkills, "demo-build")); err != nil {
		t.Errorf("cleanup deleted link inside symlinked .claude/skills: %v", err)
	}
}

func TestNestedCodeRootWithGlobCharsCleanInGitStatus(t *testing.T) {
	t.Parallel()

	cfg, _, monoRoot := seedGlobalAndWorkspace(t, false)
	pkgOne := filepath.Join(monoRoot, "pkg[one]")
	pkgTwo := filepath.Join(monoRoot, "pkg[two]")
	for _, dir := range []string{pkgOne, pkgTwo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	ws := cfg.Workspaces["demo"]
	ws.CodeRoots = []string{pkgOne, pkgTwo}
	cfg.Workspaces["demo"] = ws

	opts := reconcile.Options{ExecPath: "/bin/sh"}
	plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
	if err != nil {
		t.Fatalf("BuildPlan glob roots: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), plan, opts); err != nil {
		t.Fatalf("Execute glob roots: %v", err)
	}

	if st := runGit(t, monoRoot, "status", "--short", "--untracked-files=all"); st != "" {
		t.Fatalf("expected clean git status with escaped glob paths, got:\n%s", st)
	}

	// Partial cleanup of pkg[one] keeps pkg[two] excluded cleanly.
	cleanOne, err := reconcile.BuildCleanupPlan(t.Context(), cfg.Workspaces["demo"], []string{pkgOne}, reconcile.Options{Force: true})
	if err != nil {
		t.Fatalf("BuildCleanupPlan pkg[one]: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), cleanOne, reconcile.Options{Force: true}); err != nil {
		t.Fatalf("Execute cleanup pkg[one]: %v", err)
	}
	if st := runGit(t, monoRoot, "status", "--short", "--untracked-files=all"); st != "" {
		t.Fatalf("expected clean git status after partial cleanup, got:\n%s", st)
	}
}

func TestCustomAgentHomeForwardedInGitHooks(t *testing.T) {
	t.Parallel()

	// Case A: Custom AgentHome != ~/.agents forwards --agent-home in both shims and config hooks.
	cfgCustom, wsDirCustom, _ := seedGlobalAndWorkspace(t, false)
	customHome := filepath.Join(filepath.Dir(cfgCustom.HomeDir), "custom-agents")
	if err := os.MkdirAll(customHome, 0o755); err != nil {
		t.Fatalf("mkdir customHome: %v", err)
	}
	canonCustom, _ := fsx.CanonicalizePath(customHome)
	cfgCustom.AgentHome = canonCustom
	cfgCustom.Harnesses.Enabled = []string{"codex"}

	// Legacy shim mode.
	optsLegacy := reconcile.Options{ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeLegacy}
	planLegacy, err := reconcile.BuildPlan(t.Context(), cfgCustom, optsLegacy)
	if err != nil {
		t.Fatalf("BuildPlan legacy custom home: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planLegacy, optsLegacy); err != nil {
		t.Fatalf("Execute legacy custom home: %v", err)
	}
	shimBytes, err := os.ReadFile(filepath.Join(canonCustom, "hooks", "post-checkout"))
	if err != nil {
		t.Fatalf("read legacy shim: %v", err)
	}
	if !strings.Contains(string(shimBytes), "--agent-home '"+canonCustom+"' hook git post-checkout") {
		t.Errorf("legacy shim missing custom --agent-home:\n%s", shimBytes)
	}

	// Config hook mode (when forced or Git >= 2.54).
	optsCfg := reconcile.Options{ExecPath: "/bin/sh", GitHookMode: reconcile.GitHookModeConfig}
	planCfg, err := reconcile.BuildPlan(t.Context(), cfgCustom, optsCfg)
	if err != nil {
		t.Fatalf("BuildPlan config custom home: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planCfg, optsCfg); err != nil {
		t.Fatalf("Execute config custom home: %v", err)
	}
	ch, err := gitx.LocalConfigHook(t.Context(), wsDirCustom, hook.GitConfigHookName("pre-commit"))
	if err != nil || !ch.Exists || len(ch.Commands) != 1 {
		t.Fatalf("LocalConfigHook pre-commit: %+v err=%v", ch, err)
	}
	if !strings.Contains(ch.Commands[0], "--agent-home '"+canonCustom+"' hook git --no-forward pre-commit") {
		t.Errorf("config hook missing custom --agent-home: %q", ch.Commands[0])
	}

	// Case B: Default ~/.agents omits --agent-home so default hooks stay minimal.
	cfgDef, wsDirDef, _ := seedGlobalAndWorkspace(t, false)
	cfgDef.Harnesses.Enabled = []string{"codex"}
	planDefLegacy, err := reconcile.BuildPlan(t.Context(), cfgDef, optsLegacy)
	if err != nil {
		t.Fatalf("BuildPlan default legacy: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planDefLegacy, optsLegacy); err != nil {
		t.Fatalf("Execute default legacy: %v", err)
	}
	defShim, err := os.ReadFile(filepath.Join(cfgDef.AgentHome, "hooks", "post-checkout"))
	if err != nil {
		t.Fatalf("read default shim: %v", err)
	}
	if strings.Contains(string(defShim), "--agent-home") {
		t.Errorf("default shim unexpectedly included --agent-home:\n%s", defShim)
	}
	planDefCfg, err := reconcile.BuildPlan(t.Context(), cfgDef, optsCfg)
	if err != nil {
		t.Fatalf("BuildPlan default config: %v", err)
	}
	if _, err := reconcile.Execute(t.Context(), planDefCfg, optsCfg); err != nil {
		t.Fatalf("Execute default config: %v", err)
	}
	defCH, err := gitx.LocalConfigHook(t.Context(), wsDirDef, hook.GitConfigHookName("pre-commit"))
	if err != nil || !defCH.Exists || len(defCH.Commands) != 1 {
		t.Fatalf("default LocalConfigHook: %+v err=%v", defCH, err)
	}
	if strings.Contains(defCH.Commands[0], "--agent-home") {
		t.Errorf("default config hook unexpectedly included --agent-home: %q", defCH.Commands[0])
	}
}
