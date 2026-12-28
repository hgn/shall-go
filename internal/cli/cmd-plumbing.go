package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdPlumbing dispatches `shall plumbing <apply|branch|fetch|merge|push|--help>`.
// Ref: wvtvvyvmszkzjsph:3ff7896f86829f12d731e7c34f1fa84ac06c41976be98c2b01060b6bbd96376a, shrzvnwpxjyrtpth:7d73443c44c7744c7433bf9548cbcf008744b49598a0d918491ea701170d5957
func (a *App) cmdPlumbing(args []string) (int, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		a.printPlumbingHelp()
		return 0, nil
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "apply":
		return a.cmdPlumbingApply(rest)
	case "branch":
		return a.cmdPlumbingBranch(rest)
	case "fetch":
		return a.cmdPlumbingFetch(rest)
	case "merge":
		return a.cmdPlumbingMerge(rest)
	case "push":
		return a.cmdPlumbingPush(rest)
	default:
		return 2, fmt.Errorf("unknown plumbing command %q (run shall plumbing --help)", sub)
	}
}

// cmdPlumbingBranch implements `shall plumbing branch [<name> [--worktree <dir>]] [--json]`.
// Ref: qkmmvzjjppyxksvg:f880cde105ff08f792529b222eb82630afd741bc45c0660ed1e63e3dcbed17fa, nmtkxthyhwhmvxsy:2b9b92045784cbcbe2be1e85026bfb1d3182aefb5cdb93f58499969fedc112d5, swmgggwnxwnrjqqj:5e803312f14523df699526a805b742fb6581b3a49d7f094217c80e7c6a917816
func (a *App) cmdPlumbingBranch(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "worktree"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 1 {
		return 2, errors.New("usage: shall plumbing branch [<name> [--worktree <dir>]]")
	}
	jsonMode := p.Bools["json"]

	// Without <name>: read-only (nmtkxthyhwhmvxsy:2b9b92045784cbcbe2be1e85026bfb1d3182aefb5cdb93f58499969fedc112d5)
	if len(p.Args) == 0 {
		if p.HasFlag("worktree") {
			return 2, errors.New("--worktree requires a branch name")
		}
		top, _, err := gitx.FindRepoRoot(a.WorkDir)
		if err != nil {
			return 2, err
		}
		return a.outputBranches(top, jsonMode, false)
	}

	// With <name>: write command (nmtkxthyhwhmvxsy:2b9b92045784cbcbe2be1e85026bfb1d3182aefb5cdb93f58499969fedc112d5)
	name := p.Args[0]
	// xptskngzxmppmhyy: branch name must not start with origin/
	if strings.HasPrefix(name, "origin/") {
		return 2, errors.New("branch name must not start with origin/")
	}
	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	top := tx.Repo.Root
	branchExists := false
	if _, err := gitx.Run(top, nil, "rev-parse", "--verify", "refs/heads/"+name); err == nil {
		branchExists = true
	}

	if p.HasFlag("worktree") {
		wtDir := p.Flags["worktree"]
		if !filepath.IsAbs(wtDir) {
			wtDir = filepath.Join(a.WorkDir, wtDir)
		}
		if branchExists {
			if _, err := gitx.Run(top, nil, "worktree", "add", wtDir, name); err != nil {
				return 2, err
			}
		} else {
			if _, err := gitx.Run(top, nil, "worktree", "add", "-b", name, wtDir); err != nil {
				return 2, err
			}
		}
		return a.outputBranches(wtDir, jsonMode, true)
	}

	if branchExists {
		if _, err := gitx.Run(top, nil, "checkout", name); err != nil {
			return 2, err
		}
	} else {
		if _, err := gitx.Run(top, nil, "checkout", "-b", name); err != nil {
			return 2, err
		}
	}
	return a.outputBranches(top, jsonMode, true)
}

func (a *App) outputBranches(dir string, jsonMode bool, includeSyncNeeded bool) (int, error) {
	cur, err := gitx.CurrentBranch(dir)
	if err != nil {
		cur = ""
	}
	out, err := gitx.Run(dir, nil, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	if err != nil {
		return 2, err
	}
	branches := []string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "" {
			branches = append(branches, line)
		}
	}
	sort.Strings(branches)
	var sn *gitx.SyncNeededInfo
	if includeSyncNeeded {
		sn = gitx.SyncNeeded(dir)
	}
	if jsonMode {
		m := map[string]any{
			"current":  cur,
			"branches": branches,
		}
		if sn != nil {
			m["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, m)
	}
	for _, b := range branches {
		prefix := "  "
		if b == cur {
			prefix = "* "
		}
		outf(a.Stdout, "%s%s\n", prefix, b)
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// cmdPlumbingFetch implements `shall plumbing fetch [--json]`.
// Ref: wznjnmnmxmygxrsz:a8ca98e8d724561ee5e87dcacd774f1586c3835ac07a2f80a02e239eab66de9b, xvkxqqhshpvyhwvk:f4997ddf2ced699bb39f1aed4599216df900a6a71d6b390b821a8c3a9f432c34
func (a *App) cmdPlumbingFetch(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("plumbing fetch takes no positional arguments")
	}

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}
	if _, err := gitx.Run(r.Root, nil, "remote", "get-url", "origin"); err == nil {
		if _, err := gitx.Run(r.Root, nil, "fetch", "origin"); err != nil {
			return 2, fmt.Errorf("fetch origin: %w", err)
		}
	}
	notices := repo.FetchAllPartners(r)
	if p.Bools["json"] {
		out := map[string]any{"commit": nil}
		if len(notices) > 0 {
			out["notices"] = notices
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	outln(a.Stdout, "Fetched.")
	PrintFindingsText(a.Stdout, nil, notices)
	return 0, nil
}

// cmdPlumbingPush implements `shall plumbing push [--json]`.
// Ref: rmrkysmwjpxswqrr:1680d00005fff305575ebf3c9ddc816615740839948ddaff30065c30a6b90ba3, hwqsrnqqtjgxjwsr:f505d9f598501c09b6e4bde76dbacecd8accc270e8106de388653be83d7ef037
func (a *App) cmdPlumbingPush(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("plumbing push takes no positional arguments")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	branch, err := gitx.CurrentBranch(tx.Repo.Root)
	if err != nil || branch == "" {
		return 2, errors.New("plumbing push requires a checked-out branch")
	}
	if _, err := gitx.Run(tx.Repo.Root, nil, "remote", "get-url", "origin"); err != nil {
		return 2, errors.New("no origin configured")
	}
	if _, err := gitx.Run(tx.Repo.Root, nil, "push", "origin", branch+":"+branch); err != nil {
		return 2, err
	}
	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		out := map[string]any{"commit": nil}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	outln(a.Stdout, "Pushed.")
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// cmdPlumbingMerge implements `shall plumbing merge <branch> [--mine ...] [--theirs ...] [<field>...] [-m <msg>] [--json]`.
// Ref: jzmyrnvyppvpvkjg:626711fa34e46a5e8f476a40fd8d7f5acbfd3f5a94c46389e77873f742b6da70, hqkqrzprmhpkxkmq:9911f62d3137b79c0b793cc54394285f7a5a6d1c4d5b859ddefd794b87e58603, pvwnwpxngpvksqnr:f6a5a212879dd28d25c8da17d33f176f5f8903956c097f6586e27f1bdb1b4a51
func (a *App) cmdPlumbingMerge(args []string) (int, error) {
	p, err := ParseFlags(args, mergeFlagSpecs, true, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall plumbing merge <branch> [--mine <ids>] [--theirs <ids>] [<field option>...] [-m <message>]")
	}
	jsonMode := p.Bools["json"]

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	top := tx.Repo.Root
	common := tx.Repo.GitCommonDir
	oursCommit, err := gitx.HeadCommit(top)
	if err != nil {
		return 2, err
	}
	theirsCommit, err := gitx.ResolveBranchCommit(top, p.Args[0])
	if err != nil {
		return 2, err
	}

	plan, err := repo.PlanMerge(top, common, oursCommit, theirsCommit)
	if err != nil {
		return 2, err
	}

	var commitPtr *string
	var allNotices []repo.Finding
	hasDecisionFlags := p.HasFlag("mine") || p.HasFlag("theirs") || len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0

	if plan.UpToDate {
		if hasDecisionFlags {
			return 2, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
		}
	}
	if !plan.UpToDate {
		if plan.HasConflicts() {
			// jzmyrnvyppvpvkjg:626711fa34e46a5e8f476a40fd8d7f5acbfd3f5a94c46389e77873f742b6da70: plumbing merge never asks
			code, decisions, termDecisions, msg, _, derr := a.resolveConflicts(tx, plan, p, false)
			if derr != nil {
				return 2, derr
			}
			if code == 1 {
				conflictsJSON := buildConflictsJSON(plan)
				termConflictsJSON := buildTermConflictsJSON(plan)
				sn := gitx.SyncNeeded(top)
				if jsonMode {
					out := map[string]any{
						"commit":         nil,
						"conflicts":      conflictsJSON,
						"term-conflicts": termConflictsJSON,
					}
					if sn != nil {
						out["sync-needed"] = sn
					}
					return 1, WriteJSON(a.Stdout, out)
				}
				outf(a.Stdout, "%d conflict(s) found.\n", len(plan.Conflicts)+len(plan.TermConflicts))
				PrintSyncNeededText(a.Stdout, sn)
				return 1, nil
			}
			authorDate, derr := gitx.AuthorDate()
			if derr != nil {
				return 2, derr
			}
			mc, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, decisions, termDecisions, msg, tx.Author, tx.Agent, authorDate)
			if merr != nil {
				return 2, merr
			}
			commitPtr = &mc
			allNotices = append(allNotices, mNotices...)
			allNotices = append(allNotices, computeIncomingAffected(tx.Repo, after)...)
		} else {
			if hasDecisionFlags {
				return 2, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
			}
			msg := p.Flags["m"]
			if msg == "" {
				msg = "plumbing merge " + p.Args[0]
			} else {
				msg, err = core.NormalizeString(msg)
				if err != nil || msg == "" {
					return 2, errors.New("-m message must not be empty")
				}
			}
			authorDate, derr := gitx.AuthorDate()
			if derr != nil {
				return 2, derr
			}
			mc, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, nil, nil, msg, tx.Author, tx.Agent, authorDate)
			if merr != nil {
				return 2, merr
			}
			if !plan.FastForward && mc != "" {
				commitPtr = &mc
			}
			allNotices = append(allNotices, mNotices...)
			allNotices = append(allNotices, computeIncomingAffected(tx.Repo, after)...)
		}
	}

	sn := gitx.SyncNeeded(top)
	if jsonMode {
		out := map[string]any{
			"commit":         commitPtr,
			"conflicts":      []any{},
			"term-conflicts": []any{},
		}
		if len(allNotices) > 0 {
			out["notices"] = allNotices
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	outln(a.Stdout, "Merged.")
	PrintFindingsText(a.Stdout, nil, allNotices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

type applyReqState struct {
	isNew    bool
	orig     *core.Requirement
	origVer  string
	origHead string
	origLog  []core.LogEntry
	cur      *core.Requirement
	changed  bool
	attBlobs map[string][]byte
}

type applyBatchState struct {
	tx          *repo.WriteTx
	workDir     string
	preExisting map[string]bool
	working     map[string]*applyReqState
	order       []string
}

func newApplyBatchState(tx *repo.WriteTx, workDir string) *applyBatchState {
	preExisting := map[string]bool{}
	for id := range tx.Repo.Reqs {
		preExisting[id] = true
	}
	return &applyBatchState{
		tx:          tx,
		workDir:     workDir,
		preExisting: preExisting,
		working:     map[string]*applyReqState{},
	}
}

func (st *applyBatchState) getWorking(arg string) (*applyReqState, error) {
	idPart := arg
	verPart := ""
	if idx := strings.IndexByte(arg, ':'); idx >= 0 {
		idPart = arg[:idx]
		verPart = arg[idx+1:]
	}
	fullID, err := st.tx.Repo.ResolveID(idPart, true)
	if err != nil {
		return nil, err
	}
	if !st.preExisting[fullID] {
		return nil, fmt.Errorf("requirement %s did not exist before plumbing apply", fullID)
	}
	lr, ok := st.tx.Repo.Reqs[fullID]
	if !ok {
		return nil, fmt.Errorf("requirement %s belongs to a partner and is read-only", fullID)
	}
	rs, exists := st.working[fullID]
	if !exists {
		rs = &applyReqState{
			orig:     lr.Req.Clone(),
			origVer:  lr.Version,
			origHead: lr.HeadID,
			origLog:  lr.Log,
			cur:      lr.Req.Clone(),
			attBlobs: map[string][]byte{},
		}
		st.working[fullID] = rs
		st.order = append(st.order, fullID)
	}
	if verPart != "" {
		curVer, err := rs.cur.Content.Version()
		if err != nil {
			return nil, fmt.Errorf("compute current version of %s: %w", fullID, err)
		}
		if !strings.HasPrefix(curVer, verPart) {
			return nil, fmt.Errorf("anchor version %s is not current", verPart)
		}
	}
	return rs, nil
}

func (st *applyBatchState) applyOp(lineNo int, words []string, msg string) error {
	op := words[0]
	opArgs := words[1:]
	switch op {
	case "new":
		return st.applyOpNew(lineNo, opArgs, msg)
	case "modify":
		return st.applyOpModify(lineNo, opArgs)
	case "link", "unlink":
		return st.applyOpLink(lineNo, op, opArgs)
	case "attach":
		return st.applyOpAttach(lineNo, opArgs)
	case "detach":
		return st.applyOpDetach(lineNo, opArgs)
	default:
		return fmt.Errorf("operation %d: unsupported operation %q", lineNo+1, op)
	}
}

func (st *applyBatchState) applyOpNew(lineNo int, opArgs []string, msg string) error {
	opP, err := ParseFlags(opArgs, fieldFlagSpecs, true, nil, false)
	if err != nil {
		return fmt.Errorf("operation %d (new): %w", lineNo+1, err)
	}
	if opP.HasFlag("m") || opP.Bools["json"] {
		return fmt.Errorf("operation %d (new): -m and --json are not allowed in apply", lineNo+1)
	}
	opP.Flags["m"] = msg
	req, _, err := buildNewRequirement(st.tx.Repo, opP, st.tx.Author, st.tx.Agent, st.tx.Date)
	if err != nil {
		return fmt.Errorf("operation %d (new): %w", lineNo+1, err)
	}
	st.working[req.ID] = &applyReqState{
		isNew:    true,
		cur:      req,
		changed:  true,
		attBlobs: map[string][]byte{},
	}
	st.order = append(st.order, req.ID)
	return nil
}

func (st *applyBatchState) applyOpModify(lineNo int, opArgs []string) error {
	opP, err := ParseFlags(opArgs, fieldFlagSpecs, true, nil, false)
	if err != nil {
		return fmt.Errorf("operation %d (modify): %w", lineNo+1, err)
	}
	if opP.HasFlag("m") || opP.Bools["json"] || len(opP.Args) != 1 {
		return fmt.Errorf("operation %d (modify): invalid arguments", lineNo+1)
	}
	rs, err := st.getWorking(opP.Args[0])
	if err != nil {
		return fmt.Errorf("operation %d (modify): %w", lineNo+1, err)
	}
	_, ch, err := applyFieldModifications(st.tx.Repo.Config, rs.cur, opP)
	if err != nil {
		return fmt.Errorf("operation %d (modify): %w", lineNo+1, err)
	}
	if ch {
		rs.changed = true
	}
	return nil
}

func (st *applyBatchState) applyOpLink(lineNo int, op string, opArgs []string) error {
	opP, err := ParseFlags(opArgs, nil, false, nil, false)
	if err != nil || len(opP.Args) != 3 {
		return fmt.Errorf("operation %d (%s): invalid arguments", lineNo+1, op)
	}
	rs, err := st.getWorking(opP.Args[0])
	if err != nil {
		return fmt.Errorf("operation %d (%s): %w", lineNo+1, op, err)
	}
	lt := opP.Args[1]
	if !core.IsValidLinkType(lt) {
		return fmt.Errorf("operation %d (%s): invalid link type %q", lineNo+1, op, lt)
	}
	if strings.Contains(opP.Args[2], ":") {
		return fmt.Errorf("operation %d (%s): target must be an ID, not an anchor", lineNo+1, op)
	}
	targetID, err := st.tx.Repo.ResolveID(opP.Args[2], true)
	if err != nil {
		return fmt.Errorf("operation %d (%s): %w", lineNo+1, op, err)
	}
	lk := core.Link{Type: lt, Target: targetID}
	idx := -1
	for i, l := range rs.cur.Links {
		if l == lk {
			idx = i
			break
		}
	}
	if op == "link" {
		if idx < 0 {
			rs.cur.Links = append(rs.cur.Links, lk)
			core.SortLinks(rs.cur.Links)
			rs.changed = true
		}
		return nil
	}
	if idx < 0 {
		return fmt.Errorf("operation %d (unlink): link %s does not exist", lineNo+1, lk)
	}
	rs.cur.Links = append(rs.cur.Links[:idx], rs.cur.Links[idx+1:]...)
	rs.changed = true
	return nil
}

func (st *applyBatchState) applyOpAttach(lineNo int, opArgs []string) error {
	opP, err := ParseFlags(opArgs, []FlagSpec{
		{Name: "description"},
		{Name: "content", IsBool: true},
		{Name: "name"},
		{Name: "type"},
	}, false, nil, false)
	if err != nil || len(opP.Args) != 2 || !opP.HasFlag("description") {
		return fmt.Errorf("operation %d (attach): invalid arguments", lineNo+1)
	}
	rs, err := st.getWorking(opP.Args[0])
	if err != nil {
		return fmt.Errorf("operation %d (attach): %w", lineNo+1, err)
	}
	filePath := opP.Args[1]
	if !filepath.IsAbs(filePath) {
		filePath = filepath.Join(st.workDir, filePath)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("operation %d (attach): %w", lineNo+1, err)
	}
	attName := opP.Flags["name"]
	if attName == "" {
		attName, err = core.DeriveAttachmentName(opP.Args[1])
		if err != nil {
			return fmt.Errorf("operation %d (attach): %w", lineNo+1, err)
		}
	}
	attType := opP.Flags["type"]
	if attType == "" {
		attType, err = core.MediaTypeFromFilename(opP.Args[1])
		if err != nil {
			return fmt.Errorf("operation %d (attach): %w", lineNo+1, err)
		}
	}
	desc, err := core.NormalizeString(opP.Flags["description"])
	if err != nil || desc == "" {
		return fmt.Errorf("operation %d (attach): invalid description", lineNo+1)
	}
	hash := core.SHA256Bytes(data)
	newAtt := core.Attachment{Name: attName, Type: attType, Hash: hash, Description: desc}
	rs.attBlobs[hash] = data
	if opP.Bools["content"] {
		for _, x := range rs.cur.Attachments {
			if x.Name == attName {
				return fmt.Errorf("operation %d (attach): %q exists as illustration", lineNo+1, attName)
			}
		}
		rep := false
		for i, x := range rs.cur.Content.Attachments {
			if x.Name == attName {
				rs.cur.Content.Attachments[i] = newAtt
				rep = true
				break
			}
		}
		if !rep {
			rs.cur.Content.Attachments = append(rs.cur.Content.Attachments, newAtt)
		}
		core.SortAttachments(rs.cur.Content.Attachments)
	} else {
		for _, x := range rs.cur.Content.Attachments {
			if x.Name == attName {
				return fmt.Errorf("operation %d (attach): %q exists as binding attachment", lineNo+1, attName)
			}
		}
		rep := false
		for i, x := range rs.cur.Attachments {
			if x.Name == attName {
				rs.cur.Attachments[i] = newAtt
				rep = true
				break
			}
		}
		if !rep {
			rs.cur.Attachments = append(rs.cur.Attachments, newAtt)
		}
		core.SortAttachments(rs.cur.Attachments)
	}
	rs.changed = true
	return nil
}

func (st *applyBatchState) applyOpDetach(lineNo int, opArgs []string) error {
	opP, err := ParseFlags(opArgs, nil, false, nil, false)
	if err != nil || len(opP.Args) != 2 {
		return fmt.Errorf("operation %d (detach): invalid arguments", lineNo+1)
	}
	rs, err := st.getWorking(opP.Args[0])
	if err != nil {
		return fmt.Errorf("operation %d (detach): %w", lineNo+1, err)
	}
	attName := opP.Args[1]
	found := false
	for i, x := range rs.cur.Content.Attachments {
		if x.Name == attName {
			rs.cur.Content.Attachments = append(rs.cur.Content.Attachments[:i], rs.cur.Content.Attachments[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		for i, x := range rs.cur.Attachments {
			if x.Name == attName {
				rs.cur.Attachments = append(rs.cur.Attachments[:i], rs.cur.Attachments[i+1:]...)
				found = true
				break
			}
		}
	}
	if !found {
		return fmt.Errorf("operation %d (detach): attachment %q not found", lineNo+1, attName)
	}
	rs.changed = true
	return nil
}

func (st *applyBatchState) writeChanges(msg string) ([]changedItem, map[string]bool, map[string]bool, map[string]bool, error) {
	tx := st.tx
	changedItems := []changedItem{}
	changedIDs := map[string]bool{}
	triggerIDs := map[string]bool{}
	contentChangedIDs := map[string]bool{}

	for _, id := range st.order {
		rs := st.working[id]
		if !rs.changed {
			continue
		}
		if len(rs.attBlobs) > 0 {
			tx.MarkDirty()
			attDir := filepath.Join(tx.Repo.Root, "requirements", id, "attachments")
			if err := os.MkdirAll(attDir, 0755); err != nil {
				return nil, nil, nil, nil, tx.RollbackWithErr(err)
			}
			for h, data := range rs.attBlobs {
				if err := os.WriteFile(filepath.Join(attDir, h), data, 0644); err != nil {
					return nil, nil, nil, nil, tx.RollbackWithErr(err)
				}
			}
		}

		newVer, err := rs.cur.Content.Version()
		if err != nil {
			return nil, nil, nil, nil, tx.RollbackWithErr(err)
		}

		if rs.isNew {
			setMap := map[string]any{
				"status":    rs.cur.Status,
				"group":     nonNilStrings(rs.cur.Group),
				"labels":    nonNilStrings(rs.cur.Labels),
				"rationale": rs.cur.Rationale,
			}
			for k, v := range rs.cur.Custom {
				setMap[k] = v
			}
			entry := core.LogEntry{
				Prev:    []string{},
				Version: newVer,
				Date:    tx.Date,
				Author:  tx.Author,
				Agent:   tx.Agent,
				Message: msg,
				Set:     setMap,
			}
			eid, err := entry.ComputeID()
			if err != nil {
				return nil, nil, nil, nil, tx.RollbackWithErr(err)
			}
			entry.ID = eid
			if err := tx.WriteRequirementFiles(rs.cur, []core.LogEntry{entry}, nil, ""); err != nil {
				return nil, nil, nil, nil, tx.RollbackWithErr(err)
			}
			changedItems = append(changedItems, changedItem{ID: id, From: nil, To: newVer, Status: rs.cur.Status})
			changedIDs[id] = true
			continue
		}

		setMap, linkAdd, linkRemove := diffForApplyEntry(rs.orig, rs.cur)
		if newVer == rs.origVer && len(setMap) == 0 && len(linkAdd) == 0 && len(linkRemove) == 0 {
			continue
		}
		entry := core.LogEntry{
			Prev:       []string{rs.origHead},
			Version:    newVer,
			Date:       tx.Date,
			Author:     tx.Author,
			Agent:      tx.Agent,
			Message:    msg,
			LinkAdd:    linkAdd,
			LinkRemove: linkRemove,
			Set:        setMap,
		}
		eid, err := entry.ComputeID()
		if err != nil {
			return nil, nil, nil, nil, tx.RollbackWithErr(err)
		}
		entry.ID = eid
		newLog := append(append([]core.LogEntry(nil), rs.origLog...), entry)
		var saveOld *core.Content
		var saveOldHash string
		if newVer != rs.origVer {
			oc := rs.orig.Content.Clone()
			saveOld = &oc
			saveOldHash = rs.origVer
			triggerIDs[id] = true
			contentChangedIDs[id] = true
		}
		becameEnded := (rs.orig.Status != core.StatusRejected && rs.orig.Status != core.StatusRetired) &&
			(rs.cur.Status == core.StatusRejected || rs.cur.Status == core.StatusRetired)
		if becameEnded {
			triggerIDs[id] = true
		}
		if err := tx.WriteRequirementFiles(rs.cur, newLog, saveOld, saveOldHash); err != nil {
			return nil, nil, nil, nil, tx.RollbackWithErr(err)
		}
		fromVer := rs.origVer
		changedItems = append(changedItems, changedItem{ID: id, From: &fromVer, To: newVer, Status: rs.cur.Status})
		changedIDs[id] = true
	}
	return changedItems, changedIDs, triggerIDs, contentChangedIDs, nil
}

// cmdPlumbingApply implements `shall plumbing apply -m <message> [--json]`.
// Ref: hjsrwkwkqhthszxz:11730afb2471052a2d0833457b103c05a86ad42f02063e526a5bcb494c525560, nsqtmrgqvgjtztqw:09d76722d322c7c452ad230cc25fb7154df29fc53c38661f573842d53042a7ee, vgxyrgsyhpqkjnqs:4b7e38fc2fb1ef6d94b2993813317ec8ad382ea83b74705996f283b35df68ca3, wmxtmvsvhktvzptg:a2dcfe4ce18431e44b076663610ffc94fb0d8ae0a2eae2ebf7518372b3d43b94, gksrwqnsypjhvyjm:ee5bd83fc5f558783293b7ca848083c1174426ef22017f8edc34ed1decaf3fb6
func (a *App) cmdPlumbingApply(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("plumbing apply takes no positional arguments")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("plumbing apply requires -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("-m message must not be empty")
	}

	inputBytes, err := io.ReadAll(a.Stdin)
	if err != nil {
		return 2, err
	}
	ops, err := parseBatchLines(string(inputBytes))
	if err != nil {
		return 2, err
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	st := newApplyBatchState(tx, a.WorkDir)
	for lineNo, words := range ops {
		if err := st.applyOp(lineNo, words, msg); err != nil {
			return 2, err
		}
	}

	changedItems, changedIDs, triggerIDs, contentChangedIDs, err := st.writeChanges(msg)
	if err != nil {
		return 2, err
	}
	if len(changedItems) == 0 {
		return a.outputNoOpMutate(p.Bools["json"], tx.Repo.Root)
	}

	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	var notices []repo.Finding
	if aff := repo.ComputeAffectedNotice(after, triggerIDs, contentChangedIDs); aff != nil {
		notices = append(notices, *aff)
	}
	notices = append(notices, repo.FilterLinkNotices(after, changedIDs)...)

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit:     &commit,
			Changed:    changedItems,
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	outf(a.Stdout, "Applied %d change(s) (%s).\n", len(changedItems), Shorten(commit, 4))
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

func diffForApplyEntry(orig, cur *core.Requirement) (setMap map[string]any, linkAdd, linkRemove []string) {
	setMap = map[string]any{}
	if cur.Status != orig.Status {
		setMap["status"] = cur.Status
	}
	if !core.EqualStringSlice(cur.Group, orig.Group) {
		setMap["group"] = nonNilStrings(cur.Group)
	}
	if !core.EqualStringSlice(cur.Labels, orig.Labels) {
		setMap["labels"] = nonNilStrings(cur.Labels)
	}
	if cur.Rationale != orig.Rationale {
		setMap["rationale"] = cur.Rationale
	}
	if !equalAttachments(cur.Attachments, orig.Attachments) {
		a := cur.Attachments
		if a == nil {
			a = []core.Attachment{}
		}
		setMap["attachment"] = a
	}
	for k, v := range cur.Custom {
		if ov, ok := orig.Custom[k]; !ok || ov != v {
			setMap[k] = v
		}
	}
	if len(setMap) == 0 {
		setMap = nil
	}

	origL := map[core.Link]bool{}
	for _, l := range orig.Links {
		origL[l] = true
	}
	curL := map[core.Link]bool{}
	for _, l := range cur.Links {
		curL[l] = true
	}
	for l := range origL {
		if !curL[l] {
			linkRemove = append(linkRemove, l.String())
		}
	}
	for l := range curL {
		if !origL[l] {
			linkAdd = append(linkAdd, l.String())
		}
	}
	sort.Strings(linkAdd)
	sort.Strings(linkRemove)
	return setMap, linkAdd, linkRemove
}

func equalAttachments(a, b []core.Attachment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// parseBatchLines parses `shall plumbing apply` stdin according to nsqtmrgqvgjtztqw:09d76722d322c7c452ad230cc25fb7154df29fc53c38661f573842d53042a7ee:
// words separated by spaces, quoted with ' or ", \" and \\ inside double quotes,
// quoted words may span lines, empty lines and lines starting with # are ignored.
func parseBatchLines(input string) ([][]string, error) {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	var result [][]string
	var curLine []string
	var curWord strings.Builder
	inWord := false
	inSingle := false
	inDouble := false
	atLineStart := true

	for i := 0; i < len(input); i++ {
		ch := input[i]
		if !inSingle && !inDouble {
			if atLineStart && ch == '#' {
				// Skip comment to end of line
				for i < len(input) && input[i] != '\n' {
					i++
				}
				continue
			}
			if ch == '\n' {
				if inWord {
					curLine = append(curLine, curWord.String())
					curWord.Reset()
					inWord = false
				}
				if len(curLine) > 0 {
					result = append(result, curLine)
					curLine = nil
				}
				atLineStart = true
				continue
			}
			if ch == ' ' || ch == '\t' {
				if inWord {
					curLine = append(curLine, curWord.String())
					curWord.Reset()
					inWord = false
				}
				continue
			}
			atLineStart = false
			if ch == '\'' {
				inSingle = true
				inWord = true
				continue
			}
			if ch == '"' {
				inDouble = true
				inWord = true
				continue
			}
			curWord.WriteByte(ch)
			inWord = true
		} else if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				curWord.WriteByte(ch)
			}
		} else if inDouble {
			if ch == '\\' && i+1 < len(input) && (input[i+1] == '"' || input[i+1] == '\\') {
				i++
				curWord.WriteByte(input[i])
			} else if ch == '"' {
				inDouble = false
			} else {
				curWord.WriteByte(ch)
			}
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote in plumbing apply input")
	}
	if inWord {
		curLine = append(curLine, curWord.String())
	}
	if len(curLine) > 0 {
		result = append(result, curLine)
	}
	return result, nil
}
