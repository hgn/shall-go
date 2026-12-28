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
// - ggvsgphnrqjprkxx:55b6a71a7f291d6b3b3c8718fdff1e632a6581f2375382f97f46bf6f411c9d82
// - hvpnvhnyzsyvnkwn:186e3afe796c37b426eb951065cdbae3a54faf0175b207009860e20c2ba80529
// - jqstqhjtkthrxxjx:f836d5452f74cb218554f378e5da378c785ad21c97cfc0a2bddf8ef142091517
// - sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377
// - sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69
// - swjmkqrshjjtkhgp:f81cfb136abb478abb29bc92f820513c225ac9490448ec7afb97259e6356b507
// - twrhnwmjxhpkwghq:154cc84b47096f5554ddc9d4a5838c73edbddf6f36cff838301445dc3c483342
// - zrshmswnnvsmskzw:86e2f36de418c7c60410fc1174b733b03a07d3e74bce9cb412e09b71961fa6ee
// - hpqvnzwzjvqvxkst:960209383d4ca13990a945df7a7a4301327f937ee1b3f8c3f6fa1ebc7e66b4bb
// - hrqntysgmvpqmjwt:9dee7a4f0fb3cfc86220b3eec3a4a650d2e44a590fecb6309d30a448af4e20dd
// - mjqvzxxkxyyhpgrk:45ade518c6591b6aad4fa48ad9f7dc4dbb816c46294dae45e39eb54dfb0f2a2d
// - pqnphtwxrwvpztny:b444cd4660e08ce90545a16303f745b25c0f177dd0f5c769df7703c2eb4648d9
// - twwszyyjxrjrqtjr:c2b081788c2dc497d21436d9726bdac9835e6b33e7272f11a4be3f5a4238fbe9
// - wzzjhzntsqgqqwrp:a045d96dcaaccf82e0346d41a672db642251b9210dc0ecc2e32c22d87a109484
func TestIntegrityChecksAndCoreGuarantees(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Req A", "-m", "a", "--json")
	var rA struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(outA), &rA)
	idA := rA.Changed[0].ID

	// Status never changes as a side effect of another change (mjqvzxxkxyyhpgrk:45ade518c6591b6aad4fa48ad9f7dc4dbb816c46294dae45e39eb54dfb0f2a2d)
	runCLI(t, dir, "", "modify", idA, "--status", "active", "-m", "activate")
	runCLI(t, dir, "", "modify", idA, "--text", "Req A v2", "-m", "edit text")
	_, showOut, _ := runCLI(t, dir, "", "show", idA, "--json")
	if !strings.Contains(showOut, `"status":"active"`) {
		t.Errorf("status changed as side effect of text edit: %s", showOut)
	}

	// Duplicate snapshot name (via merge of two branches) produces notice snapshot-name (not an error, hvpnvhnyzsyvnkwn:186e3afe796c37b426eb951065cdbae3a54faf0175b207009860e20c2ba80529, swjmkqrshjjtkhgp:f81cfb136abb478abb29bc92f820513c225ac9490448ec7afb97259e6356b507)
	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)
	runCLI(t, dir, "", "plumbing", "branch", "snap-side")
	runCLI(t, dir, "", "snapshot", "new", "--name", "dup")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", idA, "--text", "Req A v3", "-m", "v3")
	runCLI(t, dir, "", "snapshot", "new", "--name", "dup")
	runCLI(t, dir, "", "plumbing", "merge", "snap-side")
	code, chkOut, _ := runCLI(t, dir, "", "check", "--json")
	if code != 0 || !strings.Contains(chkOut, `"code":"snapshot-name"`) {
		t.Errorf("expected exit 0 with snapshot-name notice, got %d: %s", code, chkOut)
	}

	// Determinism: same state gives identical JSON output (hpqvnzwzjvqvxkst:960209383d4ca13990a945df7a7a4301327f937ee1b3f8c3f6fa1ebc7e66b4bb, wzzjhzntsqgqqwrp:a045d96dcaaccf82e0346d41a672db642251b9210dc0ecc2e32c22d87a109484)
	_, list1, _ := runCLI(t, dir, "", "list", "--full", "--json")
	_, list2, _ := runCLI(t, dir, "", "list", "--full", "--json")
	if list1 != list2 {
		t.Errorf("non-deterministic list output")
	}

	// Direct git commit on Shall file is blocked by hook (hrqntysgmvpqmjwt:9dee7a4f0fb3cfc86220b3eec3a4a650d2e44a590fecb6309d30a448af4e20dd)
	_ = os.WriteFile(filepath.Join(dir, "shall.toml"), []byte("tampered\n"), 0644)
	_, _ = gitx.Run(dir, nil, "add", "shall.toml")
	if _, err := gitx.Run(dir, nil, "commit", "-m", "direct git commit"); err == nil {
		t.Errorf("direct git commit of Shall file should have been blocked by pre-commit hook")
	}
	// Bypassing hook with --no-verify is detected by check (pqnphtwxrwvpztny:b444cd4660e08ce90545a16303f745b25c0f177dd0f5c769df7703c2eb4648d9, sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69) and repaired by recover (twwszyyjxrjrqtjr:c2b081788c2dc497d21436d9726bdac9835e6b33e7272f11a4be3f5a4238fbe9)
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "bypass")
	if code, out, _ := runCLI(t, dir, "", "check", "--json"); code != 1 || !strings.Contains(out, `"code":"format"`) {
		t.Errorf("expected format error after tamper, got %d: %s", code, out)
	}
	if code, out, _ := runCLI(t, dir, "", "recover", "--json"); code != 0 {
		t.Fatalf("recover failed: %d %s", code, out)
	}

	// Diverging partners notice (twrhnwmjxhpkwghq:154cc84b47096f5554ddc9d4a5838c73edbddf6f36cff838301445dc3c483342, sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377)
	p1 := initTestRepo(t)
	_, pOut, _ := runCLI(t, p1, "", "new", "--text", "Shared v1", "-m", "s1", "--json")
	var rp struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(pOut), &rp)
	sharedID := rp.Changed[0].ID

	p2 := filepath.Join(t.TempDir(), "p2")
	runCLI(t, t.TempDir(), "", "clone", p1, p2)
	_, _ = gitx.Run(p2, nil, "config", "user.name", "P2")
	_, _ = gitx.Run(p2, nil, "config", "user.email", "p2@example.com")
	runCLI(t, p2, "", "modify", sharedID, "--text", "Shared v2", "-m", "s2")

	runCLI(t, dir, "", "remote", "add", "p1", p1)
	runCLI(t, dir, "", "remote", "add", "p2", p2)
	code, chkOut, _ = runCLI(t, dir, "", "check", "--json")
	if code != 0 || !strings.Contains(chkOut, `"code":"diverging"`) || !strings.Contains(chkOut, sharedID) {
		t.Errorf("expected diverging notice naming %s, got %d: %s", sharedID, code, chkOut)
	}

	// Link to requirement in missing partner is refused (zrshmswnnvsmskzw:86e2f36de418c7c60410fc1174b733b03a07d3e74bce9cb412e09b71961fa6ee)
	if code, _, _ := runCLI(t, dir, "", "link", idA, "depends-on", "gggggggggggggggg", "-m", "missing"); code != 2 {
		t.Errorf("expected exit 2 linking to missing requirement")
	}
}

// Checks:
// - gsknkjsjnxvrjvzm:c8d071339e00c3201dcf4884bd1e48ebf5274644e39b727b8b943226f9b5c9cb
// - gyxtyqzktgjyhqkn:14ed949984147bf38e5b8382c6cb6db64918d111f6986b12acc109728b73b7f4
// - mypsknppsytrrmkn:151c2810adaa5cd7b96d088b7e1d6ed095ee71e5195c937669bc2773d2bd97b4
// - wrgjvpmpjmmjthtw:b7ad2c99d7a9ebc4cb59e625dce1dc92d727ce88e4411264eddc5073c9c56903
// - hjgwkvvpxpykgzws:82f4b348e6c36005ff2db12b0677b8d0ca1cdda3a7fd83e902766ee3f043ae99
// - jmkvnjmtqzryvjgn:a7b9d68387b8b1c85fcb56729d4e514f03da00ca9aad1d31bf91258b8b9e8f06
// - ntsgqqyxtkxkvnym:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308
// - sjjmtgywpptjnjth:c5d47fe3f253c585d7c219f555abc9b192b987dca1595f7ae090acc169ffa5d9
// - ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da
// - yznnkxttmhsmwqrs:f19ae409a7660fd145595669f3de8a558476e7ef2c0113566b6fd93254e070b4
func TestIntegrityHistoryAndRecoveryRules(t *testing.T) {
	t.Parallel()
	// 1. Pre-shall commits are ignored (gyxtyqzktgjyhqkn:14ed949984147bf38e5b8382c6cb6db64918d111f6986b12acc109728b73b7f4)
	dir := initTestRepo(t)
	// Create an orphan pre-shall commit and merge it as a second parent of a valid Shall commit
	preTree, _ := gitx.Run(dir, nil, "hash-object", "-t", "tree", "/dev/null")
	preCommit, err := gitx.Run(dir, nil, "commit-tree", strings.TrimSpace(preTree), "-m", "pre-shall")
	if err != nil {
		t.Fatalf("commit-tree pre-shall: %v", err)
	}
	preCommit = strings.TrimSpace(preCommit)
	curHead, _ := gitx.HeadCommit(dir)
	curTree, _ := gitx.Run(dir, nil, "rev-parse", curHead+"^{tree}")
	mergedHead, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "commit-tree", strings.TrimSpace(curTree), "-p", curHead, "-p", preCommit, "-m", "join pre-shall")
	if err != nil {
		t.Fatalf("commit-tree join: %v", err)
	}
	if _, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "merge", "--ff-only", strings.TrimSpace(mergedHead)); err != nil {
		t.Fatalf("ff join: %v", err)
	}
	if code, out, _ := runCLI(t, dir, "", "check", "--history", "--json"); code != 0 {
		t.Fatalf("check --history with pre-shall commit failed: %d %s", code, out)
	}

	// 2. Unsound intermediate commit is skipped when checking nearest sound commit (gsknkjsjnxvrjvzm:c8d071339e00c3201dcf4884bd1e48ebf5274644e39b727b8b943226f9b5c9cb),
	//    and read-only check never auto-repairs (hjgwkvvpxpykgzws:82f4b348e6c36005ff2db12b0677b8d0ca1cdda3a7fd83e902766ee3f043ae99),
	//    and recover names taken-back commits while keeping them in Git history (sjjmtgywpptjnjth:c5d47fe3f253c585d7c219f555abc9b192b987dca1595f7ae090acc169ffa5d9, ntsgqqyxtkxkvnym:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308)
	runCLI(t, dir, "", "new", "--text", "Keep", "-m", "keep")
	_ = os.WriteFile(filepath.Join(dir, "shall.toml"), []byte("bad = [\n"), 0644)
	_, _ = gitx.Run(dir, nil, "add", "shall.toml")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "bad")
	badCommit, _ := gitx.HeadCommit(dir)

	// check reports error and does not repair
	if code, _, _ := runCLI(t, dir, "", "check", "--json"); code != 1 {
		t.Fatalf("expected exit 1 from check")
	}
	if headNow, _ := gitx.HeadCommit(dir); headNow != badCommit {
		t.Errorf("check modified HEAD")
	}
	code, recOut, _ := runCLI(t, dir, "", "recover", "--json")
	if code != 0 || !strings.Contains(recOut, badCommit) {
		t.Fatalf("recover should succeed and name %s: %d %s", badCommit, code, recOut)
	}
	// badCommit still exists in git history
	if _, err := gitx.Run(dir, nil, "cat-file", "-t", badCommit); err != nil {
		t.Errorf("taken-back commit %s missing from git history", badCommit)
	}

	// 3. Shallow clone triggers history-incomplete notice (mypsknppsytrrmkn:151c2810adaa5cd7b96d088b7e1d6ed095ee71e5195c937669bc2773d2bd97b4) and recover --history fails (ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da)
	shallow := filepath.Join(t.TempDir(), "shallow")
	if _, err := gitx.Run("", nil, "clone", "--depth=1", "file://"+dir, shallow); err != nil {
		t.Fatalf("shallow clone failed: %v", err)
	}
	code, chkOut, _ := runCLI(t, shallow, "", "check", "--history", "--json")
	if code != 0 || !strings.Contains(chkOut, `"code":"history-incomplete"`) {
		t.Errorf("expected history-incomplete notice in shallow clone, got %d: %s", code, chkOut)
	}
	if code, _, _ := runCLI(t, shallow, "", "recover", "--history", "--json"); code != 2 {
		t.Errorf("expected recover --history to fail in shallow clone, got %d", code)
	}

	// 4. Unknown spec-version in HEAD causes recover to fail (yznnkxttmhsmwqrs:f19ae409a7660fd145595669f3de8a558476e7ef2c0113566b6fd93254e070b4)
	_ = os.WriteFile(filepath.Join(dir, "shall.toml"), []byte("spec-version = \"999\"\n"), 0644)
	_, _ = gitx.Run(dir, nil, "add", "shall.toml")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "future spec")
	if code, _, _ := runCLI(t, dir, "", "recover", "--json"); code != 2 {
		t.Errorf("expected recover to fail on unknown spec-version in HEAD, got %d", code)
	}

	// 5. Git replace objects are ignored by check --history (wrgjvpmpjmmjthtw:b7ad2c99d7a9ebc4cb59e625dce1dc92d727ce88e4411264eddc5073c9c56903)
	dir2 := initTestRepo(t)
	_, out1, _ := runCLI(t, dir2, "", "new", "--text", "R1", "-m", "r1", "--json")
	var r1 struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(out1), &r1)
	goodHead, _ := gitx.HeadCommit(dir2)
	// Tamper delete R1 in a commit
	_ = os.RemoveAll(filepath.Join(dir2, "requirements", r1.Changed[0].ID))
	_ = os.WriteFile(filepath.Join(dir2, "shall.index"), []byte{}, 0644)
	_, _ = gitx.Run(dir2, nil, "add", "-A")
	_, _ = gitx.Run(dir2, nil, "commit", "--no-verify", "-m", "delete R1")
	badHead, _ := gitx.HeadCommit(dir2)
	// Try to hide badHead using git replace badHead goodHead
	_, _ = gitx.Run(dir2, nil, "replace", badHead, goodHead)
	if code, out, _ := runCLI(t, dir2, "", "check", "--history", "--json"); code != 1 || !strings.Contains(out, `"code":"history"`) {
		t.Errorf("check --history must ignore git replace objects and detect missing req: %d %s", code, out)
	}

	// 6. remote-missing does not count as an error for recover (jmkvnjmtqzryvjgn:a7b9d68387b8b1c85fcb56729d4e514f03da00ca9aad1d31bf91258b8b9e8f06)
	partner := initTestRepo(t)
	dir3 := initTestRepo(t)
	runCLI(t, dir3, "", "remote", "add", "up", partner)
	// Delete partner fetch ref so remote-missing triggers
	refsOut, _ := gitx.Run(dir3, nil, "for-each-ref", "--format=%(refname)", "refs/shall/")
	for _, ref := range strings.Split(strings.TrimSpace(refsOut), "\n") {
		if ref != "" {
			_, _ = gitx.Run(dir3, nil, "update-ref", "-d", ref)
		}
	}
	// Repository has remote-missing only -> recover is a no-op (commit: null)
	code, out, _ := runCLI(t, dir3, "", "recover", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Errorf("expected recover no-op when only remote-missing exists, got %d: %s", code, out)
	}
}
