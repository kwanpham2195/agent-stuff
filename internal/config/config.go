// Package config strictly decodes and validates config.toml and workspaces.toml.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

const (
	// CurrentVersion is the supported config.toml schema version.
	CurrentVersion = 1

	// MaxWorkspaceIDLength bounds WorkspaceID length so IDs stay safe path segments.
	MaxWorkspaceIDLength = 64

	// DefaultSourceRepo is the default upstream agent-stuff repository URL.
	DefaultSourceRepo = "https://github.com/kwanpham2195/agent-stuff"

	// DefaultPinnedRef is the default Git ref synced by setup and update.
	DefaultPinnedRef = "main"
)

var (
	// ErrInvalidConfig indicates invalid or malformed configuration input.
	ErrInvalidConfig = errors.New("invalid configuration")

	// ErrInvalidWorkspaceID indicates a workspace identifier violating naming rules.
	ErrInvalidWorkspaceID = errors.New("invalid workspace id")

	// ErrWorkspaceExists indicates an operation tried to create an existing workspace.
	ErrWorkspaceExists = errors.New("workspace already exists")

	// ErrWorkspaceNotFound indicates a requested workspace id is not registered.
	ErrWorkspaceNotFound = errors.New("workspace not found")
)

var workspaceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidHarnesses enumerates the supported global/code-root harnesses.
var ValidHarnesses = []string{"claude", "codex", "antigravity", "cursor", "pi"}

// ValidAgentHookHarnesses enumerates harnesses that support agent hooks.
var ValidAgentHookHarnesses = []string{"claude", "codex", "antigravity"}

// ValidPreToolOnFailure enumerates allowed values for hooks.pre_tool_on_failure.
var ValidPreToolOnFailure = []string{"open", "block"}

// ValidPushContextGrants enumerates allowed values for grants.push_context.
var ValidPushContextGrants = []string{"allow", "ask", "deny"}

// ValidIssueTargetGrants enumerates allowed values for grants.issue_target.
var ValidIssueTargetGrants = []string{"local", "github", "linear", "jira"}

// WorkspaceID identifies a registered workspace.
type WorkspaceID string

// ParseWorkspaceID validates raw against ^[a-z0-9][a-z0-9_-]*$ (max 64 chars).
func ParseWorkspaceID(raw string) (WorkspaceID, error) {
	if raw == "" || len(raw) > MaxWorkspaceIDLength || !workspaceIDPattern.MatchString(raw) {
		return "", fmt.Errorf("%w: %q must match ^[a-z0-9][a-z0-9_-]*$ and be at most %d chars", ErrInvalidWorkspaceID, raw, MaxWorkspaceIDLength)
	}
	return WorkspaceID(raw), nil
}

// Config holds the resolved agentctl configuration from config.toml and workspaces.toml.
type Config struct {
	AgentHome  string
	HomeDir    string
	Version    int
	Home       HomeConfig
	Harnesses  HarnessesConfig
	Check      CheckConfig
	Hooks      HooksConfig
	Workspaces map[WorkspaceID]WorkspaceConfig
}

// HomeConfig controls upstream synchronization of shared public agent files.
type HomeConfig struct {
	SourceRepo string
	PinnedRef  string
}

// HarnessesConfig selects enabled harnesses and their configuration directories.
type HarnessesConfig struct {
	Enabled []string
	Paths   HarnessPaths
}

// HarnessPaths stores expanded, canonicalized harness configuration directories.
type HarnessPaths struct {
	Claude      string
	Codex       string
	Antigravity string
	Cursor      string
	Pi          string
}

// CheckConfig stores size caps and optional formatter controls.
type CheckConfig struct {
	Format                   bool
	MaxBlobBytes             int64
	MaxWorkspaceAgentsBytes  int
	HardWorkspaceAgentsBytes int
	MaxAddedFiles            int
}

// HooksConfig controls generated Git hooks and harness JSON hook installation.
type HooksConfig struct {
	GitHooks         bool
	AgentHooks       []string
	PreToolOnFailure string
}

// ConfigPath returns the path to config.toml under agentHome.
func ConfigPath(agentHome string) string {
	return filepath.Join(agentHome, "config.toml")
}

// WorkspacesPath returns the path to workspaces.toml under agentHome.
func WorkspacesPath(agentHome string) string {
	return filepath.Join(agentHome, "workspaces.toml")
}

// LockPath returns the path to the advisory lock file under agentHome.
func LockPath(agentHome string) string {
	return filepath.Join(agentHome, ".agentctl.lock")
}

// HooksDir returns the directory holding generated agentctl Git hook shims.
func HooksDir(agentHome string) string {
	return filepath.Join(agentHome, "hooks")
}

// ResolvePaths determines canonicalized agentHome and homeDir from flagAgentHome,
// $AGENT_HOME, or ~/.agents.
func ResolvePaths(flagAgentHome string) (agentHome, homeDir string, err error) {
	rawHome, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("resolve user home directory: %w", err)
	}
	homeDir, err = fsx.CanonicalizePath(rawHome)
	if err != nil {
		return "", "", fmt.Errorf("canonicalize home directory: %w", err)
	}

	rawAgentHome := cmp.Or(flagAgentHome, os.Getenv("AGENT_HOME"))
	if rawAgentHome == "" {
		rawAgentHome = filepath.Join(homeDir, ".agents")
	}
	expanded, err := fsx.ExpandPath(rawAgentHome, homeDir, "")
	if err != nil {
		return "", "", fmt.Errorf("%w: agent home %w", ErrInvalidConfig, err)
	}
	agentHome, err = fsx.CanonicalizePath(expanded)
	if err != nil {
		return "", "", fmt.Errorf("canonicalize agent home: %w", err)
	}
	return agentHome, homeDir, nil
}

// DefaultConfig builds default settings for the supplied agentHome and homeDir.
func DefaultConfig(agentHome, homeDir string) (Config, error) {
	if agentHome == "" || homeDir == "" {
		return Config{}, fmt.Errorf("%w: agentHome and homeDir must be non-empty", ErrInvalidConfig)
	}
	canonHome, err := fsx.CanonicalizePath(homeDir)
	if err != nil {
		return Config{}, fmt.Errorf("%w: home directory: %w", ErrInvalidConfig, err)
	}
	canonAgentHome, err := fsx.CanonicalizePath(agentHome)
	if err != nil {
		return Config{}, fmt.Errorf("%w: agent home: %w", ErrInvalidConfig, err)
	}

	paths, err := resolveHarnessPaths(rawHarnessPaths{}, canonHome, canonAgentHome)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AgentHome: canonAgentHome,
		HomeDir:   canonHome,
		Version:   CurrentVersion,
		Home: HomeConfig{
			SourceRepo: DefaultSourceRepo,
			PinnedRef:  DefaultPinnedRef,
		},
		Harnesses: HarnessesConfig{
			Enabled: slices.Clone(ValidHarnesses),
			Paths:   paths,
		},
		Check: CheckConfig{
			Format:                   false,
			MaxBlobBytes:             5242880,
			MaxWorkspaceAgentsBytes:  20000,
			HardWorkspaceAgentsBytes: 24000,
			MaxAddedFiles:            2000,
		},
		Hooks: HooksConfig{
			GitHooks:         true,
			AgentHooks:       slices.Clone(ValidAgentHookHarnesses),
			PreToolOnFailure: "open",
		},
		Workspaces: make(map[WorkspaceID]WorkspaceConfig),
	}, nil
}

type rawConfigFile struct {
	Version   *int                `toml:"version"`
	Home      *rawHomeConfig      `toml:"home"`
	Harnesses *rawHarnessesConfig `toml:"harnesses"`
	Check     *rawCheckConfig     `toml:"check"`
	Hooks     *rawHooksConfig     `toml:"hooks"`
}

type rawHomeConfig struct {
	SourceRepo *string `toml:"source_repo"`
	PinnedRef  *string `toml:"pinned_ref"`
}

type rawHarnessesConfig struct {
	Enabled *[]string        `toml:"enabled"`
	Paths   *rawHarnessPaths `toml:"paths"`
}

type rawHarnessPaths struct {
	Claude      *string `toml:"claude"`
	Codex       *string `toml:"codex"`
	Antigravity *string `toml:"antigravity"`
	Cursor      *string `toml:"cursor"`
	Pi          *string `toml:"pi"`
}

type rawCheckConfig struct {
	Format                   *bool  `toml:"format"`
	MaxBlobBytes             *int64 `toml:"max_blob_bytes"`
	MaxWorkspaceAgentsBytes  *int   `toml:"max_workspace_agents_bytes"`
	HardWorkspaceAgentsBytes *int   `toml:"hard_workspace_agents_bytes"`
	MaxAddedFiles            *int   `toml:"max_added_files"`
}

type rawHooksConfig struct {
	GitHooks         *bool     `toml:"git_hooks"`
	AgentHooks       *[]string `toml:"agent_hooks"`
	PreToolOnFailure *string   `toml:"pre_tool_on_failure"`
}

// Load strictly decodes config.toml and workspaces.toml under agentHome, falling
// back to defaults when either file does not exist.
func Load(agentHome, homeDir string) (Config, error) {
	cfg, err := DefaultConfig(agentHome, homeDir)
	if err != nil {
		return Config{}, err
	}

	if err := loadMainConfig(&cfg); err != nil {
		return Config{}, err
	}
	workspaces, err := loadWorkspacesFile(cfg.AgentHome, cfg.HomeDir)
	if err != nil {
		return Config{}, err
	}
	cfg.Workspaces = workspaces
	return cfg, nil
}

func loadMainConfig(cfg *Config) error {
	path := ConfigPath(cfg.AgentHome)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	var raw rawConfigFile
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		return fmt.Errorf("%w: parse %s: %w", ErrInvalidConfig, path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return fmt.Errorf("%w: %s contains unknown keys: %v", ErrInvalidConfig, path, undecoded)
	}

	if raw.Version == nil || *raw.Version != CurrentVersion {
		got := 0
		if raw.Version != nil {
			got = *raw.Version
		}
		return fmt.Errorf("%w: %s version must be %d (got %d)", ErrInvalidConfig, path, CurrentVersion, got)
	}

	if raw.Home != nil {
		if raw.Home.SourceRepo != nil {
			if *raw.Home.SourceRepo == "" {
				return fmt.Errorf("%w: home.source_repo must not be empty", ErrInvalidConfig)
			}
			cfg.Home.SourceRepo = *raw.Home.SourceRepo
		}
		if raw.Home.PinnedRef != nil {
			if *raw.Home.PinnedRef == "" {
				return fmt.Errorf("%w: home.pinned_ref must not be empty", ErrInvalidConfig)
			}
			cfg.Home.PinnedRef = *raw.Home.PinnedRef
		}
	}

	if raw.Harnesses != nil {
		if raw.Harnesses.Enabled != nil {
			enabled, err := validateUniqueEnum("harnesses.enabled", *raw.Harnesses.Enabled, ValidHarnesses)
			if err != nil {
				return err
			}
			cfg.Harnesses.Enabled = enabled
		}
		if raw.Harnesses.Paths != nil {
			paths, err := resolveHarnessPaths(*raw.Harnesses.Paths, cfg.HomeDir, cfg.AgentHome)
			if err != nil {
				return err
			}
			cfg.Harnesses.Paths = paths
		}
	}

	if raw.Check != nil {
		if err := applyCheckConfig(&cfg.Check, raw.Check); err != nil {
			return err
		}
	}

	if raw.Hooks != nil {
		if raw.Hooks.GitHooks != nil {
			cfg.Hooks.GitHooks = *raw.Hooks.GitHooks
		}
		if raw.Hooks.AgentHooks != nil {
			agentHooks, err := validateUniqueEnum("hooks.agent_hooks", *raw.Hooks.AgentHooks, ValidAgentHookHarnesses)
			if err != nil {
				return err
			}
			cfg.Hooks.AgentHooks = agentHooks
		}
		if raw.Hooks.PreToolOnFailure != nil {
			if !slices.Contains(ValidPreToolOnFailure, *raw.Hooks.PreToolOnFailure) {
				return fmt.Errorf("%w: hooks.pre_tool_on_failure unsupported value %q (allowed: %v)", ErrInvalidConfig, *raw.Hooks.PreToolOnFailure, ValidPreToolOnFailure)
			}
			cfg.Hooks.PreToolOnFailure = *raw.Hooks.PreToolOnFailure
		}
	}

	return nil
}

func applyCheckConfig(dst *CheckConfig, raw *rawCheckConfig) error {
	if raw.Format != nil {
		dst.Format = *raw.Format
	}
	if raw.MaxBlobBytes != nil {
		if *raw.MaxBlobBytes <= 0 {
			return fmt.Errorf("%w: check.max_blob_bytes must be positive", ErrInvalidConfig)
		}
		dst.MaxBlobBytes = *raw.MaxBlobBytes
	}
	if raw.MaxWorkspaceAgentsBytes != nil {
		if *raw.MaxWorkspaceAgentsBytes <= 0 {
			return fmt.Errorf("%w: check.max_workspace_agents_bytes must be positive", ErrInvalidConfig)
		}
		dst.MaxWorkspaceAgentsBytes = *raw.MaxWorkspaceAgentsBytes
	}
	if raw.HardWorkspaceAgentsBytes != nil {
		if *raw.HardWorkspaceAgentsBytes <= 0 {
			return fmt.Errorf("%w: check.hard_workspace_agents_bytes must be positive", ErrInvalidConfig)
		}
		dst.HardWorkspaceAgentsBytes = *raw.HardWorkspaceAgentsBytes
	}
	if dst.HardWorkspaceAgentsBytes < dst.MaxWorkspaceAgentsBytes {
		return fmt.Errorf(
			"%w: check.hard_workspace_agents_bytes (%d) must be >= check.max_workspace_agents_bytes (%d)",
			ErrInvalidConfig, dst.HardWorkspaceAgentsBytes, dst.MaxWorkspaceAgentsBytes,
		)
	}
	if raw.MaxAddedFiles != nil {
		if *raw.MaxAddedFiles <= 0 {
			return fmt.Errorf("%w: check.max_added_files must be positive", ErrInvalidConfig)
		}
		dst.MaxAddedFiles = *raw.MaxAddedFiles
	}
	return nil
}

func resolveHarnessPaths(raw rawHarnessPaths, homeDir, agentHome string) (HarnessPaths, error) {
	resolve := func(field string, opt *string, defaultRel string) (string, error) {
		val := filepath.Join(homeDir, defaultRel)
		if opt != nil && *opt != "" {
			expanded, err := fsx.ExpandPath(*opt, homeDir, agentHome)
			if err != nil {
				return "", fmt.Errorf("%w: %s: %w", ErrInvalidConfig, field, err)
			}
			val = expanded
		}
		canon, err := fsx.CanonicalizePath(val)
		if err != nil {
			return "", fmt.Errorf("%w: %s: %w", ErrInvalidConfig, field, err)
		}
		return canon, nil
	}

	var out HarnessPaths
	var err error
	if out.Claude, err = resolve("harnesses.paths.claude", raw.Claude, ".claude"); err != nil {
		return HarnessPaths{}, err
	}
	if out.Codex, err = resolve("harnesses.paths.codex", raw.Codex, ".codex"); err != nil {
		return HarnessPaths{}, err
	}
	if out.Antigravity, err = resolve("harnesses.paths.antigravity", raw.Antigravity, filepath.Join(".gemini", "config")); err != nil {
		return HarnessPaths{}, err
	}
	if out.Cursor, err = resolve("harnesses.paths.cursor", raw.Cursor, ".cursor"); err != nil {
		return HarnessPaths{}, err
	}
	if out.Pi, err = resolve("harnesses.paths.pi", raw.Pi, filepath.Join(".pi", "agent")); err != nil {
		return HarnessPaths{}, err
	}
	return out, nil
}

func validateUniqueEnum(field string, values, allowed []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if !slices.Contains(allowed, v) {
			return nil, fmt.Errorf("%w: %s contains unsupported value %q (allowed: %v)", ErrInvalidConfig, field, v, allowed)
		}
		if _, dup := seen[v]; dup {
			return nil, fmt.Errorf("%w: %s contains duplicate value %q", ErrInvalidConfig, field, v)
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out, nil
}

const defaultConfigTemplate = `# Human-edited agentctl settings (CLI never rewrites this file).
version = 1

[home]
source_repo = "https://github.com/kwanpham2195/agent-stuff"
pinned_ref = "main"

[harnesses]
enabled = ["claude", "codex", "antigravity", "cursor", "pi"]

[harnesses.paths]
# Empty values fall back to standard vendor paths.
claude = "~/.claude"
codex = "~/.codex"
antigravity = "~/.gemini/config"
cursor = "~/.cursor"
pi = "~/.pi/agent"

[check]
format = false
max_blob_bytes = 5242880
max_workspace_agents_bytes = 20000
hard_workspace_agents_bytes = 24000
max_added_files = 2000

[hooks]
git_hooks = true
agent_hooks = ["claude", "codex", "antigravity"]
pre_tool_on_failure = "open"
`

// PeekPreToolOnFailure best-effort reads hooks.pre_tool_on_failure from config.toml
// even when full config loading fails (for example, an unknown key or a broken workspaces.toml).
// Returns "block" only when explicitly set to "block"; otherwise returns "open".
func PeekPreToolOnFailure(agentHome string) string {
	if agentHome == "" {
		return "open"
	}
	var partial struct {
		Hooks struct {
			PreToolOnFailure string `toml:"pre_tool_on_failure"`
		} `toml:"hooks"`
	}
	if _, err := toml.DecodeFile(ConfigPath(agentHome), &partial); err != nil {
		return "open"
	}
	if partial.Hooks.PreToolOnFailure == "block" {
		return "block"
	}
	return "open"
}

// WriteDefaultConfigIfMissing creates config.toml under agentHome with the
// documented default template when the file does not already exist. Existing
// files are never touched.
func WriteDefaultConfigIfMissing(agentHome string) (created bool, err error) {
	path := ConfigPath(agentHome)
	if _, err := os.Lstat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	if err := fsx.WriteFileAtomic(path, []byte(defaultConfigTemplate), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
