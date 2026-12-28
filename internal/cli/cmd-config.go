package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

func (a *App) cmdGroup(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) == 0 {
		return a.cmdGroupList(p)
	}
	action := p.Args[0]
	if (action != "add" && action != "remove") || len(p.Args) != 2 {
		return 2, errors.New("usage: shall group [add <group> | remove <group>] [-m <message>]")
	}
	path, err := core.ParseGroupPath(p.Args[1])
	if err != nil || len(path) == 0 {
		return 2, fmt.Errorf("invalid group %q", p.Args[1])
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	cfg := tx.Repo.Config
	changed, err := applyGroupAction(tx.Repo, cfg, action, p.Args[1], path)
	if err != nil {
		return 2, err
	}
	commitPtr, err := commitConfigChange(tx, cfg, changed, p.Flags["m"], fmt.Sprintf("group %s %s", action, p.Args[1]))
	if err != nil {
		return 2, err
	}
	return a.outputGroups(tx.Repo.Root, cfg, p.Bools["json"], commitPtr)
}

func (a *App) cmdGroupList(p *ParsedArgs) (int, error) {
	if p.HasFlag("m") {
		return 2, errors.New("-m is not valid when listing groups")
	}
	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}
	groups := sortedGroups(r.Config)
	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, map[string]any{"groups": groups})
	}
	for _, g := range groups {
		outln(a.Stdout, core.FormatGroupPath(g))
	}
	return 0, nil
}

func applyGroupAction(r *repo.Repository, cfg *core.Config, action, rawGroup string, path []string) (bool, error) {
	if action == "add" {
		changed := false
		for i := 1; i <= len(path); i++ {
			if sub := path[:i]; !cfg.HasGroup(sub) {
				cfg.Groups = append(cfg.Groups, append([]string(nil), sub...))
				changed = true
			}
		}
		return changed, nil
	}
	if !cfg.HasGroup(path) {
		return false, fmt.Errorf("group %q is not declared", rawGroup)
	}
	for _, g := range cfg.Groups {
		if len(g) > len(path) && core.GroupHasPrefix(g, path) {
			msg := fmt.Sprintf("cannot remove group %q: subgroup %q is still declared", rawGroup, core.FormatGroupPath(g))
			return false, ErrWithFindings(msg, []repo.Finding{{Code: "format", Message: msg, IDs: []string{}}})
		}
	}
	var usedIDs []string
	for id, lr := range r.Reqs {
		if lr.Req != nil && core.EqualStringSlice(lr.Req.Group, path) {
			usedIDs = append(usedIDs, id)
		}
	}
	if len(usedIDs) > 0 {
		sort.Strings(usedIDs)
		findings := make([]repo.Finding, 0, len(usedIDs))
		for _, id := range usedIDs {
			findings = append(findings, repo.Finding{Code: "undeclared", Message: fmt.Sprintf("requirement %s uses group %s", core.FormatReqID(id), rawGroup), IDs: []string{id}})
		}
		return false, ErrWithFindings(fmt.Sprintf("cannot remove group %q: used by %d requirement(s)", rawGroup, len(usedIDs)), findings)
	}
	var kept [][]string
	for _, g := range cfg.Groups {
		if !core.EqualStringSlice(g, path) {
			kept = append(kept, g)
		}
	}
	cfg.Groups = kept
	return true, nil
}

func (a *App) outputGroups(root string, cfg *core.Config, jsonMode bool, commitPtr *string) (int, error) {
	groups := sortedGroups(cfg)
	sn := gitx.SyncNeeded(root)
	if jsonMode {
		out := map[string]any{"groups": groups, "commit": commitPtr}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	for _, g := range groups {
		outln(a.Stdout, core.FormatGroupPath(g))
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

func commitConfigChange(tx *repo.WriteTx, cfg *core.Config, changed bool, flagMsg, defaultMsg string) (*string, error) {
	if !changed {
		return nil, nil
	}
	msg := flagMsg
	if msg == "" {
		msg = defaultMsg
	} else {
		var err error
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return nil, errors.New("message must not be empty")
		}
	}
	if err := tx.WriteConfig(cfg); err != nil {
		return nil, tx.RollbackWithErr(err)
	}
	commit, _, chk, cerr := tx.Commit(msg)
	if cerr != nil {
		if chk != nil {
			return nil, ErrWithFindings(cerr.Error(), chk.Errors)
		}
		return nil, cerr
	}
	return &commit, nil
}

func sortedGroups(cfg *core.Config) [][]string {
	if cfg == nil || len(cfg.Groups) == 0 {
		return [][]string{}
	}
	out := make([][]string, len(cfg.Groups))
	copy(out, cfg.Groups)
	sort.Slice(out, func(i, j int) bool {
		return core.CompareGroupPaths(out[i], out[j]) < 0
	})
	return out
}

func (a *App) cmdLabel(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) == 0 {
		return a.cmdLabelList(p)
	}
	action := p.Args[0]
	if (action != "add" && action != "remove") || len(p.Args) != 2 {
		return 2, errors.New("usage: shall label [add <label> | remove <label>] [-m <message>]")
	}
	label := p.Args[1]
	if !core.IsValidName(label) {
		return 2, fmt.Errorf("invalid label %q", label)
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	cfg := tx.Repo.Config
	changed, err := applyLabelAction(tx.Repo, cfg, action, label)
	if err != nil {
		return 2, err
	}
	commitPtr, err := commitConfigChange(tx, cfg, changed, p.Flags["m"], fmt.Sprintf("label %s %s", action, label))
	if err != nil {
		return 2, err
	}
	return a.outputLabels(tx.Repo.Root, cfg, p.Bools["json"], commitPtr)
}

func (a *App) cmdLabelList(p *ParsedArgs) (int, error) {
	if p.HasFlag("m") {
		return 2, errors.New("-m is not valid when listing labels")
	}
	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}
	labels := sortedLabels(r.Config)
	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, map[string]any{"labels": labels})
	}
	for _, l := range labels {
		outln(a.Stdout, l)
	}
	return 0, nil
}

func applyLabelAction(r *repo.Repository, cfg *core.Config, action, label string) (bool, error) {
	if action == "add" {
		if cfg.HasLabel(label) {
			return false, nil
		}
		cfg.Labels = append(cfg.Labels, label)
		return true, nil
	}
	if !cfg.HasLabel(label) {
		return false, fmt.Errorf("label %q is not declared", label)
	}
	var usedIDs []string
	for id, lr := range r.Reqs {
		if lr.Req == nil {
			continue
		}
		for _, l := range lr.Req.Labels {
			if l == label {
				usedIDs = append(usedIDs, id)
				break
			}
		}
	}
	if len(usedIDs) > 0 {
		sort.Strings(usedIDs)
		findings := make([]repo.Finding, 0, len(usedIDs))
		for _, id := range usedIDs {
			findings = append(findings, repo.Finding{Code: "undeclared", Message: fmt.Sprintf("requirement %s uses label %s", core.FormatReqID(id), label), IDs: []string{id}})
		}
		return false, ErrWithFindings(fmt.Sprintf("cannot remove label %q: used by %d requirement(s)", label, len(usedIDs)), findings)
	}
	var kept []string
	for _, l := range cfg.Labels {
		if l != label {
			kept = append(kept, l)
		}
	}
	cfg.Labels = kept
	return true, nil
}

func (a *App) outputLabels(root string, cfg *core.Config, jsonMode bool, commitPtr *string) (int, error) {
	labels := sortedLabels(cfg)
	sn := gitx.SyncNeeded(root)
	if jsonMode {
		out := map[string]any{"labels": labels, "commit": commitPtr}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	for _, l := range labels {
		outln(a.Stdout, l)
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

func sortedLabels(cfg *core.Config) []string {
	if cfg == nil || len(cfg.Labels) == 0 {
		return []string{}
	}
	out := append([]string(nil), cfg.Labels...)
	sort.Strings(out)
	return out
}

// cmdField implements `shall field [add <name> --type <t> --default <v> [--content] | remove <name>] [-m <message>]`.
// Ref: shrymqyknnzvrtsz:6649eef63c2832c925284f4bd8e45f6bc66dcb82b711b6909570c7e224e2c266, gqmqvzswwstxytrh:a59b5bcbc0eeba461fa4f1ba2ee2003517b6f8c5138e7369a59523ba3e2aad7e, nkrkzpvgwhnwgryg:c1b354bdb49ae30bbcd6c033874d0b985babbfb9f79aab656301d74b070cb597, zsmpghmqxttyhkqt:26b0e81d3e16f5fff648db7d9b786fee05a9b35ba024e869c8b44b48557a7d3e, qnrnzvpwzxwwgkpp:f3303911c0f0b7ab3aa4e6cc7ba307358cce14ca90e15cb301b8704743bb8e7b, rxskrhymsntnttzj:e30b160ea60f373b3697a90331fd4ca07b17ef84f09080f6ba6ae1db9a1b0bca
func (a *App) cmdField(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "type"},
		{Name: "default"},
		{Name: "content", IsBool: true},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) == 0 {
		return a.cmdFieldList(p)
	}
	action := p.Args[0]
	if (action != "add" && action != "remove") || len(p.Args) != 2 {
		return 2, errors.New("usage: shall field [add <name> --type <t> --default <v> [--content] | remove <name>] [-m <message>]")
	}
	name := p.Args[1]
	if !core.IsValidCustomFieldName(name) {
		return 2, fmt.Errorf("invalid custom field name %q (must start with x-)", name)
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	cfg := tx.Repo.Config
	if cfg.Fields == nil {
		cfg.Fields = map[string]core.FieldDecl{}
	}
	changed, defaultMsg, err := applyFieldAction(tx.Repo, cfg, action, name, p)
	if err != nil {
		return 2, err
	}
	commitPtr, err := commitConfigChange(tx, cfg, changed, p.Flags["m"], defaultMsg)
	if err != nil {
		return 2, err
	}

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		out := map[string]any{"fields": fieldsToJSON(cfg), "commit": commitPtr}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	printFieldsText(a.Stdout, cfg)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

func (a *App) cmdFieldList(p *ParsedArgs) (int, error) {
	if p.HasFlag("m") || p.HasFlag("type") || p.HasFlag("default") || p.Bools["content"] {
		return 2, errors.New("unexpected options when listing fields")
	}
	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}
	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, map[string]any{"fields": fieldsToJSON(r.Config)})
	}
	printFieldsText(a.Stdout, r.Config)
	return 0, nil
}

func applyFieldAction(r *repo.Repository, cfg *core.Config, action, name string, p *ParsedArgs) (bool, string, error) {
	if action == "add" {
		if !p.HasFlag("type") || !p.HasFlag("default") {
			return false, "", errors.New("field add requires --type and --default")
		}
		ftype := p.Flags["type"]
		defVal, err := parseCustomFieldValue(ftype, p.Flags["default"])
		if err != nil {
			return false, "", fmt.Errorf("invalid --default: %w", err)
		}
		isContent := p.Bools["content"]
		changed, err := addOrReactivateField(cfg, name, ftype, defVal, isContent)
		if err != nil {
			return false, "", err
		}
		defArg := p.Flags["default"]
		if defArg == "" {
			defArg = `""`
		}
		parts := []string{"field", "add", name, "--type", ftype, "--default", defArg}
		if isContent {
			parts = append(parts, "--content")
		}
		return changed, strings.Join(parts, " "), nil
	}

	if p.HasFlag("type") || p.HasFlag("default") || p.Bools["content"] {
		return false, "", errors.New("field remove does not take --type, --default, or --content")
	}
	existing, ok := cfg.Fields[name]
	if !ok {
		return false, "", fmt.Errorf("custom field %q is not declared", name)
	}
	if fieldAppearsAnywhere(r, name) {
		if existing.Retired {
			return false, "", nil
		}
		existing.Retired = true
		cfg.Fields[name] = existing
		return true, fmt.Sprintf("field remove %s", name), nil
	}
	delete(cfg.Fields, name)
	return true, fmt.Sprintf("field remove %s", name), nil
}

func addOrReactivateField(cfg *core.Config, name, ftype string, defVal any, isContent bool) (bool, error) {
	if existing, ok := cfg.Fields[name]; ok {
		if existing.Type != ftype || existing.Content != isContent || existing.Default != defVal {
			return false, fmt.Errorf("custom field %q already declared with different type, content, or default", name)
		}
		if existing.Retired {
			existing.Retired = false
			cfg.Fields[name] = existing
			return true, nil
		}
		return false, nil
	}
	cfg.Fields[name] = core.FieldDecl{Type: ftype, Default: defVal, Content: isContent}
	return true, nil
}

func parseCustomFieldValue(ftype, raw string) (any, error) {
	switch ftype {
	case "string":
		return core.NormalizeString(raw)
	case "integer":
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid integer %q", raw)
		}
		if n < core.MinSafeInt || n > core.MaxSafeInt {
			return nil, fmt.Errorf("integer %d out of safe range", n)
		}
		return n, nil
	case "boolean":
		switch strings.TrimSpace(raw) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return nil, fmt.Errorf("invalid boolean %q (must be true or false)", raw)
		}
	default:
		return nil, fmt.Errorf("invalid field type %q (must be string, integer, or boolean)", ftype)
	}
}

func fieldAppearsAnywhere(r *repo.Repository, name string) bool {
	for _, lr := range r.Reqs {
		if lr.Req != nil {
			if _, ok := lr.Req.Custom[name]; ok {
				return true
			}
			if _, ok := lr.Req.Content.Custom[name]; ok {
				return true
			}
		}
		for _, vc := range lr.Versions {
			if _, ok := vc.Custom[name]; ok {
				return true
			}
		}
		for _, e := range lr.Log {
			if _, ok := e.Set[name]; ok {
				return true
			}
		}
	}
	return false
}

func fieldsToJSON(cfg *core.Config) map[string]any {
	out := map[string]any{}
	if cfg == nil {
		return out
	}
	for name, f := range cfg.Fields {
		fm := map[string]any{
			"type":    f.Type,
			"default": f.Default,
			"content": f.Content,
		}
		if f.Retired {
			fm["retired"] = true
		}
		out[name] = fm
	}
	return out
}

func printFieldsText(w interface{ Write([]byte) (int, error) }, cfg *core.Config) {
	if cfg == nil || len(cfg.Fields) == 0 {
		return
	}
	var names []string
	for k := range cfg.Fields {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		f := cfg.Fields[k]
		extra := ""
		if f.Content {
			extra += " content"
		}
		if f.Retired {
			extra += " retired"
		}
		outf(w, "%s  %s  default=%v%s\n", k, f.Type, f.Default, extra)
	}
}
