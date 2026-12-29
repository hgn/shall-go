package cli

import (
	"strings"
	"testing"
)

// Checks:
// - wyspqxmrqqkkntqx:d2ada4d1a86b4845d618d03ad2d8cc5b13b3b910bd7fe419d391340bd24df864
func TestTermShowTextOfARemovedTerm(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	mustCLI(t, dir, "term", "add", "flux capacitor", "--abbreviation", "FC",
		"--description", "Stores the flux.", "-m", "coined here")
	mustCLI(t, dir, "term", "remove", "flux capacitor", "-m", "no longer built")

	values := []string{"flux capacitor", "FC", "removed", "Stores the flux."}
	history := []string{"coined here", "no longer built"}
	for name, withLog := range map[string]bool{"without log": false, "with log": true} {
		t.Run(name, func(t *testing.T) {
			args := []string{"term", "show", "flux capacitor"}
			if withLog {
				args = append(args, "--log")
			}
			out := mustCLI(t, dir, args...)
			for _, want := range values {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
			for _, message := range history {
				if strings.Contains(out, message) != withLog {
					t.Errorf("log message %q, want present=%v:\n%s", message, withLog, out)
				}
			}
		})
	}
}
