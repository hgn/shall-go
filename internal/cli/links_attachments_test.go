package cli

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - jjwnxyxphsyrgvkr:9f06ea766897dacad680445ff05ad31d7207dcb9ec64d8995d27632824926928
// - rhpkgqqjkphksmjj:fc163ae5f0d96a6f7a3e9dc4cd3aa9dd6d45260c11f09ea4cfccfc269dec1fb5
// - jhqnzpvvmtzvtjgh:0ac2dfe51623c136625e52d13d751daa2af7379acfd85f63a37ad7770dac380a
// - srktqxxjtqprqzmg:eb63b3edd959f8a6a4e150236299fce3366ed6992bdcea6fce4a55b69545cdf1
// - hntqntszspykgnpv:f50e185f3b2b13d3522bb1b4ac0dda76e7a29da1b4d83a513160fb105f0fa2a3
// - grypkswppzyzwhzg:c9fab3c5b8bab2e63d4e6d3402107a3bfe98680df159514b4c2867e468483e3f
// - nhgmjzkwzzvgtxhs:ec1ebac6aa9d0beb02db6d4fa461e85ada3776dfbb6006ebbc3bffbe377bbd39
// - tkjkqmkhqphvhwms:3b8bba50447b205195235192d37cea247890c7b3ec2d32d93c353728a873892d
// - qmxqxwjgswnzyvrz:e22c7f9c9de8e579f377e0d64ae2094f7d9da5558d5cc167c9d2764ad09b34c9
// - jjnrxkjxggnwwxyj:b236c0aba210159c6f69a49549d1244d7b3e93eac27d4b3739de1de3d1dc6586
// - twttnmyxyjyjymxy:f80900892207760dfaa96b07dfef9f14e2184d860979303a662d8d90a01d247a
func TestLinksCyclesAndAffected(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "label", "add", "hlr")
	runCLI(t, dir, "", "label", "add", "llr")

	createReq := func(text, label string) (string, string) {
		code, out, errOut := runCLI(t, dir, "", "new", "--text", text, "--labels", label, "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var resp struct {
			Changed []struct {
				ID string `json:"id"`
				To string `json:"to"`
			} `json:"changed"`
		}
		_ = json.Unmarshal([]byte(out), &resp)
		return resp.Changed[0].ID, resp.Changed[0].To
	}

	idA, verA := createReq("Goal A", "hlr")
	idB, _ := createReq("Rule B", "llr")

	// Target anchor must be refused (jhqnzpvvmtzvtjgh:0ac2dfe51623c136625e52d13d751daa2af7379acfd85f63a37ad7770dac380a)
	code, out, _ := runCLI(t, dir, "", "link", idB, "refines", idA+":"+verA[:6], "-m", "bad", "--json")
	if code != 2 {
		t.Fatalf("expected failure when target is anchor, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Link B refines A
	code, out, errOut := runCLI(t, dir, "", "link", idB, "refines", idA, "-m", "B refines A", "--json")
	if code != 0 {
		t.Fatalf("link failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "link", []byte(out))

	// Cycle A depends-on B must fail and leave repo valid (srktqxxjtqprqzmg:eb63b3edd959f8a6a4e150236299fce3366ed6992bdcea6fce4a55b69545cdf1, hntqntszspykgnpv:f50e185f3b2b13d3522bb1b4ac0dda76e7a29da1b4d83a513160fb105f0fa2a3)
	code, out, _ = runCLI(t, dir, "", "link", idA, "depends-on", idB, "-m", "cycle", "--json")
	if code != 2 || !strings.Contains(out, `"link-cycle"`) {
		t.Fatalf("expected link-cycle failure, got %d %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))

	// CEL query on links/backlinks (twttnmyxyjyjymxy:f80900892207760dfaa96b07dfef9f14e2184d860979303a662d8d90a01d247a)
	code, out, _ = runCLI(t, dir, "", "list", "--filter", `"llr" in req.labels && req.links.exists(l, l.type == "refines")`, "--json")
	if code != 0 || !strings.Contains(out, idB) {
		t.Fatalf("CEL links query failed: %d %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "list", "--filter", `"hlr" in req.labels && req.backlinks.exists(l, l.type == "refines")`, "--json")
	if code != 0 || !strings.Contains(out, idA) {
		t.Fatalf("CEL backlinks query failed: %d %s", code, out)
	}

	// Modifying A reports B as affected (grypkswppzyzwhzg:c9fab3c5b8bab2e63d4e6d3402107a3bfe98680df159514b4c2867e468483e3f)
	code, out, _ = runCLI(t, dir, "", "modify", idA, "--text", "Goal A revised", "-m", "revise A", "--json")
	if code != 0 || !strings.Contains(out, `"affected"`) || !strings.Contains(out, idB) {
		t.Fatalf("expected affected notice for B, got %d %s", code, out)
	}
	validateJSONSchema(t, "modify", []byte(out))

	// Retiring A reports affected + inactive-target (nhgmjzkwzzvgtxhs:ec1ebac6aa9d0beb02db6d4fa461e85ada3776dfbb6006ebbc3bffbe377bbd39, tkjkqmkhqphvhwms:3b8bba50447b205195235192d37cea247890c7b3ec2d32d93c353728a873892d, vhsmjjntrxnjkkvs:7573118e4007d525a273e1e9033c1366e81e54101dea8c9032d72059c5308387)
	code, out, _ = runCLI(t, dir, "", "modify", idA, "--status", "retired", "-m", "retire A", "--json")
	if code != 0 || !strings.Contains(out, `"inactive-target"`) {
		t.Fatalf("expected inactive-target notice, got %d %s", code, out)
	}
	validateJSONSchema(t, "modify", []byte(out))

	// Unlink B -> A
	code, out, _ = runCLI(t, dir, "", "unlink", idB, "refines", idA, "-m", "remove link", "--json")
	if code != 0 {
		t.Fatalf("unlink failed: %d %s", code, out)
	}
	validateJSONSchema(t, "unlink", []byte(out))

	// Unlinking again fails (hsvkzszzktyjyqqm:19285eac8f7100bed83effba6cbbe226d552b379bfb630f6123e31f844a82dec)
	code, out, _ = runCLI(t, dir, "", "unlink", idB, "refines", idA, "-m", "again", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 unlinking non-existent link, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Check passes cleanly
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history failed: %d %s", code, out)
	}
}

// Checks:
// - qmnrxykqtnvtnrkp:bae86cfc30f8c6b1fa12ed5bc6c59e07d3fe301444e7e1d1269258d224f33e25
// - mpxtvmjggjnmtmmm:76d7be44c9032edaed00590111169b705bad2e83a419e4c59ea8167114289393
// - snktprrzprysqxsr:ec2c2dfdd78ec482ac5d8328c35577a6789902496533bf92f6ce00dd07b30e50
// - ptphhmxnmpxjypzs:e1363e4edfc513e1b569091eed6fc05599bd6f1cdf14bc1d27d1a11cc598ba81
// - gppyzznxjxjpvgyy:85b36c6c38fc9fad994d5320473723fbf9da323ac1c84e43315ace2d442ceb4c
// - zrgtxjpnkwqjhtmp:27fe6dc1e9d06f58c803d7243dbf1764f706458c0143b0304d84130da8720e86
// - stpzqjwjrvsqjhhn:45f2c71841a5e68e66f657f9a884697acbac71f30e6ab598d66a9bbc6f60ae75
// - vtyytzrtwhxhsgym:8f8f03b5a13b6d355119ea59cdc914e339e7aa8fe85cac1633770ab1f32ed912
// - xvhnvvtpzvggpshs:6b1c08de121c0dfd3b88e08008f727ca191f933302c2c35d2631448c1088fd58
func TestAttachDetachAndShowAttachment(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	code, out, _ := runCLI(t, dir, "", "new", "--text", "UI layout", "-m", "add", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s", code, out)
	}
	var resp struct {
		Changed []struct {
			ID string `json:"id"`
			To string `json:"to"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &resp)
	id := resp.Changed[0].ID
	v1 := resp.Changed[0].To

	// Create a sample file outside requirements/
	samplePath := filepath.Join(t.TempDir(), "Main View (v2).txt")
	sampleData := []byte("hello attachment\n")
	if err := os.WriteFile(samplePath, sampleData, 0644); err != nil {
		t.Fatal(err)
	}

	// Attach as illustration -> version must not change
	code, out, errOut := runCLI(t, dir, "", "attach", id, samplePath, "--description", "Example layout", "-m", "add illustration", "--json")
	if code != 0 {
		t.Fatalf("attach illustration failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "attach", []byte(out))
	if !strings.Contains(out, `"to":"`+v1+`"`) {
		t.Errorf("illustration should not change version: %s", out)
	}

	// Attaching same name as --content must fail (snktprrzprysqxsr:ec2c2dfdd78ec482ac5d8328c35577a6789902496533bf92f6ce00dd07b30e50)
	code, out, _ = runCLI(t, dir, "", "attach", id, samplePath, "--content", "--description", "Binding", "-m", "conflict", "--json")
	if code != 2 {
		t.Fatalf("expected failure attaching same name in other place, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Show reports view-attachments notice
	code, out, _ = runCLI(t, dir, "", "show", id, "--json")
	if code != 0 || !strings.Contains(out, `"view-attachments"`) {
		t.Fatalf("expected view-attachments notice: %d %s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))

	// Show --attachment returns raw bytes in text mode, base64 in JSON mode
	code, out, _ = runCLI(t, dir, "", "show", id, "--attachment", "main-view-v2")
	if code != 0 || out != string(sampleData) {
		t.Fatalf("show --attachment raw mismatch: code=%d out=%q", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "show", id, "--attachment", "main-view-v2", "--json")
	if code != 0 || !strings.Contains(out, base64.StdEncoding.EncodeToString(sampleData)) {
		t.Fatalf("show --attachment --json mismatch: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))

	// Attach from stdin as binding (--content) -> changes version
	code, out, errOut = runCLI(t, dir, `{"ok":true}`, "attach", id, "-", "--content", "--name", "spec", "--type", "application/json", "--description", "Schema", "-m", "add binding", "--json")
	if code != 0 {
		t.Fatalf("attach binding from stdin failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "attach", []byte(out))
	if strings.Contains(out, `"to":"`+v1+`"`) {
		t.Errorf("binding attachment must change version: %s", out)
	}

	// Detach illustration -> empties illustrations and records attachment = [] in log.toml (vtyytzrtwhxhsgym:8f8f03b5a13b6d355119ea59cdc914e339e7aa8fe85cac1633770ab1f32ed912)
	code, out, _ = runCLI(t, dir, "", "detach", id, "main-view-v2", "-m", "remove illustration", "--json")
	if code != 0 {
		t.Fatalf("detach illustration failed: %d %s", code, out)
	}
	validateJSONSchema(t, "detach", []byte(out))

	// Detach binding attachment -> changes version back to v1!
	code, out, _ = runCLI(t, dir, "", "detach", id, "spec", "-m", "remove binding", "--json")
	if code != 0 || !strings.Contains(out, `"to":"`+v1+`"`) {
		t.Fatalf("detaching binding should restore v1: %d %s", code, out)
	}
	validateJSONSchema(t, "detach", []byte(out))

	// Full check + history must be clean (file stays in attachments/, referenced by versions/log)
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history failed: %d %s", code, out)
	}
}
