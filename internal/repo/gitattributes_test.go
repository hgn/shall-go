package repo

import "testing"

// Checks:
// - swmqpkkrygqyrpyz:d0f0f96473a05da915cdbf2f8a5f7eb17813a3714da75f90f88f082f69847f4a
func TestMergeLines(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, ours, theirs, want string }{
		{"nothing new", "a\nb\n", "b\na\n", "a\nb\n"},
		{"added in their order", "a\nb\n", "a\nz\nb\ny\n", "a\nb\nz\ny\n"},
		{"ours without final newline", "a", "b\n", "a\nb\n"},
		{"theirs without final newline", "a\n", "a\nb", "a\nb\n"},
		{"a line that both have stays as often as here", "a\n", "a\na\n", "a\n"},
		{"empty theirs", "a\n", "", "a\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := string(mergeLines([]byte(tc.ours), []byte(tc.theirs))); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
