package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdClone implements `shall clone <url> [<directory>] [--json]`.
// Ref: thtttvzwnwkrqqkp:554d7f765ef0402a515b28213011546c5cfc05c5b281d8c59a5b28294d8db103, hppsvvpvqwtrpjvr:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d, jptthpmkgztpvgjq:158e8c2dfa6dca06f445f9a4b0a4ebd7d49e6994c02e61ee645204d076cae69d, tvxqhvqpjxnvqsgp:ad83c1d5763ba6dc2a50f0e21d25e0e4e63528ae649167bef27dbde2fe7143bf, vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f, mkptxsvwqhpsnkgs:9e0cacecf289b54743d0495b77db2d22c0a7f88331a932c24f2f403b8e30e76c
func (a *App) cmdClone(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) < 1 || len(p.Args) > 2 {
		return 2, errors.New("usage: shall clone <url> [<directory>]")
	}

	rawURL := p.Args[0]
	targetDir, err := resolveCloneTargetDir(a.WorkDir, rawURL, p.Args)
	if err != nil {
		return 2, err
	}
	if err := ensureCloneDirEmpty(targetDir); err != nil {
		return 2, err
	}

	cloneURL := repo.ResolvePartnerURL(a.WorkDir, rawURL)
	if _, err := gitx.Run("", nil, "clone", cloneURL, targetDir); err != nil {
		return 2, err
	}

	top, common, err := gitx.FindRepoRoot(targetDir)
	if err != nil {
		return 2, err
	}
	if !gitx.IsSubmodule(top) {
		if err := gitx.InstallHooks(common); err != nil {
			return 2, fmt.Errorf("install hooks: %w", err)
		}
	}

	chk, err := fetchPartnersAndCheckClone(top)
	if err != nil {
		return 2, err
	}
	return a.outputCloneResult(top, targetDir, p.Bools["json"], chk)
}

func resolveCloneTargetDir(workDir, rawURL string, args []string) (string, error) {
	var targetDir string
	if len(args) == 2 {
		targetDir = args[1]
	} else {
		// hppsvvpvqwtrpjvr:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d: last part of path in address, without .git at the end
		u := strings.ReplaceAll(rawURL, "\\", "/")
		u = strings.TrimRight(u, "/")
		base := path.Base(u)
		if idx := strings.LastIndexByte(base, ':'); idx >= 0 {
			base = base[idx+1:]
		}
		base = strings.TrimSuffix(base, ".git")
		if base == "" || base == "." || base == "/" {
			return "", fmt.Errorf("cannot derive directory name from %q", rawURL)
		}
		targetDir = base
	}
	if !filepath.IsAbs(targetDir) {
		targetDir = filepath.Join(workDir, targetDir)
	}
	return targetDir, nil
}

func ensureCloneDirEmpty(targetDir string) error {
	// jptthpmkgztpvgjq:158e8c2dfa6dca06f445f9a4b0a4ebd7d49e6994c02e61ee645204d076cae69d: fail if directory exists and is not empty
	info, err := os.Stat(targetDir)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		return fmt.Errorf("%s exists and is not a directory", targetDir)
	}
	entries, rerr := os.ReadDir(targetDir)
	if rerr != nil {
		return rerr
	}
	if len(entries) > 0 {
		return fmt.Errorf("destination directory %s already exists and is not empty", targetDir)
	}
	return nil
}

func fetchPartnersAndCheckClone(top string) (*repo.CheckResult, error) {
	r, err := repo.Open(top)
	if err != nil {
		return nil, err
	}
	fetchNotices, _ := repo.FetchAllPartners(r)

	// Reload with fetched partners and run full check + history (tvxqhvqpjxnvqsgp:ad83c1d5763ba6dc2a50f0e21d25e0e4e63528ae649167bef27dbde2fe7143bf)
	r, err = repo.Open(top)
	if err != nil {
		return nil, err
	}
	chk := r.Check()
	if hRes, herr := r.CheckHistory(); herr == nil {
		chk.Errors = append(chk.Errors, hRes.Errors...)
		chk.Notices = append(chk.Notices, hRes.Notices...)
	}
	chk.Notices = append(chk.Notices, fetchNotices...)
	return chk, nil
}

func (a *App) outputCloneResult(top, targetDir string, jsonMode bool, chk *repo.CheckResult) (int, error) {
	var commitPtr *string
	if head, herr := gitx.HeadCommit(top); herr == nil {
		commitPtr = &head
	}
	if jsonMode {
		out := map[string]any{"commit": commitPtr}
		if len(chk.Notices) > 0 {
			out["notices"] = chk.Notices
		}
		if len(chk.Errors) > 0 {
			out["errors"] = chk.Errors
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	if commitPtr != nil {
		outf(a.Stdout, "Cloned into %s (%s).\n", targetDir, Shorten(*commitPtr, 4))
	} else {
		outf(a.Stdout, "Cloned into %s.\n", targetDir)
	}
	PrintFindingsText(a.Stdout, chk.Errors, chk.Notices)
	return 0, nil
}
