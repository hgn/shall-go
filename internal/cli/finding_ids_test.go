package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type findingsOutput struct {
	Errors, Notices []struct {
		Code string
		IDs  []string
	}
}

func findingIDs(t *testing.T, dir, code string, args ...string) []string {
	t.Helper()
	_, out, _ := runCLI(t, dir, "", args...)
	var res findingsOutput
	mustUnmarshal(t, []byte(out), &res)
	for _, f := range slices.Concat(res.Errors, res.Notices) {
		if f.Code == code {
			return f.IDs
		}
	}
	t.Fatalf("no %s in %s", code, out)
	return nil
}

// Checks:
// - sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377
// - qjqhjyzkxtpnjhrw:44a585590b20a16d2b697af151d06e120e394769f76808d8c3e3886a143783e8
func TestIndexFindingsNameRequirements(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	ids := []string{newRequirement(t, dir, "one"), newRequirement(t, dir, "two")}
	slices.Sort(ids)
	index := filepath.Join(dir, "shall.index")
	lines := strings.SplitAfter(string(mustReadFile(t, index)), "\n")
	a, b := lines[0], lines[1]
	bare := func(id string) string { return strings.TrimPrefix(id, "req-") }
	for name, tc := range map[string]struct {
		index string
		want  []string
	}{
		"wrong order":      {b + a, ids},
		"listed twice":     {a + a + b, ids[:1]},
		"bad head":         {a + bare(ids[1]) + " nothex\n", ids[1:]},
		"no newline":       {a + strings.TrimSuffix(b, "\n"), ids[1:]},
		"further fields":   {bare(ids[0]) + " x y\n" + b, ids[:1]},
		"no index at all":  {"", ids},
		"one line missing": {a, ids[1:]},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.index == "" {
				mustRemove(t, index)
			} else {
				mustWriteFile(t, index, []byte(tc.index), 0o644)
			}
			if got := findingIDs(t, dir, "index", "check", "--json"); !slices.Equal(got, tc.want) {
				t.Errorf("check names %v, want %v", got, tc.want)
			}
			// gyyyhjxk: what is output is output with its errors
			if got := findingIDs(t, dir, "index", "list", "--json"); !slices.Equal(got, tc.want) {
				t.Errorf("list names %v, want %v", got, tc.want)
			}
		})
	}
}

// Checks:
// - sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377
// - qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e
func TestRepairedHistoryNamesRequirements(t *testing.T) {
	t.Parallel()
	zero := strings.Repeat("0", 64)
	for name, tc := range map[string]struct {
		forge func(a, b string) string
		both  bool
	}{
		"line missing": {func(a, _ string) string { return a }, false},
		"wrong order":  {func(a, b string) string { return b + a }, true},
		"wrong head":   {func(a, b string) string { return a + b[:17] + zero + "\n" }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			ids := []string{newRequirement(t, dir, "one"), newRequirement(t, dir, "two")}
			slices.Sort(ids)
			index := filepath.Join(dir, "shall.index")
			lines := strings.SplitAfter(string(mustReadFile(t, index)), "\n")
			mustWriteFile(t, index, []byte(tc.forge(lines[0], lines[1])), 0o644)
			mustGit(t, dir, "commit", "-q", "--no-verify", "-a", "-m", "forged")
			mustGit(t, dir, "revert", "--no-edit", "HEAD")
			want := ids[1:]
			if tc.both {
				want = ids
			}
			got := findingIDs(t, dir, "history-repaired", "check", "--history", "--json")
			if !slices.Equal(got, want) {
				t.Errorf("notice names %v, want %v", got, want)
			}
		})
	}
}
