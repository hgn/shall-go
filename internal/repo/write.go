package repo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// WriteTx manages a locked, pre-checked, post-checked, rollback-safe write operation.
type WriteTx struct {
	Repo   *Repository
	Lock   *Lock
	Date   time.Time
	Author string
	Agent  string
}

// BeginWrite acquires the repository lock, checks clean Shall files and pre-check integrity.
// Caller MUST call tx.Close() (typically via defer).
// Ref: 34e3a967, ec4d4acc, a5e5de60, 319a12dd, 953bcef7
func BeginWrite(workDir string) (*WriteTx, []Finding, error) {
	top, common, err := gitx.FindRepoRoot(workDir)
	if err != nil {
		return nil, nil, fmt.Errorf("not inside a Shall repository: %w", err)
	}
	if _, err := os.Stat(filepath.Join(top, "shall.toml")); err != nil {
		return nil, nil, errors.New("not a Shall repository (shall.toml not found)")
	}
	// 0d484b02: renew outdated hooks that were installed by an earlier version of shall
	gitx.RenewHooksIfOutdated(top, common)
	lock, err := AcquireLock(common)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire lock: %w", err)
	}

	// Check uncommitted Shall files (a5e5de60)
	dirty, err := gitx.ShallUncommittedFiles(top)
	if err != nil {
		lock.Release()
		return nil, nil, err
	}
	if len(dirty) > 0 {
		lock.Release()
		return nil, nil, fmt.Errorf("uncommitted changes in Shall files: %s", strings.Join(dirty, ", "))
	}

	r, err := LoadFromStore(&FSStore{Root: top}, top, common, false)
	if err != nil {
		lock.Release()
		return nil, nil, err
	}

	chk := r.Check()
	if chk.HasBlockingErrors() {
		lock.Release()
		return nil, chk.Errors, errors.New("repository has integrity errors; run shall check or shall recover")
	}

	author, err := gitx.Author(top)
	if err != nil {
		lock.Release()
		return nil, nil, err
	}
	author, err = core.NormalizeString(author)
	if err != nil {
		lock.Release()
		return nil, nil, fmt.Errorf("invalid git author: %w", err)
	}

	agent := ""
	if rawAgent := os.Getenv("SHALL_AGENT"); rawAgent != "" {
		if n, nerr := core.NormalizeString(rawAgent); nerr == nil {
			agent = n
		}
	}

	date, err := gitx.AuthorDate()
	if err != nil {
		lock.Release()
		return nil, nil, err
	}

	return &WriteTx{
		Repo:   r,
		Lock:   lock,
		Date:   date,
		Author: author,
		Agent:  agent,
	}, nil, nil
}

// Close releases the repository lock.
func (tx *WriteTx) Close() {
	if tx != nil && tx.Lock != nil {
		tx.Lock.Release()
		tx.Lock = nil
	}
}

// Rollback reverts all uncommitted changes to Shall files.
// Ref: 03558915-e7a2-4773-863b-a84155f5e83c
func (tx *WriteTx) Rollback() {
	if tx == nil || tx.Repo == nil {
		return
	}
	top := tx.Repo.Root
	for _, p := range gitx.ShallPaths {
		_, _ = gitx.Run(top, nil, "reset", "HEAD", "--", p)
		_, _ = gitx.Run(top, nil, "checkout", "HEAD", "--", p)
		_, _ = gitx.Run(top, nil, "clean", "-fd", "--", p)
	}
}

// Commit reloads the repository, runs post-checks, and commits if valid.
// On post-check failure, rolls back and returns findings.
func (tx *WriteTx) Commit(message string) (string, *Repository, *CheckResult, error) {
	after, err := LoadFromStore(&FSStore{Root: tx.Repo.Root}, tx.Repo.Root, tx.Repo.GitCommonDir, false)
	if err != nil {
		tx.Rollback()
		return "", nil, nil, err
	}
	chk := after.Check()
	if chk.HasBlockingErrors() {
		tx.Rollback()
		return "", nil, chk, errors.New("operation would leave repository invalid")
	}
	commit, err := gitx.StageAndCommit(tx.Repo.Root, message, tx.Date)
	if err != nil {
		tx.Rollback()
		return "", nil, nil, err
	}
	return commit, after, chk, nil
}

// WriteConfig writes shall.toml to disk.
func (tx *WriteTx) WriteConfig(cfg *core.Config) error {
	b, err := core.FormatConfig(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tx.Repo.Root, "shall.toml"), b, 0644)
}

// WriteTermFile writes terms/<hash>.toml to disk.
func (tx *WriteTx) WriteTermFile(t *core.Term) error {
	dir := filepath.Join(tx.Repo.Root, "terms")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	h := core.TermHash(t.Term)
	return os.WriteFile(filepath.Join(dir, h+".toml"), core.FormatTermTOML(t), 0644)
}

// WriteRequirementFiles writes requirement.toml, log.toml, optional old version file, and updates shall.index.
func (tx *WriteTx) WriteRequirementFiles(req *core.Requirement, logEntries []core.LogEntry, saveOldVersion *core.Content, oldVerHash string) error {
	reqDir := filepath.Join(tx.Repo.Root, "requirements", req.ID)
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		return err
	}
	if saveOldVersion != nil && oldVerHash != "" {
		verDir := filepath.Join(reqDir, "versions")
		if err := os.MkdirAll(verDir, 0755); err != nil {
			return err
		}
		verPath := filepath.Join(verDir, oldVerHash+".toml")
		if _, err := os.Stat(verPath); os.IsNotExist(err) {
			if err := os.WriteFile(verPath, core.FormatContentTOML(saveOldVersion), 0644); err != nil {
				return err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(reqDir, "requirement.toml"), core.FormatRequirementTOML(req), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(reqDir, "log.toml"), core.FormatLogTOML(logEntries), 0644); err != nil {
		return err
	}
	return tx.UpdateIndexEntry(req.ID, logEntries[len(logEntries)-1].ID)
}

// UpdateIndexEntry inserts or updates one requirement's head in shall.index.
func (tx *WriteTx) UpdateIndexEntry(id, head string) error {
	idxPath := filepath.Join(tx.Repo.Root, "shall.index")
	existing, err := os.ReadFile(idxPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	entries, err := core.ParseIndex(existing)
	if err != nil {
		return err
	}
	found := false
	for i := range entries {
		if entries[i].ID == id {
			entries[i].Head = head
			found = true
			break
		}
	}
	if !found {
		entries = append(entries, core.IndexEntry{ID: id, Head: head})
	}
	return os.WriteFile(idxPath, core.FormatIndex(entries), 0644)
}

// ComputeAffectedNotice finds draft/active requirements that refine or depend-on any requirement
// whose content changed or whose status became rejected/retired, excluding requirements whose
// content was changed by the same command.
// Ref: 08e639c6, 51042f3c, ae6def78
func ComputeAffectedNotice(after *Repository, triggerIDs map[string]bool, contentChangedIDs map[string]bool) *Finding {
	if len(triggerIDs) == 0 {
		return nil
	}
	var affected []string
	for id, lr := range after.Reqs {
		if lr.Req == nil {
			continue
		}
		if contentChangedIDs[id] {
			continue
		}
		if lr.Req.Status != core.StatusDraft && lr.Req.Status != core.StatusActive {
			continue
		}
		for _, l := range lr.Req.Links {
			if (l.Type == core.LinkRefines || l.Type == core.LinkDependsOn) && triggerIDs[l.Target] {
				affected = append(affected, id)
				break
			}
		}
	}
	if len(affected) == 0 {
		return nil
	}
	sort.Strings(affected)
	return &Finding{
		Code:    "affected",
		Message: fmt.Sprintf("%d requirement(s) may be affected by this change", len(affected)),
		IDs:     affected,
	}
}

// FilterLinkNotices returns inactive-target notices that start or end at any of changedIDs.
// Ref: b194225a-8d52-433b-890c-fa95ca000eb3
func FilterLinkNotices(after *Repository, changedIDs map[string]bool) []Finding {
	var out []Finding
	var ids []string
	for id := range after.Reqs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		lr := after.Reqs[id]
		if lr.Req == nil {
			continue
		}
		if lr.Req.Status != core.StatusDraft && lr.Req.Status != core.StatusActive {
			continue
		}
		for _, l := range lr.Req.Links {
			if l.Type != core.LinkRefines && l.Type != core.LinkDependsOn {
				continue
			}
			if !changedIDs[id] && !changedIDs[l.Target] {
				continue
			}
			tLR, ok := after.FindRequirement(l.Target)
			if !ok || tLR.Req == nil {
				continue
			}
			if tLR.Req.Status == core.StatusRejected || tLR.Req.Status == core.StatusRetired {
				out = append(out, Finding{
					Code:    "inactive-target",
					Message: fmt.Sprintf("requirement %s (%s) %s %s (%s)", id, lr.Req.Status, l.Type, l.Target, tLR.Req.Status),
					IDs:     []string{id},
				})
			}
		}
	}
	return out
}
