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
	jsonMode := p.Bools["json"]

	hasSinceSnap := p.HasFlag("since-snapshot")
	hasSinceCommit := p.HasFlag("since-commit")
	hasSinceBranch := p.HasFlag("since-branch")
	hasUntilSnap := p.HasFlag("until-snapshot")
	hasUntilCommit := p.HasFlag("until-commit")
	hasUntilBranch := p.HasFlag("until-branch")
	sinceCount := boolCount(hasSinceSnap, hasSinceCommit, hasSinceBranch)
	untilCount := boolCount(hasUntilSnap, hasUntilCommit, hasUntilBranch)
	hasStateOpts := sinceCount > 0 || untilCount > 0

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	if hasStateOpts {
		// yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163: state options cannot be combined with positional anchor arguments
		if len(p.Args) > 0 {
			return 2, errors.New("diff state options cannot be combined with anchor arguments")
		}
		// mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1: exactly one --since-* option, at most one --until-* option
		if sinceCount > 1 {
			return 2, errors.New("only one of --since-snapshot, --since-commit, and --since-branch may be given")
		}
		if sinceCount == 0 {
			return 2, errors.New("diff requires --since-snapshot, --since-commit, or --since-branch")
		}
		if untilCount > 1 {
			return 2, errors.New("only one of --until-snapshot, --until-commit, and --until-branch may be given")
		}

		var r1 *repo.Repository
		var errs1 []repo.Finding
		var fromRef map[string]any
		switch {
		case hasSinceSnap:
			snap, serr := r.ResolveSnapshot(p.Flags["since-snapshot"])
			if serr != nil {
				return 2, serr
			}
			r1, errs1, err = r.ReconstructAtSnapshot(snap)
			if err != nil {
				return 2, err
			}
			fromRef = map[string]any{"snapshot": snap.Meta.ID}
		case hasSinceCommit:
			cr, hash, cerr := openCommitForCompare(r, p.Flags["since-commit"])
			if cerr != nil {
				return 2, cerr
			}
			r1 = cr
			fromRef = map[string]any{"commit": hash}
		case hasSinceBranch:
			commitHash, berr := gitx.ResolveBranchCommit(r.Root, p.Flags["since-branch"])
			if berr != nil {
				return 2, berr
			}
			cr, hash, cerr := openExactCommitForCompare(r, commitHash)
			if cerr != nil {
				return 2, cerr
			}
			r1 = cr
			fromRef = map[string]any{"commit": hash}
		}

		var r2 *repo.Repository
		var errs2 []repo.Finding
		var toRef any
		switch {
		case hasUntilSnap:
			snap, serr := r.ResolveSnapshot(p.Flags["until-snapshot"])
			if serr != nil {
				return 2, serr
			}
			r2, errs2, err = r.ReconstructAtSnapshot(snap)
			if err != nil {
				return 2, err
			}
			toRef = map[string]any{"snapshot": snap.Meta.ID}
		case hasUntilCommit:
			cr, hash, cerr := openCommitForCompare(r, p.Flags["until-commit"])
			if cerr != nil {
				return 2, cerr
			}
			r2 = cr
			toRef = map[string]any{"commit": hash}
		case hasUntilBranch:
			commitHash, berr := gitx.ResolveBranchCommit(r.Root, p.Flags["until-branch"])
			if berr != nil {
				return 2, berr
			}
			cr, hash, cerr := openExactCommitForCompare(r, commitHash)
			if cerr != nil {
				return 2, cerr
			}
			r2 = cr
			toRef = map[string]any{"commit": hash}
		default:
			// mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1: without a second state, compare with the checked-out commit; to is null in JSON (mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4)
			head, herr := gitx.HeadCommit(r.Root)
			if herr != nil {
				return 2, herr
			}
			cr, _, cerr := openExactCommitForCompare(r, head)
			if cerr != nil {
				return 2, cerr
			}
			r2 = cr
			toRef = nil
		}

		return a.diffStates(r1, r2, fromRef, toRef, append(errs1, errs2...), jsonMode)
	}

	// yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163: positional arguments are two anchors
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
	return a.diffAnchors(r, a1, a2, jsonMode)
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
		return nil, fmt.Errorf("requirement %s cannot be read", fullID)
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
				"anchor":  a1.ID + ":" + a1.Version,
				"content": m1["content"],
			},
			"to": map[string]any{
				"anchor":  a2.ID + ":" + a2.Version,
				"content": m2["content"],
			},
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	fmt.Fprintf(a.Stdout, "--- %s:%s\n+++ %s:%s\n", Shorten(a1.ID, 8), Shorten(a1.Version, 4), Shorten(a2.ID, 8), Shorten(a2.Version, 4))
	if a1.Content.Text != a2.Content.Text {
		fmt.Fprintf(a.Stdout, "- text: %s\n+ text: %s\n", a1.Content.Text, a2.Content.Text)
	}
	if a1.Content.Formal != a2.Content.Formal || a1.Content.FormalLanguage != a2.Content.FormalLanguage {
		fmt.Fprintf(a.Stdout, "- formal (%s): %s\n+ formal (%s): %s\n", a1.Content.FormalLanguage, a1.Content.Formal, a2.Content.FormalLanguage, a2.Content.Formal)
	}
	if !reflect.DeepEqual(a1.Content.Attachments, a2.Content.Attachments) {
		fmt.Fprintf(a.Stdout, "  attachments differ (%d -> %d)\n", len(a1.Content.Attachments), len(a2.Content.Attachments))
	}
	if !reflect.DeepEqual(a1.Content.Custom, a2.Content.Custom) {
		fmt.Fprintf(a.Stdout, "  custom content fields differ\n")
	}
	if a1.Version == a2.Version {
		fmt.Fprintln(a.Stdout, "No differences.")
	}
	return 0, nil
}

func (a *App) diffStates(r1, r2 *repo.Repository, fromRef map[string]any, toRef any, allErrs []repo.Finding, jsonMode bool) (int, error) {
	var newIDs []string
	var missingIDs []string
	type diffChanged struct {
		ID     string   `json:"id"`
		From   string   `json:"from"`
		To     string   `json:"to"`
		Fields []string `json:"fields"`
	}
	var changedList []diffChanged

	// Track IDs whose content differs or that became rejected/retired (including partners, trjgqnpghhqythtx:5945a3e864f884accc800902ce08fa4a4d6b86436c94b946131a138db98421bc)
	triggerTargets := map[string]bool{}
	sameContent := map[string]bool{}

	for id := range r2.Reqs {
		if _, ok := r1.Reqs[id]; !ok {
			newIDs = append(newIDs, id)
		}
	}
	for id := range r1.Reqs {
		if _, ok := r2.Reqs[id]; !ok {
			missingIDs = append(missingIDs, id)
		}
	}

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
			changedList = append(changedList, diffChanged{
				ID:     id,
				From:   lr1.Version,
				To:     lr2.Version,
				Fields: fields,
			})
		}
		becameEnded := (lr1.Req.Status != core.StatusRejected && lr1.Req.Status != core.StatusRetired) &&
			(lr2.Req.Status == core.StatusRejected || lr2.Req.Status == core.StatusRetired)
		if contentDiff || becameEnded {
			triggerTargets[id] = true
		}
	}

	// Include partners when looking for the cause of affected (trjgqnpghhqythtx:5945a3e864f884accc800902ce08fa4a4d6b86436c94b946131a138db98421bc)
	for id, pr1 := range r1.PartnerReqs {
		pr2, ok := r2.PartnerReqs[id]
		if !ok || pr1.Req == nil || pr2.Req == nil {
			continue
		}
		becameEnded := (pr1.Req.Status != core.StatusRejected && pr1.Req.Status != core.StatusRetired) &&
			(pr2.Req.Status == core.StatusRejected || pr2.Req.Status == core.StatusRetired)
		if pr1.Version != pr2.Version || becameEnded {
			triggerTargets[id] = true
		}
	}

	// Affected: content same in both states, draft or active in second state,
	// refines or depends-on a requirement in triggerTargets (hvwthhpvwyhwrqkh:9f6c420cb0ddccf842627335c5fd7ba12ba5794effe739a89d2db6d9d12bb11f, gtpnjzytstjvhhtz:5b7ada49dcb1baad42b6e7fdad4f3e627186c18043d5ec2396dc201a5c022c57)
	type diffAffected struct {
		ID    string      `json:"id"`
		Links []core.Link `json:"links"`
	}
	var affectedList []diffAffected
	for id, lr2 := range r2.Reqs {
		if !sameContent[id] || lr2.Req == nil {
			continue
		}
		if lr2.Req.Status != core.StatusDraft && lr2.Req.Status != core.StatusActive {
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
			affectedList = append(affectedList, diffAffected{ID: id, Links: causing})
		}
	}

	sort.Strings(newIDs)
	sort.Strings(missingIDs)
	sort.Slice(changedList, func(i, j int) bool { return changedList[i].ID < changedList[j].ID })
	sort.Slice(affectedList, func(i, j int) bool { return affectedList[i].ID < affectedList[j].ID })

	if newIDs == nil {
		newIDs = []string{}
	}
	if missingIDs == nil {
		missingIDs = []string{}
	}
	if changedList == nil {
		changedList = []diffChanged{}
	}
	if affectedList == nil {
		affectedList = []diffAffected{}
	}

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

	if len(newIDs) > 0 {
		fmt.Fprintf(a.Stdout, "New (%d):\n", len(newIDs))
		for _, id := range newIDs {
			fmt.Fprintf(a.Stdout, "  %s\n", Shorten(id, 8))
		}
	}
	if len(missingIDs) > 0 {
		fmt.Fprintf(a.Stdout, "Missing (%d):\n", len(missingIDs))
		for _, id := range missingIDs {
			fmt.Fprintf(a.Stdout, "  %s\n", Shorten(id, 8))
		}
	}
	if len(changedList) > 0 {
		fmt.Fprintf(a.Stdout, "Changed (%d):\n", len(changedList))
		for _, c := range changedList {
			extra := ""
			if len(c.Fields) > 0 {
				extra = " (" + strings.Join(c.Fields, ", ") + ")"
			}
			fmt.Fprintf(a.Stdout, "  %s  %s -> %s%s\n", Shorten(c.ID, 8), Shorten(c.From, 4), Shorten(c.To, 4), extra)
		}
	}
	if len(affectedList) > 0 {
		fmt.Fprintf(a.Stdout, "Affected (%d):\n", len(affectedList))
		for _, af := range affectedList {
			fmt.Fprintf(a.Stdout, "  %s\n", Shorten(af.ID, 8))
		}
	}
	if len(newIDs) == 0 && len(missingIDs) == 0 && len(changedList) == 0 && len(affectedList) == 0 {
		fmt.Fprintln(a.Stdout, "No differences.")
	}
	if len(allErrs) > 0 {
		PrintFindingsText(a.Stdout, allErrs, nil)
	}
	return 0, nil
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
