package cli

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdDiff implements `shall diff --since-snapshot|--since-commit|--since-branch <ref> [--until-snapshot|--until-commit|--until-branch <ref>]`
// and `shall diff <anchor> <anchor>`.
// Ref: mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1, yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163, hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb, pwmjmnqmjztrhkzs:78989a239e42ddbf4b3f3a5342e7e7d69de527361eb019b9238c97039bd585bb, ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584, rgvqsnyjjmptkvxh:bc54a1687d1bf4abfc9f4b61e6dc62b387c5b5ec1fdbb036a94eea647c7982c3, zrzngyqqxpzmpqsn:228b2e475d75837f414b24fbbf1ab04630b5ddeecdc1939666af721d454fa6af, kzsgjjxjqjgktzwx:5047d3e78dd25fccf4f2ec4372432d7720869b9306f1bde13706319430cc026c, hvwthhpvwyhwrqkh:9f6c420cb0ddccf842627335c5fd7ba12ba5794effe739a89d2db6d9d12bb11f, gtpnjzytstjvhhtz:5b7ada49dcb1baad42b6e7fdad4f3e627186c18043d5ec2396dc201a5c022c57, trjgqnpghhqythtx:5945a3e864f884accc800902ce08fa4a4d6b86436c94b946131a138db98421bc, mjvytzrrqtvxsqhp:ffc791d9426cdbf9ddf55f7b039e22a7757eaa5cd311b531ef5508126b4d64e4, mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4, yprmyrmnvvsgntqw:de3141aba02857035e9c0343c88ddb24a5907a8eac2744d52b7b180fd2607164
func (a *App) cmdDiff(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "since-snapshot"},
		{Name: "since-commit"},
		{Name: "since-branch"},
		{Name: "until-snapshot"},
		{Name: "until-commit"},
		{Name: "until-branch"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}

	sinceCount := boolCount(p.HasFlag("since-snapshot"), p.HasFlag("since-commit"), p.HasFlag("since-branch"))
	untilCount := boolCount(p.HasFlag("until-snapshot"), p.HasFlag("until-commit"), p.HasFlag("until-branch"))

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	if sinceCount > 0 || untilCount > 0 {
		return a.runStateDiff(r, p, sinceCount, untilCount)
	}

	if len(p.Args) != 2 {
		return 2, errors.New("usage: shall diff --since-snapshot|--since-commit|--since-branch <ref> [--until-snapshot|--until-commit|--until-branch <ref>] | shall diff <anchor> <anchor>")
	}
	a1, err := resolveDiffAnchor(r, p.Args[0])
	if err != nil {
		return 2, err
	}
	a2, err := resolveDiffAnchor(r, p.Args[1])
	if err != nil {
		return 2, err
	}
	return a.diffAnchors(r, a1, a2, p.Bools["json"])
}

func (a *App) runStateDiff(r *repo.Repository, p *ParsedArgs, sinceCount, untilCount int) (int, error) {
	if len(p.Args) > 0 {
		return 2, errors.New("diff state options cannot be combined with anchor arguments")
	}
	if sinceCount > 1 {
		return 2, errors.New("only one of --since-snapshot, --since-commit, and --since-branch may be given")
	}
	if sinceCount == 0 {
		return 2, errors.New("diff requires --since-snapshot, --since-commit, or --since-branch")
	}
	if untilCount > 1 {
		return 2, errors.New("only one of --until-snapshot, --until-commit, and --until-branch may be given")
	}

	r1, errs1, fromRef, err := resolveCompareState(r, p, "since-")
	if err != nil {
		return 2, err
	}
	var r2 *repo.Repository
	var errs2 []repo.Finding
	var toRef any
	if untilCount > 0 {
		var toMap map[string]any
		r2, errs2, toMap, err = resolveCompareState(r, p, "until-")
		if err != nil {
			return 2, err
		}
		toRef = toMap
	} else {
		head, herr := gitx.HeadCommit(r.Root)
		if herr != nil {
			return 2, herr
		}
		r2, _, err = openExactCommitForCompare(r, head)
		if err != nil {
			return 2, err
		}
	}
	return a.diffStates(r1, r2, fromRef, toRef, append(errs1, errs2...), p.Bools["json"])
}

func resolveCompareState(r *repo.Repository, p *ParsedArgs, prefix string) (*repo.Repository, []repo.Finding, map[string]any, error) {
	switch {
	case p.HasFlag(prefix + "snapshot"):
		snap, err := r.ResolveSnapshot(p.Flags[prefix+"snapshot"])
		if err != nil {
			return nil, nil, nil, err
		}
		sr, sErrs, err := r.ReconstructAtSnapshot(snap)
		if err != nil {
			return nil, nil, nil, err
		}
		return sr, sErrs, map[string]any{"snapshot": snap.Meta.ID}, nil
	case p.HasFlag(prefix + "commit"):
		cr, hash, err := openCommitForCompare(r, p.Flags[prefix+"commit"])
		if err != nil {
			return nil, nil, nil, err
		}
		return cr, nil, map[string]any{"commit": hash}, nil
	default:
		commitHash, err := gitx.ResolveBranchCommit(r.Root, p.Flags[prefix+"branch"])
		if err != nil {
			return nil, nil, nil, err
		}
		cr, hash, err := openExactCommitForCompare(r, commitHash)
		if err != nil {
			return nil, nil, nil, err
		}
		return cr, nil, map[string]any{"commit": hash}, nil
	}
}

func boolCount(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

func openCommitForCompare(r *repo.Repository, ref string) (*repo.Repository, string, error) {
	commit, err := gitx.ResolveCommitID(r.Root, ref)
	if err != nil {
		return nil, "", err
	}
	return openExactCommitForCompare(r, commit)
}

func openExactCommitForCompare(r *repo.Repository, commit string) (*repo.Repository, string, error) {
	// hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb: fail if the commit contains no Shall repository
	if !repo.HasFileInCommit(r.Root, commit, "shall.toml") {
		return nil, "", fmt.Errorf("commit %s does not contain a Shall repository", commit)
	}
	cr, err := repo.OpenAtCommit(r.Root, commit, r.GitCommonDir)
	if err != nil {
		return nil, "", err
	}
	return cr, commit, nil
}

type resolvedAnchor struct {
	ID      string
	Version string
	LR      *repo.LoadedReq
	Content core.Content
}

func resolveDiffAnchor(r *repo.Repository, arg string) (*resolvedAnchor, error) {
	idPart := arg
	verPart := ""
	if idx := strings.IndexByte(arg, ':'); idx >= 0 {
		idPart = arg[:idx]
		verPart = arg[idx+1:]
	}
	fullID, err := r.ResolveID(idPart, true)
	if err != nil {
		return nil, err
	}
	lr, _ := r.FindRequirement(fullID)
	if lr == nil || lr.Req == nil {
		return nil, fmt.Errorf("requirement %s cannot be read", core.FormatReqID(fullID))
	}
	ver := lr.Version
	if verPart != "" {
		ver, err = repo.ResolveVersion(lr, verPart)
		if err != nil {
			return nil, err
		}
	}
	return &resolvedAnchor{
		ID:      fullID,
		Version: ver,
		LR:      lr,
		Content: lr.Versions[ver],
	}, nil
}

func (a *App) diffAnchors(r *repo.Repository, a1, a2 *resolvedAnchor, jsonMode bool) (int, error) {
	if jsonMode {
		m1 := repo.BuildReqMap(r, r.Config, a1.LR, a1.Content, a1.Version, repo.ViewOptions{})
		m2 := repo.BuildReqMap(r, r.Config, a2.LR, a2.Content, a2.Version, repo.ViewOptions{})
		out := map[string]any{
			"from": map[string]any{
				"anchor":  core.FormatReqID(a1.ID) + ":" + a1.Version,
				"content": m1["content"],
			},
			"to": map[string]any{
				"anchor":  core.FormatReqID(a2.ID) + ":" + a2.Version,
				"content": m2["content"],
			},
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	outf(a.Stdout, "--- %s:%s\n+++ %s:%s\n", core.FormatShortReqID(a1.ID, 8), Shorten(a1.Version, 4), core.FormatShortReqID(a2.ID, 8), Shorten(a2.Version, 4))
	if a1.Content.Text != a2.Content.Text {
		outf(a.Stdout, "- text: %s\n+ text: %s\n", a1.Content.Text, a2.Content.Text)
	}
	if a1.Content.Formal != a2.Content.Formal || a1.Content.FormalLanguage != a2.Content.FormalLanguage {
		outf(a.Stdout, "- formal (%s): %s\n+ formal (%s): %s\n", a1.Content.FormalLanguage, a1.Content.Formal, a2.Content.FormalLanguage, a2.Content.Formal)
	}
	if !reflect.DeepEqual(a1.Content.Attachments, a2.Content.Attachments) {
		outf(a.Stdout, "  attachments differ (%d -> %d)\n", len(a1.Content.Attachments), len(a2.Content.Attachments))
	}
	if !reflect.DeepEqual(a1.Content.Custom, a2.Content.Custom) {
		outf(a.Stdout, "  custom content fields differ\n")
	}
	if a1.Version == a2.Version {
		outln(a.Stdout, "No differences.")
	}
	return 0, nil
}

type diffChangedItem struct {
	ID     string   `json:"id"`
	From   string   `json:"from"`
	To     string   `json:"to"`
	Fields []string `json:"fields"`
}

type diffAffectedItem struct {
	ID    string      `json:"id"`
	Links []core.Link `json:"links"`
}

func (a *App) diffStates(r1, r2 *repo.Repository, fromRef map[string]any, toRef any, allErrs []repo.Finding, jsonMode bool) (int, error) {
	newIDs, missingIDs, changedList, affectedList := computeStateDiff(r1, r2)

	if jsonMode {
		out := map[string]any{
			"from":     fromRef,
			"to":       toRef,
			"new":      newIDs,
			"missing":  missingIDs,
			"changed":  changedList,
			"affected": affectedList,
		}
		if len(allErrs) > 0 {
			out["errors"] = allErrs
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	a.printStateDiffText(newIDs, missingIDs, changedList, affectedList, allErrs)
	return 0, nil
}

func computeStateDiff(r1, r2 *repo.Repository) ([]string, []string, []diffChangedItem, []diffAffectedItem) {
	newIDs, missingIDs := []string{}, []string{}
	for id := range r2.Reqs {
		if _, ok := r1.Reqs[id]; !ok {
			newIDs = append(newIDs, core.FormatReqID(id))
		}
	}
	for id := range r1.Reqs {
		if _, ok := r2.Reqs[id]; !ok {
			missingIDs = append(missingIDs, core.FormatReqID(id))
		}
	}

	changedList := []diffChangedItem{}
	triggerTargets := map[string]bool{}
	sameContent := map[string]bool{}
	for id, lr1 := range r1.Reqs {
		lr2, ok := r2.Reqs[id]
		if !ok || lr1.Req == nil || lr2.Req == nil {
			continue
		}
		fields := diffNonContentFields(lr1.Req, lr2.Req)
		contentDiff := lr1.Version != lr2.Version
		if !contentDiff {
			sameContent[id] = true
		}
		if contentDiff || len(fields) > 0 {
			if fields == nil {
				fields = []string{}
			}
			changedList = append(changedList, diffChangedItem{ID: core.FormatReqID(id), From: lr1.Version, To: lr2.Version, Fields: fields})
		}
		if contentDiff || becameEndedStatus(lr1.Req.Status, lr2.Req.Status) {
			triggerTargets[id] = true
		}
	}
	for id, pr1 := range r1.PartnerReqs {
		pr2, ok := r2.PartnerReqs[id]
		if ok && pr1.Req != nil && pr2.Req != nil && (pr1.Version != pr2.Version || becameEndedStatus(pr1.Req.Status, pr2.Req.Status)) {
			triggerTargets[id] = true
		}
	}

	affectedList := collectDiffAffected(r2, sameContent, triggerTargets)
	sort.Strings(newIDs)
	sort.Strings(missingIDs)
	sort.Slice(changedList, func(i, j int) bool { return changedList[i].ID < changedList[j].ID })
	sort.Slice(affectedList, func(i, j int) bool { return affectedList[i].ID < affectedList[j].ID })
	return newIDs, missingIDs, changedList, affectedList
}

func becameEndedStatus(before, after string) bool {
	return (before != core.StatusRejected && before != core.StatusRetired) &&
		(after == core.StatusRejected || after == core.StatusRetired)
}

func collectDiffAffected(r2 *repo.Repository, sameContent, triggerTargets map[string]bool) []diffAffectedItem {
	affectedList := []diffAffectedItem{}
	for id, lr2 := range r2.Reqs {
		if !sameContent[id] || lr2.Req == nil || (lr2.Req.Status != core.StatusDraft && lr2.Req.Status != core.StatusActive) {
			continue
		}
		var causing []core.Link
		for _, l := range lr2.Req.Links {
			if (l.Type == core.LinkRefines || l.Type == core.LinkDependsOn) && triggerTargets[l.Target] {
				causing = append(causing, l)
			}
		}
		if len(causing) > 0 {
			core.SortLinks(causing)
			for i := range causing {
				causing[i].Target = core.FormatReqID(causing[i].Target)
			}
			affectedList = append(affectedList, diffAffectedItem{ID: core.FormatReqID(id), Links: causing})
		}
	}
	return affectedList
}

func (a *App) printStateDiffText(newIDs, missingIDs []string, changedList []diffChangedItem, affectedList []diffAffectedItem, allErrs []repo.Finding) {
	if len(newIDs) > 0 {
		outf(a.Stdout, "New (%d):\n", len(newIDs))
		for _, id := range newIDs {
			outf(a.Stdout, "  %s\n", core.FormatShortReqID(id, 8))
		}
	}
	if len(missingIDs) > 0 {
		outf(a.Stdout, "Missing (%d):\n", len(missingIDs))
		for _, id := range missingIDs {
			outf(a.Stdout, "  %s\n", core.FormatShortReqID(id, 8))
		}
	}
	if len(changedList) > 0 {
		outf(a.Stdout, "Changed (%d):\n", len(changedList))
		for _, c := range changedList {
			extra := ""
			if len(c.Fields) > 0 {
				extra = " (" + strings.Join(c.Fields, ", ") + ")"
			}
			outf(a.Stdout, "  %s  %s -> %s%s\n", core.FormatShortReqID(c.ID, 8), Shorten(c.From, 4), Shorten(c.To, 4), extra)
		}
	}
	if len(affectedList) > 0 {
		outf(a.Stdout, "Affected (%d):\n", len(affectedList))
		for _, af := range affectedList {
			outf(a.Stdout, "  %s\n", core.FormatShortReqID(af.ID, 8))
		}
	}
	if len(newIDs) == 0 && len(missingIDs) == 0 && len(changedList) == 0 && len(affectedList) == 0 {
		outln(a.Stdout, "No differences.")
	}
	if len(allErrs) > 0 {
		PrintFindingsText(a.Stdout, allErrs, nil)
	}
}

// diffNonContentFields compares all non-content fields between r1 and r2.
// Ref: kzsgjjxjqjgktzwx:5047d3e78dd25fccf4f2ec4372432d7720869b9306f1bde13706319430cc026c, mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4
func diffNonContentFields(r1, r2 *core.Requirement) []string {
	var fields []string
	if r1.Status != r2.Status {
		fields = append(fields, "status")
	}
	if !core.EqualStringSlice(r1.Group, r2.Group) {
		fields = append(fields, "group")
	}
	if !core.EqualStringSlice(r1.Labels, r2.Labels) {
		fields = append(fields, "labels")
	}
	if r1.Rationale != r2.Rationale {
		fields = append(fields, "rationale")
	}
	if !reflect.DeepEqual(r1.Attachments, r2.Attachments) {
		fields = append(fields, "attachment")
	}
	l1 := append([]core.Link(nil), r1.Links...)
	l2 := append([]core.Link(nil), r2.Links...)
	core.SortLinks(l1)
	core.SortLinks(l2)
	if !reflect.DeepEqual(l1, l2) {
		fields = append(fields, "links")
	}
	customKeys := map[string]bool{}
	for k := range r1.Custom {
		customKeys[k] = true
	}
	for k := range r2.Custom {
		customKeys[k] = true
	}
	for k := range customKeys {
		v1, ok1 := r1.Custom[k]
		v2, ok2 := r2.Custom[k]
		if ok1 != ok2 || !reflect.DeepEqual(v1, v2) {
			fields = append(fields, k)
		}
	}
	sort.Strings(fields)
	return fields
}
