package hook

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
)

type shellToken struct {
	text           string
	isSep          bool
	isSub          bool
	quoted         bool
	isRedir        bool
	redirHasTarget bool
}

// ShellOptions configures workspace-aware inspection of shell commands.
type ShellOptions struct {
	CWD         string
	HomeDir     string
	AgentHome   string
	InWorkspace func(context.Context, string) bool
}

type shellEvalState struct {
	cwd          string
	homeDir      string
	agentHome    string
	exportedEnv  map[string]string
	inWorkspace  func(ctx context.Context, dir string) bool
	recursionCap int
}

// InspectShellCommand parses a shell command string and returns a non-empty block reason
// if any command (including subshells and shell -c wrappers) attempts a Git hook bypass.
func InspectShellCommand(ctx context.Context, cmdStr string, opts ShellOptions) string {
	state := shellEvalState{
		cwd:          opts.CWD,
		homeDir:      opts.HomeDir,
		agentHome:    opts.AgentHome,
		exportedEnv:  make(map[string]string),
		inWorkspace:  opts.InWorkspace,
		recursionCap: 8,
	}
	return inspectShellScript(ctx, cmdStr, &state)
}

// InspectCommandArgv inspects an argv slice directly (for non-shell structured tool payloads).
func InspectCommandArgv(ctx context.Context, argv []string, opts ShellOptions) string {
	if len(argv) == 0 {
		return ""
	}
	state := shellEvalState{
		cwd:          opts.CWD,
		homeDir:      opts.HomeDir,
		agentHome:    opts.AgentHome,
		exportedEnv:  make(map[string]string),
		inWorkspace:  opts.InWorkspace,
		recursionCap: 8,
	}
	toks := make([]shellToken, len(argv))
	for i, arg := range argv {
		toks[i] = shellToken{text: arg, quoted: true}
	}
	return inspectSimpleCommand(ctx, toks, &state)
}

func inspectShellScript(ctx context.Context, script string, state *shellEvalState) string {
	if strings.TrimSpace(script) == "" || state.recursionCap <= 0 {
		return ""
	}
	tokens := tokenizeShell(script)

	type savedShellScope struct {
		cwd         string
		exportedEnv map[string]string
	}
	var scopes []savedShellScope

	var current []shellToken
	flush := func() string {
		if len(current) == 0 {
			return ""
		}
		reason := inspectSimpleCommand(ctx, current, state)
		current = current[:0]
		return reason
	}

	for _, tok := range tokens {
		if tok.isSub {
			if state.recursionCap > 0 {
				subState := *state
				subState.exportedEnv = cloneMap(state.exportedEnv)
				subState.recursionCap = state.recursionCap - 1
				if reason := inspectShellScript(ctx, tok.text, &subState); reason != "" {
					return reason
				}
			}
			continue
		}
		if tok.isSep {
			if reason := flush(); reason != "" {
				return reason
			}
			switch tok.text {
			case "(":
				scopes = append(scopes, savedShellScope{
					cwd:         state.cwd,
					exportedEnv: cloneMap(state.exportedEnv),
				})
			case ")":
				if n := len(scopes); n > 0 {
					prev := scopes[n-1]
					scopes = scopes[:n-1]
					state.cwd = prev.cwd
					state.exportedEnv = prev.exportedEnv
				}
			}
			continue
		}
		current = append(current, tok)
	}
	return flush()
}

func inspectSimpleCommand(ctx context.Context, tokens []shellToken, state *shellEvalState) string {
	tokens = stripShellRedirections(tokens)
	for len(tokens) > 0 && !tokens[0].quoted {
		switch tokens[0].text {
		case "", "{", "}", "!", "if", "then", "elif", "else", "do", "while", "until", "coproc":
			tokens = tokens[1:]
			continue
		}
		break
	}
	if len(tokens) == 0 {
		return ""
	}

	words := make([]string, len(tokens))
	for i, t := range tokens {
		words[i] = t.text
	}

	// Handle shell builtins `export` and `unset` cleanly so subsequent commands see env state.
	if words[0] == "export" {
		for _, arg := range words[1:] {
			if arg == "-p" || strings.HasPrefix(arg, "-") {
				continue
			}
			if k, v, ok := splitEnvAssign(arg); ok {
				state.exportedEnv[k] = v
			}
		}
		return ""
	}
	if words[0] == "unset" {
		for _, arg := range words[1:] {
			if !strings.HasPrefix(arg, "-") {
				delete(state.exportedEnv, arg)
			}
		}
		return ""
	}

	// Collect per-command leading VAR=val assignments.
	cmdEnv := cloneMap(state.exportedEnv)
	idx := 0
	for idx < len(words) {
		if k, v, ok := splitEnvAssign(words[idx]); ok {
			cmdEnv[k] = v
			idx++
			continue
		}
		break
	}
	if idx >= len(words) {
		return ""
	}
	args := words[idx:]

	// Track directory changes across chained commands in the same script.
	if args[0] == "cd" || args[0] == "pushd" {
		if target := parseCDTarget(args[1:]); target != "" {
			state.cwd = expandAndJoinDir(state.cwd, target, state.homeDir, state.agentHome, cmdEnv)
		}
		return ""
	}

	effDir := state.cwd
	for len(args) > 0 {
		base := filepath.Base(args[0])
		switch base {
		case "command", "builtin", "exec", "nohup", "time":
			args = args[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
				if args[0] == "--" {
					args = args[1:]
					break
				}
				args = args[1:]
			}
		case "env":
			args = args[1:]
			parsedDir, envStop := parseEnvWrapper(&args, cmdEnv)
			if parsedDir != "" {
				effDir = expandAndJoinDir(effDir, parsedDir, state.homeDir, state.agentHome, cmdEnv)
			}
			if envStop {
				return ""
			}
		default:
			goto doneWrappers
		}
	}
doneWrappers:
	if len(args) == 0 {
		return ""
	}

	base := filepath.Base(args[0])
	switch base {
	case "sh", "bash", "zsh", "dash", "ksh":
		if script := extractShellDashC(args[1:]); script != "" && state.recursionCap > 0 {
			subState := *state
			subState.cwd = effDir
			subState.exportedEnv = cmdEnv
			subState.recursionCap = state.recursionCap - 1
			return inspectShellScript(ctx, script, &subState)
		}
		return ""
	case "eval":
		if len(args) > 1 && state.recursionCap > 0 {
			subState := *state
			subState.cwd = effDir
			subState.exportedEnv = cmdEnv
			subState.recursionCap = state.recursionCap - 1
			return inspectShellScript(ctx, strings.Join(args[1:], " "), &subState)
		}
		return ""
	case "git":
		return inspectGitInvocation(ctx, args[1:], effDir, cmdEnv, state)
	default:
		return ""
	}
}

func parseEnvWrapper(args *[]string, cmdEnv map[string]string) (chdir string, stop bool) {
	list := *args
	sawEndOpts := false
	i := 0
	for i < len(list) {
		a := list[i]
		if !sawEndOpts {
			if a == "--" {
				sawEndOpts = true
				i++
				continue
			}
			if a == "-i" || a == "--ignore-environment" {
				clear(cmdEnv)
				i++
				continue
			}
			if (a == "-C" || a == "--chdir") && i+1 < len(list) {
				chdir = list[i+1]
				i += 2
				continue
			}
			if strings.HasPrefix(a, "-C") && len(a) > 2 {
				chdir = a[2:]
				i++
				continue
			}
			if strings.HasPrefix(a, "--chdir=") {
				chdir = strings.TrimPrefix(a, "--chdir=")
				i++
				continue
			}
			if (a == "-u" || a == "--unset") && i+1 < len(list) {
				delete(cmdEnv, list[i+1])
				i += 2
				continue
			}
			if strings.HasPrefix(a, "-u") && len(a) > 2 {
				delete(cmdEnv, a[2:])
				i++
				continue
			}
			if strings.HasPrefix(a, "--unset=") {
				delete(cmdEnv, strings.TrimPrefix(a, "--unset="))
				i++
				continue
			}
			if strings.HasPrefix(a, "-") {
				i++
				continue
			}
		}
		if k, v, ok := splitEnvAssign(a); ok {
			cmdEnv[k] = v
			i++
			continue
		}
		break
	}
	*args = list[i:]
	return chdir, len(*args) == 0
}

func extractShellDashC(args []string) string {
	sawC := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" {
			if sawC && i+1 < len(args) {
				return args[i+1]
			}
			return ""
		}
		if a == "--rcfile" || a == "--init-file" {
			if i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		if (strings.HasPrefix(a, "-") || strings.HasPrefix(a, "+")) && len(a) > 1 {
			isDash := strings.HasPrefix(a, "-")
			consumeArg := 0
			for _, ch := range a[1:] {
				if isDash && ch == 'c' {
					sawC = true
				}
				if ch == 'o' || ch == 'O' {
					consumeArg++
				}
			}
			i += consumeArg
			continue
		}
		if sawC {
			return a
		}
		return ""
	}
	return ""
}

func inspectGitInvocation(ctx context.Context, args []string, effDir string, env map[string]string, state *shellEvalState) string {
	var (
		subcmd             string
		subIdx             = -1
		gitDirOverride     string
		workTreeOverride   string
		configFileOverride string
		preHooksPaths      []string
	)
	resolvePath := func(rel string) string {
		return expandAndJoinDir(effDir, rel, state.homeDir, state.agentHome, env)
	}

	if gd := env["GIT_DIR"]; gd != "" {
		gitDirOverride = resolvePath(gd)
	}
	if wt := env["GIT_WORK_TREE"]; wt != "" {
		workTreeOverride = resolvePath(wt)
	}
	if gc := env["GIT_CONFIG"]; gc != "" {
		configFileOverride = resolvePath(gc)
	}

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			subcmd = a
			subIdx = i
			break
		}
		switch {
		case a == "-C":
			if i+1 < len(args) {
				effDir = resolvePath(args[i+1])
				i++
			}
		case strings.HasPrefix(a, "-C") && len(a) > 2:
			effDir = resolvePath(a[2:])
		case a == "-c":
			if i+1 < len(args) {
				if isProtectedGitHookConfig(args[i+1]) {
					preHooksPaths = append(preHooksPaths, "-c "+args[i+1])
				}
				i++
			}
		case strings.HasPrefix(a, "-c") && len(a) > 2:
			if isProtectedGitHookConfig(a[2:]) {
				preHooksPaths = append(preHooksPaths, a)
			}
		case strings.HasPrefix(a, "--config-env="):
			val := strings.TrimPrefix(a, "--config-env=")
			if isProtectedGitHookConfig(val) {
				preHooksPaths = append(preHooksPaths, a)
			}
		case a == "--config-env":
			if i+1 < len(args) {
				if isProtectedGitHookConfig(args[i+1]) {
					preHooksPaths = append(preHooksPaths, "--config-env "+args[i+1])
				}
				i++
			}
		case strings.HasPrefix(a, "--git-dir="):
			gitDirOverride = resolvePath(strings.TrimPrefix(a, "--git-dir="))
		case a == "--git-dir":
			if i+1 < len(args) {
				gitDirOverride = resolvePath(args[i+1])
				i++
			}
		case strings.HasPrefix(a, "--work-tree="):
			workTreeOverride = resolvePath(strings.TrimPrefix(a, "--work-tree="))
		case a == "--work-tree":
			if i+1 < len(args) {
				workTreeOverride = resolvePath(args[i+1])
				i++
			}
		case a == "--namespace" || a == "--exec-path":
			if i+1 < len(args) {
				i++
			}
		}
	}

	var subArgs []string
	if subIdx >= 0 && subIdx+1 < len(args) {
		subArgs = args[subIdx+1:]
	}

	// Global block: --no-verify (hook-bearing subcommands) and -n / -anm on commit.
	if reason := detectNoVerify(subcmd, subArgs); reason != "" {
		return reason
	}

	// Collect workspace-scoped Git hook config (core.hooksPath and hook.*) override signals.
	var hooksPathReasons []string
	hooksPathReasons = append(hooksPathReasons, preHooksPaths...)
	hooksPathReasons = append(hooksPathReasons, detectGitConfigEnvOverrides(env)...)
	if subcmd == "config" {
		if cfgReason, cfgFile := detectGitConfigMutation(subArgs); cfgReason != "" {
			hooksPathReasons = append(hooksPathReasons, cfgReason)
			if cfgFile != "" {
				configFileOverride = resolvePath(cfgFile)
			}
		}
	}

	if len(hooksPathReasons) == 0 {
		return ""
	}

	if isWorkspaceTargeted(ctx, effDir, gitDirOverride, workTreeOverride, configFileOverride, state.inWorkspace) {
		return "cannot override or mutate Git hook config in a managed workspace (" + hooksPathReasons[0] + ")"
	}
	return ""
}

func isWorkspaceTargeted(ctx context.Context, effDir, gitDirOverride, workTreeOverride, configFileOverride string, inWorkspace func(ctx context.Context, dir string) bool) bool {
	if inWorkspace == nil {
		return false
	}
	check := func(d string) bool {
		return d != "" && inWorkspace(ctx, d)
	}
	if check(effDir) || check(workTreeOverride) {
		return true
	}
	if gitDirOverride != "" {
		if check(gitDirOverride) || check(filepath.Dir(gitDirOverride)) {
			return true
		}
	}
	if configFileOverride != "" {
		parent := filepath.Dir(configFileOverride)
		grandparent := filepath.Dir(parent)
		if check(configFileOverride) || check(parent) || check(grandparent) {
			return true
		}
	}
	return false
}

var noVerifySubcommands = map[string]bool{
	"commit":      true,
	"push":        true,
	"merge":       true,
	"am":          true,
	"rebase":      true,
	"cherry-pick": true,
	"revert":      true,
}

func detectNoVerify(subcmd string, subArgs []string) string {
	shortReqArg := shortFlagsTakingRequiredArg(subcmd)
	shortOptArg := shortFlagsTakingOptionalArg(subcmd)
	longWithArg := longFlagsTakingArg(subcmd)

	for i := 0; i < len(subArgs); i++ {
		a := subArgs[i]
		if a == "--" {
			break
		}
		if a == "--no-verify" && noVerifySubcommands[subcmd] {
			return "--no-verify is disallowed on git hooks"
		}
		if !strings.HasPrefix(a, "-") || strings.HasPrefix(a, "--") {
			if strings.HasPrefix(a, "--") && !strings.Contains(a, "=") && longWithArg[a] && i+1 < len(subArgs) {
				i++
			}
			continue
		}
		if subcmd == "commit" && len(a) > 1 {
			flags := a[1:]
			for j := 0; j < len(flags); j++ {
				ch := flags[j]
				if ch == 'n' {
					return "-n (--no-verify) is disallowed on git commit"
				}
				if shortReqArg[ch] {
					if j == len(flags)-1 && i+1 < len(subArgs) {
						i++
					}
					break
				}
				if shortOptArg[ch] {
					break
				}
			}
		}
	}
	return ""
}

func shortFlagsTakingRequiredArg(subcmd string) map[byte]bool {
	switch subcmd {
	case "commit":
		return map[byte]bool{'m': true, 'F': true, 'c': true, 'C': true, 't': true}
	case "am":
		return map[byte]bool{'C': true, 'p': true}
	default:
		return nil
	}
}

func shortFlagsTakingOptionalArg(subcmd string) map[byte]bool {
	switch subcmd {
	case "commit":
		return map[byte]bool{'u': true, 'S': true}
	case "am":
		return map[byte]bool{'S': true}
	default:
		return nil
	}
}

func longFlagsTakingArg(subcmd string) map[string]bool {
	if subcmd != "commit" && subcmd != "am" {
		return nil
	}
	return map[string]bool{
		"--message":            true,
		"--file":               true,
		"--reedit-message":     true,
		"--reuse-message":      true,
		"--template":           true,
		"--author":             true,
		"--date":               true,
		"--cleanup":            true,
		"--fixup":              true,
		"--squash":             true,
		"--pathspec-from-file": true,
	}
}

func isProtectedGitHookConfig(spec string) bool {
	key, _, _ := strings.Cut(spec, "=")
	lower := strings.ToLower(strings.TrimSpace(key))
	return lower == "core.hookspath" || strings.HasPrefix(lower, "hook.")
}

func isProtectedGitHookSection(spec string) bool {
	lower := strings.ToLower(strings.TrimSpace(spec))
	return lower == "core" || lower == "core.hookspath" || lower == "hook" || strings.HasPrefix(lower, "hook.")
}

func isASCIISpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\v' || ch == '\f'
}

func gitConfigParamsHasProtectedHookKey(params string) bool {
	i := 0
	n := len(params)
	for i < n {
		for i < n && isASCIISpace(params[i]) {
			i++
		}
		if i >= n {
			break
		}
		var buf strings.Builder
		for i < n {
			ch := params[i]
			if isASCIISpace(ch) {
				break
			}
			if ch == '\'' {
				i++
				for i < n && params[i] != '\'' {
					buf.WriteByte(params[i])
					i++
				}
				if i < n {
					i++
				}
				continue
			}
			if ch == '"' {
				i++
				for i < n && params[i] != '"' {
					if params[i] == '\\' && i+1 < n {
						i++
					}
					buf.WriteByte(params[i])
					i++
				}
				if i < n {
					i++
				}
				continue
			}
			if ch == '\\' && i+1 < n {
				i++
			}
			buf.WriteByte(params[i])
			i++
		}
		if isProtectedGitHookConfig(buf.String()) {
			return true
		}
	}
	return false
}

func detectGitConfigEnvOverrides(env map[string]string) []string {
	var reasons []string
	if params := env["GIT_CONFIG_PARAMETERS"]; params != "" {
		if gitConfigParamsHasProtectedHookKey(params) {
			reasons = append(reasons, "GIT_CONFIG_PARAMETERS")
		}
	}

	countDisabled := strings.TrimSpace(env["GIT_CONFIG_COUNT"]) == "0"
	for k, v := range env {
		if strings.HasPrefix(k, "GIT_CONFIG_KEY_") && isProtectedGitHookConfig(v) {
			suffix := strings.TrimPrefix(k, "GIT_CONFIG_KEY_")
			if idx, err := strconv.Atoi(suffix); err == nil && idx >= 0 && !countDisabled {
				reasons = append(reasons, k)
			}
		}
	}
	return reasons
}

func detectGitConfigMutation(args []string) (string, string) {
	if len(args) == 0 {
		return "", ""
	}

	var positionals []string
	var fileOverride string
	readOnlyFlag := false
	writeFlag := false
	removeSection := false
	renameSection := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			switch {
			case a == "--get" || a == "--get-all" || a == "--get-regexp" || a == "--get-urlmatch" || a == "--list" || a == "-l":
				readOnlyFlag = true
			case a == "--unset" || a == "--unset-all" || a == "--add" || a == "--replace-all":
				writeFlag = true
			case a == "--remove-section":
				writeFlag = true
				removeSection = true
			case a == "--rename-section":
				writeFlag = true
				renameSection = true
			case a == "-f" || a == "--file":
				if i+1 < len(args) {
					fileOverride = args[i+1]
					i++
				}
			case strings.HasPrefix(a, "--file="):
				fileOverride = strings.TrimPrefix(a, "--file=")
			case strings.HasPrefix(a, "-f") && len(a) > 2:
				fileOverride = a[2:]
			case a == "--blob" || a == "--type" || a == "--value" || a == "--comment" || a == "--default" || a == "--url":
				if i+1 < len(args) {
					i++
				}
			}
			continue
		}
		positionals = append(positionals, a)
	}

	if readOnlyFlag || len(positionals) == 0 {
		return "", ""
	}
	switch positionals[0] {
	case "get", "list":
		return "", ""
	case "set", "unset":
		writeFlag = true
		positionals = positionals[1:]
	case "remove-section":
		writeFlag = true
		removeSection = true
		positionals = positionals[1:]
	case "rename-section":
		writeFlag = true
		renameSection = true
		positionals = positionals[1:]
	case "edit":
		positionals = positionals[1:]
	}
	if len(positionals) == 0 {
		return "", ""
	}
	if removeSection {
		if isProtectedGitHookSection(positionals[0]) {
			return "git config " + positionals[0], fileOverride
		}
		return "", ""
	}
	if renameSection {
		if isProtectedGitHookSection(positionals[0]) {
			return "git config " + positionals[0], fileOverride
		}
		if len(positionals) >= 2 && isProtectedGitHookSection(positionals[1]) {
			return "git config " + positionals[1], fileOverride
		}
		return "", ""
	}
	if !isProtectedGitHookConfig(positionals[0]) {
		return "", ""
	}
	if writeFlag || len(positionals) >= 2 {
		return "git config " + positionals[0], fileOverride
	}
	return "", ""
}

// tokenizeShell splits a POSIX shell script into words, separators, and inline
// command substitutions (`...` and $(...)) found outside single quotes.
func tokenizeShell(script string) []shellToken {
	var (
		tokens            []shellToken
		buf               strings.Builder
		hasTok            bool
		tokQuoted         bool
		tokRedir          bool
		tokRedirHasTarget bool
	)

	flush := func() {
		if hasTok {
			tokens = append(tokens, shellToken{
				text:           buf.String(),
				quoted:         tokQuoted,
				isRedir:        tokRedir,
				redirHasTarget: tokRedirHasTarget,
			})
			buf.Reset()
			hasTok = false
			tokQuoted = false
			tokRedir = false
			tokRedirHasTarget = false
		}
	}

	i := 0
	for i < len(script) {
		ch := script[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r':
			flush()
			i++
		case ch == '#' && !hasTok:
			for i < len(script) && script[i] != '\n' {
				i++
			}
		case ch == '\\':
			if i+1 < len(script) {
				if script[i+1] == '\n' {
					i += 2
					continue
				}
				buf.WriteByte(script[i+1])
				hasTok = true
				tokQuoted = true
				if tokRedir {
					tokRedirHasTarget = true
				}
				i += 2
			} else {
				i++
			}
		case ch == '\'':
			hasTok = true
			tokQuoted = true
			if tokRedir {
				tokRedirHasTarget = true
			}
			i++
			for i < len(script) && script[i] != '\'' {
				buf.WriteByte(script[i])
				i++
			}
			if i < len(script) {
				i++
			}
		case ch == '"':
			hasTok = true
			tokQuoted = true
			if tokRedir {
				tokRedirHasTarget = true
			}
			i++
			for i < len(script) && script[i] != '"' {
				switch script[i] {
				case '\\':
					if i+1 < len(script) {
						next := script[i+1]
						if next == '\n' {
							i += 2
							continue
						}
						if next == '"' || next == '\\' || next == '$' || next == '`' {
							buf.WriteByte(next)
							i += 2
							continue
						}
					}
					buf.WriteByte(script[i])
					i++
				case '$':
					if i+1 < len(script) && script[i+1] == '(' {
						inner, endIdx := scanDollarParen(script, i+2)
						tokens = append(tokens, shellToken{text: inner, isSub: true})
						i = endIdx
						continue
					}
					buf.WriteByte('$')
					i++
				case '`':
					inner, endIdx := scanBacktick(script, i+1)
					tokens = append(tokens, shellToken{text: inner, isSub: true})
					i = endIdx
				default:
					buf.WriteByte(script[i])
					i++
				}
			}
			if i < len(script) {
				i++
			}
		case ch == '$':
			if i+1 < len(script) && script[i+1] == '(' {
				hasTok = true
				if tokRedir {
					tokRedirHasTarget = true
				}
				inner, endIdx := scanDollarParen(script, i+2)
				tokens = append(tokens, shellToken{text: inner, isSub: true})
				i = endIdx
				continue
			}
			if i+1 < len(script) && script[i+1] == '\'' {
				// ANSI-C quoting $'...'
				hasTok = true
				tokQuoted = true
				if tokRedir {
					tokRedirHasTarget = true
				}
				i += 2
				for i < len(script) && script[i] != '\'' {
					if script[i] == '\\' && i+1 < len(script) {
						buf.WriteByte(script[i+1])
						i += 2
						continue
					}
					buf.WriteByte(script[i])
					i++
				}
				if i < len(script) {
					i++
				}
				continue
			}
			hasTok = true
			if tokRedir {
				tokRedirHasTarget = true
			}
			buf.WriteByte('$')
			i++
		case ch == '`':
			hasTok = true
			if tokRedir {
				tokRedirHasTarget = true
			}
			inner, endIdx := scanBacktick(script, i+1)
			tokens = append(tokens, shellToken{text: inner, isSub: true})
			i = endIdx
		case ch == '&':
			if hasTok && !tokQuoted && !tokRedirHasTarget {
				s := buf.String()
				if len(s) > 0 && (s[len(s)-1] == '>' || s[len(s)-1] == '<') {
					tokRedir = true
					buf.WriteByte('&')
					i++
					continue
				}
			}
			if i+1 < len(script) && script[i+1] == '>' {
				flush()
				hasTok = true
				tokRedir = true
				buf.WriteString("&>")
				i += 2
				continue
			}
			flush()
			if i+1 < len(script) && script[i+1] == '&' {
				tokens = append(tokens, shellToken{text: "&&", isSep: true})
				i += 2
			} else {
				tokens = append(tokens, shellToken{text: "&", isSep: true})
				i++
			}
		case ch == '>' || ch == '<':
			if hasTok && (tokQuoted || tokRedirHasTarget || !canExtendRedirPrefix(buf.String())) {
				flush()
			}
			hasTok = true
			tokRedir = true
			buf.WriteByte(ch)
			i++
		case ch == '|':
			if hasTok && !tokQuoted && !tokRedirHasTarget {
				s := buf.String()
				if len(s) > 0 && s[len(s)-1] == '>' {
					tokRedir = true
					buf.WriteByte('|')
					i++
					continue
				}
			}
			flush()
			if i+1 < len(script) && script[i+1] == '|' {
				tokens = append(tokens, shellToken{text: "||", isSep: true})
				i += 2
			} else {
				tokens = append(tokens, shellToken{text: "|", isSep: true})
				i++
			}
		case ch == '\n' || ch == ';' || ch == '(' || ch == ')':
			flush()
			tokens = append(tokens, shellToken{text: script[i : i+1], isSep: true})
			i++
		default:
			hasTok = true
			isHeredocDash := ch == '-' && !tokQuoted && !tokRedirHasTarget && trimLeadingASCIIFd(buf.String()) == "<<"
			if tokRedir && !isHeredocDash {
				tokRedirHasTarget = true
			}
			buf.WriteByte(ch)
			i++
		}
	}
	flush()
	return tokens
}

func scanDollarParen(s string, start int) (string, int) {
	depth := 1
	i := start
	for i < len(s) && depth > 0 {
		switch s[i] {
		case '\\':
			if i+1 < len(s) {
				i += 2
			} else {
				i++
			}
		case '\'':
			i++
			for i < len(s) && s[i] != '\'' {
				i++
			}
			if i < len(s) {
				i++
			}
		case '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' {
					if i+1 < len(s) {
						i += 2
					} else {
						i++
					}
					continue
				}
				if s[i] == '$' && i+1 < len(s) && s[i+1] == '(' {
					_, endIdx := scanDollarParen(s, i+2)
					i = endIdx
					continue
				}
				if s[i] == '`' {
					_, endIdx := scanBacktick(s, i+1)
					i = endIdx
					continue
				}
				i++
			}
			if i < len(s) {
				i++
			}
		case '(':
			depth++
			i++
		case ')':
			depth--
			if depth == 0 {
				return s[start:i], i + 1
			}
			i++
		default:
			i++
		}
	}
	return s[start:], len(s)
}

func scanBacktick(s string, start int) (string, int) {
	var b strings.Builder
	i := start
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next == '`' || next == '\\' || next == '$' {
				b.WriteByte(next)
				i += 2
				continue
			}
		}
		if s[i] == '`' {
			return b.String(), i + 1
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String(), len(s)
}

func splitEnvAssign(word string) (string, string, bool) {
	eq := strings.IndexByte(word, '=')
	if eq <= 0 {
		return "", "", false
	}
	name := word[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return "", "", false
		}
		if !isLetter && !isDigit {
			return "", "", false
		}
	}
	return name, word[eq+1:], true
}

func parseCDTarget(args []string) string {
	for _, a := range args {
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	return ""
}

func canExtendRedirPrefix(s string) bool {
	if s == "" {
		return false
	}
	switch trimLeadingASCIIFd(s) {
	case "", ">", "<", "<<", "&", "&>":
		return true
	default:
		return false
	}
}

func stripShellRedirections(tokens []shellToken) []shellToken {
	out := make([]shellToken, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.isRedir {
			if !tok.redirHasTarget && isPureRedirOp(tok.text) && i+1 < len(tokens) {
				i++
			}
			continue
		}
		if !tok.quoted {
			if isPureRedirOp(tok.text) {
				if i+1 < len(tokens) {
					i++
				}
				continue
			}
			if isSelfContainedRedir(tok.text) {
				continue
			}
		}
		out = append(out, tok)
	}
	return out
}

func isPureRedirOp(s string) bool {
	s = trimLeadingASCIIFd(s)
	switch s {
	case ">", ">>", "<", "<<", "<<-", "<<<", "<>", ">|", "&>", "&>>", ">&", "<&":
		return true
	default:
		return false
	}
}

func isSelfContainedRedir(s string) bool {
	if s == "" {
		return false
	}
	rest := trimLeadingASCIIFd(s)
	for _, op := range []string{"&>>", "&>", "<<<", "<<-", "<<", ">>", "<>", ">|", ">&", "<&", ">", "<"} {
		if after, ok := strings.CutPrefix(rest, op); ok && after != "" {
			return true
		}
	}
	return false
}

func trimLeadingASCIIFd(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[i:]
}

func expandAndJoinDir(base, raw, homeDir, agentHome string, env map[string]string) string {
	home := homeDir
	if v := env["HOME"]; v != "" {
		home = v
	}
	agHome := agentHome
	if v := env["AGENT_HOME"]; v != "" {
		agHome = v
	}
	expanded := raw
	switch {
	case raw == "~" && home != "":
		expanded = home
	case strings.HasPrefix(raw, "~/") && home != "":
		expanded = filepath.Join(home, strings.TrimPrefix(raw, "~/"))
	case (raw == "$HOME" || raw == "${HOME}") && home != "":
		expanded = home
	case strings.HasPrefix(raw, "$HOME/") && home != "":
		expanded = filepath.Join(home, strings.TrimPrefix(raw, "$HOME/"))
	case strings.HasPrefix(raw, "${HOME}/") && home != "":
		expanded = filepath.Join(home, strings.TrimPrefix(raw, "${HOME}/"))
	case (raw == "$AGENT_HOME" || raw == "${AGENT_HOME}") && agHome != "":
		expanded = agHome
	case strings.HasPrefix(raw, "$AGENT_HOME/") && agHome != "":
		expanded = filepath.Join(agHome, strings.TrimPrefix(raw, "$AGENT_HOME/"))
	case strings.HasPrefix(raw, "${AGENT_HOME}/") && agHome != "":
		expanded = filepath.Join(agHome, strings.TrimPrefix(raw, "${AGENT_HOME}/"))
	}
	if base != "" && base != raw {
		base = expandAndJoinDir("", base, homeDir, agentHome, env)
	}
	return joinDir(base, expanded)
}

func joinDir(base, rel string) string {
	if rel == "" {
		return base
	}
	if filepath.IsAbs(rel) || base == "" {
		return filepath.Clean(rel)
	}
	return filepath.Clean(filepath.Join(base, rel))
}

func cloneMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
