package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/repo"
)

// hangingSSH makes every ssh connection of Git hang. The returned functions wait until one hangs
// and let all of them fail.
func hangingSSH(t *testing.T) (connected, hangUp func()) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as ssh")
	}
	dir := t.TempDir()
	mark, release := filepath.Join(dir, "connected"), filepath.Join(dir, "release")
	script := filepath.Join(dir, "ssh")
	mustWriteFile(t, script, []byte("#!/bin/sh\n: > '"+mark+"'\n"+
		"while [ ! -e '"+release+"' ]; do sleep 0.05; done\nexit 1\n"), 0o755)
	t.Setenv("GIT_SSH_COMMAND", "'"+script+"'")
	t.Setenv("GIT_SSH_VARIANT", "ssh")
	hangUp = func() { mustWriteFile(t, release, nil, 0o644) }
	connected = func() {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(mark); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("ssh was not started")
			}
		}
	}
	return connected, hangUp
}

// readsWhileHanging starts a command that uses the network and reads while it hangs.
func readsWhileHanging(t *testing.T, dir, id string, network []string, during func()) {
	t.Helper()
	connected, hangUp := hangingSSH(t)
	done := reading(t, dir, io.Discard, network...)
	// the command must not outlive the test
	defer func() {
		hangUp()
		waitFor(t, done, "the network command does not end")
	}()
	connected()
	for _, args := range [][]string{{"list"}, {"show", id}, {"check"}, {"recover", "--dry-run"}} {
		read := reading(t, dir, io.Discard, args...)
		if code := waitFor(t, read, args[0]+" waits for the network"); code != 0 {
			t.Errorf("%s: exit %d", args[0], code)
		}
	}
	if during != nil {
		during()
	}
}

const hangingURL = "ssh://hang.invalid/repo"

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadWhileSyncHangs(t *testing.T) {
	dir := initTestRepo(t)
	id := newRequirement(t, dir, "one")
	mustGit(t, dir, "remote", "add", "origin", hangingURL)
	readsWhileHanging(t, dir, id, []string{"sync"}, nil)
}

// insteadOf sends every access to path over ssh.
func insteadOf(t *testing.T, path string) {
	t.Helper()
	// Git names the repository without symbolic links, and the temporary directory of macOS is one
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+hangingURL+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", path)
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadWhileRemoteUpdateHangs(t *testing.T) {
	root := t.TempDir()
	partnerRepo(t, root, "near")
	partnerRepo(t, root, "main", "near")
	dir := filepath.Join(root, "main")
	id := newRequirement(t, dir, "one")
	insteadOf(t, filepath.Join(root, "near"))
	readsWhileHanging(t, dir, id, []string{"remote", "update", "near"}, nil)
}

// A clone of a partner that is under way is not there yet for a reader.
//
// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestPartnerCloneAppearsAtOnce(t *testing.T) {
	root := t.TempDir()
	partnerRepo(t, root, "near")
	partnerRepo(t, root, "main", "near")
	mustGit(t, root, "clone", "-q", "main", "copy")
	dir := filepath.Join(root, "copy")
	common := gitCommonDir(t, dir)
	cache := repo.PartnerCacheDir(common, filepath.Join(root, "near"))
	insteadOf(t, filepath.Join(root, "near"))

	connected, hangUp := hangingSSH(t)
	done := reading(t, dir, io.Discard, "plumbing", "fetch")
	defer func() {
		hangUp()
		waitFor(t, done, "fetch does not end")
		left, err := filepath.Glob(filepath.Join(filepath.Dir(cache), "*"))
		if err != nil || len(left) > 0 {
			t.Errorf("a failed clone left %v (%v)", left, err)
		}
	}()
	connected()
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("the partner is visible before it is complete: %v", err)
	}
	code, out, errOut := runCLI(t, dir, "", "check")
	if code != 1 || !strings.Contains(out, "remote-missing") {
		t.Errorf("check: exit %d: %s%s", code, out, errOut)
	}
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestWhatChangesFilesWaitsForReaders(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	newRequirement(t, dir, "one")
	mustCLI(t, dir, "plumbing", "branch", "old")
	newRequirement(t, dir, "two")
	for _, args := range [][]string{
		{"new", "--text", "three", "-m", "m"},
		{"plumbing", "branch", "main"},
		{"plumbing", "merge", "old"}, // a fast-forward
		{"plumbing", "branch", "main"},
		{"new", "--text", "four", "-m", "m"},
		{"plumbing", "branch", "old"},
		{"new", "--text", "five", "-m", "m"},
		{"plumbing", "branch", "main"},
		{"plumbing", "merge", "old"}, // a merge commit
	} {
		lock := repo.AcquireReadLock(gitCommonDir(t, dir))
		done := reading(t, dir, io.Discard, args...)
		select {
		case code := <-done:
			t.Errorf("%v did not wait, exit %d", args, code)
			lock.Release()
		case <-time.After(300 * time.Millisecond):
			lock.Release()
			if code := waitFor(t, done, strings.Join(args, " ")+" does not end"); code != 0 {
				t.Errorf("%v: exit %d", args, code)
			}
		}
	}

	mustWriteFile(t, filepath.Join(dir, "shall.index"), []byte("broken\n"), 0o644)
	lock := repo.AcquireReadLock(gitCommonDir(t, dir))
	done := reading(t, dir, io.Discard, "recover", "--discard")
	select {
	case code := <-done:
		t.Errorf("recover did not wait, exit %d", code)
		lock.Release()
	case <-time.After(300 * time.Millisecond):
		lock.Release()
		if code := waitFor(t, done, "recover does not end"); code != 0 {
			t.Errorf("recover: exit %d", code)
		}
	}
}

func newRequirement(t *testing.T, dir, text string) string {
	t.Helper()
	var res struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", text, "-m", "m", "--json")), &res)
	return res.Changed[0].ID
}
