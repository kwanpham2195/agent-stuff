// Package workspace implements workspace lifecycle operations (init, join,
// link, unlink, rm, status) synchronized by $AGENT_HOME/.agentctl.lock.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
)

// InitOptions configures creating and registering a new standalone workspace repo.
type InitOptions struct {
	AgentHome   string
	HomeDir     string
	ID          string
	Path        string
	Remote      string
	RepoIDs     []string
	LocalRules  string
	PushContext string
	IssueTarget string
	ForceHooks  bool
	ExecPath    string
}

// InitResult reports the created workspace directory and reconciliation report.
type InitResult struct {
	Workspace config.WorkspaceConfig `json:"workspace"`
	Report    reconcile.Report       `json:"report"`
}

// JoinOptions configures cloning an existing workspace repository and registering it.
type JoinOptions struct {
	AgentHome   string
	HomeDir     string
	ID          string
	Remote      string
	Path        string
	RepoIDs     []string
	LocalRules  string
	PushContext string
	IssueTarget string
	ForceHooks  bool
	ExecPath    string
}

// LinkOptions attaches a code root directory to a registered workspace.
type LinkOptions struct {
	AgentHome string
	HomeDir   string
	ID        string
	CodeRoot  string
	ExecPath  string
}

// UnlinkOptions detaches a code root directory from a registered workspace.
type UnlinkOptions struct {
	AgentHome string
	HomeDir   string
	ID        string
	CodeRoot  string
	Force     bool
}

// RemoveOptions unregisters a workspace while leaving its repository untouched.
type RemoveOptions struct {
	AgentHome string
	HomeDir   string
	ID        string
	Force     bool
}

// CodeRootStatus captures existence state for one linked code root.
type CodeRootStatus struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

// WorkspaceStatus summarizes one registered workspace for read-only reporting.
type WorkspaceStatus struct {
	ID               config.WorkspaceID `json:"id"`
	Path             string             `json:"path"`
	PathExists       bool               `json:"path_exists"`
	Remote           string             `json:"remote,omitempty"`
	RepoIDs          []string           `json:"repo_ids,omitempty"`
	CodeRoots        []CodeRootStatus   `json:"code_roots,omitempty"`
	ExtraDirs        []string           `json:"extra_dirs,omitempty"`
	LocalRules       string             `json:"local_rules"`
	LocalRulesExists bool               `json:"local_rules_exists"`
	SkillCount       int                `json:"skill_count"`
	Grants           GrantsStatus       `json:"grants"`
}

// GrantsStatus mirrors workspace automation grants for JSON reporting.
type GrantsStatus struct {
	PushContext string `json:"push_context"`
	IssueTarget string `json:"issue_target"`
}

// Init creates a standalone Git repository for workspace ID, seeds starter
// workspace files, registers it in workspaces.toml, and configures its hooks.
func Init(ctx context.Context, opts InitOptions) (InitResult, error) {
	id, err := config.ParseWorkspaceID(opts.ID)
	if err != nil {
		return InitResult{}, err
	}
	pushGrant, issueGrant, err := validateGrants(opts.PushContext, opts.IssueTarget)
	if err != nil {
		return InitResult{}, err
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(opts.AgentHome))
	if err != nil {
		return InitResult{}, err
	}
	defer func() {
		_ = unlock()
	}()

	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		return InitResult{}, err
	}
	if _, exists := cfg.Workspaces[id]; exists {
		return InitResult{}, fmt.Errorf("%w: %s", config.ErrWorkspaceExists, id)
	}

	wsPath, err := resolveWorkspacePath(id, opts.Path, cfg.AgentHome, cfg.HomeDir)
	if err != nil {
		return InitResult{}, err
	}
	if err := ensureEmptyOrAbsentDir(wsPath); err != nil {
		return InitResult{}, err
	}

	localRules, localExplicit, err := resolveLocalRulesPath(id, opts.LocalRules, cfg.AgentHome, cfg.HomeDir)
	if err != nil {
		return InitResult{}, err
	}

	if err := gitx.Init(ctx, wsPath); err != nil {
		return InitResult{}, fmt.Errorf("init workspace repo %s: %w", wsPath, err)
	}
	if opts.Remote != "" {
		if err := gitx.AddRemote(ctx, wsPath, "origin", opts.Remote); err != nil {
			return InitResult{}, fmt.Errorf("add origin remote: %w", err)
		}
	}
	if err := seedWorkspaceSkeleton(wsPath, id, opts.RepoIDs); err != nil {
		return InitResult{}, err
	}

	ws := config.WorkspaceConfig{
		ID:                 id,
		Path:               wsPath,
		Remote:             opts.Remote,
		RepoIDs:            slices.Clone(opts.RepoIDs),
		LocalRules:         localRules,
		LocalRulesExplicit: localExplicit,
		Grants: config.GrantsConfig{
			PushContext: pushGrant,
			IssueTarget: issueGrant,
		},
	}
	cfg.Workspaces[id] = ws
	if err := config.SaveWorkspaces(cfg.AgentHome, cfg.Workspaces); err != nil {
		return InitResult{}, err
	}

	reconcileOpts := reconcile.Options{
		OnlyWorkspace: id,
		ForceHooks:    opts.ForceHooks,
		ExecPath:      opts.ExecPath,
	}
	plan, err := reconcile.BuildPlan(ctx, cfg, reconcileOpts)
	if err != nil {
		return InitResult{}, err
	}
	rep, err := reconcile.Execute(ctx, plan, reconcileOpts)
	if err != nil {
		return InitResult{}, err
	}
	return InitResult{Workspace: ws, Report: rep}, nil
}

// Join clones a workspace repository from opts.Remote, registers it in
// workspaces.toml, and configures its hooks.
func Join(ctx context.Context, opts JoinOptions) (InitResult, error) {
	id, err := config.ParseWorkspaceID(opts.ID)
	if err != nil {
		return InitResult{}, err
	}
	if opts.Remote == "" {
		return InitResult{}, fmt.Errorf("%w: remote is required for workspace join", config.ErrInvalidConfig)
	}
	pushGrant, issueGrant, err := validateGrants(opts.PushContext, opts.IssueTarget)
	if err != nil {
		return InitResult{}, err
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(opts.AgentHome))
	if err != nil {
		return InitResult{}, err
	}
	defer func() {
		_ = unlock()
	}()

	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		return InitResult{}, err
	}
	if _, exists := cfg.Workspaces[id]; exists {
		return InitResult{}, fmt.Errorf("%w: %s", config.ErrWorkspaceExists, id)
	}

	wsPath, err := resolveWorkspacePath(id, opts.Path, cfg.AgentHome, cfg.HomeDir)
	if err != nil {
		return InitResult{}, err
	}
	if _, err := os.Lstat(wsPath); err == nil {
		return InitResult{}, fmt.Errorf("destination %s already exists", wsPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return InitResult{}, fmt.Errorf("stat %s: %w", wsPath, err)
	}

	localRules, localExplicit, err := resolveLocalRulesPath(id, opts.LocalRules, cfg.AgentHome, cfg.HomeDir)
	if err != nil {
		return InitResult{}, err
	}

	if err := gitx.Clone(ctx, opts.Remote, wsPath); err != nil {
		return InitResult{}, fmt.Errorf("clone workspace repo: %w", err)
	}

	ws := config.WorkspaceConfig{
		ID:                 id,
		Path:               wsPath,
		Remote:             opts.Remote,
		RepoIDs:            slices.Clone(opts.RepoIDs),
		LocalRules:         localRules,
		LocalRulesExplicit: localExplicit,
		Grants: config.GrantsConfig{
			PushContext: pushGrant,
			IssueTarget: issueGrant,
		},
	}
	cfg.Workspaces[id] = ws
	if err := config.SaveWorkspaces(cfg.AgentHome, cfg.Workspaces); err != nil {
		return InitResult{}, err
	}

	reconcileOpts := reconcile.Options{
		OnlyWorkspace: id,
		ForceHooks:    opts.ForceHooks,
		ExecPath:      opts.ExecPath,
	}
	plan, err := reconcile.BuildPlan(ctx, cfg, reconcileOpts)
	if err != nil {
		return InitResult{}, err
	}
	rep, err := reconcile.Execute(ctx, plan, reconcileOpts)
	if err != nil {
		return InitResult{}, err
	}
	return InitResult{Workspace: ws, Report: rep}, nil
}

// Link registers codeRoot under workspace ID and projects workspace rules,
// skills, and Git excludes into codeRoot.
func Link(ctx context.Context, opts LinkOptions) (reconcile.Report, error) {
	id, err := config.ParseWorkspaceID(opts.ID)
	if err != nil {
		return reconcile.Report{}, err
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(opts.AgentHome))
	if err != nil {
		return reconcile.Report{}, err
	}
	defer func() {
		_ = unlock()
	}()

	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		return reconcile.Report{}, err
	}
	ws, ok := cfg.Workspaces[id]
	if !ok {
		return reconcile.Report{}, fmt.Errorf("%w: %s", config.ErrWorkspaceNotFound, id)
	}

	expanded, err := fsx.ExpandPath(opts.CodeRoot, cfg.HomeDir, cfg.AgentHome)
	if err != nil {
		return reconcile.Report{}, fmt.Errorf("%w: %w", config.ErrInvalidConfig, err)
	}
	canonRoot, err := fsx.CanonicalizePath(expanded)
	if err != nil {
		return reconcile.Report{}, err
	}
	info, err := os.Stat(canonRoot)
	if err != nil || !info.IsDir() {
		return reconcile.Report{}, fmt.Errorf("code root %s must be an existing directory", canonRoot)
	}

	for otherID, otherWS := range cfg.Workspaces {
		if otherID == id {
			continue
		}
		if slices.Contains(otherWS.CodeRoots, canonRoot) {
			return reconcile.Report{}, fmt.Errorf("%w: code root %s is already linked to workspace %s", config.ErrInvalidConfig, canonRoot, otherID)
		}
	}

	if !slices.Contains(ws.CodeRoots, canonRoot) {
		ws.CodeRoots = append(ws.CodeRoots, canonRoot)
		cfg.Workspaces[id] = ws
		if err := config.SaveWorkspaces(cfg.AgentHome, cfg.Workspaces); err != nil {
			return reconcile.Report{}, err
		}
	}

	reconcileOpts := reconcile.Options{
		OnlyWorkspace: id,
		OnlyCodeRoot:  canonRoot,
		ExecPath:      opts.ExecPath,
	}
	plan, err := reconcile.BuildPlan(ctx, cfg, reconcileOpts)
	if err != nil {
		return reconcile.Report{}, err
	}
	return reconcile.Execute(ctx, plan, reconcileOpts)
}

// Unlink removes agentctl-managed projections from codeRoot and detaches it
// from workspace ID in workspaces.toml when no conflicts prevent cleanup.
func Unlink(ctx context.Context, opts UnlinkOptions) (reconcile.Report, error) {
	id, err := config.ParseWorkspaceID(opts.ID)
	if err != nil {
		return reconcile.Report{}, err
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(opts.AgentHome))
	if err != nil {
		return reconcile.Report{}, err
	}
	defer func() {
		_ = unlock()
	}()

	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		return reconcile.Report{}, err
	}
	ws, ok := cfg.Workspaces[id]
	if !ok {
		return reconcile.Report{}, fmt.Errorf("%w: %s", config.ErrWorkspaceNotFound, id)
	}

	expanded, err := fsx.ExpandPath(opts.CodeRoot, cfg.HomeDir, cfg.AgentHome)
	if err != nil {
		return reconcile.Report{}, fmt.Errorf("%w: %w", config.ErrInvalidConfig, err)
	}
	canonRoot, err := fsx.CanonicalizePath(expanded)
	if err != nil {
		return reconcile.Report{}, err
	}
	if !slices.Contains(ws.CodeRoots, canonRoot) {
		return reconcile.Report{}, fmt.Errorf("code root %s is not registered under workspace %s", canonRoot, id)
	}

	reconcileOpts := reconcile.Options{Force: opts.Force, AllWorkspaces: cfg.Workspaces}
	plan, err := reconcile.BuildCleanupPlan(ctx, ws, []string{canonRoot}, reconcileOpts)
	if err != nil {
		return reconcile.Report{}, err
	}
	rep, err := reconcile.Execute(ctx, plan, reconcileOpts)
	if err != nil {
		return reconcile.Report{}, err
	}
	if rep.Summary.HasConflicts() {
		return rep, nil
	}

	filtered := make([]string, 0, len(ws.CodeRoots))
	for _, r := range ws.CodeRoots {
		if r != canonRoot {
			filtered = append(filtered, r)
		}
	}
	ws.CodeRoots = filtered
	cfg.Workspaces[id] = ws
	if err := config.SaveWorkspaces(cfg.AgentHome, cfg.Workspaces); err != nil {
		return reconcile.Report{}, err
	}
	return rep, nil
}

// Remove cleans managed projections across all code roots of workspace ID and
// deletes [workspaces.<id>] from workspaces.toml without deleting the
// underlying workspace repository or local rules directory.
func Remove(ctx context.Context, opts RemoveOptions) (reconcile.Report, error) {
	id, err := config.ParseWorkspaceID(opts.ID)
	if err != nil {
		return reconcile.Report{}, err
	}

	unlock, err := fsx.AcquireLock(ctx, config.LockPath(opts.AgentHome))
	if err != nil {
		return reconcile.Report{}, err
	}
	defer func() {
		_ = unlock()
	}()

	cfg, err := config.Load(opts.AgentHome, opts.HomeDir)
	if err != nil {
		return reconcile.Report{}, err
	}
	ws, ok := cfg.Workspaces[id]
	if !ok {
		return reconcile.Report{}, fmt.Errorf("%w: %s", config.ErrWorkspaceNotFound, id)
	}

	reconcileOpts := reconcile.Options{Force: opts.Force, AllWorkspaces: cfg.Workspaces}
	plan, err := reconcile.BuildCleanupPlan(ctx, ws, ws.CodeRoots, reconcileOpts)
	if err != nil {
		return reconcile.Report{}, err
	}
	rep, err := reconcile.Execute(ctx, plan, reconcileOpts)
	if err != nil {
		return reconcile.Report{}, err
	}
	if rep.Summary.HasConflicts() {
		return rep, nil
	}

	delete(cfg.Workspaces, id)
	if err := config.SaveWorkspaces(cfg.AgentHome, cfg.Workspaces); err != nil {
		return reconcile.Report{}, err
	}
	return rep, nil
}

// Status returns read-only status summaries for workspace filterID (or all
// registered workspaces when filterID is empty).
func Status(cfg config.Config, filterID string) ([]WorkspaceStatus, error) {
	var ids []config.WorkspaceID
	if filterID != "" {
		id, err := config.ParseWorkspaceID(filterID)
		if err != nil {
			return nil, err
		}
		if _, ok := cfg.Workspaces[id]; !ok {
			return nil, fmt.Errorf("%w: %s", config.ErrWorkspaceNotFound, id)
		}
		ids = []config.WorkspaceID{id}
	} else {
		for id := range cfg.Workspaces {
			ids = append(ids, id)
		}
		slices.Sort(ids)
	}

	out := make([]WorkspaceStatus, 0, len(ids))
	for _, id := range ids {
		ws := cfg.Workspaces[id]
		roots := make([]CodeRootStatus, 0, len(ws.CodeRoots))
		for _, r := range ws.CodeRoots {
			roots = append(roots, CodeRootStatus{
				Path:   r,
				Exists: isExistingDir(r),
			})
		}
		skills, _ := harness.ListWorkspaceSkills(ws.Path, id)
		localInfo, lErr := os.Stat(ws.LocalRules)
		out = append(out, WorkspaceStatus{
			ID:               id,
			Path:             ws.Path,
			PathExists:       isExistingDir(ws.Path),
			Remote:           ws.Remote,
			RepoIDs:          slices.Clone(ws.RepoIDs),
			CodeRoots:        roots,
			ExtraDirs:        slices.Clone(ws.ExtraDirs),
			LocalRules:       ws.LocalRules,
			LocalRulesExists: lErr == nil && localInfo.Mode().IsRegular(),
			SkillCount:       len(skills),
			Grants: GrantsStatus{
				PushContext: ws.Grants.PushContext,
				IssueTarget: ws.Grants.IssueTarget,
			},
		})
	}
	return out, nil
}

func validateGrants(pushContext, issueTarget string) (string, string, error) {
	push := pushContext
	if push == "" {
		push = "ask"
	}
	if !slices.Contains(config.ValidPushContextGrants, push) {
		return "", "", fmt.Errorf("%w: invalid push_context %q", config.ErrInvalidConfig, push)
	}
	issue := issueTarget
	if issue == "" {
		issue = "local"
	}
	if !slices.Contains(config.ValidIssueTargetGrants, issue) {
		return "", "", fmt.Errorf("%w: invalid issue_target %q", config.ErrInvalidConfig, issue)
	}
	return push, issue, nil
}

func resolveWorkspacePath(id config.WorkspaceID, rawPath, agentHome, homeDir string) (string, error) {
	p := filepath.Join(agentHome, "workspaces", string(id))
	if rawPath != "" {
		expanded, err := fsx.ExpandPath(rawPath, homeDir, agentHome)
		if err != nil {
			return "", fmt.Errorf("%w: path: %w", config.ErrInvalidConfig, err)
		}
		p = expanded
	}
	return fsx.CanonicalizePath(p)
}

func resolveLocalRulesPath(id config.WorkspaceID, rawPath, agentHome, homeDir string) (string, bool, error) {
	if rawPath == "" {
		canon, err := fsx.CanonicalizePath(filepath.Join(agentHome, "local", string(id), "AGENTS.local.md"))
		return canon, false, err
	}
	expanded, err := fsx.ExpandPath(rawPath, homeDir, agentHome)
	if err != nil {
		return "", false, fmt.Errorf("%w: local_rules: %w", config.ErrInvalidConfig, err)
	}
	canon, err := fsx.CanonicalizePath(expanded)
	return canon, true, err
}

func ensureEmptyOrAbsentDir(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("workspace path %s exists and is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("workspace directory %s is not empty", dir)
	}
	return nil
}

func seedWorkspaceSkeleton(wsPath string, id config.WorkspaceID, repoIDs []string) error {
	for _, sub := range []string{"skills", "work", "projects", "memory"} {
		if err := os.MkdirAll(filepath.Join(wsPath, sub), 0o755); err != nil {
			return fmt.Errorf("create workspace subdir %s: %w", sub, err)
		}
	}

	agentsPath := filepath.Join(wsPath, "AGENTS.md")
	if _, err := os.Lstat(agentsPath); errors.Is(err, fs.ErrNotExist) {
		var b strings.Builder
		fmt.Fprintf(&b, "---\ntype: workspace\nid: %s\nstatus: active\nshared: false\n---\n\n# %s\n\n", id, id)
		b.WriteString("## Identity and routing hints\n\n")
		if len(repoIDs) == 0 {
			b.WriteString("- Repository identities:\n")
		} else {
			for _, repoID := range repoIDs {
				fmt.Fprintf(&b, "- Repository identity: `%s`\n", repoID)
			}
		}
		b.WriteString("\n## Decisions\n\n[Workspace decision log](.agents/workspace/decisions.md).\n\n")
		b.WriteString("## Local rules\n\nIf `AGENTS.local.md` sits beside this file, read it; it holds this member's own instructions.\n\n@[local rules](AGENTS.local.md)\n")
		if err := fsx.WriteFileAtomic(agentsPath, []byte(b.String()), 0o644); err != nil {
			return err
		}
	}

	decisionsPath := filepath.Join(wsPath, "decisions.md")
	if _, err := os.Lstat(decisionsPath); errors.Is(err, fs.ErrNotExist) {
		if err := fsx.WriteFileAtomic(decisionsPath, []byte("# Decisions\n\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func isExistingDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
