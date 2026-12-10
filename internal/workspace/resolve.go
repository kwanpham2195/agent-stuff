package workspace

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

var (
	// ErrNoWorkspaceMatch indicates no registered workspace owns the target directory.
	ErrNoWorkspaceMatch = errors.New("no matching workspace")
	// ErrAmbiguousMatch indicates multiple distinct workspaces match equally well.
	ErrAmbiguousMatch = errors.New("ambiguous workspace match")
)

const (
	MatchKindWorkspaceDir = "workspace_dir"
	MatchKindCodeRoot     = "code_root"
	MatchKindExtraDir     = "extra_dir"
	MatchKindLocalRules   = "local_rules"
	MatchKindWorktree     = "worktree"
	MatchKindRemoteOnly   = "remote_only"
)

// ResolveResult describes the workspace selected for a target directory.
type ResolveResult struct {
	WorkspaceID  string       `json:"workspace_id"`
	WorkspaceDir string       `json:"workspace_dir"`
	MatchKind    string       `json:"match_kind"`
	MatchedRoot  string       `json:"matched_root,omitempty"`
	LocalRules   string       `json:"local_rules,omitempty"`
	Grants       GrantsStatus `json:"grants"`
}

type pathCandidate struct {
	wsID      config.WorkspaceID
	ws        config.WorkspaceConfig
	matchKind string
	priority  int
	root      string
}

// Resolve maps targetDir to a configured workspace using canonical longest-prefix
// path matching, Git worktree/submodule common-dir fallback, and normalized remote identity.
func Resolve(ctx context.Context, cfg config.Config, targetDir string) (ResolveResult, error) {
	if len(cfg.Workspaces) == 0 {
		return ResolveResult{}, ErrNoWorkspaceMatch
	}
	if targetDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return ResolveResult{}, fmt.Errorf("determine working directory: %w", err)
		}
		targetDir = wd
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return ResolveResult{}, fmt.Errorf("resolve absolute path for %q: %w", targetDir, err)
	}
	canonTarget, err := fsx.CanonicalizePath(absTarget)
	if err != nil {
		return ResolveResult{}, fmt.Errorf("canonicalize path %q: %w", absTarget, err)
	}

	candidates := collectPathCandidates(cfg)

	// Step 1: canonical longest-prefix match against registered roots.
	if res, matched, err := matchBestPrefix(canonTarget, candidates, ""); err != nil {
		return ResolveResult{}, err
	} else if matched {
		return res, nil
	}

	// Step 2: Git worktree / submodule fallback via git common-dir.
	repoInfo, inRepo, err := gitx.RepoInfo(ctx, canonTarget)
	if err != nil {
		return ResolveResult{}, fmt.Errorf("inspect git repository at %q: %w", canonTarget, err)
	}
	if !inRepo {
		return ResolveResult{}, ErrNoWorkspaceMatch
	}

	if res, matched, err := matchWorktree(ctx, canonTarget, repoInfo, candidates); err != nil {
		return ResolveResult{}, err
	} else if matched {
		return res, nil
	}

	// Step 3: Remote identity + ~/.ssh/config alias fallback.
	return matchRemoteIdentity(ctx, cfg, canonTarget, repoInfo.TopLevel)
}

func collectPathCandidates(cfg config.Config) []pathCandidate {
	ids := slices.Sorted(maps.Keys(cfg.Workspaces))
	canonHome := canonicalOrClean(cfg.HomeDir)
	canonAgentHome := canonicalOrClean(cfg.AgentHome)

	var out []pathCandidate
	for _, id := range ids {
		ws := cfg.Workspaces[id]
		if root := canonicalOrClean(ws.Path); root != "" {
			out = append(out, pathCandidate{
				wsID:      id,
				ws:        ws,
				matchKind: MatchKindWorkspaceDir,
				priority:  4,
				root:      root,
			})
		}
		for _, cr := range ws.CodeRoots {
			if root := canonicalOrClean(cr); root != "" {
				out = append(out, pathCandidate{
					wsID:      id,
					ws:        ws,
					matchKind: MatchKindCodeRoot,
					priority:  3,
					root:      root,
				})
			}
		}
		for _, ed := range ws.ExtraDirs {
			if root := canonicalOrClean(ed); root != "" {
				out = append(out, pathCandidate{
					wsID:      id,
					ws:        ws,
					matchKind: MatchKindExtraDir,
					priority:  2,
					root:      root,
				})
			}
		}
		seenLocal := make(map[string]bool)
		addLocalCandidate := func(p string) {
			if p == "" || seenLocal[p] {
				return
			}
			seenLocal[p] = true
			out = append(out, pathCandidate{
				wsID:      id,
				ws:        ws,
				matchKind: MatchKindLocalRules,
				priority:  1,
				root:      p,
			})
		}
		if defaultLocalDir := canonicalOrClean(filepath.Join(cfg.AgentHome, "local", string(id))); defaultLocalDir != "" &&
			defaultLocalDir != "/" && defaultLocalDir != canonHome && defaultLocalDir != canonAgentHome {
			addLocalCandidate(defaultLocalDir)
		}
		if ws.LocalRules != "" {
			canonRules := canonicalOrClean(ws.LocalRules)
			if !ws.LocalRulesExplicit {
				localDir := filepath.Dir(canonRules)
				// Guard against matching shared top-level roots if local_rules sits directly in $HOME or $AGENT_HOME.
				if localDir != "" && localDir != "/" && localDir != canonHome && localDir != canonAgentHome {
					addLocalCandidate(localDir)
				}
			}
			// Always allow resolving the local rules file path itself if passed directly.
			addLocalCandidate(canonRules)
		}
	}
	return out
}

func matchBestPrefix(target string, candidates []pathCandidate, overrideMatchKind string) (ResolveResult, bool, error) {
	bestLen := -1
	var best []pathCandidate
	for _, c := range candidates {
		if !hasPathPrefix(target, c.root) {
			continue
		}
		n := len(c.root)
		if n > bestLen {
			bestLen = n
			best = []pathCandidate{c}
		} else if n == bestLen {
			best = append(best, c)
		}
	}
	if len(best) == 0 {
		return ResolveResult{}, false, nil
	}
	picked, err := pickSingleWorkspace(best)
	if err != nil {
		return ResolveResult{}, false, err
	}
	matchKind := picked.matchKind
	if overrideMatchKind != "" {
		matchKind = overrideMatchKind
	}
	return makeResolveResult(picked.ws, matchKind, picked.root), true, nil
}

func matchWorktree(ctx context.Context, canonTarget string, info gitx.Info, candidates []pathCandidate) (ResolveResult, bool, error) {
	if info.CommonDir == "" {
		return ResolveResult{}, false, nil
	}
	var gitCandidates []pathCandidate
	for _, c := range candidates {
		if c.matchKind == MatchKindLocalRules {
			continue
		}
		gitCandidates = append(gitCandidates, c)
	}
	if mainCheckout := mainCheckoutFromCommonDir(info.CommonDir); mainCheckout != "" {
		if info.TopLevel != "" && canonTarget != "" {
			if rel, err := filepath.Rel(info.TopLevel, canonTarget); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				if res, matched, err := matchBestPrefix(filepath.Join(mainCheckout, rel), gitCandidates, MatchKindWorktree); err != nil {
					return ResolveResult{}, false, err
				} else if matched {
					return res, true, nil
				}
			}
		}
		if res, matched, err := matchBestPrefix(mainCheckout, gitCandidates, MatchKindWorktree); err != nil {
			return ResolveResult{}, false, err
		} else if matched {
			return res, true, nil
		}
	}

	// Fallback for sibling linked worktrees when the registered code root is itself a linked worktree.
	var matches []pathCandidate
	for _, c := range gitCandidates {
		rootInfo, ok, err := gitx.RepoInfo(ctx, c.root)
		if err != nil || !ok {
			continue
		}
		if rootInfo.CommonDir == info.CommonDir {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return ResolveResult{}, false, nil
	}
	picked, err := pickSingleWorkspace(matches)
	if err != nil {
		return ResolveResult{}, false, err
	}
	return makeResolveResult(picked.ws, MatchKindWorktree, picked.root), true, nil
}

func mainCheckoutFromCommonDir(commonDir string) string {
	clean := filepath.Clean(commonDir)
	if filepath.Base(clean) == ".git" {
		return filepath.Dir(clean)
	}
	slashed := filepath.ToSlash(clean)
	if idx := strings.LastIndex(slashed, "/.git/modules/"); idx >= 0 {
		return filepath.FromSlash(slashed[:idx])
	}
	return clean
}

func matchRemoteIdentity(ctx context.Context, cfg config.Config, targetDir, topLevel string) (ResolveResult, error) {
	repoDir := topLevel
	if repoDir == "" {
		repoDir = targetDir
	}
	aliases := parseSSHConfigAliases(cfg.HomeDir)

	wsRemotes := collectWorkspaceRemoteIDs(cfg, aliases)
	if len(wsRemotes) == 0 {
		return ResolveResult{}, ErrNoWorkspaceMatch
	}

	// Prefer origin when configured and matched; fall back to all other configured remotes.
	if originURL, err := gitx.Run(ctx, repoDir, "remote", "get-url", "origin"); err == nil {
		if originID := NormalizeRemoteID(originURL, aliases); originID != "" {
			if res, matched, err := matchNormalizedRemote(cfg, originID, wsRemotes); err != nil {
				return ResolveResult{}, err
			} else if matched {
				return res, nil
			}
		}
	}

	remoteNamesRaw, err := gitx.Run(ctx, repoDir, "remote")
	if err != nil {
		return ResolveResult{}, ErrNoWorkspaceMatch
	}
	var matchedWS []config.WorkspaceID
	matchedID := ""
	seenWS := make(map[config.WorkspaceID]bool)
	seenRemotes := make(map[string]bool)

	for name := range strings.SplitSeq(remoteNamesRaw, "\n") {
		name = strings.TrimSpace(name)
		if name == "" || name == "origin" {
			continue
		}
		rawURL, err := gitx.Run(ctx, repoDir, "remote", "get-url", name)
		if err != nil {
			continue
		}
		norm := NormalizeRemoteID(rawURL, aliases)
		if norm == "" || seenRemotes[norm] {
			continue
		}
		seenRemotes[norm] = true
		for _, id := range wsRemotes[norm] {
			if !seenWS[id] {
				seenWS[id] = true
				matchedWS = append(matchedWS, id)
				matchedID = norm
			}
		}
	}

	if len(matchedWS) == 0 {
		return ResolveResult{}, ErrNoWorkspaceMatch
	}
	if len(matchedWS) > 1 {
		slices.Sort(matchedWS)
		return ResolveResult{}, fmt.Errorf("%w: workspaces %v all match remote", ErrAmbiguousMatch, matchedWS)
	}
	return makeResolveResult(cfg.Workspaces[matchedWS[0]], MatchKindRemoteOnly, matchedID), nil
}

func matchNormalizedRemote(cfg config.Config, remoteID string, wsRemotes map[string][]config.WorkspaceID) (ResolveResult, bool, error) {
	ids := wsRemotes[remoteID]
	if len(ids) == 0 {
		return ResolveResult{}, false, nil
	}
	if len(ids) > 1 {
		return ResolveResult{}, false, fmt.Errorf("%w: workspaces %v all match remote %s", ErrAmbiguousMatch, ids, remoteID)
	}
	return makeResolveResult(cfg.Workspaces[ids[0]], MatchKindRemoteOnly, remoteID), true, nil
}

func collectWorkspaceRemoteIDs(cfg config.Config, aliases map[string]string) map[string][]config.WorkspaceID {
	out := make(map[string][]config.WorkspaceID)
	for _, id := range slices.Sorted(maps.Keys(cfg.Workspaces)) {
		ws := cfg.Workspaces[id]
		seenForWS := make(map[string]bool)
		add := func(raw string) {
			norm := NormalizeRemoteID(raw, aliases)
			if norm == "" || seenForWS[norm] {
				return
			}
			seenForWS[norm] = true
			out[norm] = append(out[norm], id)
		}
		for _, rid := range ws.RepoIDs {
			add(rid)
		}
		if ws.Remote != "" {
			add(ws.Remote)
		}
	}
	return out
}

func pickSingleWorkspace(candidates []pathCandidate) (pathCandidate, error) {
	best := candidates[0]
	var distinctIDs []config.WorkspaceID
	seen := make(map[config.WorkspaceID]bool)
	for _, c := range candidates {
		if !seen[c.wsID] {
			seen[c.wsID] = true
			distinctIDs = append(distinctIDs, c.wsID)
		}
		if c.wsID == best.wsID && c.priority > best.priority {
			best = c
		}
	}
	if len(distinctIDs) > 1 {
		slices.Sort(distinctIDs)
		return pathCandidate{}, fmt.Errorf("%w: workspaces %v share path %s", ErrAmbiguousMatch, distinctIDs, best.root)
	}
	return best, nil
}

func makeResolveResult(ws config.WorkspaceConfig, matchKind, matchedRoot string) ResolveResult {
	return ResolveResult{
		WorkspaceID:  string(ws.ID),
		WorkspaceDir: ws.Path,
		MatchKind:    matchKind,
		MatchedRoot:  matchedRoot,
		LocalRules:   ws.LocalRules,
		Grants: GrantsStatus{
			PushContext: ws.Grants.PushContext,
			IssueTarget: ws.Grants.IssueTarget,
		},
	}
}

func canonicalOrClean(p string) string {
	if p == "" {
		return ""
	}
	if canon, err := fsx.CanonicalizePath(p); err == nil {
		return canon
	}
	return filepath.Clean(p)
}

func hasPathPrefix(target, root string) bool {
	if root == "" {
		return false
	}
	if root == "/" {
		return strings.HasPrefix(target, "/")
	}
	return target == root || strings.HasPrefix(target, root+string(filepath.Separator))
}

// NormalizeRemoteID canonicalizes Git remote URLs and repo IDs (SSH SCP syntax,
// ssh://, https://, git://, or host/owner/repo) and resolves ~/.ssh/config Host aliases.
func NormalizeRemoteID(raw string, sshAliases map[string]string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	var host, repoPath string

	switch {
	case strings.Contains(s, "://"):
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		if u.Scheme == "file" {
			return normalizeLocalRepoPath(u.Path)
		}
		host = u.Hostname()
		repoPath = u.Path
	case strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "~/"):
		return normalizeLocalRepoPath(s)
	default:
		colon := strings.IndexByte(s, ':')
		slash := strings.IndexByte(s, '/')
		if colon > 0 && (slash == -1 || colon < slash) {
			// SCP-like syntax: [user@]host:org/repo(.git)
			host = s[:colon]
			repoPath = s[colon+1:]
		} else if slash > 0 {
			// Normalized ID or host/owner/repo
			host = s[:slash]
			repoPath = s[slash+1:]
		} else {
			return ""
		}
	}

	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	if mapped, ok := sshAliases[host]; ok && mapped != "" {
		host = strings.ToLower(mapped)
	}

	repoPath = normalizeRepoPath(repoPath)
	if repoPath == "" {
		return ""
	}
	return host + "/" + strings.ToLower(repoPath)
}

func trimGitSuffixFold(p string) string {
	if len(p) >= 4 && strings.EqualFold(p[len(p)-4:], ".git") {
		return p[:len(p)-4]
	}
	return p
}

func normalizeRepoPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimLeft(p, "/")
	p = strings.TrimRight(p, "/")
	p = trimGitSuffixFold(p)
	p = strings.TrimRight(p, "/")
	return p
}

func normalizeLocalRepoPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimRight(p, "/")
	p = trimGitSuffixFold(p)
	p = strings.TrimRight(p, "/")
	if p == "" {
		return ""
	}
	return canonicalOrClean(p)
}

func parseSSHConfigAliases(homeDir string) map[string]string {
	if homeDir == "" {
		return nil
	}
	sshDir := filepath.Join(homeDir, ".ssh")
	rootCfg := filepath.Join(sshDir, "config")
	aliases := make(map[string]string)
	visited := make(map[string]bool)
	parseSSHConfigFile(rootCfg, homeDir, sshDir, aliases, visited, 0)
	return aliases
}

func parseSSHConfigFile(path, homeDir, sshDir string, aliases map[string]string, visited map[string]bool, depth int) {
	if depth > 3 {
		return
	}
	clean := canonicalOrClean(path)
	if clean == "" || visited[clean] {
		return
	}
	visited[clean] = true

	data, err := os.ReadFile(clean)
	if err != nil {
		return
	}

	var activeAliases []string
	inMatch := false
	for rawLine := range strings.SplitSeq(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
			if line == "" {
				continue
			}
		}
		key, val := splitSSHDirective(line)
		if key == "" || val == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			inMatch = false
			activeAliases = activeAliases[:0]
			for tok := range strings.FieldsSeq(val) {
				tok = strings.Trim(tok, `"'`)
				if tok == "" || strings.ContainsAny(tok, "*?!") {
					continue
				}
				activeAliases = append(activeAliases, strings.ToLower(tok))
			}
		case "match":
			inMatch = true
			activeAliases = activeAliases[:0]
		case "hostname":
			if inMatch || len(activeAliases) == 0 {
				continue
			}
			target := strings.Trim(strings.Fields(val)[0], `"'`)
			if target == "" || strings.Contains(target, "%") || strings.EqualFold(target, "none") {
				continue
			}
			for _, alias := range activeAliases {
				if _, exists := aliases[alias]; !exists {
					aliases[alias] = strings.ToLower(target)
				}
			}
		case "include":
			for pat := range strings.FieldsSeq(val) {
				pat = strings.Trim(pat, `"'`)
				if pat == "" {
					continue
				}
				expanded := pat
				if strings.HasPrefix(pat, "~/") {
					expanded = filepath.Join(homeDir, strings.TrimPrefix(pat, "~/"))
				} else if !filepath.IsAbs(pat) {
					expanded = filepath.Join(sshDir, pat)
				}
				matches, err := filepath.Glob(expanded)
				if err != nil {
					continue
				}
				slices.Sort(matches)
				for _, m := range matches {
					parseSSHConfigFile(m, homeDir, sshDir, aliases, visited, depth+1)
				}
			}
		}
	}
}

func splitSSHDirective(line string) (string, string) {
	// OpenSSH allows either whitespace or optional '=' between keyword and arguments.
	i := strings.IndexAny(line, " \t=")
	if i <= 0 {
		return "", ""
	}
	key := strings.TrimSpace(line[:i])
	rest := strings.TrimSpace(line[i+1:])
	rest = strings.TrimLeft(rest, "= \t")
	return key, rest
}
