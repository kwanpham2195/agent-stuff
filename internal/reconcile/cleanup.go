package reconcile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
)

type cleanupExcludeTarget struct {
	root        string
	topLevel    string
	commonDir   string
	excludePath string
	hadConflict bool
}

// BuildCleanupPlan constructs a plan removing agentctl-managed projections and
// exclude blocks belonging to ws across codeRoots. Unmanaged files, foreign
// symlinks, tracked Git files, and locally edited managed copies (unless Force)
// are preserved.
func BuildCleanupPlan(ctx context.Context, ws config.WorkspaceConfig, codeRoots []string, opts Options) (Plan, error) {
	b := &planBuilder{opts: opts}

	wsAgents := filepath.Join(ws.Path, "AGENTS.md")
	wsSkillsRoot, err := fsx.CanonicalizePath(filepath.Join(ws.Path, "skills"))
	if err != nil {
		return Plan{}, err
	}

	targetSet := make(map[string]struct{}, len(codeRoots))
	for _, r := range codeRoots {
		targetSet[r] = struct{}{}
	}

	// Track remaining sibling roots sharing any git info/exclude file or common dir so
	// unlinking one root in a monorepo/multi-workspace repo preserves shared hooks and excludes.
	remainingPrefixes := make(map[string][]string)
	keepHookCommonDirs := make(map[string]bool)
	recordKeepCommonDir := func(dir string) error {
		if dir == "" {
			return nil
		}
		info, inRepo, err := gitx.RepoInfo(ctx, dir)
		if err != nil {
			return err
		}
		if inRepo {
			keepHookCommonDirs[info.CommonDir] = true
		}
		return nil
	}
	if err := recordKeepCommonDir(ws.Path); err != nil {
		return Plan{}, err
	}
	for _, r := range ws.CodeRoots {
		if _, cleaning := targetSet[r]; cleaning {
			continue
		}
		remInfo, remInRepo, err := gitx.RepoInfo(ctx, r)
		if err != nil {
			return Plan{}, err
		}
		if !remInRepo {
			continue
		}
		keepHookCommonDirs[remInfo.CommonDir] = true
		rel, err := filepath.Rel(remInfo.TopLevel, r)
		if err != nil {
			continue
		}
		remainingPrefixes[remInfo.ExcludePath] = append(remainingPrefixes[remInfo.ExcludePath], filepath.ToSlash(rel))
	}
	for otherID, otherWS := range opts.AllWorkspaces {
		if otherID == ws.ID {
			continue
		}
		if err := recordKeepCommonDir(otherWS.Path); err != nil {
			return Plan{}, err
		}
		for _, r := range otherWS.CodeRoots {
			if err := recordKeepCommonDir(r); err != nil {
				return Plan{}, err
			}
		}
	}

	var excludeTargets []cleanupExcludeTarget
	keptByExclude := make(map[string]bool)
	for exPath := range remainingPrefixes {
		keptByExclude[exPath] = true
	}

	for _, root := range codeRoots {
		info, err := os.Stat(root)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
			continue
		}
		if err != nil {
			return Plan{}, fmt.Errorf("stat code root %s: %w", root, err)
		}

		gitInfo, inRepo, err := gitx.RepoInfo(ctx, root)
		if err != nil {
			return Plan{}, err
		}

		agentsDest := filepath.Join(root, "AGENTS.md")
		claudeDest := filepath.Join(root, "CLAUDE.md")
		geminiDest := filepath.Join(root, "GEMINI.md")
		agentsLocalDest := filepath.Join(root, "AGENTS.local.md")
		claudeLocalDest := filepath.Join(root, "CLAUDE.local.md")
		wsLinkDest := filepath.Join(root, ".agents", "workspace")
		rulesDir := filepath.Join(root, ".claude", "rules")
		claudeRuleDest := filepath.Join(rulesDir, string(ws.ID)+".md")
		claudeDir := filepath.Join(root, ".claude")
		agentsDir := filepath.Join(root, ".agents")
		claudeSkillsDir := filepath.Join(claudeDir, "skills")
		agentsSkillsDir := filepath.Join(agentsDir, "skills")

		agentsBlocked, _, err := checkDirPathInsideRoot(root, ".agents")
		if err != nil {
			return Plan{}, err
		}
		agentsSkillsBlocked, _, err := checkDirPathInsideRoot(root, ".agents", "skills")
		if err != nil {
			return Plan{}, err
		}
		claudeRulesBlocked, _, err := checkDirPathInsideRoot(root, ".claude", "rules")
		if err != nil {
			return Plan{}, err
		}
		claudeSkillsBlocked, _, err := checkDirPathInsideRoot(root, ".claude", "skills")
		if err != nil {
			return Plan{}, err
		}

		tracked := make(map[string]bool)
		if inRepo {
			candidates := []string{
				agentsDest, claudeDest, geminiDest, agentsLocalDest, claudeLocalDest,
			}
			if claudeRulesBlocked == "" {
				candidates = append(candidates, claudeRuleDest)
			}
			if agentsBlocked == "" {
				candidates = append(candidates, wsLinkDest)
			}
			if claudeSkillsBlocked == "" {
				candidates = append(candidates, claudeSkillsDir)
			}
			if agentsSkillsBlocked == "" {
				candidates = append(candidates, agentsSkillsDir)
			}
			tracked, err = gitx.TrackedSet(ctx, gitInfo.TopLevel, candidates)
			if err != nil {
				return Plan{}, err
			}
		}
		isTracked := makeIsTrackedTree(inRepo, root, tracked)

		for _, item := range []struct {
			dest   string
			target string
		}{
			{dest: agentsDest, target: wsAgents},
			{dest: claudeDest, target: wsAgents},
			{dest: geminiDest, target: wsAgents},
			{dest: agentsLocalDest, target: ws.LocalRules},
			{dest: claudeLocalDest, target: ws.LocalRules},
			{dest: wsLinkDest, target: ws.Path},
		} {
			if item.dest == wsLinkDest && agentsBlocked != "" {
				continue
			}
			if isTracked(item.dest) {
				continue
			}
			if same, _ := fsx.SameSymlinkTarget(item.dest, item.target); same {
				var prune []string
				if item.dest == wsLinkDest {
					prune = []string{agentsDir}
				}
				b.add(
					Action{Kind: ActionRemove, Path: item.dest, Target: item.target, Reason: "remove managed symlink"},
					operation{kind: opRemoveFile, path: item.dest, emptyPrune: prune},
				)
			}
		}

		// Clean up managed .claude/rules/<id>.md.
		hadConflict := false
		if claudeRulesBlocked == "" && !isTracked(claudeRuleDest) {
			if rInfo, err := os.Lstat(claudeRuleDest); err == nil && rInfo.Mode()&os.ModeSymlink == 0 && rInfo.Mode().IsRegular() {
				manifest, ok, mErr := readClaudeRulesManifest(rulesDir)
				if mErr == nil && ok {
					if entry, managed := manifest.Files[filepath.Base(claudeRuleDest)]; managed && entry.Workspace == string(ws.ID) {
						diskSHA, shaErr := fsx.FileSHA256(claudeRuleDest)
						if shaErr != nil {
							return Plan{}, shaErr
						}
						if diskSHA != entry.SHA256 && !opts.Force {
							b.add(
								Action{Kind: ActionConflict, Path: claudeRuleDest, Reason: "edited managed claude side rule preserved (use --force to remove)"},
								operation{kind: opNone},
							)
							hadConflict = true
						} else {
							b.add(
								Action{Kind: ActionRemove, Path: claudeRuleDest, Reason: "remove managed claude side rule"},
								operation{kind: opRemoveClaudeRule, path: claudeRuleDest, emptyPrune: []string{rulesDir, claudeDir}},
							)
						}
					}
				}
			}
		}

		// Clean up managed .claude/skills/<id>-* symlinks.
		if claudeSkillsBlocked == "" {
			if entries, err := os.ReadDir(claudeSkillsDir); err == nil {
				for _, e := range entries {
					if e.Type()&os.ModeSymlink == 0 {
						continue
					}
					linkPath := filepath.Join(claudeSkillsDir, e.Name())
					if isTracked(linkPath) {
						continue
					}
					target, err := fsx.ResolveSymlinkTarget(linkPath)
					if err != nil {
						continue
					}
					if isInsideDir(target, wsSkillsRoot) {
						b.add(
							Action{Kind: ActionRemove, Path: linkPath, Reason: "remove managed claude skill link"},
							operation{kind: opRemoveFile, path: linkPath, emptyPrune: []string{claudeSkillsDir, claudeDir}},
						)
					}
				}
			}
		}

		// Clean up managed .agents/skills/<id>-* symlinks or digest-verified folder copies.
		if agentsSkillsBlocked == "" {
			if entries, err := os.ReadDir(agentsSkillsDir); err == nil {
				for _, e := range entries {
					full := filepath.Join(agentsSkillsDir, e.Name())
					if e.Type()&os.ModeSymlink != 0 {
						if isTracked(full) {
							continue
						}
						target, err := fsx.ResolveSymlinkTarget(full)
						if err != nil {
							continue
						}
						if isInsideDir(target, wsSkillsRoot) {
							b.add(
								Action{Kind: ActionRemove, Path: full, Reason: "remove managed agent skill link"},
								operation{kind: opRemoveFile, path: full, emptyPrune: []string{agentsSkillsDir, agentsDir}},
							)
						}
						continue
					}
					if !e.IsDir() {
						continue
					}
					if isTracked(full) {
						b.planPruneTrackedSkillMarker(ws.Path, full, isTracked)
						continue
					}
					marker, managed := readSkillMarker(full)
					if !managed || marker.Workspace != ws.Path {
						continue
					}
					diskDigest, err := fsx.TreeSHA256(full, harness.ManagedSkillMarkerName)
					if err != nil {
						return Plan{}, err
					}
					if diskDigest != marker.Digest && !opts.Force {
						b.add(
							Action{Kind: ActionConflict, Path: full, Reason: "edited managed skill copy preserved (use --force to remove)"},
							operation{kind: opNone},
						)
						hadConflict = true
						continue
					}
					b.add(
						Action{Kind: ActionRemove, Path: full, Reason: "remove managed workspace skill copy"},
						operation{kind: opRemoveDir, path: full, emptyPrune: []string{agentsSkillsDir, agentsDir}},
					)
				}
			}
		}

		if inRepo {
			if hadConflict {
				keptByExclude[gitInfo.ExcludePath] = true
				keepHookCommonDirs[gitInfo.CommonDir] = true
				if rel, err := filepath.Rel(gitInfo.TopLevel, root); err == nil {
					remainingPrefixes[gitInfo.ExcludePath] = append(remainingPrefixes[gitInfo.ExcludePath], filepath.ToSlash(rel))
				}
			}
			excludeTargets = append(excludeTargets, cleanupExcludeTarget{
				root:        root,
				topLevel:    gitInfo.TopLevel,
				commonDir:   gitInfo.CommonDir,
				excludePath: gitInfo.ExcludePath,
				hadConflict: hadConflict,
			})
		}
	}

	if err := planCleanupExcludes(b, ws.ID, excludeTargets, keptByExclude, remainingPrefixes); err != nil {
		return Plan{}, err
	}
	if err := planCleanupConfigHooks(ctx, b, excludeTargets, keepHookCommonDirs); err != nil {
		return Plan{}, err
	}

	return Plan{
		Actions: b.actions,
		Summary: Summarize(b.actions),
		ops:     b.ops,
	}, nil
}

func planCleanupConfigHooks(ctx context.Context, b *planBuilder, targets []cleanupExcludeTarget, keepHookCommonDirs map[string]bool) error {
	handled := make(map[string]bool)
	for _, t := range targets {
		if t.hadConflict || t.commonDir == "" || keepHookCommonDirs[t.commonDir] || handled[t.commonDir] {
			continue
		}
		handled[t.commonDir] = true
		for _, event := range hook.CodeRootConfigHookEvents {
			hookName := hook.GitConfigHookName(event)
			cur, err := gitx.LocalConfigHook(ctx, t.topLevel, hookName)
			if err != nil {
				return err
			}
			if !cur.Exists {
				continue
			}
			b.add(
				Action{Kind: ActionRemove, Path: t.topLevel + "#hook." + hookName, Reason: "remove git config hook " + hookName},
				operation{kind: opRemoveConfigHook, path: t.topLevel, hookName: hookName},
			)
		}
	}
	return nil
}

func planCleanupExcludes(
	b *planBuilder,
	wsID config.WorkspaceID,
	targets []cleanupExcludeTarget,
	keptByExclude map[string]bool,
	remainingPrefixes map[string][]string,
) error {
	fullRemoved := make(map[string]bool)
	curByPath := make(map[string]string)

	readExisting := func(exPath string) (string, bool, error) {
		if cur, ok := curByPath[exPath]; ok {
			return cur, cur != "", nil
		}
		raw, err := os.ReadFile(exPath)
		if errors.Is(err, fs.ErrNotExist) {
			curByPath[exPath] = ""
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("read exclude file %s: %w", exPath, err)
		}
		cur := string(raw)
		curByPath[exPath] = cur
		return cur, true, nil
	}

	for _, t := range targets {
		if t.hadConflict {
			continue
		}
		existing, exists, err := readExisting(t.excludePath)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}

		if !keptByExclude[t.excludePath] {
			if fullRemoved[t.excludePath] {
				continue
			}
			fullRemoved[t.excludePath] = true
			next := harness.RenderExcludeBlock(existing, wsID, nil)
			if next != existing {
				b.add(
					Action{Kind: ActionRemove, Path: t.excludePath, Reason: fmt.Sprintf("remove agentctl (%s) git exclude block", wsID)},
					operation{kind: opUpdateExclude, path: t.excludePath, workspaceID: wsID},
				)
				curByPath[t.excludePath] = next
			}
			continue
		}

		relRoot, err := filepath.Rel(t.topLevel, t.root)
		if err != nil {
			continue
		}
		relSlash := filepath.ToSlash(relRoot)
		siblingPrefixes := slices.Clone(remainingPrefixes[t.excludePath])
		next := harness.PruneExcludeSubtree(existing, wsID, relSlash, siblingPrefixes)
		if next != existing {
			b.add(
				Action{Kind: ActionRemove, Path: t.excludePath, Reason: fmt.Sprintf("prune %s from agentctl (%s) git exclude block", relSlash, wsID)},
				operation{
					kind:        opPruneExcludeSubtree,
					path:        t.excludePath,
					target:      relSlash,
					workspaceID: wsID,
					excludeRels: siblingPrefixes,
				},
			)
			curByPath[t.excludePath] = next
		}
	}

	return nil
}
