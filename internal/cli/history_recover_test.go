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
// - ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0
// - mtxmnwqpnpjjnsmv:8697b62f77ebc53636ec96c6c074dba7accb31b88bcec620f08db3bf2e8e84a1
// - nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b
// - qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e
// - jknjqqqhpvhvvnyw:9a39fa2c4d650626bc7c7f94bec9cb389ef60d238ed1ef9c89ad24a20b455134
// - mhgrrxpwxnjtyxrq:97f4025a3d25ce8071353dc131cc814cbf70f2011677b6b5ba01bb62e145d619
// - pmjxnyvskzqrpsry:d5323d023749b1e6f5303227729bad4074a5ada9420204bcdd6f4e82cceda547
// - svsjwzjgjwwgmjss:a23481a9b1168feb83cf4093ba9828cd546b9e57f7d8a8a26ca81a92b426803a
// - thxktzyzxjmwrhwm:0c6fd4375486346ffd9c2fae1e2242b5f01a07b51f3b7de7d8a08cac446345c5
// - msswrtjgjgjqppgq:6439c33be6604c622efd1028fa4efaf2d1f62194c85d57b10178b5c0ce669cd5
// - zmyxkzhpgrnnwjyg:5226118a454728e8feca16efbfb00ebb3bfaa0eff1cf568ca0cb87cf6a40e0d7
func TestHistoryAndRecover(t *testing.T) {
	t.Parallel()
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

	// Valid repo: recover is a no-op (svsjwzjgjwwgmjss:a23481a9b1168feb83cf4093ba9828cd546b9e57f7d8a8a26ca81a92b426803a)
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

	// Recover without --discard must fail (mhgrrxpwxnjtyxrq:97f4025a3d25ce8071353dc131cc814cbf70f2011677b6b5ba01bb62e145d619)
	code, out, _ = runCLI(t, dir, "", "recover", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 without --discard, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Recover --discard --dry-run succeeds without committing (thxktzyzxjmwrhwm:0c6fd4375486346ffd9c2fae1e2242b5f01a07b51f3b7de7d8a08cac446345c5)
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

	// check --history should now succeed with history-repaired notice (qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e)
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
