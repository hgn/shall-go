package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - 0174dd4b-b42c-4d0d-a733-ba478acedb4f:df98008de2241be7502c4dab219e8d5519ee28a2cc625105f3b224bc4d13e1a2
// - 4ad45c76-5622-4594-abc1-47a3630c8f6c:8697b62f77ebc53636ec96c6c074dba7accb31b88bcec620f08db3bf2e8e84a1
// - 5eb2c1dd-a188-48b1-b00c-d616b71b08ba:0aecce87bbeec47185d072699248f03c5e70a814c96a3e68b371c3750f701667
// - 76a9cf94-2584-4eba-b849-dc9f7c578897:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e
// - 23527771-6b1b-4b5e-ac0f-c9fa89ad56e5:9a39fa2c4d650626bc7c7f94bec9cb389ef60d238ed1ef9c89ad24a20b455134
// - 41088d6c-d52a-4ed8-9798-81454c9d022e:97f4025a3d25ce8071353dc131cc814cbf70f2011677b6b5ba01bb62e145d619
// - 642d5eb9-3f78-4698-be0c-eaf091a98131:d5323d023749b1e6f5303227729bad4074a5ada9420204bcdd6f4e82cceda547
// - 9b92cf20-2cc0-4429-89ee-ea520de8a1ea:a23481a9b1168feb83cf4093ba9828cd546b9e57f7d8a8a26ca81a92b426803a
// - a1d3afef-d24c-481c-849f-d860492ec7b6:0c6fd4375486346ffd9c2fae1e2242b5f01a07b51f3b7de7d8a08cac446345c5
// - 499c8a20-2027-4660-97f7-2d456a456b3d:6439c33be6604c622efd1028fa4efaf2d1f62194c85d57b10178b5c0ce669cd5
// - f4ed3f16-0855-4c2e-8044-86b1be1e0d0c:5226118a454728e8feca16efbfb00ebb3bfaa0eff1cf568ca0cb87cf6a40e0d7
func TestHistoryAndRecover(t *testing.T) {
	dir := initTestRepo(t)
	code, out, _ := runCLI(t, dir, "", "new", "--text", "Keep me", "-m", "initial", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s", code, out)
	}
	var newResp struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &newResp)
	id := newResp.Changed[0].ID

	// Valid repo: recover is a no-op (9b92cf20)
	code, out, _ = runCLI(t, dir, "", "recover", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Fatalf("expected no-op recover: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "recover", []byte(out))

	// Corrupt repo in a direct git commit (bypassing hook via --no-verify)
	_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.toml text\n"), 0644)
	_, _ = gitx.Run(dir, nil, "add", ".gitattributes")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "bad commit")

	// Also add an uncommitted change
	_ = os.WriteFile(filepath.Join(dir, "shall.index"), []byte("corrupt\n"), 0644)

	// Recover without --discard must fail (41088d6c)
	code, out, _ = runCLI(t, dir, "", "recover", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 without --discard, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Recover --discard --dry-run succeeds without committing (a1d3afef)
	code, out, _ = runCLI(t, dir, "", "recover", "--discard", "--dry-run", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) || !strings.Contains(out, `"shall.index"`) {
		t.Fatalf("dry-run recover unexpected: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "recover", []byte(out))

	// Recover --discard restores valid commit
	code, out, errOut := runCLI(t, dir, "", "recover", "--discard", "--json")
	if code != 0 {
		t.Fatalf("recover --discard failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "recover", []byte(out))

	// check --history should now succeed with history-repaired notice (76a9cf94)
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 || !strings.Contains(out, `"history-repaired"`) {
		t.Fatalf("expected history-repaired notice: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))

	// Now simulate a history-tampering commit: delete the requirement and clear shall.index
	// (valid on its own, but NOT sound in history!)
	_ = os.RemoveAll(filepath.Join(dir, "requirements", id))
	_ = os.WriteFile(filepath.Join(dir, "shall.index"), []byte{}, 0644)
	_, _ = gitx.Run(dir, nil, "add", "-A")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "silently delete requirement")

	// Regular check passes, but check --history fails with "history" error naming id!
	code, _, _ = runCLI(t, dir, "", "check", "--json")
	if code != 0 {
		t.Fatalf("expected regular check to pass on self-consistent tampered state, got %d", code)
	}
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 1 || !strings.Contains(out, `"history"`) || !strings.Contains(out, id) {
		t.Fatalf("expected history error naming %s: code=%d out=%s", id, code, out)
	}
	validateJSONSchema(t, "check", []byte(out))

	// recover --history restores the newest sound commit!
	code, out, errOut = runCLI(t, dir, "", "recover", "--history", "--json")
	if code != 0 {
		t.Fatalf("recover --history failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "recover", []byte(out))

	// Requirement is back and check --history is sound again!
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 || !strings.Contains(out, `"history-repaired"`) {
		t.Fatalf("expected sound history after recover --history: code=%d out=%s", code, out)
	}
}
