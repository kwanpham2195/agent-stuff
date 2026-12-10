// Package fsx provides POSIX-safe path canonicalization, atomic file and
// directory swaps, tree SHA-256 digests, and advisory file locking.
package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

var uniqueSeq atomic.Int64

// ExpandPath expands leading "~/" and "$AGENT_HOME/" prefixes, rejects
// relative paths, and returns a cleaned absolute path.
func ExpandPath(raw, homeDir, agentHome string) (string, error) {
	if raw == "" {
		return "", errors.New("path must not be empty")
	}

	var expanded string
	switch {
	case raw == "~":
		if homeDir == "" {
			return "", errors.New("home directory is required to expand ~")
		}
		expanded = homeDir
	case strings.HasPrefix(raw, "~/"):
		if homeDir == "" {
			return "", errors.New("home directory is required to expand ~/")
		}
		expanded = filepath.Join(homeDir, strings.TrimPrefix(raw, "~/"))
	case raw == "$AGENT_HOME" || raw == "${AGENT_HOME}":
		if agentHome == "" {
			return "", errors.New("agent home directory is required to expand $AGENT_HOME")
		}
		expanded = agentHome
	case strings.HasPrefix(raw, "$AGENT_HOME/"):
		if agentHome == "" {
			return "", errors.New("agent home directory is required to expand $AGENT_HOME/")
		}
		expanded = filepath.Join(agentHome, strings.TrimPrefix(raw, "$AGENT_HOME/"))
	case strings.HasPrefix(raw, "${AGENT_HOME}/"):
		if agentHome == "" {
			return "", errors.New("agent home directory is required to expand ${AGENT_HOME}/")
		}
		expanded = filepath.Join(agentHome, strings.TrimPrefix(raw, "${AGENT_HOME}/"))
	default:
		expanded = raw
	}

	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("path %q must be absolute", raw)
	}
	return filepath.Clean(expanded), nil
}

// CanonicalizePath resolves symlinks along the deepest existing ancestor of
// absPath and re-joins any non-existent trailing path segments.
func CanonicalizePath(absPath string) (string, error) {
	if absPath == "" {
		return "", errors.New("path must not be empty")
	}
	if !filepath.IsAbs(absPath) {
		return "", fmt.Errorf("path %q must be absolute", absPath)
	}

	cur := filepath.Clean(absPath)
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			out := resolved
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return filepath.Clean(out), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("resolve symlinks for %s: %w", cur, err)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("resolve root ancestor for %s: %w", absPath, err)
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// CanonicalizeLocation resolves symlinks on the parent directory of absPath
// without dereferencing a final symlink leaf itself.
func CanonicalizeLocation(absPath string) (string, error) {
	if absPath == "" {
		return "", errors.New("path must not be empty")
	}
	if !filepath.IsAbs(absPath) {
		return "", fmt.Errorf("path %q must be absolute", absPath)
	}
	cleaned := filepath.Clean(absPath)
	if cleaned == string(filepath.Separator) {
		return cleaned, nil
	}
	parent, err := CanonicalizePath(filepath.Dir(cleaned))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(cleaned)), nil
}

// ChmodTreeWritable adds owner write (and owner rwx on directories) across
// root so read-only 0444/0555 trees can be removed. Symlinks are skipped so
// symlink targets are never modified.
func ChmodTreeWritable(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", root, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if !info.IsDir() {
		if info.Mode().Perm()&0o200 == 0 {
			if err := os.Chmod(root, info.Mode().Perm()|0o200); err != nil {
				return fmt.Errorf("chmod writable %s: %w", root, err)
			}
		}
		return nil
	}

	return filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		entryInfo, err := d.Info()
		if err != nil {
			return err
		}
		perm := entryInfo.Mode().Perm()
		if d.IsDir() {
			if perm&0o700 != 0o700 {
				if err := os.Chmod(path, perm|0o700); err != nil {
					return fmt.Errorf("chmod dir %s: %w", path, err)
				}
			}
			return nil
		}
		if entryInfo.Mode().IsRegular() && perm&0o200 == 0 {
			if err := os.Chmod(path, perm|0o200); err != nil {
				return fmt.Errorf("chmod file %s: %w", path, err)
			}
		}
		return nil
	})
}

// RemoveReadOnlyTree removes root after making any read-only directories and
// regular files writable. Symlink targets are never touched.
func RemoveReadOnlyTree(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", root, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(root); err != nil {
			return fmt.Errorf("remove symlink %s: %w", root, err)
		}
		return nil
	}
	if err := ChmodTreeWritable(root); err != nil {
		return err
	}
	if err := os.RemoveAll(root); err != nil {
		return fmt.Errorf("remove %s: %w", root, err)
	}
	return nil
}

// WriteFileAtomic writes data to path via a synced temp file in the same
// directory with the requested permissions, then renames it into place.
func WriteFileAtomic(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create parent directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".agentctl-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmpName, err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fmt.Errorf("chmod temp file %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync temp file %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp file to %s: %w", path, err)
	}
	cleanup = false
	return nil
}

// ResolveSymlinkTarget reads linkPath and canonicalizes the target path,
// resolving relative symlink targets against linkPath's parent directory.
func ResolveSymlinkTarget(linkPath string) (string, error) {
	rawTarget, err := os.Readlink(linkPath)
	if err != nil {
		return "", fmt.Errorf("readlink %s: %w", linkPath, err)
	}
	joined := rawTarget
	if !filepath.IsAbs(rawTarget) {
		joined = filepath.Join(filepath.Dir(linkPath), rawTarget)
	}
	return CanonicalizePath(joined)
}

// SameSymlinkTarget reports whether linkPath is a symlink pointing to the
// same canonical path as expectedTarget, even if expectedTarget does not exist.
func SameSymlinkTarget(linkPath, expectedTarget string) (bool, error) {
	info, err := os.Lstat(linkPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("lstat %s: %w", linkPath, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return false, nil
	}

	got, err := ResolveSymlinkTarget(linkPath)
	if err != nil {
		return false, err
	}
	want, err := CanonicalizePath(expectedTarget)
	if err != nil {
		return false, err
	}
	return got == want, nil
}

// ReplaceSymlinkAtomic creates or replaces linkPath atomically so it points to
// target.
func ReplaceSymlinkAtomic(linkPath, target string) error {
	dir := filepath.Dir(linkPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create parent directory %s: %w", dir, err)
	}

	pid := os.Getpid()
	for range 64 {
		candidate := filepath.Join(dir, fmt.Sprintf(".agentctl-tmp-link-%d-%d", pid, uniqueSeq.Add(1)))
		err := os.Symlink(target, candidate)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("create temp symlink %s: %w", candidate, err)
		}
		if err := os.Rename(candidate, linkPath); err != nil {
			_ = os.Remove(candidate)
			return fmt.Errorf("rename symlink to %s: %w", linkPath, err)
		}
		return nil
	}
	return fmt.Errorf("exhausted temp symlink names in %s", dir)
}

// BytesSHA256 returns the lowercase hex SHA-256 digest of data.
func BytesSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// FileSHA256 returns the lowercase hex SHA-256 digest of the regular file at path.
func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return BytesSHA256(data), nil
}

type treeItem struct {
	rel  string
	full string
	d    fs.DirEntry
}

// TreeSHA256 computes a deterministic SHA-256 digest over dir's sorted relative
// entries (regular files tagged 'F' or 'X' for executable, symlinks tagged 'L').
// Root-level entries named in skipRootNames are omitted.
func TreeSHA256(dir string, skipRootNames ...string) (string, error) {
	skip := make(map[string]struct{}, len(skipRootNames))
	for _, name := range skipRootNames {
		skip[name] = struct{}{}
	}

	var items []treeItem
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relOS, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if relOS == "." {
			return nil
		}
		rel := filepath.ToSlash(relOS)
		if _, excluded := skip[rel]; excluded {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		items = append(items, treeItem{rel: rel, full: path, d: d})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk %s: %w", dir, err)
	}

	slices.SortFunc(items, func(a, b treeItem) int {
		return strings.Compare(a.rel, b.rel)
	})

	h := sha256.New()
	for _, item := range items {
		h.Write([]byte(item.rel))
		h.Write([]byte{0})

		mode := item.d.Type()
		switch {
		case mode&os.ModeSymlink != 0:
			target, err := os.Readlink(item.full)
			if err != nil {
				return "", fmt.Errorf("readlink %s: %w", item.full, err)
			}
			h.Write([]byte{'L'})
			h.Write([]byte(target))
		case mode.IsRegular():
			info, err := item.d.Info()
			if err != nil {
				return "", fmt.Errorf("stat %s: %w", item.full, err)
			}
			tag := byte('F')
			if info.Mode().Perm()&0o111 != 0 {
				tag = 'X'
			}
			data, err := os.ReadFile(item.full)
			if err != nil {
				return "", fmt.Errorf("read %s: %w", item.full, err)
			}
			h.Write([]byte{tag})
			h.Write(data)
		default:
			return "", fmt.Errorf("unsupported file type at %s: %v", item.full, mode)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CopyTree copies directories (0755), regular files (0755 if executable, else
// 0644), and symlinks from src into dst, optionally writing markerName inside dst.
func CopyTree(src, dst, markerName string, markerContent []byte) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create target directory %s: %w", dst, err)
	}

	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if markerName != "" && filepath.ToSlash(rel) == markerName {
			return nil
		}

		target := filepath.Join(dst, rel)
		if d.IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("create dir %s: %w", target, err)
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("readlink %s: %w", path, err)
			}
			if err := os.Symlink(linkTarget, target); err != nil {
				return fmt.Errorf("create symlink %s: %w", target, err)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported file type at %s: %v", path, d.Type())
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}
		mode := fs.FileMode(0o644)
		if info.Mode().Perm()&0o111 != 0 {
			mode = 0o755
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if markerName != "" {
		if err := WriteFileAtomic(filepath.Join(dst, markerName), markerContent, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// SwapDirAtomic moves stagedDir into filepath.Join(parentDir, name), moving
// any existing directory aside first and removing the old tree after swapping.
func SwapDirAtomic(parentDir, name, stagedDir string) error {
	dest := filepath.Join(parentDir, name)
	_, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(stagedDir, dest); err != nil {
			return fmt.Errorf("place staged dir %s: %w", dest, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat existing dir %s: %w", dest, err)
	}

	oldPath := filepath.Join(parentDir, fmt.Sprintf(".agentctl-old-%s-%d-%d", name, os.Getpid(), uniqueSeq.Add(1)))
	if err := os.Rename(dest, oldPath); err != nil {
		return fmt.Errorf("move old dir %s aside: %w", dest, err)
	}
	if err := os.Rename(stagedDir, dest); err != nil {
		_ = os.Rename(oldPath, dest)
		return fmt.Errorf("promote staged dir %s: %w", dest, err)
	}
	if err := RemoveReadOnlyTree(oldPath); err != nil {
		return fmt.Errorf("cleanup previous dir %s: %w", oldPath, err)
	}
	return nil
}
