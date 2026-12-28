package core

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"github.com/BurntSushi/toml"
)

// Status values of a requirement.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusRejected = "rejected"
	StatusRetired  = "retired"
)

func IsValidStatus(s string) bool {
	switch s {
	case StatusDraft, StatusActive, StatusRejected, StatusRetired:
		return true
	default:
		return false
	}
}

// Link types.
const (
	LinkRefines   = "refines"
	LinkDependsOn = "depends-on"
	LinkReplaces  = "replaces"
)

func IsValidLinkType(s string) bool {
	switch s {
	case LinkRefines, LinkDependsOn, LinkReplaces:
		return true
	default:
		return false
	}
}

// Attachment represents an entry in [[attachment]] or [[content.attachment]].
// Ref: zrtqhtntgtwtpkyn
type Attachment struct {
	Name        string `toml:"name" json:"name"`
	Type        string `toml:"type" json:"type"`
	Hash        string `toml:"hash" json:"hash"`
	Description string `toml:"description" json:"description"`
}

func (a Attachment) ToMap() map[string]any {
	return map[string]any{
		"name":        a.Name,
		"type":        a.Type,
		"hash":        a.Hash,
		"description": a.Description,
	}
}

// Link represents an entry in [[link]].
// Ref: nrxshgyxhygqpmth
type Link struct {
	Type   string `toml:"type" json:"type"`
	Target string `toml:"target" json:"target"`
}

func (l Link) String() string {
	return l.Type + " " + l.Target
}

// Content represents the [content] table of a requirement or a versions/<hash>.toml file.
// Ref: wwzqgsrpkjyxjwkj
type Content struct {
	Text           string
	Formal         string
	FormalLanguage string
	Attachments    []Attachment
	Custom         map[string]any
}

// Requirement represents requirement.toml.
// Ref: pywrrwwnmjxyvxhk
type Requirement struct {
	ID          string
	Status      string
	Group       []string
	Labels      []string
	Rationale   string
	Attachments []Attachment
	Links       []Link
	Custom      map[string]any
	Content     Content
}

// ToMap converts Content to a map[string]any containing only present keys,
// suitable for RFC 8785 canonical JSON and version hashing.
// Ref: sqttjzkkntphqvvq
func (c *Content) ToMap() map[string]any {
	m := map[string]any{
		"text": c.Text,
	}
	if c.Formal != "" {
		m["formal"] = c.Formal
		m["formal-language"] = c.FormalLanguage
	}
	if len(c.Attachments) > 0 {
		atts := make([]any, len(c.Attachments))
		for i, a := range c.Attachments {
			atts[i] = a.ToMap()
		}
		m["attachment"] = atts
	}
	for k, v := range c.Custom {
		m[k] = v
	}
	return m
}

// Version computes the SHA-256 version hash of Content.
func (c *Content) Version() (string, error) {
	return HashValue(c.ToMap())
}

// Clone deep-copies a Content.
func (c Content) Clone() Content {
	cp := Content{
		Text:           c.Text,
		Formal:         c.Formal,
		FormalLanguage: c.FormalLanguage,
	}
	if len(c.Attachments) > 0 {
		cp.Attachments = make([]Attachment, len(c.Attachments))
		copy(cp.Attachments, c.Attachments)
	}
	if len(c.Custom) > 0 {
		cp.Custom = make(map[string]any, len(c.Custom))
		for k, v := range c.Custom {
			cp.Custom[k] = v
		}
	}
	return cp
}

// Clone deep-copies a Requirement.
func (r *Requirement) Clone() *Requirement {
	cp := &Requirement{
		ID:        r.ID,
		Status:    r.Status,
		Rationale: r.Rationale,
		Content:   r.Content.Clone(),
	}
	if len(r.Group) > 0 {
		cp.Group = make([]string, len(r.Group))
		copy(cp.Group, r.Group)
	}
	if len(r.Labels) > 0 {
		cp.Labels = make([]string, len(r.Labels))
		copy(cp.Labels, r.Labels)
	}
	if len(r.Attachments) > 0 {
		cp.Attachments = make([]Attachment, len(r.Attachments))
		copy(cp.Attachments, r.Attachments)
	}
	if len(r.Links) > 0 {
		cp.Links = make([]Link, len(r.Links))
		copy(cp.Links, r.Links)
	}
	if len(r.Custom) > 0 {
		cp.Custom = make(map[string]any, len(r.Custom))
		for k, v := range r.Custom {
			cp.Custom[k] = v
		}
	}
	return cp
}

// ParseContentTable parses a content map (from [content] in requirement.toml or versions/<hash>.toml).
func ParseContentTable(raw map[string]any) (Content, error) {
	c := Content{
		Custom: map[string]any{},
	}
	for k := range raw {
		switch k {
		case "text", "formal", "formal-language", "attachment":
		default:
			if !IsValidCustomFieldName(k) {
				return c, fmt.Errorf("unknown key %q in content", k)
			}
		}
	}

	text, ok := raw["text"].(string)
	if !ok || text == "" {
		return c, errors.New("content.text must be a non-empty string")
	}
	if !IsNormalizedString(text) {
		return c, errors.New("content.text is not normalized")
	}
	c.Text = text

	fRaw, hasF := raw["formal"]
	flRaw, hasFL := raw["formal-language"]
	if hasF != hasFL {
		return c, errors.New("formal and formal-language must only occur together")
	}
	if hasF {
		f, ok1 := fRaw.(string)
		fl, ok2 := flRaw.(string)
		if !ok1 || f == "" || !IsNormalizedString(f) {
			return c, errors.New("content.formal must be a non-empty normalized string")
		}
		if !ok2 || fl == "" || !IsNormalizedString(fl) {
			return c, errors.New("content.formal-language must be a non-empty normalized string")
		}
		c.Formal = f
		c.FormalLanguage = fl
	}

	if aRaw, ok := raw["attachment"]; ok {
		atts, err := parseAttachments(aRaw, true)
		if err != nil {
			return c, fmt.Errorf("content.attachment: %w", err)
		}
		c.Attachments = atts
	}

	for k, v := range raw {
		if IsValidCustomFieldName(k) {
			if err := validateRawCustomValue(k, v); err != nil {
				return c, err
			}
			c.Custom[k] = v
		}
	}
	if len(c.Custom) == 0 {
		c.Custom = nil
	}
	return c, nil
}

// ParseVersionFile parses versions/<hash>.toml which contains [content] and nothing else.
// Ref: vwrmnpythxrmwtmn
func ParseVersionFile(data []byte) (Content, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return Content{}, fmt.Errorf("invalid TOML: %w", err)
	}
	if len(raw) != 1 {
		return Content{}, errors.New("version file must contain only the table content")
	}
	cRaw, ok := raw["content"].(map[string]any)
	if !ok {
		return Content{}, errors.New("version file must contain table content")
	}
	return ParseContentTable(cRaw)
}

// ParseRequirement parses requirement.toml strictly.
// Ref: pywrrwwnmjxyvxhk
func ParseRequirement(data []byte) (*Requirement, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in requirement.toml: %w", err)
	}
	for k := range raw {
		switch k {
		case "id", "status", "group", "labels", "rationale", "content", "attachment", "link":
		default:
			if !IsValidCustomFieldName(k) {
				return nil, fmt.Errorf("unknown key %q in requirement.toml", k)
			}
		}
	}

	req := &Requirement{}
	if err := parseReqCoreFields(raw, req); err != nil {
		return nil, err
	}
	cRaw, ok := raw["content"].(map[string]any)
	if !ok {
		return nil, errors.New("requirement.toml: missing or invalid content table")
	}
	content, err := ParseContentTable(cRaw)
	if err != nil {
		return nil, err
	}
	req.Content = content

	if aRaw, ok := raw["attachment"]; ok {
		atts, err := parseAttachments(aRaw, false)
		if err != nil {
			return nil, fmt.Errorf("requirement.toml attachment: %w", err)
		}
		req.Attachments = atts
	}
	if err := checkUniqueAttachmentNames(req.Content.Attachments, req.Attachments); err != nil {
		return nil, err
	}
	if lkRaw, ok := raw["link"]; ok {
		links, err := parseLinks(lkRaw)
		if err != nil {
			return nil, fmt.Errorf("requirement.toml link: %w", err)
		}
		req.Links = links
	}
	custom, err := parseCustomFieldsStrict(raw)
	if err != nil {
		return nil, err
	}
	req.Custom = custom
	return req, nil
}

func parseReqCoreFields(raw map[string]any, req *Requirement) error {
	id, ok := raw["id"].(string)
	if !ok || !IsNormalizedString(id) || !IsValidReqID(id) {
		return errors.New("requirement.toml: invalid or missing id")
	}
	req.ID = id

	status, ok := raw["status"].(string)
	if !ok || !IsNormalizedString(status) || !IsValidStatus(status) {
		return errors.New("requirement.toml: invalid or missing status")
	}
	req.Status = status

	gRaw, ok := raw["group"]
	if !ok {
		return errors.New("requirement.toml: missing group")
	}
	group, err := parseNameList(gRaw, "group", false)
	if err != nil {
		return fmt.Errorf("requirement.toml: %w", err)
	}
	req.Group = group

	lRaw, ok := raw["labels"]
	if !ok {
		return errors.New("requirement.toml: missing labels")
	}
	labels, err := parseNameList(lRaw, "labels", true)
	if err != nil {
		return fmt.Errorf("requirement.toml: %w", err)
	}
	req.Labels = labels

	rat, ok := raw["rationale"].(string)
	if !ok {
		return errors.New("requirement.toml: missing or non-string rationale")
	}
	if !IsNormalizedString(rat) {
		return errors.New("requirement.toml: rationale is not normalized")
	}
	req.Rationale = rat
	return nil
}

// checkUniqueAttachmentNames verifies attachment names are unique across binding and illustrations (hgnhjsjyhksrvxpw:236f23f859f9ec4c80b39754aaac2b5ecc683e38515707a9ba9d4b72b3757a59).
func checkUniqueAttachmentNames(binding, illustrations []Attachment) error {
	attNames := make(map[string]bool, len(binding)+len(illustrations))
	for _, a := range binding {
		attNames[a.Name] = true
	}
	for _, a := range illustrations {
		if attNames[a.Name] {
			return fmt.Errorf("duplicate attachment name %q across binding and illustrations", a.Name)
		}
		attNames[a.Name] = true
	}
	return nil
}

func parseCustomFieldsStrict(raw map[string]any) (map[string]any, error) {
	custom := map[string]any{}
	for k, v := range raw {
		if IsValidCustomFieldName(k) {
			if err := validateRawCustomValue(k, v); err != nil {
				return nil, err
			}
			custom[k] = v
		}
	}
	if len(custom) == 0 {
		return nil, nil
	}
	return custom, nil
}

// ParseRequirementLenient parses requirement.toml tolerating unknown keys, unsorted lists,
// and unnormalized strings so read commands (show, list) can still display a requirement
// while reporting integrity errors (gyyyhjxkrzwnjsjp:e77db0d2e59717c2deb442ad72bf77aad2f60c6d49184fa8158ef51465ca0497).
func ParseRequirementLenient(data []byte, fallbackID string) (*Requirement, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in requirement.toml: %w", err)
	}
	req := &Requirement{
		ID:     fallbackID,
		Status: StatusDraft,
	}
	if id, ok := raw["id"].(string); ok && id != "" {
		req.ID = id
	}
	if st, ok := raw["status"].(string); ok && IsValidStatus(st) {
		req.Status = st
	}
	req.Group = extractStringsLenient(raw["group"], false)
	req.Labels = extractStringsLenient(raw["labels"], true)
	if rat, ok := raw["rationale"].(string); ok {
		req.Rationale = rat
	}
	if cRaw, ok := raw["content"].(map[string]any); ok {
		req.Content = parseContentLenient(cRaw)
	}
	if aRaw, ok := raw["attachment"]; ok {
		if atts, err := parseAttachments(aRaw, false); err == nil {
			req.Attachments = atts
		}
	}
	if lkRaw, ok := raw["link"]; ok {
		if links, err := parseLinks(lkRaw); err == nil {
			req.Links = links
		}
	}
	req.Custom = extractCustomFieldsLenient(raw)
	return req, nil
}

func extractStringsLenient(raw any, dedup bool) []string {
	sl, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range sl {
		s, ok := item.(string)
		if !ok {
			continue
		}
		if dedup && seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func parseContentLenient(cRaw map[string]any) Content {
	c := Content{}
	if t, ok := cRaw["text"].(string); ok {
		c.Text = t
	}
	if f, ok := cRaw["formal"].(string); ok {
		c.Formal = f
	}
	if fl, ok := cRaw["formal-language"].(string); ok {
		c.FormalLanguage = fl
	}
	if aRaw, ok := cRaw["attachment"]; ok {
		if atts, err := parseAttachments(aRaw, false); err == nil {
			c.Attachments = atts
		}
	}
	c.Custom = extractCustomFieldsLenient(cRaw)
	return c
}

func extractCustomFieldsLenient(raw map[string]any) map[string]any {
	custom := map[string]any{}
	for k, v := range raw {
		if IsValidCustomFieldName(k) {
			custom[k] = v
		}
	}
	if len(custom) == 0 {
		return nil
	}
	return custom
}

func validateRawCustomValue(key string, v any) error {
	switch x := v.(type) {
	case string:
		if !IsNormalizedString(x) {
			return fmt.Errorf("custom field %q string is not normalized", key)
		}
		return nil
	case int64:
		if x < MinSafeInt || x > MaxSafeInt {
			return fmt.Errorf("custom field %q integer out of range", key)
		}
		return nil
	case bool:
		return nil
	default:
		return fmt.Errorf("custom field %q has invalid type %T", key, v)
	}
}

func parseAttachments(raw any, inContent bool) ([]Attachment, error) {
	var list []map[string]any
	switch x := raw.(type) {
	case []map[string]any:
		list = x
	case []any:
		for _, item := range x {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("each attachment must be a table")
			}
			list = append(list, m)
		}
	default:
		return nil, errors.New("attachment must be a list of tables")
	}
	if inContent && len(list) == 0 {
		return nil, errors.New("content.attachment must not be empty")
	}
	atts := make([]Attachment, 0, len(list))
	prevName := ""
	for _, m := range list {
		for k := range m {
			switch k {
			case "name", "type", "hash", "description":
			default:
				return nil, fmt.Errorf("unknown key %q in attachment", k)
			}
		}
		name, ok := m["name"].(string)
		if !ok || name == "" || !IsNormalizedString(name) || !IsValidName(name) {
			return nil, fmt.Errorf("invalid attachment name %v", m["name"])
		}
		if prevName != "" && name <= prevName {
			return nil, fmt.Errorf("attachments must be sorted by unique name (%q after %q)", name, prevName)
		}
		prevName = name
		mtype, ok := m["type"].(string)
		if !ok || mtype == "" || !IsNormalizedString(mtype) || !IsValidMediaType(mtype) {
			return nil, fmt.Errorf("invalid attachment type %v", m["type"])
		}
		hash, ok := m["hash"].(string)
		if !ok || !IsNormalizedString(hash) || !IsValidHash(hash) {
			return nil, fmt.Errorf("invalid attachment hash %v", m["hash"])
		}
		desc, ok := m["description"].(string)
		if !ok || desc == "" || !IsNormalizedString(desc) {
			return nil, fmt.Errorf("invalid attachment description for %q", name)
		}
		atts = append(atts, Attachment{
			Name:        name,
			Type:        mtype,
			Hash:        hash,
			Description: desc,
		})
	}
	return atts, nil
}

// ParseLinksRaw parses [[link]] without rejecting duplicates (so check can report link-duplicate separately if desired).
func parseLinks(raw any) ([]Link, error) {
	var list []map[string]any
	switch x := raw.(type) {
	case []map[string]any:
		list = x
	case []any:
		for _, item := range x {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("each link must be a table")
			}
			list = append(list, m)
		}
	default:
		return nil, errors.New("link must be a list of tables")
	}
	links := make([]Link, 0, len(list))
	for _, m := range list {
		for k := range m {
			switch k {
			case "type", "target":
			default:
				return nil, fmt.Errorf("unknown key %q in link", k)
			}
		}
		lt, ok := m["type"].(string)
		if !ok || !IsNormalizedString(lt) || !IsValidLinkType(lt) {
			return nil, fmt.Errorf("invalid link type %v", m["type"])
		}
		target, ok := m["target"].(string)
		if !ok || !IsNormalizedString(target) || !IsValidReqID(target) {
			return nil, fmt.Errorf("invalid link target %v", m["target"])
		}
		links = append(links, Link{Type: lt, Target: target})
	}
	return links, nil
}

// SortLinks sorts links by type and then by target.
// Ref: sqhmsvnhnznjsqkt
func SortLinks(links []Link) {
	sort.Slice(links, func(i, j int) bool {
		if links[i].Type != links[j].Type {
			return links[i].Type < links[j].Type
		}
		return links[i].Target < links[j].Target
	})
}

// SortAttachments sorts attachments by name.
func SortAttachments(atts []Attachment) {
	sort.Slice(atts, func(i, j int) bool {
		return atts[i].Name < atts[j].Name
	})
}

// FormatContentTOML serializes Content as a standalone [content] table (for versions/<hash>.toml).
func FormatContentTOML(c *Content) []byte {
	var buf bytes.Buffer
	writeContentTable(&buf, c)
	return buf.Bytes()
}

func writeContentTable(buf *bytes.Buffer, c *Content) {
	buf.WriteString("[content]\n")
	fmt.Fprintf(buf, "text = %s\n", tomlQuoteString(c.Text))
	if c.Formal != "" {
		fmt.Fprintf(buf, "formal = %s\n", tomlQuoteString(c.Formal))
		fmt.Fprintf(buf, "formal-language = %s\n", tomlQuoteString(c.FormalLanguage))
	}
	if len(c.Custom) > 0 {
		keys := make([]string, 0, len(c.Custom))
		for k := range c.Custom {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(buf, "%s = %s\n", k, formatTOMLValue(c.Custom[k]))
		}
	}
	if len(c.Attachments) > 0 {
		atts := make([]Attachment, len(c.Attachments))
		copy(atts, c.Attachments)
		SortAttachments(atts)
		for _, a := range atts {
			buf.WriteString("\n[[content.attachment]]\n")
			fmt.Fprintf(buf, "name = %s\n", tomlQuoteString(a.Name))
			fmt.Fprintf(buf, "type = %s\n", tomlQuoteString(a.Type))
			fmt.Fprintf(buf, "hash = %s\n", tomlQuoteString(a.Hash))
			fmt.Fprintf(buf, "description = %s\n", tomlQuoteString(a.Description))
		}
	}
}

// FormatRequirementTOML serializes Requirement to requirement.toml matching testdata/examples/requirement.toml.
func FormatRequirementTOML(r *Requirement) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "id = %s\n", tomlQuoteString(r.ID))
	fmt.Fprintf(&buf, "status = %s\n", tomlQuoteString(r.Status))
	fmt.Fprintf(&buf, "group = %s\n", formatTOMLStringSlice(r.Group))
	labels := make([]string, len(r.Labels))
	copy(labels, r.Labels)
	sort.Strings(labels)
	fmt.Fprintf(&buf, "labels = %s\n", formatTOMLStringSlice(labels))
	fmt.Fprintf(&buf, "rationale = %s\n", tomlQuoteString(r.Rationale))

	if len(r.Custom) > 0 {
		keys := make([]string, 0, len(r.Custom))
		for k := range r.Custom {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&buf, "%s = %s\n", k, formatTOMLValue(r.Custom[k]))
		}
	}

	buf.WriteByte('\n')
	writeContentTable(&buf, &r.Content)

	if len(r.Attachments) > 0 {
		atts := make([]Attachment, len(r.Attachments))
		copy(atts, r.Attachments)
		SortAttachments(atts)
		for _, a := range atts {
			buf.WriteString("\n[[attachment]]\n")
			fmt.Fprintf(&buf, "name = %s\n", tomlQuoteString(a.Name))
			fmt.Fprintf(&buf, "type = %s\n", tomlQuoteString(a.Type))
			fmt.Fprintf(&buf, "hash = %s\n", tomlQuoteString(a.Hash))
			fmt.Fprintf(&buf, "description = %s\n", tomlQuoteString(a.Description))
		}
	}

	if len(r.Links) > 0 {
		links := make([]Link, len(r.Links))
		copy(links, r.Links)
		SortLinks(links)
		for _, l := range links {
			buf.WriteString("\n[[link]]\n")
			fmt.Fprintf(&buf, "type = %s\n", tomlQuoteString(l.Type))
			fmt.Fprintf(&buf, "target = %s\n", tomlQuoteString(l.Target))
		}
	}

	return buf.Bytes()
}
