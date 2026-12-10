package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

// SkillEntry describes one file, directory, or symlink inside a SkillTree.
type SkillEntry struct {
	RelPath   string
	IsDir     bool
	IsSymlink bool
}

// SkillTree abstracts skill-bundle discovery and reads across both Git
// snapshots (`SnapshotSkillTree`) and non-Git directories (`DirSkillTree`).
type SkillTree interface {
	Root() string
	List(ctx context.Context) ([]SkillEntry, error)
	ReadFile(ctx context.Context, rel string) ([]byte, error)
	Exists(ctx context.Context, rel string) bool
	ReadParentFile(ctx context.Context, rel string) ([]byte, bool, error)
	ParentExists(ctx context.Context, rel string) bool
}

type dirSkillTree struct {
	root   string
	parent string
}

// NewDirSkillTree builds a SkillTree backed directly by skillsDir on disk.
func NewDirSkillTree(skillsDir string) SkillTree {
	clean := filepath.Clean(skillsDir)
	return &dirSkillTree{
		root:   clean,
		parent: filepath.Dir(clean),
	}
}

func (t *dirSkillTree) Root() string {
	return t.root
}

func (t *dirSkillTree) List(_ context.Context) ([]SkillEntry, error) {
	info, err := os.Lstat(t.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lstat skills root %s: %w", t.root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("skills path %s is not a directory", t.root)
	}

	var entries []SkillEntry
	if err := walkDirNoSymlinkLoop(t.root, "", &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func walkDirNoSymlinkLoop(dirAbs, relPrefix string, dst *[]SkillEntry) error {
	items, err := os.ReadDir(dirAbs)
	if err != nil {
		return fmt.Errorf("read directory %s: %w", dirAbs, err)
	}
	for _, item := range items {
		name := item.Name()
		rel := name
		if relPrefix != "" {
			rel = relPrefix + "/" + name
		}
		if item.Type()&os.ModeSymlink != 0 {
			*dst = append(*dst, SkillEntry{RelPath: rel, IsSymlink: true})
			continue
		}
		if item.IsDir() {
			*dst = append(*dst, SkillEntry{RelPath: rel, IsDir: true})
			if err := walkDirNoSymlinkLoop(filepath.Join(dirAbs, name), rel, dst); err != nil {
				return err
			}
			continue
		}
		*dst = append(*dst, SkillEntry{RelPath: rel})
	}
	return nil
}

func (t *dirSkillTree) ReadFile(_ context.Context, rel string) ([]byte, error) {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return nil, fmt.Errorf("invalid tree relative path %q", rel)
	}
	full := filepath.Join(t.root, filepath.FromSlash(clean))
	return os.ReadFile(full)
}

func (t *dirSkillTree) Exists(_ context.Context, rel string) bool {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return false
	}
	_, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(clean)))
	return err == nil
}

func (t *dirSkillTree) ReadParentFile(_ context.Context, rel string) ([]byte, bool, error) {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return nil, false, nil
	}
	data, err := os.ReadFile(filepath.Join(t.parent, filepath.FromSlash(clean)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", clean, err)
	}
	return data, true, nil
}

func (t *dirSkillTree) ParentExists(_ context.Context, rel string) bool {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return false
	}
	_, err := os.Stat(filepath.Join(t.parent, filepath.FromSlash(clean)))
	return err == nil
}

type snapshotSkillTree struct {
	snap    *gitx.Snapshot
	subdir  string
	once    sync.Once
	loadErr error
}

// NewSnapshotSkillTree builds a SkillTree backed by subdir inside snap.
func NewSnapshotSkillTree(snap *gitx.Snapshot, subdir string) SkillTree {
	cleanSub := strings.Trim(path.Clean(filepath.ToSlash(subdir)), "/")
	if cleanSub == "." {
		cleanSub = ""
	}
	return &snapshotSkillTree{
		snap:   snap,
		subdir: cleanSub,
	}
}

func (t *snapshotSkillTree) Root() string {
	if t.subdir == "" {
		return t.snap.RepoRoot
	}
	return filepath.Join(t.snap.RepoRoot, filepath.FromSlash(t.subdir))
}

func (t *snapshotSkillTree) ensureLoaded(ctx context.Context) error {
	t.once.Do(func() {
		if t.subdir == "" {
			return
		}
		t.loadErr = t.snap.PreloadPrefix(ctx, t.subdir)
	})
	return t.loadErr
}

func (t *snapshotSkillTree) List(ctx context.Context) ([]SkillEntry, error) {
	if err := t.ensureLoaded(ctx); err != nil {
		return nil, err
	}

	prefix := ""
	if t.subdir != "" {
		prefix = t.subdir + "/"
	}

	entriesByRel := make(map[string]SkillEntry)
	recordDirAncestors := func(rel string) {
		parts := strings.Split(rel, "/")
		for i := 0; i < len(parts)-1; i++ {
			dirRel := strings.Join(parts[:i+1], "/")
			if _, ok := entriesByRel[dirRel]; !ok {
				entriesByRel[dirRel] = SkillEntry{RelPath: dirRel, IsDir: true}
			}
		}
	}

	for fullPath, e := range t.snap.IndexEntries {
		if e == nil {
			continue
		}
		if prefix != "" && !strings.HasPrefix(fullPath, prefix) {
			continue
		}
		rel := strings.TrimPrefix(fullPath, prefix)
		if rel == "" {
			continue
		}
		recordDirAncestors(rel)
		entriesByRel[rel] = SkillEntry{
			RelPath:   rel,
			IsSymlink: e.Mode == "120000",
		}
	}

	out := make([]SkillEntry, 0, len(entriesByRel))
	for _, entry := range entriesByRel {
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b SkillEntry) int {
		return strings.Compare(a.RelPath, b.RelPath)
	})
	return out, nil
}

func (t *snapshotSkillTree) ReadFile(ctx context.Context, rel string) ([]byte, error) {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return nil, fmt.Errorf("invalid tree relative path %q", rel)
	}
	if err := t.ensureLoaded(ctx); err != nil {
		return nil, err
	}
	data, found, err := t.snap.ReadIndexBlob(ctx, joinTreePath(t.subdir, clean))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: %s", fs.ErrNotExist, clean)
	}
	return data, nil
}

func (t *snapshotSkillTree) Exists(_ context.Context, rel string) bool {
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return false
	}
	return t.snap.HasPathOrDir(joinTreePath(t.subdir, clean))
}

func (t *snapshotSkillTree) ReadParentFile(ctx context.Context, rel string) ([]byte, bool, error) {
	if t.subdir == "" {
		return nil, false, nil
	}
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return nil, false, nil
	}
	parentSub := path.Dir(t.subdir)
	return t.snap.ReadIndexBlob(ctx, joinTreePath(parentSub, clean))
}

func (t *snapshotSkillTree) ParentExists(_ context.Context, rel string) bool {
	if t.subdir == "" {
		return false
	}
	clean, ok := cleanTreeRel(rel)
	if !ok {
		return false
	}
	parentSub := path.Dir(t.subdir)
	return t.snap.HasPathOrDir(joinTreePath(parentSub, clean))
}

func cleanTreeRel(rel string) (string, bool) {
	slash := filepath.ToSlash(rel)
	if strings.HasPrefix(slash, "/") {
		return "", false
	}
	clean := path.Clean(slash)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

func joinTreePath(sub, rel string) string {
	if sub == "" || sub == "." {
		return rel
	}
	return path.Join(sub, rel)
}
