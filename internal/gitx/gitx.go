// Package gitx wraps Git CLI operations needed for repository inspection,
// tracked-file checks, bare source caches, and batched blob reads.
package gitx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

// CommandError describes a failed Git CLI invocation.
type CommandError struct {
	Args     []string
	ExitCode int
	Stderr   string
	Err      error
}

func (e *CommandError) Error() string {
	msg := fmt.Sprintf("git %s failed (exit %d)", strings.Join(e.Args, " "), e.ExitCode)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *CommandError) Unwrap() error {
	return e.Err
}

// Info holds canonical paths for a Git working tree repository.
type Info struct {
	TopLevel    string
	CommonDir   string
	ExcludePath string
}

// TreeEntry describes one blob or symlink entry in a Git tree.
type TreeEntry struct {
	Mode string
	Type string
	SHA  string
	Path string
}

type (
	cleanRepoEnvKey struct{}
	localOnlyKey    struct{}
)

// WithCleanRepoEnv returns a context under which gitx commands strip Git's
// repository-local environment variables (such as GIT_DIR, GIT_WORK_TREE, and
// GIT_INDEX_FILE) so cross-repo inspections inside hooks remain isolated.
func WithCleanRepoEnv(ctx context.Context) context.Context {
	return context.WithValue(ctx, cleanRepoEnvKey{}, true)
}

// WithLocalOnly returns a context under which gitx commands do not fetch missing
// objects from a promisor remote, and return soon after the context ends even if
// a child process still holds their output open.
func WithLocalOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, localOnlyKey{}, true)
}

var gitLocalEnvVars = map[string]bool{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_COMMON_DIR":                   true,
	"GIT_CONFIG":                       true,
	"GIT_CONFIG_COUNT":                 true,
	"GIT_CONFIG_PARAMETERS":            true,
	"GIT_DIR":                          true,
	"GIT_GRAFT_FILE":                   true,
	"GIT_IMPLICIT_WORK_TREE":           true,
	"GIT_INDEX_FILE":                   true,
	"GIT_NO_REPLACE_OBJECTS":           true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_PREFIX":                       true,
	"GIT_REPLACE_REF_BASE":             true,
	"GIT_SHALLOW_FILE":                 true,
	"GIT_SUPER_PREFIX":                 true,
	"GIT_WORK_TREE":                    true,
}

func stripGitLocalEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if gitLocalEnvVars[key] || strings.HasPrefix(key, "GIT_CONFIG_KEY_") || strings.HasPrefix(key, "GIT_CONFIG_VALUE_") {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	fullArgs := make([]string, 0, len(args)+2)
	if dir != "" {
		fullArgs = append(fullArgs, "-C", dir)
	}
	fullArgs = append(fullArgs, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	env := os.Environ()
	if clean, _ := ctx.Value(cleanRepoEnvKey{}).(bool); clean {
		env = stripGitLocalEnv(env)
	}
	cmd.Env = append(env, "GIT_TERMINAL_PROMPT=0")
	if local, _ := ctx.Value(localOnlyKey{}).(bool); local {
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
		cmd.WaitDelay = 200 * time.Millisecond
	}
	return cmd
}

// RunBytes executes git and returns raw stdout bytes.
func RunBytes(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := gitCommand(ctx, dir, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		code := -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		}
		return nil, &CommandError{
			Args:     args,
			ExitCode: code,
			Stderr:   strings.TrimSpace(stderr.String()),
			Err:      err,
		}
	}
	return stdout.Bytes(), nil
}

// Run executes git and returns trimmed stdout text.
func Run(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := RunBytes(ctx, dir, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// RepoInfo resolves canonical TopLevel, CommonDir, and info/exclude paths for
// dir. It returns ok=false when dir is missing or outside a Git working tree.
func RepoInfo(ctx context.Context, dir string) (Info, bool, error) {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return Info{}, false, nil
	}
	if err != nil {
		return Info{}, false, fmt.Errorf("stat %s: %w", dir, err)
	}

	rawTop, err := Run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode > 0 {
			return Info{}, false, nil
		}
		return Info{}, false, err
	}
	rawCommon, err := Run(ctx, dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return Info{}, false, err
	}
	rawExclude, err := Run(ctx, dir, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return Info{}, false, err
	}

	canonTop, err := fsx.CanonicalizePath(rawTop)
	if err != nil {
		return Info{}, false, err
	}
	commonJoined := rawCommon
	if !filepath.IsAbs(commonJoined) {
		commonJoined = filepath.Join(dir, commonJoined)
	}
	canonCommon, err := fsx.CanonicalizePath(commonJoined)
	if err != nil {
		return Info{}, false, err
	}
	excludeJoined := rawExclude
	if !filepath.IsAbs(excludeJoined) {
		excludeJoined = filepath.Join(dir, excludeJoined)
	}
	canonExclude, err := fsx.CanonicalizePath(excludeJoined)
	if err != nil {
		return Info{}, false, err
	}

	return Info{
		TopLevel:    canonTop,
		CommonDir:   canonCommon,
		ExcludePath: canonExclude,
	}, true, nil
}

// TrackedSet checks which paths in absPaths are tracked (staged or committed)
// in Git under toplevel, returning a map keyed by lexical index paths rooted at
// canonical toplevel.
func TrackedSet(ctx context.Context, toplevel string, absPaths []string) (map[string]bool, error) {
	tracked := make(map[string]bool)
	if len(absPaths) == 0 {
		return tracked, nil
	}

	canonTop, err := fsx.CanonicalizePath(toplevel)
	if err != nil {
		return nil, err
	}
	cleanTop := filepath.Clean(toplevel)

	var relArgs []string
	for _, abs := range absPaths {
		if abs == "" {
			return nil, errors.New("path must not be empty")
		}
		if !filepath.IsAbs(abs) {
			return nil, fmt.Errorf("path %q must be absolute", abs)
		}
		rel, ok := relToCanonicalRoot(filepath.Clean(abs), cleanTop, canonTop)
		if !ok {
			continue
		}
		relArgs = append(relArgs, filepath.ToSlash(rel))
	}
	if len(relArgs) == 0 {
		return tracked, nil
	}

	args := append([]string{"--literal-pathspecs", "ls-files", "-z", "--"}, relArgs...)
	out, err := RunBytes(ctx, canonTop, args...)
	if err != nil {
		return nil, err
	}

	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		tracked[filepath.Join(canonTop, filepath.FromSlash(string(entry)))] = true
	}
	return tracked, nil
}

func relToCanonicalRoot(cleanAbs, cleanTop, canonTop string) (string, bool) {
	for _, base := range []string{canonTop, cleanTop} {
		if rel, err := filepath.Rel(base, cleanAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel, true
		}
	}
	cur := cleanAbs
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil && resolved == canonTop {
			if len(tail) == 0 {
				return ".", true
			}
			slices.Reverse(tail)
			return filepath.Join(tail...), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// LocalHooksPath reads core.hooksPath configured locally on repoDir.
func LocalHooksPath(ctx context.Context, repoDir string) (string, bool, error) {
	val, err := Run(ctx, repoDir, "config", "--local", "--get", "core.hooksPath")
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return "", false, nil
		}
		return "", false, err
	}
	return val, true, nil
}

// SetHooksPath writes local core.hooksPath on repoDir.
func SetHooksPath(ctx context.Context, repoDir, hooksDir string) error {
	_, err := Run(ctx, repoDir, "config", "--local", "core.hooksPath", hooksDir)
	return err
}

// UnsetLocalHooksPath removes local core.hooksPath from repoDir if set.
func UnsetLocalHooksPath(ctx context.Context, repoDir string) error {
	_, err := Run(ctx, repoDir, "config", "--local", "--unset-all", "core.hooksPath")
	var cmdErr *CommandError
	if errors.As(err, &cmdErr) && cmdErr.ExitCode == 5 {
		return nil
	}
	return err
}

var gitVersionPattern = regexp.MustCompile(`\b(\d+)\.(\d+)`)

// ParseGitVersion extracts the major and minor version numbers from `git --version` output.
func ParseGitVersion(raw string) (major, minor int, ok bool) {
	matches := gitVersionPattern.FindStringSubmatch(raw)
	if len(matches) != 3 {
		return 0, 0, false
	}
	maj, err1 := strconv.Atoi(matches[1])
	minVal, err2 := strconv.Atoi(matches[2])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return maj, minVal, true
}

// GitVersion returns the installed Git CLI major and minor version numbers.
func GitVersion(ctx context.Context) (major, minor int, err error) {
	out, err := Run(ctx, "", "--version")
	if err != nil {
		return 0, 0, err
	}
	major, minor, ok := ParseGitVersion(out)
	if !ok {
		return 0, 0, fmt.Errorf("parse git version %q", out)
	}
	return major, minor, nil
}

// SupportsConfigHooks reports whether Git (major.minor) supports hook.<name>.{event,command} (Git >= 2.54).
func SupportsConfigHooks(major, minor int) bool {
	return major > 2 || (major == 2 && minor >= 54)
}

// ConfigHook captures local hook.<name>.event and hook.<name>.command entries.
type ConfigHook struct {
	Events   []string
	Commands []string
	Exists   bool
}

// ConfigHookState describes whether a named config hook is enabled, disabled, or missing in `git hook list`.
type ConfigHookState string

const (
	ConfigHookMissing  ConfigHookState = "missing"
	ConfigHookEnabled  ConfigHookState = "enabled"
	ConfigHookDisabled ConfigHookState = "disabled"
)

func localConfigAll(ctx context.Context, repoDir, key string) ([]string, error) {
	out, err := RunBytes(ctx, repoDir, "config", "--local", "-z", "--get-all", key)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return nil, nil
		}
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	trimmed := bytes.TrimSuffix(out, []byte{0})
	parts := bytes.Split(trimmed, []byte{0})
	vals := make([]string, len(parts))
	for i, part := range parts {
		vals[i] = string(part)
	}
	return vals, nil
}

// LocalConfigHook reads local hook.<name>.event and hook.<name>.command values from repoDir.
func LocalConfigHook(ctx context.Context, repoDir, name string) (ConfigHook, error) {
	events, err := localConfigAll(ctx, repoDir, "hook."+name+".event")
	if err != nil {
		return ConfigHook{}, err
	}
	commands, err := localConfigAll(ctx, repoDir, "hook."+name+".command")
	if err != nil {
		return ConfigHook{}, err
	}
	return ConfigHook{
		Events:   events,
		Commands: commands,
		Exists:   len(events) > 0 || len(commands) > 0,
	}, nil
}

// SetConfigHook writes hook.<name>.event and hook.<name>.command in repoDir's local Git config.
func SetConfigHook(ctx context.Context, repoDir, name, event, command string) error {
	if _, err := Run(ctx, repoDir, "config", "--local", "--replace-all", "hook."+name+".event", event); err != nil {
		return err
	}
	_, err := Run(ctx, repoDir, "config", "--local", "--replace-all", "hook."+name+".command", command)
	return err
}

// RemoveConfigHook deletes the local hook.<name> section from repoDir if present.
func RemoveConfigHook(ctx context.Context, repoDir, name string) error {
	_, err := Run(ctx, repoDir, "config", "--local", "--remove-section", "hook."+name)
	var cmdErr *CommandError
	if errors.As(err, &cmdErr) && cmdErr.ExitCode == 128 && strings.Contains(strings.ToLower(cmdErr.Stderr), "no such section") {
		return nil
	}
	return err
}

// ConfigHookStatus inspects `git hook list -z <event>` in repoDir to report whether name is enabled, disabled, or missing.
func ConfigHookStatus(ctx context.Context, repoDir, event, name string) (ConfigHookState, error) {
	out, err := RunBytes(ctx, repoDir, "hook", "list", "-z", event)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return ConfigHookMissing, nil
		}
		return ConfigHookMissing, err
	}
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		s := string(entry)
		if s == "disabled\t"+name {
			return ConfigHookDisabled, nil
		}
		if s == name {
			return ConfigHookEnabled, nil
		}
	}
	return ConfigHookMissing, nil
}

// Init initializes a Git repository in dir.
func Init(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create repo dir %s: %w", dir, err)
	}
	_, err := Run(ctx, "", "init", dir)
	return err
}

// Clone clones remoteURL into destDir.
func Clone(ctx context.Context, remoteURL, destDir string) error {
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return fmt.Errorf("create parent dir %s: %w", filepath.Dir(destDir), err)
	}
	_, err := Run(ctx, "", "clone", remoteURL, destDir)
	return err
}

// AddRemote configures remote name with remoteURL on repoDir.
func AddRemote(ctx context.Context, repoDir, name, remoteURL string) error {
	_, err := Run(ctx, repoDir, "remote", "add", name, remoteURL)
	return err
}

// EnsureBareCache clones or updates a bare Git cache at cacheDir for remoteURL
// and resolves ref (branch, tag, or commit SHA) to a full commit SHA.
func EnsureBareCache(ctx context.Context, remoteURL, cacheDir, ref string) (string, error) {
	if remoteURL == "" || cacheDir == "" || ref == "" {
		return "", errors.New("remoteURL, cacheDir, and ref are required")
	}

	headFile := filepath.Join(cacheDir, "HEAD")
	if _, err := os.Stat(headFile); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(cacheDir), 0o755); err != nil {
			return "", fmt.Errorf("create cache parent %s: %w", filepath.Dir(cacheDir), err)
		}
		if _, err := Run(ctx, "", "clone", "--bare", remoteURL, cacheDir); err != nil {
			return "", fmt.Errorf("clone bare cache from %s: %w", remoteURL, err)
		}
	} else if err != nil {
		return "", fmt.Errorf("stat cache %s: %w", headFile, err)
	} else {
		curRemote, err := Run(ctx, cacheDir, "remote", "get-url", "origin")
		if err != nil {
			if _, addErr := Run(ctx, cacheDir, "remote", "add", "origin", remoteURL); addErr != nil {
				return "", fmt.Errorf("set cache origin: %w", addErr)
			}
		} else if curRemote != remoteURL {
			if _, setErr := Run(ctx, cacheDir, "remote", "set-url", "origin", remoteURL); setErr != nil {
				return "", fmt.Errorf("update cache origin: %w", setErr)
			}
		}
		if _, err := Run(ctx, cacheDir, "fetch", "--prune", "origin", "+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*"); err != nil {
			return "", fmt.Errorf("fetch updates in cache: %w", err)
		}
	}

	for _, candidate := range []string{
		"refs/heads/" + ref + "^{commit}",
		"refs/tags/" + ref + "^{commit}",
		ref + "^{commit}",
	} {
		if sha, err := Run(ctx, cacheDir, "rev-parse", "--verify", "--quiet", candidate); err == nil && sha != "" {
			return sha, nil
		}
	}

	if _, err := Run(ctx, cacheDir, "fetch", "origin", ref); err != nil {
		return "", fmt.Errorf("resolve ref %q in %s: %w", ref, remoteURL, err)
	}
	sha, err := Run(ctx, cacheDir, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("verify fetched ref %q: %w", ref, err)
	}
	return sha, nil
}

// ListTree recursively lists entries under paths at commitSHA inside repoDir.
func ListTree(ctx context.Context, repoDir, commitSHA string, paths ...string) ([]TreeEntry, error) {
	args := []string{"ls-tree", "-r", "-z", commitSHA}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	out, err := RunBytes(ctx, repoDir, args...)
	if err != nil {
		return nil, err
	}

	var entries []TreeEntry
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, pathPart, ok := bytes.Cut(rec, []byte{'\t'})
		if !ok {
			return nil, fmt.Errorf("malformed ls-tree record %q", string(rec))
		}
		fields := strings.Fields(string(meta))
		if len(fields) != 3 {
			return nil, fmt.Errorf("malformed ls-tree metadata %q", string(meta))
		}
		entries = append(entries, TreeEntry{
			Mode: fields[0],
			Type: fields[1],
			SHA:  fields[2],
			Path: string(pathPart),
		})
	}
	return entries, nil
}

// ReadBlobs reads the requested object SHAs from repoDir via one batched
// `git cat-file --batch` stream.
func ReadBlobs(ctx context.Context, repoDir string, shas []string) (map[string][]byte, error) {
	out := make(map[string][]byte, len(shas))
	err := runCatFileBatch(ctx, repoDir, "--batch", shas, func(reader *bufio.Reader, expected string) error {
		headerLine, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read cat-file header for %s: %w", expected, err)
		}
		header := strings.TrimSuffix(strings.TrimSuffix(headerLine, "\n"), "\r")
		parts := strings.Fields(header)
		if len(parts) < 2 {
			return fmt.Errorf("malformed cat-file header %q", header)
		}
		if parts[1] == "missing" {
			return fmt.Errorf("missing git object %s", expected)
		}
		if len(parts) != 3 {
			return fmt.Errorf("malformed cat-file header %q", header)
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 {
			return fmt.Errorf("invalid blob size in header %q", header)
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(reader, buf); err != nil {
			return fmt.Errorf("read blob payload for %s: %w", parts[0], err)
		}
		nl, err := reader.ReadByte()
		if err != nil || nl != '\n' {
			return fmt.Errorf("read trailing newline after %s: %v", parts[0], err)
		}
		out[parts[0]] = buf
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReadBlobSizes reads object sizes in bytes for shas from repoDir via one batched
// `git cat-file --batch-check` stream.
func ReadBlobSizes(ctx context.Context, repoDir string, shas []string) (map[string]int64, error) {
	out := make(map[string]int64, len(shas))
	err := runCatFileBatch(
		ctx,
		repoDir,
		"--batch-check=%(objectname) %(objecttype) %(objectsize)",
		shas,
		func(reader *bufio.Reader, expected string) error {
			headerLine, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("read cat-file size header for %s: %w", expected, err)
			}
			header := strings.TrimSuffix(strings.TrimSuffix(headerLine, "\n"), "\r")
			parts := strings.Fields(header)
			if len(parts) < 2 {
				return fmt.Errorf("malformed cat-file size header %q", header)
			}
			if parts[1] == "missing" {
				return fmt.Errorf("missing git object %s", expected)
			}
			if len(parts) != 3 {
				return fmt.Errorf("malformed cat-file size header %q", header)
			}
			size, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil || size < 0 {
				return fmt.Errorf("invalid blob size in header %q", header)
			}
			out[parts[0]] = size
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func runCatFileBatch(
	ctx context.Context,
	repoDir, flag string,
	shas []string,
	readOne func(reader *bufio.Reader, expected string) error,
) error {
	unique := make([]string, 0, len(shas))
	seen := make(map[string]struct{}, len(shas))
	for _, sha := range shas {
		if sha == "" {
			continue
		}
		if _, ok := seen[sha]; ok {
			continue
		}
		seen[sha] = struct{}{}
		unique = append(unique, sha)
	}
	if len(unique) == 0 {
		return nil
	}

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := gitCommand(cmdCtx, repoDir, "cat-file", flag)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open cat-file stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open cat-file stdout: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start git cat-file %s: %w", flag, err)
	}

	writeErrCh := make(chan error, 1)
	go func() {
		var wErr error
		for _, sha := range unique {
			if _, err := io.WriteString(stdin, sha+"\n"); err != nil {
				wErr = err
				break
			}
		}
		closeErr := stdin.Close()
		if wErr == nil {
			wErr = closeErr
		}
		writeErrCh <- wErr
	}()

	reader := bufio.NewReader(stdout)
	var readErr error
	for _, expected := range unique {
		if err := readOne(reader, expected); err != nil {
			readErr = err
			break
		}
	}

	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	writeErr := <-writeErrCh
	if readErr != nil {
		return readErr
	}
	if writeErr != nil {
		return fmt.Errorf("write cat-file input: %w", writeErr)
	}
	if waitErr != nil {
		return fmt.Errorf("git cat-file %s failed: %w (%s)", flag, waitErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}
