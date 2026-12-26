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
// Ref: f8a71a5a-0aca-463e-950c-87c74606852a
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
// Ref: 58d910ed-1e07-464a-912e-1078e33b1409
type Link struct {
	Type   string `toml:"type" json:"type"`
	Target string `toml:"target" json:"target"`
}

func (l Link) String() string {
	return l.Type + " " + l.Target
}

// Content represents the [content] table of a requirement or a versions/<hash>.toml file.
// Ref: ccf70986-32ed-42c3-9281-176f04f3903b
type Content struct {
	Text           string
	Formal         string
	FormalLanguage string
	Attachments    []Attachment
	Custom         map[string]any
}

// Requirement represents requirement.toml.
// Ref: 6ec88cc5-42de-4bd1-83da-5727743ce3f6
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
// Ref: 97aa2f33-5a61-47bb-b785-a3b3c2e25b31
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
// Ref: bc8456ea-1d84-4ca4-8500-cb79eebed1c1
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
// Ref: 6ec88cc5-42de-4bd1-83da-5727743ce3f6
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

	req := &Requirement{
		Custom: map[string]any{},
	}

	id, ok := raw["id"].(string)
	if !ok || !IsNormalizedString(id) || !IsValidUUID(id) {
		return nil, errors.New("requirement.toml: invalid or missing id")
	}
	req.ID = id

	status, ok := raw["status"].(string)
	if !ok || !IsNormalizedString(status) || !IsValidStatus(status) {
		return nil, errors.New("requirement.toml: invalid or missing status")
	}
	req.Status = status

	gRaw, ok := raw["group"]
	if !ok {
		return nil, errors.New("requirement.toml: missing group")
	}
	gSlice, ok := gRaw.([]any)
	if !ok {
		return nil, errors.New("requirement.toml: group must be a list of strings")
	}
	for _, seg := range gSlice {
		s, ok := seg.(string)
		if !ok || !IsNormalizedString(s) || !IsValidName(s) {
			return nil, fmt.Errorf("requirement.toml: invalid group segment %v", seg)
		}
		req.Group = append(req.Group, s)
	}

	lRaw, ok := raw["labels"]
	if !ok {
		return nil, errors.New("requirement.toml: missing labels")
	}
	lSlice, ok := lRaw.([]any)
	if !ok {
		return nil, errors.New("requirement.toml: labels must be a list of strings")
	}
	prevLabel := ""
	for _, item := range lSlice {
		s, ok := item.(string)
		if !ok || !IsNormalizedString(s) || !IsValidName(s) {
			return nil, fmt.Errorf("requirement.toml: invalid label %v", item)
		}
		if prevLabel != "" && s <= prevLabel {
			return nil, fmt.Errorf("requirement.toml: labels must be sorted and unique (%q after %q)", s, prevLabel)
		}
		prevLabel = s
		req.Labels = append(req.Labels, s)
	}

	rat, ok := raw["rationale"].(string)
	if !ok {
		return nil, errors.New("requirement.toml: missing or non-string rationale")
	}
	if !IsNormalizedString(rat) {
		return nil, errors.New("requirement.toml: rationale is not normalized")
	}
	req.Rationale = rat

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

	// Check attachment name uniqueness across binding and illustrations (1051292e)
	attNames := make(map[string]bool)
	for _, a := range req.Content.Attachments {
		attNames[a.Name] = true
	}
	for _, a := range req.Attachments {
		if attNames[a.Name] {
			return nil, fmt.Errorf("duplicate attachment name %q across binding and illustrations", a.Name)
		}
		attNames[a.Name] = true
	}

	if lkRaw, ok := raw["link"]; ok {
		links, err := parseLinks(lkRaw)
		if err != nil {
			return nil, fmt.Errorf("requirement.toml link: %w", err)
		}
		req.Links = links
	}

	for k, v := range raw {
		if IsValidCustomFieldName(k) {
			if err := validateRawCustomValue(k, v); err != nil {
				return nil, err
			}
			req.Custom[k] = v
		}
	}
	if len(req.Custom) == 0 {
		req.Custom = nil
	}

	return req, nil
}

// ParseRequirementLenient parses requirement.toml tolerating unknown keys, unsorted lists,
// and unnormalized strings so read commands (show, list) can still display a requirement
// while reporting integrity errors (0eee12d3).
func ParseRequirementLenient(data []byte, fallbackID string) (*Requirement, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in requirement.toml: %w", err)
	}
	req := &Requirement{
		ID:     fallbackID,
		Status: StatusDraft,
		Custom: map[string]any{},
	}
	if id, ok := raw["id"].(string); ok && id != "" {
		req.ID = id
	}
	if st, ok := raw["status"].(string); ok && IsValidStatus(st) {
		req.Status = st
	}
	if gSlice, ok := raw["group"].([]any); ok {
		for _, seg := range gSlice {
			if s, ok := seg.(string); ok {
				req.Group = append(req.Group, s)
			}
		}
	}
	if lSlice, ok := raw["labels"].([]any); ok {
		seen := map[string]bool{}
		for _, item := range lSlice {
			if s, ok := item.(string); ok && !seen[s] {
				seen[s] = true
				req.Labels = append(req.Labels, s)
			}
		}
	}
	if rat, ok := raw["rationale"].(string); ok {
		req.Rationale = rat
	}
	if cRaw, ok := raw["content"].(map[string]any); ok {
		c := Content{Custom: map[string]any{}}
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
		for k, v := range cRaw {
			if IsValidCustomFieldName(k) {
				c.Custom[k] = v
			}
		}
		if len(c.Custom) == 0 {
			c.Custom = nil
		}
		req.Content = c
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
	for k, v := range raw {
		if IsValidCustomFieldName(k) {
			req.Custom[k] = v
		}
	}
	if len(req.Custom) == 0 {
		req.Custom = nil
	}
	return req, nil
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
		if !ok || !IsNormalizedString(target) || !IsValidUUID(target) {
			return nil, fmt.Errorf("invalid link target %v", m["target"])
		}
		links = append(links, Link{Type: lt, Target: target})
	}
	return links, nil
}

// SortLinks sorts links by type and then by target.
// Ref: 97149b51-5f52-4973-baa9-53899ff8fb65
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
