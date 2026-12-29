package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// commitAttributes appends lines to .gitattributes and commits them with Git, past the hook.
func commitAttributes(t *testing.T, dir, lines string) {
	t.Helper()
	path := filepath.Join(dir, ".gitattributes")
	mustWriteFile(t, path, append(mustReadFile(t, path), lines...), 0o644)
	mustGit(t, dir, "commit", "-q", "--no-verify", "-a", "-m", "attributes")
}

// Checks:
// - swmqpkkrygqyrpyz:d0f0f96473a05da915cdbf2f8a5f7eb17813a3714da75f90f88f082f69847f4a
func TestMergeKeepsAttributeLinesOfBothSides(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		theirs string
		code   int
		want   string
	}{
		"both kept":           {"*.pdf binary\n", 0, "* -text\n*.md diff\n*.pdf binary\n"},
		"a line breaks rules": {"*.toml text\n", 2, "* -text\n*.md diff\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			ours := mustCurrentBranch(t, dir)
			mustCLI(t, dir, "plumbing", "branch", "b")
			commitAttributes(t, dir, tc.theirs)
			// shall would not leave a branch that breaks the rules
			mustGit(t, dir, "checkout", "-q", ours)
			commitAttributes(t, dir, "*.md diff\n")
			head := mustHeadCommit(t, dir)

			code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "b")
			if code != tc.code {
				t.Fatalf("exit %d: %s%s", code, out, errOut)
			}
			got, err := os.ReadFile(filepath.Join(dir, ".gitattributes"))
			if err != nil || string(got) != tc.want {
				t.Errorf(".gitattributes: %q (%v)", got, err)
			}
			if tc.code != 0 && (mustHeadCommit(t, dir) != head || !strings.Contains(errOut, "gitattributes")) {
				t.Errorf("a failed merge changes nothing and says why: %s", errOut)
			}
		})
	}
}
