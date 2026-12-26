package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - 48902a52-25b2-440b-8085-3e362998215b:c98af49e58550204c75763d3101508dc4fdd83d6ac2338f0b6af553396d5b04b
// - 29cc6b0e-ab8e-4012-9270-00368afed743:d41a4a89f8539b617bdf120f77ed86e6e93443403bd2061784dde6d6cf468e55
// - 80b4a783-2c0c-45b1-8c46-d6406bbd5f32:ba03cf890d6e08d6312cae99c0caadb542b372bb33c006713309907c59f4f157
// - 02cbb603-93b8-41f4-8da2-34f07a5ef308:bea75c13a65555806c3e82bf84ba3d81bb167892dc6bbb52b0c4f7e085ae38b7
// - d9003a2c-a12a-4fcd-8d53-b6e43afc3204:e271d322486cc86fec0f6bf7ba57d5867d725698a1e425158d7d4cb2fbd164d8
// - f62ec82f-6f86-4c9b-a11c-74ba8d48ff46:569806d0ba7a62ddf4017787b7a272c455c7933583d1595a47816fbf28569168
// - 2c1bf788-69e1-4011-9169-60ef4c305c54:8d8473e25774bf2be974ff51cdcb151db875f0fbbd36c71b202b7724301c7727
func TestRemotePartners(t *testing.T) {
	partnerDir := initTestRepo(t)
	code, out, _ := runCLI(t, partnerDir, "", "new", "--text", "Partner req v1", "-m", "init partner", "--json")
	if code != 0 {
		t.Fatalf("partner new failed: %d %s", code, out)
	}
	var pNew struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &pNew)
	partnerReqID := pNew.Changed[0].ID

	mainDir := initTestRepo(t)
	// Add partner
	code, out, errOut := runCLI(t, mainDir, "", "remote", "add", "upstream", partnerDir, "--json")
	if code != 0 {
		t.Fatalf("remote add failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "remote", []byte(out))

	// Show partner requirement -> includes "partner": "upstream"
	code, out, _ = runCLI(t, mainDir, "", "show", partnerReqID, "--json")
	if code != 0 || !strings.Contains(out, `"partner":"upstream"`) {
		t.Fatalf("show partner req failed: %d %s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))

	// Modifying partner requirement must fail (d9003a2c)
	code, out, _ = runCLI(t, mainDir, "", "modify", partnerReqID, "--text", "hack", "-m", "try", "--json")
	if code != 2 {
		t.Fatalf("expected failure modifying partner req, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Create local req and link to partner req
	code, out, _ = runCLI(t, mainDir, "", "new", "--text", "Local req", "-m", "local", "--json")
	var lNew struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &lNew)
	localID := lNew.Changed[0].ID

	code, out, _ = runCLI(t, mainDir, "", "link", localID, "depends-on", partnerReqID, "-m", "depend on partner", "--json")
	if code != 0 {
		t.Fatalf("link to partner failed: %d %s", code, out)
	}
	validateJSONSchema(t, "link", []byte(out))

	// Removing partner while linked must fail (80b4a783)
	code, out, _ = runCLI(t, mainDir, "", "remote", "remove", "upstream", "--json")
	if code != 2 {
		t.Fatalf("expected failure removing needed partner, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Modify partner requirement, then remote update -> reports localID as affected (2c1bf788)
	runCLI(t, partnerDir, "", "modify", partnerReqID, "--text", "Partner req v2", "-m", "update partner")
	code, out, errOut = runCLI(t, mainDir, "", "remote", "update", "upstream", "--json")
	if code != 0 {
		t.Fatalf("remote update failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "remote", []byte(out))
	if !strings.Contains(out, `"affected"`) || !strings.Contains(out, localID) {
		t.Errorf("expected affected notice for %s on remote update: %s", localID, out)
	}
}

// Checks:
// - a1aaabfc-5c38-4773-a652-fed9957d1837:554d7f765ef0402a515b28213011546c5cfc05c5b281d8c59a5b28294d8db103
// - 436ad9bc-7169-4530-9943-bbc1279bd47f:9e0cacecf289b54743d0495b77db2d22c0a7f88331a932c24f2f403b8e30e76c
// - 3b114a50-d587-41b0-958b-755114b52340:34eb95f5fbed6edebea89b721760e56a35da7ceb26011ccb4aefedd85cc9c8d2
// - 5d7b0fdc-e981-4330-8da2-1573a74aff18:e151b59a8287cbbc6430e2b6c48777868e151433e95046948a68aacf1f44d926
// - d2670d5f-1c96-47b9-88d7-0bace0b6b4a8:1f3e774a4db4082fb7ac185bc573eedc2667b1a22626133d422729f89a85d089
// - c158c4e7-590a-462e-8128-0e5417330547:18426e7c64d8fbbcb8c69cfeaa1b516f3c360717c58745255a75d52e74f8afdb
// - be774662-f640-426d-86be-fc215e470aa7:b7fda48062b30c432dd2b796f4a9d8c3a14e0f9e388a180f480ca06155a296a5
// - 6bc5c6d5-06b3-4975-b894-1a01dcb46f0e:f6a5a212879dd28d25c8da17d33f176f5f8903956c097f6586e27f1bdb1b4a51
// - b92c344a-da12-4e4d-9d29-b6061c9008f0:f068c4369f71a88f72ccc56556c9a4af403a96e5b20f2d6bc814e288342c4bf5
func TestCloneSyncAndConflicts(t *testing.T) {
	// Create bare origin
	originDir := filepath.Join(t.TempDir(), "origin.git")
	if _, err := gitx.Run("", nil, "init", "--bare", "--object-format=sha1", originDir); err != nil {
		t.Fatalf("git init --bare: %v", err)
	}

	// Copy A initializes, creates one requirement, syncs to bare origin
	copyA := initTestRepo(t)
	code, out, _ := runCLI(t, copyA, "", "new", "--text", "Shared req v1", "-m", "initial", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s", code, out)
	}
	var newR struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &newR)
	sharedID := newR.Changed[0].ID

	code, out, errOut := runCLI(t, copyA, "", "sync", originDir, "--json")
	if code != 0 {
		t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	// Clone into Copy B
	copyB := filepath.Join(t.TempDir(), "copy-b")
	code, out, errOut = runCLI(t, filepath.Dir(copyB), "", "clone", originDir, "copy-b", "--json")
	if code != 0 {
		t.Fatalf("clone failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "clone", []byte(out))
	setupGitConfig(t, copyB)

	// Independent non-conflicting additions on A and B
	runCLI(t, copyA, "", "new", "--text", "Only on A", "-m", "add A")
	runCLI(t, copyB, "", "new", "--text", "Only on B", "-m", "add B")

	// Sync A, then Sync B (clean merge), then Sync A (fast-forward)
	code, out, errOut = runCLI(t, copyA, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync A failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	code, out, errOut = runCLI(t, copyB, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync B clean merge failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	code, out, errOut = runCLI(t, copyA, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync A ff failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	// Now create a conflict on sharedID
	runCLI(t, copyA, "", "modify", sharedID, "--text", "Version from A", "-m", "change on A")
	runCLI(t, copyB, "", "modify", sharedID, "--text", "Version from B", "-m", "change on B")

	// A pushes first
	code, _, errOut = runCLI(t, copyA, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync A before conflict failed: %d %s", code, errOut)
	}

	// B syncs -> exit 1 with conflict listing both sides
	code, out, _ = runCLI(t, copyB, "", "sync", "--json")
	if code != 1 || !strings.Contains(out, sharedID) {
		t.Fatalf("expected exit 1 with conflict on %s: code=%d out=%s", sharedID, code, out)
	}
	validateJSONSchema(t, "sync", []byte(out))

	// B resolves conflict using --mine + field override (c158c4e7)
	code, out, errOut = runCLI(t, copyB, "", "sync", "--mine", sharedID[:8], "--text", "Combined A and B", "-m", "combine both sides", "--json")
	if code != 0 {
		t.Fatalf("sync B resolve failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	// A syncs and receives the merge; both pass check --history!
	code, out, errOut = runCLI(t, copyA, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync A after resolve failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))

	for _, d := range []string{copyA, copyB} {
		code, out, _ = runCLI(t, d, "", "check", "--history", "--json")
		if code != 0 {
			t.Fatalf("check --history failed in %s: %d %s", d, code, out)
		}
		validateJSONSchema(t, "check", []byte(out))
	}
}

// Checks:
// - 1298c3c3-71a1-49fd-af46-299d893a7bdd:11730afb2471052a2d0833457b103c05a86ad42f02063e526a5bcb494c525560
// - 597a4807-b02a-4fa7-bcf8-cb1d15ad459b:09d76722d322c7c452ad230cc25fb7154df29fc53c38661f573842d53042a7ee
// - c4da4b9b-13ab-4f6a-a096-c5496b45c5d6:a2dcfe4ce18431e44b076663610ffc94fb0d8ae0a2eae2ebf7518372b3d43b94
// - 0398c759-e621-4be2-a419-e800653e32a7:ee5bd83fc5f558783293b7ca848083c1174426ef22017f8edc34ed1decaf3fb6
// - 7344bf22-66ed-439b-9024-272560d83a4f:f880cde105ff08f792529b222eb82630afd741bc45c0660ed1e63e3dcbed17fa
// - 9c4000c5-dc58-4277-b25e-229b5aec4747:5e803312f14523df699526a805b742fb6581b3a49d7f094217c80e7c6a917816
// - 2f4e85be-66b6-4b32-b03a-b61cb6fe1580:626711fa34e46a5e8f476a40fd8d7f5acbfd3f5a94c46389e77873f742b6da70
// - 17378f68-4163-4d34-87eb-7364e0800652:bf81de4e72077e13405fce7c1edbe1f015adbf39acc6eff0d9f0533109aae203
// - cf525454-d4e0-4d89-af23-7fa78d4414fc:a8ca98e8d724561ee5e87dcacd774f1586c3835ac07a2f80a02e239eab66de9b
// - db3d7719-16be-41cb-b300-412b053c31fc:f4997ddf2ced699bb39f1aed4599216df900a6a71d6b390b821a8c3a9f432c34
// - 8483e94c-26d9-4c78-980f-0523e1349ced:1680d00005fff305575ebf3c9ddc816615740839948ddaff30065c30a6b90ba3
// - 1c798577-a20d-42c9-8892-d221d5d5b73b:f505d9f598501c09b6e4bde76dbacecd8accc270e8106de388653be83d7ef037
func TestPlumbingCommands(t *testing.T) {
	dir := initTestRepo(t)
	code, out, _ := runCLI(t, dir, "", "plumbing", "--help")
	if code != 0 || !strings.Contains(out, "apply") || !strings.Contains(out, "branch") {
		t.Fatalf("plumbing --help failed: %d %s", code, out)
	}

	// Create one existing requirement
	code, out, _ = runCLI(t, dir, "", "new", "--text", "Base req", "-m", "base", "--json")
	var baseR struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &baseR)
	baseID := baseR.Changed[0].ID

	// Batch apply: comment, empty line, modify twice (same req -> 1 log entry!), and new with multiline quoted text
	batch := `# comment line

modify ` + baseID[:8] + ` --text "Updated \"base\"
line 2"
modify ` + baseID[:8] + ` --status active
new --text 'Created in batch'
`
	code, out, errOut := runCLI(t, dir, batch, "plumbing", "apply", "-m", "batch changes", "--json")
	if code != 0 {
		t.Fatalf("plumbing apply failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-apply", []byte(out))

	// Verify baseID has only 2 log entries (initial + 1 batch entry)
	code, out, _ = runCLI(t, dir, "", "show", baseID, "--log", "--json")
	var showR struct {
		Requirement struct {
			Log []any `json:"log"`
		} `json:"requirement"`
	}
	_ = json.Unmarshal([]byte(out), &showR)
	if len(showR.Requirement.Log) != 2 {
		t.Errorf("expected 2 log entries after batch modify, got %d", len(showR.Requirement.Log))
	}

	// Plumbing branch list + create + merge
	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", "--json")
	if code != 0 {
		t.Fatalf("plumbing branch list failed: %d %s", code, out)
	}
	validateJSONSchema(t, "plumbing-branch", []byte(out))
	var brList struct {
		Current string `json:"current"`
	}
	_ = json.Unmarshal([]byte(out), &brList)
	mainBranch := brList.Current

	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", "feature", "--json")
	if code != 0 {
		t.Fatalf("plumbing branch create failed: %d %s", code, out)
	}
	validateJSONSchema(t, "plumbing-branch", []byte(out))
	runCLI(t, dir, "", "new", "--text", "Feature req", "-m", "feat")

	// Switch back and merge feature
	runCLI(t, dir, "", "plumbing", "branch", mainBranch)
	code, out, errOut = runCLI(t, dir, "", "plumbing", "merge", "feature", "--json")
	if code != 0 {
		t.Fatalf("plumbing merge failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))

	// Plumbing fetch & push with a bare origin
	originDir := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", "--object-format=sha1", originDir)
	_, _ = gitx.Run(dir, nil, "remote", "add", "origin", originDir)

	code, out, errOut = runCLI(t, dir, "", "plumbing", "push", "--json")
	if code != 0 {
		t.Fatalf("plumbing push failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-push", []byte(out))

	code, out, errOut = runCLI(t, dir, "", "plumbing", "fetch", "--json")
	if code != 0 {
		t.Fatalf("plumbing fetch failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-fetch", []byte(out))
}
