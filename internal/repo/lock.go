package repo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/hgn/shall-go/internal/gitx"
)

const (
	lockName = "shall.lock"
	// gateName is locked before lockName, so that new readers queue up behind a waiting writer
	// instead of keeping lockName shared for ever.
	gateName = "shall.gate"
)

// Lock is a lock on a repository, exclusive for writers and shared for readers.
type Lock struct {
	files []*os.File
	// held is the Git directory that child processes are told about.
	held string
}

// AcquireLock acquires the exclusive lock on <gitCommonDir>/shall.lock that keeps write commands
// apart, waiting if held (ywmxmtwwgwpmrkzt:4442007ed673cda9d2464d371b4592001b1f8f70942ebc012252485a583559a9).
func AcquireLock(gitCommonDir string) (*Lock, error) {
	l := &Lock{}
	for _, name := range []string{gateName, lockName} {
		f, err := os.OpenFile(filepath.Join(gitCommonDir, name), os.O_CREATE|os.O_RDWR, 0644)
		if err == nil {
			l.files = append(l.files, f)
			err = lockFile(f, true)
		}
		if err != nil {
			l.Release()
			return nil, fmt.Errorf("lock %s: %w", name, err)
		}
	}
	l.held = gitCommonDir
	gitx.HoldLock(l.held)
	return l, nil
}

// AcquireReadLock keeps write commands out while files are read, so that a reader sees the state
// before or after a change (jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310).
// Reading never fails because of the lock: it returns nil, which is safe to release, if the Git
// directory cannot be locked, or if this process was started by the command that holds the lock.
func AcquireReadLock(gitCommonDir string) *Lock {
	if slices.Contains(gitx.LocksHeldByParents(), gitCommonDir) {
		return nil
	}
	gate := lockShared(filepath.Join(gitCommonDir, gateName))
	defer gate.Release()
	return lockShared(filepath.Join(gitCommonDir, lockName))
}

func lockShared(path string) *Lock {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		// a writer must find the file locked, so create it if the directory allows
		f, err = os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0644)
	}
	if err != nil {
		return nil
	}
	l := &Lock{files: []*os.File{f}}
	if err := lockFile(f, false); err != nil {
		l.Release()
		return nil
	}
	return l
}

// Release releases the lock and closes the file descriptors.
func (l *Lock) Release() {
	if l == nil {
		return
	}
	for _, f := range slices.Backward(l.files) {
		//nolint:errcheck // best-effort lock release during defer/teardown
		_ = unlockFile(f)
		//nolint:errcheck // best-effort file close during defer/teardown
		_ = f.Close()
	}
	l.files = nil
	if l.held != "" {
		gitx.DropLock(l.held)
		l.held = ""
	}
}
