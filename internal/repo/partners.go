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
// Ref: mxtjzskhmhwmqvrp:059d91e95f4b22ed36b65fa67430fedffc2ca73a3b6a69fccf02be2cf1154865, kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b, qtqtsysrqrjmxxwk:cddfd3636341df203947d3efffaf7cab2875e453c370e6434d45fccaa682c7fe, wnjmrwjhjvgtzmjk:81fb2377a9aa6e7a531ffaac00fd3dfd38a89c66b40d06d150f3467050da9233, zyqxxgrqnwjjjkqs:2c3d069b6433728f31578da7829d089fe2e03422c70258eeffb36d91f9c6a0c9, zthxkmphnvsjqpwz:cc13ab7fca50931a5c668583a24ea15152d1711e84e92b240ff732149b669a7a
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
		if err := clonePartner(resolved, cacheDir); err != nil {
			res.Unreachable = true
			res.Err = err
			return res
		}
	} else {
		// Save old HEAD before fetching to detect rewrite (best-effort if cache has no default tip yet)
		oldTip, err := PartnerDefaultTip(cacheDir)
		if err != nil {
			oldTip = ""
		}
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
					// Keep earlier tip if rewritten (kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b)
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

// clonePartner clones next to cacheDir and renames, so that nobody sees half a clone there.
func clonePartner(url, cacheDir string) (err error) {
	tmp, err := os.MkdirTemp(filepath.Dir(cacheDir), "clone-*")
	if err != nil {
		return err
	}
	defer func() {
		if rerr := os.RemoveAll(tmp); rerr != nil && err == nil {
			err = rerr
		}
	}()
	clone := filepath.Join(tmp, "repo")
	if _, err := gitx.Run("", nil, "clone", "--bare", url, clone); err != nil {
		return err
	}
	if err := os.Rename(clone, cacheDir); err != nil {
		// another command may have cloned the partner meanwhile
		if _, serr := os.Stat(filepath.Join(cacheDir, "HEAD")); serr != nil {
			return err
		}
	}
	return nil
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
// Returns notices (remote-unreachable, remote-rewritten) and the resolved addresses that could
// not be fetched.
func FetchAllPartners(r *Repository) (notices []Finding, unreachable map[string]bool) {
	if r.Config == nil || r.GitCommonDir == "" {
		return nil, nil
	}
	unreachable = map[string]bool{}
	visited := map[string]bool{}

	type item struct {
		decl    core.RemoteDecl
		baseDir string
	}
	var queue []item
	for _, rem := range r.Config.Remotes {
		queue = append(queue, item{decl: rem, baseDir: r.Root})
	}
	// Also include partners referenced by snapshots (zthxkmphnvsjqpwz:cc13ab7fca50931a5c668583a24ea15152d1711e84e92b240ff732149b669a7a)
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
			unreachable[resolved] = true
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
	return notices, unreachable
}

// IncompletePartners describes the partners of the checked-out state, including the partners of
// partners, that could not be fetched or are not there at the commit at which they are used
// (wqqrtnsgmmphzjqj:76e569041bfe3688157d70de460eb8b845c07fa125a698d443e51678a19c9bec).
// r has to be opened after the fetch.
func IncompletePartners(r *Repository, unreachable map[string]bool) []string {
	var faults []string
	for _, p := range r.Partners {
		switch {
		case unreachable[p.Resolved]:
			faults = append(faults, fmt.Sprintf("%q cannot be fetched (%s)", p.Name, p.URL))
		case p.Missing:
			faults = append(faults, fmt.Sprintf("%q is missing commit %s", p.Name, p.Commit))
		}
	}
	return faults
}

// SnapshotPartnerNotices reports the partners that lack a commit which only snapshots name, apart
// from those already reported as unreachable. It does not make fetching fail
// (gszhwrpzqpvkpnxp:2837439b7cf0ba121fa05f52b98580b6fa9872cdc01e98f47855613acf5e0e8a).
// r has to be opened after the fetch.
func SnapshotPartnerNotices(r *Repository, unreachable map[string]bool) []Finding {
	seen := map[string]bool{}
	for _, p := range r.Partners {
		seen[p.Resolved+"@"+p.Commit] = true
	}
	var notices []Finding
	for _, s := range r.Snapshots {
		if s.Config == nil {
			continue
		}
		then := &Repository{PartnerReqs: map[string]*LoadedReq{}, AllPartnerReqs: map[string][]*LoadedReq{}}
		then.loadPartners(s.Config.Remotes, r.Root, r.GitCommonDir, map[string]bool{})
		for _, p := range then.Partners {
			key := p.Resolved + "@" + p.Commit
			if !p.Missing || seen[key] || unreachable[p.Resolved] {
				continue
			}
			seen[key] = true
			notices = append(notices, Finding{
				Code:    "remote-unreachable",
				Message: fmt.Sprintf("partner %q lacks commit %s, which a snapshot names", p.Name, p.Commit),
				IDs:     []string{},
			})
		}
	}
	return notices
}
