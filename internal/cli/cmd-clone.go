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
// Ref: a1aaabfc, 1669bb6b, 26aa1643, abd71b76, b69b853f, 436ad9bc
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
	var targetDir string
	if len(p.Args) == 2 {
		targetDir = p.Args[1]
	} else {
		// 1669bb6b: last part of path in address, without .git at the end
		u := strings.TrimRight(rawURL, "/")
		base := path.Base(u)
		if idx := strings.LastIndexByte(base, ':'); idx >= 0 {
			base = base[idx+1:]
		}
		base = strings.TrimSuffix(base, ".git")
		if base == "" || base == "." || base == "/" {
			return 2, fmt.Errorf("cannot derive directory name from %q", rawURL)
		}
		targetDir = base
	}
	if !filepath.IsAbs(targetDir) {
		targetDir = filepath.Join(a.WorkDir, targetDir)
	}

	// 26aa1643: fail if directory exists and is not empty
	if info, err := os.Stat(targetDir); err == nil {
		if !info.IsDir() {
			return 2, fmt.Errorf("%s exists and is not a directory", targetDir)
		}
		entries, rerr := os.ReadDir(targetDir)
		if rerr != nil {
			return 2, rerr
		}
		if len(entries) > 0 {
			return 2, fmt.Errorf("destination directory %s already exists and is not empty", targetDir)
		}
	}

	cloneURL := repo.ResolvePartnerURL(a.WorkDir, rawURL)
	if _, err := gitx.Run("", nil, "clone", cloneURL, targetDir); err != nil {
		return 2, err
	}

	top, common, err := gitx.FindRepoRoot(targetDir)
	if err != nil {
		return 2, err
	}

	// Install hooks unless in a Git submodule (b69b853f)
	if !gitx.IsSubmodule(top) {
		_ = gitx.InstallHooks(common)
	}

	// Load and fetch all partners
	r, err := repo.Open(top)
	if err != nil {
		return 2, err
	}
	fetchNotices := repo.FetchAllPartners(r)

	// Reload with fetched partners and run full check + history (abd71b76)
	r, err = repo.Open(top)
	if err != nil {
		return 2, err
	}
	chk := r.Check()
	if hRes, herr := r.CheckHistory(); herr == nil {
		chk.Errors = append(chk.Errors, hRes.Errors...)
		chk.Notices = append(chk.Notices, hRes.Notices...)
	}
	chk.Notices = append(chk.Notices, fetchNotices...)

	var commitPtr *string
	if head, herr := gitx.HeadCommit(top); herr == nil {
		commitPtr = &head
	}

	if p.Bools["json"] {
		out := map[string]any{
			"commit": commitPtr,
		}
		if len(chk.Notices) > 0 {
			out["notices"] = chk.Notices
		}
		if len(chk.Errors) > 0 {
			out["errors"] = chk.Errors
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	if commitPtr != nil {
		fmt.Fprintf(a.Stdout, "Cloned into %s (%s).\n", targetDir, Shorten(*commitPtr, 4))
	} else {
		fmt.Fprintf(a.Stdout, "Cloned into %s.\n", targetDir)
	}
	PrintFindingsText(a.Stdout, chk.Errors, chk.Notices)
	return 0, nil
}
