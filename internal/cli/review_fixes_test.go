package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - 00ac0f44-0791-4ef5-af12-648de4af04be:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611
// - 03558915-e7a2-4773-863b-a84155f5e83c:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
// - 1a84c141-31fe-47a9-86e8-6cbe709f3c55:47e9e2bcfacc683209e0d0c0e6dc5e0444dd35086e383592b8b6e553f94dc70d
func TestMergeCycleFailureCleansUpAndReportsErrors(t *testing.T) {
	dir := initTestRepo(t)
	newID := func(text string) string {
		code, out, errOut := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		_ = json.Unmarshal([]byte(out), &r)
		return r.Changed[0].ID
	}

	idX := newID("Req X")
	idY := newID("Req Y")

	// Branch A: X -> Y; Branch B: Y -> X
	code, out, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	if code != 0 {
		t.Fatalf("branch list failed: %d %s", code, out)
	}
	var br struct {
		Current string `json:"current"`
	}
	_ = json.Unmarshal([]byte(out), &br)
	mainBranch := br.Current

	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", "side", "--json")
	if code != 0 {
		t.Fatalf("branch side failed: %d %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "link", idY, "depends-on", idX, "-m", "Y -> X", "--json")
	if code != 0 {
		t.Fatalf("link Y->X failed: %d %s", code, out)
	}

	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", mainBranch, "--json")
	if code != 0 {
		t.Fatalf("switch main failed: %d %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "link", idX, "depends-on", idY, "-m", "X -> Y", "--json")
	if code != 0 {
		t.Fatalf("link X->Y failed: %d %s", code, out)
	}

	// Merge side into main -> creates cycle X->Y->X -> MUST fail with exit 2 and "errors" containing link-cycle
	code, out, _ = runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 on cycle merge, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
	if !strings.Contains(out, `"errors"`) || !strings.Contains(out, `"link-cycle"`) {
		t.Errorf("expected error.errors with link-cycle in JSON output, got: %s", out)
	}

	// MERGE_HEAD must NOT exist!
	if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Errorf("MERGE_HEAD still exists after failed merge")
	}

	// Subsequent write commands MUST succeed!
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "After failed merge", "-m", "still works", "--json")
	if code != 0 {
		t.Fatalf("subsequent write command failed after failed merge: %d %s %s", code, out, errOut)
	}
}
