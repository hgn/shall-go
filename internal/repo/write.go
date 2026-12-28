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
	Repo       *Repository
	Lock       *Lock
	fileLock   *Lock
	Date       time.Time
	Author     string
	Agent      string
	releaseSig func()
	wrote      bool
	committed  bool
}

// beginChange is called before anything changes Shall files, the index or HEAD. Readers are
// kept out from here until Commit or Rollback. Signals are deferred until Close.
func (tx *WriteTx) beginChange() error {
	if tx.fileLock == nil {
		lock, err := AcquireFileLock(tx.Repo.GitCommonDir)
		if err != nil {
			return err
		}
		tx.fileLock = lock
	}
	if tx.releaseSig == nil {
		tx.releaseSig = gitx.GuardSignals()
	}
	return nil
}

func (tx *WriteTx) endChange() {
	tx.fileLock.Release()
	tx.fileLock = nil
}

// ErrNoBranch is returned by everything that would create a commit while no branch is checked out.
var ErrNoBranch = errors.New("no branch is checked out; " +
	"switch to one with: shall plumbing branch <name>")

// RequireBranch fails with ErrNoBranch if HEAD is detached. A commit made then belongs to no
// branch, and in a submodule it disappears from the files with the next update
// (tnpthvqxtgkgnqjy:146ac5afd4855948889fa9ccf7b6086fe7fc4afcde3cc2bfc904963df70c7988).
func RequireBranch(top string) error {
	branch, err := gitx.CurrentBranch(top)
	if err != nil {
		return err
	}
	if branch == "" {
		return ErrNoBranch
	}
	return nil
}

// BeginWrite starts a write transaction that may create a commit, which needs a checked-out
// branch.
func BeginWrite(workDir string) (*WriteTx, []Finding, error) {
	return beginWrite(workDir, RequireBranch)
}

// BeginBranchSwitch starts a write transaction that only switches branches and so works without
// one.
func BeginBranchSwitch(workDir string) (*WriteTx, []Finding, error) {
	return beginWrite(workDir, func(string) error { return nil })
}

// beginWrite acquires the repository lock, checks clean Shall files and pre-check integrity.
// Signal guarding is acquired lazily when local mutations begin so network calls and
// interactive conflict dialogs stay immediately interruptible by Ctrl-C.
// Caller MUST call tx.Close (typically via defer).
// Ref: gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func beginWrite(workDir string, require func(top string) error) (*WriteTx, []Finding, error) {
	top, common, err := gitx.FindRepoRoot(workDir)
	if err != nil {
		return nil, nil, fmt.Errorf("not inside a Shall repository: %w", err)
	}
	if _, err := os.Stat(filepath.Join(top, "shall.toml")); err != nil {
		return nil, nil, errors.New("not a Shall repository (shall.toml not found)")
	}
	if err := require(top); err != nil {
		return nil, nil, err
	}
	gitx.RenewHooksIfOutdated(top, common)
	lock, err := AcquireLock(common)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire lock: %w", err)
	}
	fail := func(findings []Finding, err error) (*WriteTx, []Finding, error) {
		lock.Release()
		return nil, findings, err
	}

	dirty, err := gitx.ShallUncommittedFiles(top)
	if err != nil {
		return fail(nil, err)
	}
	if len(dirty) > 0 {
		return fail(nil, fmt.Errorf("uncommitted changes in Shall files: %s", strings.Join(dirty, ", ")))
	}

	r, err := LoadFromStore(&FSStore{Root: top}, top, common, false)
	if err != nil {
		return fail(nil, err)
	}

	chk := r.Check()
	if chk.HasBlockingErrors() {
		return fail(chk.Errors, errors.New("repository has integrity errors; run shall check or shall recover"))
	}

	author, err := gitx.Author(top)
	if err != nil {
		return fail(nil, err)
	}
	author, err = core.NormalizeString(author)
	if err != nil {
		return fail(nil, fmt.Errorf("invalid git author: %w", err))
	}

	agent := ""
	if rawAgent := os.Getenv("SHALL_AGENT"); rawAgent != "" {
		n, nerr := core.NormalizeString(rawAgent)
		if nerr != nil {
			return fail(nil, fmt.Errorf("invalid SHALL_AGENT: %w", nerr))
		}
		agent = n
	}

	date, err := gitx.AuthorDate()
	if err != nil {
		return fail(nil, err)
	}

	return &WriteTx{
		Repo:   r,
		Lock:   lock,
		Date:   date,
		Author: author,
		Agent:  agent,
	}, nil, nil
}

// MarkDirty marks that the transaction has modified Shall files on disk so Close will roll back if uncommitted.
func (tx *WriteTx) MarkDirty() error {
	if err := tx.beginChange(); err != nil {
		return err
	}
	tx.wrote = true
	return nil
}

// Close rolls back any uncommitted writes, releases the repository lock, and releases the signal guard.
func (tx *WriteTx) Close() {
	if tx == nil {
		return
	}
	if tx.wrote && !tx.committed && tx.Repo != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			fmt.Fprintf(os.Stderr, "shall: rollback failed (run shall recover): %v\n", rbErr)
		}
	}
	tx.endChange()
	if tx.Lock != nil {
		tx.Lock.Release()
		tx.Lock = nil
	}
	if tx.releaseSig != nil {
		tx.releaseSig()
		tx.releaseSig = nil
	}
}

// Rollback reverts all uncommitted changes to Shall files and reports any error.
// Ref: gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func (tx *WriteTx) Rollback() error {
	if tx == nil || tx.Repo == nil {
		return nil
	}
	if err := tx.beginChange(); err != nil {
		return err
	}
	defer tx.endChange()
	tx.wrote = false
	return gitx.RollbackShallFiles(tx.Repo.Root)
}

// RollbackWithErr rolls back uncommitted Shall changes and combines any rollback error with err.
// Ref: tnmxqnykgzmyjwwv:9cb7fa4f08517ad5d8e456df193c2410442df8069813b69507a93d0669536b24
func (tx *WriteTx) RollbackWithErr(err error) error {
	if rbErr := tx.Rollback(); rbErr != nil {
		return fmt.Errorf("%w (could not restore previous state; run shall recover: %w)", err, rbErr)
	}
	return err
}

// Commit reloads the repository, runs post-checks, and commits if valid.
// On post-check failure or interruption, rolls back and returns any rollback error too.
func (tx *WriteTx) Commit(message string) (string, *Repository, *CheckResult, error) {
	if err := tx.beginChange(); err != nil {
		return "", nil, nil, err
	}
	if gitx.IsInterrupted() {
		return "", nil, nil, tx.RollbackWithErr(gitx.ErrInterrupted)
	}
	after, err := LoadFromStore(&FSStore{Root: tx.Repo.Root}, tx.Repo.Root, tx.Repo.GitCommonDir, false)
	if err != nil {
		return "", nil, nil, tx.RollbackWithErr(err)
	}
	if gitx.IsInterrupted() {
		return "", nil, nil, tx.RollbackWithErr(gitx.ErrInterrupted)
	}
	chk := after.Check()
	if chk.HasBlockingErrors() {
		return "", nil, chk, tx.RollbackWithErr(errors.New("operation would leave repository invalid"))
	}
	commit, err := gitx.StageAndCommit(tx.Repo.Root, message, tx.Date)
	if err != nil {
		return "", nil, nil, tx.RollbackWithErr(err)
	}
	tx.committed = true
	tx.wrote = false
	tx.endChange()
	return commit, after, chk, nil
}

// WriteConfig writes shall.toml to disk.
func (tx *WriteTx) WriteConfig(cfg *core.Config) error {
	if err := tx.MarkDirty(); err != nil {
		return err
	}
	b, err := core.FormatConfig(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tx.Repo.Root, "shall.toml"), b, 0644)
}

// WriteTermFile writes terms/<hash>.toml to disk.
func (tx *WriteTx) WriteTermFile(t *core.Term) error {
	if err := tx.MarkDirty(); err != nil {
		return err
	}
	dir := filepath.Join(tx.Repo.Root, "terms")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	h := core.TermHash(t.Term)
	return os.WriteFile(filepath.Join(dir, h+".toml"), core.FormatTermTOML(t), 0644)
}

// WriteRequirementFiles writes requirement.toml, log.toml, optional old version file, and updates shall.index.
func (tx *WriteTx) WriteRequirementFiles(req *core.Requirement, logEntries []core.LogEntry, saveOldVersion *core.Content, oldVerHash string) error {
	if err := tx.MarkDirty(); err != nil {
		return err
	}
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
// Ref: grypkswppzyzwhzg:c9fab3c5b8bab2e63d4e6d3402107a3bfe98680df159514b4c2867e468483e3f, nhgmjzkwzzvgtxhs:ec1ebac6aa9d0beb02db6d4fa461e85ada3776dfbb6006ebbc3bffbe377bbd39, typxyzqrqttvmjmp:f59fba60f2b8ed87920d3a41b9dbd5ff5aa6d1f3240c23666733bd416fb46617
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
// Ref: vhsmjjntrxnjkkvs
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
					Message: fmt.Sprintf("requirement %s (%s) %s %s (%s)", core.FormatReqID(id), lr.Req.Status, l.Type, core.FormatReqID(l.Target), tLR.Req.Status),
					IDs:     []string{id},
				})
			}
		}
	}
	return out
}
