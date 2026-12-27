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
// - 0866046e-d827-4db1-a6a9-f9c02b7b7c8e:b5f91f6e3aead57fd7d20e642c035c002dfbae2989108db0172362e4cf36665c
// - b54be787-a1ed-45b5-bf3b-98fe2c726b94:aa3f618466243527978a6ae650d02caf61895a1b1c0ca9e8ffa5af5237ff6e15
// - b6c5b4b9-191d-4a84-a5b8-4b0d82bfb066:a45753ed0f1342e2cad3f69f1b976e61bc1b3a3c7e88a774b08cc8b367ee5fa5
// - e5672b94-2329-4e5f-b886-73a099bf1988:17da50fccae5cc4fd20b6a513485aa52c96f19f8c6850b759674dfa987285704
// - 1e2a9453-1cf8-405a-b5e3-30269489588c:75ae3e994b9c392ef464189d2eade769aafe0a56f32ec49858d5a3bed1e03412
// - 2261c260-083f-443e-9389-1878fa335684:c9e907c70bd2e93294eb35342a8dc4f1cc10f43055831ea3ecd7f05542e62f9d
// - 2ee4fb13-3abd-414a-a9b2-08eb79e37528:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891
// - 71185ecf-92f8-43f7-b6e6-246eab476d9b:50908df19004abb7d36643785d672c459bfccb6cc5437574081034061ea4c1d1
// - 95874d63-35e1-408a-9c8e-dfa740cef896:a4cc1504f5a7f1c124082ab6f34ea3360f55980b6ce08889168a713e0140fb42
// - 03a9f4ea-4efc-4b8b-8736-71cb5f88b645:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe
// - 0de8c31e-d060-4106-af17-8c7bbf5b1613:ef18fc4bbf87690d33dc87260a5c256081a044aeab6b58476bd0b68140adce07
// - 1669bb6b-7ca8-462b-885d-3659a4e65609:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d
// - 1c4aa951-4cf6-4967-9c10-9271d234d064:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830
// - 42c06b8d-2c52-4092-b065-66a17ddee88e:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32
// - 6a281bfa-f2da-48e5-adde-73e353f02655:984fdd3894bcd5b26b6b6260c3369ddd6f920d08bf6607e204865a4e4a4b74e7
// - 86a97702-7fd4-4379-8d7f-1f61b9ff607a:f2b105c5223077ac511ffdb1c0807d9439b099878cc9c4fc2691a89b76173a19
// - a17e366e-f7b4-4b13-abe3-f247649dbda8:b11a6be76a31e5b701b52c390f5b5d032226e07c8274250df911862d1cb6b616
// - abd71b76-2d5b-4790-8602-3c8c3a922c81:ad83c1d5763ba6dc2a50f0e21d25e0e4e63528ae649167bef27dbde2fe7143bf
// - ad9efba3-d1e7-46f7-b952-537685695cc4:3742471d6f73f693d5c75f4a53ef6b4c38b9e1fa71287ffc96522edbea43a32c
// - c5ac718b-19b5-4ec1-b9a1-444cc5fbdd38:bcc0503719f86635c9cea98e797b558bc1b84ce7df984700b4e2ed3a5131109d
// - e5396f2a-b85c-4733-b351-dfa12376a9de:3ef50d226ccbf74e97d03c7a2caed80795359c682c29647b7e600b63c1abf664
func TestExchangeSyncAndConflictRules(t *testing.T) {
	// 1. sync without origin or URL fails (0de8c31e)
	dirA := initTestRepo(t)
	if code, _, _ := runCLI(t, dirA, "", "sync", "--json"); code != 2 {
		t.Fatalf("expected exit 2 for sync with no origin or URL")
	}
	// No sync-needed when no origin (e5396f2a)
	if _, out, _ := runCLI(t, dirA, "", "new", "--text", "R1", "-m", "r1", "--json"); strings.Contains(out, "sync-needed") {
		t.Errorf("sync-needed should be omitted without origin: %s", out)
	}

	// 2. First sync <url> sets origin (42c06b8d)
	bare1 := filepath.Join(t.TempDir(), "myrepo.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare1)
	if code, out, errOut := runCLI(t, dirA, "", "sync", bare1, "--json"); code != 0 {
		t.Fatalf("first sync <url> failed: %d %s %s", code, out, errOut)
	}
	if u, _ := gitx.Run(dirA, nil, "remote", "get-url", "origin"); strings.TrimSpace(u) != bare1 {
		t.Errorf("origin not set to %s: got %q", bare1, u)
	}

	// 3. clone without target directory strips .git from URL (1669bb6b, abd71b76, e5672b94)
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

	// 4. Only one side changed -> fast-forward, no merge commit (1c4aa951)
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

	// 5. Detached HEAD -> sync fails (a17e366e)
	headHash, _ := gitx.HeadCommit(dirA)
	_, _ = gitx.Run(dirA, nil, "checkout", "--detach", headHash)
	if code, _, _ := runCLI(t, dirA, "", "sync", "--json"); code != 2 {
		t.Errorf("expected sync to fail on detached HEAD")
	}
	_, _ = gitx.Run(dirA, nil, "checkout", "-")

	// 6. Conflict on two requirements: partial decision leaves repo unchanged (1e2a9453, 2261c260, 95874d63, ad9efba3, c5ac718b, 71185ecf)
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

	// 7. New remote change to a requirement named in --mine -> decides nothing, reports conflict (2ee4fb13)
	runCLI(t, dirB, "", "modify", id1, "--text", "B1 newer", "-m", "b1 newer")
	runCLI(t, dirB, "", "sync")
	code, out, _ = runCLI(t, dirA, "", "sync", "--mine", id1+","+id2, "-m", "decide both", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 when origin fetched newer change to named requirement, got %d: %s", code, out)
	}
	// Now that the newer change is fetched, deciding both succeeds! (6a281bfa)
	code, out, errOut := runCLI(t, dirA, "", "sync", "--mine", id1, "--theirs", id2, "-m", "resolved both", "--json")
	if code != 0 {
		t.Fatalf("expected sync with all decisions to succeed, got %d: %s %s", code, out, errOut)
	}
	commitMsg, _ := gitx.Run(dirA, nil, "log", "-1", "--format=%s")
	if !strings.HasPrefix(strings.TrimSpace(commitMsg), "resolved both") {
		t.Errorf("merge commit message = %q, want prefix 'resolved both'", commitMsg)
	}

	// 8. sync <new-url> replaces origin once exchange succeeds (03a9f4ea)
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
// - 11c14d6b-b910-4148-b3a4-4dbb3df4dbcf:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd
// - 1876d4b4-972a-4eb3-80a1-e233e9f1de00:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e
// - 68e5e772-1081-4902-b092-d54443ad3bc9:a7b55bb44a377d3ce3f5193684247c4f7fc576bc1d3928fecd9f16f64977fa7e
// - 77d0b7b4-50a9-4648-bcc4-91e8d70fe201:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c
// - a8b94d02-08a2-440f-b7e5-41514b708ec2:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71
// - c06ce271-bb2e-430a-ae28-3c2200da8b8b:3a7b6cbf414a9c885318afe977b9f7b62a9193540ef2ec3c9ffc0671a4268b4e
// - 322d4067-e283-4124-8910-6984bc823b46:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b
// - 7a7a9e98-7824-4ddc-b343-ddcedeb330ee:cddfd3636341df203947d3efffaf7cab2875e453c370e6434d45fccaa682c7fe
// - c5248c21-2b0a-4f42-b3e9-9bc7025d821b:81fb2377a9aa6e7a531ffaac00fd3dfd38a89c66b40d06d150f3467050da9233
// - c233e0de-5fb6-46aa-b2b7-65a71e661c3f:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7
func TestExchangeMergeDeclarationsSnapshotsAndPartners(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "g1")
	runCLI(t, dir, "", "group", "add", "g2")
	runCLI(t, dir, "", "new", "--text", "Base", "-m", "base")

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

	// 1. Removed declaration stays if merged requirements need it (1876d4b4);
	//    both sides' snapshots kept and same snapshot name yields snapshot-name notice (c06ce271);
	//    shall.index rebuilt cleanly (68e5e772); one-side requirement taken over (a8b94d02)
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

	// 2. Conflicting custom field declaration on both sides fails and names the field (77d0b7b4)
	runCLI(t, dir, "", "plumbing", "branch", "field-side")
	runCLI(t, dir, "", "field", "add", "x-dup", "--type", "string", "--default", "a")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "field", "add", "x-dup", "--type", "integer", "--default", "1")
	code, out, _ = runCLI(t, dir, "", "plumbing", "merge", "field-side", "--json")
	if code != 2 || !strings.Contains(out, "x-dup") {
		t.Errorf("expected exit 2 naming x-dup on conflicting field decls, got %d: %s", code, out)
	}

	// 3. Partner moved on both sides (one descends from the other) -> merge takes later one (11c14d6b)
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

	// 4. Unreachable partner and rewritten partner during sync: sync reports notice, keeps recorded commit, continues (322d4067, 7a7a9e98, c5248c21, c233e0de)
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
	// Recorded commit of `up` was NOT moved by sync (c233e0de)
	_, remOut2, _ := runCLI(t, dirP, "", "remote", "--json")
	if !strings.Contains(remOut2, c2) {
		t.Errorf("sync moved recorded commit of partner up: %s", remOut2)
	}
}
