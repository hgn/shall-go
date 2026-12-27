package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Run executes git with the given args in dir and returns stdout.
func Run(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.String(), fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), msg, err)
		}
		return stdout.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.String(), nil
}

// RunBytes executes git and returns raw stdout bytes.
func RunBytes(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), msg, err)
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// FindRepoRoot returns the top-level working tree directory and git-common-dir for dir.
func FindRepoRoot(dir string) (topLevel string, gitCommonDir string, err error) {
	out, err := Run(dir, nil, "rev-parse", "--show-toplevel", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
	if len(lines) < 2 {
		return "", "", errors.New("unexpected git rev-parse output")
	}
	top := lines[0]
	common := lines[1]
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	common = filepath.Clean(common)
	return top, common, nil
}

// ObjectFormat returns "sha1" or "sha256" for the repository.
func ObjectFormat(dir string) (string, error) {
	out, err := Run(dir, nil, "rev-parse", "--show-object-format")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// HasCommits returns true if HEAD points to a valid commit.
func HasCommits(dir string) bool {
	_, err := Run(dir, nil, "rev-parse", "--verify", "HEAD")
	return err == nil
}

// HeadCommit returns the full commit hash of HEAD.
func HeadCommit(dir string) (string, error) {
	out, err := Run(dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// CurrentBranch returns the short name of the checked-out branch, or "" if detached.
func CurrentBranch(dir string) (string, error) {
	out, err := Run(dir, nil, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(out), nil
}

// Author returns "Name <email>" from Git configuration (or env).
// Ref: d965e7e9-d850-48d6-83e5-d9161f90d32f, a8844cd7-d0ce-45b3-8b24-e57a70a34256
func Author(dir string) (string, error) {
	name := os.Getenv("GIT_AUTHOR_NAME")
	if name == "" {
		out, err := Run(dir, nil, "config", "user.name")
		if err == nil {
			name = strings.TrimSpace(out)
		}
	}
	email := os.Getenv("GIT_AUTHOR_EMAIL")
	if email == "" {
		out, err := Run(dir, nil, "config", "user.email")
		if err == nil {
			email = strings.TrimSpace(out)
		}
	}
	if name == "" || email == "" {
		return "", errors.New("git user.name and user.email must be configured")
	}
	return fmt.Sprintf("%s <%s>", name, email), nil
}

// AuthorDate returns the author date Git would use (honoring GIT_AUTHOR_DATE if set),
// truncated to whole seconds in UTC.
// Ref: 5e657f5b-ce78-4418-b224-18eecc9f5ff8:870e8560f4366ac28aaf2384402e270ebf8960eda00203c63f123f3531bf21b5
func AuthorDate() (time.Time, error) {
	raw := strings.TrimSpace(os.Getenv("GIT_AUTHOR_DATE"))
	if raw == "" {
		return time.Now().UTC().Truncate(time.Second), nil
	}
	if strings.HasPrefix(raw, "@") {
		fields := strings.Fields(raw[1:])
		if len(fields) >= 1 {
			if sec, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
				return time.Unix(sec, 0).UTC(), nil
			}
		}
	}
	// Unix timestamp + optional tz: "1700000000 +0000"
	if fields := strings.Fields(raw); len(fields) >= 1 {
		if sec, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
			return time.Unix(sec, 0).UTC(), nil
		}
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05 -0700",
		time.RFC1123Z,
		time.RFC1123,
		"Mon Jan 2 15:04:05 2006 -0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC().Truncate(time.Second), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid GIT_AUTHOR_DATE %q", raw)
}

// ShallPaths are the top-level paths owned by Shall.
// Ref: 53fe741f-0b23-44f5-945b-b5911c92c5df
var ShallPaths = []string{"shall.toml", "shall.index", ".gitattributes", "requirements", "snapshots", "terms"}

// ShallUncommittedFiles returns relative paths of Shall files that have uncommitted
// changes (staged, unstaged, or untracked).
// Ref: a5e5de60-0353-4af5-8131-2b9a902f86e3
func ShallUncommittedFiles(dir string) ([]string, error) {
	args := append([]string{"status", "--porcelain=v1", "-z", "-uall", "--"}, ShallPaths...)
	out, err := RunBytes(dir, nil, args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	var files []string
	parts := bytes.Split(out, []byte{0})
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if len(p) < 4 {
			continue
		}
		xy := string(p[:2])
		path := string(p[3:])
		files = append(files, path)
		// Renames/copies in -z format have a second NUL-terminated path
		if xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C' {
			i++
		}
	}
	return files, nil
}

// StageAndCommit stages all Shall files and creates a Git commit containing ONLY Shall files,
// leaving staged, unstaged, and untracked non-Shall files untouched (9f2b2a26).
// Returns the new commit hash.
func StageAndCommit(dir, message string, date time.Time) (string, error) {
	// Collect Shall paths that exist in the working tree or are tracked in HEAD/index
	var commitPaths []string
	hasHead := HasCommits(dir)
	for _, p := range ShallPaths {
		full := filepath.Join(dir, p)
		_, statErr := os.Stat(full)
		if statErr == nil {
			if _, err := Run(dir, nil, "add", "-A", "--", p); err != nil {
				return "", err
			}
			commitPaths = append(commitPaths, p)
			continue
		}
		// Might have been deleted from working tree (e.g. recover)
		if hasHead {
			if lsOut, err := Run(dir, nil, "ls-tree", "HEAD", "--", p); err == nil && strings.TrimSpace(lsOut) != "" {
				_, _ = Run(dir, nil, "add", "-A", "--", p)
				commitPaths = append(commitPaths, p)
			}
		}
	}
	dateStr := date.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	env := []string{
		"SHALL_COMMIT=1",
		"GIT_AUTHOR_DATE=" + dateStr,
		"GIT_COMMITTER_DATE=" + dateStr,
	}
	args := append([]string{"commit", "--only", "-m", message, "--"}, commitPaths...)
	if _, err := Run(dir, env, args...); err != nil {
		return "", err
	}
	return HeadCommit(dir)
}

// SyncNeededInfo holds unsent and unmerged commit counts relative to origin.
type SyncNeededInfo struct {
	Unsent   int `json:"unsent"`
	Unmerged int `json:"unmerged"`
}

// SyncNeeded computes unsent and unmerged commit counts against origin without network access.
// Returns nil if there is no origin or nothing is unsent/unmerged.
// Ref: d9edeeb6-607b-46af-a40e-c1b3986fdaa5, e5396f2a-b85c-4733-b351-dfa12376a9de, 777a5caa-4e5a-4d5b-a7fc-f65d65427067:156123d2e8a7227363d02780e0a71fb9c3f02ef0b3ee40d5d78bd99c9402a0e4
func SyncNeeded(dir string) *SyncNeededInfo {
	if _, err := Run(dir, nil, "remote", "get-url", "origin"); err != nil {
		return nil
	}
	branch, err := CurrentBranch(dir)
	if err != nil || branch == "" {
		return nil
	}
	if !HasCommits(dir) {
		return nil
	}

	// 777a5caa: count as unsent only commits that are in no fetched branch of origin
	unsent := 0
	if out, err := Run(dir, nil, "rev-list", "--count", "HEAD", "--not", "--remotes=origin"); err == nil {
		unsent, _ = strconv.Atoi(strings.TrimSpace(out))
	}

	unmerged := 0
	remoteRef := "refs/remotes/origin/" + branch
	if _, err := Run(dir, nil, "rev-parse", "--verify", remoteRef); err == nil {
		if out, err := Run(dir, nil, "rev-list", "--count", "HEAD.."+remoteRef); err == nil {
			unmerged, _ = strconv.Atoi(strings.TrimSpace(out))
		}
	}

	if unsent == 0 && unmerged == 0 {
		return nil
	}
	return &SyncNeededInfo{Unsent: unsent, Unmerged: unmerged}
}

// IsHexCommitPrefix returns true if s is a valid full or shortened lowercase hex commit ID (4..64 hex chars).
// Ref: 6c424574-2fa8-413f-99dd-69c2ebdfe540
func IsHexCommitPrefix(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ResolveCommitID resolves a commit given on the command line strictly by its (possibly shortened) hex ID.
// Refuses HEAD~3, tags, branch names, etc. (6c424574).
func ResolveCommitID(dir, ref string) (string, error) {
	if !IsHexCommitPrefix(ref) {
		return "", fmt.Errorf("invalid commit ID %q: must be a hexadecimal commit ID (not a branch, tag, or expression)", ref)
	}
	out, err := Run(dir, nil, "--no-replace-objects", "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("unknown commit %q", ref)
	}
	full := strings.TrimSpace(out)
	if !strings.HasPrefix(full, ref) {
		return "", fmt.Errorf("invalid commit ID %q: resolved commit %s does not match prefix", ref, full)
	}
	return full, nil
}

// ResolveBranchCommit resolves a branch name against local branches (refs/heads/<name>)
// and origin's last-fetched branches (refs/remotes/origin/<name>).
// Fails and lists both if they exist with different commits (6ab403c0).
func ResolveBranchCommit(dir, name string) (string, error) {
	if name == "" {
		return "", errors.New("branch name must not be empty")
	}
	type match struct {
		ref    string
		commit string
	}
	var matches []match
	checkRef := func(ref string) {
		if out, err := Run(dir, nil, "--no-replace-objects", "rev-parse", "--verify", ref); err == nil {
			matches = append(matches, match{ref: ref, commit: strings.TrimSpace(out)})
		}
	}
	// 6ab403c0: with "origin/" prefix, only the branch of origin is meant
	if strings.HasPrefix(name, "origin/") {
		checkRef("refs/remotes/" + name)
	} else {
		checkRef("refs/heads/" + name)
		checkRef("refs/remotes/origin/" + name)
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("unknown branch %q", name)
	}
	if len(matches) == 1 {
		return matches[0].commit, nil
	}
	// Multiple matches: OK only if they point to the same commit
	first := matches[0].commit
	allSame := true
	for _, m := range matches[1:] {
		if m.commit != first {
			allSame = false
			break
		}
	}
	if allSame {
		return first, nil
	}
	var desc []string
	for _, m := range matches {
		desc = append(desc, fmt.Sprintf("%s (%s)", m.ref, m.commit))
	}
	return "", fmt.Errorf("ambiguous branch %q matches different commits: %s", name, strings.Join(desc, ", "))
}

// IsAncestor returns true if ancestor is an ancestor of descendant (or equal).
func IsAncestor(dir, ancestor, descendant string) bool {
	_, err := Run(dir, nil, "--no-replace-objects", "merge-base", "--is-ancestor", ancestor, descendant)
	return err == nil
}

const hookMarkerStart = "# BEGIN SHALL HOOK"
const hookMarkerEnd = "# END SHALL HOOK"

const hookScriptSnippet = `# BEGIN SHALL HOOK
if [ -z "${SHALL_COMMIT:-}" ]; then
  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots terms | grep -q .; then
    echo "shall: direct git commits/merges that change Shall files are not allowed; use shall instead." >&2
    exit 1
  fi
fi
# END SHALL HOOK
`

// IsSubmodule returns true if dir is inside a Git submodule.
// Ref: b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
func IsSubmodule(dir string) bool {
	out, err := Run(dir, nil, "rev-parse", "--show-superproject-working-tree")
	return err == nil && strings.TrimSpace(out) != ""
}

// knownEarlierHooks lists exact full hook files installed by earlier versions of shall (0d484b02).
var knownEarlierHooks = []string{
	"#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n",
}

// RenewHooksIfOutdated renews pre-commit and pre-merge-commit hooks ONLY if they are
// byte-for-byte identical to a hook installed by an earlier version of shall (0d484b02).
func RenewHooksIfOutdated(dir, gitCommonDir string) {
	if IsSubmodule(dir) {
		return
	}
	current := "#!/bin/sh\n" + hookScriptSnippet
	hooksDir := filepath.Join(gitCommonDir, "hooks")
	for _, name := range []string{"pre-commit", "pre-merge-commit"} {
		p := filepath.Join(hooksDir, name)
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, old := range knownEarlierHooks {
			if string(b) == old {
				_ = os.WriteFile(p, []byte(current), 0755)
				break
			}
		}
	}
}

// InstallHooks installs pre-commit and pre-merge-commit hooks while preserving existing hooks.
// Ref: b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
// Ref: dbcce224-aec9-469f-9823-eedf6fd48de6:8d89471a479da6d9450db44252e92a86165ac3e921c0c0d2e7e503c0c41d9014
func InstallHooks(gitCommonDir string) error {
	hooksDir := filepath.Join(gitCommonDir, "hooks")
	if err := os.MkdirAll(hooksDir, 0755); err != nil {
		return err
	}
	for _, name := range []string{"pre-commit", "pre-merge-commit"} {
		p := filepath.Join(hooksDir, name)
		existing, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if bytes.Contains(existing, []byte(hookMarkerStart)) {
			continue
		}
		var out bytes.Buffer
		if len(existing) == 0 {
			out.WriteString("#!/bin/sh\n")
			out.WriteString(hookScriptSnippet)
		} else {
			// Insert after shebang line if present, keeping existing hook intact
			lines := strings.SplitN(string(existing), "\n", 2)
			if strings.HasPrefix(lines[0], "#!") {
				out.WriteString(lines[0])
				out.WriteByte('\n')
				out.WriteString(hookScriptSnippet)
				if len(lines) > 1 {
					out.WriteString(lines[1])
				}
			} else {
				out.WriteString("#!/bin/sh\n")
				out.WriteString(hookScriptSnippet)
				out.Write(existing)
			}
		}
		if err := os.WriteFile(p, out.Bytes(), 0755); err != nil {
			return err
		}
	}
	return nil
}

// Editor returns the editor command Git would use for a commit message.
// Ref: 3c02b325-4583-4464-a62a-0cc0f3a3f939
func Editor(dir string) string {
	if out, err := Run(dir, nil, "var", "GIT_EDITOR"); err == nil {
		if ed := strings.TrimSpace(out); ed != "" {
			return ed
		}
	}
	for _, k := range []string{"GIT_EDITOR", "VISUAL", "EDITOR"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "vi"
}
