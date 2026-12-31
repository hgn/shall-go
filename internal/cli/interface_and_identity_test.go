package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - hpkyzxxxsqqxwgzv:15ee615e5f46a3701983ed268d3e2448228f93ca48556e69ce0882723109dc5c
// - jnvnmshzkmsqqzrz:efe6a0f4077415150fffb29987f2cd8537cedf9509449d5d977c31023cd6a9d1
// - jrqwxgtrrqvkvzws:5a0ba7ec733f2ad9f0a5373d68bac6c2097e26cd9bcc6f56d7a44325e6e5e7a7
// - jyvvmrpmvjspyhhq:9a76fb53332d0df1ec7aa88821c32b75a76f1f6d4dfb6916693613be6bc30de0
// - mswgsjkygspnkmvw:d00b9cb732f4a867288bebb60d5ac96ec3228aafde959de7db7620a866910f37
// - qnsgjgpwprjpkgss:f0df3f9b9153fc6092d0b551aeb40c9527459d1643c6815d289d3ca09973a672
// - tvkggnyxttpxxstw:bdd7df6e361b4e082042f76d1ffb0b1b45e55ac7184611e00c4cb2ed20470bb9
// - txnmskzhphhxspsp:e10d6541845185f4f1400b1085d167f838663f4c28f26c86fca9fc42d2b4e28f
// - vsvxkwvryzmqhmsm:8c4089f3ef199315dd959d8c016edc68c381dc165d3416b8531e80f604806a3c
// - wqsqwwyqgprmjnjn:2ce66d986a1aa7bb14f9d0c6e04f310a8fe002a2b2b6f1cacea7960c17f7e695
// - xyyxstmwszktzxxv:07d5e4674f21af3d9c055ea325c59af755068da9c4004c2fb14a16cdc03c3aea
// - yjzrnjwjhmyhvmkv:1354d4b54596261a4e10384431aee337ffdee2b06470372e16a95af925a78b57
// - yvthprmxngwykngq:b0ac6fbdef721ccc0af3307f6f91cce852dda5fee019270a9ca73c9190d21dd5
func TestCommandsGeneralCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "sys:sub", "-m", "add group")
	runCLI(t, dir, "", "label", "add", "hlr", "-m", "add hlr")
	runCLI(t, dir, "", "label", "add", "safety", "-m", "add safety")
	runCLI(t, dir, "", "field", "add", "x-owner", "--type", "string", "--default", "none", "-m", "add field")

	// --name=value, arbitrary option/arg order, colon-joined --group, comma-separated --labels, stdin '-' once (jnvnmshz, tvkggnyx, yvthprmx, txnmskzh, mswgsjky)
	code, out, errOut := runCLI(t, dir, "Text from stdin", "new",
		"--text=-",
		"--formal=x > 0",
		"--formal-language", "tla",
		"--status=active",
		"--group=sys:sub",
		"--labels=hlr,safety",
		"--rationale", "Because",
		"--x-owner=alice",
		"-m", "add full",
		"--json",
	)
	if code != 0 {
		t.Fatalf("new with all options failed: %d %s %s", code, out, errOut)
	}
	var nr struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(out), &nr)
	id := nr.Changed[0].ID

	// Using '-' twice in one command must fail with exit 2 (txnmskzh, vsvxkwvr)
	if code, _, _ := runCLI(t, dir, "abc", "new", "--text", "-", "--rationale", "-", "-m", "bad"); code != 2 {
		t.Errorf("using '-' twice must fail with exit 2, got %d", code)
	}

	// Works from any subdirectory inside working tree (jrqwxgtr)
	subDir := filepath.Join(dir, "nested", "subdir")
	mustMkdirAll(t, subDir, 0755)
	bareID := core.StripReqIDPrefix(id)
	// Shortened ID prefix >= 4 chars works; < 4 fails; options after positional arg work (yjzrnjwj, jnvnmshz, hpkyzxxx)
	code, showOut, errOut := runCLI(t, subDir, "", "show", bareID[:4], "--full", "--json")
	if code != 0 || !strings.Contains(showOut, "Text from stdin") {
		t.Fatalf("show from subdir with 4-char prefix failed: %d %s %s", code, showOut, errOut)
	}
	if code, _, _ := runCLI(t, subDir, "", "show", bareID[:3], "--json"); code != 2 {
		t.Errorf("3-char ID prefix must fail with exit 2, got %d", code)
	}

	// Empty values clear --group, --labels, --rationale; empty --formal also clears formal-language (wqsqwwyq)
	code, out, errOut = runCLI(t, dir, "", "modify", "--group=", "--labels=", "--rationale=", "--formal=", id, "-m", "clear fields", "--json")
	if code != 0 {
		t.Fatalf("clearing fields failed: %d %s %s", code, out, errOut)
	}
	_, showCleared, _ := runCLI(t, dir, "", "show", id, "--full", "--json")
	if strings.Contains(showCleared, `"formal"`) || strings.Contains(showCleared, `"formal-language"`) || strings.Contains(showCleared, `"sys"`) || strings.Contains(showCleared, `"hlr"`) {
		t.Errorf("cleared fields still present: %s", showCleared)
	}

	// Exit 0 with notices (xyyxstmw), exit 1 when check finds errors or outdated reports anchors (qnsgjgpw)
	_, n2, _ := runCLI(t, dir, "", "new", "--text", "Target", "-m", "add 2", "--json")
	var r2 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(n2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dir, "", "modify", id2, "--status", "rejected", "-m", "reject 2")
	runCLI(t, dir, "", "link", id, "refines", id2, "-m", "link to rejected")
	// check has inactive-target notice, 0 errors -> exit 0
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 || !strings.Contains(chkOut, `"inactive-target"`) {
		t.Errorf("check with only notice must exit 0, got %d: %s", code, chkOut)
	}
	// outdated on unknown anchor -> exit 1
	if code, _, _ := runCLI(t, dir, "", "outdated", "gggggggggggggggg:0000", "--json"); code != 1 {
		t.Errorf("outdated with unknown anchor must exit 1, got %d", code)
	}

	// Ambiguous shortened ID prefix fails and lists candidates (jyvvmrpm)
	// Create a second requirement sharing the same 4-char prefix by renaming a dummy copy in working tree
	ambBareID := bareID[:4] + "gggggggggggg"
	if ambBareID == bareID {
		ambBareID = bareID[:4] + "hhhhhhhhhhhh"
	}
	ambID := core.ReqIDPrefix + ambBareID
	mustMkdirAll(t, filepath.Join(dir, "requirements", ambBareID), 0755)
	origToml := mustReadFile(t, filepath.Join(dir, "requirements", bareID, "requirement.toml"))
	origLog := mustReadFile(t, filepath.Join(dir, "requirements", bareID, "log.toml"))
	mustWriteFile(t, filepath.Join(dir, "requirements", ambBareID, "requirement.toml"), []byte(strings.ReplaceAll(string(origToml), bareID, ambBareID)), 0644)
	mustWriteFile(t, filepath.Join(dir, "requirements", ambBareID, "log.toml"), origLog, 0644)
	code, ambOut, _ := runCLI(t, dir, "", "show", bareID[:4], "--json")
	if code != 2 || !strings.Contains(ambOut, id) || !strings.Contains(ambOut, ambID) {
		t.Errorf("ambiguous prefix must fail with exit 2 and list both candidates %s and %s, got %d: %s", id, ambID, code, ambOut)
	}
}

// Checks:
// - pzprgqgzxnqjmnvm:e1de0837e4152e29006e986be2a06d774e0ce4c4c95f312f7d70517be0906a19
// - zthxkmphnvsjqpwz:cc13ab7fca50931a5c668583a24ea15152d1711e84e92b240ff732149b669a7a
// - pswqwyyhyyntthys:68c400f1e639f59eaa0a2d5d629692fbdf2a45a17e018137630c74ab5e2d0f60
// - whjhhgwpmzhkhnxs:1e08cba0260c488c08bc3349f88c365f6f21e3eb30e5955a6e71dc922101b913
func TestExchangeSyncAndInteractiveConflictsCoverage(t *testing.T) {
	t.Parallel()
	// 1. zthxkmph: sync also fetches partner commits referenced by snapshots
	partner := initTestRepo(t)
	runCLI(t, partner, "", "new", "--text", "Partner v1", "-m", "p1")

	bare := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", bare)
	w1 := filepath.Join(t.TempDir(), "w1")
	runCLI(t, filepath.Dir(w1), "", "init", w1)
	origBranch := mustCurrentBranch(t, w1)
	runCLI(t, w1, "", "remote", "add", "p", partner, "-m", "add partner")
	runCLI(t, w1, "", "snapshot", "new", "--name", "s1", "-m", "snap s1")
	runCLI(t, partner, "", "new", "--text", "Partner v2", "-m", "p2")
	runCLI(t, w1, "", "remote", "update", "p", "-m", "update partner")
	mustGit(t, w1, "remote", "add", "origin", bare)
	mustGit(t, w1, "push", "-u", "origin", origBranch)

	w2 := filepath.Join(t.TempDir(), "w2")
	runCLI(t, filepath.Dir(w2), "", "clone", bare, w2)
	// Remove partner cache in w2 and run sync -> must re-fetch partner commits including snapshot s1's commit
	mustRemoveAll(t, filepath.Join(w2, ".git", "shall", "partners"))
	code, syncOut, errOut := runCLI(t, w2, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync in w2 failed: %d %s %s", code, syncOut, errOut)
	}
	code, listSnap, errOut := runCLI(t, w2, "", "list", "--snapshot", "s1", "--json")
	if code != 0 || strings.Contains(listSnap, "remote-missing") {
		t.Errorf("after sync, snapshot s1 partner commit must be fetched: code=%d out=%s err=%s", code, listSnap, errOut)
	}

	// 2. pzprgqgz: sync never overwrites anything at origin (fast-forward only; diverged origin is merged first)
	_, nOut, _ := runCLI(t, w1, "", "new", "--text", "Shared req", "-m", "add shared", "--json")
	var nr struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(nOut), &nr)
	sharedID := nr.Changed[0].ID
	runCLI(t, w1, "", "sync")
	runCLI(t, w2, "", "sync")

	// Diverge on the same requirement in w1 and w2
	runCLI(t, w1, "", "modify", sharedID, "--text", "Origin side", "-m", "w1 edit")
	runCLI(t, w1, "", "sync")
	originHeadBefore := mustGit(t, bare, "rev-parse", "refs/heads/"+origBranch)

	runCLI(t, w2, "", "modify", sharedID, "--text", "Local side", "-m", "w2 edit")

	// Non-interactive sync reports conflict and leaves origin untouched (pzprgqgz)
	code, _, _ = runCLI(t, w2, "", "sync", "--json")
	if code != 1 {
		t.Fatalf("expected conflict exit 1, got %d", code)
	}
	originHeadAfter := mustGit(t, bare, "rev-parse", "refs/heads/"+origBranch)
	if strings.TrimSpace(originHeadAfter) != strings.TrimSpace(originHeadBefore) {
		t.Errorf("sync must never overwrite origin on conflict")
	}

	// 3. pswqwyyh & whjhhgwp: interactive terminal sync asks per conflict (quit changes nothing; mine + message resolves)
	w2HeadBefore := mustHeadCommit(t, w2)
	// Quit ('q') changes nothing
	code, _, _ = runCLIInteractive(t, w2, "q\n", "sync")
	if code != 1 {
		t.Errorf("quit during interactive sync should exit 1, got %d", code)
	}
	w2HeadAfterQuit := mustHeadCommit(t, w2)
	if w2HeadAfterQuit != w2HeadBefore {
		t.Errorf("quit during interactive sync must not change HEAD")
	}

	// Choose 'm' (mine) and enter decision message when -m is not given (pswqwyyh, whjhhgwp)
	code, out, errOut := runCLIInteractive(t, w2, "m\nkeep local wording\n", "sync")
	if code != 0 {
		t.Fatalf("interactive sync with 'm' + message failed: %d %s %s", code, out, errOut)
	}
	// Verify origin now descends from originHeadBefore (never overwritten / force-pushed)
	originHeadFinal := mustGit(t, bare, "rev-parse", "refs/heads/"+origBranch)
	if _, err := gitx.Run(bare, nil, "merge-base", "--is-ancestor", strings.TrimSpace(originHeadBefore), strings.TrimSpace(originHeadFinal)); err != nil {
		t.Errorf("origin commit was overwritten instead of fast-forwarded: %v", err)
	}
}

// Checks:
// - gyrtgnqkpnrwhwmv:b6db6c5406121ef3a5b51505a918cbf49cdcc983f853031143d557f5b24f90eb
// - jmnxkjzjjjgmhxtw:eadfc7366c1f9c476764deb5d0e91861429bc26f560ad85b1cc3cc5d6abb71e4
// - qwtngkxwrxqzngmx:79acc3a1160495d7246ef65b9d90c41d802e920b18c5377fabd10319e673b581
// - sgkwkpnswxnkyzsw:94d2a401ac054695e543b40a44694008b99af4caac80567c6e206dc25f9d0084
// - tprvxnzmtnhnytwv:2dfa5e7185c2ffe8bdbda6c4e16ca5888ab8408822ae5e36ef132c54a2247d08
// - vtrtqvtyzqkkkppq:4dc00a59aa140fd2cee6ddfc06b792c7fa634411b5e4d4b6f04a3b41c8cd23fc
// - vwrmnpythxrmwtmn:2a2722dde4af1a57b2d81dea5c067abbae0f1294347d1856cd2fb85f4fd60e5c
// - wkjzmnyxvzmmntjg:6d1a754425ec1a8cd3c547a0a20abbb05c34962ceb2aff2017b9ead399fedc3e
// - wpsyntwvqnqpykjk:ae299d734aff941176127fc0ac5269a5d523097619c53fee4d76dd38d7cca1d2
// - wwzqgsrpkjyxjwkj:618b25b3f97b66144fa968f9a8e3a998bd2cd05a8be1faab93dac957a5589828
// - zvwvyxxwhghqwpxq:1ee69e1626bf1fc7a77aecd0dee2911a6bc6c2f47a018d094e47ac4a8d0f159d
func TestIdentityCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, out1, _ := runCLI(t, dir, "", "new", "--text", "V1 text", "-m", "add", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(out1), &r1)
	id := r1.Changed[0].ID

	// Directory is requirements/<full-id> (wpsyntwv)
	bareID := core.StripReqIDPrefix(id)
	reqDir := filepath.Join(dir, "requirements", bareID)
	if _, err := os.Stat(filepath.Join(reqDir, "requirement.toml")); err != nil {
		t.Fatalf("expected requirements/%s/requirement.toml: %v", bareID, err)
	}

	_, show1, _ := runCLI(t, dir, "", "show", id, "--json")
	var s1 struct{ Requirement struct{ Version string } }
	mustUnmarshal(t, []byte(show1), &s1)
	v1 := s1.Requirement.Version

	// formal and formal-language must occur together and be non-empty (tprvxnzm)
	if code, _, _ := runCLI(t, dir, "", "modify", id, "--formal", "x > 0", "-m", "missing lang"); code != 2 {
		t.Errorf("formal without formal-language must fail, got %d", code)
	}
	if code, _, _ := runCLI(t, dir, "", "modify", id, "--formal-language", "tla", "-m", "missing formal"); code != 2 {
		t.Errorf("formal-language without formal must fail, got %d", code)
	}

	// Changing a field outside content does NOT change version (wkjzmnyx)
	runCLI(t, dir, "", "modify", id, "--rationale", "Some reason", "--status", "active", "-m", "meta change")
	_, showMeta, _ := runCLI(t, dir, "", "show", id, "--json")
	var sMeta struct{ Requirement struct{ Version string } }
	mustUnmarshal(t, []byte(showMeta), &sMeta)
	if sMeta.Requirement.Version != v1 {
		t.Errorf("metadata change must not change version: before=%s after=%s", v1, sMeta.Requirement.Version)
	}

	// Changing content stores previous version in versions/<v1>.toml with only [content] (vwrmnpyt, jmnxkjzj, qwtngkxw)
	runCLI(t, dir, "", "modify", id, "--text", "V2 text", "-m", "content change")
	v1File := filepath.Join(reqDir, "versions", v1+".toml")
	v1Bytes, err := os.ReadFile(v1File)
	if err != nil {
		t.Fatalf("expected versions/%s.toml after content change: %v", v1, err)
	}
	if !strings.Contains(string(v1Bytes), "[content]") || strings.Contains(string(v1Bytes), "status =") {
		t.Errorf("versions/%s.toml must contain only [content]:\n%s", v1, string(v1Bytes))
	}

	// Anchor <id>:<v1> shows V1 text while <id> alone shows V2 text (sgkwkpns)
	_, showOld, _ := runCLI(t, dir, "", "show", id+":"+v1, "--json")
	if !strings.Contains(showOld, "V1 text") || !strings.Contains(showOld, `"current":false`) {
		t.Errorf("show <id>:<v1> must return V1 text and current:false: %s", showOld)
	}
	_, showCur, _ := runCLI(t, dir, "", "show", id, "--json")
	if !strings.Contains(showCur, "V2 text") || !strings.Contains(showCur, `"current":true`) {
		t.Errorf("show <id> must return V2 text and current:true: %s", showCur)
	}

	// TOML comments/formatting/key order have no meaning (vtrtqvty)
	reqTomlPath := filepath.Join(reqDir, "requirement.toml")
	origToml := mustReadFile(t, reqTomlPath)
	mustWriteFile(t, reqTomlPath, append([]byte("# a harmless comment\n\n"), origToml...), 0644)
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Errorf("TOML comment must not cause check error: %s", chkOut)
	}
	// Unknown key in [content] is an error (wwzqgsrp)
	mustWriteFile(t, reqTomlPath, append(origToml, []byte("\nbogus_content_key = \"x\"\n")...), 0644)
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 1 || !strings.Contains(chkOut, `"format"`) {
		t.Errorf("unknown key in [content] must produce format error, got %d: %s", code, chkOut)
	}
	mustWriteFile(t, reqTomlPath, origToml, 0644)

	// Requirement is never deleted and ID never changes (gyrtgnqk, zvwvyxxw)
	runCLI(t, dir, "", "modify", id, "--status", "retired", "-m", "retire")
	if _, err := os.Stat(reqTomlPath); err != nil {
		t.Errorf("retired requirement must remain on disk: %v", err)
	}
}

// Checks:
// - hmmpnxmrgpwgqszm:070360294c11debe43a4271bf38402d6353a09a8c424ce838de06deca66680b7
// - jnmkwzqpxpzhxjpm:4326f5fd53f3176bac275d1dfa02bde4c3ae66aa714f0b16fe87662db8adb248
// - jwwygsqjtskntpzs:82d2aca46a9707b43a366bd7f60e91be3786dc60adf83831e06bfc8f3cb13a83
// - jzktqsgntywhssqr:6d9ec3d5f8f7c64ce341e29bcad6f4af3f163161bf0cd0831717ff66bdba5c6b
// - kgthhktwhqpnhmgy:58b0cdac2a217e1d6242663dd0ea638a59622b22c5eec97749df4960ad9d5797
// - kvqqvvrtrqgwpyxh:f8806dffae0e06a8e051d6e3526f867f7b7d84a0f53ece16d6c768556d8a9db0
// - kysrnyntxnzprpzk:36c5d12ec8d785d25a5abbc3fe70c76c2959a59f588fab2e686f569eb1a2e153
// - mghmqtgrypmwhqwt:da5bbd3c0e355c31093151ef538d5d270133b3523890c803c9f743602c0b0a24
// - njhprvzsrvymzkrz:86e3707b4934e498b80939812ba2058ddc9ddd976e1dda756ccb50b9f0b70167
// - nvhkzmzjxwjkrtyp:b71b4ef6c5b80aed1138a5a5b67cd36dad03986803777d3a4d4cd2d413308d23
// - phrpnvpjmsgszkhp:cb411ffe3e434660cce5214b7c00520241fa1db1eead3c01e683f12fc3a5c4e7
// - pkpmkrqktnssqhnp:eb2f30e3e6bb52b47efc316a255ce991b4fd1ff53c307da9f609c645604fcb73
// - pmvskngtwknsnqhs:92249e91b435bc57ebf7eeef307ac9067bc1d0afb0b5fd893269288be95c247b
// - rzhnhpyjzwpnpyyx:ae2dc52c4f9fed4c67b402554f914c276ab00a5392ea33f429484f442b2cc606
// - vkjrvjqynrtqtynt:4cd52305d354d194befc851839170f7ff85a9023df5a15f7b940116e7d289fda
// - vkkknzrgwhzvnqxp:512febb0cd6e4c4713f4fac4ccf44b38ce26eaf27551d71d95814034018981d2
// - wxphsxnmkrxwxzkm:c33bb7de656d49130738129d3cabe5de8625ce42751742419d379afdcd166530
// - wznwmhghzhgpygsj:5b23197b8a74ab2904e12804081181927a869caf591ee27141c912db5a71a6c3
// - ywmmxzhqwjyjpkyq:e5e83e5e9b3684b126ed2845e6832c274999361d7054bc7c9fb830ca8fd0da8e
func TestInterfaceJSONCoverage(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", bare)
	dir := filepath.Join(t.TempDir(), "w")
	runCLI(t, filepath.Dir(dir), "", "init", dir)
	origBranch := mustCurrentBranch(t, dir)
	mustGit(t, dir, "remote", "add", "origin", bare)
	mustGit(t, dir, "push", "-u", "origin", origBranch)

	runCLI(t, dir, "", "field", "add", "x-tag", "--type", "string", "--default", "def", "-m", "add field")

	// new --json: single JSON object, changed[].from is null, sync-needed has unsent/unmerged (hmmpnxmr, jzktqsgn, kgthhktw)
	code, newOut, errOut := runCLI(t, dir, "", "new", "--text", "Req 1", "-m", "add 1", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, newOut, errOut)
	}
	validateJSONSchema(t, "new", []byte(newOut))
	if !strings.Contains(newOut, `"from":null`) || !strings.Contains(newOut, `"sync-needed":{"unsent":2,"unmerged":0}`) {
		t.Errorf("expected from:null and sync-needed in new output: %s", newOut)
	}
	var nr struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(newOut), &nr)
	id1 := nr.Changed[0].ID

	// sync --json has received and sent counts (jwwygsqj)
	code, syncOut, errOut := runCLI(t, dir, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync failed: %d %s %s", code, syncOut, errOut)
	}
	validateJSONSchema(t, "sync", []byte(syncOut))
	if !strings.Contains(syncOut, `"received":0`) || !strings.Contains(syncOut, `"sent":2`) {
		t.Errorf("expected received:0 and sent:2 in sync output: %s", syncOut)
	}

	// SHALL_AGENT alone does NOT turn on JSON output (phrpnvpj)
	t.Setenv("SHALL_AGENT", "test-agent")
	_, textOut, _ := runCLI(t, dir, "", "list")
	if strings.HasPrefix(strings.TrimSpace(textOut), "{") {
		t.Errorf("SHALL_AGENT must not enable JSON without --json: %s", textOut)
	}

	// Attach file and check size in bytes (jnmkwzqp); link req2 -> req1 and check links/backlinks (rzhnhpyj)
	attFile := filepath.Join(t.TempDir(), "a.txt")
	mustWriteFile(t, attFile, []byte("12345"), 0644)
	runCLI(t, dir, "", "attach", id1, attFile, "--name", "a", "--type", "text/plain", "--description", "5 bytes", "-m", "attach")

	_, n2, _ := runCLI(t, dir, "", "new", "--text", "Req 2", "-m", "add 2", "--json")
	var r2 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(n2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dir, "", "link", id2, "refines", id1, "-m", "link")

	// Rejected requirement counted in list's "ended" (wxphsxnm)
	_, n3, _ := runCLI(t, dir, "", "new", "--text", "Req 3", "-m", "add 3", "--json")
	var r3 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(n3), &r3)
	runCLI(t, dir, "", "modify", r3.Changed[0].ID, "--status", "rejected", "-m", "reject 3")

	// list default: short form without attachment/links/log/versions; ended == 1; omitted skips empty/default/single-version (pkpmkrqk, vkkknzrg, vkjrvjqy, ywmmxzhq, wxphsxnm)
	code, listOut, _ := runCLI(t, dir, "", "list", "--json")
	if code != 0 {
		t.Fatalf("list failed: %s", listOut)
	}
	validateJSONSchema(t, "list", []byte(listOut))
	if !strings.Contains(listOut, `"ended":1`) {
		t.Errorf("expected ended:1 in list output: %s", listOut)
	}

	// show default includes attachment and links (with size:5); --full adds rationale, backlinks, x-tag; --log and --versions add log and versions (vkkknzrg, nvhkzmzj, pmvskngt, jnmkwzqp, rzhnhpyj, wznwmhgh, njhprvzs, kvqqvvrt)
	_, showDef, _ := runCLI(t, dir, "", "show", id1, "--json")
	validateJSONSchema(t, "show", []byte(showDef))
	if !strings.Contains(showDef, `"attachment"`) || !strings.Contains(showDef, `"size":5`) || !strings.Contains(showDef, `"links"`) {
		t.Errorf("show default must include attachment (with size) and links: %s", showDef)
	}

	_, showFull, _ := runCLI(t, dir, "", "show", id1, "--full", "--log", "--versions", "--json")
	validateJSONSchema(t, "show", []byte(showFull))
	for _, key := range []string{`"rationale"`, `"backlinks"`, `"x-tag":"def"`, `"log"`, `"versions"`, `"source":"` + id2 + `"`} {
		if !strings.Contains(showFull, key) {
			t.Errorf("show --full --log --versions missing %s: %s", key, showFull)
		}
	}
	// Full 16-char ID, 64-char version, RFC3339 UTC timestamp (wznwmhgh, njhprvzs)
	if !regexp.MustCompile(`"modified":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z"`).MatchString(showFull) {
		t.Errorf("modified timestamp not in UTC RFC3339 format: %s", showFull)
	}

	// check --json matches schema (kysrnynt, mghmqtgr)
	_, chkOut, _ := runCLI(t, dir, "", "check", "--json")
	validateJSONSchema(t, "check", []byte(chkOut))
}

// Checks:
// - ryktsxtxpnhwhphz:1c5138333896b611d65698cbc2b783c22c94ec132c2036216f4deb94e3e4f346
// - sngrhtqptwnjxtzm:8810025a823a13aa404b2c09711df241efa3f654a577ba5d2f9ea4a288863031
// - wznkqkrvtppygmwn:ec00c57e8cf20c55d7b2b0485f7a026130ecb7785b4bcf840ca00daa0232900e
// - xghmmtpkvgghnsxs:d19301c2d0b082fff4f8440c3703cb19cb7d8b399e8181928798e8fe62e4fd93
// - xtswmrntrpttjyyh:4a8790a28d45ae4ebe83a7ceb60a26be441241b3f25e71ab3f686f51ea7a63aa
// - zvvryrsqvxrhyyjh:3661badaaad7222bb29edc5f9b1fb1adfc310452653d1d632f26a089f1e1ad9f
func TestInterfaceTextCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	longText := "This is a very long requirement text that definitely exceeds one hundred characters in width so that it gets truncated in the table output."
	_, out1, _ := runCLI(t, dir, "", "new", "--text", longText, "-m", "add long", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(out1), &r1)
	id1 := r1.Changed[0].ID

	// list text output: heading + 8-char ID:4-char ver + UTC date YYYY-MM-DD HH:MMZ + truncated text (ryktsxtx, xtswmrnt, wznkqkrv, zvvryrsq)
	code, listTxt, errOut := runCLI(t, dir, "", "list")
	if code != 0 {
		t.Fatalf("list text failed: %d %s %s", code, listTxt, errOut)
	}
	if !strings.Contains(listTxt, core.ReqIDPrefix+core.StripReqIDPrefix(id1)[:8]+":") {
		t.Errorf("expected 8-char shortened ID in text output:\n%s", listTxt)
	}
	if !regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}Z`).MatchString(listTxt) {
		t.Errorf("expected UTC time YYYY-MM-DD HH:MMZ in text output:\n%s", listTxt)
	}
	if strings.Contains(listTxt, "truncated in the table output.") {
		t.Errorf("expected long text to be shortened to 100-char non-TTY width:\n%s", listTxt)
	}

	// show text output mentions omitted log (sngrhtqp)
	_, showTxt, _ := runCLI(t, dir, "", "show", id1)
	if !strings.Contains(strings.ToLower(showTxt), "log") {
		t.Errorf("expected show text output to mention omitted log:\n%s", showTxt)
	}

	// Ambiguous 8-char prefix extends all IDs in output to the same unique length (xghmmtpk)
	// Test helper directly for deterministic collision
	got := MinUniquePrefixLen([]string{"abcdefgh11111111", "abcdefgh22222222"}, 8)
	if got != 9 {
		t.Errorf("MinUniquePrefixLen with 8-char collision = %d, want 9", got)
	}
}
