package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
)

// Checks:
// - pwmjmnqmjztrhkzs:78989a239e42ddbf4b3f3a5342e7e7d69de527361eb019b9238c97039bd585bb
// - ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584
// - mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1
// - mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4
// - yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163
func TestCommitAndBranchRefRules(t *testing.T) {
	t.Parallel()
	bare := filepath.Join(t.TempDir(), "remote.git")
	mustGit(t, "", "init", "--bare", bare)
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "A v1", "-m", "a1", "--json")
	var rA struct {
		Changed []struct{ ID, To string }
	}
	mustUnmarshal(t, []byte(outA), &rA)
	idA, verA1 := rA.Changed[0].ID, rA.Changed[0].To
	c1 := mustHeadCommit(t, dir)

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)

	// Push c1 to origin so origin/<br> == c1
	runCLI(t, dir, "", "sync", bare)

	// Create a local branch `side` at c1, then advance main to c2
	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", idA, "--text", "A v2", "-m", "a2")
	c2 := mustHeadCommit(t, dir)

	// 1. pwmjmnqmjztrhkzs:78989a239e42ddbf4b3f3a5342e7e7d69de527361eb019b9238c97039bd585bb: --since-commit accepts shortened hex ID, refuses HEAD~1, branch name, tag
	if code, out, errOut := runCLI(t, dir, "", "diff", "--since-commit", c1[:8], "--json"); code != 0 {
		t.Fatalf("diff --since-commit <short> failed: %d %s %s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", "HEAD~1", "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit HEAD~1")
	}
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", br.Current, "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit <branch>")
	}
	mustGit(t, dir, "tag", "v1", c1)
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", "v1", "--json"); code != 2 {
		t.Errorf("expected exit 2 for --since-commit <tag>")
	}

	// 2. mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1, mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4: diff --since-branch side -> from.commit == c1, to == null
	code, out, errOut := runCLI(t, dir, "", "diff", "--since-branch", "side", "--json")
	if code != 0 {
		t.Fatalf("diff --since-branch side failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	if !strings.Contains(out, `"from":{"commit":"`+c1+`"}`) || !strings.Contains(out, `"to":null`) {
		t.Errorf("unexpected diff --since-branch JSON: %s", out)
	}

	// 3. ptvmgkwgjvqyjnqp: plain branch name means local branch even when origin/<name> is at a different commit;
	//    origin/<name> always means the branch at the origin.
	code, out, errOut = runCLI(t, dir, "", "diff", "--since-branch", br.Current, "--json")
	if code != 0 || !strings.Contains(out, `"from":{"commit":"`+c2+`"}`) {
		t.Errorf("plain branch name %s must resolve to local commit %s, got %d: %s %s", br.Current, c2, code, out, errOut)
	}
	code, out, errOut = runCLI(t, dir, "", "diff", "--since-branch", "origin/"+br.Current, "--json")
	if code != 0 || !strings.Contains(out, `"from":{"commit":"`+c1+`"}`) {
		t.Errorf("origin/%s must resolve to origin commit %s, got %d: %s %s", br.Current, c1, code, out, errOut)
	}

	// 4. yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163: diff with two anchors where second is ID without version (means current version)
	code, out, errOut = runCLI(t, dir, "", "diff", idA+":"+verA1, idA, "--json")
	if code != 0 {
		t.Fatalf("diff <anchor> <id> failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	_ = c2
}

// Checks:
// - jyqswvxkwzssqsmm:81848ebf0a557722538915015f0d2200cd8378521752ef6fca6537ad499a9319
// - jzwvnrqgtxwqkzzr:e6a861b0d870985d02ba5fe4e34e93108bb07b8dd7fc11d676a4e23d18974d7d
// - kvtmjwnwtvjwknxq:29251e44536cc14937b39cd4cdaebf7269b8ce0899ce1ad889f5edc9bd211903
// - sttgjpxpxrstmyzh:0c39310300369db792bf368d7100f8ee291879eb7d24ebb4b1b735f971fa778b
// - tppxxwsshrwntnxh:1830e1561e0a23a0c599cd56300cc2021160fff1d00902bf09fab73a55fed4b4
// - vywqkjknwrpqztvm:271a493920f656671f7e9324ad2a8b339c1116886fde85409cb9a7e20a24153f
// - hysyvpvsmrjqjxnk:560b402753e6664d5362f539df0080a78bd6b19cc393c3b5b9d1be1a1c1d8979
// - wnyhkrhypqrtjwwr:049121d4c6b04b2f1b60c1b4ee9b8115c28d1749ff1e4685483e8fe85814ed56
// - nnrvskjzyqrkpzmr:4964e216a1e803f7a8131e61dd35b05af22cb77bcdc8db001ad967fa202367dd
// - qgwthqvyxwhkpxnv:f375258b97bd98cb63383dc501950ecfdbc8ec41b475fbd5ed303e84f217f778
// - hgkjzkmgjxzjwmhw:2be2f92ddcf26ac601847a9243ffa1d27193c42ed5a6845de241641573ba012c
// - xpznkmsnhmqjvnjx:b3e1184f3bdf82ac0da41f09c6db1a20926e3101c9c37c8185f032a9656b7240
// - xwqzhwkkhyvxwjkv:aefc1d388b72a7adffbb1f1b7c7ee088dfde1a3a21027677ec798e3e593c24e6
// - khqpkxzrqxwpvwkv:858dde861ed6ba6906854ccc410ea09c0c0e85b87d3c69d32c2ec9f9614da2ca
// - kknnxhswsqxzgqjz:f6e7a97aa9c89349b1ad156553fcf0f86e21ed769dffc6fca1ef6c345b948c5b
// - mvqxkrqhvryxkmwh:ee35c1c1700806d2e5a56b13c8a498b0ba1b4491c91a812d37b3a8079ba13cca
// - nkzyqmhzgvjkmznm:c65bf7bef0cf945432667215da9dc3d7b8d3bf57d66b329862aab5878caa4ee1
// - mkhvwvyymyzqpntw:b2547c431c3cf4d7b9609df185249b25f617e6a66cd4571ccf3fd7fc82f0acf2
// - rnjhyggkrkhkswnj:5421bd108ccd4033ac2d4ff900e4dba7506aa07018de2f23a19741bfef0fe318
// - nyqzvnqwrhpntptv:ee5cbcacdc3d1f9cdfc014ec3d6553e18771790f7d8ddaae8bb6801dfa44d387
// - rqrkzwwxxjyqgmpr:ee0eaf204db2613d397602f87cab7aca4e336a57e5dcb49d306eef64bdb61d86
// - vnyghtttvjrxqkng:0ee12e73ea0686c24f84e2c8b973952e8cfe5ebd4613fa913b0028eb0a002fbf
// - qpnxzxrwyhtwhzrh:c04dcce30bb261220142eed56b74d9baff08dff0dc1397b1f8713b6af3d69011
// - prnykxptsypzvnhp:55d9027b9b4b0f01ac8f4fa919b9bd0f11057f930764cc052f462bcca9963cb2
// - qzpwxkgkgmwhkqjt:90b318e6283c6892bc71729f68647257a3dbc0432db2c9b41c9a326ab9789376
// - nhrzstmngzwqnvyq:9281a40748c0f38c41603817a3bb682eea5ab08d09f8f746654233b93749ef59
// - nkvqtstywwkngyjx:bf9b3b3208cca005b5982eb5b9a1d29eb471826d93fdf07306be77d04a2365a1
// - mttpmgjzrrgryqyn:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353
// - wyspqxmrqqkkntqx:d2ada4d1a86b4845d618d03ad2d8cc5b13b3b910bd7fe419d391340bd24df864
// - nszhxqmnqhgghnhj:dd7bd2f62de63eb56d91cc88612a95471e7b5539adee77dad305653015c97f92
// - tgvvnkgmmzwhwvph:6fe03d37fb9d9863cabff27c316dc22a5537aeb849dfa32a3cda2f08c582347b
// - zqspxskgtqyzzvwm:5a208856b2a2259e691955edb6b3989763ba36d24c55883051d2a975b423cf1c
// - wkshxvtwvxmvjxsx:81df482d6d0a77890488c216ba82f220d1e22eb346c03e6d692798a8df6d55bd
// - xkyzqjxskzgzjzkt:322e63ee1c4256cd06566ae070403f1749ef6ae5150d5d4cd442a4815fb345fc
// - nmtkxthyhwhmvxsy:2b9b92045784cbcbe2be1e85026bfb1d3182aefb5cdb93f58499969fedc112d5
// - nsywvmgqjrthmgst:ee7f53b88ba7de65efa085ecea2afb99111121d564f84f06b69b749c4c700025
// - njshqjmtgjgwvkzj:0333b60f58a5fb82ec9abf01904fc4af531beafcbe30e767a549e257e1eada4d
// - qtsxsqvkwqtxqtyr:2a8288cbda11c780e9df716b80b8c1f4a7fd938860edeece6cc115e3e23c124e
// - nywgyzwhmzrpszrs:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda
func TestGlossaryTermsCRUDPartnersAndPrime(t *testing.T) {
	t.Parallel()
	// Verify exact hash example from jyqswvxkwzssqsmm:81848ebf0a557722538915015f0d2200cd8378521752ef6fca6537ad499a9319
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

	// Modify by abbreviation (qzpwxkgkgmwhkqjt:90b318e6283c6892bc71729f68647257a3dbc0432db2c9b41c9a326ab9789376), no-op adds no log entry (xkyzqjxskzgzjzkt:322e63ee1c4256cd06566ae070403f1749ef6ae5150d5d4cd442a4815fb345fc), empty --abbreviation removes it (rnjhyggkrkhkswnj:5421bd108ccd4033ac2d4ff900e4dba7506aa07018de2f23a19741bfef0fe318)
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

	// Remove term -> status=removed, stays in file, modify/remove now fail (nyqzvnqwrhpntptv:ee5cbcacdc3d1f9cdfc014ec3d6553e18771790f7d8ddaae8bb6801dfa44d387, qpnxzxrwyhtwhzrh:c04dcce30bb261220142eed56b74d9baff08dff0dc1397b1f8713b6af3d69011)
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

	// List without --all shows removed:1; with --all shows removed:0 (nhrzstmngzwqnvyq:9281a40748c0f38c41603817a3bb682eea5ab08d09f8f746654233b93749ef59, nszhxqmnqhgghnhj:dd7bd2f62de63eb56d91cc88612a95471e7b5539adee77dad305653015c97f92)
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

	// Reactivate removed term with new spelling -> log continues (rqrkzwwxxjyqgmpr:ee0eaf204db2613d397602f87cab7aca4e336a57e5dcb49d306eef64bdb61d86)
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
	mustUnmarshal(t, []byte(out), &showResp)
	if len(showResp.Terms) != 1 || showResp.Terms[0].Term != "linkes Hauptsystem" || len(showResp.Terms[0].Log) != 4 {
		t.Fatalf("expected reactivated term with 4 log entries, got: %s", out)
	}

	// Partner terms: visible, marked with partner, own term first (wkshxvtwvxmvjxsx:81df482d6d0a77890488c216ba82f220d1e22eb346c03e6d692798a8df6d55bd, mttpmgjzrrgryqyn:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353, nkvqtstywwkngyjx:bf9b3b3208cca005b5982eb5b9a1d29eb471826d93fdf07306be77d04a2365a1)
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
	mustUnmarshal(t, []byte(out), &showBoth)
	if len(showBoth.Terms) != 2 || showBoth.Terms[0].Partner != "" || showBoth.Terms[1].Partner != "up" {
		t.Fatalf("expected own term first then partner 'up', got: %s", out)
	}

	// Text table has headings TERM, ABBREVIATION, DESCRIPTION, PARTNER (nkvqtstywwkngyjx:bf9b3b3208cca005b5982eb5b9a1d29eb471826d93fdf07306be77d04a2365a1)
	code, txtOut, _ := runCLI(t, dir, "", "term")
	if code != 0 || !strings.Contains(txtOut, "TERM") || !strings.Contains(txtOut, "ABBREVIATION") || !strings.Contains(txtOut, "DESCRIPTION") || !strings.Contains(txtOut, "PARTNER") {
		t.Errorf("unexpected term table output:\n%s", txtOut)
	}

	// Prime mentions terms and outputs active term counts (njshqjmtgjgwvkzj:0333b60f58a5fb82ec9abf01904fc4af531beafcbe30e767a549e257e1eada4d, qtsxsqvkwqtxqtyr:2a8288cbda11c780e9df716b80b8c1f4a7fd938860edeece6cc115e3e23c124e, nywgyzwhmzrpszrs:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda)
	code, primeOut, _ := runCLI(t, dir, "", "prime")
	if code != 0 || !strings.Contains(primeOut, "shall term --json") || !strings.Contains(primeOut, "7 active terms (7 partner terms)") {
		t.Errorf("unexpected prime output:\n%s", primeOut)
	}
}

// Checks:
// - nkzzkxmmzywnmzyt:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f
// - ppywwwzvjvspnngs:e3c41f8e0a81e6b09038d27e8e9636365cd95ed84eaf7bc29b57980f42c06785
// - qnkqvszprxrqrzyr:ce06472341fbec966e4cd4dd783d2e649c0ad515d56b5e2115c0847daea69cc7
// - wyjtypjkpxqpyjrh:189004932390645c7665b7c62f6ca2527c853d3976d622ce9be0639ce0d1acf6
// - xggnxvtgnwmtntzg:7ad288764b1c151e059fd1db460e6d7e1a36770ab00ed0928f6435ac9546f4be
// - xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5
// - sgpwzvkvqxqqqggj:3e2b5c33eb34bd28a5dccb287430f6a503279afb554ab255c790e723f8971e05
// - ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0
// - nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b
// - ntsgqqyxtkxkvnym:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308
func TestTermChecksHistoryAndRecovery(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First letter.", "--abbreviation", "A", "-m", "add alpha")
	h := core.TermHash("Alpha")
	p := filepath.Join(dir, "terms", h+".toml")

	// 1. Unexpected file in terms/ -> format error (xggnxvtgnwmtntzg:7ad288764b1c151e059fd1db460e6d7e1a36770ab00ed0928f6435ac9546f4be)
	stray := filepath.Join(dir, "terms", "stray.txt")
	mustWriteFile(t, stray, []byte("x"), 0644)
	code, out, _ := runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"format"`) {
		t.Errorf("expected format error for stray file in terms/, got %d: %s", code, out)
	}
	mustRemove(t, stray)

	// 2. Tamper description without updating log -> log-replay with terms:["Alpha"] (ppywwwzvjvspnngs:e3c41f8e0a81e6b09038d27e8e9636365cd95ed84eaf7bc29b57980f42c06785, xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5, sgpwzvkvqxqqqggj:3e2b5c33eb34bd28a5dccb287430f6a503279afb554ab255c790e723f8971e05)
	orig := mustReadFile(t, p)
	tampered := strings.Replace(string(orig), "First letter.", "Tampered.", 1)
	mustWriteFile(t, p, []byte(tampered), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"log-replay"`) || !strings.Contains(out, `"terms":["Alpha"]`) {
		t.Errorf("expected log-replay naming Alpha, got %d: %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
	mustWriteFile(t, p, orig, 0644)

	// 3. Wrong filename for term -> format error (wyjtypjkpxqpyjrh:189004932390645c7665b7c62f6ca2527c853d3976d622ce9be0639ce0d1acf6)
	wrongPath := filepath.Join(dir, "terms", strings.Repeat("b", 64)+".toml")
	mustRename(t, p, wrongPath)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"code":"format"`) || !strings.Contains(out, `"terms":["Alpha"]`) {
		t.Errorf("expected format error for wrong term filename, got %d: %s", code, out)
	}
	mustRename(t, wrongPath, p)

	// 4. Deleting a term file in a commit is caught by check --history and restored by recover --history (ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0, nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b, qnkqvszprxrqrzyr:ce06472341fbec966e4cd4dd783d2e649c0ad515d56b5e2115c0847daea69cc7, ntsgqqyxtkxkvnym:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308)
	mustRemove(t, p)
	mustGit(t, dir, "add", "-A", "--", "terms")
	mustGit(t, dir, "commit", "--no-verify", "-m", "delete term")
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
// - tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21
// - pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c
// - tygqhgxqnmzhsjjv:4454b580db056245807ad23281ac4fdc057cccce7d3555ab4a8f46ea85a81e72
// - qhktqymqmkpvkmmt:c206f92bab3222568076ca7cb0c6d5639a99d78b0a60b6f125ef0e87ee2ceb51
// - pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d
// - nmrqtjkxhtmvwswm:ffe566ee1ac20ad892c779fd77fe325d1ee10c99070ad0529266447583bea98a
// - zvkmsngpvmjqgsww:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e
// - hqkqrzprmhpkxkmq:9911f62d3137b79c0b793cc54394285f7a5a6d1c4d5b859ddefd794b87e58603
// - vyqqmppjzpmgjpxp:5e4cf6a7068c42e51733041e8438d37c042e48602b22ca884506e8be5ea7a868
// - hnqqpnyhykgtqrnq:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3
func TestTermMergeAndConflicts(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Beta", "--description", "Base desc.", "-m", "add beta")
	runCLI(t, dir, "", "term", "add", "Gamma", "--description", "Base gamma.", "-m", "add gamma")

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)

	// Side branch modifies Beta and Gamma
	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Side beta.", "-m", "side beta")
	runCLI(t, dir, "", "term", "modify", "Gamma", "--description", "Side gamma.", "-m", "side gamma")
	runCLI(t, dir, "", "term", "add", "SideOnly", "--description", "Only on side.", "-m", "side only")

	// Main branch modifies Beta and Gamma differently
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "term", "modify", "Beta", "--description", "Main beta.", "-m", "main beta")
	runCLI(t, dir, "", "term", "modify", "Gamma", "--description", "Main gamma.", "-m", "main gamma")

	// Undecided merge reports both term conflicts in JSON (nmrqtjkxhtmvwswm:ffe566ee1ac20ad892c779fd77fe325d1ee10c99070ad0529266447583bea98a, hqkqrzprmhpkxkmq:9911f62d3137b79c0b793cc54394285f7a5a6d1c4d5b859ddefd794b87e58603)
	code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 on term conflicts, got %d: %s", code, out)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))
	if !strings.Contains(out, `"term-conflicts"`) || !strings.Contains(out, `"Beta"`) || !strings.Contains(out, `"Gamma"`) {
		t.Errorf("expected Beta and Gamma in term-conflicts: %s", out)
	}

	// Repeatable --mine-term / --theirs-term resolves both in one call (qhktqymqmkpvkmmt:c206f92bab3222568076ca7cb0c6d5639a99d78b0a60b6f125ef0e87ee2ceb51, zvkmsngpvmjqgsww:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e, pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d, pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c)
	code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--mine-term", "Beta", "--theirs-term", "Gamma", "-m", "resolve terms", "--json")
	if code != 0 {
		t.Fatalf("merge with --mine-term/--theirs-term failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))

	// Verify merged log of Beta has 4 entries: base, main, side, decision (pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c)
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
	mustUnmarshal(t, []byte(showOut), &sr)
	if len(sr.Terms) != 1 || sr.Terms[0].Description != "Main beta." || len(sr.Terms[0].Log) != 4 {
		t.Fatalf("unexpected merged Beta: %s", showOut)
	}
	if sr.Terms[0].Log[0].Message != "add beta" || sr.Terms[0].Log[1].Message != "main beta" || sr.Terms[0].Log[2].Message != "side beta" || sr.Terms[0].Log[3].Message != "resolve terms" {
		t.Errorf("unexpected merged log order for Beta: %+v", sr.Terms[0].Log)
	}

	// SideOnly term was taken over cleanly (tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21)
	if code, _, _ := runCLI(t, dir, "", "term", "show", "SideOnly", "--json"); code != 0 {
		t.Errorf("expected SideOnly term after merge")
	}

	// Single term conflict with --description override (pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d)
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

	// Duplicate active abbreviation across two branches causes term-duplicate failure on merge (nkzzkxmmzywnmzyt:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f)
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
// - ryvhrqzqtsnmyxwt:ed19223f22ac41cf361e4cbf36d4aaf091f77d0061a202df7078059424762431
// - kssrnhpzrwyvvgwx:8cc7f77999281d2319ad714213c36a7d45c7d821fe04b9acd303a4572d639371
// - hyhwxjnyptskxzts:cdfba17e93ef1b7e5d390627afe4fab3a11bc83d0073a50369a3b8e6e8c8d62b
// - gxmrmvgjqvrgqspy:5181163a7c85eb05207779a9cd1b2194666905e1b2fcb88eed87a8c9e6ca20a7
// - yjvwjkypxzzrnzpq:b283f042ad8c231684c6632946762cd4b36d584ec40d569370329ff7c6265915
// - ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584
func TestInitDefaultTermsHookRenewalAndDamagedTermRead(t *testing.T) {
	t.Parallel()
	// 1. Default terms created by shall init (ryvhrqzqtsnmyxwt:ed19223f22ac41cf361e4cbf36d4aaf091f77d0061a202df7078059424762431, kssrnhpzrwyvvgwx:8cc7f77999281d2319ad714213c36a7d45c7d821fe04b9acd303a4572d639371, hyhwxjnyptskxzts:cdfba17e93ef1b7e5d390627afe4fab3a11bc83d0073a50369a3b8e6e8c8d62b)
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
	mustUnmarshal(t, []byte(out), &resp)
	if len(resp.Terms) != 6 {
		t.Fatalf("expected 6 default terms after init, got %d: %s", len(resp.Terms), out)
	}
	// Verify log message is "Default term." and no abbreviation
	for _, want := range []string{"MUST", "MUST NOT", "SHOULD", "SHOULD NOT", "MAY", "assumption"} {
		c2, showOut, _ := runCLI(t, dir, "", "term", "show", want, "--log", "--json")
		if c2 != 0 || !strings.Contains(showOut, `"message":"Default term."`) || strings.Contains(showOut, `"abbreviation"`) {
			t.Errorf("unexpected default term %q: %d %s", want, c2, showOut)
		}
	}
	wantDesc := "Something that has to be true but that the project cannot control, " +
		"such as a network that reaches every room. It is relied on, not built."
	_, showAssumption, _ := runCLI(t, dir, "", "term", "show", "assumption", "--json")
	if !strings.Contains(showAssumption, wantDesc) {
		t.Errorf("unexpected description of the term assumption: %s", showAssumption)
	}
	// Default terms can be removed, and running init again on existing repo does NOT re-add them (hyhwxjnyptskxzts:cdfba17e93ef1b7e5d390627afe4fab3a11bc83d0073a50369a3b8e6e8c8d62b)
	runCLI(t, dir, "", "term", "remove", "MAY", "-m", "drop MAY")
	runCLI(t, dir, "", "init")
	_, showMay, _ := runCLI(t, dir, "", "term", "show", "MAY", "--json")
	if !strings.Contains(showMay, `"status":"removed"`) {
		t.Errorf("init on existing repo should not re-add removed default term MAY: %s", showMay)
	}

	// 2. Hook renewal on write command: old hook renewed, custom hook untouched (gxmrmvgjqvrgqspy:5181163a7c85eb05207779a9cd1b2194666905e1b2fcb88eed87a8c9e6ca20a7)
	oldHook := "#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n"
	preCommitPath := filepath.Join(dir, ".git", "hooks", "pre-commit")
	preMergePath := filepath.Join(dir, ".git", "hooks", "pre-merge-commit")
	mustWriteFile(t, preCommitPath, []byte(oldHook), 0755)
	customHook := oldHook + "# user custom line\n"
	mustWriteFile(t, preMergePath, []byte(customHook), 0755)

	runCLI(t, dir, "", "group", "add", "g1")
	gotPreCommit := mustReadFile(t, preCommitPath)
	if !strings.Contains(string(gotPreCommit), "terms") {
		t.Errorf("outdated pre-commit hook was not renewed: %s", string(gotPreCommit))
	}
	gotPreMerge := mustReadFile(t, preMergePath)
	if string(gotPreMerge) != customHook {
		t.Errorf("user-modified pre-merge-commit hook was overwritten!")
	}

	// 3. origin/<branch> selects only the origin branch even when local differs (ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584)
	bare := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", bare)
	runCLI(t, dir, "", "sync", bare)
	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)
	runCLI(t, dir, "", "new", "--text", "Local only", "-m", "local")
	if code, out, errOut := runCLI(t, dir, "", "diff", "--since-branch", "origin/"+br.Current, "--json"); code != 0 {
		t.Fatalf("diff --since-branch origin/%s failed: %d %s %s", br.Current, code, out, errOut)
	}

	// 4. shall term reports errors of damaged term files and still succeeds (yjvwjkypxzzrnzpq:b283f042ad8c231684c6632946762cd4b36d584ec40d569370329ff7c6265915)
	h := core.TermHash("MUST")
	p := filepath.Join(dir, "terms", h+".toml")
	mustWriteFile(t, p, []byte("invalid [ toml ===\n"), 0644)
	code, out, errOut = runCLI(t, dir, "", "term", "--json")
	if code != 0 {
		t.Fatalf("shall term should still succeed on damaged term file, got %d: %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "term", []byte(out))
	if !strings.Contains(out, `"errors"`) || !strings.Contains(out, `"code":"format"`) {
		t.Errorf("expected errors in shall term output on damaged file: %s", out)
	}
}
