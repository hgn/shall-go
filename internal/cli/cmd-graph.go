package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/repo"
)

type graphLink struct {
	Type   string `json:"type"`
	Target string `json:"target"`
}

type graphBacklink struct {
	Type   string `json:"type"`
	Source string `json:"source"`
}

type graphAttachment struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Binding     bool   `json:"binding"`
}

type graphCustomField struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type graphReq struct {
	ID             string             `json:"id"`
	Version        string             `json:"version"`
	Status         string             `json:"status"`
	Modified       string             `json:"modified"`
	Group          []string           `json:"group"`
	Labels         []string           `json:"labels"`
	Text           string             `json:"text"`
	Formal         string             `json:"formal,omitempty"`
	FormalLanguage string             `json:"formalLanguage,omitempty"`
	Rationale      string             `json:"rationale,omitempty"`
	Custom         []graphCustomField `json:"custom,omitempty"`
	Attachments    []graphAttachment  `json:"attachments,omitempty"`
	Links          []graphLink        `json:"links"`
	Backlinks      []graphBacklink    `json:"backlinks"`
}

type graphOutsideReq struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Status  string `json:"status,omitempty"`
	Partner string `json:"partner,omitempty"`
}

type graphPayload struct {
	Snapshot     string                     `json:"snapshot,omitempty"`
	Requirements []graphReq                 `json:"requirements"`
	Outside      map[string]graphOutsideReq `json:"outside"`
}

// cmdGraph implements `shall graph [--all] [--group <g>] [--labels <l>] [--filter <expr>] [--snapshot <ref>]`.
// Ref: pzhstpwmnsjzshnk, pynthvrmqjvmrwvw, kqzpjxkwtjhxxwjm, tyxstpsmpjwktznm, pwpzjwygxghxwykq,
// wqjqwrrgjqszwqqq, rhpqwxqnsvszpjpt, jxwrrsjwmpwkmyjm, pmqkrvpwxwgnmnwh, kjtgmnpgvgqwjzhq,
// nnkhgtgjnngyvkmh, jnvgvthjrksnhspn, rhmgwpqphxqrtqyg, tgrpgyjvwmvhnxvs, symrynnmjhxpmzvs,
// vkyrxxwwpqkkhvtq, ywttntwwwkwhsrtj
func (a *App) cmdGraph(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "all", IsBool: true},
		{Name: "group"},
		{Name: "labels"},
		{Name: "filter"},
		{Name: "snapshot"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	// pynthvrmqjvmrwvw: shall graph always writes HTML; together with --json it fails.
	if p.Bools["json"] {
		return 2, errors.New("shall graph always writes HTML and does not support --json")
	}
	if len(p.Args) > 0 {
		return 2, errors.New("graph takes no positional arguments")
	}

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	viewRepo := r
	snapLabel := ""
	if p.HasFlag("snapshot") {
		snap, err := r.ResolveSnapshot(p.Flags["snapshot"])
		if err != nil {
			return 2, err
		}
		sr, _, err := r.ReconstructAtSnapshot(snap)
		if err != nil {
			return 2, err
		}
		viewRepo = sr
		snapLabel = snap.Meta.Name
	}

	cfg := viewRepo.Config
	if cfg == nil {
		cfg = core.DefaultConfig()
	}

	// kqzpjxkwtjhxxwjm: validate --group, --labels, --filter identically to shall list
	var filterGroup []string
	if p.HasFlag("group") {
		gp, err := core.ParseGroupPath(p.Flags["group"])
		if err != nil || len(gp) == 0 {
			return 2, fmt.Errorf("invalid group %q", p.Flags["group"])
		}
		if !cfg.HasGroup(gp) {
			return 2, fmt.Errorf("group %q is not declared", p.Flags["group"])
		}
		filterGroup = gp
	}

	var filterLabels []string
	if p.HasFlag("labels") {
		raw := strings.TrimSpace(p.Flags["labels"])
		if raw == "" {
			return 2, errors.New("--labels must not be empty")
		}
		seenL := map[string]bool{}
		for _, l := range strings.Split(raw, ",") {
			l = strings.TrimSpace(l)
			if !core.IsValidName(l) || !cfg.HasLabel(l) {
				return 2, fmt.Errorf("label %q is not declared", l)
			}
			if seenL[l] {
				return 2, fmt.Errorf("label %q given more than once", l)
			}
			seenL[l] = true
			filterLabels = append(filterLabels, l)
		}
	}

	var celEval func(map[string]any) (bool, error)
	if p.HasFlag("filter") {
		fn, err := compileCELFilter(p.Flags["filter"])
		if err != nil {
			return 2, err
		}
		celEval = fn
	}

	var allReqs []*repo.LoadedReq
	for _, lr := range viewRepo.Reqs {
		if lr.Req == nil {
			continue
		}
		allReqs = append(allReqs, lr)
	}
	sort.Slice(allReqs, func(i, j int) bool {
		gi, gj := allReqs[i].Req.Group, allReqs[j].Req.Group
		if len(gi) == 0 && len(gj) > 0 {
			return false
		}
		if len(gi) > 0 && len(gj) == 0 {
			return true
		}
		if cmp := core.CompareGroupPaths(gi, gj); cmp != 0 {
			return cmp < 0
		}
		return allReqs[i].ID < allReqs[j].ID
	})

	var matched []*repo.LoadedReq
	for _, lr := range allReqs {
		if len(filterGroup) > 0 && !core.GroupHasPrefix(lr.Req.Group, filterGroup) {
			continue
		}
		if len(filterLabels) > 0 && !hasAllLabels(lr.Req.Labels, filterLabels) {
			continue
		}
		if celEval != nil {
			reqMap := repo.BuildReqMap(viewRepo, cfg, lr, lr.Req.Content, lr.Version, repo.ViewOptions{ForCEL: true})
			ok, ferr := celEval(reqMap)
			if ferr != nil {
				return 2, fmt.Errorf("filter error on %s: %w", lr.ID, ferr)
			}
			if !ok {
				continue
			}
		}
		if !p.Bools["all"] && (lr.Req.Status == core.StatusRejected || lr.Req.Status == core.StatusRetired) {
			continue
		}
		matched = append(matched, lr)
	}

	shownSet := make(map[string]bool, len(matched))
	for _, lr := range matched {
		shownSet[lr.ID] = true
	}

	// Build payload including outside/partner linked requirements (tgrpgyjvwmvhnxvs)
	outside := map[string]graphOutsideReq{}
	addOutside := func(id string) {
		if shownSet[id] {
			return
		}
		if _, exists := outside[id]; exists {
			return
		}
		if lr, ok := viewRepo.FindRequirement(id); ok && lr != nil && lr.Req != nil {
			outside[id] = graphOutsideReq{
				ID:      lr.ID,
				Text:    lr.Req.Content.Text,
				Status:  lr.Req.Status,
				Partner: lr.Partner,
			}
		} else {
			outside[id] = graphOutsideReq{
				ID:   id,
				Text: "(missing requirement)",
			}
		}
	}

	// Collect custom field names sorted
	var customNames []string
	for name := range cfg.Fields {
		customNames = append(customNames, name)
	}
	sort.Strings(customNames)

	reqs := make([]graphReq, 0, len(matched))
	for _, lr := range matched {
		req := lr.Req
		grp := req.Group
		if grp == nil {
			grp = []string{}
		}
		lbls := req.Labels
		if lbls == nil {
			lbls = []string{}
		}

		links := make([]graphLink, 0, len(req.Links))
		for _, l := range req.Links {
			links = append(links, graphLink{Type: l.Type, Target: l.Target})
			addOutside(l.Target)
		}

		bls := viewRepo.ComputeBacklinks(lr.ID)
		backlinks := make([]graphBacklink, 0, len(bls))
		for _, b := range bls {
			backlinks = append(backlinks, graphBacklink{Type: b.Type, Source: b.Source})
			addOutside(b.Source)
		}

		var customs []graphCustomField
		for _, name := range customNames {
			decl := cfg.Fields[name]
			if decl.Retired {
				continue
			}
			var val any
			var present bool
			if decl.Content {
				val, present = req.Content.Custom[name]
			} else {
				val, present = req.Custom[name]
			}
			if !present {
				val = decl.Default
			}
			customs = append(customs, graphCustomField{Name: name, Value: val})
		}

		var atts []graphAttachment
		for _, att := range req.Content.Attachments {
			atts = append(atts, graphAttachment{
				Name:        att.Name,
				Type:        att.Type,
				Description: att.Description,
				Binding:     true,
			})
		}
		for _, att := range req.Attachments {
			atts = append(atts, graphAttachment{
				Name:        att.Name,
				Type:        att.Type,
				Description: att.Description,
				Binding:     false,
			})
		}

		reqs = append(reqs, graphReq{
			ID:             lr.ID,
			Version:        lr.Version,
			Status:         req.Status,
			Modified:       core.FormatUTCDate(lr.Modified),
			Group:          grp,
			Labels:         lbls,
			Text:           req.Content.Text,
			Formal:         req.Content.Formal,
			FormalLanguage: req.Content.FormalLanguage,
			Rationale:      req.Rationale,
			Custom:         customs,
			Attachments:    atts,
			Links:          links,
			Backlinks:      backlinks,
		})
	}

	payload := graphPayload{
		Snapshot:     snapLabel,
		Requirements: reqs,
		Outside:      outside,
	}

	// json.Marshal escapes <, >, & as \u003c, \u003e, \u0026 so </script> can never break out (pwpzjwygxghxwykq).
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return 2, err
	}
	rawJSON = bytes.ReplaceAll(rawJSON, []byte("\u2028"), []byte(`\u2028`))
	rawJSON = bytes.ReplaceAll(rawJSON, []byte("\u2029"), []byte(`\u2029`))

	html := strings.Replace(graphHTMLTemplate, "__SHALL_GRAPH_DATA__", string(rawJSON), 1)
	_, err = a.Stdout.Write([]byte(html))
	if err != nil {
		return 2, err
	}
	return 0, nil
}

const graphHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>shall graph</title>
<style>
:root {
  --bg: #f6f7f9;
  --surface: #ffffff;
  --border: #d5dae2;
  --text: #1b2230;
  --muted: #5a6475;
  --accent: #2457c5;
  --up: #0f766e;
  --up-bg: #ccfbf1;
  --down: #b45309;
  --down-bg: #fef3c7;
  --rep: #7e22ce;
  --rep-bg: #f3e8ff;
  --search: #dc2626;
  --search-bg: #fee2e2;
  --draft-border: #d97706;
  --rejected-bg: #fdf2f2;
  --retired-bg: #eef0f3;
}
* { box-sizing: border-box; }
html, body {
  margin: 0;
  padding: 0;
  height: 100%;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
  background: var(--bg);
  color: var(--text);
  overflow: hidden;
}
#app {
  display: flex;
  flex-direction: column;
  height: 100vh;
}
header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  background: var(--surface);
  border-bottom: 1px solid var(--border);
  z-index: 20;
}
header h1 {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
  letter-spacing: 0.02em;
}
.meta-pill {
  font-size: 12px;
  color: var(--muted);
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 999px;
  padding: 2px 9px;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1 1 220px;
  max-width: 380px;
}
.search-box input {
  width: 100%;
  padding: 5px 9px;
  font-size: 13px;
  border: 1px solid var(--border);
  border-radius: 6px;
  outline: none;
}
.search-box input:focus { border-color: var(--accent); }
.search-count {
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
}
.btn-group {
  display: flex;
  align-items: center;
  gap: 4px;
}
button {
  font: inherit;
  font-size: 12px;
  padding: 5px 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text);
  cursor: pointer;
}
button:hover:not(:disabled) { background: #edf1f7; }
button:disabled { opacity: 0.45; cursor: default; }
button.active {
  background: var(--accent);
  color: #fff;
  border-color: var(--accent);
}
.legend {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 11px;
  color: var(--muted);
  margin-left: auto;
}
.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.swatch {
  width: 11px;
  height: 11px;
  border-radius: 2px;
  border: 1px solid rgba(0,0,0,0.2);
  display: inline-block;
}
.swatch.up { background: var(--up-bg); border-color: var(--up); }
.swatch.down { background: var(--down-bg); border-color: var(--down); }
.swatch.rep { background: var(--rep-bg); border-color: var(--rep); }
.swatch.draft { background: #fffbeb; border: 1.5px dashed var(--draft-border); }
.swatch.retired { background: var(--retired-bg); border: 1.5px dotted #64748b; }
.swatch.impact { background: linear-gradient(90deg, #eef3fc, #2457c5); border-color: #2457c5; }

#main {
  display: flex;
  flex: 1 1 auto;
  min-height: 0;
  position: relative;
}
#viewport {
  flex: 1 1 auto;
  min-width: 0;
  position: relative;
  overflow: hidden;
  cursor: grab;
  background: var(--bg);
}
#viewport.dragging { cursor: grabbing; }
#map-canvas {
  position: absolute;
  top: 0;
  left: 0;
  transform-origin: 0 0;
  padding: 16px;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  align-content: flex-start;
  gap: 12px;
}
.group-box {
  background: rgba(255,255,255,0.88);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-width: 540px;
}
.group-header {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 8px;
  font-size: 12px;
  font-weight: 700;
  color: #334155;
  padding: 0 2px 4px 2px;
  border-bottom: 1px solid #e6eaf0;
}
.group-count {
  font-weight: 400;
  font-size: 11px;
  color: var(--muted);
}
.group-tiles {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.req-tile {
  width: 165px;
  min-height: 44px;
  padding: 5px 7px;
  border-radius: 5px;
  border: 1.5px solid #9eb5de;
  background: #f0f5ff;
  font-size: 11.5px;
  line-height: 1.3;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 3px;
  transition: opacity 0.08s ease, box-shadow 0.08s ease;
  user-select: none;
}
.req-tile:hover {
  box-shadow: 0 0 0 2px var(--accent);
  z-index: 3;
}
.req-tile .tile-text {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}
.req-tile .tile-meta {
  display: none;
  font-size: 10px;
  color: var(--muted);
  border-top: 1px solid rgba(0,0,0,0.08);
  padding-top: 3px;
  gap: 4px;
  flex-wrap: wrap;
  align-items: center;
}
#map-canvas.zoomed .req-tile {
  width: 220px;
  min-height: 64px;
}
#map-canvas.zoomed .req-tile .tile-meta {
  display: flex;
}
.req-tile.status-draft {
  border-style: dashed;
  border-color: var(--draft-border);
}
.req-tile.status-rejected {
  border-style: dotted;
  border-color: #b91c1c;
  background: var(--rejected-bg) !important;
  color: #6b2121;
  opacity: 0.72;
}
.req-tile.status-rejected .tile-text {
  text-decoration: line-through;
}
.req-tile.status-retired {
  border-style: dotted;
  border-color: #64748b;
  background: var(--retired-bg) !important;
  color: #475569;
  opacity: 0.72;
}
.req-tile.dimmed {
  opacity: 0.16 !important;
}
.req-tile.hl-self {
  box-shadow: 0 0 0 2.5px var(--accent) !important;
  opacity: 1 !important;
}
.req-tile.hl-up {
  background: var(--up-bg) !important;
  border-color: var(--up) !important;
  color: #0b4f4a !important;
  opacity: 1 !important;
}
.req-tile.hl-down {
  background: var(--down-bg) !important;
  border-color: var(--down) !important;
  color: #78350f !important;
  opacity: 1 !important;
}
.req-tile.hl-rep {
  background: var(--rep-bg) !important;
  border-color: var(--rep) !important;
  color: #581c87 !important;
  opacity: 1 !important;
}
.req-tile.hl-search {
  box-shadow: 0 0 0 2.5px var(--search) !important;
  background: var(--search-bg) !important;
  opacity: 1 !important;
}
.req-tile.selected {
  box-shadow: 0 0 0 3px #111827 !important;
  opacity: 1 !important;
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
.badge {
  display: inline-block;
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: #f1f5f9;
  color: #334155;
}
.badge.status-active { background: #dcfce7; border-color: #86efac; color: #166534; }
.badge.status-draft { background: #fef3c7; border-color: #fcd34d; color: #92400e; }
.badge.status-rejected { background: #fee2e2; border-color: #fca5a5; color: #991b1b; }
.badge.status-retired { background: #e2e8f0; border-color: #cbd5e1; color: #475569; }
.badge.dir-up { background: var(--up-bg); border-color: var(--up); color: var(--up); }
.badge.dir-down { background: var(--down-bg); border-color: var(--down); color: var(--down); }
.badge.dir-rep { background: var(--rep-bg); border-color: var(--rep); color: var(--rep); }

#chain-view {
  display: none;
  flex: 1 1 auto;
  min-width: 0;
  overflow: auto;
  padding: 20px 24px;
  background: var(--bg);
}
#chain-view.visible { display: block; }
.chain-section {
  margin-bottom: 18px;
}
.chain-section h2 {
  font-size: 13px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--muted);
  margin: 0 0 8px 0;
}
.chain-layer {
  margin-bottom: 10px;
}
.chain-layer-label {
  font-size: 11px;
  color: var(--muted);
  margin-bottom: 4px;
}
.chain-cards {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.chain-card {
  background: var(--surface);
  border: 1.5px solid var(--border);
  border-radius: 8px;
  padding: 10px 12px;
  max-width: 520px;
  min-width: 240px;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.chain-card:hover { border-color: var(--accent); }
.chain-card.center {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px rgba(36,87,197,0.2);
}
.chain-card.up { border-left: 4px solid var(--up); }
.chain-card.down { border-left: 4px solid var(--down); }
.chain-card.rep { border-left: 4px solid var(--rep); }
.chain-card.outside { border-style: dashed; cursor: default; }
.chain-card-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
}
.chain-card-text {
  font-size: 13px;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-word;
}

#detail-panel {
  flex: 0 0 390px;
  width: 390px;
  max-width: 42vw;
  background: var(--surface);
  border-left: 1px solid var(--border);
  overflow-y: auto;
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  z-index: 10;
}
#detail-panel.empty {
  display: none;
}
.detail-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}
.detail-id {
  font-size: 13px;
  font-weight: 700;
  word-break: break-all;
}
.detail-section {
  border-top: 1px solid #eceff4;
  padding-top: 10px;
}
.detail-section h3 {
  margin: 0 0 6px 0;
  font-size: 11.5px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--muted);
}
.detail-text {
  font-size: 13.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}
.detail-pre {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 5px;
  padding: 7px 9px;
  white-space: pre-wrap;
  word-break: break-word;
  margin: 4px 0 0 0;
}
.kv-table {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 4px 10px;
  font-size: 12px;
}
.kv-k { color: var(--muted); }
.kv-v { word-break: break-word; }
.link-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.link-item {
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 6px 8px;
  background: #fafbfc;
  display: flex;
  flex-direction: column;
  gap: 3px;
  text-align: left;
}
.link-item.clickable { cursor: pointer; }
.link-item.clickable:hover { border-color: var(--accent); background: #f0f5ff; }
.link-item-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 11px;
}
.link-item-text {
  font-size: 12px;
  line-height: 1.35;
  color: var(--text);
  white-space: pre-wrap;
  word-break: break-word;
}

#hover-card {
  position: fixed;
  display: none;
  max-width: 420px;
  background: #111827;
  color: #f9fafb;
  border-radius: 8px;
  padding: 10px 12px;
  box-shadow: 0 10px 25px rgba(0,0,0,0.25);
  pointer-events: none;
  z-index: 100;
  font-size: 12.5px;
  line-height: 1.45;
}
#hover-card .hc-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 11px;
  color: #cbd5e1;
  margin-bottom: 5px;
}
#hover-card .hc-text {
  white-space: pre-wrap;
  word-break: break-word;
}
.empty-state {
  padding: 40px;
  font-size: 14px;
  color: var(--muted);
}
</style>
</head>
<body>
<div id="app">
  <header>
    <h1>shall graph</h1>
    <span id="count-pill" class="meta-pill"></span>
    <span id="snap-pill" class="meta-pill" style="display:none"></span>
    <div class="search-box">
      <input id="search-input" type="search" placeholder="Search text, ID, or label..." autocomplete="off">
      <span id="search-count" class="search-count"></span>
      <button id="search-clear" type="button" style="display:none">Clear</button>
    </div>
    <div class="btn-group">
      <button id="btn-map" type="button" class="active">Map</button>
      <button id="btn-chain" type="button" disabled>Chain</button>
    </div>
    <div class="btn-group" id="zoom-controls">
      <button id="btn-zoom-out" type="button" title="Zoom out">&minus;</button>
      <button id="btn-zoom-reset" type="button" title="Reset view">100%</button>
      <button id="btn-zoom-in" type="button" title="Zoom in">+</button>
    </div>
    <div class="legend">
      <span class="legend-item"><span class="swatch impact"></span>Impact</span>
      <span class="legend-item"><span class="swatch up"></span>Builds on</span>
      <span class="legend-item"><span class="swatch down"></span>Built on by</span>
      <span class="legend-item"><span class="swatch rep"></span>Replaces</span>
      <span class="legend-item"><span class="swatch draft"></span>Draft</span>
      <span class="legend-item"><span class="swatch retired"></span>Retired/Rejected</span>
    </div>
  </header>
  <div id="main">
    <div id="viewport">
      <div id="map-canvas"></div>
    </div>
    <div id="chain-view"></div>
    <aside id="detail-panel" class="empty"></aside>
  </div>
</div>
<div id="hover-card"></div>
<script id="shall-data" type="application/json">__SHALL_GRAPH_DATA__</script>
<script>
(function() {
  "use strict";

  const data = JSON.parse(document.getElementById("shall-data").textContent);
  const reqs = data.requirements || [];
  const outside = data.outside || {};

  const reqById = new Map();
  for (const r of reqs) reqById.set(r.id, r);

  // Build adjacency for "builds on" (refines, depends-on) and "replaces" separately (pmqkrvpwxwgnmnwh)
  const upAdj = new Map();     // id -> Set of targets it builds on (in shown set)
  const downAdj = new Map();   // id -> Set of sources that build on it (in shown set)
  const repAdj = new Map();    // id -> Set of shown ids linked via replaces (either direction)
  for (const r of reqs) {
    upAdj.set(r.id, new Set());
    downAdj.set(r.id, new Set());
    repAdj.set(r.id, new Set());
  }
  for (const r of reqs) {
    for (const l of (r.links || [])) {
      if (!reqById.has(l.target)) continue;
      if (l.type === "refines" || l.type === "depends-on") {
        upAdj.get(r.id).add(l.target);
        downAdj.get(l.target).add(r.id);
      } else if (l.type === "replaces") {
        repAdj.get(r.id).add(l.target);
        repAdj.get(l.target).add(r.id);
      }
    }
  }

  function bfsClosure(startId, adj) {
    const visited = new Set();
    const queue = [];
    for (const n of (adj.get(startId) || [])) {
      if (n !== startId && !visited.has(n)) {
        visited.add(n);
        queue.push(n);
      }
    }
    let idx = 0;
    while (idx < queue.length) {
      const cur = queue[idx++];
      for (const nxt of (adj.get(cur) || [])) {
        if (nxt !== startId && !visited.has(nxt)) {
          visited.add(nxt);
          queue.push(nxt);
        }
      }
    }
    return visited;
  }

  // Precompute descendant count (how many shown requirements refine/depend on each req directly or indirectly)
  const descCount = new Map();
  let maxDesc = 0;
  for (const r of reqs) {
    const c = bfsClosure(r.id, downAdj).size;
    descCount.set(r.id, c);
    if (c > maxDesc) maxDesc = c;
  }

  // Cached closures on demand for fast hover/selection
  const upClosureCache = new Map();
  const downClosureCache = new Map();
  function getUpClosure(id) {
    if (!upClosureCache.has(id)) upClosureCache.set(id, bfsClosure(id, upAdj));
    return upClosureCache.get(id);
  }
  function getDownClosure(id) {
    if (!downClosureCache.has(id)) downClosureCache.set(id, bfsClosure(id, downAdj));
    return downClosureCache.get(id);
  }

  // DOM refs
  const countPill = document.getElementById("count-pill");
  const snapPill = document.getElementById("snap-pill");
  const searchInput = document.getElementById("search-input");
  const searchCount = document.getElementById("search-count");
  const searchClear = document.getElementById("search-clear");
  const btnMap = document.getElementById("btn-map");
  const btnChain = document.getElementById("btn-chain");
  const btnZoomOut = document.getElementById("btn-zoom-out");
  const btnZoomReset = document.getElementById("btn-zoom-reset");
  const btnZoomIn = document.getElementById("btn-zoom-in");
  const zoomControls = document.getElementById("zoom-controls");
  const viewport = document.getElementById("viewport");
  const mapCanvas = document.getElementById("map-canvas");
  const chainView = document.getElementById("chain-view");
  const detailPanel = document.getElementById("detail-panel");
  const hoverCard = document.getElementById("hover-card");

  countPill.textContent = reqs.length + (reqs.length === 1 ? " requirement" : " requirements");
  if (data.snapshot) {
    snapPill.textContent = "snapshot: " + data.snapshot;
    snapPill.style.display = "";
  }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function impactStyle(req) {
    if (req.status === "rejected" || req.status === "retired") return null;
    const c = descCount.get(req.id) || 0;
    const t = maxDesc > 0 ? Math.log1p(c) / Math.log1p(maxDesc) : 0;
    // Light blue-tint for 0 -> deeper rich indigo-blue for high impact
    const lightness = Math.round(97 - t * 44);
    const borderL = Math.round(78 - t * 42);
    const textColor = lightness < 64 ? "#ffffff" : "#1b2230";
    return {
      bg: "hsl(220, 78%, " + lightness + "%)",
      border: req.status === "draft" ? "" : "hsl(220, 68%, " + borderL + "%)",
      color: textColor
    };
  }

  // Group requirements by group path
  const groups = new Map();
  for (const r of reqs) {
    const gKey = (r.group && r.group.length > 0) ? r.group.join(":") : "(ungrouped)";
    if (!groups.has(gKey)) groups.set(gKey, []);
    groups.get(gKey).push(r);
  }

  const tileById = new Map();
  let selectedId = null;
  let hoveredId = null;
  let mode = "map"; // "map" | "chain"
  let searchQuery = "";
  let searchMatches = new Set();

  // Pan & zoom state
  let scale = 1;
  let panX = 0;
  let panY = 0;
  let isDragging = false;
  let dragStartX = 0;
  let dragStartY = 0;
  let panStartX = 0;
  let panStartY = 0;

  function applyTransform() {
    mapCanvas.style.transform = "translate(" + panX + "px, " + panY + "px) scale(" + scale + ")";
    btnZoomReset.textContent = Math.round(scale * 100) + "%";
    if (scale >= 1.15 || reqs.length <= 20) {
      mapCanvas.classList.add("zoomed");
    } else {
      mapCanvas.classList.remove("zoomed");
    }
  }

  function fitToViewport() {
    if (reqs.length === 0) {
      scale = 1;
      panX = 0;
      panY = 0;
      applyTransform();
      return;
    }
    const vw = viewport.clientWidth || window.innerWidth;
    const vh = viewport.clientHeight || (window.innerHeight - 60);
    const cw = mapCanvas.scrollWidth || 1400;
    const ch = mapCanvas.scrollHeight || 800;
    const s = Math.min(1, (vw - 16) / cw, (vh - 16) / ch);
    scale = Math.max(0.15, s);
    panX = Math.max(0, Math.floor((vw - cw * scale) / 2));
    panY = 8;
    applyTransform();
  }

  // Build map DOM in a single DocumentFragment for < 1s render at 1000 requirements
  function renderMap() {
    mapCanvas.textContent = "";
    if (reqs.length === 0) {
      mapCanvas.style.width = "100%";
      mapCanvas.appendChild(el("div", "empty-state", "No requirements match the current selection."));
      return;
    }
    // Choose a canvas width so wrapped group boxes fill the viewport aspect ratio cleanly
    const vw = viewport.clientWidth || window.innerWidth || 1400;
    const vh = viewport.clientHeight || (window.innerHeight - 60) || 800;
    const aspect = Math.max(1.3, vw / Math.max(300, vh));
    const targetW = Math.max(1150, Math.round(Math.sqrt(reqs.length * 175 * 62 * aspect * 1.35)));
    mapCanvas.style.width = targetW + "px";
    const frag = document.createDocumentFragment();
    for (const [gName, items] of groups.entries()) {
      const box = el("section", "group-box");
      const head = el("div", "group-header");
      head.appendChild(el("span", "", gName));
      head.appendChild(el("span", "group-count", String(items.length)));
      box.appendChild(head);

      const tiles = el("div", "group-tiles");
      for (const r of items) {
        const tile = el("div", "req-tile status-" + r.status);
        tile.dataset.id = r.id;
        const st = impactStyle(r);
        if (st) {
          tile.style.backgroundColor = st.bg;
          if (st.border) tile.style.borderColor = st.border;
          tile.style.color = st.color;
        }
        tile.appendChild(el("div", "tile-text", r.text));

        // Extra metadata shown when enlarged (nnkhgtgjnngyvkmh)
        const meta = el("div", "tile-meta");
        meta.appendChild(el("span", "mono", r.id.slice(0, 8)));
        meta.appendChild(el("span", "", r.status));
        if (r.labels && r.labels.length > 0) {
          meta.appendChild(el("span", "", "[" + r.labels.join(",") + "]"));
        }
        const upN = (r.links || []).filter(l => l.type === "refines" || l.type === "depends-on").length;
        const downN = (r.backlinks || []).filter(b => b.type === "refines" || b.type === "depends-on").length;
        const repN = (r.links || []).filter(l => l.type === "replaces").length +
                     (r.backlinks || []).filter(b => b.type === "replaces").length;
        let linkInfo = "\u2191" + upN + " \u2193" + downN;
        if (repN > 0) linkInfo += " \u21c4" + repN;
        meta.appendChild(el("span", "", linkInfo));
        tile.appendChild(meta);

        tiles.appendChild(tile);
        tileById.set(r.id, tile);
      }
      box.appendChild(tiles);
      frag.appendChild(box);
    }
    mapCanvas.appendChild(frag);
    fitToViewport();
  }

  function updateHighlights() {
    const focusId = hoveredId || selectedId;
    const hasSearch = searchQuery.length > 0;

    let upSet = null;
    let downSet = null;
    let repSet = null;
    if (focusId && reqById.has(focusId)) {
      upSet = getUpClosure(focusId);
      downSet = getDownClosure(focusId);
      repSet = repAdj.get(focusId) || new Set();
    }

    for (const [id, tile] of tileById.entries()) {
      tile.classList.remove("dimmed", "hl-self", "hl-up", "hl-down", "hl-rep", "hl-search", "selected");
      if (id === selectedId) tile.classList.add("selected");

      if (focusId) {
        if (id === focusId) {
          tile.classList.add("hl-self");
        } else if (upSet.has(id)) {
          tile.classList.add("hl-up");
        } else if (downSet.has(id)) {
          tile.classList.add("hl-down");
        } else if (repSet.has(id)) {
          tile.classList.add("hl-rep");
        } else {
          tile.classList.add("dimmed");
        }
      } else if (hasSearch) {
        if (searchMatches.has(id)) {
          tile.classList.add("hl-search");
        } else {
          tile.classList.add("dimmed");
        }
      }
    }
  }

  function showHoverCard(id, clientX, clientY) {
    const r = reqById.get(id);
    if (!r) return;
    hoverCard.textContent = "";
    const meta = el("div", "hc-meta");
    meta.appendChild(el("span", "mono", r.id));
    meta.appendChild(el("span", "", r.status));
    if (r.group && r.group.length > 0) meta.appendChild(el("span", "", r.group.join(":")));
    if (r.labels && r.labels.length > 0) meta.appendChild(el("span", "", r.labels.join(", ")));
    hoverCard.appendChild(meta);
    hoverCard.appendChild(el("div", "hc-text", r.text));
    hoverCard.style.display = "block";

    const pad = 14;
    const rect = hoverCard.getBoundingClientRect();
    let x = clientX + pad;
    let y = clientY + pad;
    if (x + rect.width > window.innerWidth - 8) x = Math.max(8, clientX - rect.width - pad);
    if (y + rect.height > window.innerHeight - 8) y = Math.max(8, clientY - rect.height - pad);
    hoverCard.style.left = x + "px";
    hoverCard.style.top = y + "px";
  }

  function hideHoverCard() {
    hoverCard.style.display = "none";
  }

  function renderDetails() {
    detailPanel.textContent = "";
    if (!selectedId || !reqById.has(selectedId)) {
      detailPanel.className = "empty";
      detailPanel.appendChild(el("div", "", "Click a requirement in the map to inspect all its fields and links."));
      btnChain.disabled = true;
      return;
    }
    detailPanel.className = "";
    btnChain.disabled = false;
    const r = reqById.get(selectedId);

    // Header
    const head = el("div", "detail-head");
    const idCol = el("div");
    idCol.appendChild(el("div", "detail-id mono", r.id));
    const badges = el("div");
    badges.style.display = "flex";
    badges.style.flexWrap = "wrap";
    badges.style.gap = "5px";
    badges.style.marginTop = "4px";
    badges.appendChild(el("span", "badge status-" + r.status, r.status));
    if (r.group && r.group.length > 0) badges.appendChild(el("span", "badge", r.group.join(":")));
    for (const lbl of (r.labels || [])) badges.appendChild(el("span", "badge", lbl));
    idCol.appendChild(badges);
    head.appendChild(idCol);

    const actions = el("div", "btn-group");
    const chainBtn = el("button", mode === "chain" ? "active" : "", mode === "chain" ? "Back to map" : "Show chain");
    chainBtn.addEventListener("click", () => setMode(mode === "chain" ? "map" : "chain"));
    actions.appendChild(chainBtn);
    const closeBtn = el("button", "", "\u00d7");
    closeBtn.title = "Clear selection";
    closeBtn.addEventListener("click", () => {
      selectedId = null;
      if (mode === "chain") setMode("map");
      renderDetails();
      updateHighlights();
    });
    actions.appendChild(closeBtn);
    head.appendChild(actions);
    detailPanel.appendChild(head);

    // Text
    const textSec = el("div", "detail-section");
    textSec.appendChild(el("h3", "", "Text"));
    textSec.appendChild(el("div", "detail-text", r.text));
    detailPanel.appendChild(textSec);

    // Formal
    if (r.formal) {
      const fSec = el("div", "detail-section");
      fSec.appendChild(el("h3", "", "Formal (" + (r.formalLanguage || "") + ")"));
      fSec.appendChild(el("pre", "detail-pre", r.formal));
      detailPanel.appendChild(fSec);
    }

    // Rationale
    if (r.rationale) {
      const ratSec = el("div", "detail-section");
      ratSec.appendChild(el("h3", "", "Rationale"));
      ratSec.appendChild(el("div", "detail-text", r.rationale));
      detailPanel.appendChild(ratSec);
    }

    // Metadata & custom fields
    const metaSec = el("div", "detail-section");
    metaSec.appendChild(el("h3", "", "Fields"));
    const kv = el("div", "kv-table");
    const addKV = (k, v) => {
      kv.appendChild(el("span", "kv-k", k));
      kv.appendChild(el("span", "kv-v mono", v));
    };
    addKV("version", r.version);
    addKV("modified", r.modified);
    addKV("impact", String(descCount.get(r.id) || 0) + " shown req(s) build on this");
    for (const cf of (r.custom || [])) {
      addKV(cf.name, typeof cf.value === "string" ? cf.value : JSON.stringify(cf.value));
    }
    metaSec.appendChild(kv);
    detailPanel.appendChild(metaSec);

    // Attachments
    if (r.attachments && r.attachments.length > 0) {
      const attSec = el("div", "detail-section");
      attSec.appendChild(el("h3", "", "Attachments (" + r.attachments.length + ")"));
      const list = el("div", "link-list");
      for (const att of r.attachments) {
        const item = el("div", "link-item");
        const ah = el("div", "link-item-head");
        ah.appendChild(el("span", "mono", att.name));
        ah.appendChild(el("span", "badge", att.binding ? "binding" : "illustration"));
        ah.appendChild(el("span", "badge", att.type));
        item.appendChild(ah);
        item.appendChild(el("div", "link-item-text", att.description));
        list.appendChild(item);
      }
      attSec.appendChild(list);
      detailPanel.appendChild(attSec);
    }

    // Links: Builds on (refines, depends-on), Built on by (refines, depends-on), Replaces (separate)
    function makeLinkCard(otherId, linkType, dirClass) {
      const inMap = reqById.has(otherId);
      const target = inMap ? reqById.get(otherId) : outside[otherId];
      const item = el(inMap ? "button" : "div", "link-item" + (inMap ? " clickable" : ""));
      if (inMap) item.type = "button";
      const lh = el("div", "link-item-head");
      lh.appendChild(el("span", "badge " + dirClass, linkType));
      lh.appendChild(el("span", "mono", otherId));
      if (!inMap) {
        if (target && target.partner) {
          lh.appendChild(el("span", "badge", "partner: " + target.partner));
        } else {
          lh.appendChild(el("span", "badge", "not shown"));
        }
      }
      item.appendChild(lh);
      item.appendChild(el("div", "link-item-text", target ? target.text : "(unknown requirement)"));
      if (inMap) {
        item.addEventListener("click", () => selectRequirement(otherId));
      }
      return item;
    }

    const buildsOnLinks = (r.links || []).filter(l => l.type === "refines" || l.type === "depends-on");
    const builtOnByLinks = (r.backlinks || []).filter(b => b.type === "refines" || b.type === "depends-on");
    const replacesLinks = [
      ...(r.links || []).filter(l => l.type === "replaces").map(l => ({ id: l.target, label: "replaces" })),
      ...(r.backlinks || []).filter(b => b.type === "replaces").map(b => ({ id: b.source, label: "replaced by" }))
    ];

    if (buildsOnLinks.length > 0) {
      const s = el("div", "detail-section");
      s.appendChild(el("h3", "", "Builds on (" + buildsOnLinks.length + ")"));
      const list = el("div", "link-list");
      for (const l of buildsOnLinks) list.appendChild(makeLinkCard(l.target, l.type, "dir-up"));
      s.appendChild(list);
      detailPanel.appendChild(s);
    }
    if (builtOnByLinks.length > 0) {
      const s = el("div", "detail-section");
      s.appendChild(el("h3", "", "Built on by (" + builtOnByLinks.length + ")"));
      const list = el("div", "link-list");
      for (const b of builtOnByLinks) list.appendChild(makeLinkCard(b.source, b.type, "dir-down"));
      s.appendChild(list);
      detailPanel.appendChild(s);
    }
    if (replacesLinks.length > 0) {
      const s = el("div", "detail-section");
      s.appendChild(el("h3", "", "Replaces (" + replacesLinks.length + ")"));
      const list = el("div", "link-list");
      for (const rl of replacesLinks) list.appendChild(makeLinkCard(rl.id, rl.label, "dir-rep"));
      s.appendChild(list);
      detailPanel.appendChild(s);
    }
  }

  // Chain view: everything selected builds on (directly or indirectly), selected, and what builds directly on it (symrynnmjhxpmzvs)
  function renderChain() {
    chainView.textContent = "";
    if (!selectedId || !reqById.has(selectedId)) return;
    const center = reqById.get(selectedId);

    // Compute upstream layers by BFS distance (refines / depends-on)
    const dist = new Map();
    const q = [];
    for (const t of (upAdj.get(selectedId) || [])) {
      if (t !== selectedId && !dist.has(t)) {
        dist.set(t, 1);
        q.push(t);
      }
    }
    let qi = 0;
    while (qi < q.length) {
      const cur = q[qi++];
      const d = dist.get(cur);
      for (const nxt of (upAdj.get(cur) || [])) {
        if (nxt !== selectedId && !dist.has(nxt)) {
          dist.set(nxt, d + 1);
          q.push(nxt);
        }
      }
    }
    const maxDist = Math.max(0, ...Array.from(dist.values()));

    function makeChainCard(id, cls, extraLabel) {
      const inMap = reqById.has(id);
      const r = inMap ? reqById.get(id) : outside[id];
      const card = el("div", "chain-card " + cls + (inMap ? "" : " outside"));
      const h = el("div", "chain-card-head");
      h.appendChild(el("span", "mono", id));
      if (r && r.status) h.appendChild(el("span", "badge status-" + r.status, r.status));
      if (r && r.group && r.group.length > 0) h.appendChild(el("span", "badge", r.group.join(":")));
      if (extraLabel) h.appendChild(el("span", "badge", extraLabel));
      if (!inMap && r && r.partner) h.appendChild(el("span", "badge", "partner: " + r.partner));
      card.appendChild(h);
      card.appendChild(el("div", "chain-card-text", r ? r.text : "(unknown requirement)"));
      if (inMap && id !== selectedId) {
        card.addEventListener("click", () => selectRequirement(id));
      }
      return card;
    }

    // 1. Upstream (furthest ancestors first down to direct targets)
    const upSec = el("section", "chain-section");
    upSec.appendChild(el("h2", "", "Builds on (direct & indirect)"));
    if (maxDist === 0) {
      // Check if there are outside upstream targets
      const outUp = (center.links || []).filter(l => (l.type === "refines" || l.type === "depends-on") && !reqById.has(l.target));
      if (outUp.length === 0) {
        upSec.appendChild(el("div", "chain-layer-label", "None — this requirement does not build on any other."));
      } else {
        const cards = el("div", "chain-cards");
        for (const l of outUp) cards.appendChild(makeChainCard(l.target, "up", l.type + " (not shown)"));
        upSec.appendChild(cards);
      }
    } else {
      for (let d = maxDist; d >= 1; d--) {
        const layer = el("div", "chain-layer");
        layer.appendChild(el("div", "chain-layer-label", d === 1 ? "Direct (distance 1)" : "Indirect (distance " + d + ")"));
        const cards = el("div", "chain-cards");
        for (const [id, dd] of dist.entries()) {
          if (dd === d) cards.appendChild(makeChainCard(id, "up", null));
        }
        layer.appendChild(cards);
        upSec.appendChild(layer);
      }
    }
    chainView.appendChild(upSec);

    // 2. Selected requirement
    const midSec = el("section", "chain-section");
    midSec.appendChild(el("h2", "", "Selected requirement"));
    const midCards = el("div", "chain-cards");
    midCards.appendChild(makeChainCard(selectedId, "center", null));
    midSec.appendChild(midCards);
    chainView.appendChild(midSec);

    // 3. Direct downstream (what builds directly on it)
    const downSec = el("section", "chain-section");
    const directDown = (center.backlinks || []).filter(b => b.type === "refines" || b.type === "depends-on");
    downSec.appendChild(el("h2", "", "Builds directly on this (" + directDown.length + ")"));
    if (directDown.length === 0) {
      downSec.appendChild(el("div", "chain-layer-label", "None."));
    } else {
      const cards = el("div", "chain-cards");
      for (const b of directDown) {
        cards.appendChild(makeChainCard(b.source, "down", b.type));
      }
      downSec.appendChild(cards);
    }
    chainView.appendChild(downSec);

    // 4. Replaces (shown separately per pmqkrvpwxwgnmnwh)
    const repItems = [
      ...(center.links || []).filter(l => l.type === "replaces").map(l => ({ id: l.target, label: "replaces" })),
      ...(center.backlinks || []).filter(b => b.type === "replaces").map(b => ({ id: b.source, label: "replaced by" }))
    ];
    if (repItems.length > 0) {
      const repSec = el("section", "chain-section");
      repSec.appendChild(el("h2", "", "Replaces (" + repItems.length + ")"));
      const cards = el("div", "chain-cards");
      for (const ri of repItems) cards.appendChild(makeChainCard(ri.id, "rep", ri.label));
      repSec.appendChild(cards);
      chainView.appendChild(repSec);
    }
  }

  function setMode(nextMode) {
    if (nextMode === "chain" && !selectedId) return;
    mode = nextMode;
    btnMap.classList.toggle("active", mode === "map");
    btnChain.classList.toggle("active", mode === "chain");
    viewport.style.display = mode === "map" ? "" : "none";
    zoomControls.style.display = mode === "map" ? "" : "none";
    chainView.classList.toggle("visible", mode === "chain");
    if (mode === "chain") {
      hideHoverCard();
      renderChain();
    }
    renderDetails();
  }

  function selectRequirement(id) {
    selectedId = id;
    renderDetails();
    if (mode === "chain") renderChain();
    updateHighlights();
  }

  // Event delegation on mapCanvas (fast even with 1000 tiles)
  mapCanvas.addEventListener("mouseover", (e) => {
    const tile = e.target.closest(".req-tile");
    if (!tile) return;
    const id = tile.dataset.id;
    if (hoveredId !== id) {
      hoveredId = id;
      updateHighlights();
    }
    showHoverCard(id, e.clientX, e.clientY);
  });
  mapCanvas.addEventListener("mousemove", (e) => {
    if (hoveredId && !isDragging) showHoverCard(hoveredId, e.clientX, e.clientY);
  });
  mapCanvas.addEventListener("mouseout", (e) => {
    const tile = e.target.closest(".req-tile");
    if (!tile) return;
    const rel = e.relatedTarget ? e.relatedTarget.closest(".req-tile") : null;
    if (rel !== tile) {
      hoveredId = null;
      hideHoverCard();
      updateHighlights();
    }
  });
  mapCanvas.addEventListener("click", (e) => {
    const tile = e.target.closest(".req-tile");
    if (!tile) return;
    selectRequirement(tile.dataset.id);
  });

  // Pan and zoom
  viewport.addEventListener("mousedown", (e) => {
    if (e.button !== 0 || e.target.closest(".req-tile")) return;
    isDragging = true;
    viewport.classList.add("dragging");
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    panStartX = panX;
    panStartY = panY;
  });
  window.addEventListener("mousemove", (e) => {
    if (!isDragging) return;
    panX = panStartX + (e.clientX - dragStartX);
    panY = panStartY + (e.clientY - dragStartY);
    applyTransform();
  });
  window.addEventListener("mouseup", () => {
    if (!isDragging) return;
    isDragging = false;
    viewport.classList.remove("dragging");
  });
  viewport.addEventListener("wheel", (e) => {
    e.preventDefault();
    const rect = viewport.getBoundingClientRect();
    const mx = e.clientX - rect.left;
    const my = e.clientY - rect.top;
    const factor = e.deltaY < 0 ? 1.15 : 1 / 1.15;
    const nextScale = Math.min(4, Math.max(0.25, scale * factor));
    panX = mx - (mx - panX) * (nextScale / scale);
    panY = my - (my - panY) * (nextScale / scale);
    scale = nextScale;
    applyTransform();
  }, { passive: false });

  btnZoomIn.addEventListener("click", () => {
    scale = Math.min(4, scale * 1.4);
    applyTransform();
  });
  btnZoomOut.addEventListener("click", () => {
    scale = Math.max(0.15, scale / 1.4);
    applyTransform();
  });
  btnZoomReset.addEventListener("click", () => {
    fitToViewport();
  });
  btnMap.addEventListener("click", () => setMode("map"));
  btnChain.addEventListener("click", () => setMode("chain"));

  // Search by text, ID, and label (jnvgvthjrksnhspn)
  function runSearch() {
    searchQuery = searchInput.value.trim().toLowerCase();
    searchMatches = new Set();
    if (searchQuery.length > 0) {
      for (const r of reqs) {
        const inText = r.text.toLowerCase().includes(searchQuery);
        const inID = r.id.toLowerCase().includes(searchQuery);
        const inLabel = (r.labels || []).some(l => l.toLowerCase().includes(searchQuery));
        if (inText || inID || inLabel) searchMatches.add(r.id);
      }
      searchCount.textContent = searchMatches.size + " match" + (searchMatches.size === 1 ? "" : "es");
      searchClear.style.display = "";
    } else {
      searchCount.textContent = "";
      searchClear.style.display = "none";
    }
    updateHighlights();
  }
  searchInput.addEventListener("input", runSearch);
  searchClear.addEventListener("click", () => {
    searchInput.value = "";
    runSearch();
    searchInput.focus();
  });

  renderMap();
  renderDetails();
})();
</script>
</body>
</html>
`
