package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

// WorkspaceConfig holds one registered workspace block from workspaces.toml.
type WorkspaceConfig struct {
	ID                 WorkspaceID
	Path               string
	Remote             string
	RepoIDs            []string
	CodeRoots          []string
	ExtraDirs          []string
	LocalRules         string
	LocalRulesExplicit bool
	Grants             GrantsConfig
}

// GrantsConfig controls repository-scoped automation permissions for a workspace.
type GrantsConfig struct {
	PushContext string
	IssueTarget string
}

type rawWorkspacesFile struct {
	Workspaces map[string]rawWorkspaceConfig `toml:"workspaces"`
}

type rawWorkspaceConfig struct {
	Path       *string          `toml:"path"`
	Remote     *string          `toml:"remote"`
	RepoIDs    *[]string        `toml:"repo_ids"`
	CodeRoots  *[]string        `toml:"code_roots"`
	ExtraDirs  *[]string        `toml:"extra_dirs"`
	LocalRules *string          `toml:"local_rules"`
	Grants     *rawGrantsConfig `toml:"grants"`
}

type rawGrantsConfig struct {
	PushContext *string `toml:"push_context"`
	IssueTarget *string `toml:"issue_target"`
}

func defaultWorkspaceConfig(id WorkspaceID, agentHome string) WorkspaceConfig {
	return WorkspaceConfig{
		ID:         id,
		Path:       filepath.Join(agentHome, "workspaces", string(id)),
		LocalRules: filepath.Join(agentHome, "local", string(id), "AGENTS.local.md"),
		Grants: GrantsConfig{
			PushContext: "ask",
			IssueTarget: "local",
		},
	}
}

func loadWorkspacesFile(agentHome, homeDir string) (map[WorkspaceID]WorkspaceConfig, error) {
	path := WorkspacesPath(agentHome)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return make(map[WorkspaceID]WorkspaceConfig), nil
	} else if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}

	var raw rawWorkspacesFile
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		return nil, fmt.Errorf("%w: parse %s: %w", ErrInvalidConfig, path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return nil, fmt.Errorf("%w: %s contains unknown keys: %v", ErrInvalidConfig, path, undecoded)
	}

	out := make(map[WorkspaceID]WorkspaceConfig, len(raw.Workspaces))
	seenRoots := make(map[string]WorkspaceID)

	for _, rawID := range slices.Sorted(maps.Keys(raw.Workspaces)) {
		id, err := ParseWorkspaceID(rawID)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		entry := raw.Workspaces[rawID]
		ws, err := validateRawWorkspace(id, entry, agentHome, homeDir)
		if err != nil {
			return nil, err
		}
		for _, root := range ws.CodeRoots {
			if owner, dup := seenRoots[root]; dup {
				return nil, fmt.Errorf("%w: duplicate canonical code_root %s (workspaces %s and %s)", ErrInvalidConfig, root, owner, id)
			}
			seenRoots[root] = id
		}
		out[id] = ws
	}
	return out, nil
}

func validateRawWorkspace(id WorkspaceID, raw rawWorkspaceConfig, agentHome, homeDir string) (WorkspaceConfig, error) {
	ws := defaultWorkspaceConfig(id, agentHome)

	if raw.Path != nil && *raw.Path != "" {
		expanded, err := fsx.ExpandPath(*raw.Path, homeDir, agentHome)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.path: %w", ErrInvalidConfig, id, err)
		}
		canon, err := fsx.CanonicalizePath(expanded)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.path: %w", ErrInvalidConfig, id, err)
		}
		ws.Path = canon
	} else {
		canon, err := fsx.CanonicalizePath(ws.Path)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.path: %w", ErrInvalidConfig, id, err)
		}
		ws.Path = canon
	}

	if raw.Remote != nil {
		ws.Remote = *raw.Remote
	}
	if raw.RepoIDs != nil {
		ws.RepoIDs = slices.Clone(*raw.RepoIDs)
	}

	if raw.CodeRoots != nil {
		roots, err := expandAndCanonicalizeSlice("code_roots", id, *raw.CodeRoots, homeDir, agentHome)
		if err != nil {
			return WorkspaceConfig{}, err
		}
		ws.CodeRoots = roots
	}
	if raw.ExtraDirs != nil {
		dirs, err := expandAndCanonicalizeSlice("extra_dirs", id, *raw.ExtraDirs, homeDir, agentHome)
		if err != nil {
			return WorkspaceConfig{}, err
		}
		ws.ExtraDirs = dirs
	}

	if raw.LocalRules != nil {
		if *raw.LocalRules == "" {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.local_rules must not be empty", ErrInvalidConfig, id)
		}
		expanded, err := fsx.ExpandPath(*raw.LocalRules, homeDir, agentHome)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.local_rules: %w", ErrInvalidConfig, id, err)
		}
		canon, err := fsx.CanonicalizePath(expanded)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.local_rules: %w", ErrInvalidConfig, id, err)
		}
		ws.LocalRules = canon
		ws.LocalRulesExplicit = true
	} else {
		canon, err := fsx.CanonicalizePath(ws.LocalRules)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.local_rules: %w", ErrInvalidConfig, id, err)
		}
		ws.LocalRules = canon
	}

	if raw.Grants != nil {
		if raw.Grants.PushContext != nil {
			if !slices.Contains(ValidPushContextGrants, *raw.Grants.PushContext) {
				return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.grants.push_context invalid %q", ErrInvalidConfig, id, *raw.Grants.PushContext)
			}
			ws.Grants.PushContext = *raw.Grants.PushContext
		}
		if raw.Grants.IssueTarget != nil {
			if !slices.Contains(ValidIssueTargetGrants, *raw.Grants.IssueTarget) {
				return WorkspaceConfig{}, fmt.Errorf("%w: workspaces.%s.grants.issue_target invalid %q", ErrInvalidConfig, id, *raw.Grants.IssueTarget)
			}
			ws.Grants.IssueTarget = *raw.Grants.IssueTarget
		}
	}

	return ws, nil
}

func expandAndCanonicalizeSlice(field string, id WorkspaceID, rawPaths []string, homeDir, agentHome string) ([]string, error) {
	out := make([]string, 0, len(rawPaths))
	for _, entry := range rawPaths {
		expanded, err := fsx.ExpandPath(entry, homeDir, agentHome)
		if err != nil {
			return nil, fmt.Errorf("%w: workspaces.%s.%s: %w", ErrInvalidConfig, id, field, err)
		}
		canon, err := fsx.CanonicalizePath(expanded)
		if err != nil {
			return nil, fmt.Errorf("%w: workspaces.%s.%s: %w", ErrInvalidConfig, id, field, err)
		}
		out = append(out, canon)
	}
	return out, nil
}

// SaveWorkspaces atomically writes workspaces.toml under agentHome with mode
// 0600, keeping human config.toml untouched.
func SaveWorkspaces(agentHome string, workspaces map[WorkspaceID]WorkspaceConfig) error {
	var b strings.Builder
	b.WriteString("# Managed by agentctl (mode 0600).\n")

	ids := make([]WorkspaceID, 0, len(workspaces))
	for id := range workspaces {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	for _, id := range ids {
		if _, err := ParseWorkspaceID(string(id)); err != nil {
			return err
		}
		ws := workspaces[id]
		fmt.Fprintf(&b, "\n[workspaces.%s]\n", id)
		if ws.Path != "" {
			fmt.Fprintf(&b, "path = %s\n", strconv.Quote(ws.Path))
		}
		if ws.Remote != "" {
			fmt.Fprintf(&b, "remote = %s\n", strconv.Quote(ws.Remote))
		}
		writeTOMLStringArray(&b, "repo_ids", ws.RepoIDs)
		writeTOMLStringArray(&b, "code_roots", ws.CodeRoots)
		writeTOMLStringArray(&b, "extra_dirs", ws.ExtraDirs)
		if ws.LocalRulesExplicit && ws.LocalRules != "" {
			fmt.Fprintf(&b, "local_rules = %s\n", strconv.Quote(ws.LocalRules))
		}

		push := cmpStr(ws.Grants.PushContext, "ask")
		issue := cmpStr(ws.Grants.IssueTarget, "local")
		fmt.Fprintf(&b, "\n[workspaces.%s.grants]\n", id)
		fmt.Fprintf(&b, "push_context = %s\n", strconv.Quote(push))
		fmt.Fprintf(&b, "issue_target = %s\n", strconv.Quote(issue))
	}

	return fsx.WriteFileAtomic(WorkspacesPath(agentHome), []byte(b.String()), 0o600)
}

func writeTOMLStringArray(b *strings.Builder, key string, items []string) {
	if len(items) == 0 {
		return
	}
	b.WriteString(key)
	b.WriteString(" = [")
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(item))
	}
	b.WriteString("]\n")
}

func cmpStr(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}
