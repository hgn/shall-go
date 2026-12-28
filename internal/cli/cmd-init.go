package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
// Ref: wgrmvywvpnkqzwgt:98ebb0653b1a38a67f2c80ba59e33365003633543f8b802ef6fdbc776ac9c82f, nsnpxkwrjhrxpsyx:f4c158dbb6d0b57a3eceb2b80fe040e670ba7fc242378e66b712be03cd85b684, kvwzgqsrgvrkywnj:262e7e548348f04e1f68aabeed5a404f5d68dcf1fb123e11493fbb3418fbe713, rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85, yrkrvrpzpzssvyqn:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44, vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f, stprsngmxjgtjqwn:1e4f741139722894a1fffc0cbffb07871d0b245c7b8bb2e6ac74eb4bae1e0d8a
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
		if filepath.IsAbs(p.Args[0]) {
			targetDir = p.Args[0]
		} else {
			targetDir = filepath.Join(a.WorkDir, p.Args[0])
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

	createdGit := false
	var top, common string
	cleanupInit := func(origErr error) (int, error) {
		var rbErrs []string
		if createdDir {
			if rerr := os.RemoveAll(targetDir); rerr != nil {
				rbErrs = append(rbErrs, rerr.Error())
			}
		} else if top != "" {
			if rbErr := gitx.RollbackShallFiles(top); rbErr != nil {
				rbErrs = append(rbErrs, rbErr.Error())
			}
			if createdGit {
				if rerr := os.RemoveAll(filepath.Join(top, ".git")); rerr != nil {
					rbErrs = append(rbErrs, rerr.Error())
				}
			}
		}
		if len(rbErrs) > 0 {
			return 2, fmt.Errorf("%w (could not restore previous state; run shall recover: %s)", origErr, strings.Join(rbErrs, "; "))
		}
		return 2, origErr
	}

	// Check if targetDir is already inside a Git repository
	var gitErr error
	top, common, gitErr = gitx.FindRepoRoot(targetDir)
	if gitErr == nil {
		// Inside a Git repo. Check if shall.toml exists at top level.
		if _, err := os.Stat(filepath.Join(top, "shall.toml")); err == nil {
			// Existing Shall repository (rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85)
			if objFmt != "" {
				actualFmt, ferr := gitx.ObjectFormat(top)
				if ferr != nil {
					return 2, ferr
				}
				if actualFmt != objFmt {
					return 2, fmt.Errorf("repository uses object format %s, cannot use --object-format %s", actualFmt, objFmt)
				}
			}
			if !gitx.IsSubmodule(top) {
				if err := gitx.InstallHooks(common); err != nil {
					return 2, fmt.Errorf("install hooks: %w", err)
				}
				gitx.RenewHooksIfOutdated(top, common)
			}
			return a.outputInit(p.Bools["json"], nil, gitx.SyncNeeded(top))
		}
		// Not a Shall repository yet. Fail if it has commits (yrkrvrpzpzssvyqn:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44).
		if gitx.HasCommits(top) {
			return 2, errors.New("cannot initialize Shall inside an existing Git repository that already has commits")
		}
		// Empty Git repo (0 commits) at targetDir
		if filepath.Clean(top) != filepath.Clean(targetDir) {
			return 2, errors.New("cannot initialize Shall in a subdirectory of another Git repository")
		}
		if objFmt != "" {
			actualFmt, ferr := gitx.ObjectFormat(top)
			if ferr == nil && actualFmt != objFmt {
				return 2, fmt.Errorf("existing Git repository uses object format %s, cannot use --object-format %s", actualFmt, objFmt)
			}
		}
	} else {
		// Initialize a new Git repo with sha1 by default (nsnpxkwrjhrxpsyx:f4c158dbb6d0b57a3eceb2b80fe040e670ba7fc242378e66b712be03cd85b684)
		initFmt := objFmt
		if initFmt == "" {
			initFmt = "sha1"
		}
		if _, err := gitx.Run(targetDir, nil, "init", "--object-format="+initFmt); err != nil {
			return cleanupInit(err)
		}
		createdGit = true
		top, common, err = gitx.FindRepoRoot(targetDir)
		if err != nil {
			return cleanupInit(err)
		}
	}

	// Validate message, author date, and author before writing files
	msg := p.Flags["m"]
	if msg == "" {
		msg = "init"
	} else {
		var nerr error
		msg, nerr = core.NormalizeString(msg)
		if nerr != nil || msg == "" {
			return cleanupInit(errors.New("message must not be empty"))
		}
	}
	authorDate, err := gitx.AuthorDate()
	if err != nil {
		return cleanupInit(err)
	}
	author, err := gitx.Author(top)
	if err != nil {
		return cleanupInit(err)
	}
	author, err = core.NormalizeString(author)
	if err != nil {
		return cleanupInit(fmt.Errorf("invalid git author: %w", err))
	}
	agent := ""
	if rawAgent := os.Getenv("SHALL_AGENT"); rawAgent != "" {
		n, nerr := core.NormalizeString(rawAgent)
		if nerr != nil {
			return cleanupInit(fmt.Errorf("invalid SHALL_AGENT: %w", nerr))
		}
		agent = n
	}

	if gitx.IsInterrupted() {
		return cleanupInit(gitx.ErrInterrupted)
	}

	// Install hooks unless in a Git submodule (vpsvrnkznzystgxr)
	if !gitx.IsSubmodule(top) {
		if err := gitx.InstallHooks(common); err != nil {
			return cleanupInit(err)
		}
	}

	// Write shall.toml
	cfgBytes, err := core.FormatConfig(core.DefaultConfig())
	if err != nil {
		return cleanupInit(err)
	}
	if err := os.WriteFile(filepath.Join(top, "shall.toml"), cfgBytes, 0644); err != nil {
		return cleanupInit(err)
	}

	// Write empty shall.index
	if err := os.WriteFile(filepath.Join(top, "shall.index"), []byte{}, 0644); err != nil {
		return cleanupInit(err)
	}

	// Extend or create .gitattributes
	gaPath := filepath.Join(top, ".gitattributes")
	existingGA, err := os.ReadFile(gaPath)
	if err != nil && !os.IsNotExist(err) {
		return cleanupInit(err)
	}
	if err := core.CheckGitattributes(existingGA); err != nil {
		var out strings.Builder
		if len(existingGA) > 0 {
			out.Write(existingGA)
			if existingGA[len(existingGA)-1] != '\n' {
				out.WriteByte('\n')
			}
		}
		out.WriteString("* -text\n")
		if err := os.WriteFile(gaPath, []byte(out.String()), 0644); err != nil {
			return cleanupInit(err)
		}
	}

	// Write default terms into terms/
	termsDir := filepath.Join(top, "terms")
	if err := os.MkdirAll(termsDir, 0755); err != nil {
		return cleanupInit(err)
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
			return cleanupInit(err)
		}
	}

	commit, err := gitx.StageAndCommit(top, msg, authorDate)
	if err != nil {
		return cleanupInit(err)
	}
	return a.outputInit(p.Bools["json"], &commit, gitx.SyncNeeded(top))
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
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
