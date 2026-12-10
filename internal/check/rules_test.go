package check_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func TestContentSyntaxConflictsBinaryAndRelativeLinks(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n", "init")
	commitFile(t, repo, "decisions.md", "# Decisions\n", "decisions")
	commitFile(t, repo, "work/item-a/index.md", "---\ntype: work\nworkspace: demo\nid: item-a\ntitle: Item A\nstatus: open\n---\n# Item A\n", "item")

	// Broken syntax, NUL byte in JSON, conflict markers, broken relative link, allowed AGENTS.md local include, and symlink.
	writeRepoFile(t, repo, "work/item-a/evidence/20261210-run/bad.json", "{bad json\n")
	writeRepoFile(t, repo, "work/item-a/evidence/20261210-run/bad.yaml", "key: [unclosed\n")
	writeRepoFile(t, repo, "work/item-a/evidence/20261210-run/multi.yaml", "---\na: 1\n---\nb: 2\n")
	writeRepoFile(t, repo, "work/item-a/evidence/20261210-run/good.json", `{"ok": true}`+"\n")
	if err := os.WriteFile(filepath.Join(repo, "work/item-a/evidence/20261210-run/nul.bin"), []byte{0x01, 0x00, 0x02}, 0o644); err != nil {
		t.Fatalf("write nul.bin: %v", err)
	}
	writeRepoFile(t, repo, "work/item-a/review/notes.md", strings.Join([]string{
		"# Notes",
		"Good [decisions](../../../decisions.md) and [ws](.agents/workspace/decisions.md) and [dir](.agents/workspace/work/item-a/).",
		"```markdown",
		"[ignored-in-fence](does-not-exist.md)",
		"```",
		"`[ignored-in-code](nope.md)`",
		"[broken](missing.md)",
		"<<<<<<< HEAD",
		"conflict",
		"=======",
		"theirs",
		">>>>>>> branch",
		"[^1]: See the design doc.",
		"[Note]: see below for context",
		`[validref]: ../../../decisions.md "Decisions"`,
		"[brokenref]: missing-ref.md",
	}, "\n")+"\n")
	if err := os.Symlink("good.json", filepath.Join(repo, "work/item-a/evidence/20261210-run/link.json")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	runGit(t, repo, "add", "work/item-a")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{
		WorkspaceID: "demo",
		Mode:        check.ModeStaged,
	})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}

	for _, rule := range []string{"json-syntax", "yaml-syntax", "nul-byte", "broken-link", "conflict-marker", "symlink"} {
		if !hasRule(rep.Findings, "content", rule) {
			t.Errorf("missing content rule %q in %+v", rule, rep.Findings)
		}
	}
	brokenLines := make(map[int]bool)
	for _, f := range rep.Findings {
		if f.Path == "work/item-a/evidence/20261210-run/multi.yaml" || f.Path == "work/item-a/evidence/20261210-run/good.json" {
			t.Errorf("unexpected finding on valid file %+v", f)
		}
		if f.Checker == "content" && f.Rule == "broken-link" {
			brokenLines[f.Line] = true
		}
	}
	if !brokenLines[7] || !brokenLines[16] || len(brokenLines) != 2 {
		t.Errorf("broken-link lines = %v, want only {7, 16}", brokenLines)
	}
}

func TestHygienePlacementLegacyAgentMissionBlobCapAndSkillShadow(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n", "init")
	commitFile(t, repo, "work/legacy/agent/state.md", "# Legacy\n", "legacy")
	commitFile(t, repo, "work/legacy/index.md", "---\ntype: work\nworkspace: demo\nid: legacy\ntitle: Legacy\nstatus: open\n---\n", "legacy idx")
	commitFile(t, repo, "big.txt", strings.Repeat("x", 300), "big")

	// Modify legacy/agent/state.md (allowed), rename big.txt (pure move skips size check), add mission/ and evidence/<date>-slug/,
	// plus forbidden new agent/ file, bad root file, undated evidence/, raw/, unprefixed skill, global shadow skill, and soft warn AGENTS.md.
	writeRepoFile(t, repo, "work/legacy/agent/state.md", "# Legacy edited\n")
	if err := os.MkdirAll(filepath.Join(repo, "knowledge"), 0o755); err != nil {
		t.Fatalf("mkdir knowledge: %v", err)
	}
	runGit(t, repo, "mv", "big.txt", "knowledge/big.txt")
	writeRepoFile(t, repo, "work/legacy/mission/run.json", "{}\n")
	writeRepoFile(t, repo, "work/legacy/evidence/20261210-run/summary.md", "ok\n")
	writeRepoFile(t, repo, "work/legacy/evidence/undated/bad.md", "bad\n")
	writeRepoFile(t, repo, "work/legacy/evidence/20261210-run/raw/dump.txt", "raw\n")
	writeRepoFile(t, repo, "work/newitem/agent/state.md", "new agent\n")
	writeRepoFile(t, repo, "work/20261210-new/bogus/file.md", "bogus\n")
	writeRepoFile(t, repo, "random-top.txt", "oops\n")
	writeRepoFile(t, repo, "skills/unprefixed/SKILL.md", "---\nname: unprefixed\ndescription: test\n---\n")
	writeRepoFile(t, repo, "skills/demo-commit/SKILL.md", "---\nname: demo-commit\ndescription: test\n---\n")
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n"+strings.Repeat("a", 220)+"\n")
	runGit(t, repo, "add", ".")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{
		WorkspaceID:  "demo",
		Mode:         check.ModeStaged,
		GlobalSkills: map[string]struct{}{"demo-commit": {}},
		Config: config.CheckConfig{
			MaxBlobBytes:             150,
			MaxWorkspaceAgentsBytes:  200,
			HardWorkspaceAgentsBytes: 500,
			MaxAddedFiles:            50,
		},
	})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}

	for _, want := range []string{"legacy-agent-dir", "placement", "raw-evidence", "workspace-agents-size", "skill-prefix", "skill-shadow"} {
		if !hasRule(rep.Findings, "hygiene", want) {
			t.Errorf("missing hygiene rule %q in %+v", want, rep.Findings)
		}
	}
	placementPaths := make(map[string]bool)
	for _, f := range rep.Findings {
		if f.Path == "work/legacy/agent/state.md" || f.Path == "work/legacy/mission/run.json" || f.Path == "work/legacy/evidence/20261210-run/summary.md" {
			t.Errorf("unexpected finding on allowed path %+v", f)
		}
		if f.Rule == "max-blob-size" && f.Path == "knowledge/big.txt" {
			t.Errorf("pure rename should skip max-blob-size check: %+v", f)
		}
		if f.Checker == "hygiene" && f.Rule == "placement" {
			placementPaths[f.Path] = true
		}
	}
	for _, badPath := range []string{"random-top.txt", "work/legacy/evidence/undated/bad.md", "work/20261210-new/bogus/file.md"} {
		if !placementPaths[badPath] {
			t.Errorf("missing hygiene.placement finding for %q (got %v)", badPath, placementPaths)
		}
	}

	// Test max-added-files and CONTEXT_ALLOW_MANY_FILES=1 override.
	repMany, err := check.Run(t.Context(), snap, check.Request{
		WorkspaceID: "demo",
		Mode:        check.ModeStaged,
		Config:      config.CheckConfig{MaxAddedFiles: 2},
		EnvLookup:   func(string) string { return "" },
	})
	if err != nil || !hasRule(repMany.Findings, "hygiene", "max-added-files") {
		t.Errorf("expected max-added-files finding, got %+v (err=%v)", repMany.Findings, err)
	}
	repManyOK, err := check.Run(t.Context(), snap, check.Request{
		WorkspaceID: "demo",
		Mode:        check.ModeStaged,
		Config:      config.CheckConfig{MaxAddedFiles: 2},
		EnvLookup: func(k string) string {
			if k == "CONTEXT_ALLOW_MANY_FILES" {
				return "1"
			}
			return ""
		},
	})
	if err != nil || hasRule(repManyOK.Findings, "hygiene", "max-added-files") {
		t.Errorf("CONTEXT_ALLOW_MANY_FILES=1 should suppress max-added-files: %+v (err=%v)", repManyOK.Findings, err)
	}
}

func TestFrontmatterRecordsLegacyKeysAndParentCycles(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n", "init")
	commitFile(t, repo, "projects/proj1/index.md", "---\ntype: project\nworkspace: demo\nid: proj1\ntitle: Project One\nstatus: open\n---\n", "proj")
	commitFile(t, repo, "projects/proj2/index.md", "---\ntype: project\nworkspace: demo\nid: proj2\ntitle: Project Two\nstatus: open\n---\n", "proj2")
	commitFile(t, repo, "work/item-a/index.md", "---\ntype: work\nworkspace: demo\nid: item-a\ntitle: A\nstatus: open\nproject: proj1\nparent: item-b\n---\n", "item-a")
	commitFile(t, repo, "work/item-b/index.md", "---\ntype: work\nworkspace: demo\nid: item-b\ntitle: B\nstatus: open\nproject: proj1\n---\n", "item-b")

	// Introducing parent cycle (item-b -> item-a -> item-b) plus forbidden legacy keys on AGENTS.md and work/item-bad/index.md.
	writeRepoFile(t, repo, "work/item-b/index.md", "---\ntype: work\nworkspace: demo\nid: item-b\ntitle: B\nstatus: open\nproject: proj1\nparent: item-a\nowner_thread: bad-link\n---\n")
	writeRepoFile(t, repo, "work/item-bad/index.md", "---\ntype: work\nworkspace: demo\nid: item-bad\ntitle: Bad\nstatus: open\nupdated: 2026-12-10\nnext_action: x\nprogress: y\n---\n")
	writeRepoFile(t, repo, "work/item-mismatch/index.md", "---\ntype: work\nworkspace: demo\nid: item-mismatch\ntitle: M\nstatus: open\nproject: proj2\nparent: item-a\n---\n")
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\nupdated: 2026-12-10\n---\n")
	runGit(t, repo, "add", ".")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{
		WorkspaceID: "demo",
		Mode:        check.ModeStaged,
	})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}

	for _, want := range []string{"parent-cycle", "owner-thread", "legacy-frontmatter-key", "parent-project-mismatch"} {
		if !hasRule(rep.Findings, "frontmatter", want) {
			t.Errorf("missing frontmatter rule %q in %+v", want, rep.Findings)
		}
	}
}

func TestFormatCheckerRunsOxfmtAndSkipsEvidence(t *testing.T) {
	binDir := t.TempDir()
	fakeOxfmt := filepath.Join(binDir, "oxfmt")
	script := "#!/bin/sh\nif [ \"$2\" = \"good.md\" ]; then\n  printf 'clean\\n'\n  exit 0\nfi\nprintf 'formatted\\n'\n"
	if err := os.WriteFile(fakeOxfmt, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake oxfmt: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n", "init")
	writeRepoFile(t, repo, "good.md", "clean\n")
	writeRepoFile(t, repo, "bad.md", "unformatted\n")
	writeRepoFile(t, repo, "work/item/evidence/20261210-run/notes.md", "evidence markdown ignored\n")
	runGit(t, repo, "add", ".")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{
		Mode:   check.ModeStaged,
		Config: config.CheckConfig{Format: true},
	})
	if err != nil {
		t.Fatalf("check.Run format: %v", err)
	}

	if !hasRule(rep.Findings, "format", "oxfmt") {
		t.Fatalf("expected format.oxfmt finding, got %+v", rep.Findings)
	}
	for _, f := range rep.Findings {
		if f.Checker == "format" && f.Path != "bad.md" {
			t.Errorf("unexpected format finding on %s: %+v", f.Path, f)
		}
	}
}
