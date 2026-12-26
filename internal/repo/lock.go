package repo

import (
	"os"
	"path/filepath"
	"syscall"
)

// Lock represents an exclusive repository write lock using flock(2).
// Ref: 34e3a967-af10-4121-9875-2992e7cbce6f
type Lock struct {
	file *os.File
}

// AcquireLock acquires an exclusive flock on <gitCommonDir>/shall.lock, waiting if held.
func AcquireLock(gitCommonDir string) (*Lock, error) {
	lockPath := filepath.Join(gitCommonDir, "shall.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Lock{file: f}, nil
}

// Release releases the flock and closes the file descriptor.
func (l *Lock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}
