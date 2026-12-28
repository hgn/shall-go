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
// - kyzytphqvzrmqkjg:65914b060fd13afeea3c3dc51db7d736d2ac6524eccb563f9d176abd0eb50590
// - njsqkhmjpzpxnzhs:e3262b02cd4f921b4f28bd61c6de2ea10b4073fca2e4163a21901de168d418f5
// - nyhgrzmksjrwgzjy:79a5f37524cf01749ab40e9413fdff8f42b08192d22efbaa25edc8d623936704
// - rsxxvkzqhwryhspt:f510e8fe3080f24fb34d9b1c30ec35c9d23ad9d1ba32fd716b5c44747ef6f85b
// - sgmjsmyytszzwvgq:c9638667838f686b4d70d8f7edd93922788e4268620bd71d99e39dd5f6459569
// - ssvnnyhmgsvjxgjz:7f4af6e3e2e979e89b7430fb39761bf26d460003ea49b6e8004fd2d628575703
// - trjgqnpghhqythtx:5945a3e864f884accc800902ce08fa4a4d6b86436c94b946131a138db98421bc
// - yymphhxpzgjpnmrp:3f983bc170b6b501e3adb2f011d361ec2e19f6e60db96031de597211b90f0a13
func TestCommandsCompareCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, out1, _ := runCLI(t, dir, "", "new", "--text", "Draft one", "-m", "add 1", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(out1), &r1)
	id1 := r1.Changed[0].ID
	_, show1, _ := runCLI(t, dir, "", "show", id1, "--json")
	var s1 struct{ Requirement struct{ Version string } }
	_ = json.Unmarshal([]byte(show1), &s1)
	v1 := s1.Requirement.Version

	// outdated refuses ID without version (rsxxvkzq)
	if code, _, _ := runCLI(t, dir, "", "outdated", id1, "--json"); code != 2 {
		t.Errorf("outdated without version must fail with exit 2, got %d", code)
	}

	// outdated does NOT report draft status as outdated (yymphhxp), and reads from stdin with '-' (njsqkhmj)
	code, out, errOut := runCLI(t, dir, id1+":"+v1+"\n", "outdated", "-", "--json")
	if code != 0 {
		t.Fatalf("outdated on current draft must exit 0, got %d: %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "outdated", []byte(out))

	// Modify text + retire -> outdated reports both "changed" and "ended" (sgmjsmyy, nyhgrzmk)
	runCLI(t, dir, "", "modify", id1, "--text", "Changed text", "--status", "rejected", "-m", "change and reject")
	// Unknown anchor is echoed verbatim (ssvnnyhm)
	unknownAnchor := "gggggggggggggggg:0123456789abcdef"
	code, out, _ = runCLI(t, dir, id1+":"+v1+" "+unknownAnchor+"\n", "outdated", "-", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 for changed+ended+unknown, got %d: %s", code, out)
	}
	if !strings.Contains(out, `"changed"`) || !strings.Contains(out, `"ended"`) || !strings.Contains(out, unknownAnchor) {
		t.Errorf("expected changed, ended, and exact unknown anchor %s in: %s", unknownAnchor, out)
	}

	// Damaged requirement named by current anchor still reports errors (kyzytphq)
	_, outCur, _ := runCLI(t, dir, "", "new", "--text", "Current damaged req", "-m", "add cur", "--json")
	var rCur struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(outCur), &rCur)
	idCur := rCur.Changed[0].ID
	_, showCur, _ := runCLI(t, dir, "", "show", idCur, "--json")
	var sCur struct{ Requirement struct{ Version string } }
	_ = json.Unmarshal([]byte(showCur), &sCur)
	reqTomlPath := filepath.Join(dir, "requirements", idCur, "requirement.toml")
	origToml, _ := os.ReadFile(reqTomlPath)
	_ = os.WriteFile(reqTomlPath, append(origToml, []byte("\nextra_bad_key = 1\n")...), 0644)
	_, _ = gitx.Run(dir, nil, "add", "-A", "--", "requirements")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "corrupt req in HEAD")
	code, out, _ = runCLI(t, dir, "", "outdated", idCur+":"+sCur.Requirement.Version, "--json")
	if !strings.Contains(out, `"errors"`) {
		t.Errorf("outdated must report errors on damaged requirement even when anchor is current: %s", out)
	}

	// diff includes partner changes as cause of affected without listing partner's own differences (trjgqnpg)
	partner := initTestRepo(t)
	_, pOut, _ := runCLI(t, partner, "", "new", "--text", "Partner req v1", "-m", "add p", "--json")
	var pr struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(pOut), &pr)
	pid := pr.Changed[0].ID

	mainRepo := initTestRepo(t)
	runCLI(t, mainRepo, "", "remote", "add", "p", partner, "-m", "add partner")
	_, mOut, _ := runCLI(t, mainRepo, "", "new", "--text", "Local refines partner", "-m", "add local", "--json")
	var mr struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(mOut), &mr)
	lid := mr.Changed[0].ID
	runCLI(t, mainRepo, "", "link", lid, "refines", pid, "-m", "link to partner")
	baseCommit, _ := gitx.HeadCommit(mainRepo)

	// Update partner requirement and bump partner in mainRepo
	runCLI(t, partner, "", "modify", pid, "--text", "Partner req v2", "-m", "edit p")
	runCLI(t, mainRepo, "", "remote", "update", "p", "-m", "update p")

	code, diffOut, errOut := runCLI(t, mainRepo, "", "diff", "--since-commit", baseCommit, "--json")
	if code != 0 {
		t.Fatalf("diff failed: %d %s %s", code, diffOut, errOut)
	}
	validateJSONSchema(t, "diff", []byte(diffOut))
	if !strings.Contains(diffOut, lid) || strings.Contains(diffOut, `"added":[`+`"`+pid) {
		t.Errorf("expected local req %s in affected and partner %s not listed as own diff: %s", lid, pid, diffOut)
	}
}

// Checks:
// - shrzvnwpxjyrtpth:7d73443c44c7744c7433bf9548cbcf008744b49598a0d918491ea701170d5957
// - vgxyrgsyhpqkjnqs:4b7e38fc2fb1ef6d94b2993813317ec8ad382ea83b74705996f283b35df68ca3
// - wvtvvyvmszkzjsph:3ff7896f86829f12d731e7c34f1fa84ac06c41976be98c2b01060b6bbd96376a
func TestCommandsPlumbingCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// shall plumbing --help lists the plumbing commands (shrzvnwp, wvtvvyvm)
	code, out, errOut := runCLI(t, dir, "", "plumbing", "--help")
	if code != 0 {
		t.Fatalf("plumbing --help failed: %d %s %s", code, out, errOut)
	}
	for _, sub := range []string{"apply", "branch", "fetch", "merge", "push"} {
		if !strings.Contains(out, sub) {
			t.Errorf("plumbing --help missing %q:\n%s", sub, out)
		}
	}

	// plumbing apply: each op sees effects of preceding ops (vgxyrgsy)
	runCLI(t, dir, "", "group", "add", "batch-g", "-m", "add group")
	_, nOut, _ := runCLI(t, dir, "", "new", "--text", "Existing", "-m", "add", "--json")
	var nr struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(nOut), &nr)
	id := nr.Changed[0].ID

	batch := "modify " + id + " --group batch-g --status active\nmodify " + id + " --status retired --text \"Updated in batch\"\n"
	code, applyOut, errOut := runCLI(t, dir, batch, "plumbing", "apply", "-m", "batch ops", "--json")
	if code != 0 {
		t.Fatalf("plumbing apply failed: %d %s %s", code, applyOut, errOut)
	}
	validateJSONSchema(t, "plumbing-apply", []byte(applyOut))
	_, showOut, _ := runCLI(t, dir, "", "show", id, "--json")
	if !strings.Contains(showOut, "Updated in batch") || !strings.Contains(showOut, "batch-g") {
		t.Errorf("plumbing apply did not chain preceding group add into modify: %s", showOut)
	}
}

// Checks:
// - grkmnnqnjwrnmmpy:5e68c61da066fca5d6eb06529fc0e55a08b00d4d4441c0bde44cf75728d3ea37
// - ktzgsqqwmgqgjrqr:ac21cc5505e91dde7d4d645f4860ed21381571f60ea7ae1ac6ee838913f1d064
// - mwvjzxgmmtygxsnk:24babd6b5804deb21f922c460ca1daefe9eb9a3c82cbd31f50005daf0da550b1
// - pypvwmnsnxjnmjsz:ef25f8700ae95ffda5a11628830c092fe0bde29e7800c87ae8e911e0fd908483
// - pzqgyxygvmzvtrvx:b9e1f6eaec977f989ed44b1aea511169310c1abeea2e756fda0522180e46dbdf
// - zmnjrsmkmqhvsjnj:a2b66176a514baf83d474ac016f05602e713e6ed9d6c79e8322b6d5a131965fc
func TestCommandsPrimeCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	code, out, errOut := runCLI(t, dir, "", "prime")
	if code != 0 {
		t.Fatalf("shall prime failed: %d %s %s", code, out, errOut)
	}
	requiredSnippets := []string{
		"SHALL_AGENT",
		"--json",
		"draft", "active", "rejected", "retired",
		"refines", "depends-on", "replaces",
		"snapshot", "affected", "attachment", "conflict",
		"sync", "list", "show", "new", "modify",
		"prime",
	}
	for _, s := range requiredSnippets {
		if !strings.Contains(strings.ToLower(out), strings.ToLower(s)) {
			t.Errorf("shall prime output missing expected term %q", s)
		}
	}
}

// Checks:
// - mwjnrvmkrskwvrpw:506bbd7f504a2e5afbfcc552016ab52c87bbe153bdace9f414753f0882c82a77
// - njystvhrvnnnxnvp:a53ef7a4071a2fc47652b00fde4b07cc3973f2ba4ab43cf7716db782e0518dd9
func TestCommandsReadCoverage(t *testing.T) {
	t.Parallel()
	// njystvhr: snapshot referencing a partner commit not present in local cache reports remote-missing and succeeds
	partner := initTestRepo(t)
	runCLI(t, partner, "", "new", "--text", "P1", "-m", "p1")

	mainRepo := initTestRepo(t)
	runCLI(t, mainRepo, "", "remote", "add", "p", partner, "-m", "add partner")
	runCLI(t, mainRepo, "", "snapshot", "new", "--name", "s1", "-m", "snap")

	// Delete partner cache so the partner commit recorded in snapshot s1 is missing
	_ = os.RemoveAll(filepath.Join(mainRepo, ".git", "shall", "partners"))

	code, out, errOut := runCLI(t, mainRepo, "", "list", "--snapshot", "s1", "--json")
	if code != 0 {
		t.Fatalf("list --snapshot with missing partner commit must still succeed, got %d: %s %s", code, out, errOut)
	}
	if !strings.Contains(out, `"remote-missing"`) {
		t.Errorf("expected remote-missing notice when partner commit is missing, got: %s", out)
	}

	// mwjnrvmk: binary detection logic via isBinaryData / show --attachment (non-TTY succeeds; verify binary data round-trips)
	_, nOut, _ := runCLI(t, mainRepo, "", "new", "--text", "Bin req", "-m", "add", "--json")
	var nr struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(nOut), &nr)
	id := nr.Changed[0].ID
	binData := []byte{0x00, 0x01, 0xff, 0xfe}
	binFile := filepath.Join(t.TempDir(), "data.bin")
	_ = os.WriteFile(binFile, binData, 0644)
	runCLI(t, mainRepo, "", "attach", id, binFile, "--name", "bin", "--type", "application/octet-stream", "--description", "binary", "-m", "attach bin")
	if !core.IsBinaryData(binData) {
		t.Errorf("core.IsBinaryData must detect NUL / invalid UTF-8 as binary")
	}
	if core.IsBinaryData([]byte("hello\tworld\r\n")) {
		t.Errorf("valid UTF-8 with LF, CR, tab must not be classified as binary")
	}
	// Non-terminal stdout writes raw binary bytes cleanly
	code, attOut, _ := runCLI(t, mainRepo, "", "show", id, "--attachment", "bin")
	if code != 0 || attOut != string(binData) {
		t.Errorf("show --attachment to non-TTY failed: code=%d len=%d", code, len(attOut))
	}
}

// Checks:
// - hsvkzszzktyjyqqm:19285eac8f7100bed83effba6cbbe226d552b379bfb630f6123e31f844a82dec
// - jxprjzwwwxqtmgnn:f07cf52ad75f8609a301d5cb1e51795c6c0acdcc76c308a093a4e6fa914e369a
// - kskwvwrstxnztsqs:51b199c6ec58762515be8836011bfb90feb338c5102601f5dc5e4cd8664f5ac0
// - nrtqpwhvvjqvzjhm:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a
// - pnsmywqxzqqsgsmq:7d33fbde8a74cf1a4e6bef865a26cf5df7c34359cbf358ac8876fe6ac4067796
// - qtgkmxkhhmgtxtrg:88d2a051dda1a70ce0e362ba9fcac373883a8f3c2d0015953afc60def13be4a1
// - rxskrhymsntnttzj:e30b160ea60f373b3697a90331fd4ca07b17ef84f09080f6ba6ae1db9a1b0bca
// - typxyzqrqttvmjmp:f59fba60f2b8ed87920d3a41b9dbd5ff5aa6d1f3240c23666733bd416fb46617
// - vhsmjjntrxnjkkvs:7573118e4007d525a273e1e9033c1366e81e54101dea8c9032d72059c5308387
func TestCommandsWriteCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// group/label/field add output same data as list + commit (rxskrhyms)
	code, grpOut, _ := runCLI(t, dir, "", "group", "add", "g1", "-m", "add g1", "--json")
	if code != 0 || !strings.Contains(grpOut, `"commit"`) || !strings.Contains(grpOut, `"groups"`) {
		t.Fatalf("group add output invalid: %d %s", code, grpOut)
	}
	code, lblOut, _ := runCLI(t, dir, "", "label", "add", "l1", "-m", "add l1", "--json")
	if code != 0 || !strings.Contains(lblOut, `"commit"`) || !strings.Contains(lblOut, `"labels"`) {
		t.Fatalf("label add output invalid: %d %s", code, lblOut)
	}
	code, fldOut, _ := runCLI(t, dir, "", "field", "add", "x-owner", "--type", "string", "--default", "none", "-m", "add field", "--json")
	if code != 0 || !strings.Contains(fldOut, `"commit"`) || !strings.Contains(fldOut, `"fields"`) {
		t.Fatalf("field add output invalid: %d %s", code, fldOut)
	}

	// One write command -> one commit whose message starts with -m (kskwvwrs)
	_, n1, _ := runCLI(t, dir, "", "new", "--text", "Target", "-m", "custom reason 1", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(n1), &r1)
	id1 := r1.Changed[0].ID
	msg, _ := gitx.Run(dir, nil, "log", "-1", "--format=%s")
	if !strings.HasPrefix(strings.TrimSpace(msg), "custom reason 1") {
		t.Errorf("commit message must start with -m value, got %q", msg)
	}

	_, n2, _ := runCLI(t, dir, "", "new", "--text", "Refiner", "-m", "add 2", "--json")
	var r2 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(n2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dir, "", "link", id2, "refines", id1, "-m", "link")

	// No-op changes succeed without creating a commit (nrtqpwhv, qtgkmxkh)
	headBefore, _ := gitx.HeadCommit(dir)
	code, noOpOut, _ := runCLI(t, dir, "", "modify", id1, "--text", "Target", "--x-owner", "none", "-m", "noop", "--json")
	if code != 0 || !strings.Contains(noOpOut, `"commit":null`) {
		t.Errorf("no-op modify must succeed with commit:null, got %d %s", code, noOpOut)
	}
	code, noOpLink, _ := runCLI(t, dir, "", "link", id2, "refines", id1, "-m", "noop link", "--json")
	if code != 0 || !strings.Contains(noOpLink, `"commit":null`) {
		t.Errorf("duplicate link must be a no-op with commit:null, got %d %s", code, noOpLink)
	}
	headAfter, _ := gitx.HeadCommit(dir)
	if headAfter != headBefore {
		t.Errorf("no-op commands must not create commits")
	}

	// Removing non-existent link or attachment fails (hsvkzszz)
	if code, _, _ := runCLI(t, dir, "", "unlink", id1, "refines", id2, "-m", "missing"); code != 2 {
		t.Errorf("unlinking non-existent link must fail with exit 2, got %d", code)
	}
	if code, _, _ := runCLI(t, dir, "", "detach", id1, "no-such-att", "-m", "missing"); code != 2 {
		t.Errorf("detaching non-existent attachment must fail with exit 2, got %d", code)
	}

	// Attaching from stdin requires --name and --type (pnsmywqx)
	if code, _, _ := runCLI(t, dir, "hello", "attach", id1, "-", "--description", "from stdin", "-m", "bad"); code != 2 {
		t.Errorf("attach from stdin without --name/--type must fail with exit 2, got %d", code)
	}
	if code, out, errOut := runCLI(t, dir, "hello", "attach", id1, "-", "--name", "note", "--type", "text/plain", "--description", "from stdin", "-m", "ok", "--json"); code != 0 {
		t.Errorf("attach from stdin with --name and --type failed: %d %s %s", code, out, errOut)
	}

	// Affected notice names id2 (not id1 whose content changed) (typxyzqr, vhsmjjnt)
	code, modOut, _ := runCLI(t, dir, "", "modify", id1, "--text", "Target v2", "-m", "update target", "--json")
	if code != 0 {
		t.Fatalf("modify failed: %d %s", code, modOut)
	}
	if !strings.Contains(modOut, `"code":"affected"`) || !strings.Contains(modOut, id2) {
		t.Errorf("expected affected notice naming %s, got: %s", id2, modOut)
	}

	// Taking two snapshots of unchanged state is allowed (jxprjzww)
	if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s-a", "-m", "snap a", "--json"); code != 0 {
		t.Fatalf("snap a failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s-b", "-m", "snap b", "--json"); code != 0 {
		t.Fatalf("snap b on unchanged state must succeed: %d %s %s", code, out, errOut)
	}
}
