package review_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/review"
)

const helperEnv = "AGENTCTL_REVIEW_HELPER_PATH"

// TestHelperProcess runs as a child process for the concurrency test. Each child
// opens a new round on its own revision.
func TestHelperProcess(t *testing.T) {
	path := os.Getenv(helperEnv)
	if path == "" {
		t.Skip("helper process only")
	}
	rev := os.Getenv("AGENTCTL_REVIEW_HELPER_REV")
	err := review.Update(context.Background(), path, func(f *review.File) error {
		f.Targets["t"] = targetOr(f.Targets["t"])
		f.Targets["t"].Ceiling = 1000
		review.Check(f, "t", rev, review.Launch{Tool: "Agent", At: time.Now()}, true)
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func targetOr(t *review.Target) *review.Target {
	if t == nil {
		return &review.Target{}
	}
	return t
}

func TestReadMissingFileIsEmpty(t *testing.T) {
	t.Parallel()
	f, err := review.Read(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || f.Version != review.SchemaVersion || len(f.Targets) != 0 {
		t.Fatalf("Read missing = %+v, %v", f, err)
	}
}

func TestUpdateKeepsCorruptFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "w.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	called := false
	err := review.Update(t.Context(), path, func(*review.File) error { called = true; return nil })
	if err == nil || called {
		t.Fatalf("Update on corrupt file: err=%v called=%v", err, called)
	}
	if data, _ := os.ReadFile(path); string(data) != "{broken" {
		t.Errorf("corrupt file was overwritten: %q", data)
	}
}

func TestUpdateWritesPrivateFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "reviews", "w.json")
	if err := review.Update(t.Context(), path, func(f *review.File) error {
		review.Check(f, "t", "r1", review.Launch{Tool: "Agent"}, true)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("store mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	f, err := review.Read(path)
	if err != nil || len(f.Targets["t"].Rounds) != 1 {
		t.Fatalf("Read back = %+v, %v", f, err)
	}
}

func TestUpdateLockTimeout(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "w.json")
	unlock, err := fsx.AcquireLock(t.Context(), path+".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock() }()
	start := time.Now()
	err = review.Update(t.Context(), path, func(*review.File) error { return nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Update under held lock err = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > review.LockTimeout+time.Second {
		t.Errorf("lock wait took %v", elapsed)
	}
}

func TestUpdateConcurrentProcesses(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "w.json")
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
			cmd.Env = append(os.Environ(), helperEnv+"="+path, "AGENTCTL_REVIEW_HELPER_REV=rev"+strconv.Itoa(i))
			if out, err := cmd.CombinedOutput(); err != nil {
				errs[i] = fmt.Errorf("helper %d: %v: %s", i, err, out)
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	f, err := review.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(f.Targets["t"].Rounds); got != n {
		t.Fatalf("rounds after %d concurrent writers = %d, want %d", n, got, n)
	}
}

func TestSessionPathSanitizes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if got := review.SessionPath(dir, "abc-123"); got != filepath.Join(dir, "session-abc-123.json") {
		t.Errorf("plain id path = %s", got)
	}
	got := review.SessionPath(dir, "../../etc/passwd")
	if filepath.Dir(got) != dir {
		t.Errorf("unsafe id escaped the store dir: %s", got)
	}
	for _, id := range []string{"..", ".", "a/b", "", "20261221-x"} {
		want := id != "20261221-x"
		if review.ValidWorkID(id) == want {
			t.Errorf("ValidWorkID(%q) = %v", id, !want)
		}
	}
}

func TestFileRev(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "draft.md")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rev, err := review.FileRev(path)
	// sha256("hello\n") = 5891b5b5...
	if err != nil || rev != "5891b5b5" {
		t.Fatalf("FileRev = %q, %v", rev, err)
	}
}
