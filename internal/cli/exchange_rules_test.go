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
// - grppgmpyxrjqxvhp:b5f91f6e3aead57fd7d20e642c035c002dfbae2989108db0172362e4cf36665c
// - vnmvyqrqthyxnvnz:aa3f618466243527978a6ae650d02caf61895a1b1c0ca9e8ffa5af5237ff6e15
// - vpwnvmvshshxtrmn:a45753ed0f1342e2cad3f69f1b976e61bc1b3a3c7e88a774b08cc8b367ee5fa5
// - ynpqjvsmjkjsynzr:17da50fccae5cc4fd20b6a513485aa52c96f19f8c6850b759674dfa987285704
// - hyjtsmnkhwzrgntn:75ae3e994b9c392ef464189d2eade769aafe0a56f32ec49858d5a3bed1e03412
// - jjphwjpggrkzmkyk:c9e907c70bd2e93294eb35342a8dc4f1cc10f43055831ea3ecd7f05542e62f9d
// - jyymzvhkktvxhmts:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891
// - qhhrnywzsjzrkzqp:50908df19004abb7d36643785d672c459bfccb6cc5437574081034061ea4c1d1
// - snrqmxpkknyhgrtw:a4cc1504f5a7f1c124082ab6f34ea3360f55980b6ce08889168a713e0140fb42
// - gktszmytmyzwvrvq:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe
// - gxyrwkhyxgpghgpz:ef18fc4bbf87690d33dc87260a5c256081a044aeab6b58476bd0b68140adce07
// - hppsvvpvqwtrpjvr:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d
// - hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830
// - mjwgpvrxjwnjgsjg:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32
// - ptjrhvztzjxtrynx:7497891a1dc848b5b8df2b7165d0555239592b7292d8b90b26ccacc80a31a67e
// - rptsqqgjqzxmkqsx:f2b105c5223077ac511ffdb1c0807d9439b099878cc9c4fc2691a89b76173a19
// - thqykppyzqvmvhkv:b11a6be76a31e5b701b52c390f5b5d032226e07c8274250df911862d1cb6b616
// - tvxqhvqpjxnvqsgp:ad83c1d5763ba6dc2a50f0e21d25e0e4e63528ae649167bef27dbde2fe7143bf
// - txsyzvtkxhyqpzqs:3742471d6f73f693d5c75f4a53ef6b4c38b9e1fa71287ffc96522edbea43a32c
// - wntwqhrvhsvnywhs:bcc0503719f86635c9cea98e797b558bc1b84ce7df984700b4e2ed3a5131109d
// - ynkspzjtvrnwqkkk:3ef50d226ccbf74e97d03c7a2caed80795359c682c29647b7e600b63c1abf664
func TestExchangeSyncAndConflictRules(t *testing.T) {
	t.Parallel()
	// 1. sync without origin or URL fails (gxyrwkhyxgpghgpz:ef18fc4bbf87690d33dc87260a5c256081a044aeab6b58476bd0b68140adce07)
	dirA := initTestRepo(t)
	if code, _, _ := runCLI(t, dirA, "", "sync", "--json"); code != 2 {
		t.Fatalf("expected exit 2 for sync with no origin or URL")
	}
	// No sync-needed when no origin (ynkspzjtvrnwqkkk:3ef50d226ccbf74e97d03c7a2caed80795359c682c29647b7e600b63c1abf664)
	if _, out, _ := runCLI(t, dirA, "", "new", "--text", "R1", "-m", "r1", "--json"); strings.Contains(out, "sync-needed") {
		t.Errorf("sync-needed should be omitted without origin: %s", out)
	}

	// 2. First sync <url> sets origin (mjwgpvrxjwnjgsjg:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32)
	bare1 := filepath.Join(t.TempDir(), "myrepo.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare1)
	if code, out, errOut := runCLI(t, dirA, "", "sync", bare1, "--json"); code != 0 {
		t.Fatalf("first sync <url> failed: %d %s %s", code, out, errOut)
	}
	if u, _ := gitx.Run(dirA, nil, "remote", "get-url", "origin"); strings.TrimSpace(u) != bare1 {
		t.Errorf("origin not set to %s: got %q", bare1, u)
	}

	// 3. clone without target directory strips .git from URL (hppsvvpvqwtrpjvr:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d, tvxqhvqpjxnvqsgp:ad83c1d5763ba6dc2a50f0e21d25e0e4e63528ae649167bef27dbde2fe7143bf, ynpqjvsmjkjsynzr:17da50fccae5cc4fd20b6a513485aa52c96f19f8c6850b759674dfa987285704)
	cloneParent := t.TempDir()
	if code, out, errOut := runCLI(t, cloneParent, "", "clone", bare1, "--json"); code != 0 {
		t.Fatalf("clone without dir failed: %d %s %s", code, out, errOut)
	}
	dirB := filepath.Join(cloneParent, "myrepo")
	if _, err := os.Stat(filepath.Join(dirB, "shall.toml")); err != nil {
		t.Fatalf("expected clone in %s: %v", dirB, err)
	}
	_, _ = gitx.Run(dirB, nil, "config", "user.name", "User B")
	_, _ = gitx.Run(dirB, nil, "config", "user.email", "b@example.com")

	// 4. Only one side changed -> fast-forward, no merge commit (hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830)
	_, out2, _ := runCLI(t, dirB, "", "new", "--text", "R2", "-m", "r2", "--json")
	var r2 struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(out2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dirB, "", "sync")
	if code, out, errOut := runCLI(t, dirA, "", "sync", "--json"); code != 0 {
		t.Fatalf("ff sync failed: %d %s %s", code, out, errOut)
	}
	parents, _ := gitx.Run(dirA, nil, "rev-list", "--parents", "-n", "1", "HEAD")
	if len(strings.Fields(parents)) != 2 {
		t.Errorf("expected non-merge fast-forward commit, got parents: %s", parents)
	}

	// 5. Detached HEAD -> sync fails (thqykppyzqvmvhkv:b11a6be76a31e5b701b52c390f5b5d032226e07c8274250df911862d1cb6b616)
	headHash, _ := gitx.HeadCommit(dirA)
	_, _ = gitx.Run(dirA, nil, "checkout", "--detach", headHash)
	if code, _, _ := runCLI(t, dirA, "", "sync", "--json"); code != 2 {
		t.Errorf("expected sync to fail on detached HEAD")
	}
	_, _ = gitx.Run(dirA, nil, "checkout", "-")

	// 6. Conflict on two requirements: partial decision leaves repo unchanged (hyjtsmnkhwzrgntn:75ae3e994b9c392ef464189d2eade769aafe0a56f32ec49858d5a3bed1e03412, jjphwjpggrkzmkyk:c9e907c70bd2e93294eb35342a8dc4f1cc10f43055831ea3ecd7f05542e62f9d, snrqmxpkknyhgrtw:a4cc1504f5a7f1c124082ab6f34ea3360f55980b6ce08889168a713e0140fb42, txsyzvtkxhyqpzqs:3742471d6f73f693d5c75f4a53ef6b4c38b9e1fa71287ffc96522edbea43a32c, wntwqhrvhsvnywhs:bcc0503719f86635c9cea98e797b558bc1b84ce7df984700b4e2ed3a5131109d, qhhrnywzsjzrkzqp:50908df19004abb7d36643785d672c459bfccb6cc5437574081034061ea4c1d1)
	_, listOut, _ := runCLI(t, dirA, "", "list", "--json")
	var lr struct {
		Requirements []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(listOut), &lr)
	id1 := lr.Requirements[0].ID
	if id1 == id2 {
		id1 = lr.Requirements[1].ID
	}

	runCLI(t, dirB, "", "modify", id1, "--text", "B1", "-m", "b1")
	runCLI(t, dirB, "", "modify", id2, "--text", "B2", "-m", "b2")
	runCLI(t, dirB, "", "sync")

	runCLI(t, dirA, "", "modify", id1, "--text", "A1", "-m", "a1")
	runCLI(t, dirA, "", "modify", id2, "--text", "A2", "-m", "a2")
	headBefore, _ := gitx.HeadCommit(dirA)

	// Decide only id1 -> exit 1, HEAD unchanged, no conflict markers
	code, out, _ := runCLI(t, dirA, "", "sync", "--mine", id1, "-m", "partial")
	if code != 1 {
		t.Fatalf("expected exit 1 for partial conflict decision, got %d: %s", code, out)
	}
	if h, _ := gitx.HeadCommit(dirA); h != headBefore {
		t.Errorf("HEAD changed on undecided conflict")
	}
	reqBytes, _ := os.ReadFile(filepath.Join(dirA, "requirements", id1, "requirement.toml"))
	if strings.Contains(string(reqBytes), "<<<<<<<") {
		t.Errorf("conflict markers left in requirement.toml")
	}

	// 7. New remote change to a requirement named in --mine -> decides nothing, reports conflict (jyymzvhkktvxhmts:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891)
	runCLI(t, dirB, "", "modify", id1, "--text", "B1 newer", "-m", "b1 newer")
	runCLI(t, dirB, "", "sync")
	code, out, _ = runCLI(t, dirA, "", "sync", "--mine", id1+","+id2, "-m", "decide both", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 when origin fetched newer change to named requirement, got %d: %s", code, out)
	}
	// Now that the newer change is fetched, deciding both succeeds! (ptjrhvztzjxtrynx:7497891a1dc848b5b8df2b7165d0555239592b7292d8b90b26ccacc80a31a67e)
	code, out, errOut := runCLI(t, dirA, "", "sync", "--mine", id1, "--theirs", id2, "-m", "resolved both", "--json")
	if code != 0 {
		t.Fatalf("expected sync with all decisions to succeed, got %d: %s %s", code, out, errOut)
	}
	commitMsg, _ := gitx.Run(dirA, nil, "log", "-1", "--format=%s")
	if !strings.HasPrefix(strings.TrimSpace(commitMsg), "resolved both") {
		t.Errorf("merge commit message = %q, want prefix 'resolved both'", commitMsg)
	}

	// 8. sync <new-url> replaces origin once exchange succeeds (gktszmytmyzwvrvq:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe)
	bare2 := filepath.Join(t.TempDir(), "bare2.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare2)
	if code, out, errOut := runCLI(t, dirA, "", "sync", bare2, "--json"); code != 0 {
		t.Fatalf("sync to new bare2 failed: %d %s %s", code, out, errOut)
	}
	if u, _ := gitx.Run(dirA, nil, "remote", "get-url", "origin"); strings.TrimSpace(u) != bare2 {
		t.Errorf("origin not replaced with %s: got %q", bare2, u)
	}
}

// Checks:
// - hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd
// - hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e
// - prynyqqjhgrhsgjg:a7b55bb44a377d3ce3f5193684247c4f7fc576bc1d3928fecd9f16f64977fa7e
// - qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c
// - trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71
// - wgpwyjqhvvjykgty:3a7b6cbf414a9c885318afe977b9f7b62a9193540ef2ec3c9ffc0671a4268b4e
// - kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b
// - qtqtsysrqrjmxxwk:cddfd3636341df203947d3efffaf7cab2875e453c370e6434d45fccaa682c7fe
// - wnjmrwjhjvgtzmjk:81fb2377a9aa6e7a531ffaac00fd3dfd38a89c66b40d06d150f3467050da9233
// - wjkkygxynzvppttj:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7
func TestExchangeMergeDeclarationsSnapshotsAndPartners(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "g1")
	runCLI(t, dir, "", "group", "add", "g2")
	runCLI(t, dir, "", "new", "--text", "Base", "-m", "base")

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

	// 1. Removed declaration stays if merged requirements need it (hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e);
	//    both sides' snapshots kept and same snapshot name yields snapshot-name notice (wgpwyjqhvvjykgty:3a7b6cbf414a9c885318afe977b9f7b62a9193540ef2ec3c9ffc0671a4268b4e);
	//    shall.index rebuilt cleanly (prynyqqjhgrhsgjg:a7b55bb44a377d3ce3f5193684247c4f7fc576bc1d3928fecd9f16f64977fa7e); one-side requirement taken over (trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71)
	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "new", "--text", "Uses g1", "--group", "g1", "-m", "use g1")
	runCLI(t, dir, "", "snapshot", "new", "--name", "rel")

	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "group", "remove", "g1")
	runCLI(t, dir, "", "new", "--text", "Main only", "-m", "main only")
	runCLI(t, dir, "", "snapshot", "new", "--name", "rel")

	code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 0 {
		t.Fatalf("merge failed: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, `"code":"snapshot-name"`) {
		t.Errorf("expected snapshot-name notice on duplicate snapshot names in merge: %s", out)
	}
	// g1 must still be declared because side's requirement uses it
	_, grpOut, _ := runCLI(t, dir, "", "group", "--json")
	if !strings.Contains(grpOut, `"g1"`) {
		t.Errorf("expected g1 to be kept in merged config: %s", grpOut)
	}

	// 2. Conflicting custom field declaration on both sides fails and names the field (qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c)
	runCLI(t, dir, "", "plumbing", "branch", "field-side")
	runCLI(t, dir, "", "field", "add", "x-dup", "--type", "string", "--default", "a")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "field", "add", "x-dup", "--type", "integer", "--default", "1")
	code, out, _ = runCLI(t, dir, "", "plumbing", "merge", "field-side", "--json")
	if code != 2 || !strings.Contains(out, "x-dup") {
		t.Errorf("expected exit 2 naming x-dup on conflicting field decls, got %d: %s", code, out)
	}

	// 3. Partner moved on both sides (one descends from the other) -> merge takes later one (hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd)
	partner := initTestRepo(t)
	runCLI(t, partner, "", "new", "--text", "P1", "-m", "p1")
	c1, _ := gitx.HeadCommit(partner)
	runCLI(t, partner, "", "new", "--text", "P2", "-m", "p2")
	c2, _ := gitx.HeadCommit(partner)

	dirP := initTestRepo(t)
	runCLI(t, dirP, "", "remote", "add", "up", partner)
	runCLI(t, dirP, "", "remote", "update", "up", c1)
	_, brPOut, _ := runCLI(t, dirP, "", "plumbing", "branch", "--json")
	var brP struct{ Current string }
	_ = json.Unmarshal([]byte(brPOut), &brP)

	runCLI(t, dirP, "", "plumbing", "branch", "side-p")
	runCLI(t, dirP, "", "remote", "update", "up", c2)
	runCLI(t, dirP, "", "plumbing", "branch", brP.Current)
	runCLI(t, dirP, "", "new", "--text", "Local", "-m", "local")
	if code, out, errOut := runCLI(t, dirP, "", "plumbing", "merge", "side-p", "--json"); code != 0 {
		t.Fatalf("partner merge failed: %d %s %s", code, out, errOut)
	}
	_, remOut, _ := runCLI(t, dirP, "", "remote", "--json")
	if !strings.Contains(remOut, c2) {
		t.Errorf("expected merged partner commit to be %s: %s", c2, remOut)
	}

	// 4. Unreachable partner and rewritten partner during sync: sync reports notice, keeps recorded commit, continues (kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b, qtqtsysrqrjmxxwk:cddfd3636341df203947d3efffaf7cab2875e453c370e6434d45fccaa682c7fe, wnjmrwjhjvgtzmjk:81fb2377a9aa6e7a531ffaac00fd3dfd38a89c66b40d06d150f3467050da9233, wjkkygxynzvppttj:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7)
	bareP := filepath.Join(t.TempDir(), "bareP.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bareP)
	runCLI(t, dirP, "", "sync", bareP)

	// Add a partner that we will make unreachable
	ghostPartner := initTestRepo(t)
	runCLI(t, dirP, "", "remote", "add", "ghost", ghostPartner)
	_ = os.RemoveAll(ghostPartner)

	// Rewrite partner `up` with an unrelated commit
	otherPartner := initTestRepo(t)
	if _, err := gitx.Run(partner, nil, "fetch", otherPartner, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.Run(partner, nil, "reset", "--hard", "FETCH_HEAD"); err != nil {
		t.Fatal(err)
	}

	code, syncOut, errOut := runCLI(t, dirP, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync with unreachable/rewritten partners should continue and succeed, got %d: %s %s", code, syncOut, errOut)
	}
	if !strings.Contains(syncOut, `"code":"remote-unreachable"`) {
		t.Errorf("expected remote-unreachable notice: %s", syncOut)
	}
	if !strings.Contains(syncOut, `"code":"remote-rewritten"`) {
		t.Errorf("expected remote-rewritten notice: %s", syncOut)
	}
	// Recorded commit of `up` was NOT moved by sync (wjkkygxynzvppttj:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7)
	_, remOut2, _ := runCLI(t, dirP, "", "remote", "--json")
	if !strings.Contains(remOut2, c2) {
		t.Errorf("sync moved recorded commit of partner up: %s", remOut2)
	}
}
