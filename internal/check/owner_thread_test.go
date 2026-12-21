package check_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

type threadLinkCase struct {
	valid bool
	link  string
}

// readThreadLinkCases loads the shared fixture that every owner_thread reader must agree with.
func readThreadLinkCases(t *testing.T) []threadLinkCase {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "t3-thread-links.txt"))
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer func() { _ = f.Close() }()

	var cases []threadLinkCase
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 || (fields[0] != "valid" && fields[0] != "invalid") {
			t.Fatalf("malformed fixture line %q", line)
		}
		cases = append(cases, threadLinkCase{valid: fields[0] == "valid", link: fields[1]})
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("fixture has no cases")
	}
	return cases
}

func TestOwnerThreadMatchesSharedFixture(t *testing.T) {
	t.Parallel()

	cases := readThreadLinkCases(t)
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)
	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n", "init")

	paths := make([]string, len(cases))
	for i, c := range cases {
		id := fmt.Sprintf("item-%d", i)
		paths[i] = "work/" + id + "/index.md"
		writeRepoFile(t, repo, paths[i], fmt.Sprintf(
			"---\ntype: work\nworkspace: demo\nid: %s\ntitle: T\nstatus: open\nowner_thread: %q\n---\n", id, c.link))
	}
	runGit(t, repo, "add", ".")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{WorkspaceID: "demo", Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}

	flagged := map[string]string{}
	for _, f := range rep.Findings {
		if f.Checker == "frontmatter" && f.Rule == "owner-thread" {
			flagged[f.Path] = f.Message
		}
	}
	for i, c := range cases {
		msg, got := flagged[paths[i]]
		if c.valid && got {
			t.Errorf("valid link %q was rejected: %s", c.link, msg)
		}
		if !c.valid && !got {
			t.Errorf("invalid link %q was accepted", c.link)
		}
		if got && !strings.Contains(msg, "t3-thread://v2/<environment>/<thread>") {
			t.Errorf("message for %q does not name the v2 environment form: %s", c.link, msg)
		}
	}
}
