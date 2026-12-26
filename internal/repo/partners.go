package repo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// PartnerFetchResult holds the outcome of fetching a single partner.
type PartnerFetchResult struct {
	Name        string
	URL         string
	Newest      string
	Unreachable bool
	Rewritten   bool
	Err         error
}

// FetchPartner clones or updates a bare mirror of the partner repository inside
// <gitCommonDir>/shall/partners/<sha256(resolvedURL)>.
// Ref: 4da2f931, 322d4067, 7a7a9e98, c5248c21, fe7dd087, fa1d3461
func FetchPartner(gitCommonDir, baseDir, name, rawURL, recordedCommit string) PartnerFetchResult {
	res := PartnerFetchResult{Name: name, URL: rawURL}
	resolved := ResolvePartnerURL(baseDir, rawURL)
	cacheDir := PartnerCacheDir(gitCommonDir, resolved)

	if _, err := os.Stat(filepath.Join(cacheDir, "HEAD")); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(cacheDir), 0755); err != nil {
			res.Unreachable = true
			res.Err = err
			return res
		}
		if _, err := gitx.Run("", nil, "clone", "--bare", resolved, cacheDir); err != nil {
			res.Unreachable = true
			res.Err = err
			return res
		}
	} else {
		// Save old HEAD before fetching to detect rewrite
		oldTip, _ := PartnerDefaultTip(cacheDir)
		if _, err := gitx.Run(cacheDir, nil, "fetch", "--prune", resolved, "+refs/heads/*:refs/heads/*"); err != nil {
			res.Unreachable = true
			res.Err = err
			return res
		}
		newTip, err := PartnerDefaultTip(cacheDir)
		if err == nil {
			res.Newest = newTip
			if recordedCommit != "" && HasFileInCommit(cacheDir, recordedCommit, "shall.toml") {
				if !gitx.IsAncestor(cacheDir, recordedCommit, newTip) {
					res.Rewritten = true
					// Keep earlier tip if rewritten (322d4067)
					if oldTip != "" {
						res.Newest = oldTip
					}
					return res
				}
			}
		}
	}

	tip, err := PartnerDefaultTip(cacheDir)
	if err != nil {
		res.Unreachable = true
		res.Err = err
		return res
	}
	res.Newest = tip
	if recordedCommit != "" && HasFileInCommit(cacheDir, recordedCommit, "shall.toml") {
		if !gitx.IsAncestor(cacheDir, recordedCommit, tip) {
			res.Rewritten = true
		}
	}
	return res
}

// PartnerDefaultTip returns the commit hash of HEAD (the default branch) in a bare partner cache.
func PartnerDefaultTip(cacheDir string) (string, error) {
	out, err := gitx.Run(cacheDir, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// FetchAllPartners fetches all direct partners, snapshot partners, and transitive partners.
// Returns notices (remote-unreachable, remote-rewritten).
func FetchAllPartners(r *Repository) []Finding {
	if r.Config == nil || r.GitCommonDir == "" {
		return nil
	}
	var notices []Finding
	visited := map[string]bool{}

	type item struct {
		decl    core.RemoteDecl
		baseDir string
	}
	var queue []item
	for _, rem := range r.Config.Remotes {
		queue = append(queue, item{decl: rem, baseDir: r.Root})
	}
	// Also include partners referenced by snapshots (fa1d3461)
	for _, s := range r.Snapshots {
		if s.Config != nil {
			for _, rem := range s.Config.Remotes {
				queue = append(queue, item{decl: rem, baseDir: r.Root})
			}
		}
	}

	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		resolved := ResolvePartnerURL(it.baseDir, it.decl.URL)
		key := resolved + "@" + it.decl.Commit
		if visited[key] {
			continue
		}
		visited[key] = true

		fr := FetchPartner(r.GitCommonDir, it.baseDir, it.decl.Name, it.decl.URL, it.decl.Commit)
		if fr.Unreachable {
			notices = append(notices, Finding{
				Code:    "remote-unreachable",
				Message: fmt.Sprintf("could not fetch partner %q (%s): %v", it.decl.Name, it.decl.URL, fr.Err),
				IDs:     []string{},
			})
			continue
		}
		if fr.Rewritten {
			notices = append(notices, Finding{
				Code:    "remote-rewritten",
				Message: fmt.Sprintf("partner %q history was rewritten (newest commit does not descend from %s)", it.decl.Name, it.decl.Commit),
				IDs:     []string{},
			})
		}

		// Queue transitive partners from the fetched commit
		cacheDir := PartnerCacheDir(r.GitCommonDir, resolved)
		if pRepo, err := OpenAtCommit(cacheDir, it.decl.Commit, r.GitCommonDir); err == nil && pRepo.Config != nil {
			pBase := resolved
			if strings.Contains(pBase, "://") || strings.HasPrefix(pBase, "git@") {
				pBase = ""
			}
			for _, sub := range pRepo.Config.Remotes {
				queue = append(queue, item{decl: sub, baseDir: pBase})
			}
		}
	}
	return notices
}
