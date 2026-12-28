package gitx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// lockEnv names the Git directories whose lock a parent of this process holds. Git runs hooks
// for write commands, and a hook that reads must not wait for its own parent.
const lockEnv = "SHALL_LOCK_HELD"

var held struct {
	sync.Mutex
	dirs []string
}

// HoldLock tells the processes that are started from now on that the lock of dir is held.
func HoldLock(dir string) {
	held.Lock()
	defer held.Unlock()
	held.dirs = append(held.dirs, dir)
}

// DropLock undoes HoldLock.
func DropLock(dir string) {
	held.Lock()
	defer held.Unlock()
	if i := slices.Index(held.dirs, dir); i >= 0 {
		held.dirs = slices.Delete(held.dirs, i, i+1)
	}
}

// LocksHeldByParents returns the Git directories whose lock a parent of this process holds.
func LocksHeldByParents() []string {
	return filepath.SplitList(os.Getenv(lockEnv))
}

// childEnv returns the environment of a child process with the additions env, nil to inherit.
func childEnv(env []string) []string {
	held.Lock()
	defer held.Unlock()
	if len(held.dirs) > 0 {
		dirs := append(LocksHeldByParents(), held.dirs...)
		env = append(env[:len(env):len(env)], lockEnv+"="+strings.Join(dirs, string(os.PathListSeparator)))
	}
	if len(env) == 0 {
		return nil
	}
	return append(os.Environ(), env...)
}
