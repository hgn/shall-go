package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Checks:
// - kxqwynszjszjkngy:b53573aa4f3d7782464ebda0aaf68b40b806cbb3dec524137333ad8412f33dd1
// - kvqqvvrtrqgwpyxh:f8806dffae0e06a8e051d6e3526f867f7b7d84a0f53ece16d6c768556d8a9db0
// - ywmmxzhqwjyjpkyq:e5e83e5e9b3684b126ed2845e6832c274999361d7054bc7c9fb830ca8fd0da8e
// - zprxgyvhpwtnswvm:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5
func TestDamagedLog(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		damage   func(log string) string // nil removes the file
		modified bool                    // the date of the last entry can still be read
	}{
		"unknown key":    {func(log string) string { return log + "bogus = 1\n" }, true},
		"no TOML at all": {func(log string) string { return log + "][\n" }, false},
		"empty":          {func(string) string { return "" }, false},
		"no date":        {func(log string) string { return strings.Replace(log, "date =", "data =", 1) }, false},
		"missing":        {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			id := newRequirement(t, dir, "one")
			path := filepath.Join(dir, "requirements", strings.TrimPrefix(id, "req-"), "log.toml")
			var res struct {
				Requirement struct {
					Modified *string
					Omitted  []string
					Log      []any
				}
				Requirements []struct {
					Modified *string
					Omitted  []string
				}
			}
			// run returns the output, which never holds a made-up date
			run := func(args ...string) string {
				t.Helper()
				out := mustCLI(t, dir, args...)
				if strings.Contains(out, "0001-01-01") {
					t.Errorf("%v: zero date in output:\n%s", args, out)
				}
				return out
			}
			check := func(args []string, got *string, omitted []string, date string) {
				t.Helper()
				named := slices.Contains(omitted, "modified")
				switch {
				case tc.modified && (got == nil || *got != date || named):
					t.Errorf("%v: modified %v, omitted %v, want %s", args, got, omitted, date)
				case !tc.modified && (got != nil || !named):
					t.Errorf("%v: modified %v, omitted %v, want it omitted", args, got, omitted)
				}
			}
			mustUnmarshal(t, []byte(run("show", id, "--json")), &res)
			date := *res.Requirement.Modified

			if tc.damage == nil {
				mustRemove(t, path)
			} else {
				mustWriteFile(t, path, []byte(tc.damage(string(mustReadFile(t, path)))), 0o644)
			}

			for _, extra := range [][]string{nil, {"--full"}, {"--log"}} {
				args := append([]string{"show", id, "--json"}, extra...)
				res.Requirement.Modified, res.Requirement.Log = nil, nil
				mustUnmarshal(t, []byte(run(args...)), &res)
				if !slices.Contains(res.Requirement.Omitted, "log") || res.Requirement.Log != nil {
					t.Errorf("%v: omitted %v, log %v", args, res.Requirement.Omitted, res.Requirement.Log)
				}
				check(args, res.Requirement.Modified, res.Requirement.Omitted, date)
			}
			for _, args := range [][]string{{"list", "--json"}, {"list", "--full", "--json"}} {
				res.Requirements = nil
				mustUnmarshal(t, []byte(run(args...)), &res)
				check(args, res.Requirements[0].Modified, res.Requirements[0].Omitted, date)
			}

			if got := strings.Contains(run("show", id), "\nmodified:"); got != tc.modified {
				t.Errorf("show: modified line %v, want %v", got, tc.modified)
			}
			run("list")
			res.Requirements = nil
			mustUnmarshal(t, []byte(run("list", "--filter", `req.modified == ""`, "--json")), &res)
			if got := len(res.Requirements) == 0; got != tc.modified {
				t.Errorf("filter for an unknown date matched %d requirements", len(res.Requirements))
			}
			if got := strings.Contains(run("graph"), `"modified":`); got != tc.modified {
				t.Errorf("graph: modified in data %v, want %v", got, tc.modified)
			}
		})
	}
}
