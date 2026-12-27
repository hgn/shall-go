package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - f022775d-e63d-4a0f-85d7-5354ec62d2b3:47c2af61a88c845c1f939217b5e4b3f9ad15e78e94f88335dc66f584c96ec0ea
// - af743351-23f1-4831-ab2c-f539c5a0e215:b9b857b952596fed22b66a8dd56528363741b529d77287fb29cdebd276635f13
// - 729225c5-5dd7-4556-86db-2783c8118d4f:e4de8fe3ae7408f6fb9940299dc8153e581f1debe68e711e46935ba87395ce10
// - 5a42668f-c90a-4c11-a667-b0bb7bc75f04:63a319fa2dc2b0864999e634822f91178ba157464ca615c0c55f58cb19b819be
// - a8bd264e-cf3e-4af3-872f-7ad7bbc9e328:0e331e7f2f70b7dc9d7b2a62c23805a22a6d3fc12d9985762bea98d777da5988
// - 4e9b992a-965a-42f9-b150-2684b3149733:51ae2a2a44770d8fdee106fb8fe476da829bd8b4bae8b88cf2a49db625e064f1
// - 80b795e2-246a-43bd-a1b1-fa0620529747:bc54a1687d1bf4abfc9f4b61e6dc62b387c5b5ec1fdbb036a94eea647c7982c3
// - 1bca116b-ce1c-4873-81f4-c1ba06e52fd4:9f6c420cb0ddccf842627335c5fd7ba12ba5794effe739a89d2db6d9d12bb11f
// - 42beaf88-7abd-4971-8663-d055c0e07e3a:99b2196dd40f8df682277672f46db2d431c1eafa88b7898bfea56e919719962c
// - 367ac511-7d9b-4ef3-b0ff-88c7f117b086:bfe63d9a8df6285d6a6b956de69acdd029f0e13ade2ed6f207bf913fdade5f25
// - 56e9da24-761f-49ff-9849-291416e6ee46:f1907620dbc39e71cccd58c23c44a0b2bb166bb0727f56492462f51b61b59068
// - ae2d7bad-f1de-4b65-a9f4-46a29cd5e487:f14116e1571574e6b82c419d5dbffacce2aff50d871ef49b55a620d547a67e18
// - 3aef482e-c619-402a-9b36-2bdc5b0af05d:aeced08ea90ad76e141e6512677c672085e137fe380e2b5dd4152542ac993762
func TestSnapshotDiffAndOutdated(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "label", "add", "hlr")
	runCLI(t, dir, "", "label", "add", "llr")

	newReq := func(text, label string) (string, string) {
		_, out, _ := runCLI(t, dir, "", "new", "--text", text, "--labels", label, "-m", "add", "--json")
		var r struct {
			Changed []struct {
				ID string `json:"id"`
				To string `json:"to"`
			} `json:"changed"`
		}
		_ = json.Unmarshal([]byte(out), &r)
		return r.Changed[0].ID, r.Changed[0].To
	}

	idA, verA1 := newReq("Goal A v1", "hlr")
	idB, verB1 := newReq("Rule B v1", "llr")
	runCLI(t, dir, "", "link", idB, "refines", idA, "-m", "link")

	// Take snapshot r1
	code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "r1", "--description", "First release", "--json")
	if code != 0 {
		t.Fatalf("snapshot new failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "snapshot-new", []byte(out))

	// Duplicate snapshot name must fail (af743351)
	code, out, _ = runCLI(t, dir, "", "snapshot", "new", "--name", "r1", "--json")
	if code != 2 {
		t.Fatalf("expected failure on duplicate snapshot name, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// List snapshots
	code, out, _ = runCLI(t, dir, "", "snapshot", "--json")
	if code != 0 || !strings.Contains(out, `"r1"`) {
		t.Fatalf("snapshot list failed: %d %s", code, out)
	}
	validateJSONSchema(t, "snapshot", []byte(out))

	// Modify A and add C
	code, out, _ = runCLI(t, dir, "", "modify", idA, "--text", "Goal A v2", "-m", "update A", "--json")
	if code != 0 {
		t.Fatalf("modify A failed: %d %s", code, out)
	}
	var modResp struct {
		Changed []struct {
			To string `json:"to"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &modResp)
	verA2 := modResp.Changed[0].To
	idC, _ := newReq("Rule C v1", "llr")

	// Show A at snapshot r1 -> returns v1
	code, out, _ = runCLI(t, dir, "", "show", idA, "--snapshot", "r1", "--json")
	if code != 0 || !strings.Contains(out, verA1) {
		t.Fatalf("show --snapshot r1 mismatch: %d %s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))

	// List --snapshot r1 -> does not contain C
	code, out, _ = runCLI(t, dir, "", "list", "--snapshot", "r1", "--json")
	if code != 0 || strings.Contains(out, idC) {
		t.Fatalf("list --snapshot r1 should not include C: %d %s", code, out)
	}
	validateJSONSchema(t, "list", []byte(out))

	// Diff --since-snapshot r1 against current state: C is new, A is changed, B is affected
	code, out, errOut = runCLI(t, dir, "", "diff", "--since-snapshot", "r1", "--json")
	if code != 0 {
		t.Fatalf("diff --since-snapshot r1 failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	if !strings.Contains(out, idC) || !strings.Contains(out, idA) || !strings.Contains(out, idB) {
		t.Errorf("diff r1 missing expected ids: %s", out)
	}

	// Diff two anchors
	code, out, _ = runCLI(t, dir, "", "diff", idA+":"+verA1[:6], idA+":"+verA2[:6], "--json")
	if code != 0 {
		t.Fatalf("diff anchors failed: %d %s", code, out)
	}
	validateJSONSchema(t, "diff", []byte(out))

	// Outdated: A:v1 is changed, B:v1 is current, fake:0000 is unknown -> exit 1
	stdinAnchors := idA + ":" + verA1 + "\n" + idB + ":" + verB1 + "\n00000000-0000-4000-8000-000000000000:0000\n"
	code, out, _ = runCLI(t, dir, stdinAnchors, "outdated", "-", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 from outdated, got %d: %s", code, out)
	}
	validateJSONSchema(t, "outdated", []byte(out))
	if !strings.Contains(out, `"update A"`) || !strings.Contains(out, `"unknown"`) || !strings.Contains(out, `"current":1`) {
		t.Errorf("unexpected outdated output: %s", out)
	}

	// Outdated --snapshot r1: both A:v1 and B:v1 are current -> exit 0
	code, out, _ = runCLI(t, dir, "", "outdated", idA+":"+verA1, idB+":"+verB1, "--snapshot", "r1", "--json")
	if code != 0 {
		t.Fatalf("expected exit 0 from outdated --snapshot r1, got %d: %s", code, out)
	}
	validateJSONSchema(t, "outdated", []byte(out))
}

// Checks:
// - de2c6c04-913b-4408-9a5c-ba247ed585d3:9848d94df91f26a08dc46cc12a43af09dd039e76edc67096a011a5eec1d819dd
// - 19e6fd64-72f0-4723-bb1b-c41faa50d583:82f52ad3c2d1d2b2eabe3009d78c3d32e45b1f7000967d402d98803b316ca5e2
// - 3b33cb3c-f957-41b3-86b7-3aa81e551f3f:74f16f269eec40db0a1913c83d41a8d8544fc8696e779a858791d9615ea667f8
// - baaffd76-30be-46e7-81d7-1aeed95451b3:4bd3b627e7e733c3ddc25539652c358d4b4b4f5258b4e04226497fe22d476393
// - ba467005-5f9f-46c5-8428-64a1de19da89:5b1e077e518c16c36887fcd896d8aa261a97e6948c619e5272fdb87fbd7ce469
// - 5ec0efc1-4f86-49f8-a986-107fafd641f1:2bbe55e31453d96c6a14208a974021ac3ed3a0c146136af1659ea629741b7cef
// - 4621ce65-a23c-4d6d-8c3a-1e1941afd3a1:13e34a0c7d79bd9bdac8827c6fac674b8ed30dec07bc9b467850271282aa6f30
func TestPrime(t *testing.T) {
	if len(primeStaticText) > 5000 {
		t.Errorf("prime static text exceeds 5000 chars: %d", len(primeStaticText))
	}

	// prime --json fails
	code, _, _ := runCLI(t, t.TempDir(), "", "prime", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for prime --json, got %d", code)
	}

	// Outside repo: succeeds and says not inside a Shall repository
	code, out, _ := runCLI(t, t.TempDir(), "", "prime")
	if code != 0 || !strings.Contains(out, "Not inside a Shall repository") {
		t.Fatalf("prime outside repo unexpected: code=%d out=%s", code, out)
	}

	// Inside valid repo
	dir := initTestRepo(t)
	code, out, _ = runCLI(t, dir, "", "prime")
	if code != 0 || !strings.Contains(out, "THIS REPOSITORY") || !strings.Contains(out, "0 requirements") {
		t.Fatalf("prime inside repo unexpected: code=%d out=%s", code, out)
	}

	// Inside invalid repo: still succeeds and warns invalid
	_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.toml text\n"), 0644)
	code, out, _ = runCLI(t, dir, "", "prime")
	if code != 0 || !strings.Contains(out, "invalid") {
		t.Fatalf("prime inside invalid repo should succeed and warn: code=%d out=%s", code, out)
	}
}
