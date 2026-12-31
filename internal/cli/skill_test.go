package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	skillDir     = "../../skills/shall-writing"
	agentsSkill  = ".agents/skills/shall-writing/SKILL.md"
	claudeSkill  = ".claude/skills/shall-writing/SKILL.md"
	installedAll = `{"written":[".agents/skills/shall-writing/SKILL.md",` +
		`".claude/skills/shall-writing/SKILL.md"]}` + "\n"
	installedNone = `{"written":[]}` + "\n"
)

// Checks:
// - gzwhngzvxrthhvkw:d71baa2a998952f5d0d88a34ebd0d3c4707f6ce7f9893d3552e00ad8ce007157
// - qprtwjmhhxhvyzxv:323c4b51906bef506943ffe43ae3bb0d6f9b701a8569655bccff185ec223ed4d
func TestSkillPrintsTheRules(t *testing.T) {
	t.Parallel()
	rules := string(mustReadFile(t, filepath.Join(skillDir, "rules.md")))
	for name, dir := range map[string]string{"outside": t.TempDir(), "inside": initTestRepo(t)} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := runCLI(t, dir, "", "skill")
			if code != 0 || out != rules {
				t.Fatalf("exit %d, %q, output differs from rules.md: %v", code, errOut, out != rules)
			}
		})
	}
	for _, args := range [][]string{{"skill", "--json"}, {"skill", "other"}, {"skill", "install", "a", "b"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if code, out, _ := runCLI(t, t.TempDir(), "", args...); code != 2 {
				t.Fatalf("exit %d: %s", code, out)
			}
		})
	}
}

// Checks:
// - gjmnvwygksyrsjgv:f533d88e8a0e5ebbb13bc4f1cc964dbd33da3ddecf9ee053e1836411a05a277d
// - tpxkwwwyyvprjpzm:c6a4661d45c0d3373f72659d3f8387d4950b36be36efc600543c714db88cbd56
// - ywhzhjhnjxntnmkh:794ef8560a20c70745d0ec03bd0e2f018588c701874a4cccd866446d4289d877
func TestSkillInstall(t *testing.T) {
	t.Parallel()
	want := string(mustReadFile(t, filepath.Join(skillDir, "SKILL.md")))
	install := func(t *testing.T, dir string, args ...string) (int, string) {
		t.Helper()
		code, out, _ := runCLI(t, dir, "", append([]string{"skill", "install", "--json"}, args...)...)
		return code, out
	}
	check := func(t *testing.T, dir, name, content string) {
		t.Helper()
		if got := string(mustReadFile(t, filepath.Join(dir, name))); got != content {
			t.Errorf("%s: %q", name, got)
		}
	}

	t.Run("current directory, then nothing to do", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if code, out := install(t, dir); code != 0 || out != installedAll {
			t.Fatalf("exit %d: %s", code, out)
		}
		check(t, dir, agentsSkill, want)
		check(t, dir, claudeSkill, want)
		if code, out := install(t, dir); code != 0 || out != installedNone {
			t.Fatalf("second run: exit %d: %s", code, out)
		}
		code, out, _ := runCLI(t, dir, "", "skill", "install")
		if code != 0 || out != "The skill is already installed.\n" {
			t.Fatalf("text: exit %d: %q", code, out)
		}
		if n := len(mustReadDir(t, filepath.Join(dir, filepath.Dir(agentsSkill)))); n != 1 {
			t.Errorf("%d files left, want only SKILL.md", n)
		}
	})

	t.Run("given directory, text", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		mustMkdirAll(t, filepath.Join(dir, "project"))
		code, out, errOut := runCLI(t, dir, "", "skill", "install", "project")
		if code != 0 || out != "Wrote "+agentsSkill+"\nWrote "+claudeSkill+"\n" {
			t.Fatalf("exit %d: %q %q", code, out, errOut)
		}
		check(t, filepath.Join(dir, "project"), claudeSkill, want)
	})

	t.Run("missing directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if code, out := install(t, dir, "nowhere"); code != 2 {
			t.Fatalf("exit %d: %s", code, out)
		}
		if n := len(mustReadDir(t, dir)); n != 0 {
			t.Errorf("%d entries created", n)
		}
	})

	t.Run("one differs, nothing is written", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		mustMkdirAll(t, filepath.Join(dir, filepath.Dir(claudeSkill)))
		mustWriteFile(t, filepath.Join(dir, claudeSkill), []byte("mine\n"), 0644)
		code, out := install(t, dir)
		if code != 2 || !strings.Contains(out, claudeSkill) || strings.Contains(out, agentsSkill) {
			t.Fatalf("exit %d: %s", code, out)
		}
		check(t, dir, claudeSkill, "mine\n")
		if _, err := os.Stat(filepath.Join(dir, ".agents")); !os.IsNotExist(err) {
			t.Errorf(".agents was created: %v", err)
		}
	})

	t.Run("both differ or are no file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		mustMkdirAll(t, filepath.Join(dir, agentsSkill))
		mustMkdirAll(t, filepath.Join(dir, filepath.Dir(claudeSkill)))
		mustWriteFile(t, filepath.Join(dir, claudeSkill), nil, 0644)
		code, out := install(t, dir)
		if code != 2 || !strings.Contains(out, agentsSkill) || !strings.Contains(out, claudeSkill) {
			t.Fatalf("exit %d: %s", code, out)
		}
	})

	t.Run("only the missing one", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		mustMkdirAll(t, filepath.Join(dir, filepath.Dir(agentsSkill)))
		mustWriteFile(t, filepath.Join(dir, agentsSkill), []byte(want), 0644)
		if code, out := install(t, dir); code != 0 || out != `{"written":["`+claudeSkill+"\"]}\n" {
			t.Fatalf("exit %d: %s", code, out)
		}
		check(t, dir, claudeSkill, want)
	})

	t.Run("linked directories", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		mustMkdirAll(t, filepath.Join(dir, ".claude"))
		// Windows needs the target of a link to a directory to exist
		mustMkdirAll(t, filepath.Join(dir, ".agents", "skills"))
		link := filepath.Join(dir, ".claude", "skills")
		if err := os.Symlink(filepath.Join("..", ".agents", "skills"), link); err != nil {
			t.Skipf("no symbolic links: %v", err)
		}
		if code, out := install(t, dir); code != 0 || out != `{"written":["`+agentsSkill+"\"]}\n" {
			t.Fatalf("exit %d: %s", code, out)
		}
		check(t, dir, claudeSkill, want)
	})
}

// Checks:
// - vyvvnyztvtwzrwjj:b218201f552b5c4dcb61e8c52d98c8421f88838ac5c0fabef2b3ed9b168022e6
func TestSkillFileFormat(t *testing.T) {
	t.Parallel()
	text := string(mustReadFile(t, filepath.Join(skillDir, "SKILL.md")))
	rest, ok := strings.CutPrefix(text, "---\n")
	head, body, ok2 := strings.Cut(rest, "\n---\n")
	if !ok || !ok2 {
		t.Fatal("no front matter")
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(head, "\n") {
		key, value, _ := strings.Cut(line, ": ")
		fields[key] = value
	}
	name := fields["name"]
	if name != filepath.Base(skillDir) || len(name) > 64 ||
		!regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(name) {
		t.Errorf("name %q", name)
	}
	if n := len([]rune(fields["description"])); n < 1 || n > 1024 {
		t.Errorf("description has %d characters", n)
	}
	if !strings.Contains(body, "`shall skill`") {
		t.Error("the body does not refer to shall skill")
	}
	if !slices.IsSorted(skillTargets) {
		t.Error("targets are not in ascending order")
	}
}

// Checks:
// - gzrzgnvxwsgtphhk:7b85c3159c2ac9b98d5c0faf585b0e2285bd270a07c16c7d05562d17b74a2342
// - zmnjrsmkmqhvsjnj:077690b58cb8dcb07e93d8c81feaadb0d3e553ab27f0d4fea76dabae90d210c4
// - gzvgnxqggvrvrvzt:6182cef060e693171f7314ddb1db7a010548d2bea46672c43874853475790966
func TestSkillIsNamedByPrimeAndInit(t *testing.T) {
	t.Parallel()
	_, out, _ := runCLI(t, t.TempDir(), "", "prime")
	for _, want := range []string{
		"shall prime, shall skill without install,",
		"Run shall skill before writing, changing or reviewing",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("prime lacks %q", want)
		}
	}

	const hint = "shall skill install"
	dir := t.TempDir()
	code, out, errOut := runCLI(t, dir, "", "init", "new")
	if code != 0 || strings.Count(out, hint) != 1 {
		t.Fatalf("init: exit %d: %q %q", code, out, errOut)
	}
	if code, out, _ = runCLI(t, dir, "", "init", "new"); code != 0 || strings.Contains(out, hint) {
		t.Fatalf("init again: exit %d: %q", code, out)
	}
	if code, out, _ = runCLI(t, dir, "", "init", "json", "--json"); code != 0 || strings.Contains(out, hint) {
		t.Fatalf("init --json: exit %d: %q", code, out)
	}
}
