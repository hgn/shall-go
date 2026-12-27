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
// - 6c424574-2fa8-413f-99dd-69c2ebdfe540:78989a239e42ddbf4b3f3a5342e7e7d69de527361eb019b9238c97039bd585bb
// - 6ab403c0-2b7e-4257-b6d0-82e08889323a:3007bd4267695387b04379479bd7ad4f42ae8ef72953e8c6e7fe4251444ac7fc
// - 4e9b992a-965a-42f9-b150-2684b3149733:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1
// - 4e5eda69-8d24-4aa4-b224-3d42811777f0:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4
// - e7716eaa-f48b-4740-9ffb-33038b1503fd:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163
func TestCommitAndBranchRefRules(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "remote.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare)
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "A v1", "-m", "a1", "--json")
	var rA struct {
		Changed []struct{ ID, To string }
	}
	_ = json.Unmarshal([]byte(outA), &rA)
	idA, verA1 := rA.Changed[0].ID, rA.Changed[0].To
	c1, _ := gitx.HeadCommit(dir)

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

	// Push c1 to origin so origin/<br> == c1
	runCLI(t, dir, "", "sync", bare)

	// Create a local branch `side` at c1, then advance main to c2
	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", idA, "--text", "A v2", "-m", "a2")
	c2, _ := gitx.HeadCommit(dir)

	// 1. 6c424574: --since-commit accepts shortened hex ID, refuses HEAD~1, branch name, tag
	if code, out, errOut := runCLI(t, dir, "", "diff", "--since-commit", c1[:8], "--json"); code != 0 {
		t.Fatalf("diff --since-commit <short> failed: %d %s %s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", "HEAD~1", "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit HEAD~1")
	}
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", br.Current, "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit <branch>")
	}
	_, _ = gitx.Run(dir, nil, "tag", "v1", c1)
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", "v1", "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit <tag>")
	}

	// 2. 4e9b992a, 4e5eda69: diff --since-branch side -> from.commit == c1, to == null
	code, out, errOut := runCLI(t, dir, "", "diff", "--since-branch", "side", "--json")
	if code != 0 {
		t.Fatalf("diff --since-branch side failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	if !strings.Contains(out, `"from":{"commit":"`+c1+`"}`) || !strings.Contains(out, `"to":null`) {
		t.Errorf("unexpected diff --since-branch JSON: %s", out)
	}

	// 3. 6ab403c0: local branch and origin branch with same name pointing to DIFFERENT commits -> fails and lists them
	code, out, _ = runCLI(t, dir, "", "diff", "--since-branch", br.Current, "--json")
	if code != 2 || !strings.Contains(out, "refs/heads/"+br.Current) || !strings.Contains(out, "refs/remotes/origin/"+br.Current) {
		t.Errorf("expected ambiguous branch error listing both refs, got %d: %s", code, out)
	}

	// 4. e7716eaa: diff with two anchors where second is ID without version (means current version)
	code, out, errOut = runCLI(t, dir, "", "diff", idA+":"+verA1, idA, "--json")
	if code != 0 {
		t.Fatalf("diff <anchor> <id> failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	_ = c2
}

// Checks:
// - 2e79cbd3-cf99-4794-b44d-38670438f107:81848ebf0a557722538915015f0d2200cd8378521752ef6fca6537ad499a9319
// - 2fcb5870-adc7-43ff-8813-b0faa8582d9c:e6a861b0d870985d02ba5fe4e34e93108bb07b8dd7fc11d676a4e23d18974d7d
// - 3ba42c5c-ab2c-435d-b797-d1d57a31a8d0:29251e44536cc14937b39cd4cdaebf7269b8ce0899ce1ad889f5edc9bd211903
// - 9aa026d6-d89a-44ef-91aa-551dd4a51835:0c39310300369db792bf368d7100f8ee291879eb7d24ebb4b1b735f971fa778b
// - a66ddc99-18c5-4a5d-b165-40429e5a411b:1830e1561e0a23a0c599cd56300cc2021160fff1d00902bf09fab73a55fed4b4
// - bec73235-c867-4fab-8441-4e291a7f5a32:271a493920f656671f7e9324ad2a8b339c1116886fde85409cb9a7e20a24153f
// - 1e9eb6b9-4827-42d5-a332-5cfa35416d49:560b402753e6664d5362f539df0080a78bd6b19cc393c3b5b9d1be1a1c1d8979
// - c5e1381e-678a-42cc-a81c-9d3d122fda2b:049121d4c6b04b2f1b60c1b4ee9b8115c28d1749ff1e4685483e8fe85814ed56
// - 558b932f-e783-46f4-98b4-d415807e1852:4964e216a1e803f7a8131e61dd35b05af22cb77bcdc8db001ad967fa202367dd
// - 70ca17be-dc13-46d5-9ba0-0f77f9711d9d:f375258b97bd98cb63383dc501950ecfdbc8ec41b475fbd5ed303e84f217f778
// - 1032f340-2df2-4c41-8cf4-9be583f1a989:2be2f92ddcf26ac601847a9243ffa1d27193c42ed5a6845de241641573ba012c
// - d6f53495-1472-4b52-8d43-b35e79ba60ea:b3e1184f3bdf82ac0da41f09c6db1a20926e3101c9c37c8185f032a9656b7240
// - dc7f1c33-1ebd-4c23-9bcf-4613ec345183:aefc1d388b72a7adffbb1f1b7c7ee088dfde1a3a21027677ec798e3e593c24e6
// - 31763df8-7dc6-4bc3-ab3b-63ad46380914:858dde861ed6ba6906854ccc410ea09c0c0e85b87d3c69d32c2ec9f9614da2ca
// - 3355d19c-97df-4072-8f83-cbbacca531ba:f6e7a97aa9c89349b1ad156553fcf0f86e21ed769dffc6fca1ef6c345b948c5b
// - 4b7d3871-b8ed-434c-a181-63ff1924299d:ee35c1c1700806d2e5a56b13c8a498b0ba1b4491c91a812d37b3a8079ba13cca
// - 53fe741f-0b23-44f5-945b-b5911c92c5df:c65bf7bef0cf945432667215da9dc3d7b8d3bf57d66b329862aab5878caa4ee1
// - 431bcbee-4ef7-465a-bc24-35d26fdfa521:b2547c431c3cf4d7b9609df185249b25f617e6a66cd4571ccf3fd7fc82f0acf2
// - 8521e003-8313-49c5-a20f-11e8b12aa572:5421bd108ccd4033ac2d4ff900e4dba7506aa07018de2f23a19741bfef0fe318
// - 5e7fb57c-8165-4a6a-abf4-55b3c12e4ce6:ee5cbcacdc3d1f9cdfc014ec3d6553e18771790f7d8ddaae8bb6801dfa44d387
// - 8783fccd-d2e7-4046-b83d-9c4af2cbdb68:ee0eaf204db2613d397602f87cab7aca4e336a57e5dcb49d306eef64bdb61d86
// - b5e01aaa-b28d-4735-a06b-7f600295f02e:0ee12e73ea0686c24f84e2c8b973952e8cfe5ebd4613fa913b0028eb0a002fbf
// - 765dfd8c-e1ac-41f8-81d0-bf7f9e3b4b90:c04dcce30bb261220142eed56b74d9baff08dff0dc1397b1f8713b6af3d69011
// - 685e3d6a-9e6f-4b51-96cc-dcb83dde98c5:55d9027b9b4b0f01ac8f4fa919b9bd0f11057f930764cc052f462bcca9963cb2
// - 7f6cd303-04c1-4372-8a13-f81c2552b4c7:90b318e6283c6892bc71729f68647257a3dbc0432db2c9b41c9a326ab9789376
// - 518f9a45-0fc7-45be-872d-e04f1850f991:9281a40748c0f38c41603817a3bb682eea5ab08d09f8f746654233b93749ef59
// - 53b7a9ae-cc35-40e2-bd71-75a34ac71f8c:bf9b3b3208cca005b5982eb5b9a1d29eb471826d93fdf07306be77d04a2365a1
// - 4aa6402f-8808-4e7e-b5d1-55f18ad7b253:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353
// - ce967d48-7733-45a7-9d60-45a35178986a:d2ada4d1a86b4845d618d03ad2d8cc5b13b3b910bd7fe419d391340bd24df864
// - 59f1d745-7100-4151-a25d-d16d48c0b81c:dd7bd2f62de63eb56d91cc88612a95471e7b5539adee77dad305653015c97f92
// - a0bb5304-4fc1-4cb6-916b-867627343d52:6fe03d37fb9d9863cabff27c316dc22a5537aeb849dfa32a3cda2f08c582347b
// - f796d930-a7ef-4fbc-b4d6-75b9de9ffdd0:5a208856b2a2259e691955edb6b3989763ba36d24c55883051d2a975b423cf1c
// - c391dbac-bd4b-42d9-8df4-f51d6897d73a:81df482d6d0a77890488c216ba82f220d1e22eb346c03e6d692798a8df6d55bd
// - d3ef72d9-3f0f-42f3-8ad0-22bfe60c460d:322e63ee1c4256cd06566ae070403f1749ef6ae5150d5d4cd442a4815fb345fc
// - 54a3da1e-1c14-4bd9-8eb3-f896f488cb7a:2b9b92045784cbcbe2be1e85026bfb1d3182aefb5cdb93f58499969fedc112d5
// - 59ecb407-28a1-4409-aae0-0f383e5134e5:ee7f53b88ba7de65efa085ecea2afb99111121d564f84f06b69b749c4c700025
// - 5291724a-020c-4b3f-92f5-66911e6f2a7b:0333b60f58a5fb82ec9abf01904fc4af531beafcbe30e767a549e257e1eada4d
// - 7a9d97b3-c7ad-47ae-9852-cee3d9cb0b26:2a8288cbda11c780e9df716b80b8c1f4a7fd938860edeece6cc115e3e23c124e
// - 5ec0efc1-4f86-49f8-a986-107fafd641f1:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda
func TestGlossaryTermsCRUDPartnersAndPrime(t *testing.T) {
	// Verify exact hash example from 2e79cbd3
	const wantHash = "dccf3ec0e25743f77243d99cefe45e39d8fc9411124583c6aa4cdc638e834e05"
	if got := core.TermHash("Linkes Hauptsystem"); got != wantHash {
		t.Fatalf("TermHash(Linkes Hauptsystem) = %s, want %s", got, wantHash)
	}

	dir := initTestRepo(t)

	// Add term with abbreviation -> stored at terms/<wantHash>.toml
	code, out, errOut := runCLI(t, dir, "", "term", "add", "Linkes Hauptsystem", "--description", "Left main system.", "--abbreviation", "LHS", "-m", "define LHS", "--json")
	if code != 0 {
		t.Fatalf("term add failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term-change", []byte(out))
	if _, err := os.Stat(filepath.Join(dir, "terms", wantHash+".toml")); err != nil {
		t.Fatalf("expected terms/%s.toml: %v", wantHash, err)
	}

	// Validation: reject double spaces, newlines, duplicate active term or abbreviation
	if code, _, _ := runCLI(t, dir, "", "term", "add", "Bad  Term", "--description", "x", "-m", "m"); code != 2 {
		t.Errorf("expected exit 2 for double spaces in term")
	}
	if code, _, _ := runCLI(t, dir, "", "term", "add", "Good", "--description", "line1\nline2", "-m", "m"); code != 2 {
		t.Errorf("expected exit 2 for LF in description")
	}
	if code, out, _ := runCLI(t, dir, "", "term", "add", "linkes hauptsystem", "--description", "dup", "-m", "m", "--json"); code != 2 || !strings.Contains(out, "Linkes Hauptsystem") {
		t.Errorf("expected exit 2 naming Linkes Hauptsystem on case-insensitive dup, got %d: %s", code, out)
	}
	if code, out, _ := runCLI(t, dir, "", "term", "add", "Other", "--description", "dup abbr", "--abbreviation", "lhs", "-m", "m", "--json"); code != 2 || !strings.Contains(out, "Linkes Hauptsystem") {
		t.Errorf("expected exit 2 naming Linkes Hauptsystem on abbr collision, got %d: %s", code, out)
	}

	// Modify by abbreviation (7f6cd303), no-op adds no log entry (d3ef72d9), empty --abbreviation removes it (8521e003)
	code, out, errOut = runCLI(t, dir, "", "term", "modify", "lhs", "--description", "Left main system.", "-m", "noop", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Fatalf("expected no-op modify commit:null, got %d: %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term-change", []byte(out))

	code, out, errOut = runCLI(t, dir, "", "term", "modify", "LHS", "--abbreviation", "", "-m", "drop abbr", "--json")
	if code != 0 || strings.Contains(out, `"abbreviation"`) {
		t.Fatalf("expected abbreviation removed, got %d: %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term-change", []byte(out))

	// Remove term -> status=removed, stays in file, modify/remove now fail (5e7fb57c, 765dfd8c)
	code, out, errOut = runCLI(t, dir, "", "term", "remove", "Linkes Hauptsystem", "-m", "retire term", "--json")
	if code != 0 || !strings.Contains(out, `"status":"removed"`) {
		t.Fatalf("term remove failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term-change", []byte(out))
	if code, _, _ := runCLI(t, dir, "", "term", "modify", "Linkes Hauptsystem", "--description", "x", "-m", "m"); code != 2 {
		t.Errorf("expected exit 2 modifying removed term")
	}
	if code, _, _ := runCLI(t, dir, "", "term", "remove", "Linkes Hauptsystem", "-m", "m"); code != 2 {
		t.Errorf("expected exit 2 removing already removed term")
	}

	// List without --all shows removed:1; with --all shows removed:0 (518f9a45, 59f1d745)
	code, out, _ = runCLI(t, dir, "", "term", "--json")
	if code != 0 || !strings.Contains(out, `"removed":1`) {
		t.Fatalf("expected removed:1, got %d: %s", code, out)
	}
	validateJSONSchema(t, "term", []byte(out))

	code, out, _ = runCLI(t, dir, "", "term", "--all", "--json")
	if code != 0 || !strings.Contains(out, `"removed":0`) {
		t.Fatalf("expected removed:0 with --all, got %d: %s", code, out)
	}
	validateJSONSchema(t, "term", []byte(out))

	// Reactivate removed term with new spelling -> log continues (8783fccd)
	code, out, errOut = runCLI(t, dir, "", "term", "add", "linkes Hauptsystem", "--description", "Left main system v2.", "--abbreviation", "LHS", "-m", "reactivate", "--json")
	if code != 0 {
		t.Fatalf("reactivate failed: %d %s %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, dir, "", "term", "show", "LHS", "--log", "--json")
	if code != 0 {
		t.Fatalf("term show --log failed: %d %s", code, out)
	}
	validateJSONSchema(t, "term", []byte(out))
	var showResp struct {
		Terms []struct {
			Term string `json:"term"`
			Log  []any  `json:"log"`
		} `json:"terms"`
	}
	_ = json.Unmarshal([]byte(out), &showResp)
	if len(showResp.Terms) != 1 || showResp.Terms[0].Term != "linkes Hauptsystem" || len(showResp.Terms[0].Log) != 4 {
		t.Fatalf("expected reactivated term with 4 log entries, got: %s", out)
	}

	// Partner terms: visible, marked with partner, own term first (c391dbac, 4aa6402f, 53b7a9ae)
	partner := initTestRepo(t)
	runCLI(t, partner, "", "term", "add", "Linkes Hauptsystem", "--description", "Partner meaning.", "-m", "partner def")
	runCLI(t, dir, "", "remote", "add", "up", partner)

	code, out, _ = runCLI(t, dir, "", "term", "show", "Linkes Hauptsystem", "--json")
	if code != 0 {
		t.Fatalf("term show with partner failed: %d %s", code, out)
	}
	validateJSONSchema(t, "term", []byte(out))
	var showBoth struct {
		Terms []struct {
			Description string `json:"description"`
			Partner     string `json:"partner"`
		} `json:"terms"`
	}
	_ = json.Unmarshal([]byte(out), &showBoth)
	if len(showBoth.Terms) != 2 || showBoth.Terms[0].Partner != "" || showBoth.Terms[1].Partner != "up" {
		t.Fatalf("expected own term first then partner 'up', got: %s", out)
	}

	// Text table has headings TERM, ABBREVIATION, DESCRIPTION, PARTNER (53b7a9ae)
	code, txtOut, _ := runCLI(t, dir, "", "term")
	if code != 0 || !strings.Contains(txtOut, "TERM") || !strings.Contains(txtOut, "ABBREVIATION") || !strings.Contains(txtOut, "DESCRIPTION") || !strings.Contains(txtOut, "PARTNER") {
		t.Errorf("unexpected term table output:\n%s", txtOut)
	}

	// Prime mentions terms and outputs active term counts (5291724a, 7a9d97b3, 5ec0efc1)
	code, primeOut, _ := runCLI(t, dir, "", "prime")
	if code != 0 || !strings.Contains(primeOut, "shall term --json") || !strings.Contains(primeOut, "6 active terms (6 partner terms)") {
		t.Errorf("unexpected prime output:\n%s", primeOut)
	}
}

// Checks:
// - 53ff3d44-fec5-44fe-aa4b-7793d7a16734:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f
// - 66ecccfb-2b96-4550-995e-0c100deff840:e3c41f8e0a81e6b09038d27e8e9636365cd95ed84eaf7bc29b57980f42c06785
// - 7537b9f6-8d87-48fe-b8d3-2f0cff372b97:ce06472341fbec966e4cd4dd783d2e649c0ad515d56b5e2115c0847daea69cc7
// - ce2ae623-6d76-4e28-8150-6ea7ad6c418e:189004932390645c7665b7c62f6ca2527c853d3976d622ce9be0639ce0d1acf6
// - d005dba0-5c4a-45af-b0cc-75ea961db9ae:7ad288764b1c151e059fd1db460e6d7e1a36770ab00ed0928f6435ac9546f4be
// - d1d5541c-1414-46a1-b28c-5018daaf4cea:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5
// - 906cfb3b-7d77-4700-929c-537f4265ce11:3e2b5c33eb34bd28a5dccb287430f6a503279afb554ab255c790e723f8971e05
// - 0174dd4b-b42c-4d0d-a733-ba478acedb4f:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0
// - 5eb2c1dd-a188-48b1-b00c-d616b71b08ba:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b
// - 5a9077ed-a3d3-4b5e-a429-1831821a415b:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308
func TestTermChecksHistoryAndRecovery(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First letter.", "--abbreviation", "A", "-m", "add alpha")
	h := core.TermHash("Alpha")
	p := filepath.Join(dir, "terms", h+".toml")

	// 1. Unexpected file in terms/ -> format error (d005dba0)
	stray := filepath.Join(dir, "terms", "stray.txt")
	_ = os.WriteFile(stray, []byte("x"), 0644)
	code, out, _ := runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"format"`) {
		t.Errorf("expected format error for stray file in terms/, got %d: %s", code, out)
	}
	_ = os.Remove(stray)

	// 2. Tamper description without updating log -> log-replay with terms:["Alpha"] (66ecccfb, d1d5541c, 906cfb3b)
	orig, _ := os.ReadFile(p)
	tampered := strings.Replace(string(orig), "First letter.", "Tampered.", 1)
	_ = os.WriteFile(p, []byte(tampered), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"log-replay"`) || !strings.Contains(out, `"terms":["Alpha"]`) {
		t.Errorf("expected log-replay naming Alpha, got %d: %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
	_ = os.WriteFile(p, orig, 0644)

	// 3. Wrong filename for term -> format error (ce2ae623)
	wrongPath := filepath.Join(dir, "terms", strings.Repeat("b", 64)+".toml")
	_ = os.Rename(p, wrongPath)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"format"`) || !strings.Contains(out, `"terms":["Alpha"]`) {
		t.Errorf("expected format error for wrong term filename, got %d: %s", code, out)
	}
	_ = os.Rename(wrongPath, p)

	// 4. Deleting a term file in a commit is caught by check --history and restored by recover --history (0174dd4b, 5eb2c1dd, 7537b9f6, 5a9077ed)
	_ = os.Remove(p)
	_, _ = gitx.Run(dir, nil, "add", "-A", "--", "terms")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "delete term")
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 1 || !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"terms":["Alpha"]`) {
		t.Errorf("expected history error naming missing term Alpha, got %d: %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
	if code, recOut, _ := runCLI(t, dir, "", "recover", "--history", "--json"); code != 0 {
		t.Fatalf("recover --history failed: %d %s", code, recOut)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("recover --history did not restore term file: %v", err)
	}
}

// Checks:
// - aa173218-0360-480c-9cdf-af7e5fa4ffb6:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21
// - 6fc103c9-db48-4e55-b82d-9320b6b71a06:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c
// - ae0710d7-54f1-4922-abc8-860dad16f59e:4454b580db056245807ad23281ac4fdc057cccce7d3555ab4a8f46ea85a81e72
// - 713a7e47-436b-4344-8ac5-d9ac7d4b40ee:c206f92bab3222568076ca7cb0c6d5639a99d78b0a60b6f125ef0e87ee2ceb51
// - 621e1835-c44b-409b-905d-9e82f51d03e5:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d
// - 5487a23d-1a4b-4c9c-b41c-2ecdf33f9109:ffe566ee1ac20ad892c779fd77fe325d1ee10c99070ad0529266447583bea98a
// - fb349506-b427-409c-ac85-9deba5df0424:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e
// - 17378f68-4163-4d34-87eb-7364e0800652:9911f62d3137b79c0b793cc54394285f7a5a6d1c4d5b859ddefd794b87e58603
// - be774662-f640-426d-86be-fc215e470aa7:5e4cf6a7068c42e51733041e8438d37c042e48602b22ca884506e8be5ea7a868
// - 157765e1-e30a-4785-b793-439ea5c3a078:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3
func TestTermMergeAndConflicts(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Beta", "--description", "Base desc.", "-m", "add beta")
	runCLI(t, dir, "", "term", "add", "Gamma", "--description", "Base gamma.", "-m", "add gamma")

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

	// Side branch modifies Beta and Gamma
	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Side beta.", "-m", "side beta")
	runCLI(t, dir, "", "term", "modify", "Gamma", "--description", "Side gamma.", "-m", "side gamma")
	runCLI(t, dir, "", "term", "add", "SideOnly", "--description", "Only on side.", "-m", "side only")

	// Main branch modifies Beta and Gamma differently
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Main beta.", "-m", "main beta")
	runCLI(t, dir, "", "term", "modify", "Gamma", "--description", "Main gamma.", "-m", "main gamma")

	// Undecided merge reports both term conflicts in JSON (5487a23d, 17378f68)
	code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 on term conflicts, got %d: %s", code, out)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))
	if !strings.Contains(out, `"term-conflicts"`) || !strings.Contains(out, `"Beta"`) || !strings.Contains(out, `"Gamma"`) {
		t.Errorf("expected Beta and Gamma in term-conflicts: %s", out)
	}

	// Repeatable --mine-term / --theirs-term resolves both in one call (713a7e47, fb349506, 621e1835, 6fc103c9)
	code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--mine-term", "Beta", "--theirs-term", "Gamma", "-m", "resolve terms", "--json")
	if code != 0 {
		t.Fatalf("merge with --mine-term/--theirs-term failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))

	// Verify merged log of Beta has 4 entries: base, main, side, decision (6fc103c9)
	code, showOut, _ := runCLI(t, dir, "", "term", "show", "Beta", "--log", "--json")
	if code != 0 {
		t.Fatalf("term show Beta failed: %d %s", code, showOut)
	}
	var sr struct {
		Terms []struct {
			Description string `json:"description"`
			Log         []struct {
				Message string `json:"message"`
			} `json:"log"`
		} `json:"terms"`
	}
	_ = json.Unmarshal([]byte(showOut), &sr)
	if len(sr.Terms) != 1 || sr.Terms[0].Description != "Main beta." || len(sr.Terms[0].Log) != 4 {
		t.Fatalf("unexpected merged Beta: %s", showOut)
	}
	if sr.Terms[0].Log[0].Message != "add beta" || sr.Terms[0].Log[1].Message != "main beta" || sr.Terms[0].Log[2].Message != "side beta" || sr.Terms[0].Log[3].Message != "resolve terms" {
		t.Errorf("unexpected merged log order for Beta: %+v", sr.Terms[0].Log)
	}

	// SideOnly term was taken over cleanly (aa173218)
	if code, _, _ := runCLI(t, dir, "", "term", "show", "SideOnly", "--json"); code != 0 {
		t.Errorf("expected SideOnly term after merge")
	}

	// Single term conflict with --description override (621e1835)
	runCLI(t, dir, "", "plumbing", "branch", "side2")
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Side2 beta.", "-m", "s2")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Main2 beta.", "-m", "m2")
	code, out, errOut = runCLI(t, dir, "", "plumbing", "merge", "side2", "--mine-term", "Beta", "--description", "Combined beta.", "--abbreviation", "BT", "-m", "combine", "--json")
	if code != 0 {
		t.Fatalf("single term conflict with --description override failed: %d %s %s", code, out, errOut)
	}
	_, showOut2, _ := runCLI(t, dir, "", "term", "show", "BT", "--json")
	if !strings.Contains(showOut2, `"Combined beta."`) {
		t.Errorf("expected combined description via abbreviation BT: %s", showOut2)
	}

	// Duplicate active abbreviation across two branches causes term-duplicate failure on merge (53ff3d44)
	runCLI(t, dir, "", "plumbing", "branch", "abbr-side")
	runCLI(t, dir, "", "term", "add", "Left Thing", "--description", "L", "--abbreviation", "DUP", "-m", "l")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "term", "add", "Right Thing", "--description", "R", "--abbreviation", "DUP", "-m", "r")
	code, out, _ = runCLI(t, dir, "", "plumbing", "merge", "abbr-side", "--json")
	if code != 2 || !strings.Contains(out, `"code":"term-duplicate"`) {
		t.Errorf("expected term-duplicate error on conflicting abbreviation merge, got %d: %s", code, out)
	}
}

// Checks:
// - 8eb187f7-a954-4edc-babb-5b4e18bc47e1:b6d50c7c011c87e0c822d887944b2927c0bd3e18b56ee854e82ce3ca92213e69
// - 3998516f-8ceb-4b0c-9d56-f7473c7f3a18:7ecd889328179214340e97b3297c95c9836410b8b28f9092b473eb4b482aec18
// - 1e1cd25e-6a93-4dfa-9996-9a7aaf834718:cdfba17e93ef1b7e5d390627afe4fab3a11bc83d0073a50369a3b8e6e8c8d62b
// - 0d484b02-7b80-4796-9e58-b919947b3d30:5181163a7c85eb05207779a9cd1b2194666905e1b2fcb88eed87a8c9e6ca20a7
// - e2bc23e6-dff8-45f6-b764-80ccca76c3e6:c30e7aaccdbcb893416ede61ee98c17375f334701c2f7158528af9e5d5989b05
// - 6ab403c0-2b7e-4257-b6d0-82e08889323a:3007bd4267695387b04379479bd7ad4f42ae8ef72953e8c6e7fe4251444ac7fc
func TestInitDefaultTermsHookRenewalAndDamagedTermRead(t *testing.T) {
	// 1. Default terms created by shall init (8eb187f7, 3998516f, 1e1cd25e)
	dir := initTestRepo(t)
	code, out, errOut := runCLI(t, dir, "", "term", "--json")
	if code != 0 {
		t.Fatalf("term list failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term", []byte(out))
	var resp struct {
		Terms []struct {
			Term         string `json:"term"`
			Abbreviation string `json:"abbreviation"`
			Description  string `json:"description"`
		} `json:"terms"`
	}
	_ = json.Unmarshal([]byte(out), &resp)
	if len(resp.Terms) != 5 {
		t.Fatalf("expected 5 default terms after init, got %d: %s", len(resp.Terms), out)
	}
	// Verify log message is "Default term." and no abbreviation
	for _, want := range []string{"MUST", "MUST NOT", "SHOULD", "SHOULD NOT", "MAY"} {
		c2, showOut, _ := runCLI(t, dir, "", "term", "show", want, "--log", "--json")
		if c2 != 0 || !strings.Contains(showOut, `"message":"Default term."`) || strings.Contains(showOut, `"abbreviation"`) {
			t.Errorf("unexpected default term %q: %d %s", want, c2, showOut)
		}
	}
	// Default terms can be removed, and running init again on existing repo does NOT re-add them (1e1cd25e)
	runCLI(t, dir, "", "term", "remove", "MAY", "-m", "drop MAY")
	runCLI(t, dir, "", "init")
	_, showMay, _ := runCLI(t, dir, "", "term", "show", "MAY", "--json")
	if !strings.Contains(showMay, `"status":"removed"`) {
		t.Errorf("init on existing repo should not re-add removed default term MAY: %s", showMay)
	}

	// 2. Hook renewal on write command: old hook renewed, custom hook untouched (0d484b02)
	oldHook := "#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n"
	preCommitPath := filepath.Join(dir, ".git", "hooks", "pre-commit")
	preMergePath := filepath.Join(dir, ".git", "hooks", "pre-merge-commit")
	_ = os.WriteFile(preCommitPath, []byte(oldHook), 0755)
	customHook := oldHook + "# user custom line\n"
	_ = os.WriteFile(preMergePath, []byte(customHook), 0755)

	runCLI(t, dir, "", "group", "add", "g1")
	gotPreCommit, _ := os.ReadFile(preCommitPath)
	if !strings.Contains(string(gotPreCommit), "terms") {
		t.Errorf("outdated pre-commit hook was not renewed: %s", string(gotPreCommit))
	}
	gotPreMerge, _ := os.ReadFile(preMergePath)
	if string(gotPreMerge) != customHook {
		t.Errorf("user-modified pre-merge-commit hook was overwritten!")
	}

	// 3. origin/<branch> selects only the origin branch even when local differs (6ab403c0)
	bare := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare)
	runCLI(t, dir, "", "sync", bare)
	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)
	runCLI(t, dir, "", "new", "--text", "Local only", "-m", "local")
	if code, out, errOut := runCLI(t, dir, "", "diff", "--since-branch", "origin/"+br.Current, "--json"); code != 0 {
		t.Fatalf("diff --since-branch origin/%s failed: %d %s %s", br.Current, code, out, errOut)
	}

	// 4. shall term reports errors of damaged term files and still succeeds (e2bc23e6)
	h := core.TermHash("MUST")
	p := filepath.Join(dir, "terms", h+".toml")
	_ = os.WriteFile(p, []byte("invalid [ toml ===\n"), 0644)
	code, out, errOut = runCLI(t, dir, "", "term", "--json")
	if code != 0 {
		t.Fatalf("shall term should still succeed on damaged term file, got %d: %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term", []byte(out))
	if !strings.Contains(out, `"errors"`) || !strings.Contains(out, `"code":"format"`) {
		t.Errorf("expected errors in shall term output on damaged file: %s", out)
	}
}
