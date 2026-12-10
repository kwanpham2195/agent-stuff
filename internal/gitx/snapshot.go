package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

const defaultMaxLoadBytes int64 = 16 << 20 // 16 MiB

var oidHexPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// SnapshotMode identifies how a Snapshot was collected.
type SnapshotMode string

const (
	SnapshotStaged SnapshotMode = "staged"
	SnapshotPush   SnapshotMode = "push"
	SnapshotAll    SnapshotMode = "all"
	SnapshotPaths  SnapshotMode = "paths"
)

// ChangeStatus records a Git diff status letter.
type ChangeStatus byte

const (
	StatusNone     ChangeStatus = 0
	StatusAdded    ChangeStatus = 'A'
	StatusCopied   ChangeStatus = 'C'
	StatusModified ChangeStatus = 'M'
	StatusRenamed  ChangeStatus = 'R'
	StatusType     ChangeStatus = 'T'
	StatusUnmerged ChangeStatus = 'U'
	StatusUnknown  ChangeStatus = 'X'
	StatusBroken   ChangeStatus = 'B'
)

// FileEntry holds metadata and loaded contents for one file in a Snapshot.
type FileEntry struct {
	Path       string
	OldPath    string
	Status     ChangeStatus
	Mode       string
	SHA        string
	OldSHA     string
	Size       int64
	Data       []byte
	DataLoaded bool
	Unmerged   bool
}

// PushCommit holds commit metadata, changed files, and commit-scoped index/allowlist
// blobs for one outgoing commit in a pre-push check.
type PushCommit struct {
	SHA          string
	Message      string
	IndexPath    string
	IndexData    []byte
	PrivacyAllow []byte
	Changed      map[string]*FileEntry
	ChangedOrder []string
}

// Snapshot is a read-once immutable-view bundle of staged, pushed, or working-tree
// Git objects and metadata shared across all checkers.
type Snapshot struct {
	Mode          SnapshotMode
	RepoRoot      string
	HasHEAD       bool
	HeadPaths     map[string]bool
	HeadIndexPath string
	HeadIndexData []byte
	IndexEntries  map[string]*FileEntry
	Changed       map[string]*FileEntry
	ChangedOrder  []string
	Unmerged      []string
	PushCommits   []PushCommit

	maxLoadBytes int64
	dirPrefixes  map[string]bool
}

func normalizeMaxLoadBytes(limit int64) int64 {
	if limit < defaultMaxLoadBytes {
		return defaultMaxLoadBytes
	}
	return limit
}

func isZeroSHA(sha string) bool {
	return sha != "" && strings.Trim(sha, "0") == ""
}

func addPathWithPrefixes(dst map[string]bool, rel string) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		dst[strings.Join(parts[:i+1], "/")] = true
	}
}

func addDirPrefixes(dst map[string]bool, rel string) {
	parts := strings.Split(rel, "/")
	for i := 0; i < len(parts)-1; i++ {
		dst[strings.Join(parts[:i+1], "/")] = true
	}
}

func (s *Snapshot) recordDirPrefix(rel string) {
	if s.dirPrefixes == nil {
		s.dirPrefixes = make(map[string]bool)
	}
	addDirPrefixes(s.dirPrefixes, rel)
}

// LoadStagedSnapshot loads HEAD metadata, staged index entries, staged changes,
// unmerged paths, and all needed blobs in a batched `git cat-file` stream.
func LoadStagedSnapshot(ctx context.Context, repoDir string, maxLoadBytes int64) (*Snapshot, error) {
	info, ok, err := RepoInfo(ctx, repoDir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not inside a git repository", repoDir)
	}

	snap := &Snapshot{
		Mode:         SnapshotStaged,
		RepoRoot:     info.TopLevel,
		HeadPaths:    make(map[string]bool),
		IndexEntries: make(map[string]*FileEntry),
		Changed:      make(map[string]*FileEntry),
		maxLoadBytes: normalizeMaxLoadBytes(maxLoadBytes),
		dirPrefixes:  make(map[string]bool),
	}

	var headIdxSHA string
	if _, err := Run(ctx, info.TopLevel, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err == nil {
		snap.HasHEAD = true
		headTree, err := RunBytes(ctx, info.TopLevel, "ls-tree", "-r", "-z", "--name-only", "HEAD")
		if err != nil {
			return nil, err
		}
		for rec := range bytes.SplitSeq(headTree, []byte{0}) {
			if len(rec) == 0 {
				continue
			}
			addPathWithPrefixes(snap.HeadPaths, string(rec))
		}

		idxEntries, err := ListTree(ctx, info.TopLevel, "HEAD", "AGENTS.md", "index.md")
		if err != nil {
			return nil, err
		}
		snap.HeadIndexPath, headIdxSHA = pickWorkspaceIndexEntry(idxEntries)
	} else {
		var cmdErr *CommandError
		if !errors.As(err, &cmdErr) || cmdErr.ExitCode != 1 {
			return nil, err
		}
	}

	unmergedSet, err := snap.loadStageIndex(ctx)
	if err != nil {
		return nil, err
	}

	diffOut, err := RunBytes(
		ctx, info.TopLevel,
		"diff", "--cached", "--raw", "--no-abbrev", "--no-ext-diff", "-M", "-z", "--diff-filter=ACMRTUXB",
	)
	if err != nil {
		return nil, err
	}
	diffEntries, err := parseRawDiffRecords(diffOut, false)
	if err != nil {
		return nil, err
	}

	for _, e := range diffEntries {
		if e.Status == StatusUnmerged || unmergedSet[e.Path] {
			e.Unmerged = true
			unmergedSet[e.Path] = true
		}
		if _, exists := snap.Changed[e.Path]; !exists {
			snap.ChangedOrder = append(snap.ChangedOrder, e.Path)
		}
		snap.Changed[e.Path] = e
		snap.recordDirPrefix(e.Path)
	}
	slices.Sort(snap.ChangedOrder)

	for p := range unmergedSet {
		snap.Unmerged = append(snap.Unmerged, p)
	}
	slices.Sort(snap.Unmerged)

	var shas []string
	if headIdxSHA != "" {
		shas = append(shas, headIdxSHA)
	}
	for _, e := range snap.Changed {
		if e.Mode == "160000" {
			e.DataLoaded = true
			continue
		}
		if e.SHA != "" && !e.Unmerged {
			shas = append(shas, e.SHA)
		}
	}
	for _, metaPath := range []string{"AGENTS.md", "index.md", ".privacy-allow"} {
		if e, ok := snap.IndexEntries[metaPath]; ok && e.SHA != "" && e.Mode != "160000" {
			shas = append(shas, e.SHA)
		}
	}

	sizes, err := ReadBlobSizes(ctx, info.TopLevel, shas)
	if err != nil {
		return nil, err
	}
	var toLoad []string
	for sha, sz := range sizes {
		if sz <= snap.maxLoadBytes {
			toLoad = append(toLoad, sha)
		}
	}
	blobs, err := ReadBlobs(ctx, info.TopLevel, toLoad)
	if err != nil {
		return nil, err
	}

	if headIdxSHA != "" {
		if data, ok := blobs[headIdxSHA]; ok {
			snap.HeadIndexData = data
		}
	}
	for _, e := range snap.Changed {
		if e.SHA == "" || e.Mode == "160000" || e.Unmerged {
			continue
		}
		if sz, ok := sizes[e.SHA]; ok {
			e.Size = sz
		}
		if data, ok := blobs[e.SHA]; ok {
			e.Data = data
			e.DataLoaded = true
		}
		if idxEntry, ok := snap.IndexEntries[e.Path]; ok && idxEntry.SHA == e.SHA {
			idxEntry.Size = e.Size
			idxEntry.Data = e.Data
			idxEntry.DataLoaded = e.DataLoaded
		}
	}
	for _, metaPath := range []string{"AGENTS.md", "index.md", ".privacy-allow"} {
		e, ok := snap.IndexEntries[metaPath]
		if !ok || e.SHA == "" || e.Mode == "160000" {
			continue
		}
		if sz, ok := sizes[e.SHA]; ok {
			e.Size = sz
		}
		if data, ok := blobs[e.SHA]; ok {
			e.Data = data
			e.DataLoaded = true
		}
	}

	return snap, nil
}

// LoadPushSnapshot walks outgoing commits for Git pre-push ref updates on updates
// and loads commit messages, changed blobs, index files, and allowlists in one batch.
func LoadPushSnapshot(ctx context.Context, repoDir string, updates io.Reader, maxLoadBytes int64) (*Snapshot, error) {
	info, ok, err := RepoInfo(ctx, repoDir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not inside a git repository", repoDir)
	}

	snap := &Snapshot{
		Mode:         SnapshotPush,
		RepoRoot:     info.TopLevel,
		HeadPaths:    make(map[string]bool),
		IndexEntries: make(map[string]*FileEntry),
		Changed:      make(map[string]*FileEntry),
		maxLoadBytes: normalizeMaxLoadBytes(maxLoadBytes),
		dirPrefixes:  make(map[string]bool),
	}

	if updates == nil {
		return snap, nil
	}
	rawUpdates, err := io.ReadAll(updates)
	if err != nil {
		return nil, fmt.Errorf("read pre-push updates: %w", err)
	}

	commitOrder, err := collectOutgoingCommits(ctx, info.TopLevel, rawUpdates)
	if err != nil {
		return nil, err
	}
	if len(commitOrder) == 0 {
		return snap, nil
	}

	messages, err := readCommitMessages(ctx, info.TopLevel, commitOrder)
	if err != nil {
		return nil, err
	}

	type commitMetaSHAs struct {
		idxSHA   string
		allowSHA string
	}
	metaSHAs := make([]commitMetaSHAs, len(commitOrder))
	snap.PushCommits = make([]PushCommit, len(commitOrder))

	var allSHAs []string
	for i, sha := range commitOrder {
		pc := PushCommit{
			SHA:     sha,
			Message: messages[sha],
			Changed: make(map[string]*FileEntry),
		}

		diffOut, err := RunBytes(
			ctx, info.TopLevel,
			"diff-tree", "--root", "-m", "-r", "--no-commit-id", "--no-renames",
			"--ignore-submodules=none", "--diff-filter=AMT", "--raw", "--no-abbrev", "-z", sha,
		)
		if err != nil {
			return nil, err
		}
		entries, err := parseRawDiffRecords(diffOut, true)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			pc.Changed[e.Path] = e
			pc.ChangedOrder = append(pc.ChangedOrder, e.Path)
			if e.Mode == "160000" {
				e.DataLoaded = true
			} else if e.SHA != "" {
				allSHAs = append(allSHAs, e.SHA)
			}
		}
		slices.Sort(pc.ChangedOrder)

		treeMeta, err := ListTree(ctx, info.TopLevel, sha, "AGENTS.md", "index.md", ".privacy-allow")
		if err != nil {
			return nil, err
		}
		var idxEntries []TreeEntry
		for _, te := range treeMeta {
			if te.Path == ".privacy-allow" && te.Type == "blob" {
				metaSHAs[i].allowSHA = te.SHA
				allSHAs = append(allSHAs, te.SHA)
				continue
			}
			idxEntries = append(idxEntries, te)
		}
		pc.IndexPath, metaSHAs[i].idxSHA = pickWorkspaceIndexEntry(idxEntries)
		if metaSHAs[i].idxSHA != "" {
			allSHAs = append(allSHAs, metaSHAs[i].idxSHA)
		}
		snap.PushCommits[i] = pc
	}

	sizes, err := ReadBlobSizes(ctx, info.TopLevel, allSHAs)
	if err != nil {
		return nil, err
	}
	var toLoad []string
	for sha, sz := range sizes {
		if sz <= snap.maxLoadBytes {
			toLoad = append(toLoad, sha)
		}
	}
	blobs, err := ReadBlobs(ctx, info.TopLevel, toLoad)
	if err != nil {
		return nil, err
	}

	for i := range snap.PushCommits {
		pc := &snap.PushCommits[i]
		if idxSHA := metaSHAs[i].idxSHA; idxSHA != "" {
			pc.IndexData = blobs[idxSHA]
		}
		if allowSHA := metaSHAs[i].allowSHA; allowSHA != "" {
			pc.PrivacyAllow = blobs[allowSHA]
		}
		for _, p := range pc.ChangedOrder {
			e := pc.Changed[p]
			if e.SHA == "" || e.Mode == "160000" {
				continue
			}
			if sz, ok := sizes[e.SHA]; ok {
				e.Size = sz
			}
			if data, ok := blobs[e.SHA]; ok {
				e.Data = data
				e.DataLoaded = true
			}
		}
	}

	return snap, nil
}

// LoadAllSnapshot loads tracked working-tree files for `agentctl check --all`.
func LoadAllSnapshot(ctx context.Context, repoDir string, maxLoadBytes int64) (*Snapshot, error) {
	snap, err := initWorkingSnapshot(ctx, repoDir, SnapshotAll, maxLoadBytes)
	if err != nil {
		return nil, err
	}

	for _, rel := range slices.Sorted(maps.Keys(snap.IndexEntries)) {
		idxEntry := snap.IndexEntries[rel]
		if idxEntry.Mode == "160000" {
			entry := &FileEntry{
				Path:       rel,
				Mode:       "160000",
				SHA:        idxEntry.SHA,
				DataLoaded: true,
			}
			snap.Changed[rel] = entry
			snap.ChangedOrder = append(snap.ChangedOrder, rel)
			continue
		}

		abs := filepath.Join(snap.RepoRoot, filepath.FromSlash(rel))
		entry, ok, err := readWorkingFileEntry(rel, abs, snap.maxLoadBytes)
		if err != nil {
			return nil, err
		}
		if !ok {
			delete(snap.IndexEntries, rel)
			continue
		}
		snap.IndexEntries[rel] = entry
		snap.Changed[rel] = entry
		snap.ChangedOrder = append(snap.ChangedOrder, rel)
	}

	snap.rebuildDirPrefixes()
	return snap, nil
}

// LoadPathsSnapshot loads explicit working-tree files for `agentctl check <paths...>`.
func LoadPathsSnapshot(ctx context.Context, baseDir string, rawPaths []string, maxLoadBytes int64) (*Snapshot, error) {
	if len(rawPaths) == 0 {
		return nil, errors.New("at least one path is required")
	}
	snap, err := initWorkingSnapshot(ctx, baseDir, SnapshotPaths, maxLoadBytes)
	if err != nil {
		return nil, err
	}

	canonBase, err := fsx.CanonicalizePath(baseDir)
	if err != nil {
		return nil, fmt.Errorf("canonicalize base dir %s: %w", baseDir, err)
	}

	seen := make(map[string]bool, len(rawPaths))
	for _, raw := range rawPaths {
		abs := raw
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(canonBase, raw)
		}
		loc, err := fsx.CanonicalizeLocation(abs)
		if err != nil {
			return nil, fmt.Errorf("resolve path %s: %w", raw, err)
		}
		relFS, err := filepath.Rel(snap.RepoRoot, loc)
		if err != nil || relFS == ".." || strings.HasPrefix(relFS, ".."+string(filepath.Separator)) || relFS == "." {
			return nil, fmt.Errorf("explicit path %q is outside repository root %s", raw, snap.RepoRoot)
		}
		rel := filepath.ToSlash(relFS)
		if seen[rel] {
			continue
		}
		seen[rel] = true

		entry, ok, err := readWorkingFileEntry(rel, loc, snap.maxLoadBytes)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("path does not exist: %s", raw)
		}
		snap.IndexEntries[rel] = entry
		snap.Changed[rel] = entry
		snap.ChangedOrder = append(snap.ChangedOrder, rel)
	}
	slices.Sort(snap.ChangedOrder)

	for _, metaPath := range []string{"AGENTS.md", "index.md", ".privacy-allow"} {
		abs := filepath.Join(snap.RepoRoot, metaPath)
		if entry, ok, err := readWorkingFileEntry(metaPath, abs, snap.maxLoadBytes); err == nil && ok {
			snap.IndexEntries[metaPath] = entry
		}
	}

	snap.rebuildDirPrefixes()
	return snap, nil
}

// ReadIndexBlob reads a file from the staged index or working tree snapshot,
// loading and caching the blob on demand when needed.
func (s *Snapshot) ReadIndexBlob(ctx context.Context, relPath string) ([]byte, bool, error) {
	rel := path.Clean(strings.TrimPrefix(filepath.ToSlash(relPath), "/"))
	if rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return nil, false, nil
	}

	if e, ok := s.Changed[rel]; ok && e.DataLoaded {
		return e.Data, true, nil
	}

	if e, ok := s.IndexEntries[rel]; ok {
		if e.DataLoaded {
			return e.Data, true, nil
		}
		if s.Mode == SnapshotStaged && e.SHA != "" && e.Mode != "160000" {
			sizes, err := ReadBlobSizes(ctx, s.RepoRoot, []string{e.SHA})
			if err != nil {
				return nil, false, err
			}
			sz := sizes[e.SHA]
			e.Size = sz
			if sz > s.maxLoadBytes {
				return nil, true, fmt.Errorf("%s (%d bytes) exceeds read limit (%d bytes)", rel, sz, s.maxLoadBytes)
			}
			blobs, err := ReadBlobs(ctx, s.RepoRoot, []string{e.SHA})
			if err != nil {
				return nil, false, err
			}
			e.Data = blobs[e.SHA]
			e.DataLoaded = true
			return e.Data, true, nil
		}
	}

	if s.Mode == SnapshotAll || s.Mode == SnapshotPaths {
		abs := filepath.Join(s.RepoRoot, filepath.FromSlash(rel))
		entry, ok, err := readWorkingFileEntry(rel, abs, s.maxLoadBytes)
		if err != nil || !ok {
			return nil, false, err
		}
		if s.IndexEntries != nil {
			s.IndexEntries[rel] = entry
		}
		if !entry.DataLoaded {
			return nil, true, fmt.Errorf("%s (%d bytes) exceeds read limit (%d bytes)", rel, entry.Size, s.maxLoadBytes)
		}
		return entry.Data, true, nil
	}

	return nil, false, nil
}

// PreloadPrefix batch-loads all unloaded IndexEntries under prefix using one
// `git cat-file --batch` call.
func (s *Snapshot) PreloadPrefix(ctx context.Context, prefix string) error {
	if s.Mode != SnapshotStaged {
		return nil
	}
	norm := strings.Trim(path.Clean(filepath.ToSlash(prefix)), "/")
	var shas []string
	var targets []*FileEntry
	for _, e := range s.IndexEntries {
		if e.DataLoaded || e.SHA == "" || e.Mode == "160000" {
			continue
		}
		if norm != "" && norm != "." && e.Path != norm && !strings.HasPrefix(e.Path, norm+"/") {
			continue
		}
		shas = append(shas, e.SHA)
		targets = append(targets, e)
	}
	if len(shas) == 0 {
		return nil
	}

	sizes, err := ReadBlobSizes(ctx, s.RepoRoot, shas)
	if err != nil {
		return err
	}
	var toLoad []string
	for sha, sz := range sizes {
		if sz <= s.maxLoadBytes {
			toLoad = append(toLoad, sha)
		}
	}
	blobs, err := ReadBlobs(ctx, s.RepoRoot, toLoad)
	if err != nil {
		return err
	}
	for _, e := range targets {
		if sz, ok := sizes[e.SHA]; ok {
			e.Size = sz
		}
		if data, ok := blobs[e.SHA]; ok {
			e.Data = data
			e.DataLoaded = true
		}
	}
	return nil
}

// HasPathOrDir reports whether relPath matches a tracked/staged file or an ancestor
// directory of one in the Snapshot.
func (s *Snapshot) HasPathOrDir(relPath string) bool {
	clean := strings.TrimSuffix(path.Clean(filepath.ToSlash(relPath)), "/")
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	if _, ok := s.IndexEntries[clean]; ok {
		return true
	}
	if _, ok := s.Changed[clean]; ok {
		return true
	}
	return s.dirPrefixes[clean]
}

func initWorkingSnapshot(ctx context.Context, repoDir string, mode SnapshotMode, maxLoadBytes int64) (*Snapshot, error) {
	info, ok, err := RepoInfo(ctx, repoDir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not inside a git repository", repoDir)
	}

	snap := &Snapshot{
		Mode:         mode,
		RepoRoot:     info.TopLevel,
		HeadPaths:    make(map[string]bool),
		IndexEntries: make(map[string]*FileEntry),
		Changed:      make(map[string]*FileEntry),
		maxLoadBytes: normalizeMaxLoadBytes(maxLoadBytes),
		dirPrefixes:  make(map[string]bool),
	}

	if _, err := Run(ctx, info.TopLevel, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err == nil {
		snap.HasHEAD = true
		headTree, err := RunBytes(ctx, info.TopLevel, "ls-tree", "-r", "-z", "--name-only", "HEAD")
		if err != nil {
			return nil, err
		}
		for rec := range bytes.SplitSeq(headTree, []byte{0}) {
			if len(rec) == 0 {
				continue
			}
			addPathWithPrefixes(snap.HeadPaths, string(rec))
		}
	}

	if _, err := snap.loadStageIndex(ctx); err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *Snapshot) loadStageIndex(ctx context.Context) (map[string]bool, error) {
	stageOut, err := RunBytes(ctx, s.RepoRoot, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	unmergedSet := make(map[string]bool)
	for rec := range bytes.SplitSeq(stageOut, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, pathPart, ok := bytes.Cut(rec, []byte{'\t'})
		if !ok {
			return nil, fmt.Errorf("malformed ls-files record %q", string(rec))
		}
		fields := strings.Fields(string(meta))
		if len(fields) != 3 {
			return nil, fmt.Errorf("malformed ls-files metadata %q", string(meta))
		}
		rel := string(pathPart)
		if fields[2] != "0" {
			unmergedSet[rel] = true
			continue
		}
		s.IndexEntries[rel] = &FileEntry{
			Path: rel,
			Mode: fields[0],
			SHA:  fields[1],
		}
		s.recordDirPrefix(rel)
	}
	return unmergedSet, nil
}

func (s *Snapshot) rebuildDirPrefixes() {
	s.dirPrefixes = make(map[string]bool)
	for rel := range s.IndexEntries {
		addDirPrefixes(s.dirPrefixes, rel)
	}
	for rel := range s.Changed {
		addDirPrefixes(s.dirPrefixes, rel)
	}
}

func readWorkingFileEntry(rel, absPath string, maxLoadBytes int64) (*FileEntry, bool, error) {
	info, err := os.Lstat(absPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("lstat %s: %w", rel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(absPath)
		if err != nil {
			return nil, false, fmt.Errorf("readlink %s: %w", rel, err)
		}
		data := []byte(target)
		return &FileEntry{
			Path:       rel,
			Mode:       "120000",
			Size:       int64(len(data)),
			Data:       data,
			DataLoaded: true,
		}, true, nil
	}
	if info.IsDir() {
		return nil, false, fmt.Errorf("expected a regular file or symlink, got directory: %s", rel)
	}

	mode := "100644"
	if info.Mode().Perm()&0o111 != 0 {
		mode = "100755"
	}
	entry := &FileEntry{
		Path: rel,
		Mode: mode,
		Size: info.Size(),
	}
	if entry.Size <= maxLoadBytes {
		data, err := os.ReadFile(absPath)
		if err != nil {
			return nil, false, fmt.Errorf("read %s: %w", rel, err)
		}
		entry.Data = data
		entry.DataLoaded = true
	}
	return entry, true, nil
}

func parseRawDiffRecords(raw []byte, dedupPaths bool) ([]*FileEntry, error) {
	parts := bytes.Split(raw, []byte{0})
	entries := make([]*FileEntry, 0, len(parts)/2)
	seen := make(map[string]int)

	for i := 0; i < len(parts); i++ {
		if len(parts[i]) == 0 {
			continue
		}
		meta := string(parts[i])
		if !strings.HasPrefix(meta, ":") {
			return nil, fmt.Errorf("malformed raw diff metadata %q", meta)
		}
		fields := strings.Fields(meta[1:])
		if len(fields) != 5 {
			return nil, fmt.Errorf("malformed raw diff fields %q", meta)
		}
		statusStr := fields[4]
		if statusStr == "" {
			return nil, fmt.Errorf("missing diff status in %q", meta)
		}
		status := ChangeStatus(statusStr[0])

		i++
		if i >= len(parts) {
			return nil, fmt.Errorf("truncated path in raw diff record %q", meta)
		}
		p1 := string(parts[i])
		var oldPath, filePath string
		if status == StatusRenamed || status == StatusCopied {
			i++
			if i >= len(parts) {
				return nil, fmt.Errorf("truncated target path in raw diff record %q", meta)
			}
			oldPath = p1
			filePath = string(parts[i])
		} else {
			filePath = p1
		}

		newMode := fields[1]
		if newMode == "000000" {
			newMode = ""
		}
		oldSHA := fields[2]
		if isZeroSHA(oldSHA) {
			oldSHA = ""
		}
		newSHA := fields[3]
		if isZeroSHA(newSHA) {
			newSHA = ""
		}

		entry := &FileEntry{
			Path:     filePath,
			OldPath:  oldPath,
			Status:   status,
			Mode:     newMode,
			SHA:      newSHA,
			OldSHA:   oldSHA,
			Unmerged: status == StatusUnmerged,
		}
		if dedupPaths {
			if idx, ok := seen[filePath]; ok {
				entries[idx] = entry
				continue
			}
			seen[filePath] = len(entries)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func pickWorkspaceIndexEntry(entries []TreeEntry) (indexPath, sha string) {
	for _, te := range entries {
		if te.Path == "AGENTS.md" && te.Type == "blob" {
			return te.Path, te.SHA
		}
	}
	for _, te := range entries {
		if te.Path == "index.md" && te.Type == "blob" {
			return te.Path, te.SHA
		}
	}
	return "AGENTS.md", ""
}

func collectOutgoingCommits(ctx context.Context, repoDir string, rawUpdates []byte) ([]string, error) {
	var commitOrder []string
	seen := make(map[string]bool)

	for rawLine := range strings.SplitSeq(strings.ReplaceAll(string(rawUpdates), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("invalid pre-push update line %q", rawLine)
		}
		localOID := fields[1]
		remoteOID := fields[3]
		if !oidHexPattern.MatchString(localOID) || !oidHexPattern.MatchString(remoteOID) {
			return nil, errors.New("invalid object ID in pre-push input")
		}
		if isZeroSHA(localOID) {
			continue
		}

		revArgs := []string{"rev-list", localOID}
		if !isZeroSHA(remoteOID) {
			if _, err := Run(ctx, repoDir, "rev-parse", "--verify", "--quiet", remoteOID+"^{commit}"); err == nil {
				revArgs = append(revArgs, "^"+remoteOID)
			}
		}
		revOut, err := RunBytes(ctx, repoDir, revArgs...)
		if err != nil {
			return nil, err
		}
		for c := range strings.SplitSeq(string(revOut), "\n") {
			c = strings.TrimSpace(c)
			if c == "" || seen[c] {
				continue
			}
			seen[c] = true
			commitOrder = append(commitOrder, c)
		}
	}
	return commitOrder, nil
}

func readCommitMessages(ctx context.Context, repoDir string, commits []string) (map[string]string, error) {
	out := make(map[string]string, len(commits))
	if len(commits) == 0 {
		return out, nil
	}
	cmd := gitCommand(ctx, repoDir, "log", "--stdin", "--no-walk=unsorted", "-z", "--format=%H%x00%B")
	cmd.Stdin = strings.NewReader(strings.Join(commits, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("read commit messages: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	fields := bytes.Split(stdout.Bytes(), []byte{0})
	for i := 0; i+1 < len(fields); i += 2 {
		if len(fields[i]) == 0 {
			continue
		}
		sha := string(fields[i])
		out[sha] = string(fields[i+1])
	}
	return out, nil
}
