package hook_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

// discardDir holds one file and one directory whose names could be branches.
func discardDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("all:\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return dir
}

func TestShellRefusesDiscards(t *testing.T) {
	t.Parallel()
	dir := discardDir(t)

	for _, cmd := range []string{
		// checkout
		"git checkout -- a.go",
		"git checkout HEAD -- a.go",
		"git checkout HEAD a.go",
		"git checkout main pkg",
		"git checkout .",
		"git checkout :/",
		"git checkout ':(top)*.go'",
		"git checkout --pathspec-from-file=list",
		"git checkout --pathspec-from list",
		"git checkout Makefile",
		"git checkout pkg",
		"git checkout deleted.go",
		"git checkout ./gone",
		"git checkout .gitignore",
		"git checkout gone/",
		"git checkout '*.go'",
		"git checkout -f",
		"git checkout -qf main",
		"git checkout --force main",
		"git checkout --forc main",
		"git checkout main -f",
		"git checkout -p",
		"git checkout -q -- a.go",
		"git checkout -- --ours",
		// switch
		"git switch -f main",
		"git switch --force main",
		"git switch --discard-changes main",
		"git switch --discard main",
		"git switch main -qf",
		// restore
		"git restore a.go",
		"git restore .",
		"git restore --worktree a.go",
		"git restore --staged --worktree a.go",
		"git restore -SW a.go",
		"git restore -S -W a.go",
		"git restore --source=HEAD~1 a.go",
		"git restore -s HEAD a.go",
		"git restore -sSTAGED a.go",
		"git restore --source --staged a.go",
		"git restore --staged --no-staged a.go",
		"git restore -p",
		"git restore --pathspec-from-file=list",
		"git restore -- --staged",
		// reset
		"git reset --hard",
		"git reset --har HEAD~1",
		"git reset HEAD~1 --hard",
		"git reset -q --hard",
		"git reset --merge ORIG_HEAD",
		// clean
		"git clean -f",
		"git clean -fd",
		"git clean -xdf",
		"git clean --force",
		"git clean --forc -d",
		"git clean -i",
		"git clean --interactive",
		"git clean -e keep -f",
		"git clean -f -e -n",
		"git clean -fen",
		"git clean -f --exclude --dry-run",
		"git clean -f -- -n",
		"git clean -n --no-dry-run -f",
		"git -c clean.requireForce=false clean",
		"git -cclean.requireforce=no clean -d",
		// stash
		"git stash drop",
		"git stash drop -q stash@{1}",
		"git stash clear",
		// global options, wrappers and nesting
		"git -C pkg reset --hard",
		"git --git-dir=.git --work-tree . reset --hard",
		"/usr/bin/git reset --hard",
		"GIT_DIR=.git git reset --hard",
		"cd pkg && git reset --hard",
		"true; git reset --hard",
		"echo $(git reset --hard)",
		"bash -c 'git reset --hard'",
		"eval git reset --hard",
		"env -i git reset --hard",
		"timeout 30 git reset --hard",
		"timeout -s KILL -k 5 30s git reset --hard",
		"timeout --signal KILL --preserve-status 30 git reset --hard",
		"nice git reset --hard",
		"nice -n 10 git reset --hard",
		"nice -10 git reset --hard",
		"stdbuf -oL -e 0 git reset --hard",
		"sudo git reset --hard",
		"sudo -u dev -E git reset --hard",
		"sudo --user dev FOO=1 git reset --hard",
		"sudo -n timeout 5 nice git reset --hard",
		"ls | xargs git checkout --",
		"ls | xargs git checkout",
		"ls | xargs -n 1 git checkout HEAD",
		"ls | xargs git restore",
		"ls | xargs -I {} git checkout -- {}",
		"ls | xargs -I{} git checkout {}",
		"ls | xargs -0 -P4 git clean -f",
		// heredocs
		"bash <<EOF\ngit reset --hard\nEOF",
		"bash <<'EOF'\ngit reset --hard\nEOF",
		"sh -s -- x <<EOF\ngit reset --hard\nEOF",
		"sudo bash <<-EOF\n\tgit reset --hard\n\tEOF",
		"cat <<EOF | bash\ngit reset --hard\nEOF",
		"sudo -s <<EOF\ngit reset --hard\nEOF",
		"git --work-tree=. checkout Makefile",
		"cat <<EOF\n$(git reset --hard)\nEOF",
		"cat <<EOF\ntext `git reset --hard` text\nEOF",
		"cat <<EOF\nbody\nEOF\ngit reset --hard",
		"cat <<A <<'B'\none\nA\ntwo\nB\ngit reset --hard",
		"cat <<A <<B\none\nA\n$(git reset --hard)\nB",
		"cat <<-EOF\n\tbody\n\tEOF\ngit reset --hard",
		"cat <<EOF > notes && git reset --hard\nbody\nEOF",
		"git commit -m \"$(cat <<'EOF'\ndon't (stop\nEOF\n)\" && git reset --hard",
		// "<<" as a shift must not hide later lines.
		"echo $((1<<2))\ngit reset --hard",
		"((x = 1 << 2))\ngit reset --hard",
		"cat <<<text\ngit reset --hard",
		// worktree, rm, checkout-index and read-tree
		"git worktree remove --force ../wt",
		"git worktree remove -f ../wt",
		"git worktree remove -ff ../wt",
		"git worktree remove ../wt --forc",
		"git -C pkg worktree remove -f ../wt",
		"git rm -f a.go",
		"git rm -rf pkg",
		"git rm -r --force pkg",
		"git rm --cached --no-cached -f a.go",
		"git checkout-index -f a.go",
		"git checkout-index -a -f",
		"git checkout-index --force --all",
		"git checkout-index -fa",
		"git checkout-index -f -n a.go",
		"git checkout-index -f --temp --no-temp a.go",
		"git read-tree --reset -u HEAD",
		"git read-tree -u --reset HEAD~1",
		// find
		"find . -exec git checkout -- {} \\;",
		"find . -execdir git checkout -- {} \\;",
		"find . -ok git checkout -- {} \\;",
		"find . -okdir git checkout -- {} \\;",
		"find . -exec git checkout -- {} +",
		"find . -name '*.go' -exec git checkout {} ';'",
		"find . -exec git restore {} \\;",
		"find . -exec git -C {} checkout {} \\;",
		"find . -exec git reset --hard \\;",
		"find . -exec git clean -f {} +",
		"find . -exec git stash drop \\;",
		"find . -exec git rm -f {} +",
		"find . -exec env git -C {} reset --hard \\;",
		"find . -exec sh -c 'git reset --hard' \\;",
		"find . -exec git status \\; -exec git reset --hard \\;",
		"sudo find . -exec git restore {} +",
	} {
		reason := hook.InspectShellCommand(t.Context(), cmd, hook.ShellOptions{CWD: dir})
		if !strings.Contains(reason, "discards uncommitted changes") {
			t.Errorf("%q was not refused (reason %q)", cmd, reason)
		}
	}
}

func TestShellAllowsCommandsThatKeepChanges(t *testing.T) {
	t.Parallel()
	dir := discardDir(t)

	for _, cmd := range []string{
		"git worktree remove ../wt",
		"git worktree remove --no-force ../wt",
		"git worktree add --force ../wt main",
		"git worktree add -f ../wt",
		"git worktree list",
		"git worktree prune",
		"git worktree move ../wt ../other",
		"git worktree remove -h",
		"git rm a.go",
		"git rm -r pkg",
		"git rm --cached -f a.go",
		"git rm -rf --cached pkg",
		"git rm -n -f a.go",
		"git rm --dry-run -rf pkg",
		"git rm -- -f",
		"git rm -f --help",
		"git checkout-index a.go",
		"git checkout-index -a",
		"git checkout-index -f --prefix=out/ -a",
		"git checkout-index -f --prefix out/ -a",
		"git checkout-index -f --temp a.go",
		"git read-tree --reset HEAD",
		"git read-tree -m -u HEAD",
		"git read-tree --reset -u -n HEAD",
		"git read-tree --reset -u --dry-run HEAD",
		"find . -exec git status \\;",
		"find . -name '*.go'",
		"find . -exec git checkout main \\;",
		"find . -name .git -exec git -C {}/.. checkout main \\;",
		"find . -maxdepth 1 -type d -exec git -C {} checkout main \\;",
		"find . -exec git --git-dir={} checkout main \\;",
		"find . -exec rm -f {} +",
		"find . -exec git restore --staged {} +",
		"find . -name git -newer x",
		"find . -exec sh -c 'git checkout main' \\;",
		"git checkout main",
		"git checkout feature/login",
		"git checkout v1.2",
		"git checkout -",
		"git checkout HEAD~1",
		"git checkout main...topic",
		"git checkout ':/' --ours",
		"git checkout \"$BRANCH\"",
		"git checkout $(git branch --show-current)",
		"git checkout main --",
		"git checkout -b topic",
		"git checkout -b topic origin/main",
		"git checkout -B topic main",
		"git checkout -qbtopic main",
		"git checkout --orphan clean main",
		"git checkout --detach HEAD~2",
		"git checkout -t origin/topic",
		"git checkout --track origin/topic",
		"git checkout --ours a.go",
		"git checkout --theirs -- a.go",
		"git checkout -m a.go",
		"git checkout --merge -- a.go",
		"git checkout --no-force main",
		"git switch main",
		"git switch -c topic origin/main",
		"git switch -cfix main",
		"git restore --staged a.go",
		"git restore -S .",
		"git restore --stag -- --worktree",
		"git restore --staged -- -W",
		"git reset",
		"git reset --soft HEAD~1",
		"git reset --mixed",
		"git reset --keep HEAD~1",
		"git reset HEAD a.go",
		"git reset -- --hard",
		"git reset --help",
		"git stash drop -h",
		"git stash clear --help",
		"git clean -n",
		"git clean -nfd",
		"git clean -f --dry-run",
		"git clean -fd --dry",
		"git clean -efoo -n",
		"git clean -e -f -n",
		"git clean -- -f",
		"git -c clean.requireForce=false clean -n",
		"git -c clean.requireForce=true clean",
		"git stash",
		"git stash push -m 'before git reset --hard'",
		"git stash pop",
		"git stash apply",
		"git stash list",
		"git stash show -p",
		"git commit -m 'drop git checkout -- and git stash drop'",
		"git log --grep='git clean -fd'",
		"git grep 'git reset --hard'",
		"echo git reset --hard",
		"# git reset --hard",
		"timeout 30 git status",
		"sudo -u git ls",
		"ls | xargs grep checkout",
		"ls | xargs git reset",
		"cat > notes.md <<'EOF'\ngit reset --hard\nEOF",
		"cat > notes.md <<EOF\ngit reset --hard\nEOF",
		"cat <<-\"END OF\" > notes.md\n\tgit reset --hard\n\tEND OF\n",
		"cat <<\\EOF\n$(git reset --hard)\nEOF",
		"cat <<EOF\n\\$(git reset --hard)\nEOF",
		"cat 0<<EOF\ngit reset --hard\nEOF",
		"cat <<A <<B\ngit reset --hard\nA\ngit clean -f\nB\necho done",
		"git commit -F - <<'EOF'\nfix: don't run git reset --hard\nEOF",
		"git commit -m \"$(cat <<'EOF'\n(don't) git reset --hard\nEOF\n)\"",
		"bash -c 'cat' <<EOF\ngit reset --hard\nEOF",
	} {
		if reason := hook.InspectShellCommand(t.Context(), cmd, hook.ShellOptions{CWD: dir}); reason != "" {
			t.Errorf("%q was refused: %s", cmd, reason)
		}
	}
}

func TestAgentHookRefusesDiscardInEveryHarness(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	quoted, err := json.Marshal(dir)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	cfg := config.Config{HomeDir: dir, AgentHome: filepath.Join(dir, ".agents")}

	for _, tc := range []struct {
		harness, input string
		wantExit       int
	}{
		{"claude", `{"tool_name":"Bash","cwd":%s,"tool_input":{"command":"git reset --hard"}}`, 2},
		{"codex", `{"tool_name":"shell","cwd":%s,"tool_input":{"command":["git","reset","--hard"]}}`, 2},
		{"antigravity", `{"cwd":%s,"toolCall":{"name":"run_command","args":{"CommandLine":"git reset --hard"}}}`, 0},
	} {
		var out, errBuf bytes.Buffer
		code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
			Harness: tc.harness,
			Event:   "pre-tool",
			Config:  cfg,
			Stdin:   strings.NewReader(strings.Replace(tc.input, "%s", string(quoted), 1)),
			Stdout:  &out,
			Stderr:  &errBuf,
		})
		message := errBuf.String() + out.String()
		if code != tc.wantExit || !strings.Contains(message, "agentctl: blocked `git reset --hard`") {
			t.Errorf("%s: exit = %d, want %d, output %q", tc.harness, code, tc.wantExit, message)
		}
		if tc.harness == "antigravity" && !strings.Contains(out.String(), `"decision":"deny"`) {
			t.Errorf("antigravity did not deny: %q", out.String())
		}
	}
}
