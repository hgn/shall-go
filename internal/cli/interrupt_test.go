package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - tnmxqnykgzmyjwwv:9cb7fa4f08517ad5d8e456df193c2410442df8069813b69507a93d0669536b24
func TestFailedRollbackNamesShallRecover(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// Create .git/index.lock so both StageAndCommit and RollbackShallFiles fail to acquire the Git index lock.
	lockFile := filepath.Join(dir, ".git", "index.lock")
	if err := os.WriteFile(lockFile, []byte("locked"), 0644); err != nil {
		t.Fatalf("create index.lock: %v", err)
	}
	defer func() {
		if err := os.Remove(lockFile); err != nil && !os.IsNotExist(err) {
			t.Errorf("remove lockFile: %v", err)
		}
	}()

	code, out, _ := runCLI(t, dir, "", "new", "--text", "Will fail commit and rollback", "-m", "add", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 when index.lock blocks commit and rollback, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
	if !strings.Contains(out, "shall recover") {
		t.Errorf("failed rollback error must name 'shall recover', got: %s", out)
	}
}
