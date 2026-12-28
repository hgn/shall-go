package repo

import (
	"fmt"
	"os"
	"path/filepath"
)

// Lock represents an exclusive repository write lock.
// Ref: kmyktspqtzhghjhr
type Lock struct {
	file *os.File
}

// AcquireLock acquires an exclusive lock on <gitCommonDir>/shall.lock, waiting if held.
func AcquireLock(gitCommonDir string) (*Lock, error) {
	lockPath := filepath.Join(gitCommonDir, "shall.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		if cerr := f.Close(); cerr != nil {
			return nil, fmt.Errorf("lock %s: %w (close: %w)", lockPath, err, cerr)
		}
		return nil, fmt.Errorf("lock %s: %w", lockPath, err)
	}
	return &Lock{file: f}, nil
}

// Release releases the lock and closes the file descriptor.
func (l *Lock) Release() {
	if l == nil || l.file == nil {
		return
	}
	//nolint:errcheck // best-effort lock release during defer/teardown
	_ = unlockFile(l.file)
	//nolint:errcheck // best-effort file close during defer/teardown
	_ = l.file.Close()
	l.file = nil
}
