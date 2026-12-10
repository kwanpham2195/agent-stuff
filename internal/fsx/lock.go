package fsx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const lockPollInterval = 15 * time.Millisecond

// AcquireLock opens path (mode 0600) and acquires an exclusive advisory flock,
// retrying until the lock is acquired or ctx is canceled. The returned unlock
// function is idempotent and leaves the lock file in place to preserve inode
// identity across concurrent waiters.
func AcquireLock(ctx context.Context, path string) (func() error, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create lock directory %s: %w", filepath.Dir(path), err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}

	fd := int(f.Fd())
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			var once sync.Once
			var unlockErr error
			unlock := func() error {
				once.Do(func() {
					errLock := syscall.Flock(fd, syscall.LOCK_UN)
					errClose := f.Close()
					unlockErr = errors.Join(errLock, errClose)
				})
				return unlockErr
			}
			return unlock, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("acquire flock %s: %w", path, err)
		}

		timer := time.NewTimer(lockPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = f.Close()
			return nil, fmt.Errorf("wait for lock %s: %w", path, ctx.Err())
		case <-timer.C:
		}
	}
}
