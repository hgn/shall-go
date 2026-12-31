package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Finding represents an integrity error or notice.
// Ref: hvpnvhnyzsyvnkwn, sgpwzvkvqxqqqggj, ksgvygwyvmjgrgqp, xhxnnmhwhmhmpthj
type Finding struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	IDs     []string `json:"ids"`
	Terms   []string `json:"terms,omitempty"`
}

// MarshalJSON ensures Finding.IDs and Finding.Terms are always sorted in JSON (ksgvygwyvmjgrgqp:e5c08b2f13ed1596041c1a38205bfb6bd98b060208b173bfcb52e69250627b3a, xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5).
func (f Finding) MarshalJSON() ([]byte, error) {
	ids := make([]string, len(f.IDs))
	for i, id := range f.IDs {
		ids[i] = core.FormatReqID(id)
	}
	sort.Strings(ids)
	var terms []string
	if len(f.Terms) > 0 {
		terms = make([]string, len(f.Terms))
		copy(terms, f.Terms)
		sort.Strings(terms)
	}
	type alias struct {
		Code    string   `json:"code"`
		Message string   `json:"message"`
		IDs     []string `json:"ids"`
		Terms   []string `json:"terms,omitempty"`
	}
	return json.Marshal(alias{
		Code:    f.Code,
		Message: f.Message,
		IDs:     ids,
		Terms:   terms,
	})
}

// LoadedTerm holds a loaded glossary term.
type LoadedTerm struct {
	Hash    string
	Term    *core.Term
	Partner string // empty for own terms, partner name for partner terms
}

// LoadedReq holds a loaded requirement along with its log, versions, and metadata.
type LoadedReq struct {
	ID          string
	Req         *core.Requirement
	Version     string
	Log         []core.LogEntry
	HeadID      string
	Modified    time.Time
	Versions    map[string]core.Content // all versions (current + versions/*.toml)
	Partner     string                  // empty for local requirements, partner name if from partner
	Store       FileStore               // store where this requirement lives (for reading attachments)
	ParseErrors []Finding
}

// FormatModified formats Modified with format, or returns "" if the log does not yield the date.
func (lr *LoadedReq) FormatModified(format func(time.Time) string) string {
	if lr.Modified.IsZero() {
		return ""
	}
	return format(lr.Modified)
}

// LoadedSnapshot holds a loaded snapshot directory.
type LoadedSnapshot struct {
	DirName string
	Meta    *core.SnapshotMeta
	Refs    []core.SnapshotRef
	Config  *core.Config
}

// Repository represents a loaded Shall repository state (from working tree or a Git commit).
type Repository struct {
	Root           string // empty if loaded from bare repo
	GitCommonDir   string
	Store          FileStore
	Config         *core.Config
	Index          []core.IndexEntry
	Reqs           map[string]*LoadedReq
	Terms          map[string]*LoadedTerm // keyed by filename hash (64 hex)
	Snapshots      []*LoadedSnapshot
	Partners       []*PartnerRepo
	PartnerReqs    map[string]*LoadedReq   // first-wins lookup of partner requirements by ID
	AllPartnerReqs map[string][]*LoadedReq // all occurrences across partners (for diverging check)
	PartnerTerms   []*LoadedTerm           // partner terms in partner search order (mttpmgjzrrgryqyn:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353)
}

// PartnerRepo represents a loaded partner repository at a recorded commit.
type PartnerRepo struct {
	Name    string
	URL     string
	Commit  string
	Repo    *Repository
	Missing bool
	// Resolved is the address that a relative URL leads to.
	Resolved string
}

// Open opens the Shall repository containing workDir.
func Open(workDir string) (*Repository, error) {
	top, common, err := gitx.FindRepoRoot(workDir)
	if err != nil {
		return nil, fmt.Errorf("not inside a Shall repository: %w", err)
	}
	if _, err := os.Stat(filepath.Join(top, "shall.toml")); err != nil {
		return nil, errors.New("not a Shall repository (shall.toml not found)")
	}
	return LoadFromStore(&FSStore{Root: top}, top, common, false)
}

// OpenAtCommit loads a Shall repository from a specific Git commit.
func OpenAtCommit(gitDir, commit, gitCommonDir string) (*Repository, error) {
	store, err := NewGitTreeStore(gitDir, commit)
	if err != nil {
		return nil, err
	}
	return LoadFromStore(store, gitDir, gitCommonDir, false)
}

// PartnerCacheDir returns the bare git repo path inside <gitCommonDir>/shall/partners/<hash>
// for a resolved partner URL.
func PartnerCacheDir(gitCommonDir, resolvedURL string) string {
	return filepath.Join(gitCommonDir, "shall", "partners", core.SHA256Bytes([]byte(resolvedURL)))
}

// ResolvePartnerURL resolves a relative partner URL against baseDir (or baseURL).
// Ref: zvtmhqqmrqmrkxgh
func ResolvePartnerURL(baseDir, rawURL string) string {
	if strings.Contains(rawURL, "://") || strings.HasPrefix(rawURL, "git@") || filepath.IsAbs(rawURL) {
		return rawURL
	}
	if baseDir == "" {
		return rawURL
	}
	return filepath.Clean(filepath.Join(baseDir, rawURL))
}

// LoadFromStore loads a Repository from any FileStore. It tolerates invalid files
// so that `shall check`, `shall show`, `shall list`, `shall prime`, and `shall recover`
// can inspect broken repositories.
// Only an unknown spec-version returns an error immediately (grsngpmnmktsqstg:b7c85abb3dfb676f588f8a444fc70f1c966599851dddc5b157ccaa9af0bcd011).
func LoadFromStore(store FileStore, root, gitCommonDir string, skipPartners bool) (*Repository, error) {
	r := &Repository{
		Root:           root,
		GitCommonDir:   gitCommonDir,
		Store:          store,
		Reqs:           make(map[string]*LoadedReq),
		Terms:          make(map[string]*LoadedTerm),
		PartnerReqs:    make(map[string]*LoadedReq),
		AllPartnerReqs: make(map[string][]*LoadedReq),
	}

	// Read shall.toml
	if cfgBytes, err := store.ReadFile("shall.toml"); err == nil {
		cfg, parseErr := core.ParseConfig(cfgBytes)
		if parseErr != nil {
			var unk *core.UnknownSpecVersionError
			if errors.As(parseErr, &unk) {
				return nil, unk
			}
			// Keep nil Config; Check will report format error
		} else {
			r.Config = cfg
		}
	}

	// Read shall.index
	if idxBytes, err := store.ReadFile("shall.index"); err == nil {
		if idx, err := core.ParseIndex(idxBytes); err == nil {
			r.Index = idx
		}
	}

	// Read requirements/ and terms/
	r.loadReqsFromStore(store)
	r.loadTermsFromStore(store)

	// Read snapshots/
	r.Snapshots = loadSnapshotsFromStore(store)

	// Load partners (if config parsed and not skipped)
	if !skipPartners && r.Config != nil && len(r.Config.Remotes) > 0 && gitCommonDir != "" {
		visited := map[string]bool{}
		r.loadPartners(r.Config.Remotes, root, gitCommonDir, visited)
	}

	return r, nil
}

func (r *Repository) loadReqsFromStore(store FileStore) {
	entries, err := store.ListDir("requirements")
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir || !core.IsValidReqID(e.Name) {
			continue
		}
		r.Reqs[e.Name] = loadSingleRequirement(store, e.Name)
	}
}

func (r *Repository) loadTermsFromStore(store FileStore) {
	entries, err := store.ListDir("terms")
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Name, ".toml") {
			continue
		}
		h := strings.TrimSuffix(e.Name, ".toml")
		if !core.IsValidHash(h) {
			continue
		}
		lt := &LoadedTerm{Hash: h}
		if b, rerr := store.ReadFile("terms/" + e.Name); rerr == nil {
			if parsed, perr := core.ParseTerm(b); perr == nil {
				lt.Term = parsed
			}
		}
		r.Terms[h] = lt
	}
}

func (r *Repository) loadPartners(remotes []core.RemoteDecl, baseDir, gitCommonDir string, visited map[string]bool) {
	// Breadth-first order so direct partners come before their partners (hwkknkknspkthsht:94e5916defdc2a6f5ad539d29490134047c1430e07dff531df41583a0afb8bab)
	type queueItem struct {
		decl    core.RemoteDecl
		baseDir string
		topName string // direct partner name for JSON "partner" field
	}
	var queue []queueItem
	for _, rem := range remotes {
		queue = append(queue, queueItem{decl: rem, baseDir: baseDir, topName: rem.Name})
	}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		resolvedURL := ResolvePartnerURL(item.baseDir, item.decl.URL)
		visitKey := resolvedURL + "@" + item.decl.Commit
		if visited[visitKey] {
			continue
		}
		visited[visitKey] = true

		cacheDir := PartnerCacheDir(gitCommonDir, resolvedURL)
		pr := &PartnerRepo{
			Name:     item.decl.Name,
			URL:      item.decl.URL,
			Commit:   item.decl.Commit,
			Resolved: resolvedURL,
		}
		if !HasFileInCommit(cacheDir, item.decl.Commit, "shall.toml") {
			pr.Missing = true
			r.Partners = append(r.Partners, pr)
			continue
		}
		pStore, serr := NewGitTreeStore(cacheDir, item.decl.Commit)
		if serr != nil {
			pr.Missing = true
			r.Partners = append(r.Partners, pr)
			continue
		}
		pRepo, err := LoadFromStore(pStore, "", gitCommonDir, true)
		if err != nil {
			pr.Missing = true
			r.Partners = append(r.Partners, pr)
			continue
		}
		pr.Repo = pRepo
		r.Partners = append(r.Partners, pr)

		for id, lr := range pRepo.Reqs {
			lr.Partner = item.decl.Name
			if _, exists := r.PartnerReqs[id]; !exists {
				r.PartnerReqs[id] = lr
			}
			r.AllPartnerReqs[id] = append(r.AllPartnerReqs[id], lr)
		}

		// Collect partner terms sorted by lowercase form within this partner (mttpmgjzrrgryqyn:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353, nhrzstmngzwqnvyq:9281a40748c0f38c41603817a3bb682eea5ab08d09f8f746654233b93749ef59)
		var pTerms []*LoadedTerm
		for _, lt := range pRepo.Terms {
			if lt.Term == nil {
				continue
			}
			pTerms = append(pTerms, &LoadedTerm{
				Hash:    lt.Hash,
				Term:    lt.Term,
				Partner: item.decl.Name,
			})
		}
		sort.Slice(pTerms, func(i, j int) bool {
			return core.TermLower(pTerms[i].Term.Term) < core.TermLower(pTerms[j].Term.Term)
		})
		r.PartnerTerms = append(r.PartnerTerms, pTerms...)

		// Enqueue transitive partners
		if pRepo.Config != nil {
			pBase := resolvedURL
			if strings.Contains(pBase, "://") || strings.HasPrefix(pBase, "git@") {
				pBase = ""
			}
			for _, sub := range pRepo.Config.Remotes {
				queue = append(queue, queueItem{decl: sub, baseDir: pBase, topName: sub.Name})
			}
		}
	}
}

func loadSingleRequirement(store FileStore, id string) *LoadedReq {
	lr := &LoadedReq{
		ID:       id,
		Versions: make(map[string]core.Content),
		Store:    store,
	}
	loadReqFileInto(store, id, lr)
	loadLogFileInto(store, id, lr)
	loadVersionFilesInto(store, id, lr)
	return lr
}

func loadReqFileInto(store FileStore, id string, lr *LoadedReq) {
	b, err := store.ReadFile("requirements/" + id + "/requirement.toml")
	if err != nil {
		return
	}
	req, perr := core.ParseRequirement(b)
	if perr != nil {
		// Fall back to lenient parse so show/list can still output the requirement and report errors (gyyyhjxkrzwnjsjp:e77db0d2e59717c2deb442ad72bf77aad2f60c6d49184fa8158ef51465ca0497)
		if lenientReq, lerr := core.ParseRequirementLenient(b, id); lerr == nil {
			req = lenientReq
		}
	}
	if req == nil {
		return
	}
	lr.Req = req
	if v, err := req.Content.Version(); err == nil {
		lr.Version = v
		lr.Versions[v] = req.Content
	}
}

func loadLogFileInto(store FileStore, id string, lr *LoadedReq) {
	b, err := store.ReadFile("requirements/" + id + "/log.toml")
	if err != nil {
		return
	}
	entries, err := core.ParseLog(b)
	if err != nil {
		if date, ok := core.LastEntryDate(b); ok {
			lr.Modified = date
		}
		return
	}
	lr.Log = entries
	if len(entries) > 0 {
		head := entries[len(entries)-1]
		lr.HeadID = head.ID
		lr.Modified = head.Date
	}
}

func loadVersionFilesInto(store FileStore, id string, lr *LoadedReq) {
	verDir := "requirements/" + id + "/versions"
	entries, err := store.ListDir(verDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Name, ".toml") {
			continue
		}
		h := strings.TrimSuffix(e.Name, ".toml")
		b, err := store.ReadFile(verDir + "/" + e.Name)
		if err != nil {
			continue
		}
		if c, err := core.ParseVersionFile(b); err == nil {
			lr.Versions[h] = c
		}
	}
}

func loadSingleSnapshot(store FileStore, dirName string) *LoadedSnapshot {
	base := "snapshots/" + dirName
	metaBytes, err := store.ReadFile(base + "/meta.toml")
	if err != nil {
		return nil
	}
	meta, err := core.ParseSnapshotMeta(metaBytes)
	if err != nil {
		return nil
	}
	refsBytes, err := store.ReadFile(base + "/refs.txt")
	if err != nil {
		return nil
	}
	refs, err := core.ParseSnapshotRefs(refsBytes)
	if err != nil {
		return nil
	}
	cfgBytes, err := store.ReadFile(base + "/shall.toml")
	if err != nil {
		return nil
	}
	cfg, err := core.ParseConfig(cfgBytes)
	if err != nil {
		return nil
	}
	return &LoadedSnapshot{
		DirName: dirName,
		Meta:    meta,
		Refs:    refs,
		Config:  cfg,
	}
}

// FindRequirement looks up a requirement by complete ID: local first, then partners.
// Ref: jghgpzmsvpnszprw, hwkknkknspkthsht
func (r *Repository) FindRequirement(id string) (*LoadedReq, bool) {
	if lr, ok := r.Reqs[id]; ok {
		return lr, true
	}
	if lr, ok := r.PartnerReqs[id]; ok {
		return lr, true
	}
	return nil, false
}

// ResolveID resolves a full or shortened (>= 4 chars) requirement ID, with or without "req-" prefix.
// If includePartners is true, partner requirements are also searched.
// Ref: yjzrnjwjhmyhvmkv, jyvvmrpmvjspyhhq, zqmrrzqrvpzrszgj:5a076446fcc6281143c74be1caa66697fe6090d4c8487a6b3ce835dd5dc89bef
func (r *Repository) ResolveID(prefix string, includePartners bool) (string, error) {
	raw := core.StripReqIDPrefix(prefix)
	if core.IsValidReqID(raw) {
		if _, ok := r.Reqs[raw]; ok {
			return raw, nil
		}
		if includePartners {
			if _, ok := r.PartnerReqs[raw]; ok {
				return raw, nil
			}
		}
		return "", fmt.Errorf("requirement %s not found", core.FormatReqID(raw))
	}
	if len(raw) < 4 {
		return "", fmt.Errorf("ID prefix %q must be at least 4 characters", prefix)
	}
	var matches []string
	seen := map[string]bool{}
	for id := range r.Reqs {
		if strings.HasPrefix(id, raw) {
			matches = append(matches, id)
			seen[id] = true
		}
	}
	if includePartners {
		for id := range r.PartnerReqs {
			if !seen[id] && strings.HasPrefix(id, raw) {
				matches = append(matches, id)
				seen[id] = true
			}
		}
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "", fmt.Errorf("requirement %q not found", prefix)
	}
	if len(matches) > 1 {
		formatted := make([]string, len(matches))
		for i, m := range matches {
			formatted[i] = core.FormatReqID(m)
		}
		return "", fmt.Errorf("ambiguous ID %q matches: %s", prefix, strings.Join(formatted, ", "))
	}
	return matches[0], nil
}

// ResolveVersion resolves a full or shortened (>= 4 chars) version hash within a requirement.
func ResolveVersion(lr *LoadedReq, prefix string) (string, error) {
	if core.IsValidHash(prefix) {
		if _, ok := lr.Versions[prefix]; ok {
			return prefix, nil
		}
		return "", fmt.Errorf("version %s not found for requirement %s", prefix, core.FormatReqID(lr.ID))
	}
	if len(prefix) < 4 {
		return "", fmt.Errorf("version prefix %q must be at least 4 characters", prefix)
	}
	var matches []string
	for v := range lr.Versions {
		if strings.HasPrefix(v, prefix) {
			matches = append(matches, v)
		}
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "", fmt.Errorf("version %q not found for requirement %s", prefix, core.FormatReqID(lr.ID))
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("ambiguous version %q matches: %s", prefix, strings.Join(matches, ", "))
	}
	return matches[0], nil
}

func loadSnapshotsFromStore(store FileStore) []*LoadedSnapshot {
	var snaps []*LoadedSnapshot
	if entries, err := store.ListDir("snapshots"); err == nil {
		for _, e := range entries {
			if !e.IsDir {
				continue
			}
			snap := loadSingleSnapshot(store, e.Name)
			if snap != nil {
				snaps = append(snaps, snap)
			}
		}
		// Sort newest first (qjsjjnwnnxxqnnpp:e4de8fe3ae7408f6fb9940299dc8153e581f1debe68e711e46935ba87395ce10), tie-break by ID
		sort.Slice(snaps, func(i, j int) bool {
			di := snaps[i].Meta.Date
			dj := snaps[j].Meta.Date
			if !di.Equal(dj) {
				return di.After(dj)
			}
			return snaps[i].Meta.ID < snaps[j].Meta.ID
		})
	}
	return snaps
}

// ResolveSnapshot resolves a snapshot by exact name (highest precedence), directory name, or ID/prefix (>=4).
// All commands look for snapshots in the commit that is checked out (xqxxgjxqthgprgxy).
func (r *Repository) ResolveSnapshot(ref string) (*LoadedSnapshot, error) {
	snaps := r.Snapshots
	if _, isFS := r.Store.(*FSStore); isFS && r.Root != "" && gitx.HasCommits(r.Root) {
		if head, err := gitx.HeadCommit(r.Root); err == nil {
			if gs, gerr := NewGitTreeStore(r.Root, head); gerr == nil {
				snaps = loadSnapshotsFromStore(gs)
			}
		}
	}

	// 1. Complete name takes precedence
	var byName []*LoadedSnapshot
	for _, s := range snaps {
		if s.Meta.Name == ref {
			byName = append(byName, s)
		}
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	if len(byName) > 1 {
		var dirs []string
		for _, s := range byName {
			dirs = append(dirs, s.DirName)
		}
		return nil, fmt.Errorf("ambiguous snapshot name %q matches: %s", ref, strings.Join(dirs, ", "))
	}

	// 2. Directory name
	for _, s := range snaps {
		if s.DirName == ref {
			return s, nil
		}
	}

	// 3. Full or shortened ID (>= 4 chars)
	if len(ref) >= 4 {
		var byID []*LoadedSnapshot
		for _, s := range snaps {
			if strings.HasPrefix(s.Meta.ID, ref) {
				byID = append(byID, s)
			}
		}
		if len(byID) == 1 {
			return byID[0], nil
		}
		if len(byID) > 1 {
			var ids []string
			for _, s := range byID {
				ids = append(ids, s.Meta.ID)
			}
			return nil, fmt.Errorf("ambiguous snapshot ID %q matches: %s", ref, strings.Join(ids, ", "))
		}
	}
	return nil, fmt.Errorf("snapshot %q not found", ref)
}

// Backlink represents an incoming link from source.
type Backlink struct {
	Type   string `json:"type"`
	Source string `json:"source"`
}

// ComputeBacklinks returns sorted backlinks pointing to targetID from local requirements.
func (r *Repository) ComputeBacklinks(targetID string) []Backlink {
	var out []Backlink
	for id, lr := range r.Reqs {
		if lr.Req == nil {
			continue
		}
		for _, l := range lr.Req.Links {
			if l.Target == targetID {
				out = append(out, Backlink{Type: l.Type, Source: id})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Source < out[j].Source
	})
	return out
}

// AttachmentSize returns the byte size of an attachment file, or -1 if missing.
func (lr *LoadedReq) AttachmentSize(hash string) (int64, bool) {
	if lr.Store == nil {
		return 0, false
	}
	sz, err := lr.Store.StatSize("requirements/" + lr.ID + "/attachments/" + hash)
	if err != nil {
		return 0, false
	}
	return sz, true
}
