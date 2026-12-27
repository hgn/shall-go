package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

type outdatedEntry struct {
	Anchor   string   `json:"anchor"`
	Results  []string `json:"results"`
	Current  string   `json:"current,omitempty"`
	Status   string   `json:"status,omitempty"`
	Messages []string `json:"messages,omitempty"`
}

// cmdOutdated implements `shall outdated <anchor>... [--snapshot <snap> | --commit <c> | --branch <b>] [--json]`.
// Ref: 367ac511, 904294ee, 5e108f43, 2822514c, ee4611d6, 89ddb3f7, 52973142, 56e9da24, 9d5f32bf, 12b0dbc7, 99b55e14, 3efea617, ae2d7bad, 162fde69, 3aef482e, 7590206c, e684e845
func (a *App) cmdOutdated(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "snapshot"},
		{Name: "commit"},
		{Name: "branch"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) == 0 {
		return 2, errors.New("usage: shall outdated <anchor>... [--snapshot <snapshot> | --commit <commit> | --branch <branch>]")
	}
	stateOptCount := 0
	if p.HasFlag("snapshot") {
		stateOptCount++
	}
	if p.HasFlag("commit") {
		stateOptCount++
	}
	if p.HasFlag("branch") {
		stateOptCount++
	}
	if stateOptCount > 1 {
		return 2, errors.New("only one of --snapshot, --commit, and --branch may be given")
	}

	// Expand "-" from stdin (52973142)
	var anchors []string
	stdinUsed := p.StdinUsed
	for _, arg := range p.Args {
		if arg == "-" {
			if stdinUsed {
				return 2, errors.New("standard input (-) can only be used once per command")
			}
			stdinUsed = true
			b, err := io.ReadAll(a.Stdin)
			if err != nil {
				return 2, err
			}
			anchors = append(anchors, strings.Fields(string(b))...)
		} else {
			anchors = append(anchors, arg)
		}
	}

	// Refuse any ID without a version (89ddb3f7)
	for _, anc := range anchors {
		idx := strings.IndexByte(anc, ':')
		if idx <= 0 || idx == len(anc)-1 {
			return 2, fmt.Errorf("invalid anchor %q: must have form <id>:<version>", anc)
		}
	}

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	var targetRepo *repo.Repository
	var comparedWith map[string]any
	var extraErrs []repo.Finding
	isCommitTarget := false

	switch {
	case p.HasFlag("snapshot"):
		snap, serr := r.ResolveSnapshot(p.Flags["snapshot"])
		if serr != nil {
			return 2, serr
		}
		sr, sErrs, rerr := r.ReconstructAtSnapshot(snap)
		if rerr != nil {
			return 2, rerr
		}
		targetRepo = sr
		comparedWith = map[string]any{"snapshot": snap.Meta.ID}
		extraErrs = append(extraErrs, sErrs...)
	case p.HasFlag("commit"):
		cr, commit, cerr := openCommitForCompare(r, p.Flags["commit"])
		if cerr != nil {
			return 2, cerr
		}
		targetRepo = cr
		comparedWith = map[string]any{"commit": commit}
		isCommitTarget = true
	case p.HasFlag("branch"):
		brName := p.Flags["branch"]
		commitOut, cerr := gitx.Run(r.Root, nil, "--no-replace-objects", "rev-parse", "--verify", "refs/heads/"+brName)
		if cerr != nil {
			return 2, fmt.Errorf("unknown branch %q", brName)
		}
		cr, commit, cerr := openCommitForCompare(r, strings.TrimSpace(commitOut))
		if cerr != nil {
			return 2, cerr
		}
		targetRepo = cr
		comparedWith = map[string]any{"commit": commit}
		isCommitTarget = true
	default:
		// Compare with checked-out commit (9d5f32bf)
		head, herr := gitx.HeadCommit(r.Root)
		if herr != nil {
			return 2, herr
		}
		cr, commit, cerr := openCommitForCompare(r, head)
		if cerr != nil {
			return 2, cerr
		}
		targetRepo = cr
		comparedWith = map[string]any{"commit": commit}
		isCommitTarget = true
	}

	// Check errors for requirements referenced by anchors (3efea617)
	var chk *repo.CheckResult
	if isCommitTarget {
		chk = targetRepo.Check()
	}

	currentCount := 0
	outdatedList := []outdatedEntry{}
	namedReqIDs := map[string]bool{}

	for _, rawAnc := range anchors {
		idx := strings.IndexByte(rawAnc, ':')
		idPart := rawAnc[:idx]
		verPart := rawAnc[idx+1:]

		fullID, rerr := targetRepo.ResolveID(idPart, true)
		if rerr != nil {
			// 99b55e14: output unknown anchor exactly as given
			outdatedList = append(outdatedList, outdatedEntry{
				Anchor:  rawAnc,
				Results: []string{"unknown"},
			})
			continue
		}
		lr, _ := targetRepo.FindRequirement(fullID)
		if lr == nil || lr.Req == nil {
			outdatedList = append(outdatedList, outdatedEntry{
				Anchor:  rawAnc,
				Results: []string{"unknown"},
			})
			continue
		}
		namedReqIDs[fullID] = true

		fullVer, verr := repo.ResolveVersion(lr, verPart)
		if verr != nil {
			// Version does not exist in compared state -> unknown (2822514c, 3aef482e)
			outdatedList = append(outdatedList, outdatedEntry{
				Anchor:  rawAnc,
				Results: []string{"unknown"},
				Current: fullID + ":" + lr.Version,
				Status:  lr.Req.Status,
			})
			continue
		}

		var results []string
		isChanged := fullVer != lr.Version
		isEnded := lr.Req.Status == core.StatusRejected || lr.Req.Status == core.StatusRetired
		if isChanged {
			results = append(results, "changed")
		}
		if isEnded {
			results = append(results, "ended")
		}
		if len(results) == 0 {
			currentCount++
			continue
		}

		entry := outdatedEntry{
			Anchor:  fullID + ":" + fullVer,
			Results: results,
			Current: fullID + ":" + lr.Version,
			Status:  lr.Req.Status,
		}
		if isChanged {
			entry.Messages = contentChangeMessagesSince(lr.Log, fullVer)
		}
		outdatedList = append(outdatedList, entry)
	}

	var reqErrs []repo.Finding
	reqErrs = append(reqErrs, extraErrs...)
	if chk != nil {
		for _, e := range chk.Errors {
			for _, id := range e.IDs {
				if namedReqIDs[id] {
					reqErrs = append(reqErrs, e)
					break
				}
			}
		}
	}

	exitCode := 0
	if len(outdatedList) > 0 {
		exitCode = 1
	}

	if p.Bools["json"] {
		out := map[string]any{
			"compared-with": comparedWith,
			"current":       currentCount,
			"outdated":      outdatedList,
		}
		if len(reqErrs) > 0 {
			out["errors"] = reqErrs
		}
		return exitCode, WriteJSON(a.Stdout, out)
	}

	if len(outdatedList) == 0 {
		fmt.Fprintf(a.Stdout, "All %d anchor(s) are current.\n", currentCount)
	} else {
		for _, o := range outdatedList {
			fmt.Fprintf(a.Stdout, "%s  [%s]", o.Anchor, strings.Join(o.Results, ", "))
			if o.Current != "" {
				fmt.Fprintf(a.Stdout, " -> %s (%s)", o.Current, o.Status)
			}
			fmt.Fprintln(a.Stdout)
			for _, m := range o.Messages {
				fmt.Fprintf(a.Stdout, "  - %s\n", m)
			}
		}
	}
	if len(reqErrs) > 0 {
		PrintFindingsText(a.Stdout, reqErrs, nil)
	}
	return exitCode, nil
}

// contentChangeMessagesSince returns the messages of log entries that changed the content,
// excluding all entries with version == anchorVer and all their predecessors.
// Ref: 56e9da24-761f-49ff-9849-291416e6ee46
func contentChangeMessagesSince(entries []core.LogEntry, anchorVer string) []string {
	byID := make(map[string]core.LogEntry, len(entries))
	for _, e := range entries {
		byID[e.ID] = e
	}

	excluded := map[string]bool{}
	var markAncestors func(id string)
	markAncestors = func(id string) {
		if excluded[id] {
			return
		}
		excluded[id] = true
		if e, ok := byID[id]; ok {
			for _, p := range e.Prev {
				markAncestors(p)
			}
		}
	}
	for _, e := range entries {
		if e.Version == anchorVer {
			markAncestors(e.ID)
		}
	}

	msgs := []string{}
	for _, e := range entries {
		if excluded[e.ID] {
			continue
		}
		if len(e.Prev) == 0 {
			msgs = append(msgs, e.Message)
			continue
		}
		prevEntry, ok := byID[e.Prev[0]]
		if !ok || prevEntry.Version != e.Version {
			msgs = append(msgs, e.Message)
		}
	}
	return msgs
}
