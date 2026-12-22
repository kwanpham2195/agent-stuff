// Package source synchronizes shared public agent-stuff files into $AGENT_HOME
// via a Git clone cache outside $AGENT_HOME and two-phase .agentctl-state.json
// ownership tracking.
package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

const stateFileName = ".agentctl-state.json"

// ErrCollision reports destination collisions with unmanaged files or directories.
var ErrCollision = errors.New("destination collision")

// CollisionError lists colliding paths blocking a source sync.
type CollisionError struct {
	Paths []string
}

func (e *CollisionError) Error() string {
	return fmt.Sprintf("%s: %s", ErrCollision, strings.Join(e.Paths, ", "))
}

func (e *CollisionError) Unwrap() error {
	return ErrCollision
}

// State records the files owned by agentctl under $AGENT_HOME.
type State struct {
	Version    int                  `json:"version"`
	SourceRepo string               `json:"source_repo"`
	CommitSHA  string               `json:"commit_sha"`
	Owned      map[string]OwnedFile `json:"owned"`
}

// OwnedFile stores expected mode and digest for one synced public file.
type OwnedFile struct {
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
}

// SyncOptions configures a setup or update sync into AgentHome.
type SyncOptions struct {
	CacheDir   string
	AgentHome  string
	SourceRepo string
	PinnedRef  string
}

// SyncResult summarizes changes applied during Sync.
type SyncResult struct {
	CommitSHA string
	Written   int
	Removed   int
	Unchanged int
}

var syncedRoots = []string{
	"AGENTS.md",
	"model-policy.yaml",
	"context/templates",
	"scripts/find-sessions.py",
	"skills",
}

// StatePath returns the path to .agentctl-state.json under agentHome.
func StatePath(agentHome string) string {
	return filepath.Join(agentHome, stateFileName)
}

// DefaultCacheDir returns $XDG_CACHE_HOME/agentctl (or OS equivalent via os.UserCacheDir).
func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache directory: %w", err)
	}
	return filepath.Join(base, "agentctl"), nil
}

// RepoCacheDir returns the bare clone of sourceRepo under cacheBase.
func RepoCacheDir(cacheBase, sourceRepo string) string {
	sum := sha256.Sum256([]byte(sourceRepo))
	return filepath.Join(cacheBase, "repos", hex.EncodeToString(sum[:8]))
}

// LoadState loads .agentctl-state.json under agentHome when present.
func LoadState(agentHome string) (State, bool, error) {
	path := StatePath(agentHome)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Version: 1, Owned: make(map[string]OwnedFile)}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, false, fmt.Errorf("parse %s: %w", path, err)
	}
	if st.Owned == nil {
		st.Owned = make(map[string]OwnedFile)
	}
	return st, true, nil
}

// Sync fetches pinnedRef from sourceRepo into a bare cache under CacheDir and
// synchronizes public files into AgentHome with two-phase manifest writes.
func Sync(ctx context.Context, opts SyncOptions) (SyncResult, error) {
	if opts.AgentHome == "" || opts.SourceRepo == "" || opts.PinnedRef == "" {
		return SyncResult{}, errors.New("agentHome, sourceRepo, and pinnedRef are required")
	}
	cacheBase := opts.CacheDir
	if cacheBase == "" {
		var err error
		cacheBase, err = DefaultCacheDir()
		if err != nil {
			return SyncResult{}, err
		}
	}
	repoCache := RepoCacheDir(cacheBase, opts.SourceRepo)

	commitSHA, err := gitx.EnsureBareCache(ctx, opts.SourceRepo, repoCache, opts.PinnedRef)
	if err != nil {
		return SyncResult{}, err
	}

	entries, err := gitx.ListTree(ctx, repoCache, commitSHA, syncedRoots...)
	if err != nil {
		return SyncResult{}, fmt.Errorf("list upstream tree at %s: %w", commitSHA, err)
	}

	type desiredEntry struct {
		tree gitx.TreeEntry
		mode fs.FileMode
	}
	desiredList := make([]desiredEntry, 0, len(entries))
	blobSHAs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type != "blob" {
			continue
		}
		if shouldIgnoreRelative(e.Path) {
			continue
		}
		mode, err := targetFileMode(e)
		if err != nil {
			return SyncResult{}, err
		}
		desiredList = append(desiredList, desiredEntry{tree: e, mode: mode})
		blobSHAs = append(blobSHAs, e.SHA)
	}

	blobs, err := gitx.ReadBlobs(ctx, repoCache, blobSHAs)
	if err != nil {
		return SyncResult{}, fmt.Errorf("read upstream blobs: %w", err)
	}

	newOwned := make(map[string]OwnedFile, len(desiredList))
	desiredBytes := make(map[string][]byte, len(desiredList))
	desiredModes := make(map[string]fs.FileMode, len(desiredList))
	for _, item := range desiredList {
		data, ok := blobs[item.tree.SHA]
		if !ok {
			return SyncResult{}, fmt.Errorf("missing blob %s for %s", item.tree.SHA, item.tree.Path)
		}
		newOwned[item.tree.Path] = OwnedFile{
			Mode:   fmt.Sprintf("%04o", item.mode),
			SHA256: fsx.BytesSHA256(data),
		}
		desiredBytes[item.tree.Path] = data
		desiredModes[item.tree.Path] = item.mode
	}

	state, _, err := LoadState(opts.AgentHome)
	if err != nil {
		return SyncResult{}, err
	}
	oldOwned := state.Owned

	collisions, err := checkPreflightCollisions(opts.AgentHome, oldOwned, newOwned)
	if err != nil {
		return SyncResult{}, err
	}
	if len(collisions) > 0 {
		return SyncResult{}, &CollisionError{Paths: collisions}
	}

	if err := os.MkdirAll(opts.AgentHome, 0o755); err != nil {
		return SyncResult{}, fmt.Errorf("create agent home %s: %w", opts.AgentHome, err)
	}

	// Phase 1: persist oldOwned union newOwned so crash recovery knows every file in flight.
	unionOwned := make(map[string]OwnedFile, len(oldOwned)+len(newOwned))
	maps.Copy(unionOwned, oldOwned)
	maps.Copy(unionOwned, newOwned)
	phase1 := State{
		Version:    1,
		SourceRepo: opts.SourceRepo,
		CommitSHA:  state.CommitSHA,
		Owned:      unionOwned,
	}
	if err := writeStateAtomic(opts.AgentHome, phase1); err != nil {
		return SyncResult{}, err
	}

	// Phase 2: apply additions, updates, mode fixes, and remove stale owned files.
	var res SyncResult
	res.CommitSHA = commitSHA

	for _, rel := range slices.Sorted(maps.Keys(newOwned)) {
		dest := filepath.Join(opts.AgentHome, filepath.FromSlash(rel))
		wantData := desiredBytes[rel]
		wantMode := desiredModes[rel]
		wantSHA := newOwned[rel].SHA256

		unchanged, err := fileMatchesExact(dest, wantSHA, wantMode)
		if err != nil {
			return SyncResult{}, err
		}
		if unchanged {
			res.Unchanged++
			continue
		}
		if err := fsx.WriteFileAtomic(dest, wantData, wantMode); err != nil {
			return SyncResult{}, err
		}
		res.Written++
	}

	for _, rel := range slices.Sorted(maps.Keys(oldOwned)) {
		if _, keep := newOwned[rel]; keep {
			continue
		}
		if err := removeOwnedFile(opts.AgentHome, rel); err != nil {
			return SyncResult{}, err
		}
		dest := filepath.Join(opts.AgentHome, filepath.FromSlash(rel))
		pruneEmptyParents(filepath.Dir(dest), opts.AgentHome)
		res.Removed++
	}

	// Phase 3: commit final newOwned state and resolved commit SHA.
	finalState := State{
		Version:    1,
		SourceRepo: opts.SourceRepo,
		CommitSHA:  commitSHA,
		Owned:      newOwned,
	}
	if err := writeStateAtomic(opts.AgentHome, finalState); err != nil {
		return SyncResult{}, err
	}
	return res, nil
}

// DetectCollisions inspects existing state.Owned paths under agentHome
// for symlink tampering or unmanaged files injected inside public skill folders.
func DetectCollisions(agentHome string) ([]string, error) {
	state, ok, err := LoadState(agentHome)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	var collisions []string
	seen := make(map[string]struct{})
	addCollision := func(path string) {
		if _, dup := seen[path]; dup {
			return
		}
		seen[path] = struct{}{}
		collisions = append(collisions, path)
	}

	ancestorCache := make(map[string]ancestorState)
	for _, rel := range slices.Sorted(maps.Keys(state.Owned)) {
		blocked, allExist, err := checkAncestorSegments(agentHome, rel, ancestorCache)
		if err != nil {
			return nil, err
		}
		if blocked != "" {
			addCollision(blocked)
			continue
		}
		if !allExist {
			continue
		}
		dest := filepath.Join(agentHome, filepath.FromSlash(rel))
		info, err := os.Lstat(dest)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("lstat %s: %w", dest, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			addCollision(dest)
		}
	}

	bundleCollisions, err := checkSkillBundleCollisions(agentHome, state.Owned, state.Owned, ancestorCache)
	if err != nil {
		return nil, err
	}
	for _, c := range bundleCollisions {
		addCollision(c)
	}
	slices.Sort(collisions)
	return collisions, nil
}

type ancestorState uint8

const (
	ancestorUnknown ancestorState = iota
	ancestorDir
	ancestorMissing
	ancestorBlocked
)

func checkAncestorSegments(agentHome, rel string, cache map[string]ancestorState) (blockedPath string, allExist bool, err error) {
	parts := strings.Split(rel, "/")
	cur := agentHome
	for i := range len(parts) - 1 {
		cur = filepath.Join(cur, parts[i])
		if state := cache[cur]; state != ancestorUnknown {
			switch state {
			case ancestorBlocked:
				return cur, false, nil
			case ancestorMissing:
				return "", false, nil
			case ancestorDir:
				continue
			}
		}
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			cache[cur] = ancestorMissing
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("lstat parent %s: %w", cur, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			cache[cur] = ancestorBlocked
			return cur, false, nil
		}
		cache[cur] = ancestorDir
	}
	return "", true, nil
}

func checkPreflightCollisions(agentHome string, oldOwned, newOwned map[string]OwnedFile) ([]string, error) {
	var collisions []string
	seen := make(map[string]struct{})
	addCollision := func(path string) {
		if _, dup := seen[path]; dup {
			return
		}
		seen[path] = struct{}{}
		collisions = append(collisions, path)
	}

	ancestorCache := make(map[string]ancestorState)
	for _, rel := range slices.Sorted(maps.Keys(newOwned)) {
		blocked, allExist, err := checkAncestorSegments(agentHome, rel, ancestorCache)
		if err != nil {
			return nil, err
		}
		if blocked != "" {
			addCollision(blocked)
			continue
		}
		if !allExist {
			continue
		}

		dest := filepath.Join(agentHome, filepath.FromSlash(rel))
		info, err := os.Lstat(dest)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("lstat %s: %w", dest, err)
		}
		if _, wasOwned := oldOwned[rel]; !wasOwned {
			addCollision(dest)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			addCollision(dest)
		}
	}

	for _, rel := range slices.Sorted(maps.Keys(oldOwned)) {
		if _, keep := newOwned[rel]; keep {
			continue
		}
		blocked, allExist, err := checkAncestorSegments(agentHome, rel, ancestorCache)
		if err != nil {
			return nil, err
		}
		if blocked != "" {
			addCollision(blocked)
			continue
		}
		if !allExist {
			continue
		}

		dest := filepath.Join(agentHome, filepath.FromSlash(rel))
		info, err := os.Lstat(dest)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("lstat %s: %w", dest, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			addCollision(dest)
		}
	}

	bundleCollisions, err := checkSkillBundleCollisions(agentHome, oldOwned, newOwned, ancestorCache)
	if err != nil {
		return nil, err
	}
	for _, c := range bundleCollisions {
		addCollision(c)
	}

	slices.Sort(collisions)
	return collisions, nil
}

func checkSkillBundleCollisions(agentHome string, oldOwned, targetOwned map[string]OwnedFile, ancestorCache map[string]ancestorState) ([]string, error) {
	skillNames := make(map[string]struct{})
	for rel := range targetOwned {
		rest, ok := strings.CutPrefix(rel, "skills/")
		if !ok {
			continue
		}
		name, fileRel, ok := strings.Cut(rest, "/")
		if !ok || fileRel != "SKILL.md" {
			continue
		}
		skillNames[name] = struct{}{}
	}
	if len(skillNames) == 0 {
		return nil, nil
	}

	if ancestorCache == nil {
		ancestorCache = make(map[string]ancestorState)
	}
	blocked, allExist, err := checkAncestorSegments(agentHome, "skills/SKILL.md", ancestorCache)
	if err != nil {
		return nil, err
	}
	if blocked != "" {
		return []string{blocked}, nil
	}
	if !allExist {
		return nil, nil
	}

	var collisions []string
	for _, name := range slices.Sorted(maps.Keys(skillNames)) {
		bundleDir := filepath.Join(agentHome, "skills", name)
		info, err := os.Lstat(bundleDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("lstat skill dir %s: %w", bundleDir, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			collisions = append(collisions, bundleDir)
			continue
		}

		err = filepath.WalkDir(bundleDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			relFromHome, err := filepath.Rel(agentHome, path)
			if err != nil {
				return err
			}
			rel := filepath.ToSlash(relFromHome)
			if shouldIgnoreRelative(rel) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if _, owned := oldOwned[rel]; !owned {
				collisions = append(collisions, path)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk skill dir %s: %w", bundleDir, err)
		}
	}
	return collisions, nil
}

func shouldIgnoreRelative(rel string) bool {
	for part := range strings.SplitSeq(rel, "/") {
		if part == "__pycache__" || part == ".DS_Store" {
			return true
		}
	}
	return false
}

func targetFileMode(entry gitx.TreeEntry) (fs.FileMode, error) {
	switch entry.Mode {
	case "120000":
		return 0, fmt.Errorf("upstream synced path %s cannot be a symlink", entry.Path)
	case "100755":
		return 0o555, nil
	case "100644":
		if entry.Path == "scripts/find-sessions.py" {
			return 0o555, nil
		}
		return 0o444, nil
	default:
		return 0, fmt.Errorf("unsupported git mode %s at %s", entry.Mode, entry.Path)
	}
}

func fileMatchesExact(path, wantSHA string, wantMode fs.FileMode) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, fmt.Errorf("expected regular file at %s", path)
	}
	gotSHA, err := fsx.FileSHA256(path)
	if err != nil {
		return false, err
	}
	if gotSHA != wantSHA {
		return false, nil
	}
	if info.Mode().Perm() != wantMode {
		return false, nil
	}
	return true, nil
}

func removeOwnedFile(agentHome, rel string) error {
	blocked, allExist, err := checkAncestorSegments(agentHome, rel, map[string]ancestorState{})
	if err != nil {
		return err
	}
	if blocked != "" {
		return &CollisionError{Paths: []string{blocked}}
	}
	if !allExist {
		return nil
	}
	path := filepath.Join(agentHome, filepath.FromSlash(rel))
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lstat %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return &CollisionError{Paths: []string{path}}
	}
	if info.Mode().Perm()&0o200 == 0 {
		_ = os.Chmod(path, info.Mode().Perm()|0o200)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func pruneEmptyParents(dir, stopAt string) {
	if dir == stopAt || !strings.HasPrefix(dir, stopAt+string(filepath.Separator)) {
		return
	}
	rel, err := filepath.Rel(stopAt, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	cur := stopAt
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return
		}
	}

	for dir != stopAt && strings.HasPrefix(dir, stopAt+string(filepath.Separator)) {
		info, err := os.Lstat(dir)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func writeStateAtomic(agentHome string, st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')
	return fsx.WriteFileAtomic(StatePath(agentHome), data, 0o644)
}
