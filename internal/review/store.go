// Package review counts review rounds per work item and artifact so a harness
// hook can stop review launches past an agreed ceiling.
package review

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

const (
	// SchemaVersion is the store file format version.
	SchemaVersion = 1
	// DefaultCeiling is the number of review rounds allowed per artifact before a grant is needed.
	DefaultCeiling = 3
	// LockTimeout bounds how long a hook waits for the store lock, inside the 5-second hook timeout.
	LockTimeout = 2 * time.Second
	// SessionTarget is the single target name used in a session store.
	SessionTarget = "session"
	// unscopedDir holds session stores when no workspace resolves. Workspace IDs cannot start with "_".
	unscopedDir = "_unscoped"
)

var (
	workIDPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	sessionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// Launch records one allowed review launch.
type Launch struct {
	Tool    string    `json:"tool"`
	Request *string   `json:"request"`
	Session string    `json:"session,omitempty"`
	At      time.Time `json:"at"`
}

// Round groups the launches made on one revision.
type Round struct {
	Rev      string   `json:"rev"`
	Launches []Launch `json:"launches"`
}

// Grant records one extra round the user approved, with their words.
type Grant struct {
	Quote string    `json:"quote"`
	At    time.Time `json:"at"`
}

// Target holds the rounds and grants for one artifact.
type Target struct {
	Ceiling int     `json:"ceiling"`
	Grants  []Grant `json:"grants,omitempty"`
	Rounds  []Round `json:"rounds"`
}

// File is the on-disk store for one work item or one harness session.
type File struct {
	Version   int                `json:"version"`
	Workspace string             `json:"workspace,omitempty"`
	Work      string             `json:"work,omitempty"`
	Session   string             `json:"session,omitempty"`
	Targets   map[string]*Target `json:"targets"`
}

// ValidWorkID reports whether id is safe to use as a store file name.
func ValidWorkID(id string) bool {
	return workIDPattern.MatchString(id) && id != "." && id != ".."
}

// Dir returns the review store directory for workspaceID under agentHome.
// An empty workspaceID selects the directory for sessions outside any workspace.
func Dir(agentHome, workspaceID string) string {
	if workspaceID == "" {
		workspaceID = unscopedDir
	}
	return filepath.Join(agentHome, "local", workspaceID, "reviews")
}

// WorkPath returns the store path for a work item. The caller must check ValidWorkID first.
func WorkPath(dir, workID string) string {
	return filepath.Join(dir, workID+".json")
}

// SessionPath returns the store path for a harness session. Session IDs that are not
// safe file names are replaced by a hash.
func SessionPath(dir, sessionID string) string {
	name := sessionID
	if !sessionPattern.MatchString(name) {
		sum := sha256.Sum256([]byte(sessionID))
		name = hex.EncodeToString(sum[:8])
	}
	return filepath.Join(dir, "session-"+name+".json")
}

// Read loads the store at path. A missing file returns an empty store.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &File{Version: SchemaVersion, Targets: map[string]*Target{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read review store %s: %w", path, err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse review store %s: %w", path, err)
	}
	if f.Version != SchemaVersion {
		return nil, fmt.Errorf("review store %s has version %d, want %d", path, f.Version, SchemaVersion)
	}
	if f.Targets == nil {
		f.Targets = map[string]*Target{}
	}
	return &f, nil
}

// Update locks the store at path, applies fn and writes the result atomically
// at mode 0600. The lock wait is bounded by LockTimeout. When fn returns an
// error the store is left unchanged. A corrupt store is never overwritten.
func Update(ctx context.Context, path string, fn func(*File) error) error {
	return UpdateAll(ctx, []string{path}, func(files map[string]*File) error {
		return fn(files[path])
	})
}

// UpdateAll is Update for several stores at once, passed to fn by path. All stay
// locked while fn runs, and an error from fn leaves all of them unchanged. Each
// store is written atomically, but a failed write can leave earlier ones written.
func UpdateAll(ctx context.Context, paths []string, fn func(map[string]*File) error) error {
	// Every caller locks in path order, so two callers cannot deadlock.
	paths = slices.Compact(slices.Sorted(slices.Values(paths)))
	lockCtx, cancel := context.WithTimeout(ctx, LockTimeout)
	defer cancel()
	files := make(map[string]*File, len(paths))
	for _, path := range paths {
		unlock, err := fsx.AcquireLock(lockCtx, path+".lock")
		if err != nil {
			return err
		}
		defer func() { _ = unlock() }()

		f, err := Read(path)
		if err != nil {
			return err
		}
		files[path] = f
	}
	if err := fn(files); err != nil {
		return err
	}
	for _, path := range paths {
		data, err := json.MarshalIndent(files[path], "", "  ")
		if err != nil {
			return fmt.Errorf("encode review store: %w", err)
		}
		if err := fsx.WriteFileAtomic(path, append(data, '\n'), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// FileRev returns the first 8 hex characters of the SHA-256 of the file at path.
// Use it as the revision of an uncommitted artifact.
func FileRev(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:8], nil
}
