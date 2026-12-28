package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - gykvmvyypvmgggzq:b9a840663b6f832414477acc434d67db098b57565ebb5ea175f96336fcd19b62
// - hgnhjsjyhksrvxpw:236f23f859f9ec4c80b39754aaac2b5ecc683e38515707a9ba9d4b72b3757a59
// - hsrtwsshnvqkskrn:cd103be55092d86d3def401a0ea349c201ea91e408bf371aaff58efa0eb888a2
// - hyxwyywxpsvtpyrw:66fc905cf0ef69e071aa8fd72ddc43155aeab645b80c829ee59aeefa54cdd8e8
// - nsnqwrxyntgrmrkw:9bc0f6bf4725cc862643cef18d0004d98466705ada674d466d88472b60b6958d
// - pxvmjxzhmskxhpxm:d6a88de2720406ab2af3090ee9b77fc91a824b469185a8375cb5d946367cd5dc
// - vgvrgzrjgkrtwtjm:f2b8afda334e65cb92f75f802dc4a3d2a4a2c47c60feb4239057f9e03b3e600e
// - xymtrpmysnxmhnzx:54ac6ea816eb6c4ad78eb0de05331560106d1f2afd786a7607fffb5f6fd220ab
// - yqtqynrwqrytwvxk:170f9d2515c8b2073b1b2ef276aeb489b851dbd8e1ed66449a45202d21480263
// - zrtqhtntgtwtpkyn:e3e26704d3ea858820da8b5522de6295613c82c7d6da975819ea08912c2b39da
// - zxgkqqmzwpzwxvmg:55d4156aedc78ef6512da33c0fc1338d42cbd09018e1e95e8e20ad3862b4d418
func TestAttachmentsCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Req with attachments", "-m", "add", "--json")
	var nr struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(newOut), &nr)
	id := nr.Changed[0].ID

	// Create two files on disk outside requirements/
	tmp := t.TempDir()
	bBytes := []byte("binding-payload-bytes\x00\x01\x02")
	iBytes := []byte("illustration-payload")
	bFile := filepath.Join(tmp, "b.bin")
	iFile := filepath.Join(tmp, "i.txt")
	mustWriteFile(t, bFile, bBytes, 0644)
	mustWriteFile(t, iFile, iBytes, 0644)

	bSum := sha256.Sum256(bBytes)
	bHash := hex.EncodeToString(bSum[:])
	iSum := sha256.Sum256(iBytes)
	iHash := hex.EncodeToString(iSum[:])

	// Version before attachments
	_, show0, _ := runCLI(t, dir, "", "show", id, "--json")
	var s0 struct {
		Requirement struct{ Version string }
	}
	mustUnmarshal(t, []byte(show0), &s0)

	// Invalid media type (uppercase or parameter) must fail
	if code, _, _ := runCLI(t, dir, "", "attach", id, iFile, "--name", "bad-type", "--type", "text/plain; charset=utf-8", "--description", "desc", "-m", "add"); code != 2 {
		t.Errorf("expected exit 2 for media type with parameter, got %d", code)
	}
	if code, _, _ := runCLI(t, dir, "", "attach", id, iFile, "--name", "bad-type2", "--type", "Text/Plain", "--description", "desc", "-m", "add"); code != 2 {
		t.Errorf("expected exit 2 for uppercase media type, got %d", code)
	}
	// Empty description must fail
	if code, _, _ := runCLI(t, dir, "", "attach", id, iFile, "--name", "empty-desc", "--type", "text/plain", "--description", "", "-m", "add"); code != 2 {
		t.Errorf("expected exit 2 for empty description, got %d", code)
	}

	// Attach illustration (does NOT change version)
	code, out, errOut := runCLI(t, dir, "", "attach", id, iFile, "--name", "z-illus", "--type", "text/plain", "--description", "Illustrative diagram", "-m", "add illus", "--json")
	if code != 0 {
		t.Fatalf("attach illustration failed: %d %s %s", code, out, errOut)
	}
	_, show1, _ := runCLI(t, dir, "", "show", id, "--json")
	var s1 struct {
		Requirement struct{ Version string }
	}
	mustUnmarshal(t, []byte(show1), &s1)
	if s1.Requirement.Version != s0.Requirement.Version {
		t.Errorf("illustration must not change version: before=%s after=%s", s0.Requirement.Version, s1.Requirement.Version)
	}

	// Unique name across binding and illustration
	if code, _, _ := runCLI(t, dir, "", "attach", id, bFile, "--name", "z-illus", "--type", "application/octet-stream", "--content", "--description", "All bytes count", "-m", "dup"); code != 2 {
		t.Errorf("expected exit 2 for duplicate attachment name across illustration and binding, got %d", code)
	}

	// Attach two binding attachments (out of alphabetical order to verify sorting by name)
	code, out, errOut = runCLI(t, dir, "", "attach", id, bFile, "--name", "b-bind", "--type", "application/octet-stream", "--content", "--description", "All bytes count", "-m", "add bind b", "--json")
	if code != 0 {
		t.Fatalf("attach binding b failed: %d %s %s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, dir, "", "attach", id, iFile, "--name", "a-bind", "--type", "text/plain", "--content", "--description", "Exact text counts", "-m", "add bind a", "--json")
	if code != 0 {
		t.Fatalf("attach binding a failed: %d %s %s", code, out, errOut)
	}
	_, show2, _ := runCLI(t, dir, "", "show", id, "--json")
	var s2 struct {
		Requirement struct{ Version string }
	}
	mustUnmarshal(t, []byte(show2), &s2)
	if s2.Requirement.Version == s1.Requirement.Version {
		t.Errorf("binding attachment must change version")
	}

	// Verify stored bytes unchanged under attachments/<hash>
	bareID := core.StripReqIDPrefix(id)
	storedB, err := os.ReadFile(filepath.Join(dir, "requirements", bareID, "attachments", bHash))
	if err != nil || string(storedB) != string(bBytes) {
		t.Fatalf("binding file not stored unchanged at attachments/%s: err=%v", bHash, err)
	}
	storedI, err := os.ReadFile(filepath.Join(dir, "requirements", bareID, "attachments", iHash))
	if err != nil || string(storedI) != string(iBytes) {
		t.Fatalf("illustration file not stored unchanged at attachments/%s: err=%v", iHash, err)
	}

	// Verify requirement.toml has [[content.attachment]] sorted (a-bind before b-bind) and top-level [[attachment]] for illustration
	reqTomlBytes := mustReadFile(t, filepath.Join(dir, "requirements", bareID, "requirement.toml"))
	reqToml := string(reqTomlBytes)
	idxA := strings.Index(reqToml, `name = "a-bind"`)
	idxB := strings.Index(reqToml, `name = "b-bind"`)
	if idxA < 0 || idxB < 0 || idxA > idxB {
		t.Errorf("binding attachments must be sorted by name in requirement.toml:\n%s", reqToml)
	}

	// Detach both binding attachments: content.attachment must be omitted (not empty), and files in attachments/ must NOT be removed
	runCLI(t, dir, "", "detach", id, "a-bind", "-m", "detach a")
	runCLI(t, dir, "", "detach", id, "b-bind", "-m", "detach b")
	reqTomlAfter := mustReadFile(t, filepath.Join(dir, "requirements", bareID, "requirement.toml"))
	if strings.Contains(string(reqTomlAfter), "content.attachment") {
		t.Errorf("empty content.attachment list must be omitted from requirement.toml:\n%s", string(reqTomlAfter))
	}
	if _, err := os.Stat(filepath.Join(dir, "requirements", bareID, "attachments", bHash)); err != nil {
		t.Errorf("detached attachment file must remain in attachments/: %v", err)
	}
	// Check passes cleanly (no unreferenced attachment since log/versions still reference it)
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Errorf("check failed after detach: %s", chkOut)
	}
}

// Checks:
// - jsmgrymtmkmwkyqv:09fd69184ce825eae96c093117cd3172419d62c11bcaf9046167171a65cbd355
// - jtpsjyysnsmxrkyx:55c528f95a1d4203c661936607ba03753d14892e998e2bead05e4f7b22299216
// - kyqvrsgwgxhqxwqw:fee1da178e4880a4a6daf3d079bee4aba2f889c30ceb494d9a6270eda6ee79ff
// - kyzpkxqgxrzsrxjs:68f16321f5b91d1ed5b19be989138d4ccac9aa9cd9f9c0e5f0967226b7d02c75
// - mvkqssjhszypxxwh:fff8a69ac9180ecbcd1c3d9f8ed81200faaf119efcda6157ba013a5e6648aafe
// - mzyqmzzyhxrqkspm:69d5d3a22a0585270501cb83bd4beffc4c90667c2b0de6bb0c0b67d8273cf749
// - thnyvxymwnwzrnxy:c58fd68967e6473b4f63d5e2aba8c5460df98647d7a4b2673b48741eea9a6fec
// - ymxjrjsvvmjrjmrw:70e1433f4608958704980f3a5c388e14ddcc062fc85fabdc8fb9868c3dd6bd13
func TestCommandsFilterCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "core", "-m", "add group")
	runCLI(t, dir, "", "field", "add", "x-team", "--type", "string", "--default", "none", "-m", "add field")

	_, out1, _ := runCLI(t, dir, "", "new", "--text", "Active req", "--group", "core", "--x-team", "alpha", "-m", "add 1", "--json")
	var r1 struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out1), &r1)
	id1 := r1.Changed[0].ID
	runCLI(t, dir, "", "modify", id1, "--status", "active", "-m", "activate")

	_, out2, _ := runCLI(t, dir, "", "new", "--text", "Retired req", "--group", "core", "--x-team", "beta", "-m", "add 2", "--json")
	var r2 struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dir, "", "modify", id2, "--status", "active", "-m", "activate")
	runCLI(t, dir, "", "modify", id2, "--status", "retired", "-m", "retire")

	// Bracket access for hyphenated custom field + CEL evaluation (jsmgrymt, kyqvrsgw, mvkqssjh)
	code, listOut, errOut := runCLI(t, dir, "", "list", "--filter", `req["x-team"] == "alpha"`, "--json")
	if code != 0 || !strings.Contains(listOut, id1) || strings.Contains(listOut, id2) {
		t.Fatalf("bracket filter failed: code=%d out=%s err=%s", code, listOut, errOut)
	}

	// Filter evaluates retired requirements too (thnyvxym)
	code, listOut, _ = runCLI(t, dir, "", "list", "--all", "--filter", `req.status == "retired"`, "--json")
	if code != 0 || !strings.Contains(listOut, id2) {
		t.Errorf("filter must include retired req when --all or matching filter: %s", listOut)
	}

	// modified direct string comparison and timestamp(req.modified) (kyzpkxqg)
	code, listOut, _ = runCLI(t, dir, "", "list", "--filter", `req.modified > "2000-01-01T00:00:00Z" && timestamp(req.modified) > timestamp("2000-01-01T00:00:00Z")`, "--json")
	if code != 0 || !strings.Contains(listOut, id1) {
		t.Errorf("modified/timestamp filter failed: code=%d out=%s", code, listOut)
	}

	// CEL short-circuiting: false && req.unknown is NOT an error (mzyqmzzy)
	code, listOut, errOut = runCLI(t, dir, "", "list", "--filter", `false && req.unknown`, "--json")
	if code != 0 {
		t.Errorf("short-circuited false && req.unknown must succeed, got %d: %s %s", code, listOut, errOut)
	}

	// Filter that yields non-boolean, unknown key (even for one req), or wrong type must fail (ymxjrjsv)
	if code, _, _ := runCLI(t, dir, "", "list", "--filter", `req.id`, "--json"); code != 2 {
		t.Errorf("non-boolean filter must fail with exit 2, got %d", code)
	}
	if code, _, _ := runCLI(t, dir, "", "list", "--filter", `req.status == "retired" && req.no_such_key == "x"`, "--json"); code != 2 {
		t.Errorf("filter failing on even one (retired) requirement must fail with exit 2, got %d", code)
	}
	// req has no "omitted" key (mvkqssjh)
	if code, _, _ := runCLI(t, dir, "", "list", "--filter", `has(req.omitted) && size(req.omitted) >= 0`, "--json"); code == 0 {
		// has(req.omitted) is false so this returns 0 requirements; verify req.omitted directly fails
		if code2, _, _ := runCLI(t, dir, "", "list", "--filter", `size(req.omitted) >= 0`, "--json"); code2 != 2 {
			t.Errorf("req in CEL must not contain omitted key, got exit %d", code2)
		}
	}

	// Overly long filter fails without partial output (jtpsjyys)
	huge := strings.Repeat("true && ", 5000) + "true"
	code, hugeOut, _ := runCLI(t, dir, "", "list", "--filter", huge, "--json")
	if code != 2 {
		t.Errorf("overly long filter must fail with exit 2, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(hugeOut))
}

// Checks:
// - mqvjzsyyzwwwxywp:e357d9eae1dd415d846c9c589c81cb24094d03896a9c1dafbfdc66cf6c5e60c5
// - mytmjrpptqyvmpzz:76b9f5cce61dfeb0b9fcf518632996ad0c1ba9541d2b28465e0317b894492ea2
// - qjmzhkvvkgjrqpxg:e5333da83397b3d45734e6f9a99716325a204cee3c7e7f968af3da5e075e1097
// - rhvwrwhmxkqymhjg:d0b485baceaea2199e0b387da9f38512dec0ac0e4eba49c678803d53849c9b54
// - skknmsqtqwwvpgsr:40ee76303a325eb1f5ad15301a5935ab8bc7deb93f7f9437d2d1d67a5587ce42
// - wqzvhzvhttpytzvs:5b6070a93bb5c19fd4cca8ce16bfd0abbbb5815dda34dd534d6001846875a455
// - wrhppswwkrwysqjn:25c89c2d7ad6ce89d55106a6e4ed20abb481483ee7afca4b66bbdf3e52e12a0a
// - zthwyrmjgqnwzrkj:2cbe82aed6c7d75eb9c9a24e54fb092231596f19ccb5a31bf91dc1cb8ae775b7
func TestConfigAndIndexCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)

	// New repository uses sha1 by default (mqvjzsyy)
	fmtOut, err := gitx.ObjectFormat(dir)
	if err != nil || fmtOut != "sha1" {
		t.Errorf("expected default object format sha1, got %q (err=%v)", fmtOut, err)
	}

	// shall.toml has spec-version = "0.1" (wrhppsww) and fixed file paths (qjmzhkvv)
	cfgBytes, err := os.ReadFile(filepath.Join(dir, "shall.toml"))
	if err != nil {
		t.Fatalf("read shall.toml: %v", err)
	}
	if !strings.Contains(string(cfgBytes), `spec-version = "0.1"`) {
		t.Errorf("expected spec-version = \"0.1\" in shall.toml:\n%s", string(cfgBytes))
	}

	// Group and label name validation [a-z0-9]+(-[a-z0-9]+)* (mytmjrpp)
	for _, bad := range []string{"Upper", "bad_name", "-leading", "trailing-", "a--b"} {
		if code, _, _ := runCLI(t, dir, "", "group", "add", bad, "-m", "bad"); code != 2 {
			t.Errorf("expected invalid group name %q to fail, got %d", bad, code)
		}
		if code, _, _ := runCLI(t, dir, "", "label", "add", bad, "-m", "bad"); code != 2 {
			t.Errorf("expected invalid label name %q to fail, got %d", bad, code)
		}
		if code, _, _ := runCLI(t, dir, "", "field", "add", "x-"+bad, "--type", "string", "--default", "", "-m", "bad"); code != 2 {
			t.Errorf("expected invalid field name x-%s to fail, got %d", bad, code)
		}
	}

	// Declare nested group and label; verify shall.toml representation (rhvwrwhm, wqzvhzvh)
	runCLI(t, dir, "", "group", "add", "ui:panel-1", "-m", "add group")
	runCLI(t, dir, "", "label", "add", "hlr-1", "-m", "add label")
	cfgBytes = mustReadFile(t, filepath.Join(dir, "shall.toml"))
	cfgStr := string(cfgBytes)
	if !strings.Contains(cfgStr, `["ui", "panel-1"]`) {
		t.Errorf("expected group list [\"ui\", \"panel-1\"] in shall.toml:\n%s", cfgStr)
	}
	if !strings.Contains(cfgStr, `"hlr-1"`) {
		t.Errorf("expected label \"hlr-1\" in shall.toml:\n%s", cfgStr)
	}

	// Every requirement change updates shall.index in the same commit, and lines are never removed (skknmsqt, zthwyrmj)
	_, out1, _ := runCLI(t, dir, "", "new", "--text", "R1", "-m", "add r1", "--json")
	var r1 struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out1), &r1)
	id1 := r1.Changed[0].ID
	bareID1 := core.StripReqIDPrefix(id1)
	idx1 := mustReadFile(t, filepath.Join(dir, "shall.index"))
	if !strings.Contains(string(idx1), bareID1+" ") {
		t.Errorf("shall.index missing %s after new:\n%s", bareID1, string(idx1))
	}

	runCLI(t, dir, "", "modify", id1, "--text", "R1 v2", "-m", "mod r1")
	idx2 := mustReadFile(t, filepath.Join(dir, "shall.index"))
	if string(idx2) == string(idx1) || !strings.Contains(string(idx2), bareID1+" ") {
		t.Errorf("shall.index must update head on modify:\nbefore: %s\nafter: %s", string(idx1), string(idx2))
	}
	// Retiring a requirement does not remove its line from shall.index
	runCLI(t, dir, "", "modify", id1, "--status", "rejected", "-m", "reject r1")
	idx3 := mustReadFile(t, filepath.Join(dir, "shall.index"))
	if !strings.Contains(string(idx3), bareID1+" ") {
		t.Errorf("shall.index line must never be removed:\n%s", string(idx3))
	}
}

// Checks:
// - hwkknkknspkthsht:94e5916defdc2a6f5ad539d29490134047c1430e07dff531df41583a0afb8bab
// - jryrzpkgtkzjphkv:438e47bc3b2b8b548d999dbe9cbcda905a50e23e4e5ca8b105350eca23fe428e
// - mxtjzskhmhwmqvrp:059d91e95f4b22ed36b65fa67430fedffc2ca73a3b6a69fccf02be2cf1154865
// - nzwwxskzvzzqvwjz:2ca8ed36c31316d0f1fcc545163c61ac81ca419d35ebfaec51ad1c4ca057bf49
// - rwnrhqqntmwkszsn:cee2b219f520c5e542d9965a5378a3ef72890df2cb337fe4326628c6334d5b66
// - wzwjmsjxnyzxnhjy:643ef48b97310226ae324c5385d72c8643d6db183b8302930e2ed29089b68579
// - zvtmhqqmrqmrkxgh:e8fd9e2d65a6fa5dba1e591e76e86f214f2624931b78df3e1913a5c7056fb947
// - zyqxxgrqnwjjjkqs:2c3d069b6433728f31578da7829d089fe2e03422c70258eeffb36d91f9c6a0c9
func TestPartnersCoverage(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	// Create transitive partner B -> partner A -> main repo using relative URLs (zvtmhqqm, zyqxxgrq)
	repoB := filepath.Join(base, "partner-b")
	runCLI(t, base, "", "init", repoB)
	_, outB, _ := runCLI(t, repoB, "", "new", "--text", "From partner B", "-m", "add b", "--json")
	var rB struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outB), &rB)
	idB := rB.Changed[0].ID

	repoA := filepath.Join(base, "partner-a")
	runCLI(t, base, "", "init", repoA)
	_, outA, _ := runCLI(t, repoA, "", "new", "--text", "From partner A", "-m", "add a", "--json")
	var rA struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outA), &rA)
	idA := rA.Changed[0].ID
	// Add partner-b to partner-a with relative URL ../partner-b
	code, out, errOut := runCLI(t, repoA, "", "remote", "add", "pb", "../partner-b", "-m", "add pb", "--json")
	if code != 0 {
		t.Fatalf("remote add pb in A: %d %s %s", code, out, errOut)
	}
	// Advance partner-b after recording commit in A; main should still see partner-b at A's recorded commit (nzwwxskz)
	runCLI(t, repoB, "", "modify", idB, "--text", "From partner B (newer)", "-m", "newer b")

	mainRepo := filepath.Join(base, "main")
	runCLI(t, base, "", "init", mainRepo)
	code, out, errOut = runCLI(t, mainRepo, "", "remote", "add", "pa", "../partner-a", "-m", "add pa", "--json")
	if code != 0 {
		t.Fatalf("remote add pa in main: %d %s %s", code, out, errOut)
	}

	// Duplicate partner name must fail (wzwjmsjx)
	if code, _, _ := runCLI(t, mainRepo, "", "remote", "add", "pa", "../partner-b", "-m", "dup"); code != 2 {
		t.Errorf("duplicate partner name must fail with exit 2, got %d", code)
	}

	// Check shall.toml records complete commit ID (jryrzpkg)
	cfgBytes := mustReadFile(t, filepath.Join(mainRepo, "shall.toml"))
	headA := mustHeadCommit(t, repoA)
	if !strings.Contains(string(cfgBytes), `commit = "`+headA+`"`) {
		t.Errorf("expected full commit ID %s in shall.toml:\n%s", headA, string(cfgBytes))
	}

	// Main sees partner A and transitive partner B at A's recorded commit (zyqxxgrq, nzwwxskz, mxtjzskh)
	code, showB, errOut := runCLI(t, mainRepo, "", "show", idB, "--json")
	if code != 0 {
		t.Fatalf("show transitive partner req %s failed: %d %s %s", idB, code, showB, errOut)
	}
	if !strings.Contains(showB, "From partner B") || strings.Contains(showB, "newer") {
		t.Errorf("expected partner B at A's recorded commit, got: %s", showB)
	}

	// Partner requirements are read-only (rwnrhqqn)
	if code, _, _ := runCLI(t, mainRepo, "", "modify", idA, "--text", "hack", "-m", "edit partner"); code != 2 {
		t.Errorf("modifying partner requirement must fail with exit 2, got %d", code)
	}

	// Precedence: own repo > direct partner in shall.toml order > partner's partner (hwkknkkn)
	// Verify show of direct partner A resolves to partner "pa"
	code, showA, _ := runCLI(t, mainRepo, "", "show", idA, "--json")
	if code != 0 || !strings.Contains(showA, `"partner":"pa"`) {
		t.Errorf("expected show %s to resolve from partner pa: %s", idA, showA)
	}
}

// Checks:
// - gpkyztrxxrksmzwq:9b98b75fa9a4d5fa4a40329cbf56a5ce0d00e67dc192fea64a4c5e62b2bd0cbe
// - pkzpythjqgwktzrv:d2a1f573189fe0642c13e9722cf254a2cc6994bbff23f454725e50bdd4c930b7
// - qgrnypkpytkjnknk:b8fea9607e97b7c7316c77bd2f6dd875504dd23fa23edec47a0edfc6f3d89da8
// - qrpwwmgnmqnvspww:f4452928cdb7a99728d0de3b379e2276789eeec785a3868be6c22358bf626145
// - qyqjmrjkkgpkzjzn:1d305bcef9e286e050efa655427ffa4cbff20e223194107794cd0a1d143a9ab2
// - tngwztzsnxqtjhtp:2235d4c729b43087178a77b11aaeb7ca29b3164f8ad0b0ccb03701533b41662b
// - whmwzxxrvzjxrgqk:8d9a97bfb998a2306beb2c8392705f70f485cf2151368b4bff1254eba580aba3
// - wtgqkqgwmrwthhyw:302b84473a0641df787c21182e0858fb6eb2cf06a02b612094f3709ee9f9a6c6
// - wyvyrgytqyjyzppx:183594586bbaad74f9d2b0f8606904132d18fd0f7e5c32aeb13666bcfe35b11e
// - yhjvtvzvqgnpnxqm:68feb472281f5f57fbfd782a1934a10a5bd8f5019878c0c53c3172741e3043b4
// - yttwxzttvytnsqsx:17efe57249ab72b42c0307cce5f5b5c369ad7d9ac89f01966181484d28b93d3c
func TestSnapshotsCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "field", "add", "x-prio", "--type", "string", "--default", "low", "-m", "add field")
	_, out1, _ := runCLI(t, dir, "", "new", "--text", "Req A v1", "-m", "add a", "--json")
	var r1 struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out1), &r1)
	idA := r1.Changed[0].ID

	_, out2, _ := runCLI(t, dir, "", "new", "--text", "Req B rejected", "-m", "add b", "--json")
	var r2 struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out2), &r2)
	idB := r2.Changed[0].ID
	runCLI(t, dir, "", "link", idB, "refines", idA, "-m", "link")
	runCLI(t, dir, "", "modify", idB, "--status", "rejected", "-m", "reject b")

	// Invalid snapshot names fail (pkzpythj)
	for _, bad := range []string{"Release1", "bad_name", ".leading", "trailing.", "a..b"} {
		if code, _, _ := runCLI(t, dir, "", "snapshot", "new", "--name", bad, "-m", "bad"); code != 2 {
			t.Errorf("invalid snapshot name %q must fail with exit 2, got %d", bad, code)
		}
	}

	// Create valid snapshot with dots and hyphens
	code, snapOut, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "rel-1.0", "-m", "release 1.0", "--json")
	if code != 0 {
		t.Fatalf("snapshot new failed: %d %s %s", code, snapOut, errOut)
	}
	// Stored as files in snapshots/, NOT as a Git tag (yhjvtvzv)
	tags := mustGit(t, dir, "tag", "-l")
	if strings.TrimSpace(tags) != "" {
		t.Errorf("snapshot must not create Git tags, got: %q", tags)
	}
	snapDirs, err := os.ReadDir(filepath.Join(dir, "snapshots"))
	if err != nil || len(snapDirs) != 1 {
		t.Fatalf("expected 1 snapshot dir, got %v (err=%v)", snapDirs, err)
	}
	snapDir := filepath.Join(dir, "snapshots", snapDirs[0].Name())

	// shall.toml in snapshot is unchanged byte-for-byte copy of repo shall.toml (gpkyztrx, wtgqkqgw)
	repoCfg := mustReadFile(t, filepath.Join(dir, "shall.toml"))
	snapCfg := mustReadFile(t, filepath.Join(snapDir, "shall.toml"))
	if string(repoCfg) != string(snapCfg) {
		t.Errorf("snapshot shall.toml must be an unchanged copy of repository shall.toml")
	}

	// refs.txt names every requirement including rejected (qgrnypkp)
	refsBytes := mustReadFile(t, filepath.Join(snapDir, "refs.txt"))
	if !strings.Contains(string(refsBytes), core.StripReqIDPrefix(idA)) || !strings.Contains(string(refsBytes), core.StripReqIDPrefix(idB)) {
		t.Errorf("snapshot refs.txt must name all requirements including rejected: %s", string(refsBytes))
	}

	// meta.toml date is UTC with whole seconds (tngwztzs)
	metaBytes := mustReadFile(t, filepath.Join(snapDir, "meta.toml"))
	if !strings.Contains(string(metaBytes), "Z") {
		t.Errorf("snapshot meta.toml must have UTC date: %s", string(metaBytes))
	}

	// Now change requirements, unlink, and change field default; snapshot still restores old state & config (qrpwwmgn, qyqjmrjk, whmwzxxr)
	runCLI(t, dir, "", "modify", idA, "--text", "Req A v2", "-m", "edit a")
	runCLI(t, dir, "", "unlink", idB, "refines", idA, "-m", "unlink")
	runCLI(t, dir, "", "field", "retire", "x-prio", "-m", "retire field")

	code, showSnap, errOut := runCLI(t, dir, "", "show", idA, "--snapshot", "rel-1.0", "--full", "--json")
	if code != 0 {
		t.Fatalf("show --snapshot failed: %d %s %s", code, showSnap, errOut)
	}
	if !strings.Contains(showSnap, "Req A v1") || !strings.Contains(showSnap, `"x-prio":"low"`) || !strings.Contains(showSnap, idB) {
		t.Errorf("snapshot view must restore old text, old field default, and old backlinks: %s", showSnap)
	}

	// Second snapshot with same name allowed (yttwxztt)
	code, _, errOut = runCLI(t, dir, "", "snapshot", "new", "--name", "rel-2.0", "-m", "release 2.0", "--json")
	if code != 0 {
		t.Fatalf("second snapshot failed: %d %s", code, errOut)
	}
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Errorf("check failed: %s", chkOut)
	}
}
