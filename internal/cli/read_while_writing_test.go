package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// reading runs a command in the background and reports its exit code.
func reading(t *testing.T, dir string, stdout io.Writer, args ...string) <-chan int {
	t.Helper()
	done := make(chan int, 1)
	app := &App{WorkDir: dir, Stdin: strings.NewReader(""), Stdout: stdout, Stderr: io.Discard}
	go func() { done <- app.Run(args) }()
	return done
}

func waitFor(t *testing.T, done <-chan int, what string) int {
	t.Helper()
	select {
	case code := <-done:
		return code
	case <-time.After(20 * time.Second):
		t.Fatal(what)
		return 0
	}
}

func gitCommonDir(t *testing.T, dir string) string {
	t.Helper()
	_, common, err := gitx.FindRepoRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return common
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadersWaitForTheWriter(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	common := gitCommonDir(t, dir)
	for _, args := range [][]string{
		{"list"}, {"check"}, {"group"}, {"label"}, {"field"}, {"term"}, {"snapshot"},
		{"remote"}, {"graph"}, {"prime"},
	} {
		t.Run(args[0], func(t *testing.T) {
			lock, err := repo.AcquireFileLock(common)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Release()
			done := reading(t, dir, io.Discard, args...)
			select {
			case code := <-done:
				t.Fatalf("did not wait, exit %d", code)
			case <-time.After(200 * time.Millisecond):
			}
			lock.Release()
			if code := waitFor(t, done, "still waiting after the writer finished"); code != 0 {
				t.Fatalf("exit %d", code)
			}
		})
	}
}

// writeHook is a writer that the output of a reader starts, as a slow pipe would let it.
type writeHook struct {
	common string
	once   sync.Once
	err    error
}

func (w *writeHook) Write(p []byte) (int, error) {
	w.once.Do(func() {
		locked := make(chan error, 1)
		go func() {
			lock, err := repo.AcquireFileLock(w.common)
			lock.Release()
			locked <- err
		}()
		select {
		case w.err = <-locked:
		case <-time.After(10 * time.Second):
			w.err = os.ErrDeadlineExceeded
		}
	})
	return len(p), nil
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadersPrintWithoutTheLock(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	mustCLI(t, dir, "new", "--text", "one", "-m", "m")
	for _, cmd := range []string{"list", "check", "prime"} {
		out := &writeHook{common: gitCommonDir(t, dir)}
		app := &App{WorkDir: dir, Stdin: strings.NewReader(""), Stdout: out, Stderr: io.Discard}
		// prime writes its fixed text before it looks at the repository
		if code := app.Run([]string{cmd}); code != 0 || out.err != nil {
			t.Errorf("%s: exit %d, writer: %v", cmd, code, out.err)
		}
	}
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadersDoNotStarveWriters(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	common := gitCommonDir(t, dir)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				lock := repo.AcquireReadLock(common)
				time.Sleep(2 * time.Millisecond)
				lock.Release()
			}
		})
	}
	defer wg.Wait()
	defer close(stop)
	done := make(chan int, 1)
	go func() {
		for range 20 {
			lock, err := repo.AcquireFileLock(common)
			if err != nil {
				done <- 1
				return
			}
			lock.Release()
		}
		done <- 0
	}()
	if waitFor(t, done, "readers starve the writer") != 0 {
		t.Fatal("writer failed to lock")
	}
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadersWorkWithoutWriteAccess(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not keep this user out")
	}
	for name, lockExists := range map[string]bool{"lock files": true, "no lock files": false} {
		t.Run(name, func(t *testing.T) {
			dir := initTestRepo(t)
			git := filepath.Join(dir, ".git")
			if !lockExists {
				for _, f := range []string{"shall.files", "shall.gate"} {
					if err := os.Remove(filepath.Join(git, f)); err != nil && !os.IsNotExist(err) {
						t.Fatal(err)
					}
				}
			}
			if err := os.Chmod(git, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(git, 0o755); err != nil {
					t.Error(err)
				}
			})
			var out bytes.Buffer
			done := reading(t, dir, &out, "list")
			if code := waitFor(t, done, "list does not end"); code != 0 {
				t.Fatalf("exit %d: %s", code, out.String())
			}
		})
	}
}

// A hook that Git runs for a write command may read, it must not wait for its own parent.
//
// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadingInsideAWriteCommandDoesNotWait(t *testing.T) {
	dir := initTestRepo(t)
	common := gitCommonDir(t, dir)
	seen := filepath.Join(t.TempDir(), "seen")
	hook := "#!/bin/sh\nprintf %s \"$SHALL_LOCK_HELD\" > '" + filepath.ToSlash(seen) + "'\n"
	if err := os.WriteFile(filepath.Join(common, "hooks", "post-merge"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	mustCLI(t, dir, "new", "--text", "one", "-m", "m")
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustCLI(t, dir, "new", "--text", "two", "-m", "m")
	mustCLI(t, dir, "plumbing", "branch", "main")
	mustCLI(t, dir, "plumbing", "merge", "b")
	held, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("SHALL_LOCK_HELD", string(held))
	lock, err := repo.AcquireFileLock(common)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	done := reading(t, dir, io.Discard, "list")
	if code := waitFor(t, done, "reader waits for the writer that started it"); code != 0 {
		t.Fatalf("exit %d", code)
	}
}
