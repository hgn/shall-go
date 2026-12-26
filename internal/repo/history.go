package repo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// CommitSoundness summarizes the soundness of one commit in history.
type CommitSoundness struct {
	Commit          string
	Ignored         bool
	UnknownSpec     bool
	Sound           bool
	HasBlockingErrs bool
	MissingReqs     []string
	MissingEntries  map[string][]string // reqID -> missing log entry IDs
	MissingSnaps    []string
}

// HistoryReport holds the full history evaluation from root (or stopCommit) up to headCommit.
type HistoryReport struct {
	Head     string
	Shallow  bool
	ByCommit map[string]*CommitSoundness
	Order    []string // topological order (oldest to newest)
	Errors   []Finding
	Notices  []Finding
}

// CheckHistory examines the history leading to HEAD.
// Ref: 0174dd4b, 09353292, 0edae7f3, 4ad45c76, 4e693566, 5eb2c1dd, 76a9cf94, c802b646
func (r *Repository) CheckHistory() (*CheckResult, error) {
	head, err := gitx.HeadCommit(r.Root)
	if err != nil {
		return nil, err
	}
	rep, err := AnalyzeHistory(r.Root, r.GitCommonDir, head, "")
	if err != nil {
		return nil, err
	}
	return &CheckResult{
		Errors:  rep.Errors,
		Notices: rep.Notices,
	}, nil
}

// AnalyzeHistory evaluates soundness of all commits reachable from headCommit
// (or from baseCommit..headCommit if baseCommit != "", including baseCommit itself).
func AnalyzeHistory(gitDir, gitCommonDir, headCommit, baseCommit string) (*HistoryReport, error) {
	rep := &HistoryReport{
		Head:     headCommit,
		ByCommit: make(map[string]*CommitSoundness),
	}

	// Check if shallow repository (4e693566)
	if out, err := gitx.Run(gitDir, nil, "rev-parse", "--is-shallow-repository"); err == nil {
		if strings.TrimSpace(out) == "true" {
			rep.Shallow = true
		}
	}
	if _, err := os.Stat(filepath.Join(gitCommonDir, "shallow")); err == nil {
		rep.Shallow = true
	}

	revRange := headCommit
	if baseCommit != "" {
		revRange = baseCommit + "^.." + headCommit
		// If baseCommit is a root commit, baseCommit^ doesn't exist
		if _, err := gitx.Run(gitDir, nil, "--no-replace-objects", "rev-parse", "--verify", baseCommit+"^"); err != nil {
			revRange = headCommit
		}
	}

	out, err := gitx.Run(gitDir, nil, "--no-replace-objects", "rev-list", "--topo-order", "--reverse", "--parents", revRange)
	if err != nil {
		return nil, err
	}

	type commitNode struct {
		hash    string
		parents []string
	}
	var nodes []commitNode
	inScope := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		c := fields[0]
		nodes = append(nodes, commitNode{hash: c, parents: fields[1:]})
		inScope[c] = true
		rep.Order = append(rep.Order, c)
	}

	type commitInventory struct {
		logEntries map[string]map[string]bool // reqID -> set of log entry IDs
		snapshots  map[string]bool            // snapshot IDs
	}

	hasShall := map[string]bool{}
	nearestSound := map[string][]string{}
	inventories := map[string]*commitInventory{}

	for _, node := range nodes {
		c := node.hash
		cs := &CommitSoundness{
			Commit:         c,
			MissingEntries: map[string][]string{},
		}
		rep.ByCommit[c] = cs

		// Determine if c or any ancestor has shall.toml (0edae7f3)
		parentHasShall := false
		for _, p := range node.parents {
			if hasShall[p] {
				parentHasShall = true
				break
			}
		}
		if !parentHasShall && !HasFileInCommit(gitDir, c, "shall.toml") {
			cs.Ignored = true
			continue
		}
		hasShall[c] = true

		// Gather nearest sound ancestors (09353292)
		nsSet := map[string]bool{}
		for _, p := range node.parents {
			if !inScope[p] {
				continue
			}
			if pcs := rep.ByCommit[p]; pcs != nil && pcs.Sound {
				nsSet[p] = true
			} else {
				for _, anc := range nearestSound[p] {
					nsSet[anc] = true
				}
			}
		}
		var nsList []string
		for a := range nsSet {
			nsList = append(nsList, a)
		}
		sort.Strings(nsList)
		nearestSound[c] = nsList

		// Load commit tree (ignoring partners to avoid remote-missing noise; remote-missing doesn't affect soundness)
		store, err := NewGitTreeStore(gitDir, c)
		if err != nil {
			cs.HasBlockingErrs = true
			continue
		}
		cr, err := LoadFromStore(store, "", gitCommonDir, true)
		if err != nil {
			var unk *core.UnknownSpecVersionError
			if errors.As(err, &unk) {
				cs.UnknownSpec = true
				cs.HasBlockingErrs = true
				continue
			}
			cs.HasBlockingErrs = true
			continue
		}

		// Load partners at this commit if needed for link-target checks
		if cr.Config != nil && len(cr.Config.Remotes) > 0 && gitCommonDir != "" {
			cr.loadPartners(cr.Config.Remotes, "", gitCommonDir, map[string]bool{})
		}

		chk := cr.Check()
		if chk.HasBlockingErrors() {
			cs.HasBlockingErrs = true
		}

		inv := &commitInventory{
			logEntries: make(map[string]map[string]bool, len(cr.Reqs)),
			snapshots:  make(map[string]bool, len(cr.Snapshots)),
		}
		for id, lr := range cr.Reqs {
			m := make(map[string]bool, len(lr.Log))
			for _, e := range lr.Log {
				m[e.ID] = true
			}
			inv.logEntries[id] = m
		}
		for _, s := range cr.Snapshots {
			inv.snapshots[s.Meta.ID] = true
		}
		inventories[c] = inv

		// Check monotonicity against every nearest sound ancestor
		missingReqSet := map[string]bool{}
		missingEntrySet := map[string]map[string]bool{}
		missingSnapSet := map[string]bool{}

		for _, anc := range nsList {
			ancInv := inventories[anc]
			if ancInv == nil {
				continue
			}
			for reqID, ancEntries := range ancInv.logEntries {
				curEntries, ok := inv.logEntries[reqID]
				if !ok {
					missingReqSet[reqID] = true
					continue
				}
				for eid := range ancEntries {
					if !curEntries[eid] {
						if missingEntrySet[reqID] == nil {
							missingEntrySet[reqID] = map[string]bool{}
						}
						missingEntrySet[reqID][eid] = true
					}
				}
			}
			for sid := range ancInv.snapshots {
				if !inv.snapshots[sid] {
					missingSnapSet[sid] = true
				}
			}
		}

		for id := range missingReqSet {
			cs.MissingReqs = append(cs.MissingReqs, id)
		}
		sort.Strings(cs.MissingReqs)
		for id, em := range missingEntrySet {
			var list []string
			for eid := range em {
				list = append(list, eid)
			}
			sort.Strings(list)
			cs.MissingEntries[id] = list
		}
		for sid := range missingSnapSet {
			cs.MissingSnaps = append(cs.MissingSnaps, sid)
		}
		sort.Strings(cs.MissingSnaps)

		if !cs.HasBlockingErrs && len(cs.MissingReqs) == 0 && len(cs.MissingEntries) == 0 && len(cs.MissingSnaps) == 0 {
			cs.Sound = true
		}
	}

	if rep.Shallow {
		rep.Notices = append(rep.Notices, Finding{
			Code:    "history-incomplete",
			Message: "repository history is shallow and could only be examined up to the shallow boundary",
			IDs:     []string{},
		})
	}

	headCS := rep.ByCommit[headCommit]
	if headCS != nil && !headCS.Ignored {
		if !headCS.Sound {
			var parts []string
			var ids []string
			idSet := map[string]bool{}
			if len(headCS.MissingReqs) > 0 {
				parts = append(parts, fmt.Sprintf("missing requirements: %s", strings.Join(headCS.MissingReqs, ", ")))
				for _, id := range headCS.MissingReqs {
					if !idSet[id] {
						idSet[id] = true
						ids = append(ids, id)
					}
				}
			}
			if len(headCS.MissingEntries) > 0 {
				var rids []string
				for id := range headCS.MissingEntries {
					rids = append(rids, id)
					if !idSet[id] {
						idSet[id] = true
						ids = append(ids, id)
					}
				}
				sort.Strings(rids)
				var eParts []string
				for _, id := range rids {
					eParts = append(eParts, fmt.Sprintf("%s (%s)", id, strings.Join(headCS.MissingEntries[id], ", ")))
				}
				parts = append(parts, fmt.Sprintf("missing log entries: %s", strings.Join(eParts, "; ")))
			}
			if len(headCS.MissingSnaps) > 0 {
				parts = append(parts, fmt.Sprintf("missing snapshots: %s", strings.Join(headCS.MissingSnaps, ", ")))
			}
			if len(parts) == 0 {
				parts = append(parts, "current commit has integrity errors")
			}
			sort.Strings(ids)
			if ids == nil {
				ids = []string{}
			}
			rep.Errors = append(rep.Errors, Finding{
				Code:    "history",
				Message: fmt.Sprintf("current commit is not sound: %s", strings.Join(parts, "; ")),
				IDs:     ids,
			})
		} else {
			// Check if any earlier non-ignored commit was not sound (76a9cf94)
			earlierUnsound := false
			for _, c := range rep.Order {
				if c == headCommit {
					continue
				}
				cs := rep.ByCommit[c]
				if cs != nil && !cs.Ignored && !cs.Sound {
					earlierUnsound = true
					break
				}
			}
			if earlierUnsound {
				rep.Notices = append(rep.Notices, Finding{
					Code:    "history-repaired",
					Message: "an earlier commit was not sound, but the current commit is sound",
					IDs:     []string{},
				})
			}
		}
	}

	return rep, nil
}
