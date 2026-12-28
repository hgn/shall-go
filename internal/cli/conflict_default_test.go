package cli

import (
	"strings"
	"testing"
)

// Checks:
// - xjpqgxnzhwspqvsr:1f3e774a4db4082fb7ac185bc573eedc2667b1a22626133d422729f89a85d089
func TestOneSideSetAFieldWithDefault(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		decision []string
		// who sets the field, the other side changes the rationale
		fieldBy string
		want    string
	}{
		"theirs without the field": {[]string{"--theirs"}, "ours", `"x-cost":0`},
		"mine without the field":   {[]string{"--mine"}, "theirs", `"x-cost":0`},
		"theirs with the field":    {[]string{"--theirs"}, "theirs", `"x-cost":7`},
		"mine with the field":      {[]string{"--mine"}, "ours", `"x-cost":7`},
		// an override that equals the default is no change of the chosen side
		"theirs, override": {[]string{"--x-cost", "0", "--theirs"}, "ours", `"x-cost":0`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			var res struct{ Changed []struct{ ID string } }
			mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", "one", "-m", "add", "--json")), &res)
			id := res.Changed[0].ID
			mustCLI(t, dir, "field", "add", "x-cost", "--type", "integer", "--default", "0")
			ours := mustCurrentBranch(t, dir)
			change := func(side string) {
				if side == tc.fieldBy {
					mustCLI(t, dir, "modify", id, "--x-cost", "7", "-m", side)
				} else {
					mustCLI(t, dir, "modify", id, "--rationale", side, "-m", side)
				}
			}
			mustCLI(t, dir, "plumbing", "branch", "other")
			change("theirs")
			mustCLI(t, dir, "plumbing", "branch", ours)
			change("ours")

			args := append([]string{"plumbing", "merge", "other"}, tc.decision...)
			mustCLI(t, dir, append(args, id, "-m", "decided")...)

			show := mustCLI(t, dir, "show", id, "--full", "--json")
			if !strings.Contains(show, tc.want) {
				t.Errorf("expected %s: %s", tc.want, show)
			}
			mustCLI(t, dir, "check", "--history")
		})
	}
}
