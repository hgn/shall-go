package cli

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// messageRepo holds four requirements with links and a snapshot.
type messageRepo struct {
	dir     string
	a, b, c string // bare IDs; b refines a, c is retired and refined by d
	d       string
}

func setupMessageRepo(t *testing.T) messageRepo {
	t.Helper()
	r := messageRepo{dir: initTestRepo(t)}
	mustCLI(t, r.dir, "group", "add", "g")
	mustCLI(t, r.dir, "label", "add", "l")
	mustCLI(t, r.dir, "field", "add", "x-a", "--type", "string", "--default", "d")
	for _, id := range []*string{&r.a, &r.b, &r.c, &r.d} {
		var res struct{ Changed []struct{ ID string } }
		out := mustCLI(t, r.dir, "new", "--text", "t", "--group", "g", "--labels", "l", "--x-a", "v", "-m", "m", "--json")
		mustUnmarshal(t, []byte(out), &res)
		*id = strings.TrimPrefix(res.Changed[0].ID, "req-")
	}
	mustCLI(t, r.dir, "link", r.b, "refines", r.a, "-m", "m")
	mustCLI(t, r.dir, "link", r.d, "refines", r.c, "-m", "m")
	mustCLI(t, r.dir, "modify", r.c, "--status", "retired", "-m", "m")
	mustCLI(t, r.dir, "modify", r.a, "--text", "second", "-m", "m")
	mustCLI(t, r.dir, "snapshot", "new", "--name", "s")
	return r
}

// bare returns the occurrences of an ID without req- that are not part of a file path.
func (r messageRepo) bare(text string) []string {
	var found []string
	for _, id := range []string{r.a, r.b, r.c, r.d} {
		for _, m := range regexp.MustCompile(id[:8]).FindAllStringIndex(text, -1) {
			before := text[:m[0]]
			if strings.HasSuffix(before, "req-") || strings.HasSuffix(before, "requirements/") {
				continue
			}
			found = append(found, text[max(0, m[0]-60):min(len(text), m[1]+20)])
		}
	}
	return found
}

// messages returns every "message" of a JSON output.
func messages(t *testing.T, out string) []string {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not JSON: %s", out)
	}
	var found []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			// the messages of log entries are what a person has written
			if s, ok := x["message"].(string); ok && x["prev"] == nil {
				found = append(found, s)
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(doc)
	return found
}

func replaceInFile(t *testing.T, path, old, repl string) {
	t.Helper()
	content := string(mustReadFile(t, path))
	if !strings.Contains(content, old) {
		t.Fatalf("%q not found in %s:\n%s", old, path, content)
	}
	mustWriteFile(t, path, []byte(strings.Replace(content, old, repl, 1)), 0o644)
}

// Checks:
// - gnykrqqtksgxgvxy:7183e00256dba98b67f4a7656e1acdca3e5a941267d74f19c6c120fbdf76d301
func TestIDsInFindingsHavePrefix(t *testing.T) {
	t.Parallel()
	file := func(r messageRepo, id, name string) string {
		return filepath.Join(r.dir, "requirements", id, name)
	}
	damages := map[string]func(t *testing.T, r messageRepo){
		"declarations": func(t *testing.T, r messageRepo) {
			replaceInFile(t, file(r, r.a, "requirement.toml"), `group = ["g"]`, `group = ["no"]`)
			replaceInFile(t, file(r, r.a, "requirement.toml"), `labels = ["l"]`, `labels = ["no"]`)
			replaceInFile(t, file(r, r.a, "requirement.toml"), `x-a = "v"`, `x-no = "v"`)
		},
		"field type": func(t *testing.T, r messageRepo) {
			replaceInFile(t, file(r, r.a, "requirement.toml"), `x-a = "v"`, `x-a = 1`)
		},
		"links": func(t *testing.T, r messageRepo) {
			// twice the same, a cycle and one to nowhere
			replaceInFile(t, file(r, r.a, "requirement.toml"), "text = \"second\"\n",
				"text = \"second\"\n\n[[link]]\ntype = \"refines\"\ntarget = \""+r.b+"\"\n"+
					"\n[[link]]\ntype = \"refines\"\ntarget = \""+r.b+"\"\n"+
					"\n[[link]]\ntype = \"depends-on\"\ntarget = \"gggggggggggggggg\"\n")
		},
		"index": func(t *testing.T, r messageRepo) {
			index := filepath.Join(r.dir, "shall.index")
			var lines []string
			for _, line := range strings.Split(strings.TrimSpace(string(mustReadFile(t, index))), "\n") {
				switch {
				case strings.HasPrefix(line, r.a):
					lines = append(lines, r.a+" "+strings.Repeat("0", 64))
				case !strings.HasPrefix(line, r.b):
					lines = append(lines, line)
				}
			}
			mustWriteFile(t, index, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
			mustRemoveAll(t, filepath.Join(r.dir, "requirements", r.d))
		},
		"log": func(t *testing.T, r messageRepo) {
			replaceInFile(t, file(r, r.b, "log.toml"), `message = "m"`, `message = "other"`)
			replaceInFile(t, file(r, r.b, "requirement.toml"), "target = \""+r.a, "target = \""+r.c)
			replaceInFile(t, file(r, r.d, "log.toml"), `link-add = ["refines `+r.c+`"]`,
				`link-remove = ["refines `+r.c+`"]`)
		},
		"files": func(t *testing.T, r messageRepo) {
			mustRemoveAll(t, file(r, r.a, "versions"))
			mustRemove(t, file(r, r.b, "log.toml"))
			replaceInFile(t, file(r, r.c, "requirement.toml"), `id = "`+r.c, `id = "`+r.d)
			mustWriteFile(t, file(r, r.d, "stray"), nil, 0o644)
		},
		"snapshot": func(t *testing.T, r messageRepo) {
			mustRemoveAll(t, filepath.Join(r.dir, "requirements", r.a))
			replaceInFile(t, file(r, r.b, "log.toml"), `id = "`, `id = "0`)
		},
		"history": func(t *testing.T, r messageRepo) {
			mustRemoveAll(t, filepath.Join(r.dir, "requirements", r.a))
			log := string(mustReadFile(t, file(r, r.b, "log.toml")))
			mustWriteFile(t, file(r, r.b, "log.toml"), []byte(log[:strings.LastIndex(log, "\n[[entry]]")]), 0o644)
			mustGit(t, r.dir, "commit", "-qam", "damage", "--no-verify")
		},
	}
	for name, damage := range damages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := setupMessageRepo(t)
			damage(t, r)
			for _, args := range [][]string{
				{"check", "--history"},
				{"show", r.a},
				{"show", r.b},
				{"list"},
				{"modify", r.c, "--text", "x", "-m", "m"},
				{"diff", "--since-snapshot", "s"},
			} {
				_, out, _ := runCLI(t, r.dir, "", append(args, "--json")...)
				for _, m := range messages(t, out) {
					if found := r.bare(m); found != nil {
						t.Errorf("shall %v --json: bare ID in %q", args, m)
					}
				}
				_, text, errText := runCLI(t, r.dir, "", args...)
				if found := r.bare(text + errText); found != nil {
					t.Errorf("shall %v: bare ID in %q", args, found)
				}
			}
		})
	}
}

// Checks:
// - gnykrqqtksgxgvxy:7183e00256dba98b67f4a7656e1acdca3e5a941267d74f19c6c120fbdf76d301
func TestIDsInCommandErrorsHavePrefix(t *testing.T) {
	t.Parallel()
	r := setupMessageRepo(t)
	batch := "unlink " + r.a + " refines " + r.b + "\n"
	for _, args := range [][]string{
		{"link", r.a, "refines", r.b, "-m", "m"},
		{"unlink", r.a, "refines", r.b, "-m", "m"},
		{"detach", r.a, "nothing", "-m", "m"},
		{"show", r.a, "--attachment", "nothing"},
		{"show", r.a, "--version", "gggg"},
		{"group", "remove", "g"},
		{"label", "remove", "l"},
		{"field", "remove", "x-a"},
		{"modify", r.a + ":" + strings.Repeat("0", 64), "--text", "x", "-m", "m"},
		{"plumbing", "apply", "-m", "m"},
	} {
		code, out, _ := runCLI(t, r.dir, batch, append(args, "--json")...)
		if code == 0 {
			continue
		}
		for _, m := range messages(t, out) {
			// what was typed comes back as typed, the own IDs of a message do not
			m = strings.ReplaceAll(m, `"`+r.a, `"`)
			if found := r.bare(m); found != nil {
				t.Errorf("shall %v: bare ID in %q", args, m)
			}
		}
	}
}
