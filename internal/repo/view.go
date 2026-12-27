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
// Ref: ec44df17, 63643873, b3335f80, 5b13f4f2, 3d7ce59f, b328b27e, 2543cf76, 3b77bb8a, 8f1516e2, 02cbb603, 64b9350a, a9e2e4a4, f68d0eb1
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

	// Build content map with attachment sizes
	contentMap := buildContentJSON(lr, displayContent, cfg, opts.ForCEL)

	m := map[string]any{
		"id":       lr.ID,
		"version":  displayVersion,
		"status":   req.Status,
		"modified": core.FormatUTCDate(lr.Modified),
		"group":    group,
		"labels":   labels,
		"content":  contentMap,
	}

	if lr.Partner != "" {
		m["partner"] = lr.Partner
	}

	// Prepare optional fields
	atts := buildAttachmentsJSON(lr, req.Attachments)
	var linksVal any = buildLinksJSON(req.Links)
	var backlinks []Backlink
	if r != nil {
		backlinks = r.ComputeBacklinks(lr.ID)
	}
	if backlinks == nil {
		backlinks = []Backlink{}
	}
	var backlinksVal any = backlinks
	if opts.ForCEL {
		lm := make([]any, 0, len(req.Links))
		for _, l := range buildLinksJSON(req.Links) {
			lm = append(lm, map[string]any{"type": l.Type, "target": l.Target})
		}
		linksVal = lm
		bm := make([]any, 0, len(backlinks))
		for _, b := range backlinks {
			bm = append(bm, map[string]any{"type": b.Type, "source": b.Source})
		}
		backlinksVal = bm
	}

	includeAttsAndLinks := opts.ShowDefault || opts.Full || opts.ForCEL
	includeFull := opts.Full || opts.ForCEL

	var omitted []string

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
	} else {
		if req.Rationale != "" {
			omitted = append(omitted, "rationale")
		}
		if len(backlinks) > 0 {
			omitted = append(omitted, "backlinks")
		}
	}

	// Custom fields outside of content (a9e2e4a4: retired custom fields not shown outside content)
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
		} else {
			if present && val != decl.Default {
				omitted = append(omitted, name)
			}
		}
	}

	if opts.IncludeLog {
		m["log"] = buildLogJSON(lr.Log)
	} else if !opts.ForCEL && len(lr.Log) > 0 {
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

	if !opts.ForCEL {
		sort.Strings(omitted)
		if omitted == nil {
			omitted = []string{}
		}
		m["omitted"] = omitted
	}

	return m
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
		// f68d0eb1: missing non-retired content custom fields have their default;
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
			em["link-add"] = e.LinkAdd
		}
		if len(e.LinkRemove) > 0 {
			em["link-remove"] = e.LinkRemove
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
// Ref: c14cfdd8, 786cc405, 52e9ab18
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
			return nil, nil, fmt.Errorf("snapshot %s references missing requirement %s", snap.Meta.Name, ref.ID)
		}
		st, err := core.ReplayLog(orig.Log, ref.Head)
		if err != nil {
			return nil, nil, fmt.Errorf("replaying log for %s at snapshot %s: %w", ref.ID, snap.Meta.Name, err)
		}
		content, ok := orig.Versions[ref.Version]
		if !ok {
			return nil, nil, fmt.Errorf("version %s missing for %s at snapshot %s", ref.Version, ref.ID, snap.Meta.Name)
		}
		// Log entries up to ref.Head and only versions present in snapLog (2822514c)
		var snapLog []core.LogEntry
		snapVersions := make(map[string]core.Content)
		for _, e := range orig.Log {
			snapLog = append(snapLog, e)
			if vc, ok := orig.Versions[e.Version]; ok {
				snapVersions[e.Version] = vc
			}
			if e.ID == ref.Head {
				break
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
