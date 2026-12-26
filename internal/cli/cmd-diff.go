package cli

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdDiff implements `shall diff <snapshot> [<snapshot>]` and `shall diff <anchor> <anchor>`.
// Ref: 4e9b992a, 80b795e2, 8ff35796, f8f50e77, 3f9022d2, 1bca116b, 0a652fea, a8207560, 42beaf88, 4e5eda69
func (a *App) cmdDiff(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 && len(p.Args) != 2 {
		return 2, errors.New("usage: shall diff <snapshot> [<snapshot>] | shall diff <anchor> <anchor>")
	}
	jsonMode := p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	// 8ff35796: take argument as complete name or directory name of snapshot first,
	// then as an anchor, then as a shortened ID of a snapshot.
	if len(p.Args) == 1 {
		snap1, err := r.ResolveSnapshot(p.Args[0])
		if err != nil {
			return 2, err
		}
		return a.diffSnapshots(r, snap1, nil, jsonMode)
	}

	k1, s1, a1, err := classifyDiffArg(r, p.Args[0])
	if err != nil {
		return 2, err
	}
	k2, s2, a2, err := classifyDiffArg(r, p.Args[1])
	if err != nil {
		return 2, err
	}
	if k1 != k2 {
		return 2, errors.New("cannot diff a snapshot against an anchor")
	}
	if k1 == "snapshot" {
		return a.diffSnapshots(r, s1, s2, jsonMode)
	}
	return a.diffAnchors(r, a1, a2, jsonMode)
}

type resolvedAnchor struct {
	ID      string
	Version string
	LR      *repo.LoadedReq
	Content core.Content
}

func classifyDiffArg(r *repo.Repository, arg string) (kind string, snap *repo.LoadedSnapshot, anc *resolvedAnchor, err error) {
	// 1. Exact snapshot name or directory name
	var byName []*repo.LoadedSnapshot
	for _, s := range r.Snapshots {
		if s.Meta.Name == arg {
			byName = append(byName, s)
		}
	}
	if len(byName) == 1 {
		return "snapshot", byName[0], nil, nil
	}
	if len(byName) > 1 {
		return "", nil, nil, fmt.Errorf("ambiguous snapshot name %q", arg)
	}
	for _, s := range r.Snapshots {
		if s.DirName == arg {
			return "snapshot", s, nil, nil
		}
	}

	// 2. Anchor (or ID -> current version, 163efddd)
	idPart := arg
	verPart := ""
	if idx := strings.IndexByte(arg, ':'); idx >= 0 {
		idPart = arg[:idx]
		verPart = arg[idx+1:]
	}
	if fullID, rerr := r.ResolveID(idPart, true); rerr == nil {
		lr, _ := r.FindRequirement(fullID)
		if lr != nil && lr.Req != nil {
			ver := lr.Version
			if verPart != "" {
				ver, err = repo.ResolveVersion(lr, verPart)
				if err != nil {
					return "", nil, nil, err
				}
			}
			return "anchor", nil, &resolvedAnchor{
				ID:      fullID,
				Version: ver,
				LR:      lr,
				Content: lr.Versions[ver],
			}, nil
		}
	}

	// 3. Shortened ID of a snapshot
	if s, serr := r.ResolveSnapshot(arg); serr == nil {
		return "snapshot", s, nil, nil
	}

	return "", nil, nil, fmt.Errorf("argument %q is neither a snapshot nor an anchor", arg)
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

func (a *App) diffSnapshots(r *repo.Repository, snap1, snap2 *repo.LoadedSnapshot, jsonMode bool) (int, error) {
	r1, errs1, err := r.ReconstructAtSnapshot(snap1)
	if err != nil {
		return 2, err
	}
	var r2 *repo.Repository
	var errs2 []repo.Finding
	var toID any
	if snap2 == nil {
		r2 = r
		toID = nil
	} else {
		r2, errs2, err = r.ReconstructAtSnapshot(snap2)
		if err != nil {
			return 2, err
		}
		toID = snap2.Meta.ID
	}

	var allErrs []repo.Finding
	allErrs = append(allErrs, errs1...)
	allErrs = append(allErrs, errs2...)

	var newIDs []string
	var missingIDs []string
	type diffChanged struct {
		ID     string   `json:"id"`
		From   string   `json:"from"`
		To     string   `json:"to"`
		Fields []string `json:"fields"`
	}
	var changedList []diffChanged

	// Track IDs whose content differs or that became rejected/retired (including partners, a8207560)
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

	// Include partners when looking for the cause of affected (a8207560)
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
	// refines or depends-on a requirement in triggerTargets (1bca116b, 0a652fea)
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
			"from":     snap1.Meta.ID,
			"to":       toID,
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
// Ref: 3f9022d2, 4e5eda69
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
