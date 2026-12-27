package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - 157765e1-e30a-4785-b793-439ea5c3a078:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3
// - 6a1e97ac-3b4f-403a-b4f2-601ee33a712b:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57
func TestSyncRefusesMissingTermOrTermLogEntry157765e1(t *testing.T) {
	t.Run("local-deleted-term-not-sent", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Widget", "--description", "A widget.", "-m", "add widget")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")

		// Locally delete the term file and commit with --no-verify (valid on its own, unsound in history!)
		h := core.TermHash("Widget")
		_ = os.Remove(filepath.Join(dir, "terms", h+".toml"))
		_, _ = gitx.Run(dir, nil, "add", "-A", "--", "terms")
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "delete widget")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send missing term, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Widget"`) {
			t.Errorf("expected history error naming Widget, got: %s", out)
		}
		originAfter, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite missing term!")
		}
	})

	t.Run("local-dropped-term-log-entry-not-sent", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Gadget", "--description", "v1.", "-m", "v1")
		runCLI(t, dir, "", "term", "modify", "Gadget", "--description", "v2.", "-m", "v2")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")

		// Locally revert term file to v1 (dropping the v2 log entry, valid on its own, unsound in history!)
		h := core.TermHash("Gadget")
		_, _ = gitx.Run(dir, nil, "checkout", "HEAD~1", "--", "terms/"+h+".toml")
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "drop v2 term log entry")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send dropped term log entry, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Gadget"`) {
			t.Errorf("expected history error naming Gadget, got: %s", out)
		}
		originAfter, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite dropped term log entry!")
		}
	})

	t.Run("remote-deleted-term-not-taken-over", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dirA := initTestRepo(t)
		runCLI(t, dirA, "", "term", "add", "Gizmo", "--description", "A gizmo.", "-m", "add gizmo")
		runCLI(t, dirA, "", "sync", bare)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		runCLI(t, t.TempDir(), "", "clone", bare, dirB)
		_, _ = gitx.Run(dirB, nil, "config", "user.name", "B")
		_, _ = gitx.Run(dirB, nil, "config", "user.email", "b@example.com")

		// B tampers and pushes directly via git to bare
		h := core.TermHash("Gizmo")
		_ = os.Remove(filepath.Join(dirB, "terms", h+".toml"))
		_, _ = gitx.Run(dirB, nil, "add", "-A", "--", "terms")
		_, _ = gitx.Run(dirB, nil, "commit", "--no-verify", "-m", "delete gizmo")
		_, _ = gitx.Run(dirB, nil, "push", "origin", "HEAD")

		headBefore, _ := gitx.HeadCommit(dirA)
		code, out, _ := runCLI(t, dirA, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing remote missing term, got %d: %s", code, out)
		}
		headAfter, _ := gitx.HeadCommit(dirA)
		if headAfter != headBefore {
			t.Errorf("dirA HEAD changed on unsound remote sync")
		}
	})
	_ = json.Unmarshal
}
