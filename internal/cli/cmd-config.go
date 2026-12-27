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

type groupOutput struct {
	Groups     [][]string           `json:"groups"`
	Commit     *string              `json:"commit,omitempty"`
	HasCommit  bool                 `json:"-"`
	Notices    []repo.Finding       `json:"notices,omitempty"`
	Errors     []repo.Finding       `json:"errors,omitempty"`
	SyncNeeded *gitx.SyncNeededInfo `json:"sync-needed,omitempty"`
}

func (a *App) cmdGroup(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	jsonMode := p.Bools["json"]

	if len(p.Args) == 0 {
		if p.HasFlag("m") {
			return 2, errors.New("-m is not valid when listing groups")
		}
		r, err := repo.Open(a.WorkDir)
		if err != nil {
			return 2, err
		}
		groups := sortedGroups(r.Config)
		if jsonMode {
			return 0, WriteJSON(a.Stdout, map[string]any{"groups": groups})
		}
		for _, g := range groups {
			fmt.Fprintln(a.Stdout, core.FormatGroupPath(g))
		}
		return 0, nil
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
	changed := false

	if action == "add" {
		for i := 1; i <= len(path); i++ {
			sub := path[:i]
			if !cfg.HasGroup(sub) {
				cfg.Groups = append(cfg.Groups, append([]string(nil), sub...))
				changed = true
			}
		}
	} else {
		if !cfg.HasGroup(path) {
			return 2, fmt.Errorf("group %q is not declared", p.Args[1])
		}
		// Cannot remove if subgroups exist (zjrznrzkvmvsrrmr:51f58f3648a4048913ec0b21950e7b046c97b85ead2c4b4dcd2d00fdfa15a4ec, strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a)
		for _, g := range cfg.Groups {
			if len(g) > len(path) && core.GroupHasPrefix(g, path) {
				msg := fmt.Sprintf("cannot remove group %q: subgroup %q is still declared", p.Args[1], core.FormatGroupPath(g))
				return 2, ErrWithFindings(msg, []repo.Finding{{Code: "format", Message: msg, IDs: []string{}}})
			}
		}
		// Cannot remove if current state of any requirement uses it (kytzsswtzgzkjzgm:77712bff606f0387e6237fa257b6c80adc2ce04e9bdf7f51863c3357c1cfefa3, strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a)
		var usedIDs []string
		for id, lr := range tx.Repo.Reqs {
			if lr.Req != nil && core.EqualStringSlice(lr.Req.Group, path) {
				usedIDs = append(usedIDs, id)
			}
		}
		if len(usedIDs) > 0 {
			sort.Strings(usedIDs)
			var findings []repo.Finding
			for _, id := range usedIDs {
				findings = append(findings, repo.Finding{
					Code:    "undeclared",
					Message: fmt.Sprintf("requirement %s uses group %s", id, p.Args[1]),
					IDs:     []string{id},
				})
			}
			return 2, ErrWithFindings(fmt.Sprintf("cannot remove group %q: used by %d requirement(s)", p.Args[1], len(usedIDs)), findings)
		}
		var kept [][]string
		for _, g := range cfg.Groups {
			if !core.EqualStringSlice(g, path) {
				kept = append(kept, g)
			}
		}
		cfg.Groups = kept
		changed = true
	}

	var commitPtr *string
	if changed {
		msg := p.Flags["m"]
		if msg == "" {
			msg = fmt.Sprintf("group %s %s", action, p.Args[1])
		} else {
			msg, err = core.NormalizeString(msg)
			if err != nil || msg == "" {
				return 2, errors.New("message must not be empty")
			}
		}
		if err := tx.WriteConfig(cfg); err != nil {
			return 2, tx.RollbackWithErr(err)
		}
		commit, _, chk, cerr := tx.Commit(msg)
		if cerr != nil {
			if chk != nil {
				return 2, ErrWithFindings(cerr.Error(), chk.Errors)
			}
			return 2, cerr
		}
		commitPtr = &commit
	}

	groups := sortedGroups(cfg)
	sn := gitx.SyncNeeded(tx.Repo.Root)
	if jsonMode {
		out := map[string]any{
			"groups": groups,
			"commit": commitPtr,
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	for _, g := range groups {
		fmt.Fprintln(a.Stdout, core.FormatGroupPath(g))
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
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
	jsonMode := p.Bools["json"]

	if len(p.Args) == 0 {
		if p.HasFlag("m") {
			return 2, errors.New("-m is not valid when listing labels")
		}
		r, err := repo.Open(a.WorkDir)
		if err != nil {
			return 2, err
		}
		labels := sortedLabels(r.Config)
		if jsonMode {
			return 0, WriteJSON(a.Stdout, map[string]any{"labels": labels})
		}
		for _, l := range labels {
			fmt.Fprintln(a.Stdout, l)
		}
		return 0, nil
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
	changed := false
	if action == "add" {
		if !cfg.HasLabel(label) {
			cfg.Labels = append(cfg.Labels, label)
			changed = true
		}
	} else {
		if !cfg.HasLabel(label) {
			return 2, fmt.Errorf("label %q is not declared", label)
		}
		// Cannot remove if current state of any requirement uses it (kytzsswtzgzkjzgm:77712bff606f0387e6237fa257b6c80adc2ce04e9bdf7f51863c3357c1cfefa3, strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a)
		var usedIDs []string
		for id, lr := range tx.Repo.Reqs {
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
			var findings []repo.Finding
			for _, id := range usedIDs {
				findings = append(findings, repo.Finding{
					Code:    "undeclared",
					Message: fmt.Sprintf("requirement %s uses label %s", id, label),
					IDs:     []string{id},
				})
			}
			return 2, ErrWithFindings(fmt.Sprintf("cannot remove label %q: used by %d requirement(s)", label, len(usedIDs)), findings)
		}
		var kept []string
		for _, l := range cfg.Labels {
			if l != label {
				kept = append(kept, l)
			}
		}
		cfg.Labels = kept
		changed = true
	}

	var commitPtr *string
	if changed {
		msg := p.Flags["m"]
		if msg == "" {
			msg = fmt.Sprintf("label %s %s", action, label)
		} else {
			msg, err = core.NormalizeString(msg)
			if err != nil || msg == "" {
				return 2, errors.New("message must not be empty")
			}
		}
		if err := tx.WriteConfig(cfg); err != nil {
			return 2, tx.RollbackWithErr(err)
		}
		commit, _, chk, cerr := tx.Commit(msg)
		if cerr != nil {
			if chk != nil {
				return 2, ErrWithFindings(cerr.Error(), chk.Errors)
			}
			return 2, cerr
		}
		commitPtr = &commit
	}

	labels := sortedLabels(cfg)
	sn := gitx.SyncNeeded(tx.Repo.Root)
	if jsonMode {
		out := map[string]any{
			"labels": labels,
			"commit": commitPtr,
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	for _, l := range labels {
		fmt.Fprintln(a.Stdout, l)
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
	jsonMode := p.Bools["json"]

	if len(p.Args) == 0 {
		if p.HasFlag("m") || p.HasFlag("type") || p.HasFlag("default") || p.Bools["content"] {
			return 2, errors.New("unexpected options when listing fields")
		}
		r, err := repo.Open(a.WorkDir)
		if err != nil {
			return 2, err
		}
		fieldsMap := fieldsToJSON(r.Config)
		if jsonMode {
			return 0, WriteJSON(a.Stdout, map[string]any{"fields": fieldsMap})
		}
		printFieldsText(a.Stdout, r.Config)
		return 0, nil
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
	changed := false

	if action == "add" {
		if !p.HasFlag("type") || !p.HasFlag("default") {
			return 2, errors.New("field add requires --type and --default")
		}
		ftype := p.Flags["type"]
		defVal, err := parseCustomFieldValue(ftype, p.Flags["default"])
		if err != nil {
			return 2, fmt.Errorf("invalid --default: %w", err)
		}
		isContent := p.Bools["content"]

		if existing, ok := cfg.Fields[name]; ok {
			if existing.Type != ftype || existing.Content != isContent || existing.Default != defVal {
				return 2, fmt.Errorf("custom field %q already declared with different type, content, or default", name)
			}
			if existing.Retired {
				// Re-activate retired custom field (nkrkzpvgwhnwgryg:c1b354bdb49ae30bbcd6c033874d0b985babbfb9f79aab656301d74b070cb597)
				existing.Retired = false
				cfg.Fields[name] = existing
				changed = true
			}
			// Otherwise no-op (zsmpghmqxttyhkqt:26b0e81d3e16f5fff648db7d9b786fee05a9b35ba024e869c8b44b48557a7d3e)
		} else {
			cfg.Fields[name] = core.FieldDecl{
				Type:    ftype,
				Default: defVal,
				Content: isContent,
			}
			changed = true
		}
	} else {
		if p.HasFlag("type") || p.HasFlag("default") || p.Bools["content"] {
			return 2, errors.New("field remove does not take --type, --default, or --content")
		}
		existing, ok := cfg.Fields[name]
		if !ok {
			return 2, fmt.Errorf("custom field %q is not declared", name)
		}
		used := fieldAppearsAnywhere(tx.Repo, name)
		if used {
			if !existing.Retired {
				existing.Retired = true
				cfg.Fields[name] = existing
				changed = true
			}
		} else {
			delete(cfg.Fields, name)
			changed = true
		}
	}

	var commitPtr *string
	if changed {
		msg := p.Flags["m"]
		if msg == "" {
			if action == "add" {
				defArg := p.Flags["default"]
				if defArg == "" {
					defArg = `""`
				}
				parts := []string{"field", "add", name, "--type", p.Flags["type"], "--default", defArg}
				if p.Bools["content"] {
					parts = append(parts, "--content")
				}
				msg = strings.Join(parts, " ")
			} else {
				msg = fmt.Sprintf("field %s %s", action, name)
			}
		} else {
			msg, err = core.NormalizeString(msg)
			if err != nil || msg == "" {
				return 2, errors.New("message must not be empty")
			}
		}
		if err := tx.WriteConfig(cfg); err != nil {
			return 2, tx.RollbackWithErr(err)
		}
		commit, _, chk, cerr := tx.Commit(msg)
		if cerr != nil {
			if chk != nil {
				return 2, ErrWithFindings(cerr.Error(), chk.Errors)
			}
			return 2, cerr
		}
		commitPtr = &commit
	}

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if jsonMode {
		out := map[string]any{
			"fields": fieldsToJSON(cfg),
			"commit": commitPtr,
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	printFieldsText(a.Stdout, cfg)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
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
		fmt.Fprintf(w, "%s  %s  default=%v%s\n", k, f.Type, f.Default, extra)
	}
}
