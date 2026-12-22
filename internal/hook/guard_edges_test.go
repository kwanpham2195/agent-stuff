package hook_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

func expectRefused(t *testing.T, dir string, refused bool, cmds ...string) {
	t.Helper()
	for _, cmd := range cmds {
		reason := hook.InspectShellCommand(t.Context(), cmd, hook.ShellOptions{CWD: dir})
		if (reason != "") != refused {
			t.Errorf("%q: refused = %v, want %v (%s)", cmd, reason != "", refused, reason)
		}
	}
}

func TestCleanForceFromConfigEnv(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expectRefused(t, dir, true,
		"CLEAN_FORCE=false git --config-env=clean.requireForce=CLEAN_FORCE clean",
		"export F=off; git --config-env clean.requireForce=F clean -d",
		"git --config-env=clean.requireForce=UNKNOWN_VAR clean",
		"F=$OTHER git --config-env=clean.requireForce=F clean",
	)
	expectRefused(t, dir, false,
		"CLEAN_FORCE=true git --config-env=clean.requireForce=CLEAN_FORCE clean",
		"F=false git --config-env clean.requireForce=F clean -n",
	)
}

func TestHeredocDelimiterOnContinuedLines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expectRefused(t, dir, true,
		"cat <<EOF\nbody\nE\\\nOF\ngit reset --hard",
		"cat <<EOF\nE\\\nOF\ngit reset --hard\nEOF",
		"cat <<-EOF\n\tbody\n\tE\\\nOF\ngit reset --hard\nEOF",
		"echo \"$(cat <<EOF\nE\\\nOF\ngit reset --hard)\"",
	)
	expectRefused(t, dir, false,
		"cat <<'EOF'\nE\\\nOF\ngit reset --hard\nEOF",
		"cat <<EOF\nE\\\\\nOF\ngit reset --hard\nEOF",
	)
}

func TestHeredocReadByGroupOrSource(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var refused []string
	for _, head := range []string{
		"{ bash; }", "( bash )", "{ echo a; bash; }", "if true; then bash; fi", "while true; do sh; done",
		"source /dev/stdin", ". /dev/stdin", "source /dev/fd/0", ". /proc/self/fd/0", "bash /dev/stdin",
	} {
		refused = append(refused,
			head+" <<'EOF'\ngit commit --no-verify -m x\nEOF", head+" <<'EOF'\ngit reset --hard\nEOF")
	}
	expectRefused(t, dir, true, refused...)
	expectRefused(t, dir, false,
		"{ cat; } <<'EOF'\ngit reset --hard\nEOF",
		"( cat ) <<'EOF'\ngit reset --hard\nEOF",
		"{ bash; }; cat <<'EOF'\ngit reset --hard\nEOF",
		"(bash); { cat; } <<'EOF'\ngit reset --hard\nEOF",
		"source ./env.sh <<'EOF'\ngit reset --hard\nEOF",
	)
}

func TestOnlyShellScriptsOnStdinAreInspected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	body := " <<'EOF'\ngit reset --hard\nEOF"
	expectRefused(t, dir, true,
		"bash"+body, "bash -s arg"+body, "bash -"+body, "bash -x -o pipefail"+body, "bash 0"+body[1:],
		"bash -s -- ./x"+body,
	)
	expectRefused(t, dir, false,
		"bash ./script.sh"+body, "bash -s 3"+body[1:], "bash 3"+body[1:], "bash - ./script.sh"+body,
		"bash -x script.sh"+body, "cat"+body+"\necho | bash ./x.sh", "cat 3"+body[1:]+"\n",
	)
}

func TestManyUnterminatedHeredocsAreQuick(t *testing.T) {
	t.Parallel()
	filler := strings.Repeat(strings.Repeat("x", 100)+"\n", 8500)
	var oneLine, manyLines, distinct strings.Builder
	oneLine.WriteString("cat")
	for i := range 4000 {
		oneLine.WriteString(" <<E" + strings.Repeat("a", i%7+1))
		manyLines.WriteString("cat <<E\n")
		fmt.Fprintf(&distinct, "cat <<E%d\n", i)
	}
	start := time.Now()
	for _, script := range []string{
		oneLine.String() + "\n" + filler,
		"echo $(" + oneLine.String() + "\n" + filler + ")",
		manyLines.String() + filler,
		distinct.String() + filler,
	} {
		hook.InspectShellCommand(t.Context(), script, hook.ShellOptions{CWD: t.TempDir()})
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("inspection took %s", took)
	}
}

func TestCheckoutOfOneArgumentAsksGit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	for _, rel := range []string{"Makefile", "gone", "app.py", "sub/inner", "release.json"} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "init")
	git("branch", "topic/readme.md")
	git("branch", "sub")
	for _, rel := range []string{"gone", "sub/inner"} {
		if err := os.Remove(filepath.Join(dir, rel)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()

	expectRefused(t, dir, true,
		"git checkout gone", "git checkout Makefile", "git checkout release.json", "git checkout '*.py'",
		"git checkout .", "git checkout :/", "git checkout sub/", "git checkout nowhere/../gone",
	)
	expectRefused(t, dir, false,
		"git checkout topic/readme.md", "git checkout sub", "git checkout HEAD", "git checkout main...topic/readme.md",
		"git checkout feature/new.js", "git checkout untracked.md", "git checkout ':/init'",
	)
	expectRefused(t, outside, true,
		"git -C "+dir+" checkout gone",
		"git --git-dir="+dir+"/.git --work-tree="+dir+" checkout gone",
		// Git cannot answer outside a repository, so the name decides.
		"git checkout gone.py",
		"git -C "+dir+"/missing checkout gone.py",
	)
	expectRefused(t, outside, false,
		"git -C "+dir+" checkout topic/readme.md",
		"git --git-dir="+dir+"/.git checkout topic/readme.md",
	)
}

func TestCheckoutConflictAndAbbreviatedWrapperOptions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expectRefused(t, dir, false,
		"git checkout --conflict=diff3 -- a.go", "git checkout --conflict merge a.go",
		"git checkout --confl=zdiff3 -- a.go",
	)
	expectRefused(t, dir, true,
		"git checkout --conflict=diff3 --no-conflict -- a.go",
		"gtimeout --sig TERM 2 git reset --hard",
		"timeout --kill 1 2 git reset --hard",
		"nice --adj 5 git reset --hard",
		"stdbuf --out L git reset --hard",
		"sudo --us dev git reset --hard",
		"ls | xargs --max-a 1 git checkout --",
	)
}

func TestShellSyntaxCheckIsAllowed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	body := " <<'EOF'\ngit reset --hard\nEOF"
	expectRefused(t, dir, false,
		"bash -n"+body, "bash -xn"+body, "bash -o noexec"+body, "zsh -n -c 'git reset --hard'",
	)
	expectRefused(t, dir, true,
		"bash -n +n"+body, "bash -c 'git reset --hard' -n", "bash -s -- -n"+body, "bash -n <<EOF\n$(git reset --hard)\nEOF",
	)
}

func TestRelativeGitDirFollowsLaterDirectoryChange(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	nested := filepath.Join(parent, "repo")
	for _, dir := range []string{parent, nested} {
		runGit(t, "", "init", "-q", "-b", "main", dir)
		runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	}
	runGit(t, parent, "branch", "Makefile")
	if err := os.WriteFile(filepath.Join(nested, "Makefile"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, nested, "add", "Makefile")

	expectRefused(t, parent, true,
		"git --git-dir=.git --work-tree=. -C repo checkout Makefile",
		"GIT_DIR=.git GIT_WORK_TREE=. git -C repo checkout Makefile",
	)
	expectRefused(t, parent, false, "git --git-dir=.git --work-tree=. checkout Makefile")
}

// A partial clone fetches a missing object on lookup, which can hang on the network.
func TestCheckoutQuestionStaysOffline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	marker := filepath.Join(dir, "fetched")
	stub := filepath.Join(dir, "ssh-stub")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\ntouch '"+marker+"'\nsleep 10\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	runGit(t, "", "init", "-q", "-b", "main", repo)
	for _, kv := range [][2]string{
		{"core.repositoryFormatVersion", "1"},
		{"extensions.partialClone", "origin"},
		{"remote.origin.url", "ssh://stub.invalid/repo"},
		{"remote.origin.promisor", "true"},
		{"core.sshCommand", stub},
	} {
		runGit(t, repo, "config", kv[0], kv[1])
	}

	start := time.Now()
	expectRefused(t, repo, false, "git checkout "+strings.Repeat("1", 40))
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("inspection took %s", took)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the inspection contacted the remote")
	}
}
