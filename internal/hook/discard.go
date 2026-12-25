package hook

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

// gitSpec lists the options of one Git subcommand, as far as needed to read an
// argument list the way Git does.
type gitSpec struct {
	long        []string        // long option names without the leading "--"
	longArg     []string        // long options that take a value, also listed in long
	short       map[byte]string // short flags that stand for a long option
	shortArg    string          // short flags that require a value
	shortOptArg string          // short flags with an optional attached value
}

type gitArgs struct {
	flags  map[string]bool // long option name to whether it is on; the last one wins
	before []string        // positionals before "--"
	after  []string        // positionals after "--"
}

var discardSpecs = map[string]gitSpec{
	"checkout": {
		long: []string{
			"quiet", "progress", "force", "ours", "theirs", "track", "no-track", "guess", "detach", "orphan",
			"ignore-skip-worktree-bits", "merge", "conflict", "patch", "unified", "inter-hunk-context",
			"ignore-other-worktrees", "overwrite-ignore", "recurse-submodules", "overlay",
			"pathspec-from-file", "pathspec-file-nul", "help",
		},
		longArg: []string{"orphan", "conflict", "unified", "inter-hunk-context", "pathspec-from-file"},
		short: map[byte]string{
			'q': "quiet", 'f': "force", 't': "track", 'd': "detach", 'm': "merge", 'p': "patch",
			'b': "new-branch", 'B': "new-branch", 'h': "help",
		},
		shortArg:    "bBU",
		shortOptArg: "t",
	},
	"switch": {
		long: []string{
			"create", "force-create", "detach", "guess", "force", "discard-changes", "merge", "conflict", "quiet",
			"progress", "track", "no-track", "orphan", "ignore-other-worktrees", "recurse-submodules", "help",
		},
		longArg:     []string{"create", "force-create", "conflict", "orphan"},
		short:       map[byte]string{'f': "force", 'h': "help"},
		shortArg:    "cC",
		shortOptArg: "t",
	},
	"restore": {
		long: []string{
			"source", "patch", "unified", "inter-hunk-context", "worktree", "staged", "quiet", "progress", "ours",
			"theirs", "merge", "conflict", "ignore-unmerged", "ignore-skip-worktree-bits", "recurse-submodules",
			"overlay", "pathspec-from-file", "pathspec-file-nul", "help",
		},
		longArg:  []string{"source", "unified", "inter-hunk-context", "conflict", "pathspec-from-file"},
		short:    map[byte]string{'S': "staged", 'W': "worktree", 'h': "help"},
		shortArg: "sU",
	},
	"reset": {
		long: []string{
			"quiet", "refresh", "soft", "mixed", "hard", "merge", "keep", "patch", "recurse-submodules",
			"pathspec-from-file", "pathspec-file-nul", "intent-to-add", "unified", "inter-hunk-context", "help",
		},
		longArg:  []string{"pathspec-from-file", "unified", "inter-hunk-context"},
		short:    map[byte]string{'h': "help"},
		shortArg: "U",
	},
	"clean": {
		long:     []string{"force", "interactive", "dry-run", "quiet", "exclude", "help"},
		longArg:  []string{"exclude"},
		short:    map[byte]string{'f': "force", 'i': "interactive", 'n': "dry-run", 'h': "help"},
		shortArg: "e",
	},
	// "worktree" lists the options of "git worktree remove".
	"worktree": {
		long:  []string{"force", "help"},
		short: map[byte]string{'f': "force", 'h': "help"},
	},
	"rm": {
		long: []string{
			"dry-run", "quiet", "cached", "force", "ignore-unmatch", "sparse", "pathspec-from-file",
			"pathspec-file-nul", "help",
		},
		longArg: []string{"pathspec-from-file"},
		short:   map[byte]string{'f': "force", 'n': "dry-run", 'q': "quiet", 'h': "help"},
	},
	// "-n" is --no-create here, not a dry run: -f still overwrites existing files.
	"checkout-index": {
		long: []string{
			"all", "ignore-skip-worktree-bits", "force", "quiet", "create", "index", "stdin", "temp", "prefix",
			"stage", "help",
		},
		longArg: []string{"prefix", "stage"},
		short:   map[byte]string{'a': "all", 'f': "force", 'h': "help"},
	},
	// "update" stands for "-u", which has no long name.
	"read-tree": {
		long: []string{
			"index-output", "empty", "verbose", "trivial", "aggressive", "reset", "prefix", "update",
			"exclude-per-directory", "dry-run", "sparse-checkout", "debug-unpack", "recurse-submodules", "quiet",
			"help",
		},
		longArg: []string{"index-output", "prefix", "exclude-per-directory"},
		short:   map[byte]string{'u': "update", 'n': "dry-run", 'v': "verbose", 'q': "quiet", 'h': "help"},
	},
}

// resolveLong maps a long option, possibly negated or abbreviated to a unique
// prefix, to its name and state. Git rejects ambiguous and unknown names.
func (s gitSpec) resolveLong(name string) (string, bool, bool) {
	if slices.Contains(s.long, name) {
		return name, true, true
	}
	if base, ok := strings.CutPrefix(name, "no-"); ok && slices.Contains(s.long, base) {
		return base, false, true
	}
	var match string
	var on bool
	count := 0
	for _, option := range s.long {
		if strings.HasPrefix(option, name) {
			match, on = option, true
			count++
		}
		if strings.HasPrefix("no-"+option, name) {
			match, on = option, false
			count++
		}
	}
	return match, on, count == 1
}

func (s gitSpec) parse(args []string) gitArgs {
	out := gitArgs{flags: make(map[string]bool)}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			out.after = args[i+1:]
			return out
		case strings.HasPrefix(a, "--"):
			name, _, attached := strings.Cut(a[2:], "=")
			option, on, ok := s.resolveLong(name)
			if !ok {
				continue
			}
			out.flags[option] = on
			if on && !attached && slices.Contains(s.longArg, option) {
				i++
			}
		case len(a) > 1 && a[0] == '-':
			for j := 1; j < len(a); j++ {
				ch := a[j]
				if name := s.short[ch]; name != "" {
					out.flags[name] = true
				}
				if strings.IndexByte(s.shortArg, ch) >= 0 {
					if j == len(a)-1 {
						i++
					}
					break
				}
				if strings.IndexByte(s.shortOptArg, ch) >= 0 {
					break
				}
			}
		default:
			out.before = append(out.before, a)
		}
	}
	return out
}

// gitQuestionBudget bounds all Git calls of one inspection, well inside the
// harness's hook timeout.
const gitQuestionBudget = 2 * time.Second

// askGitIsPath reports whether "git checkout <arg>" in dir would restore paths.
// ok is false when Git cannot answer.
func askGitIsPath(ctx context.Context, deadline time.Time, dir, gitDir, workTree, arg string) (isPath, ok bool) {
	if dir == "" {
		return false, false
	}
	ctx, cancel := context.WithDeadline(gitx.WithLocalOnly(gitx.WithCleanRepoEnv(ctx)), deadline)
	defer cancel()
	base := []string{"-c", "core.fsmonitor=false"}
	if gitDir != "" {
		base = append(base, "--git-dir="+gitDir)
	}
	if workTree != "" {
		base = append(base, "--work-tree="+workTree)
	}
	// ":/" alone is every path. ":/text" searches commit messages.
	if arg == ":/" {
		return true, true
	}
	revision := arg + "^{commit}"
	if strings.HasPrefix(arg, ":/") {
		revision = arg
	}
	if !strings.HasPrefix(arg, ":") || revision == arg {
		verify := append(slices.Clone(base), "rev-parse", "--verify", "--quiet", "--end-of-options", revision)
		if _, err := gitx.Run(ctx, dir, verify...); err == nil {
			return false, true
		}
	}
	tracked, err := gitx.RunBytes(ctx, dir, append(base, "ls-files", "-z", "--", arg)...)
	if err != nil {
		return false, false
	}
	return len(tracked) > 0, true
}

// detectDiscard returns a refusal when a Git subcommand would discard uncommitted
// changes. stdinArgs means a wrapper such as xargs appends arguments that are
// not visible here. isPath reports whether a lone checkout argument names paths.
func detectDiscard(subcmd string, args []string, cleanUnforced, stdinArgs bool, isPath func(string) bool) string {
	if subcmd == "stash" {
		help := slices.Contains(args, "-h") || slices.Contains(args, "--help")
		if len(args) > 0 && (args[0] == "drop" || args[0] == "clear") && !help {
			return discardRefusal("git stash " + args[0])
		}
		return ""
	}
	if subcmd == "worktree" {
		if len(args) == 0 || args[0] != "remove" {
			return ""
		}
		args = args[1:]
	}
	spec, ok := discardSpecs[subcmd]
	if !ok {
		return ""
	}
	p := spec.parse(args)
	on := func(name string) bool { return p.flags[name] }
	if on("help") {
		return ""
	}

	var form string
	switch subcmd {
	case "checkout":
		form = checkoutDiscard(p, stdinArgs, isPath)
	case "switch":
		if on("force") || on("discard-changes") {
			form = "git switch --discard-changes"
		}
	case "restore":
		if !on("staged") || on("worktree") {
			form = "git restore of the working tree"
		}
	case "reset":
		switch {
		case on("hard"):
			form = "git reset --hard"
		case on("merge"):
			form = "git reset --merge"
		}
	case "clean":
		if !on("dry-run") && (on("force") || on("interactive") || cleanUnforced) {
			form = "git clean without --dry-run"
		}
	case "worktree":
		// Without --force, Git itself refuses to remove a worktree with changes.
		if on("force") {
			form = "git worktree remove --force"
		}
	case "rm":
		if on("force") && !on("cached") && !on("dry-run") {
			form = "git rm --force"
		}
	case "checkout-index":
		// --prefix and --temp write somewhere other than the working tree.
		if on("force") && !on("prefix") && !on("temp") {
			form = "git checkout-index --force"
		}
	case "read-tree":
		if on("reset") && on("update") && !on("dry-run") {
			form = "git read-tree --reset -u"
		}
	}
	if form == "" {
		return ""
	}
	return discardRefusal(form)
}

func checkoutDiscard(p gitArgs, stdinArgs bool, isPath func(string) bool) string {
	switch {
	case p.flags["force"]:
		return "git checkout --force"
	case p.flags["ours"] || p.flags["theirs"] || p.flags["merge"] || p.flags["conflict"]:
		return ""
	case p.flags["patch"]:
		return "git checkout --patch"
	case p.flags["pathspec-from-file"] || len(p.after) > 0:
		return "git checkout of paths"
	case p.flags["new-branch"] || p.flags["orphan"] || p.flags["detach"] || p.flags["track"]:
		return ""
	case stdinArgs || len(p.before) > 1:
		return "git checkout of paths"
	// An empty word stands for a command substitution, and "-" is the previous branch.
	case len(p.before) == 1 && p.before[0] != "" && p.before[0] != "-" && isPath(p.before[0]):
		return "git checkout of paths"
	}
	return ""
}

// pathExtensions marks a name as a file even after the file was deleted.
var pathExtensions = []string{
	".c", ".cpp", ".css", ".go", ".h", ".html", ".java", ".js", ".json", ".jsx", ".kt", ".lock", ".lua", ".md",
	".mod", ".py", ".rb", ".rs", ".sh", ".sql", ".sum", ".swift", ".toml", ".ts", ".tsx", ".txt", ".xml",
	".yaml", ".yml",
}

// looksLikePath decides from the name alone, for when Git cannot answer.
func looksLikePath(arg string, exists func(string) bool) bool {
	if strings.HasPrefix(arg, ":") || strings.ContainsAny(arg, "*?[") && !strings.Contains(arg, "^{") {
		return true
	}
	// No component of a ref name may start with a dot. "A...B" is a revision.
	if !strings.Contains(arg, "...") {
		for part := range strings.SplitSeq(arg, "/") {
			if strings.HasPrefix(part, ".") {
				return true
			}
		}
	}
	return strings.HasSuffix(arg, "/") || slices.Contains(pathExtensions, path.Ext(arg)) || exists(arg)
}

func discardRefusal(form string) string {
	return discardPrefix + "`" + form + "`, which discards uncommitted changes. " +
		"Save them with `git stash push` or a commit, or ask the user to run the command."
}

const discardPrefix = "blocked "

// blockMessage words a reason from the shell inspection for the agent.
func blockMessage(reason string) string {
	if strings.HasPrefix(reason, discardPrefix) {
		return "agentctl: " + reason
	}
	return "agentctl: blocked git hook bypass: " + reason
}

func pathExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// disablesCleanForce reads one "-c" value. It reports whether the value sets
// clean.requireForce, and whether it turns the requirement off.
func disablesCleanForce(spec string) (set, disabled bool) {
	key, value, hasValue := strings.Cut(spec, "=")
	if !strings.EqualFold(strings.TrimSpace(key), "clean.requireForce") {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "false", "no", "off", "0", "":
		return true, hasValue
	}
	return true, false
}

// configEnvDisablesCleanForce reads one "--config-env" value, "<key>=<variable>".
// A variable whose value is not visible here may turn the requirement off.
func configEnvDisablesCleanForce(spec string, env map[string]string) (set, disabled bool) {
	eq := strings.LastIndexByte(spec, '=')
	if eq < 0 || !strings.EqualFold(spec[:eq], "clean.requireForce") {
		return false, false
	}
	value, known := env[spec[eq+1:]]
	if !known || strings.Contains(value, "$") {
		return true, true
	}
	return disablesCleanForce(spec[:eq] + "=" + value)
}
