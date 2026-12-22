// Package reconcile builds pure-memory desired state plans across global
// harnesses, workspace Git hooks, and code roots, executes safe changes, and
// runs read-only health diagnostics.
package reconcile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

// ActionKind classifies one planned or executed reconciliation item.
type ActionKind string

const (
	ActionCreate      ActionKind = "Create"
	ActionUpdate      ActionKind = "Update"
	ActionRemove      ActionKind = "Remove"
	ActionKeep        ActionKind = "Keep"
	ActionSkipTracked ActionKind = "SkipTracked"
	ActionConflict    ActionKind = "Conflict"
)

// Action describes one filesystem or Git config observation in a Plan.
type Action struct {
	Kind   ActionKind `json:"kind"`
	Path   string     `json:"path"`
	Target string     `json:"target,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

// Summary counts actions by kind.
type Summary struct {
	Create      int `json:"create"`
	Update      int `json:"update"`
	Remove      int `json:"remove"`
	Keep        int `json:"keep"`
	SkipTracked int `json:"skip_tracked"`
	Conflict    int `json:"conflict"`
}

// HasDrift reports whether any Create, Update, or Remove actions are pending.
func (s Summary) HasDrift() bool {
	return s.Create > 0 || s.Update > 0 || s.Remove > 0
}

// HasConflicts reports whether any Conflict actions exist.
func (s Summary) HasConflicts() bool {
	return s.Conflict > 0
}

// Summarize computes per-kind counts across actions.
func Summarize(actions []Action) Summary {
	var s Summary
	for _, a := range actions {
		switch a.Kind {
		case ActionCreate:
			s.Create++
		case ActionUpdate:
			s.Update++
		case ActionRemove:
			s.Remove++
		case ActionKeep:
			s.Keep++
		case ActionSkipTracked:
			s.SkipTracked++
		case ActionConflict:
			s.Conflict++
		}
	}
	return s
}

// GitHookMode overrides Git >= 2.54 config-hook auto-detection when non-zero.
type GitHookMode int

const (
	GitHookModeAuto GitHookMode = iota
	GitHookModeConfig
	GitHookModeLegacy
)

// Options controls plan construction and execution.
type Options struct {
	Force         bool
	ForceHooks    bool
	OnlyWorkspace config.WorkspaceID
	OnlyCodeRoot  string
	ExecPath      string
	GitHookMode   GitHookMode
	AllWorkspaces map[config.WorkspaceID]config.WorkspaceConfig
	// BuildRevision is the commit this binary was built from. RunDoctor compares it
	// with the installed commit; empty skips that.
	BuildRevision string
	// CacheDir overrides source.DefaultCacheDir for that comparison.
	CacheDir string
	// ListCodexHooks lets RunDoctor ask Codex which hooks it trusts. Nil skips the check.
	ListCodexHooks func(ctx context.Context, codexHome string) ([]harness.CodexHook, error)
}

// Plan holds ordered Actions and their backing filesystem operations.
type Plan struct {
	Actions []Action `json:"actions"`
	Summary Summary  `json:"summary"`
	ops     []operation
}

// Report records executed actions and any runtime conflicts encountered.
type Report struct {
	Actions []Action `json:"actions"`
	Summary Summary  `json:"summary"`
}

type opKind int

const (
	opNone opKind = iota
	opSymlink
	opWriteFile
	opRemoveFile
	opRemoveDir
	opSetHooksPath
	opUnsetHooksPath
	opSetConfigHook
	opRemoveConfigHook
	opWriteClaudeRule
	opRemoveClaudeRule
	opPruneClaudeRuleManifest
	opCopySkillDir
	opReplaceDirWithSymlink
	opUpdateExclude
	opPruneExcludeSubtree
	opMergeAgentHooks
)

type operation struct {
	kind        opKind
	path        string
	target      string
	execPath    string
	data        []byte
	mode        fs.FileMode
	workspaceID config.WorkspaceID
	wsPath      string
	skillName   string
	digest      string
	hookName    string
	hookEvent   string
	excludeRels []string
	emptyPrune  []string
}

type planBuilder struct {
	cfg                    config.Config
	opts                   Options
	actions                []Action
	ops                    []operation
	wsExcludes             map[string][]string
	wsExcludesPresent      map[string]bool
	seenWorkspaceHookRepos map[string]bool
	seenCodeRootHookRepos  map[string]bool
}

func (b *planBuilder) add(a Action, op operation) {
	b.actions = append(b.actions, a)
	b.ops = append(b.ops, op)
}

func resolveExecPath(opts Options) string {
	if opts.ExecPath != "" {
		return opts.ExecPath
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	canon, err := fsx.CanonicalizePath(exe)
	if err != nil {
		return exe
	}
	return canon
}

// BuildPlan inspects cfg and disk state without making writes and returns a
// deterministic Plan covering global harnesses, hooks, and code roots.
func BuildPlan(ctx context.Context, cfg config.Config, opts Options) (Plan, error) {
	b := &planBuilder{
		cfg:                    cfg,
		opts:                   opts,
		seenWorkspaceHookRepos: make(map[string]bool),
		seenCodeRootHookRepos:  make(map[string]bool),
	}

	if opts.OnlyWorkspace == "" {
		if err := b.planGlobalHarnesses(); err != nil {
			return Plan{}, err
		}
	}

	useConfigHooks := false
	var execPath string
	if cfg.Hooks.GitHooks {
		var err error
		useConfigHooks, _, err = resolveUseConfigHooks(ctx, opts.GitHookMode)
		if err != nil {
			return Plan{}, err
		}
		execPath = resolveExecPath(b.opts)
		if opts.OnlyCodeRoot == "" && !useConfigHooks {
			if err := b.planGitHookShims(execPath); err != nil {
				return Plan{}, err
			}
		}
	}

	wsIDs := selectedWorkspaceIDs(cfg, opts.OnlyWorkspace)
	if cfg.Hooks.GitHooks && useConfigHooks {
		if opts.OnlyCodeRoot == "" {
			for _, id := range wsIDs {
				if err := b.planWorkspaceConfigHooks(ctx, cfg.Workspaces[id], execPath); err != nil {
					return Plan{}, err
				}
			}
		}
		for _, id := range slices.Sorted(maps.Keys(cfg.Workspaces)) {
			wsInfo, wsInRepo, err := gitx.RepoInfo(ctx, cfg.Workspaces[id].Path)
			if err != nil {
				return Plan{}, err
			}
			if wsInRepo {
				b.seenWorkspaceHookRepos[wsInfo.CommonDir] = true
			}
		}
	}

	for _, id := range wsIDs {
		ws := cfg.Workspaces[id]
		if cfg.Hooks.GitHooks && !useConfigHooks && opts.OnlyCodeRoot == "" {
			if err := b.planWorkspaceHooksPath(ctx, ws); err != nil {
				return Plan{}, err
			}
		}

		b.wsExcludes = make(map[string][]string)
		b.wsExcludesPresent = make(map[string]bool)

		roots, err := selectedWorkspaceCodeRoots(ctx, ws, opts.OnlyCodeRoot)
		if err != nil {
			return Plan{}, err
		}
		for _, root := range roots {
			if err := b.planCodeRoot(ctx, ws, root); err != nil {
				return Plan{}, err
			}
			if cfg.Hooks.GitHooks && useConfigHooks {
				if err := b.planCodeRootConfigHooks(ctx, root, execPath); err != nil {
					return Plan{}, err
				}
			}
		}
		if err := b.flushWorkspaceExcludes(ws.ID); err != nil {
			return Plan{}, err
		}
	}

	return Plan{
		Actions: b.actions,
		Summary: Summarize(b.actions),
		ops:     b.ops,
	}, nil
}

func resolveUseConfigHooks(ctx context.Context, mode GitHookMode) (useConfig, gitSupports bool, err error) {
	maj, minVal, err := gitx.GitVersion(ctx)
	if err != nil {
		return false, false, err
	}
	gitSupports = gitx.SupportsConfigHooks(maj, minVal)
	switch mode {
	case GitHookModeConfig:
		return true, gitSupports, nil
	case GitHookModeLegacy:
		return false, gitSupports, nil
	default:
		return gitSupports, gitSupports, nil
	}
}

func selectedWorkspaceCodeRoots(ctx context.Context, ws config.WorkspaceConfig, onlyCodeRoot string) ([]string, error) {
	if onlyCodeRoot == "" {
		return ws.CodeRoots, nil
	}
	targetInfo, inRepo, err := gitx.RepoInfo(ctx, onlyCodeRoot)
	if err != nil {
		return nil, err
	}
	if !inRepo {
		return []string{onlyCodeRoot}, nil
	}

	var roots []string
	includedTarget := false
	for _, root := range ws.CodeRoots {
		if root == onlyCodeRoot {
			roots = append(roots, root)
			includedTarget = true
			continue
		}
		info, rootInRepo, err := gitx.RepoInfo(ctx, root)
		if err != nil {
			return nil, err
		}
		if rootInRepo && info.ExcludePath == targetInfo.ExcludePath {
			roots = append(roots, root)
		}
	}
	if !includedTarget {
		roots = append(roots, onlyCodeRoot)
	}
	return roots, nil
}

func (b *planBuilder) flushWorkspaceExcludes(wsID config.WorkspaceID) error {
	for _, excludePath := range slices.Sorted(maps.Keys(b.wsExcludesPresent)) {
		var existing string
		if raw, err := os.ReadFile(excludePath); err == nil {
			existing = string(raw)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read git exclude %s: %w", excludePath, err)
		}

		patterns := b.wsExcludes[excludePath]
		want := harness.RenderExcludeBlock(existing, wsID, patterns)
		if want == existing {
			continue
		}
		kind := ActionUpdate
		if existing == "" {
			kind = ActionCreate
		}
		b.add(
			Action{Kind: kind, Path: excludePath, Reason: fmt.Sprintf("update agentctl (%s) git exclude block", wsID)},
			operation{kind: opUpdateExclude, path: excludePath, workspaceID: wsID, excludeRels: patterns},
		)
	}
	return nil
}

func selectedWorkspaceIDs(cfg config.Config, only config.WorkspaceID) []config.WorkspaceID {
	if only != "" {
		if _, ok := cfg.Workspaces[only]; !ok {
			return nil
		}
		return []config.WorkspaceID{only}
	}
	return slices.Sorted(maps.Keys(cfg.Workspaces))
}

func (b *planBuilder) planGlobalHarnesses() error {
	enabled := make(map[string]bool, len(b.cfg.Harnesses.Enabled))
	for _, h := range b.cfg.Harnesses.Enabled {
		enabled[h] = true
	}

	agentMD := filepath.Join(b.cfg.AgentHome, "AGENTS.md")
	skillsDir := filepath.Join(b.cfg.AgentHome, "skills")

	if enabled["claude"] {
		claudeMD := filepath.Join(b.cfg.Harnesses.Paths.Claude, "CLAUDE.md")
		b.planGeneratedFile(claudeMD, harness.ClaudeGlobalContent(b.cfg.AgentHome, b.cfg.HomeDir), 0o644, harness.HasManagedMarker)
		if err := b.planSymlink(filepath.Join(b.cfg.Harnesses.Paths.Claude, "skills"), skillsDir, "global skills symlink"); err != nil {
			return err
		}
	}

	if enabled["codex"] {
		if err := b.planSymlink(filepath.Join(b.cfg.Harnesses.Paths.Codex, "AGENTS.md"), agentMD, "codex global AGENTS.md"); err != nil {
			return err
		}
	}

	if enabled["antigravity"] {
		if err := b.planGlobalAntigravitySkills(); err != nil {
			return err
		}
	}

	if enabled["cursor"] && dirExists(b.cfg.Harnesses.Paths.Cursor) {
		rulesFile := filepath.Join(b.cfg.Harnesses.Paths.Cursor, "rules", "agents.mdc")
		b.planGeneratedFile(rulesFile, harness.CursorGlobalContent(b.cfg.AgentHome, b.cfg.HomeDir), 0o644, harness.HasManagedMarker)
	}

	if enabled["pi"] {
		piInfo, err := os.Stat(b.cfg.Harnesses.Paths.Pi)
		if err == nil && piInfo.IsDir() {
			if err := b.planSymlink(filepath.Join(b.cfg.Harnesses.Paths.Pi, "AGENTS.md"), agentMD, "pi global AGENTS.md"); err != nil {
				return err
			}
		}
	}

	return b.planAgentHookJSONConfigs(enabled)
}

func (b *planBuilder) planGlobalAntigravitySkills() error {
	agDir := b.cfg.Harnesses.Paths.Antigravity
	agInfo, err := os.Stat(agDir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !agInfo.IsDir()) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat antigravity dir %s: %w", agDir, err)
	}

	globalSkills, err := harness.ListGlobalSkills(b.cfg.AgentHome)
	if err != nil {
		return err
	}
	canonSkillsRoot, err := fsx.CanonicalizePath(filepath.Join(b.cfg.AgentHome, "skills"))
	if err != nil {
		return err
	}
	destSkillsDir := filepath.Join(agDir, "skills")

	if entries, err := os.ReadDir(destSkillsDir); err == nil {
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			linkPath := filepath.Join(destSkillsDir, entry.Name())
			target, err := fsx.ResolveSymlinkTarget(linkPath)
			if err != nil {
				continue
			}
			if !isInsideDir(target, canonSkillsRoot) {
				continue
			}
			if _, expected := globalSkills[entry.Name()]; !expected {
				b.add(
					Action{Kind: ActionRemove, Path: linkPath, Reason: "stale global antigravity skill symlink"},
					operation{kind: opRemoveFile, path: linkPath},
				)
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read antigravity skills %s: %w", destSkillsDir, err)
	}

	for _, name := range slices.Sorted(maps.Keys(globalSkills)) {
		linkPath := filepath.Join(destSkillsDir, name)
		target := globalSkills[name]
		info, err := os.Lstat(linkPath)
		if err == nil && info.Mode()&os.ModeSymlink == 0 && info.IsDir() {
			b.add(
				Action{Kind: ActionKeep, Path: linkPath, Target: target, Reason: "existing installer-owned skill directory"},
				operation{kind: opNone},
			)
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("lstat antigravity skill %s: %w", linkPath, err)
		}
		if err := b.planSymlink(linkPath, target, "antigravity global skill"); err != nil {
			return err
		}
	}
	return nil
}

func customHookAgentHome(cfg config.Config) string {
	defaultHome := filepath.Join(cfg.HomeDir, ".agents")
	if canon, err := fsx.CanonicalizePath(defaultHome); err == nil {
		defaultHome = canon
	}
	if cfg.AgentHome == "" || cfg.AgentHome == defaultHome {
		return ""
	}
	return cfg.AgentHome
}

func (b *planBuilder) planGitHookShims(execPath string) error {
	hooksDir := config.HooksDir(b.cfg.AgentHome)
	hookAgentHome := customHookAgentHome(b.cfg)
	for _, event := range hook.GitHookEvents {
		dest := filepath.Join(hooksDir, event)
		content := hook.RenderGitShim(event, execPath, hookAgentHome)
		b.planGeneratedFile(dest, content, 0o755, hook.HasGitShimMarker)
	}
	return nil
}

func (b *planBuilder) planWorkspaceHooksPath(ctx context.Context, ws config.WorkspaceConfig) error {
	info, inRepo, err := gitx.RepoInfo(ctx, ws.Path)
	if err != nil {
		return err
	}
	if !inRepo {
		return nil
	}

	hooksDir := config.HooksDir(b.cfg.AgentHome)
	localPath, ok, err := gitx.LocalHooksPath(ctx, ws.Path)
	if err != nil {
		return err
	}
	if !ok {
		b.add(
			Action{Kind: ActionCreate, Path: info.TopLevel, Target: hooksDir, Reason: "set git core.hooksPath"},
			operation{kind: opSetHooksPath, path: info.TopLevel, target: hooksDir},
		)
		return nil
	}

	canonLocal, err := resolveHooksPathValue(localPath, info.TopLevel, b.cfg.HomeDir, b.cfg.AgentHome)
	if err == nil && canonLocal == hooksDir {
		b.add(Action{Kind: ActionKeep, Path: info.TopLevel, Target: hooksDir, Reason: "core.hooksPath"}, operation{kind: opNone})
		return nil
	}

	if b.opts.ForceHooks {
		b.add(
			Action{Kind: ActionUpdate, Path: info.TopLevel, Target: hooksDir, Reason: fmt.Sprintf("overwrite core.hooksPath %q (--force-hooks)", localPath)},
			operation{kind: opSetHooksPath, path: info.TopLevel, target: hooksDir},
		)
		return nil
	}

	b.add(
		Action{Kind: ActionConflict, Path: info.TopLevel, Target: localPath, Reason: "foreign core.hooksPath configured (use --force-hooks to replace)"},
		operation{kind: opNone},
	)
	return nil
}

func (b *planBuilder) planWorkspaceConfigHooks(ctx context.Context, ws config.WorkspaceConfig, execPath string) error {
	info, inRepo, err := gitx.RepoInfo(ctx, ws.Path)
	if err != nil {
		return err
	}
	if !inRepo || b.seenWorkspaceHookRepos[info.CommonDir] {
		return nil
	}
	b.seenWorkspaceHookRepos[info.CommonDir] = true

	hookAgentHome := customHookAgentHome(b.cfg)
	for _, event := range hook.WorkspaceConfigHookEvents {
		wantCmd := hook.RenderConfigHookCommand(event, execPath, hookAgentHome)
		if err := b.planConfigHook(ctx, info.TopLevel, hook.GitConfigHookName(event), event, wantCmd); err != nil {
			return err
		}
	}

	hooksDir := config.HooksDir(b.cfg.AgentHome)
	localPath, ok, err := gitx.LocalHooksPath(ctx, info.TopLevel)
	if err != nil {
		return err
	}
	if ok {
		canonLocal, resolveErr := resolveHooksPathValue(localPath, info.TopLevel, b.cfg.HomeDir, b.cfg.AgentHome)
		if resolveErr == nil && canonLocal == hooksDir {
			b.add(
				Action{Kind: ActionRemove, Path: info.TopLevel, Target: canonLocal, Reason: "unset legacy agentctl core.hooksPath (migrated to git config hooks)"},
				operation{kind: opUnsetHooksPath, path: info.TopLevel},
			)
		}
	}
	return nil
}

func (b *planBuilder) planCodeRootConfigHooks(ctx context.Context, codeRoot, execPath string) error {
	info, inRepo, err := gitx.RepoInfo(ctx, codeRoot)
	if err != nil {
		return err
	}
	if !inRepo || b.seenWorkspaceHookRepos[info.CommonDir] || b.seenCodeRootHookRepos[info.CommonDir] {
		return nil
	}
	b.seenCodeRootHookRepos[info.CommonDir] = true

	hookAgentHome := customHookAgentHome(b.cfg)
	for _, event := range hook.CodeRootConfigHookEvents {
		wantCmd := hook.RenderConfigHookCommand(event, execPath, hookAgentHome)
		if err := b.planConfigHook(ctx, info.TopLevel, hook.GitConfigHookName(event), event, wantCmd); err != nil {
			return err
		}
	}
	return nil
}

func (b *planBuilder) planConfigHook(ctx context.Context, repoDir, hookName, event, wantCmd string) error {
	cur, err := gitx.LocalConfigHook(ctx, repoDir, hookName)
	if err != nil {
		return err
	}
	displayPath := repoDir + "#hook." + hookName
	if !cur.Exists {
		b.add(
			Action{Kind: ActionCreate, Path: displayPath, Target: event, Reason: "set git config hook " + hookName},
			operation{kind: opSetConfigHook, path: repoDir, hookName: hookName, hookEvent: event, target: wantCmd},
		)
		return nil
	}
	if len(cur.Events) == 1 && cur.Events[0] == event && len(cur.Commands) == 1 && cur.Commands[0] == wantCmd {
		b.add(
			Action{Kind: ActionKeep, Path: displayPath, Target: event, Reason: "git config hook " + hookName},
			operation{kind: opNone},
		)
		return nil
	}
	b.add(
		Action{Kind: ActionUpdate, Path: displayPath, Target: event, Reason: "update git config hook " + hookName},
		operation{kind: opSetConfigHook, path: repoDir, hookName: hookName, hookEvent: event, target: wantCmd},
	)
	return nil
}

func (b *planBuilder) planSymlink(dest, target, reason string) error {
	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		b.add(
			Action{Kind: ActionCreate, Path: dest, Target: target, Reason: reason},
			operation{kind: opSymlink, path: dest, target: target},
		)
		return nil
	}
	if err != nil {
		return fmt.Errorf("lstat %s: %w", dest, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		same, err := fsx.SameSymlinkTarget(dest, target)
		if err != nil {
			return err
		}
		if same {
			b.add(Action{Kind: ActionKeep, Path: dest, Target: target, Reason: reason}, operation{kind: opNone})
			return nil
		}
		cur, _ := os.Readlink(dest)
		b.add(
			Action{Kind: ActionConflict, Path: dest, Target: cur, Reason: "foreign symlink"},
			operation{kind: opNone},
		)
		return nil
	}

	b.add(
		Action{Kind: ActionConflict, Path: dest, Reason: "existing non-symlink destination"},
		operation{kind: opNone},
	)
	return nil
}

func (b *planBuilder) planGeneratedFile(dest string, want []byte, wantMode fs.FileMode, hasMarker func([]byte) bool) {
	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		b.add(
			Action{Kind: ActionCreate, Path: dest, Reason: "managed generated file"},
			operation{kind: opWriteFile, path: dest, data: want, mode: wantMode},
		)
		return
	}
	if err != nil {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: err.Error()}, operation{kind: opNone})
		return
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "existing non-regular destination"}, operation{kind: opNone})
		return
	}

	existing, err := os.ReadFile(dest)
	if err != nil {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: err.Error()}, operation{kind: opNone})
		return
	}
	if bytes.Equal(existing, want) && info.Mode().Perm() == wantMode {
		b.add(Action{Kind: ActionKeep, Path: dest, Reason: "managed generated file"}, operation{kind: opNone})
		return
	}
	if !hasMarker(existing) {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "existing unmanaged file"}, operation{kind: opNone})
		return
	}
	b.add(
		Action{Kind: ActionUpdate, Path: dest, Reason: "update managed generated file"},
		operation{kind: opWriteFile, path: dest, data: want, mode: wantMode},
	)
}

// Execute applies safe operations in plan while skipping Keep, SkipTracked, and
// Conflict items.
func Execute(ctx context.Context, plan Plan, _ Options) (Report, error) {
	if len(plan.ops) != len(plan.Actions) {
		return Report{}, errors.New("plan actions and operations are out of sync")
	}

	out := make([]Action, len(plan.Actions))
	copy(out, plan.Actions)

	for _, op := range plan.ops {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if err := applyOperation(ctx, op); err != nil {
			return Report{}, err
		}
	}

	return Report{
		Actions: out,
		Summary: Summarize(out),
	}, nil
}

func applyOperation(ctx context.Context, op operation) error {
	switch op.kind {
	case opNone:
		return nil
	case opSymlink:
		return fsx.ReplaceSymlinkAtomic(op.path, op.target)
	case opWriteFile:
		return fsx.WriteFileAtomic(op.path, op.data, op.mode)
	case opMergeAgentHooks:
		return applyMergeAgentHooks(op)
	case opRemoveFile:
		if err := os.Remove(op.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", op.path, err)
		}
		pruneEmptyIfRequested(op.emptyPrune)
		return nil
	case opRemoveDir:
		if err := fsx.RemoveReadOnlyTree(op.path); err != nil {
			return err
		}
		pruneEmptyIfRequested(op.emptyPrune)
		return nil
	case opSetHooksPath:
		return gitx.SetHooksPath(ctx, op.path, op.target)
	case opUnsetHooksPath:
		return gitx.UnsetLocalHooksPath(ctx, op.path)
	case opSetConfigHook:
		return gitx.SetConfigHook(ctx, op.path, op.hookName, op.hookEvent, op.target)
	case opRemoveConfigHook:
		return gitx.RemoveConfigHook(ctx, op.path, op.hookName)
	case opWriteClaudeRule:
		return writeManagedClaudeRule(op)
	case opRemoveClaudeRule:
		return removeManagedClaudeRule(op)
	case opPruneClaudeRuleManifest:
		return pruneClaudeRuleManifest(op)
	case opCopySkillDir:
		return writeManagedSkillDir(op)
	case opReplaceDirWithSymlink:
		if err := fsx.RemoveReadOnlyTree(op.path); err != nil {
			return err
		}
		return fsx.ReplaceSymlinkAtomic(op.path, op.target)
	case opUpdateExclude:
		var existing string
		if raw, err := os.ReadFile(op.path); err == nil {
			existing = string(raw)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read exclude file %s: %w", op.path, err)
		}
		next := harness.RenderExcludeBlock(existing, op.workspaceID, op.excludeRels)
		if next == existing {
			return nil
		}
		return fsx.WriteFileAtomic(op.path, []byte(next), 0o644)
	case opPruneExcludeSubtree:
		var existing string
		if raw, err := os.ReadFile(op.path); err == nil {
			existing = string(raw)
		} else if errors.Is(err, fs.ErrNotExist) {
			return nil
		} else {
			return fmt.Errorf("read exclude file %s: %w", op.path, err)
		}
		next := harness.PruneExcludeSubtree(existing, op.workspaceID, op.target, op.excludeRels)
		if next == existing {
			return nil
		}
		return fsx.WriteFileAtomic(op.path, []byte(next), 0o644)
	default:
		return fmt.Errorf("unknown operation kind %d", op.kind)
	}
}

func pruneEmptyIfRequested(dirs []string) {
	for _, dir := range dirs {
		info, err := os.Lstat(dir)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			continue
		}
		_ = os.Remove(dir)
	}
}

func writeManagedSkillDir(op operation) error {
	parentDir := filepath.Dir(op.path)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return fmt.Errorf("create skills parent %s: %w", parentDir, err)
	}
	stagedDir, err := os.MkdirTemp(parentDir, ".agentctl-tmp-"+op.skillName+"-")
	if err != nil {
		return fmt.Errorf("create staging dir in %s: %w", parentDir, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = fsx.RemoveReadOnlyTree(stagedDir)
		}
	}()

	marker := skillMarker{
		ManagedBy: "agentctl",
		Workspace: op.wsPath,
		Skill:     op.skillName,
		Digest:    op.digest,
	}
	markerBytes, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal skill marker: %w", err)
	}
	markerBytes = append(markerBytes, '\n')

	if err := fsx.CopyTree(op.target, stagedDir, harness.ManagedSkillMarkerName, markerBytes); err != nil {
		return err
	}
	if err := fsx.SwapDirAtomic(parentDir, filepath.Base(op.path), stagedDir); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeManagedClaudeRule(op operation) error {
	rulesDir := filepath.Dir(op.path)
	if err := os.MkdirAll(rulesDir, 0o755); err != nil {
		return fmt.Errorf("create claude rules dir %s: %w", rulesDir, err)
	}
	if err := fsx.WriteFileAtomic(op.path, op.data, 0o644); err != nil {
		return err
	}

	manifest, _, err := readClaudeRulesManifest(rulesDir)
	if err != nil {
		return err
	}
	manifest.Version = 1
	if manifest.Files == nil {
		manifest.Files = make(map[string]claudeRuleEntry)
	}
	manifest.Files[filepath.Base(op.path)] = claudeRuleEntry{
		Workspace: string(op.workspaceID),
		SHA256:    op.digest,
	}
	return writeClaudeRulesManifest(rulesDir, manifest)
}

func removeManagedClaudeRule(op operation) error {
	if err := os.Remove(op.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", op.path, err)
	}
	if err := pruneClaudeRuleManifest(op); err != nil {
		return err
	}
	pruneEmptyIfRequested(op.emptyPrune)
	return nil
}

func pruneClaudeRuleManifest(op operation) error {
	rulesDir := filepath.Dir(op.path)
	manifest, ok, err := readClaudeRulesManifest(rulesDir)
	if err != nil {
		return err
	}
	if ok {
		delete(manifest.Files, filepath.Base(op.path))
		if err := writeClaudeRulesManifest(rulesDir, manifest); err != nil {
			return err
		}
	}
	return nil
}

func resolveHooksPathValue(raw, topLevel, homeDir, agentHome string) (string, error) {
	if expanded, err := fsx.ExpandPath(raw, homeDir, agentHome); err == nil {
		return fsx.CanonicalizePath(expanded)
	}
	return fsx.CanonicalizePath(filepath.Join(topLevel, raw))
}

func isInsideDir(path, parent string) bool {
	if path == parent {
		return true
	}
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel != ".." && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
