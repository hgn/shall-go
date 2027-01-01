package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

type initOutput struct {
	Commit     *string              `json:"commit"`
	Notices    []repo.Finding       `json:"notices,omitempty"`
	Errors     []repo.Finding       `json:"errors,omitempty"`
	SyncNeeded *gitx.SyncNeededInfo `json:"sync-needed,omitempty"`
}

// cmdInit implements `shall init [<directory>] [--object-format sha1|sha256] [-m <message>] [--json]`.
// Ref: wgrmvywvpnkqzwgt:f4825a2d5ddd576fc916c824aed249d080dc995e6e0b38a315c1b37975a8cbaf, nsnpxkwrjhrxpsyx:f4c158dbb6d0b57a3eceb2b80fe040e670ba7fc242378e66b712be03cd85b684, kvwzgqsrgvrkywnj:262e7e548348f04e1f68aabeed5a404f5d68dcf1fb123e11493fbb3418fbe713, rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85, yrkrvrpzpzssvyqn:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44, vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f, stprsngmxjgtjqwn:1e4f741139722894a1fffc0cbffb07871d0b245c7b8bb2e6ac74eb4bae1e0d8a, gzvgnxqggvrvrvzt:6182cef060e693171f7314ddb1db7a010548d2bea46672c43874853475790966
func (a *App) cmdInit(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "object-format"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 1 {
		return 2, errors.New("init takes at most one directory argument")
	}
	objFmt := p.Flags["object-format"]
	if objFmt != "" && objFmt != "sha1" && objFmt != "sha256" {
		return 2, fmt.Errorf("invalid --object-format %q (must be sha1 or sha256)", objFmt)
	}

	targetDir := a.WorkDir
	if len(p.Args) == 1 {
		targetDir = p.Args[0]
		if !filepath.IsAbs(targetDir) {
			targetDir = filepath.Join(a.WorkDir, targetDir)
		}
	}

	releaseSig := gitx.GuardSignals()
	defer releaseSig()
	if gitx.IsInterrupted() {
		return 2, gitx.ErrInterrupted
	}

	_, statBeforeErr := os.Stat(targetDir)
	createdDir := os.IsNotExist(statBeforeErr)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return 2, fmt.Errorf("create directory %s: %w", targetDir, err)
	}

	st := &initState{targetDir: targetDir, createdDir: createdDir}
	alreadyShall, err := prepareInitGitRepo(st, objFmt)
	if err != nil {
		return st.cleanup(err)
	}
	if alreadyShall {
		return a.outputInit(p.Bools["json"], nil, gitx.SyncNeeded(st.top))
	}

	if st.lock, err = repo.AcquireLock(st.common); err != nil {
		return st.cleanup(fmt.Errorf("acquire lock: %w", err))
	}
	defer st.lock.Release()

	msg, author, agent, authorDate, err := resolveInitMetadata(st.top, p.Flags["m"])
	if err != nil {
		return st.cleanup(err)
	}
	if gitx.IsInterrupted() {
		return st.cleanup(gitx.ErrInterrupted)
	}
	// readers wait until the first commit is there
	if st.files, err = repo.AcquireFileLock(st.top, false); err != nil {
		return st.cleanup(fmt.Errorf("acquire lock: %w", err))
	}
	defer st.files.Release()
	if err := writeInitialShallFiles(st.top, st.common, author, agent, authorDate); err != nil {
		return st.cleanup(err)
	}

	commit, err := gitx.StageAndCommit(st.top, msg, authorDate)
	if err != nil {
		return st.cleanup(err)
	}
	return a.outputInit(p.Bools["json"], &commit, gitx.SyncNeeded(st.top))
}

type initState struct {
	targetDir  string
	createdDir bool
	createdGit bool
	top        string
	common     string
	lock       *repo.Lock
	files      *repo.Lock
}

func (st *initState) cleanup(origErr error) (int, error) {
	// Windows cannot remove an open file
	st.files.Release()
	st.lock.Release()
	var rbErrs []string
	if st.createdDir {
		if rerr := os.RemoveAll(st.targetDir); rerr != nil {
			rbErrs = append(rbErrs, rerr.Error())
		}
	} else if st.top != "" {
		if rbErr := gitx.RollbackShallFiles(st.top); rbErr != nil {
			rbErrs = append(rbErrs, rbErr.Error())
		}
		if st.createdGit {
			if rerr := os.RemoveAll(filepath.Join(st.top, ".git")); rerr != nil {
				rbErrs = append(rbErrs, rerr.Error())
			}
		}
	}
	if len(rbErrs) > 0 {
		return 2, fmt.Errorf("%w (could not restore previous state; run shall recover: %s)", origErr, strings.Join(rbErrs, "; "))
	}
	return 2, origErr
}

func prepareInitGitRepo(st *initState, objFmt string) (alreadyShall bool, err error) {
	top, common, gitErr := gitx.FindRepoRoot(st.targetDir)
	if gitErr == nil {
		st.top, st.common = top, common
		return prepareExistingGitRepo(st.targetDir, top, common, objFmt)
	}

	initFmt := objFmt
	if initFmt == "" {
		initFmt = "sha1"
	}
	if _, err := gitx.Run(st.targetDir, nil, "init", "--object-format="+initFmt); err != nil {
		return false, err
	}
	st.createdGit = true
	top, common, err = gitx.FindRepoRoot(st.targetDir)
	if err != nil {
		return false, err
	}
	st.top, st.common = top, common
	return false, nil
}

func prepareExistingGitRepo(targetDir, top, common, objFmt string) (bool, error) {
	if _, err := os.Stat(filepath.Join(top, "shall.toml")); err == nil {
		if err := verifyRepoObjectFormat(top, objFmt, false); err != nil {
			return false, err
		}
		if !gitx.IsSubmodule(top) {
			if err := gitx.InstallHooks(common); err != nil {
				return false, fmt.Errorf("install hooks: %w", err)
			}
			gitx.RenewHooksIfOutdated(top, common)
		}
		return true, nil
	}
	if gitx.HasCommits(top) {
		return false, errors.New("cannot initialize Shall inside an existing Git repository that already has commits")
	}
	if !sameDir(top, targetDir) {
		return false, errors.New("cannot initialize Shall in a subdirectory of another Git repository")
	}
	return false, verifyRepoObjectFormat(top, objFmt, true)
}

func sameDir(a, b string) bool {
	if fiA, errA := os.Stat(a); errA == nil {
		if fiB, errB := os.Stat(b); errB == nil {
			return os.SameFile(fiA, fiB)
		}
	}
	ra, errA := filepath.EvalSymlinks(a)
	if errA != nil {
		ra = a
	}
	rb, errB := filepath.EvalSymlinks(b)
	if errB != nil {
		rb = b
	}
	return filepath.Clean(ra) == filepath.Clean(rb)
}

func verifyRepoObjectFormat(top, objFmt string, ignoreLookupErr bool) error {
	if objFmt == "" {
		return nil
	}
	actualFmt, ferr := gitx.ObjectFormat(top)
	if ferr != nil {
		if ignoreLookupErr {
			return nil
		}
		return ferr
	}
	if actualFmt != objFmt {
		return fmt.Errorf("repository uses object format %s, cannot use --object-format %s", actualFmt, objFmt)
	}
	return nil
}

func resolveInitMetadata(top, rawMsg string) (msg, author, agent string, authorDate time.Time, err error) {
	if rawMsg == "" {
		msg = "init"
	} else {
		msg, err = core.NormalizeString(rawMsg)
		if err != nil || msg == "" {
			return "", "", "", time.Time{}, errors.New("message must not be empty")
		}
	}
	authorDate, err = gitx.AuthorDate()
	if err != nil {
		return "", "", "", time.Time{}, err
	}
	author, err = gitx.Author(top)
	if err != nil {
		return "", "", "", time.Time{}, err
	}
	author, err = core.NormalizeString(author)
	if err != nil {
		return "", "", "", time.Time{}, fmt.Errorf("invalid git author: %w", err)
	}
	if rawAgent := os.Getenv("SHALL_AGENT"); rawAgent != "" {
		agent, err = core.NormalizeString(rawAgent)
		if err != nil {
			return "", "", "", time.Time{}, fmt.Errorf("invalid SHALL_AGENT: %w", err)
		}
	}
	return msg, author, agent, authorDate, nil
}

func writeInitialShallFiles(top, common, author, agent string, authorDate time.Time) error {
	if !gitx.IsSubmodule(top) {
		if err := gitx.InstallHooks(common); err != nil {
			return err
		}
	}
	cfg := core.DefaultConfig()
	cfg.Labels = []string{core.LabelAssumption}
	cfgBytes, err := core.FormatConfig(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(top, "shall.toml"), cfgBytes, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(top, "shall.index"), []byte{}, 0644); err != nil {
		return err
	}
	if err := ensureInitGitattributes(top); err != nil {
		return err
	}
	return writeInitDefaultTerms(top, author, agent, authorDate)
}

func ensureInitGitattributes(top string) error {
	gaPath := filepath.Join(top, ".gitattributes")
	existingGA, err := os.ReadFile(gaPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := core.CheckGitattributes(existingGA); err == nil {
		return nil
	}
	var out strings.Builder
	if len(existingGA) > 0 {
		out.Write(existingGA)
		if existingGA[len(existingGA)-1] != '\n' {
			out.WriteByte('\n')
		}
	}
	out.WriteString("* -text\n")
	return os.WriteFile(gaPath, []byte(out.String()), 0644)
}

func writeInitDefaultTerms(top, author, agent string, authorDate time.Time) error {
	termsDir := filepath.Join(top, "terms")
	if err := os.MkdirAll(termsDir, 0755); err != nil {
		return err
	}
	for _, dt := range core.DefaultTerms() {
		t := &core.Term{
			Term:        dt.Term,
			Status:      core.TermStatusActive,
			Description: dt.Description,
			Entries: []core.TermLogEntry{{
				Date:        authorDate,
				Author:      author,
				Agent:       agent,
				Message:     "Default term.",
				Term:        dt.Term,
				Status:      core.TermStatusActive,
				Description: dt.Description,
			}},
		}
		h := core.TermHash(t.Term)
		if err := os.WriteFile(filepath.Join(termsDir, h+".toml"), core.FormatTermTOML(t), 0644); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) outputInit(jsonMode bool, commit *string, sn *gitx.SyncNeededInfo) (int, error) {
	if jsonMode {
		return 0, WriteJSON(a.Stdout, initOutput{
			Commit:     commit,
			SyncNeeded: sn,
		})
	}
	if commit == nil {
		outln(a.Stdout, "Already initialized.")
	} else {
		outf(a.Stdout, "Initialized Shall repository (%s).\n", Shorten(*commit, 4))
		outln(a.Stdout, "Run shall skill install in your project, so that agents write good requirements.")
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
