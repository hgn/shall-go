package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Checks:
// - kxqwynszjszjkngy:b53573aa4f3d7782464ebda0aaf68b40b806cbb3dec524137333ad8412f33dd1
// - kvqqvvrtrqgwpyxh:61f0a4955e2c75452fb197784d85db8e94ed3c65badd830f439a2305941df894
func TestDamagedLog(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		damage   func(log string) string
		modified bool // the date of the last entry can still be read
	}{
		"unknown key":    {func(log string) string { return log + "bogus = 1\n" }, true},
		"no TOML at all": {func(log string) string { return log + "][\n" }, false},
		"empty":          {func(string) string { return "" }, false},
		"no date":        {func(log string) string { return strings.Replace(log, "date =", "data =", 1) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			id := newRequirement(t, dir, "one")
			var res struct {
				Requirement struct {
					Modified string
					Omitted  []string
					Log      []any
				}
			}
			show := func(args ...string) {
				t.Helper()
				out := mustCLI(t, dir, append([]string{"show", id, "--json"}, args...)...)
				res.Requirement.Log = nil
				mustUnmarshal(t, []byte(out), &res)
			}
			show()
			date := res.Requirement.Modified
			path := filepath.Join(dir, "requirements", strings.TrimPrefix(id, "req-"), "log.toml")
			mustWriteFile(t, path, []byte(tc.damage(string(mustReadFile(t, path)))), 0o644)

			for _, args := range [][]string{{}, {"--full"}, {"--log"}} {
				show(args...)
				if !slices.Contains(res.Requirement.Omitted, "log") || res.Requirement.Log != nil {
					t.Errorf("show %v: omitted %v, log %v", args, res.Requirement.Omitted, res.Requirement.Log)
				}
				if tc.modified && res.Requirement.Modified != date {
					t.Errorf("show %v: modified %s, want %s", args, res.Requirement.Modified, date)
				}
			}
		})
	}
}
