package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

func TestParseWorkspaceID(t *testing.T) {
	t.Parallel()

	tooLong := strings.Repeat("a", 65)
	cases := []struct {
		raw     string
		wantErr bool
	}{
		{raw: "alpha"},
		{raw: "team-1_core"},
		{raw: strings.Repeat("a", 64)},
		{raw: "", wantErr: true},
		{raw: "-lead", wantErr: true},
		{raw: "_lead", wantErr: true},
		{raw: "Upper", wantErr: true},
		{raw: "has.dot", wantErr: true},
		{raw: "a/b", wantErr: true},
		{raw: tooLong, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			t.Parallel()
			got, err := config.ParseWorkspaceID(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, config.ErrInvalidWorkspaceID) {
					t.Fatalf("ParseWorkspaceID(%q) err=%v, want ErrInvalidWorkspaceID", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseWorkspaceID(%q) unexpected error: %v", tc.raw, err)
			}
			if string(got) != tc.raw {
				t.Errorf("ParseWorkspaceID(%q) = %q", tc.raw, got)
			}
		})
	}
}

func TestLoadMissingFilesReturnsDefaults(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")

	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("Load missing files: %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("Version = %d, want 1", cfg.Version)
	}
	if !cfg.Hooks.GitHooks {
		t.Error("Hooks.GitHooks = false, want true")
	}
	if len(cfg.Harnesses.Enabled) != 5 {
		t.Errorf("Harnesses.Enabled len = %d, want 5 (%v)", len(cfg.Harnesses.Enabled), cfg.Harnesses.Enabled)
	}
	if len(cfg.Hooks.AgentHooks) != 3 {
		t.Errorf("Hooks.AgentHooks len = %d, want 3 (%v)", len(cfg.Hooks.AgentHooks), cfg.Hooks.AgentHooks)
	}
	if len(cfg.Workspaces) != 0 {
		t.Errorf("Workspaces len = %d, want 0", len(cfg.Workspaces))
	}
}

func TestLoadPreservesExplicitEmptyAndFalse(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}

	raw := `version = 1

[harnesses]
enabled = []

[hooks]
git_hooks = false
agent_hooks = []
`
	if err := os.WriteFile(config.ConfigPath(agentHome), []byte(raw), 0o644); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Harnesses.Enabled) != 0 {
		t.Errorf("Harnesses.Enabled = %v, want empty", cfg.Harnesses.Enabled)
	}
	if cfg.Hooks.GitHooks {
		t.Error("Hooks.GitHooks = true, want false")
	}
	if len(cfg.Hooks.AgentHooks) != 0 {
		t.Errorf("Hooks.AgentHooks = %v, want empty", cfg.Hooks.AgentHooks)
	}
}

func TestLoadConfigValidationErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		toml string
	}{
		{name: "unknown top key", toml: "version = 1\ntypo = true\n"},
		{name: "unknown nested key", toml: "version = 1\n[check]\nbogus = 1\n"},
		{name: "missing version", toml: "[home]\npinned_ref = \"main\"\n"},
		{name: "wrong version", toml: "version = 2\n"},
		{name: "unknown harness", toml: "version = 1\n[harnesses]\nenabled = [\"vim\"]\n"},
		{name: "unknown agent hook", toml: "version = 1\n[hooks]\nagent_hooks = [\"cursor\"]\n"},
		{name: "relative harness path", toml: "version = 1\n[harnesses.paths]\nclaude = \"rel/.claude\"\n"},
		{name: "hard cap below soft cap", toml: "version = 1\n[check]\nmax_workspace_agents_bytes = 25000\nhard_workspace_agents_bytes = 20000\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			homeDir := filepath.Join(tmp, "userhome")
			agentHome := filepath.Join(homeDir, ".agents")
			if err := os.MkdirAll(agentHome, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(config.ConfigPath(agentHome), []byte(tc.toml), 0o644); err != nil {
				t.Fatalf("write config.toml: %v", err)
			}
			if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidConfig) {
				t.Fatalf("Load(%s) err = %v, want ErrInvalidConfig", tc.name, err)
			}
		})
	}
}

func TestLoadWorkspacesValidationAndNestedRoots(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	realRoot := filepath.Join(homeDir, "Projects", "app")
	if err := os.MkdirAll(realRoot, 0o755); err != nil {
		t.Fatalf("mkdir realRoot: %v", err)
	}
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}
	linkRoot := filepath.Join(homeDir, "Projects", "app-link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatalf("symlink linkRoot: %v", err)
	}

	// Duplicate canonical code_roots via symlink across workspaces must fail.
	dupTOML := `[workspaces.one]
code_roots = ["~/Projects/app"]

[workspaces.two]
code_roots = ["~/Projects/app-link"]
`
	if err := os.WriteFile(config.WorkspacesPath(agentHome), []byte(dupTOML), 0o600); err != nil {
		t.Fatalf("write workspaces.toml: %v", err)
	}
	if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("Load duplicate canonical roots err = %v, want ErrInvalidConfig", err)
	}

	// Invalid workspace ID and unknown key must fail.
	badIDTOML := `[workspaces.BadID]
code_roots = ["~/Projects/app"]
`
	if err := os.WriteFile(config.WorkspacesPath(agentHome), []byte(badIDTOML), 0o600); err != nil {
		t.Fatalf("write badID: %v", err)
	}
	if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidWorkspaceID) {
		t.Fatalf("Load bad workspace ID err = %v, want ErrInvalidWorkspaceID", err)
	}

	unknownKeyTOML := `[workspaces.one]
unknown_field = "x"
`
	if err := os.WriteFile(config.WorkspacesPath(agentHome), []byte(unknownKeyTOML), 0o600); err != nil {
		t.Fatalf("write unknownKey: %v", err)
	}
	if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("Load unknown key err = %v, want ErrInvalidConfig", err)
	}

	// Relative code_root must fail.
	relRootTOML := `[workspaces.one]
code_roots = ["Projects/app"]
`
	if err := os.WriteFile(config.WorkspacesPath(agentHome), []byte(relRootTOML), 0o600); err != nil {
		t.Fatalf("write relRoot: %v", err)
	}
	if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("Load relative root err = %v, want ErrInvalidConfig", err)
	}

	// Nested code_roots AND missing paths on disk MUST succeed cleanly so doctor can report missing dirs.
	validTOML := `[workspaces.parent]
code_roots = ["~/Projects/missing-parent"]

[workspaces.child]
code_roots = ["~/Projects/missing-parent/packages/sub"]
`
	if err := os.WriteFile(config.WorkspacesPath(agentHome), []byte(validTOML), 0o600); err != nil {
		t.Fatalf("write validTOML: %v", err)
	}
	cfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("Load nested/missing dirs: %v", err)
	}
	if cfg.Workspaces["parent"].LocalRulesExplicit {
		t.Error("LocalRulesExplicit = true when omitted, want false")
	}
}

func TestSaveWorkspacesAndPreservesConfigComments(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	created, err := config.WriteDefaultConfigIfMissing(agentHome)
	if err != nil || !created {
		t.Fatalf("WriteDefaultConfigIfMissing 1: created=%v err=%v", created, err)
	}
	customComment := "# keep this human comment intact\nversion = 1\n"
	if err := os.WriteFile(config.ConfigPath(agentHome), []byte(customComment), 0o644); err != nil {
		t.Fatalf("write custom config.toml: %v", err)
	}
	created, err = config.WriteDefaultConfigIfMissing(agentHome)
	if err != nil || created {
		t.Fatalf("WriteDefaultConfigIfMissing 2: created=%v err=%v", created, err)
	}

	canonAgent, err := fsx.CanonicalizePath(agentHome)
	if err != nil {
		t.Fatalf("CanonicalizePath: %v", err)
	}
	canonRoot, err := fsx.CanonicalizePath(filepath.Join(homeDir, "Projects", "demo"))
	if err != nil {
		t.Fatalf("CanonicalizePath root: %v", err)
	}
	workspaces := map[config.WorkspaceID]config.WorkspaceConfig{
		"demo": {
			ID:        "demo",
			Path:      filepath.Join(canonAgent, "workspaces", "demo"),
			Remote:    "ssh://git@example/org/demo.git",
			RepoIDs:   []string{"github.com/org/demo"},
			CodeRoots: []string{canonRoot},
			Grants: config.GrantsConfig{
				PushContext: "allow",
				IssueTarget: "github",
			},
		},
	}
	if err := config.SaveWorkspaces(canonAgent, workspaces); err != nil {
		t.Fatalf("SaveWorkspaces: %v", err)
	}

	info, err := os.Stat(config.WorkspacesPath(canonAgent))
	if err != nil {
		t.Fatalf("stat workspaces.toml: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("workspaces.toml perm = %#o, want 0600", perm)
	}

	gotConfigBytes, err := os.ReadFile(config.ConfigPath(canonAgent))
	if err != nil {
		t.Fatalf("read config.toml: %v", err)
	}
	if string(gotConfigBytes) != customComment {
		t.Errorf("config.toml was altered: got %q, want %q", gotConfigBytes, customComment)
	}

	loaded, err := config.Load(canonAgent, homeDir)
	if err != nil {
		t.Fatalf("Load round-trip: %v", err)
	}
	ws := loaded.Workspaces["demo"]
	if ws.Remote != "ssh://git@example/org/demo.git" || ws.Grants.PushContext != "allow" || ws.Grants.IssueTarget != "github" {
		t.Errorf("round-tripped workspace unexpected: %+v", ws)
	}
	if ws.LocalRulesExplicit {
		t.Error("round-tripped LocalRulesExplicit = true, want false")
	}
}

func TestLoadPreToolOnFailure(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}

	// Default is "open".
	defCfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if defCfg.Hooks.PreToolOnFailure != "open" {
		t.Fatalf("default PreToolOnFailure = %q, want open", defCfg.Hooks.PreToolOnFailure)
	}

	// Explicit "block" is accepted.
	if err := os.WriteFile(config.ConfigPath(agentHome), []byte("version = 1\n[hooks]\npre_tool_on_failure = \"block\"\n"), 0o644); err != nil {
		t.Fatalf("write block config: %v", err)
	}
	blockCfg, err := config.Load(agentHome, homeDir)
	if err != nil {
		t.Fatalf("Load block: %v", err)
	}
	if blockCfg.Hooks.PreToolOnFailure != "block" {
		t.Fatalf("PreToolOnFailure = %q, want block", blockCfg.Hooks.PreToolOnFailure)
	}

	// Invalid value fails with ErrInvalidConfig.
	if err := os.WriteFile(config.ConfigPath(agentHome), []byte("version = 1\n[hooks]\npre_tool_on_failure = \"crash\"\n"), 0o644); err != nil {
		t.Fatalf("write invalid config: %v", err)
	}
	if _, err := config.Load(agentHome, homeDir); !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("Load invalid err=%v, want ErrInvalidConfig", err)
	}
}
