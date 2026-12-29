package core

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config represents shall.toml.
// Ref: ppqzzxwtgknjmxjw, txnpqzrjpvsghjzs
type Config struct {
	SpecVersion string               `toml:"spec-version"`
	Groups      [][]string           `toml:"groups"`
	Labels      []string             `toml:"labels"`
	Fields      map[string]FieldDecl `toml:"field"`
	Remotes     []RemoteDecl         `toml:"remote"`
}

// FieldDecl represents [field.x-<name>] in shall.toml.
// Ref: mpnsyzkthwpmtjwy
type FieldDecl struct {
	Type    string `toml:"type"`
	Default any    `toml:"default"`
	Content bool   `toml:"content"`
	Retired bool   `toml:"retired,omitempty"`
}

// RemoteDecl represents [[remote]] in shall.toml.
// Ref: wzwjmsjxnyzxnhjy
type RemoteDecl struct {
	Name   string `toml:"name"`
	URL    string `toml:"url"`
	Commit string `toml:"commit"`
}

// DefaultConfig returns an empty v0.1 configuration.
func DefaultConfig() *Config {
	return &Config{
		SpecVersion: SpecVersion,
		Fields:      map[string]FieldDecl{},
	}
}

// ParseConfig parses and validates shall.toml bytes.
func ParseConfig(data []byte) (*Config, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in shall.toml: %w", err)
	}

	for k := range raw {
		switch k {
		case "spec-version", "groups", "labels", "field", "remote":
		default:
			return nil, fmt.Errorf("unknown key %q in shall.toml", k)
		}
	}

	sv, ok := raw["spec-version"].(string)
	if !ok {
		if _, exists := raw["spec-version"]; !exists {
			return nil, errors.New("missing required key spec-version in shall.toml")
		}
		return nil, errors.New("spec-version must be a string")
	}
	if !IsNormalizedString(sv) {
		return nil, errors.New("spec-version is not normalized")
	}

	cfg := &Config{
		SpecVersion: sv,
		Fields:      map[string]FieldDecl{},
	}
	if sv != SpecVersion {
		return cfg, &UnknownSpecVersionError{Version: sv}
	}

	if gRaw, ok := raw["groups"]; ok {
		groups, err := parseConfigGroups(gRaw)
		if err != nil {
			return nil, err
		}
		cfg.Groups = groups
	}
	if lRaw, ok := raw["labels"]; ok {
		labels, err := parseConfigLabels(lRaw)
		if err != nil {
			return nil, err
		}
		cfg.Labels = labels
	}
	if fRaw, ok := raw["field"]; ok {
		if err := parseConfigFields(fRaw, cfg.Fields); err != nil {
			return nil, err
		}
	}
	if rRaw, ok := raw["remote"]; ok {
		remotes, err := parseConfigRemotes(rRaw)
		if err != nil {
			return nil, err
		}
		cfg.Remotes = remotes
	}

	return cfg, nil
}

func parseConfigGroups(gRaw any) ([][]string, error) {
	gSlice, ok := gRaw.([]any)
	if !ok {
		return nil, errors.New("groups must be a list of lists of strings")
	}
	var groups [][]string
	seen := make(map[string]bool)
	for _, item := range gSlice {
		pathSlice, ok := item.([]any)
		if !ok || len(pathSlice) == 0 {
			return nil, errors.New("each group in groups must be a non-empty list of strings")
		}
		path := make([]string, len(pathSlice))
		for i, seg := range pathSlice {
			s, ok := seg.(string)
			if !ok || !IsNormalizedString(s) || !IsValidName(s) {
				return nil, fmt.Errorf("invalid group segment %v", seg)
			}
			path[i] = s
		}
		key := FormatGroupPath(path)
		if seen[key] {
			return nil, fmt.Errorf("duplicate group %q in shall.toml", key)
		}
		seen[key] = true
		groups = append(groups, path)
	}
	// Check every parent of a declared group is declared too (wnkhxztgnhrqrswt:7dd8c0746c4a441341820cd9d4b5808ca1da271300a18e4aeccc73e863757d3b).
	for _, path := range groups {
		for i := 1; i < len(path); i++ {
			parentKey := FormatGroupPath(path[:i])
			if !seen[parentKey] {
				return nil, fmt.Errorf("group %q is missing parent %q", FormatGroupPath(path), parentKey)
			}
		}
	}
	return groups, nil
}

func parseConfigLabels(lRaw any) ([]string, error) {
	lSlice, ok := lRaw.([]any)
	if !ok {
		return nil, errors.New("labels must be a list of strings")
	}
	var labels []string
	seen := make(map[string]bool)
	for _, item := range lSlice {
		s, ok := item.(string)
		if !ok || !IsNormalizedString(s) || !IsValidName(s) {
			return nil, fmt.Errorf("invalid label %v", item)
		}
		if seen[s] {
			return nil, fmt.Errorf("duplicate label %q in shall.toml", s)
		}
		seen[s] = true
		labels = append(labels, s)
	}
	return labels, nil
}

func parseConfigFields(fRaw any, dst map[string]FieldDecl) error {
	fMap, ok := fRaw.(map[string]any)
	if !ok {
		return errors.New("field must be a table")
	}
	for name, declRaw := range fMap {
		decl, err := parseSingleFieldDecl(name, declRaw)
		if err != nil {
			return err
		}
		dst[name] = decl
	}
	return nil
}

func parseSingleFieldDecl(name string, declRaw any) (FieldDecl, error) {
	if !IsNormalizedString(name) || !IsValidCustomFieldName(name) {
		return FieldDecl{}, fmt.Errorf("invalid custom field name %q", name)
	}
	dm, ok := declRaw.(map[string]any)
	if !ok {
		return FieldDecl{}, fmt.Errorf("field.%s must be a table", name)
	}
	for dk := range dm {
		switch dk {
		case "type", "default", "content", "retired":
		default:
			return FieldDecl{}, fmt.Errorf("unknown key %q in field.%s", dk, name)
		}
	}
	tVal, ok := dm["type"].(string)
	if !ok || (tVal != "string" && tVal != "integer" && tVal != "boolean") {
		return FieldDecl{}, fmt.Errorf("field.%s: invalid type %v", name, dm["type"])
	}
	defVal, ok := dm["default"]
	if !ok {
		return FieldDecl{}, fmt.Errorf("field.%s: missing default", name)
	}
	if err := ValidateFieldValue(tVal, defVal); err != nil {
		return FieldDecl{}, fmt.Errorf("field.%s default: %w", name, err)
	}
	cVal, ok := dm["content"].(bool)
	if !ok {
		return FieldDecl{}, fmt.Errorf("field.%s: content must be a boolean", name)
	}
	var rVal bool
	if rRaw, exists := dm["retired"]; exists {
		rb, ok := rRaw.(bool)
		if !ok {
			return FieldDecl{}, fmt.Errorf("field.%s: retired must be a boolean", name)
		}
		rVal = rb
	}
	return FieldDecl{
		Type:    tVal,
		Default: defVal,
		Content: cVal,
		Retired: rVal,
	}, nil
}

func parseConfigRemotes(rRaw any) ([]RemoteDecl, error) {
	rSlice, ok := rRaw.([]map[string]any)
	if !ok {
		anySlice, ok2 := rRaw.([]any)
		if !ok2 {
			return nil, errors.New("remote must be a list of tables")
		}
		for _, it := range anySlice {
			m, ok3 := it.(map[string]any)
			if !ok3 {
				return nil, errors.New("each remote must be a table")
			}
			rSlice = append(rSlice, m)
		}
	}
	var remotes []RemoteDecl
	seen := make(map[string]bool)
	for _, rm := range rSlice {
		decl, err := parseSingleRemoteDecl(rm, seen)
		if err != nil {
			return nil, err
		}
		remotes = append(remotes, decl)
	}
	return remotes, nil
}

func parseSingleRemoteDecl(rm map[string]any, seen map[string]bool) (RemoteDecl, error) {
	for rk := range rm {
		switch rk {
		case "name", "url", "commit":
		default:
			return RemoteDecl{}, fmt.Errorf("unknown key %q in remote", rk)
		}
	}
	name, ok := rm["name"].(string)
	if !ok || !IsNormalizedString(name) || !IsValidName(name) {
		return RemoteDecl{}, fmt.Errorf("invalid remote name %v", rm["name"])
	}
	if seen[name] {
		return RemoteDecl{}, fmt.Errorf("duplicate remote name %q", name)
	}
	seen[name] = true
	url, ok := rm["url"].(string)
	if !ok || url == "" || !IsNormalizedString(url) {
		return RemoteDecl{}, fmt.Errorf("invalid remote url for %q", name)
	}
	commit, ok := rm["commit"].(string)
	if !ok || !IsNormalizedString(commit) || !IsValidCommit(commit) {
		return RemoteDecl{}, fmt.Errorf("invalid remote commit for %q", name)
	}
	return RemoteDecl{Name: name, URL: url, Commit: commit}, nil
}

// UnknownSpecVersionError is returned when spec-version is not supported.
type UnknownSpecVersionError struct {
	Version string
}

func (e *UnknownSpecVersionError) Error() string {
	return fmt.Sprintf("unsupported spec-version %q (supported: %s)", e.Version, SpecVersion)
}

// ValidateFieldValue checks that val matches the declared field type and rules.
func ValidateFieldValue(fieldType string, val any) error {
	switch fieldType {
	case "string":
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("expected string, got %T", val)
		}
		if !IsNormalizedString(s) {
			return errors.New("string is not normalized")
		}
		return nil
	case "integer":
		var n int64
		switch x := val.(type) {
		case int64:
			n = x
		case int:
			n = int64(x)
		default:
			return fmt.Errorf("expected integer, got %T", val)
		}
		if n < MinSafeInt || n > MaxSafeInt {
			return fmt.Errorf("integer %d out of range", n)
		}
		return nil
	case "boolean":
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("expected boolean, got %T", val)
		}
		return nil
	default:
		return fmt.Errorf("unknown field type %q", fieldType)
	}
}

// FormatConfig serializes Config to canonical, readable TOML matching testdata/examples/shall.toml.
func FormatConfig(cfg *Config) ([]byte, error) {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "spec-version = %s\n", tomlQuoteString(cfg.SpecVersion))

	if len(cfg.Groups) > 0 {
		groups := make([][]string, len(cfg.Groups))
		copy(groups, cfg.Groups)
		sort.Slice(groups, func(i, j int) bool {
			return CompareGroupPaths(groups[i], groups[j]) < 0
		})
		buf.WriteString("groups = [")
		for i, g := range groups {
			if i > 0 {
				buf.WriteString(", ")
			}
			buf.WriteString(formatTOMLStringSlice(g))
		}
		buf.WriteString("]\n")
	}

	if len(cfg.Labels) > 0 {
		labels := make([]string, len(cfg.Labels))
		copy(labels, cfg.Labels)
		sort.Strings(labels)
		fmt.Fprintf(&buf, "labels = %s\n", formatTOMLStringSlice(labels))
	}

	if len(cfg.Fields) > 0 {
		names := make([]string, 0, len(cfg.Fields))
		for k := range cfg.Fields {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			f := cfg.Fields[name]
			fmt.Fprintf(&buf, "\n[field.%s]\n", name)
			fmt.Fprintf(&buf, "type = %s\n", tomlQuoteString(f.Type))
			fmt.Fprintf(&buf, "default = %s\n", formatTOMLValue(f.Default))
			fmt.Fprintf(&buf, "content = %t\n", f.Content)
			if f.Retired {
				buf.WriteString("retired = true\n")
			}
		}
	}

	for _, r := range cfg.Remotes {
		buf.WriteString("\n[[remote]]\n")
		fmt.Fprintf(&buf, "name = %s\n", tomlQuoteString(r.Name))
		fmt.Fprintf(&buf, "url = %s\n", tomlQuoteString(r.URL))
		fmt.Fprintf(&buf, "commit = %s\n", tomlQuoteString(r.Commit))
	}

	return buf.Bytes(), nil
}

// HasGroup returns true if the exact group path is declared.
func (c *Config) HasGroup(path []string) bool {
	for _, g := range c.Groups {
		if EqualStringSlice(g, path) {
			return true
		}
	}
	return false
}

// HasLabel returns true if the label is declared.
func (c *Config) HasLabel(label string) bool {
	for _, l := range c.Labels {
		if l == label {
			return true
		}
	}
	return false
}

// FindRemote returns the RemoteDecl with the given name, if any.
func (c *Config) FindRemote(name string) (RemoteDecl, bool) {
	for _, r := range c.Remotes {
		if r.Name == name {
			return r, true
		}
	}
	return RemoteDecl{}, false
}

// ParseGroupPath parses a colon-separated group path like "gui:left".
// Empty string returns nil (no group).
func ParseGroupPath(s string) ([]string, error) {
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ":")
	for _, p := range parts {
		if !IsValidName(p) {
			return nil, fmt.Errorf("invalid group name %q", s)
		}
	}
	return parts, nil
}

// FormatGroupPath joins a group path with colons.
func FormatGroupPath(path []string) string {
	return strings.Join(path, ":")
}

// GroupHasPrefix returns true if group equals prefix or is a subgroup of prefix.
func GroupHasPrefix(group, prefix []string) bool {
	if len(group) < len(prefix) {
		return false
	}
	for i := range prefix {
		if group[i] != prefix[i] {
			return false
		}
	}
	return true
}

// CompareGroupPaths compares two group paths lexicographically;
// parent comes before subgroup (e.g., ["gui"] < ["gui", "left"]).
func CompareGroupPaths(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func EqualStringSlice(a, b []string) bool {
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

// IndexEntry is a line in shall.index.
type IndexEntry struct {
	ID   string
	Head string
}

// IndexError says why shall.index does not have the required form.
type IndexError struct {
	// IDs are the requirements of the lines concerned, sorted, if they can be told
	// (sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377).
	IDs []string
	msg string
}

func (e *IndexError) Error() string {
	return e.msg
}

// indexError names the requirements that start one of the lines.
func indexError(lines []string, format string, args ...any) error {
	e := &IndexError{msg: fmt.Sprintf(format, args...)}
	for _, line := range lines {
		if id, _, _ := strings.Cut(line, " "); IsValidReqID(id) {
			e.IDs = append(e.IDs, id)
		}
	}
	slices.Sort(e.IDs)
	e.IDs = slices.Compact(e.IDs)
	return e
}

// ParseIndex reads shall.index. A file that does not have the required form yields an IndexError.
func ParseIndex(data []byte) ([]IndexEntry, error) {
	if len(data) == 0 {
		return nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if data[len(data)-1] != '\n' {
		return nil, indexError(lines[len(lines)-1:], "shall.index does not end with LF")
	}
	entries := make([]IndexEntry, 0, len(lines))
	prevID := ""
	for i, line := range lines {
		bad := lines[i : i+1]
		parts := strings.Split(line, " ")
		if len(parts) != 2 {
			return nil, indexError(bad, "shall.index line %d: invalid format", i+1)
		}
		id, head := parts[0], parts[1]
		if !IsValidReqID(id) {
			return nil, indexError(bad, "shall.index line %d: invalid requirement ID %q", i+1, id)
		}
		if !IsValidHash(head) {
			return nil, indexError(bad, "shall.index line %d: invalid log head %q", i+1, head)
		}
		if prevID != "" && id <= prevID {
			return nil, indexError(lines[i-1:i+1], "shall.index line %d: not strictly sorted (%s after %s)", i+1, id, prevID)
		}
		prevID = id
		entries = append(entries, IndexEntry{ID: id, Head: head})
	}
	return entries, nil
}

// FormatIndex formats shall.index sorted by ID.
func FormatIndex(entries []IndexEntry) []byte {
	if len(entries) == 0 {
		return []byte{}
	}
	sorted := make([]IndexEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})
	var buf bytes.Buffer
	for _, e := range sorted {
		buf.WriteString(e.ID)
		buf.WriteByte(' ')
		buf.WriteString(e.Head)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

// CheckGitattributes verifies .gitattributes rules.
// Ref: rnjmtwkrnwzpvsjt, jmsmhvygypzswysy
func CheckGitattributes(data []byte) error {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	hasStarMinusText := false
	forbiddenAttrs := map[string]bool{
		"text":                  true,
		"eol":                   true,
		"filter":                true,
		"ident":                 true,
		"working-tree-encoding": true,
	}
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "* -text" {
			hasStarMinusText = true
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pattern := fields[0]
		if !patternCanMatchShallFile(pattern) {
			continue
		}
		for _, attr := range fields[1:] {
			if strings.HasPrefix(attr, "-") {
				// unset is allowed
				continue
			}
			// !attr (unspecified), attr (set), attr=value (set to value)
			attrName := strings.TrimPrefix(attr, "!")
			if idx := strings.IndexByte(attrName, '='); idx >= 0 {
				attrName = attrName[:idx]
			}
			if forbiddenAttrs[attrName] {
				return fmt.Errorf(".gitattributes line %q sets %s on possible Shall path", line, attrName)
			}
		}
	}
	if !hasStarMinusText {
		return errors.New(`.gitattributes does not contain "* -text"`)
	}
	return nil
}

// patternCanMatchShallFile conservatively checks whether a .gitattributes pattern
// could match shall.toml, shall.index, .gitattributes, requirements/**, or snapshots/**.
func patternCanMatchShallFile(pattern string) bool {
	if pattern == "*" || pattern == "**" {
		return true
	}
	samplePaths := []string{
		"shall.toml",
		"shall.index",
		".gitattributes",
		"requirements/gggggggggggggggg/requirement.toml",
		"requirements/gggggggggggggggg/log.toml",
		"requirements/gggggggggggggggg/versions/0000000000000000000000000000000000000000000000000000000000000000.toml",
		"requirements/gggggggggggggggg/attachments/0000000000000000000000000000000000000000000000000000000000000000",
		"snapshots/2026-01-01-00000000/meta.toml",
		"snapshots/2026-01-01-00000000/refs.txt",
		"snapshots/2026-01-01-00000000/shall.toml",
	}
	p := strings.TrimPrefix(pattern, "/")
	if strings.HasPrefix(p, "requirements/") || strings.HasPrefix(p, "snapshots/") {
		return true
	}
	for _, sp := range samplePaths {
		if matchGitAttrPattern(p, sp) {
			return true
		}
	}
	return false
}

func matchGitAttrPattern(pattern, path string) bool {
	// If pattern contains no slash, git matches it against basename.
	if !strings.Contains(pattern, "/") {
		base := path
		if idx := strings.LastIndexByte(path, '/'); idx >= 0 {
			base = path[idx+1:]
		}
		return wildcardMatch(pattern, base)
	}
	return wildcardMatch(pattern, path)
}

func wildcardMatch(pattern, s string) bool {
	// Simple glob matching supporting * and ?
	px, sx := 0, 0
	starIdx, matchIdx := -1, 0
	for sx < len(s) {
		if px < len(pattern) && (pattern[px] == '?' || pattern[px] == s[sx]) {
			px++
			sx++
		} else if px < len(pattern) && pattern[px] == '*' {
			starIdx = px
			matchIdx = sx
			px++
		} else if starIdx != -1 {
			px = starIdx + 1
			matchIdx++
			sx = matchIdx
		} else {
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}

func tomlQuoteString(s string) string {
	var buf bytes.Buffer
	writeCanonicalString(&buf, s)
	return buf.String()
}

func formatTOMLStringSlice(ss []string) string {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, s := range ss {
		if i > 0 {
			buf.WriteString(", ")
		}
		buf.WriteString(tomlQuoteString(s))
	}
	buf.WriteByte(']')
	return buf.String()
}

func formatTOMLValue(v any) string {
	switch x := v.(type) {
	case string:
		return tomlQuoteString(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case []string:
		return formatTOMLStringSlice(x)
	default:
		return fmt.Sprintf("%v", v)
	}
}
