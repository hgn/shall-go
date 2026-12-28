package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

type changedItem struct {
	ID     string  `json:"id"`
	From   *string `json:"from"`
	To     string  `json:"to"`
	Status string  `json:"status"`
}

type mutateOutput struct {
	Commit     *string              `json:"commit"`
	Changed    []changedItem        `json:"changed"`
	Notices    []repo.Finding       `json:"notices,omitempty"`
	Errors     []repo.Finding       `json:"errors,omitempty"`
	SyncNeeded *gitx.SyncNeededInfo `json:"sync-needed,omitempty"`
}

var fieldFlagSpecs = []FlagSpec{
	{Name: "text"},
	{Name: "formal"},
	{Name: "formal-language"},
	{Name: "status"},
	{Name: "group"},
	{Name: "labels"},
	{Name: "rationale"},
	{Name: "m"},
	{Name: "json", IsBool: true},
}

// cmdNew implements `shall new --text <text> [<field option>]... -m <message>`.
// Ref: phtmvgmgstvrynnz:830bfbca573700e0195ed8a3c474559682a4cf94cff4f85a458f96eecc164afe, gkxzmphnmwjsyhpy:52f30f37c9289cddcdacd5d0dbd3a0cf50671aa973b73bace42a815a91cd3479, grqrjkhmjxmxswxg:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94, jpprywntqtmnznnh:5c2675b77466a08c2f41f6c97275d7782ff162681c156359350aec5b047136f0, nsywvmgqjrthmgst:ee7f53b88ba7de65efa085ecea2afb99111121d564f84f06b69b749c4c700025, wrxzpvpsjnsrsmkj:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5
func (a *App) cmdNew(args []string) (int, error) {
	p, err := ParseFlags(args, fieldFlagSpecs, true, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("new takes no positional arguments")
	}
	if !p.HasFlag("text") {
		return 2, errors.New("new requires --text")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("new requires -m")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	req, entry, err := buildNewRequirement(tx.Repo, p, tx.Author, tx.Agent, tx.Date)
	if err != nil {
		return 2, err
	}

	if err := tx.WriteRequirementFiles(req, []core.LogEntry{entry}, nil, ""); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	commit, _, chk, err := tx.Commit(entry.Message)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit: &commit,
			Changed: []changedItem{
				{ID: core.FormatReqID(req.ID), From: nil, To: entry.Version, Status: req.Status},
			},
			SyncNeeded: sn,
		})
	}
	outf(a.Stdout, "%s:%s\n", core.FormatShortReqID(req.ID, 8), Shorten(entry.Version, 4))
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// newUniqueReqID generates a new 16-letter requirement ID that does not exist in r
// or in any fetched partner (grjmxsxskwqmwmpj).
func newUniqueReqID(r *repo.Repository) (string, error) {
	for {
		id, err := core.NewReqID()
		if err != nil {
			return "", err
		}
		if r == nil {
			return id, nil
		}
		if _, exists := r.Reqs[id]; exists {
			continue
		}
		if _, exists := r.PartnerReqs[id]; exists {
			continue
		}
		if _, exists := r.AllPartnerReqs[id]; exists {
			continue
		}
		return id, nil
	}
}

func buildNewRequirement(r *repo.Repository, p *ParsedArgs, author, agent string, now time.Time) (*core.Requirement, core.LogEntry, error) {
	cfg := r.Config
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return nil, core.LogEntry{}, errors.New("-m message must not be empty")
	}
	text, err := core.NormalizeString(p.Flags["text"])
	if err != nil || text == "" {
		return nil, core.LogEntry{}, errors.New("--text must not be empty")
	}
	formal, formalLang, err := parseNewFormalFlags(p)
	if err != nil {
		return nil, core.LogEntry{}, err
	}
	status, group, labels, rationale, err := parseNewMetadataFlags(cfg, p)
	if err != nil {
		return nil, core.LogEntry{}, err
	}
	contentCustom, outerCustom, err := populateNewCustomFields(cfg, p)
	if err != nil {
		return nil, core.LogEntry{}, err
	}

	id, err := newUniqueReqID(r)
	if err != nil {
		return nil, core.LogEntry{}, err
	}
	req := &core.Requirement{
		ID:        id,
		Status:    status,
		Group:     group,
		Labels:    labels,
		Rationale: rationale,
		Custom:    outerCustom,
		Content: core.Content{
			Text:           text,
			Formal:         formal,
			FormalLanguage: formalLang,
			Custom:         contentCustom,
		},
	}
	ver, err := req.Content.Version()
	if err != nil {
		return nil, core.LogEntry{}, err
	}

	setMap := map[string]any{
		"status":    req.Status,
		"group":     nonNilStrings(req.Group),
		"labels":    nonNilStrings(req.Labels),
		"rationale": req.Rationale,
	}
	for k, v := range outerCustom {
		setMap[k] = v
	}
	entry := core.LogEntry{
		Prev:    []string{},
		Version: ver,
		Date:    now,
		Author:  author,
		Agent:   agent,
		Message: msg,
		Set:     setMap,
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return nil, core.LogEntry{}, err
	}
	entry.ID = eid
	return req, entry, nil
}

func parseNewFormalFlags(p *ParsedArgs) (string, string, error) {
	if !p.HasFlag("formal") && !p.HasFlag("formal-language") {
		return "", "", nil
	}
	formal, err := core.NormalizeString(p.Flags["formal"])
	if err != nil {
		return "", "", fmt.Errorf("invalid --formal: %w", err)
	}
	formalLang, err := core.NormalizeString(p.Flags["formal-language"])
	if err != nil {
		return "", "", fmt.Errorf("invalid --formal-language: %w", err)
	}
	if (formal == "") != (formalLang == "") {
		return "", "", errors.New("--formal and --formal-language must be given together")
	}
	return formal, formalLang, nil
}

func parseNewMetadataFlags(cfg *core.Config, p *ParsedArgs) (status string, group, labels []string, rationale string, err error) {
	status = core.StatusDraft
	if p.HasFlag("status") {
		status = strings.TrimSpace(p.Flags["status"])
		if !core.IsValidStatus(status) {
			return "", nil, nil, "", fmt.Errorf("invalid status %q", status)
		}
	}
	if p.HasFlag("group") && p.Flags["group"] != "" {
		gp, gerr := core.ParseGroupPath(p.Flags["group"])
		if gerr != nil {
			return "", nil, nil, "", gerr
		}
		if !cfg.HasGroup(gp) {
			msg := fmt.Sprintf("group %q is not declared", p.Flags["group"])
			return "", nil, nil, "", ErrWithFindings(msg, []repo.Finding{{Code: "undeclared", Message: msg, IDs: []string{}}})
		}
		group = gp
	}
	if p.HasFlag("labels") && p.Flags["labels"] != "" {
		labels, err = parseAndValidateLabels(cfg, p.Flags["labels"])
		if err != nil {
			return "", nil, nil, "", err
		}
	}
	if p.HasFlag("rationale") {
		rationale, err = core.NormalizeString(p.Flags["rationale"])
		if err != nil {
			return "", nil, nil, "", fmt.Errorf("invalid --rationale: %w", err)
		}
	}
	return status, group, labels, rationale, nil
}

func populateNewCustomFields(cfg *core.Config, p *ParsedArgs) (contentCustom, outerCustom map[string]any, err error) {
	for k := range p.CustomFlags {
		decl, ok := cfg.Fields[k]
		if !ok {
			msg := fmt.Sprintf("custom field %q is not declared", k)
			return nil, nil, ErrWithFindings(msg, []repo.Finding{{Code: "undeclared", Message: msg, IDs: []string{}}})
		}
		if decl.Retired {
			return nil, nil, fmt.Errorf("custom field %q is retired and cannot be set", k)
		}
	}
	contentCustom = map[string]any{}
	outerCustom = map[string]any{}
	for name, decl := range cfg.Fields {
		if decl.Retired {
			continue
		}
		val := decl.Default
		if raw, ok := p.CustomFlags[name]; ok {
			parsed, perr := parseCustomFieldValue(decl.Type, raw)
			if perr != nil {
				return nil, nil, fmt.Errorf("--%s: %w", name, perr)
			}
			val = parsed
		}
		if decl.Content {
			contentCustom[name] = val
		} else {
			outerCustom[name] = val
		}
	}
	if len(contentCustom) == 0 {
		contentCustom = nil
	}
	if len(outerCustom) == 0 {
		outerCustom = nil
	}
	return contentCustom, outerCustom, nil
}

// cmdModify implements `shall modify <id|anchor> <field option>... -m <message>`.
// Ref: hyttvhrxhrvrwpzv:213745493ea7799816bb6a0eb801c4fe516a1a2e967f0a4b2f19cebe15de2370, ttsrrzwhxsqwnvyy:1c519e8b0aae2734d1b8354e24f600537595e32a8d888c3e38c488f80da154a1, wqsqwwyqgprmjnjn:2ce66d986a1aa7bb14f9d0c6e04f310a8fe002a2b2b6f1cacea7960c17f7e695, nrtqpwhvvjqvzjhm:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a, vgmrrpxxhyssrnpk:555479cb790f6286b6c6f8fc049c2de75cd3912d75f748a99922f2e18c67de16, qtgkmxkhhmgtxtrg:88d2a051dda1a70ce0e362ba9fcac373883a8f3c2d0015953afc60def13be4a1, rjgywhkxkpymgymw:4d7131801257afed000b7f72beafd148bab231d1a3866e8387bec7d3a01dd19a, grypkswppzyzwhzg:c9fab3c5b8bab2e63d4e6d3402107a3bfe98680df159514b4c2867e468483e3f, nhgmjzkwzzvgtxhs:ec1ebac6aa9d0beb02db6d4fa461e85ada3776dfbb6006ebbc3bffbe377bbd39, vhsmjjntrxnjkkvs:7573118e4007d525a273e1e9033c1366e81e54101dea8c9032d72059c5308387
func (a *App) cmdModify(args []string) (int, error) {
	p, err := ParseFlags(args, fieldFlagSpecs, true, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall modify <id or anchor> <field option>... -m <message>")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("modify requires -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("-m message must not be empty")
	}
	hasAnyField := p.HasFlag("text") || p.HasFlag("formal") || p.HasFlag("formal-language") ||
		p.HasFlag("status") || p.HasFlag("group") || p.HasFlag("labels") || p.HasFlag("rationale") ||
		len(p.CustomFlags) > 0
	if !hasAnyField {
		return 2, errors.New("modify requires at least one field option")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	lr, err := resolveWritableTarget(tx.Repo, p.Args[0])
	if err != nil {
		return 2, err
	}

	oldVer := lr.Version
	oldStatus := lr.Req.Status
	oldContent := lr.Req.Content.Clone()
	updated := lr.Req.Clone()

	setMap, changed, err := applyFieldModifications(tx.Repo.Config, updated, p)
	if err != nil {
		return 2, err
	}
	newVer, err := updated.Content.Version()
	if err != nil {
		return 2, err
	}
	contentChanged := newVer != oldVer
	if !changed && !contentChanged {
		return a.outputNoOpMutate(p.Bools["json"], tx.Repo.Root)
	}

	return a.commitModifyResult(tx, modifyResult{
		lr:             lr,
		updated:        updated,
		oldVer:         oldVer,
		oldStatus:      oldStatus,
		oldContent:     oldContent,
		newVer:         newVer,
		contentChanged: contentChanged,
		setMap:         setMap,
		msg:            msg,
		jsonMode:       p.Bools["json"],
	})
}

type modifyResult struct {
	lr             *repo.LoadedReq
	updated        *core.Requirement
	oldVer         string
	oldStatus      string
	oldContent     core.Content
	newVer         string
	contentChanged bool
	setMap         map[string]any
	msg            string
	jsonMode       bool
}

func (a *App) commitModifyResult(tx *repo.WriteTx, res modifyResult) (int, error) {
	entry := core.LogEntry{
		Prev:    []string{res.lr.HeadID},
		Version: res.newVer,
		Date:    tx.Date,
		Author:  tx.Author,
		Agent:   tx.Agent,
		Message: res.msg,
		Set:     res.setMap,
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return 2, err
	}
	entry.ID = eid

	newLog := append(append([]core.LogEntry(nil), res.lr.Log...), entry)
	var saveOld *core.Content
	var saveOldHash string
	if res.contentChanged {
		saveOld = &res.oldContent
		saveOldHash = res.oldVer
	}
	if err := tx.WriteRequirementFiles(res.updated, newLog, saveOld, saveOldHash); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	commit, after, chk, err := tx.Commit(res.msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	var notices []repo.Finding
	becameEnded := (res.oldStatus != core.StatusRejected && res.oldStatus != core.StatusRetired) &&
		(res.updated.Status == core.StatusRejected || res.updated.Status == core.StatusRetired)
	if res.contentChanged || becameEnded {
		trigger := map[string]bool{res.updated.ID: true}
		contentChangedSet := map[string]bool{}
		if res.contentChanged {
			contentChangedSet[res.updated.ID] = true
		}
		if aff := repo.ComputeAffectedNotice(after, trigger, contentChangedSet); aff != nil {
			notices = append(notices, *aff)
		}
	}
	notices = append(notices, repo.FilterLinkNotices(after, map[string]bool{res.updated.ID: true})...)

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if res.jsonMode {
		fromVer := res.oldVer
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit:     &commit,
			Changed:    []changedItem{{ID: core.FormatReqID(res.updated.ID), From: &fromVer, To: res.newVer, Status: res.updated.Status}},
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	outf(a.Stdout, "%s:%s\n", core.FormatShortReqID(res.updated.ID, 8), Shorten(res.newVer, 4))
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// resolveWritableTarget resolves <id> or <id>:<version> for write commands,
// rejecting partner requirements (xsggktjwthjtzwxx:e271d322486cc86fec0f6bf7ba57d5867d725698a1e425158d7d4cb2fbd164d8) and non-current anchors (ttsrrzwhxsqwnvyy:1c519e8b0aae2734d1b8354e24f600537595e32a8d888c3e38c488f80da154a1).
func resolveWritableTarget(r *repo.Repository, arg string) (*repo.LoadedReq, error) {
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
	lr, ok := r.Reqs[fullID]
	if !ok {
		return nil, fmt.Errorf("requirement %s belongs to a partner and is read-only", core.FormatReqID(fullID))
	}
	if lr.Req == nil {
		return nil, fmt.Errorf("requirement %s cannot be parsed", core.FormatReqID(fullID))
	}
	if verPart != "" {
		resolvedVer, err := repo.ResolveVersion(lr, verPart)
		if err != nil {
			return nil, err
		}
		if resolvedVer != lr.Version {
			return nil, fmt.Errorf("anchor version %s is not current (current is %s)", verPart, lr.Version)
		}
	}
	return lr, nil
}

func applyFieldModifications(cfg *core.Config, req *core.Requirement, p *ParsedArgs) (map[string]any, bool, error) {
	setMap := map[string]any{}
	changed := false

	c1, err := applyContentFieldMods(req, p)
	if err != nil {
		return nil, false, err
	}
	changed = changed || c1

	c2, err := applyMetadataFieldMods(cfg, req, p, setMap)
	if err != nil {
		return nil, false, err
	}
	changed = changed || c2

	c3, err := applyCustomFieldMods(cfg, req, p, setMap)
	if err != nil {
		return nil, false, err
	}
	changed = changed || c3

	if len(setMap) == 0 {
		setMap = nil
	}
	return setMap, changed, nil
}

func applyContentFieldMods(req *core.Requirement, p *ParsedArgs) (bool, error) {
	changed := false
	if p.HasFlag("text") {
		t, err := core.NormalizeString(p.Flags["text"])
		if err != nil || t == "" {
			return false, errors.New("--text must not be empty")
		}
		if t != req.Content.Text {
			req.Content.Text = t
			changed = true
		}
	}
	if !p.HasFlag("formal") && !p.HasFlag("formal-language") {
		return changed, nil
	}
	newF, newFL := req.Content.Formal, req.Content.FormalLanguage
	if p.HasFlag("formal") {
		f, err := core.NormalizeString(p.Flags["formal"])
		if err != nil {
			return false, fmt.Errorf("invalid --formal: %w", err)
		}
		newF = f
		if newF == "" {
			newFL = ""
		}
	}
	if p.HasFlag("formal-language") {
		fl, err := core.NormalizeString(p.Flags["formal-language"])
		if err != nil {
			return false, fmt.Errorf("invalid --formal-language: %w", err)
		}
		newFL = fl
	}
	if (newF == "") != (newFL == "") {
		msg := "formal and formal-language must only occur together"
		return false, ErrWithFindings(msg, []repo.Finding{{Code: "format", Message: msg, IDs: []string{req.ID}}})
	}
	if newF != req.Content.Formal || newFL != req.Content.FormalLanguage {
		req.Content.Formal = newF
		req.Content.FormalLanguage = newFL
		changed = true
	}
	return changed, nil
}

func applyMetadataFieldMods(cfg *core.Config, req *core.Requirement, p *ParsedArgs, setMap map[string]any) (bool, error) {
	changed := false
	if p.HasFlag("status") {
		st := strings.TrimSpace(p.Flags["status"])
		if !core.IsValidStatus(st) {
			return false, fmt.Errorf("invalid status %q", st)
		}
		if st != req.Status {
			req.Status = st
			setMap["status"] = st
			changed = true
		}
	}
	if p.HasFlag("group") {
		var gp []string
		if rawG := p.Flags["group"]; rawG != "" {
			var err error
			gp, err = core.ParseGroupPath(rawG)
			if err != nil {
				return false, err
			}
			if !cfg.HasGroup(gp) {
				msg := fmt.Sprintf("group %q is not declared", rawG)
				return false, ErrWithFindings(msg, []repo.Finding{{Code: "undeclared", Message: msg, IDs: []string{req.ID}}})
			}
		}
		if !core.EqualStringSlice(gp, req.Group) {
			req.Group = gp
			setMap["group"] = nonNilStrings(gp)
			changed = true
		}
	}
	if p.HasFlag("labels") {
		var labels []string
		if rawL := p.Flags["labels"]; rawL != "" {
			var err error
			labels, err = parseAndValidateLabels(cfg, rawL)
			if err != nil {
				return false, err
			}
		}
		if !core.EqualStringSlice(labels, req.Labels) {
			req.Labels = labels
			setMap["labels"] = nonNilStrings(labels)
			changed = true
		}
	}
	if p.HasFlag("rationale") {
		rat, err := core.NormalizeString(p.Flags["rationale"])
		if err != nil {
			return false, fmt.Errorf("invalid --rationale: %w", err)
		}
		if rat != req.Rationale {
			req.Rationale = rat
			setMap["rationale"] = rat
			changed = true
		}
	}
	return changed, nil
}

func applyCustomFieldMods(cfg *core.Config, req *core.Requirement, p *ParsedArgs, setMap map[string]any) (bool, error) {
	changed := false
	for name, rawVal := range p.CustomFlags {
		decl, ok := cfg.Fields[name]
		if !ok {
			msg := fmt.Sprintf("custom field %q is not declared", name)
			return false, ErrWithFindings(msg, []repo.Finding{{Code: "undeclared", Message: msg, IDs: []string{req.ID}}})
		}
		if decl.Retired {
			return false, fmt.Errorf("custom field %q is retired and cannot be set", name)
		}
		val, err := parseCustomFieldValue(decl.Type, rawVal)
		if err != nil {
			return false, fmt.Errorf("--%s: %w", name, err)
		}
		if applySingleCustomFieldMod(req, name, decl, val, setMap) {
			changed = true
		}
	}
	return changed, nil
}

func applySingleCustomFieldMod(req *core.Requirement, name string, decl core.FieldDecl, val any, setMap map[string]any) bool {
	target := &req.Custom
	if decl.Content {
		target = &req.Content.Custom
	}
	cur, present := (*target)[name]
	if (!present && val == decl.Default) || (present && cur == val) {
		return false
	}
	if *target == nil {
		*target = map[string]any{}
	}
	(*target)[name] = val
	if !decl.Content {
		setMap[name] = val
	}
	return true
}

func parseAndValidateLabels(cfg *core.Config, raw string) ([]string, error) {
	seen := map[string]bool{}
	var labels []string
	for _, part := range strings.Split(raw, ",") {
		l := strings.TrimSpace(part)
		if !core.IsValidName(l) {
			return nil, fmt.Errorf("invalid label %q", l)
		}
		if !cfg.HasLabel(l) {
			msg := fmt.Sprintf("label %q is not declared", l)
			return nil, ErrWithFindings(msg, []repo.Finding{{Code: "undeclared", Message: msg, IDs: []string{}}})
		}
		if seen[l] {
			return nil, fmt.Errorf("label %q given more than once", l)
		}
		seen[l] = true
		labels = append(labels, l)
	}
	sort.Strings(labels)
	return labels, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
