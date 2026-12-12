package reconcile

import (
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
)

type skillMarker struct {
	ManagedBy string `json:"managed_by"`
	Workspace string `json:"workspace"`
	Skill     string `json:"skill"`
	Digest    string `json:"digest"`
}

type claudeRulesManifest struct {
	Version int                        `json:"version"`
	Files   map[string]claudeRuleEntry `json:"files"`
}

type claudeRuleEntry struct {
	Workspace string `json:"workspace"`
	SHA256    string `json:"sha256"`
}

func readSkillMarker(dir string) (skillMarker, bool) {
	path := filepath.Join(dir, harness.ManagedSkillMarkerName)
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return skillMarker{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return skillMarker{}, false
	}
	var m skillMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		return skillMarker{}, false
	}
	if m.ManagedBy != "agentctl" || m.Workspace == "" {
		return skillMarker{}, false
	}
	return m, true
}

func readClaudeRulesManifest(rulesDir string) (claudeRulesManifest, bool, error) {
	path := filepath.Join(rulesDir, harness.ClaudeRuleMarkerName)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return claudeRulesManifest{Version: 1, Files: make(map[string]claudeRuleEntry)}, false, nil
	}
	if err != nil {
		return claudeRulesManifest{}, false, fmt.Errorf("lstat %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return claudeRulesManifest{}, false, fmt.Errorf("%s is not a regular manifest file", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return claudeRulesManifest{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var m claudeRulesManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return claudeRulesManifest{}, false, fmt.Errorf("parse %s: %w", path, err)
	}
	if m.Files == nil {
		m.Files = make(map[string]claudeRuleEntry)
	}
	return m, true, nil
}

func writeClaudeRulesManifest(rulesDir string, m claudeRulesManifest) error {
	path := filepath.Join(rulesDir, harness.ClaudeRuleMarkerName)
	if len(m.Files) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove empty manifest %s: %w", path, err)
		}
		return nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal claude rules manifest: %w", err)
	}
	data = append(data, '\n')
	return fsx.WriteFileAtomic(path, data, 0o644)
}

func (b *planBuilder) planCodeRoot(ctx context.Context, ws config.WorkspaceConfig, codeRoot string) error {
	rootInfo, err := os.Stat(codeRoot)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !rootInfo.IsDir()) {
		b.add(Action{Kind: ActionConflict, Path: codeRoot, Reason: "code root directory not found"}, operation{kind: opNone})
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat code root %s: %w", codeRoot, err)
	}

	wsAgents := filepath.Join(ws.Path, "AGENTS.md")
	wsAgentsInfo, err := os.Stat(wsAgents)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !wsAgentsInfo.Mode().IsRegular()) {
		b.add(Action{Kind: ActionConflict, Path: codeRoot, Target: wsAgents, Reason: "missing workspace AGENTS.md"}, operation{kind: opNone})
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat workspace AGENTS.md %s: %w", wsAgents, err)
	}

	enabled := make(map[string]bool, len(b.cfg.Harnesses.Enabled))
	for _, h := range b.cfg.Harnesses.Enabled {
		enabled[h] = true
	}

	claudeEnabled := enabled["claude"]
	codexEnabled := enabled["codex"]
	antigravityEnabled := enabled["antigravity"]
	agentsRootNeeded := codexEnabled || antigravityEnabled || enabled["cursor"] || enabled["pi"]

	gitInfo, inRepo, err := gitx.RepoInfo(ctx, codeRoot)
	if err != nil {
		return err
	}

	agentsDest := filepath.Join(codeRoot, "AGENTS.md")
	claudeDest := filepath.Join(codeRoot, "CLAUDE.md")
	geminiDest := filepath.Join(codeRoot, "GEMINI.md")
	agentsLocalDest := filepath.Join(codeRoot, "AGENTS.local.md")
	claudeLocalDest := filepath.Join(codeRoot, "CLAUDE.local.md")
	rulesDir := filepath.Join(codeRoot, ".claude", "rules")
	claudeRuleDest := filepath.Join(rulesDir, string(ws.ID)+".md")
	wsLinkDest := filepath.Join(codeRoot, ".agents", "workspace")
	claudeSkillsDir := filepath.Join(codeRoot, ".claude", "skills")
	agentsSkillsDir := filepath.Join(codeRoot, ".agents", "skills")

	agentsBlocked, agentsReason, err := checkDirPathInsideRoot(codeRoot, ".agents")
	if err != nil {
		return err
	}
	agentsSkillsBlocked, agentsSkillsReason, err := checkDirPathInsideRoot(codeRoot, ".agents", "skills")
	if err != nil {
		return err
	}
	claudeRulesBlocked, claudeRulesReason, err := checkDirPathInsideRoot(codeRoot, ".claude", "rules")
	if err != nil {
		return err
	}
	claudeSkillsBlocked, claudeSkillsReason, err := checkDirPathInsideRoot(codeRoot, ".claude", "skills")
	if err != nil {
		return err
	}

	reportedParentConflict := make(map[string]bool)
	reportParentConflict := func(blocked, reason string) {
		if blocked == "" || reportedParentConflict[blocked] {
			return
		}
		reportedParentConflict[blocked] = true
		b.add(Action{Kind: ActionConflict, Path: blocked, Reason: reason}, operation{kind: opNone})
	}

	tracked := make(map[string]bool)
	if inRepo {
		trackedCandidates := []string{
			agentsDest, claudeDest, geminiDest, agentsLocalDest, claudeLocalDest,
		}
		if claudeRulesBlocked == "" {
			trackedCandidates = append(trackedCandidates, claudeRuleDest)
		}
		if agentsBlocked == "" {
			trackedCandidates = append(trackedCandidates, wsLinkDest)
		}
		if claudeSkillsBlocked == "" {
			trackedCandidates = append(trackedCandidates, claudeSkillsDir)
		}
		if agentsSkillsBlocked == "" {
			trackedCandidates = append(trackedCandidates, agentsSkillsDir)
		}
		tracked, err = gitx.TrackedSet(ctx, gitInfo.TopLevel, trackedCandidates)
		if err != nil {
			return err
		}
	}

	isTracked := makeIsTrackedTree(inRepo, codeRoot, tracked)

	var managedPaths []string
	recordManaged := func(p string, active bool) {
		if active && !isTracked(p) {
			managedPaths = append(managedPaths, p)
		}
	}

	// 1. AGENTS.md and Antigravity GEMINI.md side rule.
	if agentsRootNeeded {
		if isTracked(agentsDest) {
			b.add(Action{Kind: ActionSkipTracked, Path: agentsDest, Target: wsAgents, Reason: "tracked in Git"}, operation{kind: opNone})
			if antigravityEnabled {
				if isTracked(geminiDest) {
					b.add(Action{Kind: ActionSkipTracked, Path: geminiDest, Target: wsAgents, Reason: "tracked in Git"}, operation{kind: opNone})
				} else {
					ok := b.planCodeRootSymlink(geminiDest, wsAgents, "antigravity tracked-repo side rule")
					recordManaged(geminiDest, ok)
				}
			}
		} else {
			ok := b.planCodeRootSymlink(agentsDest, wsAgents, "workspace AGENTS.md")
			recordManaged(agentsDest, ok)
			if !isTracked(geminiDest) {
				b.planStaleManagedSymlinkRemove(geminiDest, wsAgents, "remove GEMINI.md after AGENTS.md became untracked")
			}
		}
	}

	// 2. CLAUDE.md and atomic .claude/rules/<id>.md side rule.
	willKeepClaudeRulesManifest := false
	if claudeEnabled {
		if isTracked(claudeDest) {
			b.add(Action{Kind: ActionSkipTracked, Path: claudeDest, Target: wsAgents, Reason: "tracked in Git"}, operation{kind: opNone})
			if claudeRulesBlocked != "" {
				reportParentConflict(claudeRulesBlocked, claudeRulesReason)
			} else if isTracked(claudeRuleDest) {
				b.add(Action{Kind: ActionSkipTracked, Path: claudeRuleDest, Target: wsAgents, Reason: "tracked in Git"}, operation{kind: opNone})
				keptManifest, err := b.planPruneTrackedClaudeRuleManifest(ws.ID, claudeRuleDest)
				if err != nil {
					return err
				}
				willKeepClaudeRulesManifest = keptManifest
			} else {
				wsData, err := os.ReadFile(wsAgents)
				if err != nil {
					return fmt.Errorf("read workspace AGENTS.md %s: %w", wsAgents, err)
				}
				active, manifestNeeded, err := b.planClaudeSideRule(ws.ID, claudeRuleDest, wsData)
				if err != nil {
					return err
				}
				recordManaged(claudeRuleDest, active)
				willKeepClaudeRulesManifest = manifestNeeded
			}
		} else {
			ok := b.planCodeRootSymlink(claudeDest, wsAgents, "workspace CLAUDE.md")
			recordManaged(claudeDest, ok)
			if claudeRulesBlocked == "" {
				if !isTracked(claudeRuleDest) {
					kept, manifestNeeded, err := b.planStaleClaudeSideRuleRemove(ws.ID, claudeRuleDest)
					if err != nil {
						return err
					}
					if kept {
						recordManaged(claudeRuleDest, true)
					}
					willKeepClaudeRulesManifest = manifestNeeded
				} else {
					keptManifest, err := b.planPruneTrackedClaudeRuleManifest(ws.ID, claudeRuleDest)
					if err != nil {
						return err
					}
					willKeepClaudeRulesManifest = keptManifest
				}
			}
		}
	}
	if willKeepClaudeRulesManifest && claudeRulesBlocked == "" {
		manifestPath := filepath.Join(rulesDir, harness.ClaudeRuleMarkerName)
		recordManaged(manifestPath, true)
	}

	// 3. Optional AGENTS.local.md and CLAUDE.local.md links.
	localInfo, localErr := os.Stat(ws.LocalRules)
	localExists := localErr == nil && localInfo.Mode().IsRegular()
	needAgentsLocal := antigravityEnabled || codexEnabled || enabled["cursor"] || enabled["pi"]
	if needAgentsLocal {
		if isTracked(agentsLocalDest) {
			if localExists {
				b.add(Action{Kind: ActionSkipTracked, Path: agentsLocalDest, Target: ws.LocalRules, Reason: "tracked in Git"}, operation{kind: opNone})
			}
		} else if localExists {
			ok := b.planCodeRootSymlink(agentsLocalDest, ws.LocalRules, "workspace local rules")
			recordManaged(agentsLocalDest, ok)
		} else {
			b.planStaleManagedSymlinkRemove(agentsLocalDest, ws.LocalRules, "prune dangling AGENTS.local.md")
		}
	}
	if claudeEnabled {
		if isTracked(claudeLocalDest) {
			if localExists {
				b.add(Action{Kind: ActionSkipTracked, Path: claudeLocalDest, Target: ws.LocalRules, Reason: "tracked in Git"}, operation{kind: opNone})
			}
		} else if localExists {
			ok := b.planCodeRootSymlink(claudeLocalDest, ws.LocalRules, "claude local rules")
			recordManaged(claudeLocalDest, ok)
		} else {
			b.planStaleManagedSymlinkRemove(claudeLocalDest, ws.LocalRules, "prune dangling CLAUDE.local.md")
		}
	}

	// 4. .agents/workspace link.
	if agentsBlocked != "" {
		reportParentConflict(agentsBlocked, agentsReason)
	} else if isTracked(wsLinkDest) {
		b.add(Action{Kind: ActionSkipTracked, Path: wsLinkDest, Target: ws.Path, Reason: "tracked in Git"}, operation{kind: opNone})
	} else {
		ok := b.planCodeRootSymlink(wsLinkDest, ws.Path, "workspace root link")
		recordManaged(wsLinkDest, ok)
	}

	// 5. Workspace skills in .claude/skills/<id>-* and .agents/skills/<id>-*.
	skills, err := harness.ListWorkspaceSkills(ws.Path, ws.ID)
	if err != nil {
		return err
	}
	wsSkillsRoot, err := fsx.CanonicalizePath(filepath.Join(ws.Path, "skills"))
	if err != nil {
		return err
	}

	if claudeEnabled {
		if claudeSkillsBlocked != "" {
			if len(skills) > 0 {
				reportParentConflict(claudeSkillsBlocked, claudeSkillsReason)
			}
		} else {
			if err := b.pruneStaleSkillSymlinks(claudeSkillsDir, wsSkillsRoot, skills, isTracked); err != nil {
				return err
			}
			for _, name := range slices.Sorted(maps.Keys(skills)) {
				dest := filepath.Join(claudeSkillsDir, name)
				if isTracked(dest) {
					b.add(Action{Kind: ActionSkipTracked, Path: dest, Target: skills[name], Reason: "tracked in Git"}, operation{kind: opNone})
					continue
				}
				ok := b.planCodeRootSymlink(dest, skills[name], "claude workspace skill")
				recordManaged(dest, ok)
			}
		}
	}

	hasManagedAgentSkillCopies := false
	if antigravityEnabled || codexEnabled {
		if agentsSkillsBlocked != "" {
			if len(skills) > 0 {
				reportParentConflict(agentsSkillsBlocked, agentsSkillsReason)
			}
		} else {
			keptStale, err := b.pruneStaleAgentSkills(agentsSkillsDir, ws.Path, wsSkillsRoot, skills, antigravityEnabled, isTracked)
			if err != nil {
				return err
			}
			managedPaths = append(managedPaths, keptStale...)
			if len(keptStale) > 0 {
				hasManagedAgentSkillCopies = true
			}

			for _, name := range slices.Sorted(maps.Keys(skills)) {
				dest := filepath.Join(agentsSkillsDir, name)
				src := skills[name]
				if isTracked(dest) {
					b.add(Action{Kind: ActionSkipTracked, Path: dest, Target: src, Reason: "tracked in Git"}, operation{kind: opNone})
					b.planPruneTrackedSkillMarker(ws.Path, dest, isTracked)
					continue
				}
				if antigravityEnabled {
					active, err := b.planManagedSkillCopy(ws.Path, name, src, dest)
					if err != nil {
						return err
					}
					if active {
						managedPaths = append(managedPaths, dest)
						hasManagedAgentSkillCopies = true
					}
				} else {
					ok, err := b.planCodexSkillSymlink(ws.Path, dest, src)
					if err != nil {
						return err
					}
					recordManaged(dest, ok)
				}
			}
		}
	}

	// 6. Accumulate Git info/exclude patterns per (workspace, excludePath) so
	// multiple roots inside the same Git repo merge into one fenced block.
	if inRepo {
		b.wsExcludesPresent[gitInfo.ExcludePath] = true
		var relPatterns []string
		for _, absPath := range managedPaths {
			canonPath, err := fsx.CanonicalizeLocation(absPath)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(gitInfo.TopLevel, canonPath)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			relPatterns = append(relPatterns, harness.EscapeExcludePath(rel))
		}
		if hasManagedAgentSkillCopies && agentsSkillsBlocked == "" {
			if rel, err := filepath.Rel(gitInfo.TopLevel, agentsSkillsDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				relPatterns = append(relPatterns, harness.EscapeExcludeDirGlob(rel, ".agentctl-*"))
			}
		}
		if willKeepClaudeRulesManifest && claudeRulesBlocked == "" {
			if rel, err := filepath.Rel(gitInfo.TopLevel, rulesDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				relPatterns = append(relPatterns, harness.EscapeExcludeDirGlob(rel, ".agentctl-tmp-*"))
			}
		}
		b.wsExcludes[gitInfo.ExcludePath] = append(b.wsExcludes[gitInfo.ExcludePath], relPatterns...)
	}

	return nil
}

func checkDirPathInsideRoot(root string, relSegments ...string) (blockedPath, reason string, err error) {
	cur := root
	for _, seg := range relSegments {
		cur = filepath.Join(cur, seg)
		info, lerr := os.Lstat(cur)
		if errors.Is(lerr, fs.ErrNotExist) {
			return "", "", nil
		}
		if lerr != nil {
			return "", "", fmt.Errorf("lstat %s: %w", cur, lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return cur, "symlinked parent directory blocks managed path", nil
		}
		if !info.IsDir() {
			return cur, "non-directory parent blocks managed path", nil
		}
	}
	return "", "", nil
}

func makeIsTrackedTree(inRepo bool, root string, tracked map[string]bool) func(string) bool {
	canonRoot, rootErr := fsx.CanonicalizePath(root)
	cleanRoot := filepath.Clean(root)
	return func(p string) bool {
		if !inRepo {
			return false
		}
		var c string
		if rootErr == nil {
			cleanP := filepath.Clean(p)
			if rel, err := filepath.Rel(cleanRoot, cleanP); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				c = filepath.Join(canonRoot, rel)
			}
		}
		if c == "" {
			var err error
			c, err = fsx.CanonicalizeLocation(p)
			if err != nil {
				return false
			}
		}
		if tracked[c] {
			return true
		}
		prefix := c + string(filepath.Separator)
		for k := range tracked {
			if strings.HasPrefix(k, prefix) {
				return true
			}
		}
		return false
	}
}

func (b *planBuilder) planPruneTrackedSkillMarker(wsPath, dest string, isTrackedTree func(string) bool) {
	info, err := os.Lstat(dest)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return
	}
	markerPath := filepath.Join(dest, harness.ManagedSkillMarkerName)
	if isTrackedTree(markerPath) {
		return
	}
	marker, managed := readSkillMarker(dest)
	if !managed || marker.Workspace != wsPath {
		return
	}
	b.add(
		Action{Kind: ActionRemove, Path: markerPath, Reason: "remove untracked marker inside tracked skill copy"},
		operation{kind: opRemoveFile, path: markerPath},
	)
}

func (b *planBuilder) planCodeRootSymlink(dest, target, reason string) bool {
	if err := b.planSymlink(dest, target, reason); err != nil {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: err.Error()}, operation{kind: opNone})
		return false
	}
	last := b.actions[len(b.actions)-1]
	return last.Kind != ActionConflict
}

func (b *planBuilder) planStaleManagedSymlinkRemove(dest, expectedTarget, reason string) {
	same, err := fsx.SameSymlinkTarget(dest, expectedTarget)
	if err != nil || !same {
		return
	}
	b.add(
		Action{Kind: ActionRemove, Path: dest, Target: expectedTarget, Reason: reason},
		operation{kind: opRemoveFile, path: dest},
	)
}

func hasClaudeRulesManifest(rulesDir string) bool {
	manifest, hasManifest, err := readClaudeRulesManifest(rulesDir)
	if err == nil {
		return hasManifest && len(manifest.Files) > 0
	}
	_, statErr := os.Lstat(filepath.Join(rulesDir, harness.ClaudeRuleMarkerName))
	return statErr == nil
}

func (b *planBuilder) planPruneTrackedClaudeRuleManifest(wsID config.WorkspaceID, dest string) (bool, error) {
	rulesDir := filepath.Dir(dest)
	manifest, hasManifest, mErr := readClaudeRulesManifest(rulesDir)
	if mErr != nil || !hasManifest {
		return hasClaudeRulesManifest(rulesDir), nil
	}
	entry, managed := manifest.Files[filepath.Base(dest)]
	if !managed || entry.Workspace != string(wsID) {
		return len(manifest.Files) > 0, nil
	}
	remaining := len(manifest.Files) > 1
	kind := ActionRemove
	if remaining {
		kind = ActionUpdate
	}
	b.add(
		Action{Kind: kind, Path: filepath.Join(rulesDir, harness.ClaudeRuleMarkerName), Reason: "remove tracked claude side rule from managed manifest"},
		operation{kind: opPruneClaudeRuleManifest, path: dest, workspaceID: wsID},
	)
	return remaining, nil
}

func (b *planBuilder) planClaudeSideRule(wsID config.WorkspaceID, dest string, wsData []byte) (active bool, manifestNeeded bool, err error) {
	rulesDir := filepath.Dir(dest)
	wantSHA := fsx.BytesSHA256(wsData)

	info, lstatErr := os.Lstat(dest)
	if errors.Is(lstatErr, fs.ErrNotExist) {
		b.add(
			Action{Kind: ActionCreate, Path: dest, Target: "workspace AGENTS.md", Reason: "claude tracked-repo side rule"},
			operation{kind: opWriteClaudeRule, path: dest, data: wsData, workspaceID: wsID, digest: wantSHA},
		)
		return true, true, nil
	}
	if lstatErr != nil {
		return false, hasClaudeRulesManifest(rulesDir), fmt.Errorf("lstat %s: %w", dest, lstatErr)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "existing non-regular claude side rule"}, operation{kind: opNone})
		return false, hasClaudeRulesManifest(rulesDir), nil
	}

	manifest, hasManifest, err := readClaudeRulesManifest(rulesDir)
	if err != nil {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: err.Error()}, operation{kind: opNone})
		return false, hasClaudeRulesManifest(rulesDir), nil
	}
	entry, managed := manifest.Files[filepath.Base(dest)]
	if !hasManifest || !managed {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "unmanaged .claude/rules file exists"}, operation{kind: opNone})
		return false, len(manifest.Files) > 0, nil
	}
	if entry.Workspace != string(wsID) {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: fmt.Sprintf("managed by another workspace (%s)", entry.Workspace)}, operation{kind: opNone})
		return false, true, nil
	}

	diskSHA, err := fsx.FileSHA256(dest)
	if err != nil {
		return false, true, err
	}
	if diskSHA == wantSHA && entry.SHA256 == wantSHA {
		b.add(Action{Kind: ActionKeep, Path: dest, Target: "workspace AGENTS.md", Reason: "claude tracked-repo side rule"}, operation{kind: opNone})
		return true, true, nil
	}
	if diskSHA != entry.SHA256 && !b.opts.Force {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "locally edited managed claude side rule (use --force to overwrite)"}, operation{kind: opNone})
		return true, true, nil
	}

	b.add(
		Action{Kind: ActionUpdate, Path: dest, Target: "workspace AGENTS.md", Reason: "update claude tracked-repo side rule"},
		operation{kind: opWriteClaudeRule, path: dest, data: wsData, workspaceID: wsID, digest: wantSHA},
	)
	return true, true, nil
}

func (b *planBuilder) planStaleClaudeSideRuleRemove(wsID config.WorkspaceID, dest string) (keptOnDisk bool, manifestNeeded bool, err error) {
	info, lstatErr := os.Lstat(dest)
	rulesDir := filepath.Dir(dest)
	manifest, hasManifest, mErr := readClaudeRulesManifest(rulesDir)
	if errors.Is(lstatErr, fs.ErrNotExist) {
		return false, hasClaudeRulesManifest(rulesDir), nil
	}
	if lstatErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, hasClaudeRulesManifest(rulesDir), nil
	}
	if mErr != nil || !hasManifest {
		return false, hasClaudeRulesManifest(rulesDir), nil
	}
	entry, managed := manifest.Files[filepath.Base(dest)]
	if !managed || entry.Workspace != string(wsID) {
		return false, len(manifest.Files) > 0, nil
	}

	diskSHA, err := fsx.FileSHA256(dest)
	if err != nil {
		return true, true, err
	}
	if diskSHA != entry.SHA256 && !b.opts.Force {
		b.add(
			Action{Kind: ActionConflict, Path: dest, Reason: "stale claude side rule was locally edited (use --force to remove)"},
			operation{kind: opNone},
		)
		return true, true, nil
	}

	remainingAfter := len(manifest.Files) > 1
	b.add(
		Action{Kind: ActionRemove, Path: dest, Reason: "remove claude side rule after CLAUDE.md became untracked"},
		operation{kind: opRemoveClaudeRule, path: dest},
	)
	return false, remainingAfter, nil
}

func (b *planBuilder) pruneStaleSkillSymlinks(skillsDir, wsSkillsRoot string, desired map[string]string, isTracked func(string) bool) error {
	entries, err := os.ReadDir(skillsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read skills dir %s: %w", skillsDir, err)
	}

	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		linkPath := filepath.Join(skillsDir, entry.Name())
		if isTracked(linkPath) {
			continue
		}
		target, err := fsx.ResolveSymlinkTarget(linkPath)
		if err != nil {
			continue
		}
		if !isInsideDir(target, wsSkillsRoot) {
			continue
		}
		if _, keep := desired[entry.Name()]; !keep {
			b.add(
				Action{Kind: ActionRemove, Path: linkPath, Reason: "stale workspace skill link"},
				operation{kind: opRemoveFile, path: linkPath},
			)
		}
	}
	return nil
}

func (b *planBuilder) pruneStaleAgentSkills(skillsDir, wsPath, wsSkillsRoot string, desired map[string]string, copiesMode bool, isTracked func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(skillsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read agent skills dir %s: %w", skillsDir, err)
	}

	var keptStale []string
	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(skillsDir, name)
		if entry.Type()&os.ModeSymlink != 0 {
			if isTracked(full) {
				continue
			}
			target, err := fsx.ResolveSymlinkTarget(full)
			if err != nil {
				continue
			}
			if isInsideDir(target, wsSkillsRoot) {
				if _, keep := desired[name]; !keep {
					b.add(Action{Kind: ActionRemove, Path: full, Reason: "stale workspace skill link"}, operation{kind: opRemoveFile, path: full})
				}
			}
			continue
		}
		if !entry.IsDir() {
			continue
		}
		if isTracked(full) {
			if _, keep := desired[name]; !keep {
				b.planPruneTrackedSkillMarker(wsPath, full, isTracked)
			}
			continue
		}
		marker, managed := readSkillMarker(full)
		if !managed || marker.Workspace != wsPath {
			continue
		}
		if _, keep := desired[name]; !keep {
			diskDigest, err := fsx.TreeSHA256(full, harness.ManagedSkillMarkerName)
			if err != nil {
				return nil, err
			}
			if diskDigest != marker.Digest && !b.opts.Force {
				b.add(
					Action{Kind: ActionConflict, Path: full, Reason: "stale managed skill copy was locally edited (use --force to remove)"},
					operation{kind: opNone},
				)
				keptStale = append(keptStale, full)
				continue
			}
			b.add(
				Action{Kind: ActionRemove, Path: full, Reason: "stale managed skill copy"},
				operation{kind: opRemoveDir, path: full},
			)
		} else if !copiesMode {
			// Transitioning from Antigravity copy mode to Codex-only symlink mode: handled when planning dest.
			continue
		}
	}
	return keptStale, nil
}

func (b *planBuilder) planManagedSkillCopy(wsPath, name, srcDir, dest string) (bool, error) {
	srcDigest, err := fsx.TreeSHA256(srcDir, harness.ManagedSkillMarkerName)
	if err != nil {
		return false, err
	}

	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		b.add(
			Action{Kind: ActionCreate, Path: dest, Target: srcDir, Reason: "managed workspace skill copy"},
			operation{kind: opCopySkillDir, path: dest, target: srcDir, wsPath: wsPath, skillName: name, digest: srcDigest},
		)
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat %s: %w", dest, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		same, err := fsx.SameSymlinkTarget(dest, srcDir)
		if err != nil || !same {
			b.add(Action{Kind: ActionConflict, Path: dest, Reason: "foreign symlink blocks managed skill copy"}, operation{kind: opNone})
			return false, nil
		}
		b.add(
			Action{Kind: ActionUpdate, Path: dest, Target: srcDir, Reason: "replace own skill symlink with managed copy"},
			operation{kind: opCopySkillDir, path: dest, target: srcDir, wsPath: wsPath, skillName: name, digest: srcDigest},
		)
		return true, nil
	}

	if !info.IsDir() {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "existing non-directory file blocks managed skill copy"}, operation{kind: opNone})
		return false, nil
	}

	marker, managed := readSkillMarker(dest)
	if !managed {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "unmanaged skill folder exists"}, operation{kind: opNone})
		return false, nil
	}
	if marker.Workspace != wsPath {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: fmt.Sprintf("skill folder managed by %s", marker.Workspace)}, operation{kind: opNone})
		return false, nil
	}

	diskDigest, err := fsx.TreeSHA256(dest, harness.ManagedSkillMarkerName)
	if err != nil {
		return false, err
	}
	if marker.Digest == srcDigest && diskDigest == srcDigest {
		b.add(Action{Kind: ActionKeep, Path: dest, Target: srcDir, Reason: "managed workspace skill copy"}, operation{kind: opNone})
		return true, nil
	}
	if diskDigest != marker.Digest && !b.opts.Force {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "locally edited managed skill copy (use --force to overwrite)"}, operation{kind: opNone})
		return true, nil
	}

	b.add(
		Action{Kind: ActionUpdate, Path: dest, Target: srcDir, Reason: "update managed workspace skill copy"},
		operation{kind: opCopySkillDir, path: dest, target: srcDir, wsPath: wsPath, skillName: name, digest: srcDigest},
	)
	return true, nil
}

func (b *planBuilder) planCodexSkillSymlink(wsPath, dest, srcDir string) (bool, error) {
	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir())) {
		return b.planCodeRootSymlink(dest, srcDir, "codex workspace skill"), nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat %s: %w", dest, err)
	}

	marker, managed := readSkillMarker(dest)
	if !managed {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "unmanaged skill folder exists"}, operation{kind: opNone})
		return false, nil
	}
	if marker.Workspace != wsPath {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: fmt.Sprintf("skill folder managed by %s", marker.Workspace)}, operation{kind: opNone})
		return false, nil
	}

	diskDigest, err := fsx.TreeSHA256(dest, harness.ManagedSkillMarkerName)
	if err != nil {
		return false, err
	}
	if diskDigest != marker.Digest && !b.opts.Force {
		b.add(Action{Kind: ActionConflict, Path: dest, Reason: "locally edited managed skill copy (use --force to replace with symlink)"}, operation{kind: opNone})
		return true, nil
	}

	b.add(
		Action{Kind: ActionUpdate, Path: dest, Target: srcDir, Reason: "replace managed skill copy with codex symlink"},
		operation{kind: opReplaceDirWithSymlink, path: dest, target: srcDir},
	)
	return true, nil
}
