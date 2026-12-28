package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - tnpthvqxtgkgnqjy:146ac5afd4855948889fa9ccf7b6086fe7fc4afcde3cc2bfc904963df70c7988
func TestNoCommitWithoutBranch(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var res struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", "one", "-m", "add", "--json")), &res)
	one := res.Changed[0].ID
	mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", "two", "-m", "add", "--json")), &res)
	two := res.Changed[0].ID
	branch := mustCurrentBranch(t, dir)
	mustGit(t, dir, "checkout", "-q", "--detach")
	head := mustHeadCommit(t, dir)

	writes := [][]string{
		{"new", "--text", "three", "-m", "m"},
		{"modify", one, "--text", "changed", "-m", "m"},
		// a change that is none at all is refused as well, the branch is missing either way
		{"modify", one, "--text", "one", "-m", "m"},
		{"link", one, "refines", two, "-m", "m"},
		{"group", "add", "gui"},
		{"label", "add", "l"},
		{"field", "add", "x-a", "--type", "string", "--default", ""},
		{"term", "add", "Brake", "--description", "d", "-m", "m"},
		{"snapshot", "new", "--name", "s"},
		{"plumbing", "apply", "-m", "m"},
		{"plumbing", "merge", branch},
		{"plumbing", "push"},
		{"sync"},
	}
	for _, args := range writes {
		code, out, _ := runCLI(t, dir, "new --text x\n", append(args, "--json")...)
		if code != 2 || !strings.Contains(out, "shall plumbing branch") {
			t.Errorf("shall %v: expected exit 2 naming the command, got %d: %s", args, code, out)
		}
	}
	if got := mustHeadCommit(t, dir); got != head {
		t.Errorf("HEAD moved from %s to %s", head, got)
	}
	if status := mustGit(t, dir, "status", "--porcelain", "-uall"); status != "" {
		t.Errorf("expected a clean tree: %s", status)
	}
	mustCLI(t, dir, "show", one)
	mustCLI(t, dir, "list")
	mustCLI(t, dir, "check", "--history")
	mustCLI(t, dir, "recover", "--dry-run")
	mustCLI(t, dir, "plumbing", "branch", branch)
	mustCLI(t, dir, "modify", one, "--text", "changed", "-m", "m")
}

// Checks:
// - tnpthvqxtgkgnqjy:146ac5afd4855948889fa9ccf7b6086fe7fc4afcde3cc2bfc904963df70c7988
func TestRecoverWithoutBranch(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	mustCLI(t, dir, "new", "--text", "one", "-m", "add")
	mustWriteFile(t, filepath.Join(dir, "shall.index"), []byte("broken\n"), 0o644)
	mustGit(t, dir, "commit", "-qam", "break", "--no-verify")
	mustGit(t, dir, "checkout", "-q", "--detach")
	head := mustHeadCommit(t, dir)

	code, out, _ := runCLI(t, dir, "", "recover", "--json")
	if code != 2 || !strings.Contains(out, "shall plumbing branch") {
		t.Errorf("expected exit 2 naming the command, got %d: %s", code, out)
	}
	index, err := os.ReadFile(filepath.Join(dir, "shall.index"))
	if err != nil {
		t.Fatal(err)
	}
	if mustHeadCommit(t, dir) != head || string(index) != "broken\n" {
		t.Errorf("recover changed something")
	}
}
