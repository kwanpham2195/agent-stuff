package check_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

const closed = "## Closure\n\nDone, approved.\n"

func record(kind, id, status, extra, body string) string {
	return fmt.Sprintf("---\ntype: %s\nworkspace: demo\nid: %s\ntitle: T\nstatus: %s\n%s---\n# T\n\n%s", kind, id, status, extra, body)
}

func work(id, status, extra, body string) string { return record("work", id, status, extra, body) }

func newRecordRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	initGitRepo(t, repo)
	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n", "init")
	for rel, content := range files {
		writeRepoFile(t, repo, rel, content)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "records", "--allow-empty")
	return repo
}

// relationshipFindings stages files over base and returns "rule path" for the
// relationship findings in one snapshot mode.
func relationshipFindings(t *testing.T, mode check.Mode, base, changed map[string]string) []string {
	t.Helper()
	repo := newRecordRepo(t, base)
	var paths []string
	for rel, content := range changed {
		writeRepoFile(t, repo, rel, content)
		paths = append(paths, rel)
	}
	runGit(t, repo, "add", "-A")

	var snap *gitx.Snapshot
	var err error
	switch mode {
	case check.ModeStaged:
		snap, err = gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	case check.ModeAll:
		snap, err = gitx.LoadAllSnapshot(t.Context(), repo, 0)
	case check.ModePaths:
		snap, err = gitx.LoadPathsSnapshot(t.Context(), repo, paths, 0)
	}
	if err != nil {
		t.Fatalf("load %s snapshot: %v", mode, err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{WorkspaceID: "demo", Mode: mode})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}
	var got []string
	for _, f := range rep.Findings {
		if f.Checker == "frontmatter" {
			got = append(got, f.Rule+" "+f.Path)
		}
	}
	slices.Sort(got)
	return got
}

func TestRecordRelationships(t *testing.T) {
	t.Parallel()

	const a, b, p = "work/a/index.md", "work/b/index.md", "projects/p/index.md"
	base := map[string]string{
		"work/old/index.md":          work("old", "open", "", ""),
		"work/legacy/agent/state.md": "no frontmatter\n",
		"work/broken/index.md":       "---\nstatus: [unclosed\n---\n",
		"projects/live/index.md":     record("project", "live", "open", "", ""),
	}
	template := "## Closure\n\n<Empty while open. When closed: date, done or dropped,\nevidence link, approved by.>\n"

	cases := []struct {
		name    string
		base    map[string]string
		changed map[string]string
		want    []string
	}{
		{name: "links resolve in every location", changed: map[string]string{a: work("a", "open", "related: [old, legacy, live, broken]\nsupersedes: old\n", "")}},
		{name: "empty and null links", changed: map[string]string{a: work("a", "open", "related:\nsupersedes: \"\"\n", "")}},
		{name: "project links", changed: map[string]string{p: record("project", "p", "open", "related: old\nsupersedes: []\n", "")}},
		{name: "path", changed: map[string]string{a: work("a", "open", "related: work/old\n", "")}, want: []string{"invalid-related " + a}},
		{name: "not text", changed: map[string]string{a: work("a", "open", "supersedes: [3]\n", "")}, want: []string{"invalid-supersedes " + a}},
		{name: "mapping", changed: map[string]string{a: work("a", "open", "related: {x: y}\n", "")}, want: []string{"invalid-related " + a}},
		{name: "self", changed: map[string]string{a: work("a", "open", "related: a\n", "")}, want: []string{"invalid-related " + a}},
		{name: "unresolved", changed: map[string]string{a: work("a", "open", "related: nope\n", "")}, want: []string{"missing-related " + a}},
		{name: "unresolved on project", changed: map[string]string{p: record("project", "p", "open", "supersedes: nope\n", "")}, want: []string{"missing-supersedes " + p}},
		{
			name:    "cycle",
			base:    map[string]string{b: work("b", "open", "supersedes: c\n", ""), "work/c/index.md": work("c", "open", "supersedes: a\n", "")},
			changed: map[string]string{a: work("a", "open", "supersedes: b\n", "")},
			want:    []string{"supersedes-cycle " + a},
		},
		{
			name:    "chain that loops elsewhere is not this record's cycle",
			base:    map[string]string{b: work("b", "open", "supersedes: c\n", ""), "work/c/index.md": work("c", "open", "supersedes: b\n", "")},
			changed: map[string]string{a: work("a", "open", "supersedes: c\n", "")},
			want:    []string{"duplicate-supersedes " + a},
		},
		{
			name:    "two records supersede one",
			base:    map[string]string{b: work("b", "open", "supersedes: old\n", "")},
			changed: map[string]string{a: work("a", "open", "supersedes: old\n", "")},
			want:    []string{"duplicate-supersedes " + a},
		},
		{name: "done without closure", changed: map[string]string{a: work("a", "done", "", "")}, want: []string{"missing-closure " + a}},
		{name: "dropped project with template closure", changed: map[string]string{p: record("project", "p", "dropped", "", template)}, want: []string{"missing-closure " + p}},
		{name: "comment only closure", changed: map[string]string{a: work("a", "done", "", "## Closure\n\n<!-- later\n## Other\n-->\n### Notes\n")}, want: []string{"missing-closure " + a}},
		{name: "closure heading in a fence", changed: map[string]string{a: work("a", "done", "", "```\n## Closure\ntext\n```\n")}, want: []string{"missing-closure " + a}},
		{name: "empty section before another", changed: map[string]string{a: work("a", "done", "", "## Closure\n\n## Sources\ntext\n")}, want: []string{"missing-closure " + a}},
		{name: "closure text", changed: map[string]string{a: work("a", "done", "", closed)}},
		{name: "closure text after a comment", changed: map[string]string{a: work("a", "done", "", "## Closure\n\n<!-- note\n--> Done, approved.\n")}},
		{name: "closure text in a fence with a heading", changed: map[string]string{a: work("a", "dropped", "", "## Closure\n\n```\n## log\n```\n")}},
		{
			name:    "closed project with open work, project changed",
			base:    map[string]string{a: work("a", "open", "project: p\n", ""), p: record("project", "p", "open", "", "")},
			changed: map[string]string{p: record("project", "p", "done", "", closed)},
			want:    []string{"closed-project-open-work " + p},
		},
		{
			name:    "closed project with open work, work changed",
			base:    map[string]string{p: record("project", "p", "dropped", "", closed)},
			changed: map[string]string{a: work("a", "open", "project: p\n", "")},
			want:    []string{"closed-project-open-work " + a},
		},
		{
			name:    "closed project with closed work",
			base:    map[string]string{a: work("a", "done", "project: p\n", closed)},
			changed: map[string]string{p: record("project", "p", "done", "", closed)},
		},
		{
			name: "scan skips records with duplicate keys",
			base: map[string]string{
				b:                     work("b", "open", "supersedes: old\nstatus: open\nproject: p\n", ""),
				"work/c/index.md":     work("c", "open", "supersedes: a\nsupersedes: a\n", ""),
				"projects/q/index.md": record("project", "q", "done", "status: done\n", closed),
			},
			changed: map[string]string{
				a:                 work("a", "open", "supersedes: [old, c]\n", ""),
				p:                 record("project", "p", "done", "", closed),
				"work/d/index.md": work("d", "open", "project: q\n", ""),
			},
		},
		{name: "scan skips bad legacy records", changed: map[string]string{
			a: work("a", "open", "supersedes: old\n", ""),
			p: record("project", "p", "done", "", closed),
		}},
	}

	for _, tc := range cases {
		for _, mode := range []check.Mode{check.ModeStaged, check.ModeAll, check.ModePaths} {
			t.Run(tc.name+"/"+string(mode), func(t *testing.T) {
				t.Parallel()
				files := make(map[string]string)
				for k, v := range base {
					files[k] = v
				}
				for k, v := range tc.base {
					files[k] = v
				}
				got := relationshipFindings(t, mode, files, tc.changed)
				// check --all also reports the unchanged records.
				got = slices.DeleteFunc(got, func(f string) bool {
					_, path, _ := strings.Cut(f, " ")
					_, ok := tc.changed[path]
					return !ok
				})
				if !slices.Equal(got, tc.want) {
					t.Errorf("findings = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestPushModeReportsNoRelationshipFindings(t *testing.T) {
	t.Parallel()

	repo := newRecordRepo(t, map[string]string{"work/old/index.md": work("old", "open", "", "")})
	before := strings.TrimSpace(runGit(t, repo, "rev-parse", "HEAD"))
	commitFile(t, repo, "work/a/index.md", work("a", "open", "related: old\n", ""), "link")
	head := strings.TrimSpace(runGit(t, repo, "rev-parse", "HEAD"))

	snap, err := gitx.LoadPushSnapshot(t.Context(), repo, strings.NewReader(fmt.Sprintf("refs/heads/main %s refs/heads/main %s\n", head, before)), 0)
	if err != nil {
		t.Fatalf("LoadPushSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{WorkspaceID: "demo", Mode: check.ModePush})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}
	if hasRule(rep.Findings, "frontmatter", "missing-related") {
		t.Errorf("unexpected findings: %+v", rep.Findings)
	}
}
