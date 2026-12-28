package repo

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock represents an exclusive repository write lock using flock(2).
// Ref: kmyktspqtzhghjhr
type Lock struct {
	file *os.File
}

// AcquireLock acquires an exclusive flock on <gitCommonDir>/shall.lock, waiting if held.
func AcquireLock(gitCommonDir string) (*Lock, error) {
	lockPath := filepath.Join(gitCommonDir, "shall.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		if cerr := f.Close(); cerr != nil {
			return nil, fmt.Errorf("lock %s: %w (close: %w)", lockPath, err, cerr)
		}
		return nil, fmt.Errorf("lock %s: %w", lockPath, err)
	}
	return &Lock{file: f}, nil
}

// Release releases the flock and closes the file descriptor.
func (l *Lock) Release() {
	if l == nil || l.file == nil {
		return
	}
	//nolint:errcheck // best-effort lock release during defer/teardown
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	//nolint:errcheck // best-effort file close during defer/teardown
	_ = l.file.Close()
	l.file = nil
}
