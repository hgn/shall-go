package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - vvmtmygnmxvgpqnq:4ae4ca9d6aafdae00953e3ba0648504a60332030559cb919a5e53728fa2571e6
// - gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
// - ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611
// - qgqsrhjssxnrjhkz:42eeaa3ee1d71a3d211205f72fff90de6e7bb3dcd6bf317be7787403b450e221
// - pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57
func TestFailedMergePreservesForeignFiles(t *testing.T) {
	t.Parallel()
	mustGit := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		out, err := gitx.Run(dir, nil, args...)
		if err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
		return out
	}

	setupForeignFiles := func(t *testing.T, dir string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("initial readme\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("initial notes\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "add", "README.md", "notes.txt")
		mustGit(t, dir, "commit", "-m", "add foreign files")
	}

	dirtyForeignFiles := func(t *testing.T, dir string) {
		t.Helper()
		// 1. Staged change to README.md
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("staged readme change\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "add", "README.md")
		// 2. Unstaged change to notes.txt
		if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("unstaged notes change\n"), 0644); err != nil {
			t.Fatal(err)
		}
		// 3. Untracked foreign file
		if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("untracked content\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	assertForeignFilesPreserved := func(t *testing.T, dir, label string) {
		t.Helper()
		// Check staged README.md in both index and worktree
		wtReadme, err := os.ReadFile(filepath.Join(dir, "README.md"))
		if err != nil || string(wtReadme) != "staged readme change\n" {
			t.Errorf("%s: README.md worktree lost! got=%q err=%v", label, string(wtReadme), err)
		}
		idxReadme, err := gitx.Run(dir, nil, "show", ":README.md")
		if err != nil || idxReadme != "staged readme change\n" {
			t.Errorf("%s: README.md staged index lost! got=%q err=%v", label, idxReadme, err)
		}
		// Check unstaged notes.txt
		wtNotes, err := os.ReadFile(filepath.Join(dir, "notes.txt"))
		if err != nil || string(wtNotes) != "unstaged notes change\n" {
			t.Errorf("%s: notes.txt unstaged change lost! got=%q err=%v", label, string(wtNotes), err)
		}
		// Check untracked.txt
		wtUntracked, err := os.ReadFile(filepath.Join(dir, "untracked.txt"))
		if err != nil || string(wtUntracked) != "untracked content\n" {
			t.Errorf("%s: untracked.txt lost! got=%q err=%v", label, string(wtUntracked), err)
		}
		// Ensure no MERGE_HEAD left behind
		if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
			t.Errorf("%s: MERGE_HEAD still exists", label)
		}
	}

	newID := func(t *testing.T, dir, text string) string {
		t.Helper()
		code, out, errOut := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(out), &r)
		return r.Changed[0].ID
	}

	// Case 1: plumbing merge fails due to link cycle (ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611)
	t.Run("link-cycle", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		setupForeignFiles(t, dir)
		idX := newID(t, dir, "X")
		idY := newID(t, dir, "Y")

		_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)

		runCLI(t, dir, "", "plumbing", "branch", "side")
		runCLI(t, dir, "", "link", idY, "depends-on", idX, "-m", "Y->X")
		runCLI(t, dir, "", "plumbing", "branch", br.Current)
		runCLI(t, dir, "", "link", idX, "depends-on", idY, "-m", "X->Y")

		headBefore := mustHeadCommit(t, dir)
		dirtyForeignFiles(t, dir)

		code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 on cycle merge, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dir)
		if headAfter != headBefore {
			t.Errorf("HEAD changed on failed merge: %s -> %s", headBefore, headAfter)
		}
		assertForeignFilesPreserved(t, dir, "link-cycle")
	})

	// Case 2: plumbing merge fails due to non-Shall file conflict (qgqsrhjssxnrjhkz:42eeaa3ee1d71a3d211205f72fff90de6e7bb3dcd6bf317be7787403b450e221)
	t.Run("non-shall-conflict", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		setupForeignFiles(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("base\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "add", "other.txt")
		mustGit(t, dir, "commit", "-m", "add other.txt")

		_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)

		runCLI(t, dir, "", "plumbing", "branch", "side")
		if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("side version\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "add", "other.txt")
		mustGit(t, dir, "commit", "-m", "side other.txt")

		runCLI(t, dir, "", "plumbing", "branch", br.Current)
		if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("main version\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "add", "other.txt")
		mustGit(t, dir, "commit", "-m", "main other.txt")

		headBefore := mustHeadCommit(t, dir)
		dirtyForeignFiles(t, dir)

		code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
		if code != 2 || !strings.Contains(out, "other.txt") {
			t.Fatalf("expected exit 2 naming other.txt, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dir)
		if headAfter != headBefore {
			t.Errorf("HEAD changed on failed merge: %s -> %s", headBefore, headAfter)
		}
		assertForeignFilesPreserved(t, dir, "non-shall-conflict")
	})

	// Case 3: plumbing merge fails due to unsound history (pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57)
	t.Run("unsound-history", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		setupForeignFiles(t, dir)
		idX := newID(t, dir, "X")
		// Add a second log entry to idX on base
		if code, out, errOut := runCLI(t, dir, "", "modify", idX, "--text", "X v2", "-m", "v2", "--json"); code != 0 {
			t.Fatalf("modify failed: %d %s %s", code, out, errOut)
		}

		_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)

		// On side, tamper-rewrite idX by deleting the second log entry and resetting it to v1
		// (valid snapshot state on its own, but missing a log entry from base -> unsound in history!)
		runCLI(t, dir, "", "plumbing", "branch", "side")
		// Checkout idX from HEAD~1 so it is internally valid but missing the v2 log entry!
		mustGit(t, dir, "checkout", "HEAD~1", "--", "requirements/"+core.StripReqIDPrefix(idX))
		// Also rebuild shall.index to match
		mustGit(t, dir, "checkout", "HEAD~1", "--", "shall.index")
		mustGit(t, dir, "commit", "--no-verify", "-m", "tamper drop log entry")

		runCLI(t, dir, "", "plumbing", "branch", br.Current)
		// Add an unrelated requirement on main so it's a 3-way merge
		newID(t, dir, "Y")

		headBefore := mustHeadCommit(t, dir)
		dirtyForeignFiles(t, dir)

		code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 on unsound merge, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dir)
		if headAfter != headBefore {
			t.Errorf("HEAD changed on failed merge: %s -> %s", headBefore, headAfter)
		}
		assertForeignFilesPreserved(t, dir, "unsound-history")
	})

	// Case 4: shall sync fails due to link cycle and preserves foreign files
	t.Run("sync-link-cycle", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "remote.git")
		mustGit(t, "", "init", "--bare", bare)

		dirA := initTestRepo(t)
		setupForeignFiles(t, dirA)
		idX := newID(t, dirA, "X")
		idY := newID(t, dirA, "Y")
		mustGit(t, dirA, "remote", "add", "origin", bare)
		_, brOut, _ := runCLI(t, dirA, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)
		mustGit(t, dirA, "push", "-u", "origin", br.Current)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		if code, out, errOut := runCLI(t, t.TempDir(), "", "clone", bare, dirB, "--json"); code != 0 {
			t.Fatalf("clone failed: %d %s %s", code, out, errOut)
		}
		mustGit(t, dirB, "config", "user.name", "Test B")
		mustGit(t, dirB, "config", "user.email", "b@example.com")

		// B links Y->X and syncs to bare
		if code, out, errOut := runCLI(t, dirB, "", "link", idY, "depends-on", idX, "-m", "Y->X", "--json"); code != 0 {
			t.Fatalf("link B failed: %d %s %s", code, out, errOut)
		}
		if code, out, errOut := runCLI(t, dirB, "", "sync", "--json"); code != 0 {
			t.Fatalf("sync B failed: %d %s %s", code, out, errOut)
		}

		// A links X->Y, dirties foreign files, and runs sync (must fail cleanly)
		if code, out, errOut := runCLI(t, dirA, "", "link", idX, "depends-on", idY, "-m", "X->Y", "--json"); code != 0 {
			t.Fatalf("link A failed: %d %s %s", code, out, errOut)
		}
		headBefore := mustHeadCommit(t, dirA)
		dirtyForeignFiles(t, dirA)

		code, out, _ := runCLI(t, dirA, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 on sync link-cycle, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dirA)
		if headAfter != headBefore {
			t.Errorf("HEAD changed on failed sync: %s -> %s", headBefore, headAfter)
		}
		assertForeignFilesPreserved(t, dirA, "sync-link-cycle")
	})

	// Case 5: successful 3-way merge also preserves staged, unstaged, and untracked foreign files
	t.Run("successful-merge-preserves-foreign-files", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		setupForeignFiles(t, dir)
		newID(t, dir, "Base")

		_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)

		runCLI(t, dir, "", "plumbing", "branch", "side")
		newID(t, dir, "SideReq")
		runCLI(t, dir, "", "plumbing", "branch", br.Current)
		newID(t, dir, "MainReq")

		dirtyForeignFiles(t, dir)

		code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
		if code != 0 {
			t.Fatalf("expected exit 0 on clean merge, got %d: %s %s", code, out, errOut)
		}
		assertForeignFilesPreserved(t, dir, "successful-merge")
	})
}
