package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initBareAndWork(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	if _, err := Run("", nil, "init", "--bare", bare); err != nil {
		t.Fatalf("init bare: %v", err)
	}
	work := filepath.Join(base, "work")
	if err := os.MkdirAll(work, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := Run(work, nil, "init"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	if _, err := Run(work, nil, "config", "user.name", "Test"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if _, err := Run(work, nil, "config", "user.email", "test@example.org"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
	return bare, work
}

func TestRepoHelpersAndBranchResolution(t *testing.T) {
	t.Parallel()
	bare, work := initBareAndWork(t)

	top, common, err := FindRepoRoot(work)
	fiTop, statTopErr := os.Stat(top)
	fiWork, statWorkErr := os.Stat(work)
	if err != nil || statTopErr != nil || statWorkErr != nil || !os.SameFile(fiTop, fiWork) || !strings.HasSuffix(common, ".git") {
		t.Fatalf("FindRepoRoot = (%q, %q, %v)", top, common, err)
	}
	if HasCommits(work) {
		t.Fatalf("fresh repo should have no commits")
	}

	// Create first commit
	if err := os.WriteFile(filepath.Join(work, "shall.toml"), []byte("spec-version = \"0.1\"\n"), 0644); err != nil {
		t.Fatalf("write shall.toml: %v", err)
	}
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	c1, err := StageAndCommit(work, "init", ts)
	if err != nil {
		t.Fatalf("StageAndCommit c1: %v", err)
	}
	if !HasCommits(work) {
		t.Fatalf("expected HasCommits true")
	}
	branch, err := CurrentBranch(work)
	if err != nil || branch == "" {
		t.Fatalf("CurrentBranch = (%q, %v)", branch, err)
	}
	if _, err := Run(work, nil, "remote", "add", "origin", bare); err != nil {
		t.Fatalf("remote add: %v", err)
	}
	if _, err := Run(work, nil, "push", "-u", "origin", branch); err != nil {
		t.Fatalf("push: %v", err)
	}

	// Advance local branch by one commit so local (c2) != origin (c1)
	if err := os.WriteFile(filepath.Join(work, "shall.index"), []byte(""), 0644); err != nil {
		t.Fatalf("write shall.index: %v", err)
	}
	c2, err := StageAndCommit(work, "second", ts.Add(time.Minute))
	if err != nil {
		t.Fatalf("StageAndCommit c2: %v", err)
	}

	// ResolveBranchCommit: plain name -> local (c2), origin/<name> -> origin (c1)
	gotLocal, err := ResolveBranchCommit(work, branch)
	if err != nil || gotLocal != c2 {
		t.Errorf("ResolveBranchCommit(%q) = (%q, %v), want %q", branch, gotLocal, err, c2)
	}
	gotOrigin, err := ResolveBranchCommit(work, "origin/"+branch)
	if err != nil || gotOrigin != c1 {
		t.Errorf("ResolveBranchCommit(origin/%s) = (%q, %v), want %q", branch, gotOrigin, err, c1)
	}
	if _, err := ResolveBranchCommit(work, "no-such-branch"); err == nil {
		t.Errorf("expected error for unknown branch")
	}

	// ResolveCommitID: accepts hex prefix, rejects branch names / HEAD~1
	if got, err := ResolveCommitID(work, c1[:8]); err != nil || got != c1 {
		t.Errorf("ResolveCommitID(%s) = (%q, %v), want %q", c1[:8], got, err, c1)
	}
	for _, bad := range []string{"HEAD", "HEAD~1", branch, "abc"} {
		if _, err := ResolveCommitID(work, bad); err == nil {
			t.Errorf("ResolveCommitID(%q) should fail", bad)
		}
	}

	// SyncNeeded reports 1 unsent commit
	sn := SyncNeeded(work)
	if sn == nil || sn.Unsent != 1 || sn.Unmerged != 0 {
		t.Errorf("SyncNeeded = %+v, want {Unsent:1 Unmerged:0}", sn)
	}

	// BatchReader reads root tree and blob
	br, err := NewBatchReader(work, c2)
	if err != nil {
		t.Fatalf("NewBatchReader: %v", err)
	}
	defer br.Close()
	entries, err := br.ReadTree(c2 + "^{tree}")
	if err != nil || len(entries) < 2 {
		t.Fatalf("ReadTree = (%v, %v)", entries, err)
	}
}

func TestHooksAndRollbackShallFiles(t *testing.T) {
	t.Parallel()
	_, work := initBareAndWork(t)
	_, common, err := FindRepoRoot(work)
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}

	// InstallHooks creates hooks, keeps existing custom hooks unchanged
	customPath := filepath.Join(common, "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(customPath), 0755); err != nil {
		t.Fatalf("mkdir hooks: %v", err)
	}
	const customContent = "#!/bin/sh\nexit 0\n"
	if err := os.WriteFile(customPath, []byte(customContent), 0755); err != nil {
		t.Fatalf("write custom hook: %v", err)
	}
	if err := InstallHooks(common); err != nil {
		t.Fatalf("InstallHooks: %v", err)
	}
	got, err := os.ReadFile(customPath)
	if err != nil {
		t.Fatalf("read custom hook: %v", err)
	}
	if string(got) != customContent {
		t.Errorf("InstallHooks modified existing hook: %q", string(got))
	}

	// RenewHooksIfOutdated renews v1 hook byte-for-byte
	if err := os.WriteFile(customPath, []byte(knownEarlierHooks[0]), 0755); err != nil {
		t.Fatalf("write v1 hook: %v", err)
	}
	RenewHooksIfOutdated(work, common)
	got, err = os.ReadFile(customPath)
	if err != nil {
		t.Fatalf("read renewed hook: %v", err)
	}
	if !strings.Contains(string(got), "SHALL_COMMIT") || !strings.Contains(string(got), "terms") {
		t.Errorf("expected v1 hook to be renewed, got: %s", string(got))
	}

	// RollbackShallFiles reverts Shall files while preserving foreign files
	if err := os.WriteFile(filepath.Join(work, "shall.toml"), []byte("spec-version = \"0.1\"\n"), 0644); err != nil {
		t.Fatalf("write shall.toml: %v", err)
	}
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	if _, err := StageAndCommit(work, "init", ts); err != nil {
		t.Fatalf("StageAndCommit: %v", err)
	}
	// Dirty a Shall file and create an untracked foreign file
	if err := os.WriteFile(filepath.Join(work, "shall.toml"), []byte("corrupted\n"), 0644); err != nil {
		t.Fatalf("corrupt shall.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("keep me\n"), 0644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	if err := RollbackShallFiles(work); err != nil {
		t.Fatalf("RollbackShallFiles: %v", err)
	}
	dirty, err := ShallUncommittedFiles(work)
	if err != nil || len(dirty) != 0 {
		t.Errorf("expected clean Shall files after rollback, got %v (err=%v)", dirty, err)
	}
	if b, err := os.ReadFile(filepath.Join(work, "README.md")); err != nil || string(b) != "keep me\n" {
		t.Errorf("RollbackShallFiles touched foreign file README.md")
	}
}
