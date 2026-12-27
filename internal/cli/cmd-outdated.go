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
// Ref: kpqtwnhhqxsvyzkg:bfe63d9a8df6285d6a6b956de69acdd029f0e13ade2ed6f207bf913fdade5f25, sgmjsmyytszzwvgq:c9638667838f686b4d70d8f7edd93922788e4268620bd71d99e39dd5f6459569, nyhgrzmksjrwgzjy:79a5f37524cf01749ab40e9413fdff8f42b08192d22efbaa25edc8d623936704, jrjjnhmwnwyhqjnp:a0bf219836f820e3a8c2b1bce81c59c20b93d29d3db96035a985aa5726d67640, yymphhxpzgjpnmrp:3f983bc170b6b501e3adb2f011d361ec2e19f6e60db96031de597211b90f0a13, rsxxvkzqhwryhspt:f510e8fe3080f24fb34d9b1c30ec35c9d23ad9d1ba32fd716b5c44747ef6f85b, njsqkhmjpzpxnzhs:e3262b02cd4f921b4f28bd61c6de2ea10b4073fca2e4163a21901de168d418f5, npysxtjmqphzszzr:f1907620dbc39e71cccd58c23c44a0b2bb166bb0727f56492462f51b61b59068, sxnzkjvzktvvpnsr:ee1ffe4fe582f42a03abf771be350164c674b72e2013f67eb72ab82f6f9fb9e3, hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb, ssvnnyhmgsvjxgjz:7f4af6e3e2e979e89b7430fb39761bf26d460003ea49b6e8004fd2d628575703, kyzytphqvzrmqkjg:65914b060fd13afeea3c3dc51db7d736d2ac6524eccb563f9d176abd0eb50590, tyjxqvtxzhxyvpns:f14116e1571574e6b82c419d5dbffacce2aff50d871ef49b55a620d547a67e18, hpjzxypshvmrxzsy:890f749322432a38c9094eb2ac6a08122d986ad687eb35859cbf6d70cd1e2a45, ktyzmrjywphsgjtv:aeced08ea90ad76e141e6512677c672085e137fe380e2b5dd4152542ac993762, qnsgjgpwprjpkgss:f0df3f9b9153fc6092d0b551aeb40c9527459d1643c6815d289d3ca09973a672, yprmyrmnvvsgntqw:de3141aba02857035e9c0343c88ddb24a5907a8eac2744d52b7b180fd2607164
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

	// Expand "-" from stdin (njsqkhmjpzpxnzhs:e3262b02cd4f921b4f28bd61c6de2ea10b4073fca2e4163a21901de168d418f5)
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

	// Refuse any ID without a version (rsxxvkzqhwryhspt:f510e8fe3080f24fb34d9b1c30ec35c9d23ad9d1ba32fd716b5c44747ef6f85b)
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
		commitHash, cerr := gitx.ResolveBranchCommit(r.Root, brName)
		if cerr != nil {
			return 2, cerr
		}
		cr, commit, cerr := openExactCommitForCompare(r, commitHash)
		if cerr != nil {
			return 2, cerr
		}
		targetRepo = cr
		comparedWith = map[string]any{"commit": commit}
		isCommitTarget = true
	default:
		// Compare with checked-out commit (sxnzkjvzktvvpnsr:ee1ffe4fe582f42a03abf771be350164c674b72e2013f67eb72ab82f6f9fb9e3)
		head, herr := gitx.HeadCommit(r.Root)
		if herr != nil {
			return 2, herr
		}
		cr, commit, cerr := openExactCommitForCompare(r, head)
		if cerr != nil {
			return 2, cerr
		}
		targetRepo = cr
		comparedWith = map[string]any{"commit": commit}
		isCommitTarget = true
	}

	// Check errors for requirements referenced by anchors (kyzytphqvzrmqkjg:65914b060fd13afeea3c3dc51db7d736d2ac6524eccb563f9d176abd0eb50590)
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
			// ssvnnyhmgsvjxgjz:7f4af6e3e2e979e89b7430fb39761bf26d460003ea49b6e8004fd2d628575703: output unknown anchor exactly as given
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
			// Version does not exist in compared state -> unknown (jrjjnhmwnwyhqjnp:a0bf219836f820e3a8c2b1bce81c59c20b93d29d3db96035a985aa5726d67640, ktyzmrjywphsgjtv:aeced08ea90ad76e141e6512677c672085e137fe380e2b5dd4152542ac993762)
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
// Ref: npysxtjmqphzszzr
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
