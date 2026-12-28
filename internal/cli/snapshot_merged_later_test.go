package cli

import (
	"strings"
	"testing"
)

type snapshotView struct {
	Requirement struct {
		Version string
		Log     []struct{ ID, Message string }
		Omitted []string
	}
}

func showAt(t *testing.T, dir, id, snapshot string) snapshotView {
	t.Helper()
	var v snapshotView
	out := mustCLI(t, dir, "show", id, "--snapshot", snapshot, "--full", "--log", "--json")
	mustUnmarshal(t, []byte(out), &v)
	return v
}

func logMessages(v snapshotView) string {
	var m []string
	for _, e := range v.Requirement.Log {
		m = append(m, e.Message)
	}
	return strings.Join(m, " ")
}

// Checks:
// - whmwzxxrvzjxrgqk:8d9a97bfb998a2306beb2c8392705f70f485cf2151368b4bff1254eba580aba3
// - pxjxvnzsqkzvjxzx:0226d63983b32781029d3c9a1196327d718e726f90e663b55d602e86285b02a0
// - jrjjnhmwnwyhqjnp:a0bf219836f820e3a8c2b1bce81c59c20b93d29d3db96035a985aa5726d67640
func TestSnapshotIgnoresEntriesMergedLater(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var res struct{ Changed []struct{ ID, To string } }
	mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", "one", "-m", "add", "--json")), &res)
	id := res.Changed[0].ID
	ours := mustCurrentBranch(t, dir)
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustUnmarshal(t, []byte(mustCLI(t, dir, "modify", id, "--text", "two", "-m", "two", "--json")), &res)
	other := res.Changed[0].To
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "modify", id, "--rationale", "why", "-m", "why")
	mustCLI(t, dir, "snapshot", "new", "--name", "r")
	before := showAt(t, dir, id, "r")

	// The other branch goes first in the log of the merge.
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustCLI(t, dir, "plumbing", "merge", ours, "--mine", id, "-m", "decided")
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "plumbing", "merge", "b")

	after := showAt(t, dir, id, "r")
	if got := logMessages(after); got != "add why" {
		t.Errorf("log at the snapshot: %s", got)
	}
	if strings.Join(after.Requirement.Omitted, ",") != strings.Join(before.Requirement.Omitted, ",") {
		t.Errorf("omitted changed from %v to %v", before.Requirement.Omitted, after.Requirement.Omitted)
	}
	short := mustCLI(t, dir, "show", id, "--snapshot", "r", "--json")
	if strings.Contains(short, `"versions"`) {
		t.Errorf("only one version existed then: %s", short)
	}
	code, out, _ := runCLI(t, dir, "", "outdated", id+":"+other, "--snapshot", "r", "--json")
	if code != 1 || !strings.Contains(out, `"unknown"`) {
		t.Errorf("a version of another branch is unknown in the snapshot, got %d: %s", code, out)
	}
}

// Checks:
// - whmwzxxrvzjxrgqk:8d9a97bfb998a2306beb2c8392705f70f485cf2151368b4bff1254eba580aba3
func TestSnapshotKeepsOrderOfItsLog(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var res struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", "one", "-m", "add", "--json")), &res)
	id := res.Changed[0].ID
	ours := mustCurrentBranch(t, dir)
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustCLI(t, dir, "modify", id, "--rationale", "b", "-m", "b")
	mustCLI(t, dir, "plumbing", "branch", "old-b")
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "modify", id, "--rationale", "own", "-m", "own")
	mustCLI(t, dir, "plumbing", "branch", "old-own")
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "plumbing", "merge", "old-b", "--mine", id, "-m", "first")
	mustCLI(t, dir, "snapshot", "new", "--name", "r")

	// The same two changes are merged in the other order and then meet the first merge.
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustCLI(t, dir, "plumbing", "merge", "old-own", "--mine", id, "-m", "second")
	mustCLI(t, dir, "plumbing", "merge", ours, "--mine", id, "-m", "third")
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "plumbing", "merge", "b")

	if got := logMessages(showAt(t, dir, id, "r")); got != "add own b first" {
		t.Errorf("log at the snapshot: %s", got)
	}
}
