package repo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/hgn/shall-go/internal/gitx"
)

const (
	// lockName keeps write commands apart, for as long as they run. All worktrees share it.
	lockName = "shall.lock"
	// The others are in the Git directory of a worktree, whose files they are about.
	// filesName is held only while Shall files, the index and HEAD change, so that readers never
	// wait for the network or for an answer.
	filesName = "shall.files"
	// gateName is locked before filesName, so that new readers queue up behind a waiting writer
	// instead of keeping filesName shared for ever.
	gateName = "shall.gate"
	// headName is held by a writer that started from the files of HEAD, so that a reader may take
	// HEAD for the state before the change.
	headName = "shall.head"
)

// Lock is a lock on a repository.
type Lock struct {
	files []*os.File
	// held is the Git directory that child processes are told about.
	held string
}

// AcquireLock acquires the exclusive lock on <gitCommonDir>/shall.lock that keeps write commands
// apart, waiting if held (ywmxmtwwgwpmrkzt:4442007ed673cda9d2464d371b4592001b1f8f70942ebc012252485a583559a9).
func AcquireLock(gitCommonDir string) (*Lock, error) {
	return lockExclusive(gitCommonDir, lockName)
}

// AcquireFileLock keeps readers out while a writer, which holds AcquireLock, changes Shall
// files, the index or HEAD of the worktree. headStandsIn says that these files are those of HEAD
// now, so that a reader may read HEAD instead of waiting for long.
func AcquireFileLock(workTree string, headStandsIn bool) (*Lock, error) {
	gitDir, err := gitx.GitDir(workTree)
	if err != nil {
		return nil, err
	}
	names := []string{gateName, filesName}
	if headStandsIn {
		names = append([]string{headName}, names...)
	}
	l, err := lockExclusive(gitDir, names...)
	if err != nil {
		return nil, err
	}
	// Git runs hooks in this time, and one that reads must not wait for its own parent
	l.held = gitDir
	gitx.HoldLock(l.held)
	return l, nil
}

func lockExclusive(dir string, names ...string) (*Lock, error) {
	l := &Lock{}
	for _, name := range names {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0644)
		if err == nil {
			l.files = append(l.files, f)
			err = lockFile(f, true, true)
		}
		if err != nil {
			l.Release()
			return nil, fmt.Errorf("lock %s: %w", name, err)
		}
	}
	return l, nil
}

// AcquireReadLock keeps changes of the files of a worktree out while they are read, so that a
// reader sees the state before or after a change (jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310).
// Reading never fails because of the lock: it returns nil, which is safe to release, if the Git
// directory cannot be locked, or if this process was started by the command that holds the lock.
func AcquireReadLock(workTree string) *Lock {
	gitDir, ok := lockedByOthers(workTree)
	if !ok {
		return nil
	}
	l, _ := readLock(gitDir, true)
	return l
}

// ReadLockOrHead is AcquireReadLock for a reader that can also read HEAD: if a writer that
// started from HEAD keeps it waiting longer than patience, it says so instead of waiting on. A
// commit can take long, with a slow hook or a passphrase to type.
func ReadLockOrHead(workTree string, patience time.Duration) (lock *Lock, readHead bool) {
	gitDir, ok := lockedByOthers(workTree)
	if !ok {
		return nil, false
	}
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		l, busy := readLock(gitDir, false)
		if !busy {
			return l, false
		}
		if time.Since(start) < patience {
			continue
		}
		head, held := lockShared(filepath.Join(gitDir, headName), false)
		head.Release()
		if held {
			return nil, true
		}
	}
}

// lockedByOthers returns the Git directory in which a reader of workTree has to lock, if any.
func lockedByOthers(workTree string) (string, bool) {
	gitDir, err := gitx.GitDir(workTree)
	if err != nil || slices.Contains(gitx.LocksHeldByParents(), gitDir) {
		return "", false
	}
	return gitDir, true
}

// readLock locks gitDir for reading. busy is only reported without wait.
func readLock(gitDir string, wait bool) (l *Lock, busy bool) {
	gate, busy := lockShared(filepath.Join(gitDir, gateName), wait)
	if busy {
		return nil, true
	}
	defer gate.Release()
	return lockShared(filepath.Join(gitDir, filesName), wait)
}

func lockShared(path string, wait bool) (l *Lock, busy bool) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		// a writer must find the file locked, so create it if the directory allows
		f, err = os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0644)
	}
	if err != nil {
		return nil, false
	}
	l = &Lock{files: []*os.File{f}}
	if err := lockFile(f, false, wait); err != nil {
		l.Release()
		return nil, !wait && isBusy(err)
	}
	return l, false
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
