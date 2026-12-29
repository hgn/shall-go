package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/repo"
)

// readState is what list, show and check say, without the unsent commits.
func readState(t *testing.T, dir, id string) string {
	t.Helper()
	var all strings.Builder
	for _, args := range [][]string{{"list", "--all", "--full"}, {"show", id}, {"check"}, {"check", "--history"}} {
		var out bytes.Buffer
		done := reading(t, dir, &out, args...)
		code := waitFor(t, done, strings.Join(args, " ")+" waits")
		all.WriteString(strings.Join(args, " ") + ": " + string(rune('0'+code)) + "\n" + out.String())
	}
	return all.String()
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadWhileCommitHookBlocks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as hook")
	}
	dir := initTestRepo(t)
	id := newRequirement(t, dir, "one")
	before := readState(t, dir, id)

	tmp := t.TempDir()
	mark, release := filepath.Join(tmp, "committing"), filepath.Join(tmp, "release")
	hook := "#!/bin/sh\n: > '" + mark + "'\nwhile [ ! -e '" + release + "' ]; do sleep 0.05; done\n"
	mustWriteFile(t, filepath.Join(dir, ".git", "hooks", "pre-commit"), []byte(hook), 0o755)
	done := reading(t, dir, io.Discard, "modify", id, "--text", "two", "-m", "two")
	defer func() {
		mustWriteFile(t, release, nil, 0o644)
		if code := waitFor(t, done, "modify does not end"); code != 0 {
			t.Errorf("modify: exit %d", code)
		}
	}()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(mark); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the hook was not started")
		}
	}
	if during := readState(t, dir, id); during != before {
		t.Errorf("during the commit:\n%s\nbefore:\n%s", during, before)
	}
}

// Checks:
// - jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310
func TestReadHeadInsteadOfFilesThatChange(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	newRequirement(t, dir, "committed")
	other := filepath.Join(t.TempDir(), "other")
	mustCLI(t, dir, "plumbing", "branch", "b", "--worktree", other)
	index := filepath.Join(dir, "shall.index")
	good := mustReadFile(t, index)

	for name, tc := range map[string]struct {
		headStandsIn bool
		reader       string
		waits        bool
	}{
		"the writer started from HEAD": {true, dir, false},
		// recover --discard and init have no commit that shows the state before
		"the writer did not":                {false, dir, true},
		"a worktree has files of its own":   {false, other, false},
		"and does not fall back to another": {true, other, false},
	} {
		t.Run(name, func(t *testing.T) {
			mustWriteFile(t, index, []byte("half written\n"), 0o644)
			defer mustWriteFile(t, index, good, 0o644)
			lock, err := repo.AcquireFileLock(dir, tc.headStandsIn)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Release()
			var out bytes.Buffer
			done := reading(t, tc.reader, &out, "check")
			if tc.waits {
				select {
				case code := <-done:
					t.Fatalf("did not wait, exit %d: %s", code, out.String())
				case <-time.After(2 * headPatience):
				}
				lock.Release()
			}
			code := waitFor(t, done, "check does not end")
			// only after waiting the half written file of this worktree is what is there
			if want := map[bool]int{true: 1}[tc.waits]; code != want {
				t.Errorf("exit %d, want %d: %s", code, want, out.String())
			}
		})
	}
}
