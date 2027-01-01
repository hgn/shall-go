package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - zgjjqqnxypkxtgzn:47c2af61a88c845c1f939217b5e4b3f9ad15e78e94f88335dc66f584c96ec0ea
// - tzqmkknhjkzhrkhv:b9b857b952596fed22b66a8dd56528363741b529d77287fb29cdebd276635f13
// - qjsjjnwnnxxqnnpp:e4de8fe3ae7408f6fb9940299dc8153e581f1debe68e711e46935ba87395ce10
// - ntmjpprzwsgtwhhp:63a319fa2dc2b0864999e634822f91178ba157464ca615c0c55f58cb19b819be
// - trvxjpmywzkytzkq:0e331e7f2f70b7dc9d7b2a62c23805a22a6d3fc12d9985762bea98d777da5988
// - mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1
// - rgvqsnyjjmptkvxh:bc54a1687d1bf4abfc9f4b61e6dc62b387c5b5ec1fdbb036a94eea647c7982c3
// - hvwthhpvwyhwrqkh:9f6c420cb0ddccf842627335c5fd7ba12ba5794effe739a89d2db6d9d12bb11f
// - mjvytzrrqtvxsqhp:ffc791d9426cdbf9ddf55f7b039e22a7757eaa5cd311b531ef5508126b4d64e4
// - kpqtwnhhqxsvyzkg:bfe63d9a8df6285d6a6b956de69acdd029f0e13ade2ed6f207bf913fdade5f25
// - npysxtjmqphzszzr:f1907620dbc39e71cccd58c23c44a0b2bb166bb0727f56492462f51b61b59068
// - tyjxqvtxzhxyvpns:f14116e1571574e6b82c419d5dbffacce2aff50d871ef49b55a620d547a67e18
// - ktyzmrjywphsgjtv:aeced08ea90ad76e141e6512677c672085e137fe380e2b5dd4152542ac993762
func TestSnapshotDiffAndOutdated(t *testing.T) {
	t.Parallel()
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
		mustUnmarshal(t, []byte(out), &r)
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

	// Duplicate snapshot name must fail (tzqmkknhjkzhrkhv:b9b857b952596fed22b66a8dd56528363741b529d77287fb29cdebd276635f13)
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
	mustUnmarshal(t, []byte(out), &modResp)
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
	stdinAnchors := idA + ":" + verA1 + "\n" + idB + ":" + verB1 + "\ngggggggggggggggg:0000\n"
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
// - xyjwpwgmshkvmgrt:9848d94df91f26a08dc46cc12a43af09dd039e76edc67096a011a5eec1d819dd
// - hsypzxpmqjzgqjkv:82f52ad3c2d1d2b2eabe3009d78c3d32e45b1f7000967d402d98803b316ca5e2
// - kvkkwvkwzsnqhvkp:74f16f269eec40db0a1913c83d41a8d8544fc8696e779a858791d9615ea667f8
// - vttzzxqpkgvypyqh:4bd3b627e7e733c3ddc25539652c358d4b4b4f5258b4e04226497fe22d476393
// - vtmpqggnnzszpwnm:5b1e077e518c16c36887fcd896d8aa261a97e6948c619e5272fdb87fbd7ce469
// - nywgyzwhmzrpszrs:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda
// - mpjhwypntjkwxpxw:13e34a0c7d79bd9bdac8827c6fac674b8ed30dec07bc9b467850271282aa6f30
func TestPrime(t *testing.T) {
	t.Parallel()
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
	mustWriteFile(t, filepath.Join(dir, ".gitattributes"), []byte("*.toml text\n"), 0644)
	code, out, _ = runCLI(t, dir, "", "prime")
	if code != 0 || !strings.Contains(out, "invalid") {
		t.Fatalf("prime inside invalid repo should succeed and warn: code=%d out=%s", code, out)
	}
}

// Checks:
// - njngkhstvqqvjgzt:474ceb5ab8aab1199c07d706262668409645c6147d40916d1be180e3fbeac713
// - hpzxrhtrngjhkqvs:68132e4f80ecb1156b50d90b653bd1b3797e46becc31058885621ee5c842a060
func TestPrimeAssumptions(t *testing.T) {
	t.Parallel()
	declared := initTestRepo(t)
	removed := initTestRepo(t)
	if code, out, errOut := runCLI(t, removed, "", "label", "remove", "assumption", "-m", "not used"); code != 0 {
		t.Fatalf("label remove failed: %d %s %s", code, out, errOut)
	}
	unreadable := initTestRepo(t)
	mustWriteFile(t, filepath.Join(unreadable, "shall.toml"), []byte("labels = [\"assumption\"\n"), 0644)

	for _, tc := range []struct {
		name string
		dir  string
		want bool
	}{
		{"label declared", declared, true},
		{"label removed", removed, false},
		{"configuration unreadable", unreadable, false},
		{"outside a repository", t.TempDir(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, out, errOut := runCLI(t, tc.dir, "", "prime")
			if code != 0 {
				t.Fatalf("prime failed: %d %s %s", code, out, errOut)
			}
			if !tc.want {
				if strings.Contains(strings.ToLower(out), "assumption") {
					t.Errorf("prime mentions assumptions:\n%s", out)
				}
				return
			}
			want := primeStaticText + primeAssumptionsText + "\nTHIS REPOSITORY\n"
			if !strings.HasPrefix(out, want) {
				t.Errorf("section is not between the static text and THIS REPOSITORY:\n%s", out)
			}
		})
	}

	if strings.Contains(strings.ToLower(primeStaticText), "assum") {
		t.Error("the static text must not mention assumptions")
	}
}
