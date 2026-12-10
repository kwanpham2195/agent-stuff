package harness_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

func TestGlobalContentAndMarkers(t *testing.T) {
	t.Parallel()

	homeDir := "/srv/users/alice"
	agentHome := filepath.Join(homeDir, ".agents")

	claude := harness.ClaudeGlobalContent(agentHome, homeDir)
	if !harness.HasManagedMarker(claude) {
		t.Errorf("ClaudeGlobalContent missing marker: %q", claude)
	}
	if !strings.Contains(string(claude), "@~/.agents/AGENTS.md") || !strings.Contains(string(claude), "@~/.agents/USER.md") {
		t.Errorf("ClaudeGlobalContent unexpected: %q", claude)
	}

	cursor := harness.CursorGlobalContent("/opt/shared-agents", homeDir)
	if !harness.HasManagedMarker(cursor) {
		t.Errorf("CursorGlobalContent missing marker: %q", cursor)
	}
	if !strings.HasPrefix(string(cursor), "---\ndescription:") {
		t.Errorf("CursorGlobalContent must start with frontmatter: %q", cursor)
	}
	if !strings.Contains(string(cursor), "`/opt/shared-agents/AGENTS.md`") {
		t.Errorf("CursorGlobalContent missing fallback path: %q", cursor)
	}
}

func TestSkillDiscovery(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	agentHome := filepath.Join(tmp, "agent-home")
	for _, rel := range []string{
		"skills/commit/SKILL.md",
		"skills/references/guide.md",
	} {
		full := filepath.Join(agentHome, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte("ok"), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	global, err := harness.ListGlobalSkills(agentHome)
	if err != nil {
		t.Fatalf("ListGlobalSkills: %v", err)
	}
	if len(global) != 1 || global["commit"] == "" {
		t.Errorf("ListGlobalSkills = %v, want only commit", global)
	}

	wsDir := filepath.Join(tmp, "ws")
	for _, rel := range []string{
		"skills/demo-deploy/SKILL.md",
		"skills/unprefixed/SKILL.md",
		"skills/demo-/SKILL.md",
	} {
		full := filepath.Join(wsDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte("ok"), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	if err := os.Symlink(filepath.Join(wsDir, "skills", "demo-deploy"), filepath.Join(wsDir, "skills", "demo-link")); err != nil {
		t.Fatalf("symlink demo-link: %v", err)
	}

	wsSkills, err := harness.ListWorkspaceSkills(wsDir, "demo")
	if err != nil {
		t.Fatalf("ListWorkspaceSkills: %v", err)
	}
	if len(wsSkills) != 1 || wsSkills["demo-deploy"] == "" {
		t.Errorf("ListWorkspaceSkills = %v, want only demo-deploy", wsSkills)
	}
}

func TestRenderExcludeBlock(t *testing.T) {
	t.Parallel()

	initial := "# user rule\n*.log\n"
	withAlpha := harness.RenderExcludeBlock(initial, "alpha", []string{"AGENTS.md", ".agents/skills/alpha-a", "AGENTS.md"})
	wantAlpha := "# user rule\n*.log\n\n# BEGIN agentctl (alpha)\n/.agents/skills/alpha-a\n/AGENTS.md\n# END agentctl (alpha)\n"
	if withAlpha != wantAlpha {
		t.Fatalf("RenderExcludeBlock(alpha) =\n%q\nwant\n%q", withAlpha, wantAlpha)
	}

	withBeta := harness.RenderExcludeBlock(withAlpha, "beta", []string{"CLAUDE.md"})
	if !strings.Contains(withBeta, "# BEGIN agentctl (alpha)") || !strings.Contains(withBeta, "# BEGIN agentctl (beta)") {
		t.Fatalf("RenderExcludeBlock(beta) lost alpha block:\n%s", withBeta)
	}

	// Updating alpha preserves beta and removes duplicate spacing cleanly.
	updatedAlpha := harness.RenderExcludeBlock(withBeta, "alpha", nil)
	wantAfterRemove := "# user rule\n*.log\n\n# BEGIN agentctl (beta)\n/CLAUDE.md\n# END agentctl (beta)\n"
	if updatedAlpha != wantAfterRemove {
		t.Fatalf("RenderExcludeBlock(remove alpha) =\n%q\nwant\n%q", updatedAlpha, wantAfterRemove)
	}

	cleanedAll := harness.RenderExcludeBlock(updatedAlpha, "beta", nil)
	if cleanedAll != "# user rule\n*.log\n" {
		t.Fatalf("RenderExcludeBlock(remove beta) = %q", cleanedAll)
	}

	onlyManaged := harness.RenderExcludeBlock("", "alpha", []string{"AGENTS.md"})
	if cleared := harness.RenderExcludeBlock(onlyManaged, "alpha", nil); cleared != "" {
		t.Fatalf("RenderExcludeBlock(empty) = %q, want empty", cleared)
	}

	// PruneExcludeSubtree preserves sibling/worktree/nested excludes cleanly.
	cases := []struct {
		name     string
		patterns []string
		rel      string
		keep     []string
		want     []string
		absent   []string
	}{
		{
			name:     "shared worktree at root",
			patterns: []string{"AGENTS.md", ".agents/workspace"},
			rel:      ".",
			keep:     []string{"."},
			want:     []string{"/AGENTS.md", "/.agents/workspace"},
		},
		{
			name:     "shared worktree at matching subdir",
			patterns: []string{"packages/web/AGENTS.md"},
			rel:      "packages/web",
			keep:     []string{"packages/web"},
			want:     []string{"/packages/web/AGENTS.md"},
		},
		{
			name:     "disjoint siblings",
			patterns: []string{"packages/web/AGENTS.md", "packages/api/AGENTS.md"},
			rel:      "packages/web",
			keep:     []string{"packages/api"},
			want:     []string{"/packages/api/AGENTS.md"},
			absent:   []string{"/packages/web/AGENTS.md"},
		},
		{
			name:     "nested parent detached while child kept",
			patterns: []string{"packages/AGENTS.md", "packages/web/AGENTS.md"},
			rel:      "packages",
			keep:     []string{"packages/web"},
			want:     []string{"/packages/web/AGENTS.md"},
			absent:   []string{"/packages/AGENTS.md"},
		},
		{
			name:     "nested child detached while parent kept",
			patterns: []string{"packages/AGENTS.md", "packages/web/AGENTS.md"},
			rel:      "packages/web",
			keep:     []string{"packages"},
			want:     []string{"/packages/AGENTS.md"},
			absent:   []string{"/packages/web/AGENTS.md"},
		},
		{
			name:     "root detached while child kept",
			patterns: []string{"AGENTS.md", "packages/web/AGENTS.md"},
			rel:      ".",
			keep:     []string{"packages/web"},
			want:     []string{"/packages/web/AGENTS.md"},
			absent:   []string{"/AGENTS.md"},
		},
		{
			name:     "child detached while root kept",
			patterns: []string{"AGENTS.md", "packages/web/AGENTS.md"},
			rel:      "packages/web",
			keep:     []string{"."},
			want:     []string{"/AGENTS.md"},
			absent:   []string{"/packages/web/AGENTS.md"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := harness.RenderExcludeBlock(initial, "alpha", tc.patterns)
			got := harness.PruneExcludeSubtree(in, "alpha", tc.rel, tc.keep)
			lines := strings.Split(got, "\n")
			for _, w := range tc.want {
				if !slices.Contains(lines, w) {
					t.Errorf("PruneExcludeSubtree(%s) missing line %q in:\n%s", tc.name, w, got)
				}
			}
			for _, a := range tc.absent {
				if slices.Contains(lines, a) {
					t.Errorf("PruneExcludeSubtree(%s) unexpectedly retained line %q in:\n%s", tc.name, a, got)
				}
			}
		})
	}
}
