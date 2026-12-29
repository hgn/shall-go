package gitx

import (
	"bytes"
	"context"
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
	return RunContext(context.Background(), dir, env, args...)
}

// RunContext executes git in the foreground process group so SSH, GPG, and hooks
// can access /dev/tty and Ctrl-C immediately interrupts network commands.
func RunContext(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	return runGitContext(ctx, dir, env, false, args...)
}

// RunProtected executes a purely local, non-hook, non-GPG git command in its own
// process group (Setpgid: true) so terminal Ctrl-C cannot kill it mid-index-write
// and leave .git/index.lock or half-staged files behind (gknnrshnyqtjqqkp).
func RunProtected(dir string, env []string, args ...string) (string, error) {
	return RunProtectedContext(context.Background(), dir, env, args...)
}

// RunProtectedContext executes a protected local git command with the given context.
func RunProtectedContext(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	return runGitContext(ctx, dir, env, true, args...)
}

func runGitContext(ctx context.Context, dir string, env []string, protected bool, args ...string) (string, error) {
	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-c", "core.autocrlf=false")
	fullArgs = append(fullArgs, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	if protected {
		setProtectedProcAttr(cmd)
	}
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = childEnv(env)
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
	return RunBytesContext(context.Background(), dir, env, args...)
}

// RunBytesContext executes git with the given context and returns raw stdout bytes.
func RunBytesContext(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = childEnv(env)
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

// GitDir returns the Git directory of a worktree, which every worktree has for itself.
func GitDir(workTree string) (string, error) {
	// the usual case does not need to ask Git
	dotGit := filepath.Join(workTree, ".git")
	if fi, err := os.Stat(dotGit); err == nil && fi.IsDir() {
		return dotGit, nil
	}
	out, err := Run(workTree, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimRight(out, "\r\n")), nil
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
// Ref: xspnyqysxrngrxpk, trrmmwxqxgwynvkv
func Author(dir string) (string, error) {
	name := os.Getenv("GIT_AUTHOR_NAME")
	email := os.Getenv("GIT_AUTHOR_EMAIL")
	if name == "" && email == "" {
		if out, err := Run(dir, nil, "config", "--get-regexp", `^user\.(name|email)$`); err == nil {
			for _, line := range strings.Split(out, "\n") {
				if val, ok := strings.CutPrefix(line, "user.name "); ok {
					name = strings.TrimSpace(val)
				} else if val, ok := strings.CutPrefix(line, "user.email "); ok {
					email = strings.TrimSpace(val)
				}
			}
		}
	} else {
		if name == "" {
			if out, err := Run(dir, nil, "config", "user.name"); err == nil {
				name = strings.TrimSpace(out)
			}
		}
		if email == "" {
			if out, err := Run(dir, nil, "config", "user.email"); err == nil {
				email = strings.TrimSpace(out)
			}
		}
	}
	if name == "" || email == "" {
		return "", errors.New("git user.name and user.email must be configured")
	}
	return fmt.Sprintf("%s <%s>", name, email), nil
}

// AuthorDate returns the author date Git would use (honoring GIT_AUTHOR_DATE if set),
// truncated to whole seconds in UTC.
// Ref: nypnqznvwyqrmhrj:870e8560f4366ac28aaf2384402e270ebf8960eda00203c63f123f3531bf21b5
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
// Ref: nkzyqmhzgvjkmznm
var ShallPaths = []string{"shall.toml", "shall.index", ".gitattributes", "requirements", "snapshots", "terms"}

// ShallUncommittedFiles returns relative paths of Shall files that have uncommitted
// changes (staged, unstaged, or untracked).
// Ref: tnynxypggknktznh
func ShallUncommittedFiles(dir string) ([]string, error) {
	args := append([]string{"status", "--porcelain=v1", "-z", "-uall", "--"}, ShallPaths...)
	out, err := RunBytes(dir, []string{"GIT_OPTIONAL_LOCKS=0"}, args...)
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

// RollbackShallFiles reverts all staged, unstaged, and untracked changes to Shall files
// without touching non-Shall files, and returns any error encountered.
// Ref: gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func RollbackShallFiles(dir string) error {
	_, headErr := RunProtected(dir, nil, "rev-parse", "--verify", "HEAD")
	hasHead := headErr == nil
	inHead, err := shallPathsInHead(dir, hasHead)
	if err != nil {
		return err
	}
	var errs []string
	for _, p := range ShallPaths {
		errs = append(errs, rollbackShallPath(dir, p, hasHead, inHead[p])...)
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func shallPathsInHead(dir string, hasHead bool) (map[string]bool, error) {
	inHead := map[string]bool{}
	if !hasHead {
		return inHead, nil
	}
	args := append([]string{"ls-tree", "--name-only", "HEAD", "--"}, ShallPaths...)
	out, err := RunProtected(dir, nil, args...)
	if err != nil {
		return nil, fmt.Errorf("rollback inspect HEAD: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "" {
			inHead[line] = true
		}
	}
	return inHead, nil
}

func rollbackShallPath(dir, p string, hasHead, trackedInHead bool) []string {
	var errs []string
	if hasHead {
		if _, err := RunProtected(dir, nil, "reset", "-q", "HEAD", "--", p); err != nil {
			errs = append(errs, err.Error())
		}
		if trackedInHead {
			if _, err := RunProtected(dir, nil, "checkout", "HEAD", "--", p); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if _, err := RunProtected(dir, nil, "clean", "-fdq", "--", p); err != nil {
			errs = append(errs, err.Error())
		}
		return errs
	}
	if _, err := RunProtected(dir, nil, "rm", "-rf", "--cached", "--ignore-unmatch", "--", p); err != nil {
		errs = append(errs, err.Error())
	}
	if err := os.RemoveAll(filepath.Join(dir, p)); err != nil {
		errs = append(errs, err.Error())
	}
	return errs
}

// StageAndCommit stages all Shall files and creates a Git commit containing ONLY Shall files,
// leaving staged, unstaged, and untracked non-Shall files untouched.
// Returns the new commit hash.
func StageAndCommit(dir, message string, date time.Time) (string, error) {
	if IsInterrupted() {
		return "", ErrInterrupted
	}
	// Collect Shall paths that exist in the working tree or are tracked in HEAD.
	var commitPaths []string
	var missing []string
	for _, p := range ShallPaths {
		full := filepath.Join(dir, p)
		if _, statErr := os.Stat(full); statErr == nil {
			commitPaths = append(commitPaths, p)
		} else {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		lsArgs := append([]string{"ls-tree", "--name-only", "HEAD", "--"}, missing...)
		if lsOut, err := RunProtected(dir, nil, lsArgs...); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(lsOut), "\n") {
				if line != "" {
					commitPaths = append(commitPaths, line)
				}
			}
		}
	}
	if IsInterrupted() {
		return "", ErrInterrupted
	}
	if len(commitPaths) > 0 {
		addArgs := append([]string{"add", "-A", "--"}, commitPaths...)
		if _, err := RunProtected(dir, nil, addArgs...); err != nil {
			return "", err
		}
	}
	if IsInterrupted() {
		return "", ErrInterrupted
	}
	dateStr := date.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	env := []string{
		"SHALL_COMMIT=1",
		"GIT_AUTHOR_DATE=" + dateStr,
		"GIT_COMMITTER_DATE=" + dateStr,
	}
	args := append([]string{"commit", "--only", "-m", message, "--"}, commitPaths...)
	if commitNeedsTerminal(dir) {
		if _, err := Run(dir, env, args...); err != nil {
			return "", err
		}
	} else {
		if _, err := RunProtected(dir, env, args...); err != nil {
			return "", err
		}
	}
	out, err := RunProtected(dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// commitNeedsTerminal returns true if git commit may need /dev/tty (GPG signing
// enabled or a non-Shall commit hook is installed). Otherwise git commit can run
// protected from terminal SIGINT so Ctrl-C never leaves .git/HEAD.lock behind.
func commitNeedsTerminal(dir string) bool {
	if out, err := RunProtected(dir, nil, "config", "--bool", "commit.gpgsign"); err == nil && strings.TrimSpace(out) == "true" {
		return true
	}
	commonOut, err := RunProtected(dir, nil, "rev-parse", "--git-common-dir")
	if err != nil {
		return false
	}
	common := strings.TrimSpace(commonOut)
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	hooksDir := filepath.Join(common, "hooks")
	currentHook := "#!/bin/sh\n" + hookScriptSnippet
	for _, name := range []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit"} {
		p := filepath.Join(hooksDir, name)
		info, statErr := os.Stat(p)
		if statErr != nil || info.IsDir() {
			continue
		}
		if name == "pre-commit" {
			if b, rerr := os.ReadFile(p); rerr == nil && string(b) == currentHook {
				continue
			}
		}
		return true
	}
	return false
}

// SyncNeededInfo holds unsent and unmerged commit counts relative to origin.
type SyncNeededInfo struct {
	Unsent   int `json:"unsent"`
	Unmerged int `json:"unmerged"`
}

func hasOriginFast(dir string) (known bool, has bool) {
	cfgPath := filepath.Join(dir, ".git", "config")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return false, false
	}
	s := string(data)
	if strings.Contains(s, "[include") {
		return false, false
	}
	return true, strings.Contains(s, `[remote "origin"]`)
}

// SyncNeeded computes unsent and unmerged commit counts against origin without network access.
// Returns nil if there is no origin or nothing is unsent/unmerged.
// Ref: xsyxyyvppgqvptzm, ynkspzjtvrnwqkkk, qqqtnwttmyntxnvq:156123d2e8a7227363d02780e0a71fb9c3f02ef0b3ee40d5d78bd99c9402a0e4
func SyncNeeded(dir string) *SyncNeededInfo {
	if known, has := hasOriginFast(dir); known && !has {
		return nil
	} else if !known {
		if _, err := Run(dir, nil, "remote", "get-url", "origin"); err != nil {
			return nil
		}
	}
	branch, err := CurrentBranch(dir)
	if err != nil || branch == "" {
		return nil
	}

	// qqqtnwttmyntxnvq:156123d2e8a7227363d02780e0a71fb9c3f02ef0b3ee40d5d78bd99c9402a0e4: count as unsent only commits that are in no fetched branch of origin
	unsent := 0
	if out, err := Run(dir, nil, "rev-list", "--count", "HEAD", "--not", "--remotes=origin"); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(out)); perr == nil {
			unsent = n
		}
	} else {
		// HEAD does not exist (unborn branch) or git error
		return nil
	}

	unmerged := 0
	remoteRef := "refs/remotes/origin/" + branch
	if out, err := Run(dir, nil, "rev-list", "--count", "HEAD.."+remoteRef); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(out)); perr == nil {
			unmerged = n
		}
	}

	if unsent == 0 && unmerged == 0 {
		return nil
	}
	return &SyncNeededInfo{Unsent: unsent, Unmerged: unmerged}
}

// IsHexCommitPrefix returns true if s is a valid full or shortened lowercase hex commit ID (4..64 hex chars).
// Ref: pwmjmnqmjztrhkzs
func IsHexCommitPrefix(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ResolveCommitID resolves a commit given on the command line strictly by its (possibly shortened) hex ID.
// Refuses HEAD~3, tags, branch names, etc. (pwmjmnqmjztrhkzs:78989a239e42ddbf4b3f3a5342e7e7d69de527361eb019b9238c97039bd585bb).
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
// Fails and lists both if they exist with different commits (ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584).
// ResolveBranchCommit resolves a branch name per ptvmgkwgjvqyjnqp:
//   - With "origin/" prefix: always means the origin branch (refs/remotes/origin/<name>).
//   - Without "origin/" prefix: means the local branch (refs/heads/<name>) if it exists,
//     otherwise the origin branch (refs/remotes/origin/<name>).
func ResolveBranchCommit(dir, name string) (string, error) {
	if name == "" {
		return "", errors.New("branch name must not be empty")
	}
	resolveRef := func(ref string) (string, bool) {
		if out, err := Run(dir, nil, "--no-replace-objects", "rev-parse", "--verify", ref); err == nil {
			return strings.TrimSpace(out), true
		}
		return "", false
	}
	if strings.HasPrefix(name, "origin/") {
		if c, ok := resolveRef("refs/remotes/" + name); ok {
			return c, nil
		}
		return "", fmt.Errorf("unknown branch %q", name)
	}
	if c, ok := resolveRef("refs/heads/" + name); ok {
		return c, nil
	}
	if c, ok := resolveRef("refs/remotes/origin/" + name); ok {
		return c, nil
	}
	return "", fmt.Errorf("unknown branch %q", name)
}

// IsAncestor returns true if ancestor is an ancestor of descendant (or equal).
func IsAncestor(dir, ancestor, descendant string) bool {
	_, err := Run(dir, nil, "--no-replace-objects", "merge-base", "--is-ancestor", ancestor, descendant)
	return err == nil
}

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
// Ref: vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
func IsSubmodule(dir string) bool {
	out, err := Run(dir, nil, "rev-parse", "--show-superproject-working-tree")
	return err == nil && strings.TrimSpace(out) != ""
}

// knownEarlierHooks lists exact full hook files installed by earlier versions of shall (gxmrmvgj).
var knownEarlierHooks = []string{
	// v1 (commit f2ba24f5): SHALL_INTERNAL_GIT, before terms
	"#!/bin/sh\n# BEGIN SHALL HOOK\nif [ \"${SHALL_INTERNAL_GIT:-}\" != \"1\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n",
	// v2 (commit c477431c): SHALL_COMMIT, before terms
	"#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n",
}

// RenewHooksIfOutdated renews pre-commit and pre-merge-commit hooks ONLY if they are
// byte-for-byte identical to a hook installed by an earlier version of shall (gxmrmvgjqvrgqspy:5181163a7c85eb05207779a9cd1b2194666905e1b2fcb88eed87a8c9e6ca20a7).
func RenewHooksIfOutdated(dir, gitCommonDir string) {
	hooksDir := filepath.Join(gitCommonDir, "hooks")
	var toRenew []string
	for _, name := range []string{"pre-commit", "pre-merge-commit"} {
		p := filepath.Join(hooksDir, name)
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, old := range knownEarlierHooks {
			if string(b) == old {
				toRenew = append(toRenew, p)
				break
			}
		}
	}
	if len(toRenew) == 0 || IsSubmodule(dir) {
		return
	}
	current := "#!/bin/sh\n" + hookScriptSnippet
	for _, p := range toRenew {
		//nolint:errcheck // best-effort hook renewal; non-fatal if hooks dir is read-only
		_ = os.WriteFile(p, []byte(current), 0755)
	}
}

// InstallHooks installs pre-commit and pre-merge-commit hooks while preserving existing hooks.
// Ref: vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
// Ref: xvwwyjjmtywspszr:8d89471a479da6d9450db44252e92a86165ac3e921c0c0d2e7e503c0c41d9014
func InstallHooks(gitCommonDir string) error {
	hooksDir := filepath.Join(gitCommonDir, "hooks")
	if err := os.MkdirAll(hooksDir, 0755); err != nil {
		return err
	}
	for _, name := range []string{"pre-commit", "pre-merge-commit"} {
		p := filepath.Join(hooksDir, name)
		// vpsvrnkz, gxmrmvgj: existing hooks are kept unchanged.
		if _, err := os.Stat(p); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		var out bytes.Buffer
		out.WriteString("#!/bin/sh\n")
		out.WriteString(hookScriptSnippet)
		if err := os.WriteFile(p, out.Bytes(), 0755); err != nil {
			return err
		}
	}
	return nil
}

// Editor returns the editor command Git would use for a commit message.
// Ref: kwgjvkjnmnrkmpmp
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
