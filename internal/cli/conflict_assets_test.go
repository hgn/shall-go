package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
)

// Both sides of a decided conflict bring stored versions and attachments that only they have.
// Losing one of them would break old anchors for good, so every such file has to survive as is.
//
// Checks:
// - hyxwyywxpsvtpyrw:66fc905cf0ef69e071aa8fd72ddc43155aeab645b80c829ee59aeefa54cdd8e8
// - pxvmjxzhmskxhpxm:d6a88de2720406ab2af3090ee9b77fc91a824b469185a8375cb5d946367cd5dc
// - qwtngkxwrxqzngmx:79acc3a1160495d7246ef65b9d90c41d802e920b18c5377fabd10319e673b581
// - jmnxkjzjjjgmhxtw:eadfc7366c1f9c476764deb5d0e91861429bc26f560ad85b1cc3cc5d6abb71e4
// - vsjwkmmtxthjymxx:f068c4369f71a88f72ccc56556c9a4af403a96e5b20f2d6bc814e288342c4bf5
func TestDecidedConflictKeepsTheFilesOfBothSides(t *testing.T) {
	t.Parallel()
	for _, decision := range []string{"--mine", "--theirs"} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			files := t.TempDir()
			var res struct{ Changed []struct{ ID string } }
			added := mustCLI(t, dir, "new", "--text", "base", "-m", "add", "--json")
			mustUnmarshal(t, []byte(added), &res)
			id := res.Changed[0].ID
			reqDir := "requirements/" + core.StripReqIDPrefix(id)
			attach := func(name string, flags ...string) {
				path := filepath.Join(files, name+".txt")
				mustWriteFile(t, path, []byte("bytes of "+name+"\n"), 0644)
				args := []string{"attach", id, path, "--description", name, "-m", name}
				args = append(args, flags...)
				mustCLI(t, dir, args...)
			}
			currentVersion := func() string {
				var show struct{ Requirement struct{ Version string } }
				out := mustCLI(t, dir, "show", id, "--json")
				mustUnmarshal(t, []byte(out), &show)
				return show.Requirement.Version
			}

			ours := mustCurrentBranch(t, dir)
			mustCLI(t, dir, "plumbing", "branch", "other")
			// named only by the log and by an old version of this side
			attach("theirs-old", "--content")
			theirsOld := currentVersion()
			mustCLI(t, dir, "detach", id, "theirs-old", "-m", "drop")
			attach("theirs-picture")
			mustCLI(t, dir, "modify", id, "--text", "theirs", "-m", "theirs")
			theirs := currentVersion()
			theirsTip := mustHeadCommit(t, dir)

			mustCLI(t, dir, "plumbing", "branch", ours)
			attach("ours-binding", "--content")
			mustCLI(t, dir, "modify", id, "--text", "ours", "-m", "ours")
			oursVersion := currentVersion()
			oursTip := mustHeadCommit(t, dir)

			mustCLI(t, dir, "plumbing", "merge", "other", decision, id, "-m", "decided")

			merged := treeFiles(t, dir, "HEAD", reqDir)
			for side, tip := range map[string]string{"ours": oursTip, "theirs": theirsTip} {
				for path, blob := range treeFiles(t, dir, tip, reqDir) {
					stored := strings.Contains(path, "/versions/") ||
						strings.Contains(path, "/attachments/")
					if stored && merged[path] != blob {
						t.Errorf("%s file %s: got blob %q, want %q", side, path, merged[path], blob)
					}
				}
			}
			// old anchors of both sides still lead to their text and attachments
			for _, a := range []struct{ version, text, attachment string }{
				{theirsOld, "base", "theirs-old"},
				{theirs, "theirs", ""},
				{oursVersion, "ours", "ours-binding"},
			} {
				anchor := id + ":" + a.version
				out := mustCLI(t, dir, "show", anchor, "--json")
				if !strings.Contains(out, `"text":"`+a.text+`"`) {
					t.Errorf("show %s: want text %q: %s", anchor, a.text, out)
				}
				if a.attachment == "" {
					continue
				}
				got := mustCLI(t, dir, "show", anchor, "--attachment", a.attachment)
				if want := "bytes of " + a.attachment + "\n"; got != want {
					t.Errorf("attachment %s of %s: got %q, want %q",
						a.attachment, anchor, got, want)
				}
			}
			mustCLI(t, dir, "check", "--history")
		})
	}
}

// treeFiles maps each file below path in a commit to its blob.
func treeFiles(t *testing.T, dir, commit, path string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, line := range strings.Split(mustGit(t, dir, "ls-tree", "-r", commit, "--", path), "\n") {
		meta, name, ok := strings.Cut(line, "\t")
		if ok {
			files[name] = strings.Fields(meta)[2]
		}
	}
	return files
}
