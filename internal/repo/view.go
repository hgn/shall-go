package repo

import (
	"fmt"
	"sort"

	"github.com/hgn/shall-go/internal/core"
)

// ViewOptions controls which keys are included in a requirement's JSON object.
type ViewOptions struct {
	ShowDefault   bool // true for `show` (includes attachment & links by default), false for `list`
	Full          bool
	IncludeLog    bool
	IncludeVers   bool
	OmitBacklinks bool // true for conflict-side
	ForCEL        bool // true for CEL filter variable `req`
}

// BuildReqMap constructs the exact JSON representation of a requirement according to
// interface:json requirements and common.json.
// Ref: ywmmxzhqwjyjpkyq:e5e83e5e9b3684b126ed2845e6832c274999361d7054bc7c9fb830ca8fd0da8e, pkpmkrqktnssqhnp:eb2f30e3e6bb52b47efc316a255ce991b4fd1ff53c307da9f609c645604fcb73, vkkknzrgwhzvnqxp:512febb0cd6e4c4713f4fac4ccf44b38ce26eaf27551d71d95814034018981d2, nvhkzmzjxwjkrtyp:b71b4ef6c5b80aed1138a5a5b67cd36dad03986803777d3a4d4cd2d413308d23, kxqwynszjszjkngy:b53573aa4f3d7782464ebda0aaf68b40b806cbb3dec524137333ad8412f33dd1, vkjrvjqynrtqtynt:4cd52305d354d194befc851839170f7ff85a9023df5a15f7b940116e7d289fda, jnmkwzqpxpzhxjpm:4326f5fd53f3176bac275d1dfa02bde4c3ae66aa714f0b16fe87662db8adb248, kvqqvvrtrqgwpyxh:f8806dffae0e06a8e051d6e3526f867f7b7d84a0f53ece16d6c768556d8a9db0, rzhnhpyjzwpnpyyx:ae2dc52c4f9fed4c67b402554f914c276ab00a5392ea33f429484f442b2cc606, gjwvvpgkskvrhzmx:bea75c13a65555806c3e82bf84ba3d81bb167892dc6bbb52b0c4f7e085ae38b7, pmvskngtwknsnqhs:92249e91b435bc57ebf7eeef307ac9067bc1d0afb0b5fd893269288be95c247b, tsyjymtmjnrtnmqy:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c, zprxgyvhpwtnswvm:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5
func BuildReqMap(r *Repository, cfg *core.Config, lr *LoadedReq, displayContent core.Content, displayVersion string, opts ViewOptions) map[string]any {
	req := lr.Req
	if cfg == nil {
		cfg = r.Config
	}
	if cfg == nil {
		cfg = core.DefaultConfig()
	}

	group := req.Group
	if group == nil {
		group = []string{}
	}
	labels := req.Labels
	if labels == nil {
		labels = []string{}
	}

	m := map[string]any{
		"id":      core.FormatReqID(lr.ID),
		"version": displayVersion,
		"status":  req.Status,
		"group":   group,
		"labels":  labels,
		"content": buildContentJSON(lr, displayContent, cfg, opts.ForCEL),
	}
	if lr.Partner != "" {
		m["partner"] = lr.Partner
	}

	var omitted []string
	// a filter always has the key, with an empty string for a missing date
	if modified := lr.FormatModified(core.FormatUTCDate); modified != "" || opts.ForCEL {
		m["modified"] = modified
	} else {
		omitted = append(omitted, "modified")
	}
	omitted = addLinksAndAttsToReqMap(r, lr, m, opts, omitted)
	omitted = addCustomFieldsToReqMap(cfg, req, m, opts.Full || opts.ForCEL, omitted)
	omitted = addHistoryFieldsToReqMap(lr, cfg, m, opts, omitted)

	if !opts.ForCEL {
		sort.Strings(omitted)
		if omitted == nil {
			omitted = []string{}
		}
		m["omitted"] = omitted
	}
	return m
}

func addLinksAndAttsToReqMap(r *Repository, lr *LoadedReq, m map[string]any, opts ViewOptions, omitted []string) []string {
	req := lr.Req
	atts := buildAttachmentsJSON(lr, req.Attachments)
	linksVal, backlinks, backlinksVal := buildLinkValuesForReqMap(r, lr, opts.ForCEL)

	includeAttsAndLinks := opts.ShowDefault || opts.Full || opts.ForCEL
	includeFull := opts.Full || opts.ForCEL

	if includeAttsAndLinks {
		m["attachment"] = atts
		m["links"] = linksVal
	} else {
		if len(req.Attachments) > 0 {
			omitted = append(omitted, "attachment")
		}
		if len(req.Links) > 0 {
			omitted = append(omitted, "links")
		}
	}

	if includeFull {
		m["rationale"] = req.Rationale
		if !opts.OmitBacklinks {
			m["backlinks"] = backlinksVal
		} else if len(backlinks) > 0 {
			omitted = append(omitted, "backlinks")
		}
		return omitted
	}
	if req.Rationale != "" {
		omitted = append(omitted, "rationale")
	}
	if len(backlinks) > 0 {
		omitted = append(omitted, "backlinks")
	}
	return omitted
}

func buildLinkValuesForReqMap(r *Repository, lr *LoadedReq, forCEL bool) (any, []Backlink, any) {
	formattedLinks := buildLinksJSON(lr.Req.Links)
	var linksVal any = formattedLinks
	var backlinks []Backlink
	if r != nil {
		rawBls := r.ComputeBacklinks(lr.ID)
		backlinks = make([]Backlink, len(rawBls))
		for i, b := range rawBls {
			backlinks[i] = Backlink{Type: b.Type, Source: core.FormatReqID(b.Source)}
		}
	}
	if backlinks == nil {
		backlinks = []Backlink{}
	}
	var backlinksVal any = backlinks
	if forCEL {
		lm := make([]any, 0, len(formattedLinks))
		for _, l := range formattedLinks {
			lm = append(lm, map[string]any{"type": l.Type, "target": l.Target})
		}
		linksVal = lm
		bm := make([]any, 0, len(backlinks))
		for _, b := range backlinks {
			bm = append(bm, map[string]any{"type": b.Type, "source": b.Source})
		}
		backlinksVal = bm
	}
	return linksVal, backlinks, backlinksVal
}

func addCustomFieldsToReqMap(cfg *core.Config, req *core.Requirement, m map[string]any, includeFull bool, omitted []string) []string {
	// Custom fields outside of content (tsyjymtmjnrtnmqy:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c: retired custom fields not shown outside content)
	var customNames []string
	for name, decl := range cfg.Fields {
		if decl.Content || decl.Retired {
			continue
		}
		customNames = append(customNames, name)
	}
	sort.Strings(customNames)
	for _, name := range customNames {
		decl := cfg.Fields[name]
		val, present := req.Custom[name]
		if !present {
			val = decl.Default
		}
		if includeFull {
			m[name] = val
		} else if present && val != decl.Default {
			omitted = append(omitted, name)
		}
	}
	return omitted
}

func addHistoryFieldsToReqMap(lr *LoadedReq, cfg *core.Config, m map[string]any, opts ViewOptions, omitted []string) []string {
	// a log that cannot be read is left out even if it was asked for
	// (kxqwynszjszjkngy:b53573aa4f3d7782464ebda0aaf68b40b806cbb3dec524137333ad8412f33dd1)
	if opts.IncludeLog && len(lr.Log) > 0 {
		m["log"] = buildLogJSON(lr.Log)
	} else if !opts.ForCEL {
		omitted = append(omitted, "log")
	}

	if opts.IncludeVers {
		versMap := make(map[string]any, len(lr.Versions))
		for vh, vc := range lr.Versions {
			versMap[vh] = buildContentJSON(lr, vc, cfg, false)
		}
		m["versions"] = versMap
	} else if !opts.ForCEL && len(lr.Versions) > 1 {
		omitted = append(omitted, "versions")
	}
	return omitted
}

func buildContentJSON(lr *LoadedReq, c core.Content, cfg *core.Config, forCEL bool) map[string]any {
	m := map[string]any{
		"text": c.Text,
	}
	if c.Formal != "" {
		m["formal"] = c.Formal
		m["formal-language"] = c.FormalLanguage
	} else if forCEL {
		m["formal"] = ""
		m["formal-language"] = ""
	}
	if len(c.Attachments) > 0 {
		m["attachment"] = buildAttachmentsJSON(lr, c.Attachments)
	} else if forCEL {
		m["attachment"] = []map[string]any{}
	}
	for k, v := range c.Custom {
		m[k] = v
	}
	if forCEL && cfg != nil {
		// zprxgyvhpwtnswvm:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5: missing non-retired content custom fields have their default;
		// retired custom fields exist only in content and only if the requirement has them there.
		for name, decl := range cfg.Fields {
			if decl.Content && !decl.Retired {
				if _, ok := m[name]; !ok {
					m[name] = decl.Default
				}
			}
		}
	}
	return m
}

func buildAttachmentsJSON(lr *LoadedReq, atts []core.Attachment) []map[string]any {
	out := make([]map[string]any, 0, len(atts))
	for _, a := range atts {
		am := map[string]any{
			"name":        a.Name,
			"type":        a.Type,
			"hash":        a.Hash,
			"description": a.Description,
		}
		if sz, ok := lr.AttachmentSize(a.Hash); ok {
			am["size"] = sz
		}
		out = append(out, am)
	}
	return out
}

func buildLinksJSON(links []core.Link) []core.Link {
	if links == nil {
		return []core.Link{}
	}
	out := make([]core.Link, len(links))
	copy(out, links)
	core.SortLinks(out)
	for i := range out {
		out[i].Target = core.FormatReqID(out[i].Target)
	}
	return out
}

func formatLinkStrings(links []string) []string {
	out := make([]string, len(links))
	for i, s := range links {
		out[i] = core.FormatLinkString(s)
	}
	return out
}

func buildLogJSON(entries []core.LogEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		prev := e.Prev
		if prev == nil {
			prev = []string{}
		}
		em := map[string]any{
			"id":      e.ID,
			"prev":    prev,
			"version": e.Version,
			"date":    core.FormatUTCDate(e.Date),
			"author":  e.Author,
			"message": e.Message,
		}
		if e.Agent != "" {
			em["agent"] = e.Agent
		}
		if len(e.LinkAdd) > 0 {
			em["link-add"] = formatLinkStrings(e.LinkAdd)
		}
		if len(e.LinkRemove) > 0 {
			em["link-remove"] = formatLinkStrings(e.LinkRemove)
		}
		if len(e.Set) > 0 {
			setCopy := make(map[string]any, len(e.Set))
			for k, v := range e.Set {
				if k == "attachment" {
					if atts, ok := v.([]core.Attachment); ok {
						am := make([]map[string]any, len(atts))
						for i, a := range atts {
							am[i] = a.ToMap()
						}
						setCopy[k] = am
						continue
					}
				}
				setCopy[k] = v
			}
			em["set"] = setCopy
		}
		out = append(out, em)
	}
	return out
}

// ReconstructAtSnapshot builds a virtual Repository representing the state at snap.
// Ref: whmwzxxrvzjxrgqk:8d9a97bfb998a2306beb2c8392705f70f485cf2151368b4bff1254eba580aba3, qrpwwmgnmqnvspww:f4452928cdb7a99728d0de3b379e2276789eeec785a3868be6c22358bf626145, njystvhrvnnnxnvp:a53ef7a4071a2fc47652b00fde4b07cc3973f2ba4ab43cf7716db782e0518dd9
func (r *Repository) ReconstructAtSnapshot(snap *LoadedSnapshot) (*Repository, []Finding, error) {
	sr := &Repository{
		Root:           r.Root,
		GitCommonDir:   r.GitCommonDir,
		Store:          r.Store,
		Config:         snap.Config,
		Reqs:           make(map[string]*LoadedReq, len(snap.Refs)),
		PartnerReqs:    make(map[string]*LoadedReq),
		AllPartnerReqs: make(map[string][]*LoadedReq),
	}

	for _, ref := range snap.Refs {
		orig, ok := r.Reqs[ref.ID]
		if !ok {
			return nil, nil, fmt.Errorf("snapshot %s references missing requirement %s", snap.Meta.Name, core.FormatReqID(ref.ID))
		}
		st, err := core.ReplayLog(orig.Log, ref.Head)
		if err != nil {
			return nil, nil, fmt.Errorf("replaying log for %s at snapshot %s: %w", core.FormatReqID(ref.ID), snap.Meta.Name, err)
		}
		content, ok := orig.Versions[ref.Version]
		if !ok {
			return nil, nil, fmt.Errorf("version %s missing for %s at snapshot %s", ref.Version, core.FormatReqID(ref.ID), snap.Meta.Name)
		}
		// Only what led to ref.Head belongs to this state, the log may hold entries of other
		// branches before it (jrjjnhmwnwyhqjnp:a0bf219836f820e3a8c2b1bce81c59c20b93d29d3db96035a985aa5726d67640).
		snapLog := core.EntriesUpTo(orig.Log, ref.Head)
		snapVersions := make(map[string]core.Content)
		for _, e := range snapLog {
			if vc, ok := orig.Versions[e.Version]; ok {
				snapVersions[e.Version] = vc
			}
		}
		snapVersions[ref.Version] = content
		req := &core.Requirement{
			ID:          ref.ID,
			Status:      st.Status,
			Group:       st.Group,
			Labels:      st.Labels,
			Rationale:   st.Rationale,
			Attachments: st.Attachments,
			Links:       st.Links,
			Custom:      st.Custom,
			Content:     content,
		}
		sr.Reqs[ref.ID] = &LoadedReq{
			ID:       ref.ID,
			Req:      req,
			Version:  ref.Version,
			Log:      snapLog,
			HeadID:   ref.Head,
			Modified: st.Date,
			Versions: snapVersions,
			Store:    orig.Store,
		}
	}

	var errs []Finding
	if snap.Config != nil && len(snap.Config.Remotes) > 0 && r.GitCommonDir != "" {
		sr.loadPartners(snap.Config.Remotes, r.Root, r.GitCommonDir, map[string]bool{})
		for _, p := range sr.Partners {
			if p.Missing {
				errs = append(errs, Finding{
					Code:    "remote-missing",
					Message: fmt.Sprintf("partner %q has not been fetched at commit %s", p.Name, p.Commit),
					IDs:     []string{},
				})
			}
		}
	}

	return sr, errs, nil
}
