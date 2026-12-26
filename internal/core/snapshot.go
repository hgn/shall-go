package core

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// SnapshotMeta represents snapshots/<date>-<hash>/meta.toml.
// Ref: 603f37b5-7f5e-4bbd-8337-7b3a117d5fb5
type SnapshotMeta struct {
	ID          string
	Name        string
	Description string
	Date        time.Time
	Author      string
	Agent       string
	Refs        string
	Config      string
}

// SnapshotRef represents one line in snapshots/<date>-<hash>/refs.txt.
// Ref: 5d720743-9839-4fc1-86cb-ad0ef060af88
type SnapshotRef struct {
	ID      string
	Version string
	Head    string
}

// HashableMap returns the canonical map of meta.toml without "id".
// Ref: afc70b35-0263-4e1b-b300-309538bbe0ca
func (m *SnapshotMeta) HashableMap() map[string]any {
	mp := map[string]any{
		"name":   m.Name,
		"date":   FormatUTCDate(m.Date),
		"author": m.Author,
		"refs":   m.Refs,
		"config": m.Config,
	}
	if m.Description != "" {
		mp["description"] = m.Description
	}
	if m.Agent != "" {
		mp["agent"] = m.Agent
	}
	return mp
}

// ComputeID computes the SHA-256 snapshot ID.
func (m *SnapshotMeta) ComputeID() (string, error) {
	return HashValue(m.HashableMap())
}

// DirName returns the canonical directory name <YYYY-MM-DD>-<first 8 chars of ID>.
// Ref: ae1d4c96-cfce-42f4-b418-5594dc425afb
func (m *SnapshotMeta) DirName() string {
	return m.Date.UTC().Format("2006-01-02") + "-" + m.ID[:8]
}

// ParseSnapshotMeta parses meta.toml strictly.
func ParseSnapshotMeta(data []byte) (*SnapshotMeta, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in meta.toml: %w", err)
	}
	for k := range raw {
		switch k {
		case "id", "name", "description", "date", "author", "agent", "refs", "config":
		default:
			return nil, fmt.Errorf("unknown key %q in meta.toml", k)
		}
	}

	id, ok := raw["id"].(string)
	if !ok || !IsNormalizedString(id) || !IsValidHash(id) {
		return nil, errors.New("meta.toml: invalid or missing id")
	}
	name, ok := raw["name"].(string)
	if !ok || !IsNormalizedString(name) || !IsValidSnapshotName(name) {
		return nil, errors.New("meta.toml: invalid or missing name")
	}
	dt, ok := raw["date"].(time.Time)
	if !ok || !IsValidUTCWholeSecond(dt) {
		return nil, errors.New("meta.toml: date must be a UTC TOML datetime with whole seconds")
	}
	author, ok := raw["author"].(string)
	if !ok || author == "" || !IsNormalizedString(author) {
		return nil, errors.New("meta.toml: invalid or missing author")
	}
	refs, ok := raw["refs"].(string)
	if !ok || !IsNormalizedString(refs) || !IsValidHash(refs) {
		return nil, errors.New("meta.toml: invalid or missing refs")
	}
	cfgHash, ok := raw["config"].(string)
	if !ok || !IsNormalizedString(cfgHash) || !IsValidHash(cfgHash) {
		return nil, errors.New("meta.toml: invalid or missing config")
	}

	var desc string
	if dRaw, exists := raw["description"]; exists {
		d, ok := dRaw.(string)
		if !ok || d == "" || !IsNormalizedString(d) {
			return nil, errors.New("meta.toml: description must be a non-empty normalized string")
		}
		desc = d
	}

	var agent string
	if aRaw, exists := raw["agent"]; exists {
		a, ok := aRaw.(string)
		if !ok || a == "" || !IsNormalizedString(a) {
			return nil, errors.New("meta.toml: agent must be a non-empty normalized string")
		}
		agent = a
	}

	return &SnapshotMeta{
		ID:          id,
		Name:        name,
		Description: desc,
		Date:        dt.UTC(),
		Author:      author,
		Agent:       agent,
		Refs:        refs,
		Config:      cfgHash,
	}, nil
}

// FormatSnapshotMetaTOML serializes meta.toml matching testdata/examples/meta.toml.
func FormatSnapshotMetaTOML(m *SnapshotMeta) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "id = %s\n", tomlQuoteString(m.ID))
	fmt.Fprintf(&buf, "name = %s\n", tomlQuoteString(m.Name))
	if m.Description != "" {
		fmt.Fprintf(&buf, "description = %s\n", tomlQuoteString(m.Description))
	}
	fmt.Fprintf(&buf, "date = %s\n", FormatUTCDate(m.Date))
	fmt.Fprintf(&buf, "author = %s\n", tomlQuoteString(m.Author))
	if m.Agent != "" {
		fmt.Fprintf(&buf, "agent = %s\n", tomlQuoteString(m.Agent))
	}
	fmt.Fprintf(&buf, "refs = %s\n", tomlQuoteString(m.Refs))
	fmt.Fprintf(&buf, "config = %s\n", tomlQuoteString(m.Config))
	return buf.Bytes()
}

// ParseSnapshotRefs parses refs.txt strictly.
// Ref: 5d720743-9839-4fc1-86cb-ad0ef060af88
func ParseSnapshotRefs(data []byte) ([]SnapshotRef, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if data[len(data)-1] != '\n' {
		return nil, errors.New("refs.txt does not end with LF")
	}
	lines := strings.Split(string(data[:len(data)-1]), "\n")
	refs := make([]SnapshotRef, 0, len(lines))
	prevID := ""
	for i, line := range lines {
		parts := strings.Split(line, " ")
		if len(parts) != 2 {
			return nil, fmt.Errorf("refs.txt line %d: invalid format", i+1)
		}
		anchorParts := strings.Split(parts[0], ":")
		if len(anchorParts) != 2 {
			return nil, fmt.Errorf("refs.txt line %d: invalid anchor %q", i+1, parts[0])
		}
		id, ver, head := anchorParts[0], anchorParts[1], parts[1]
		if !IsValidUUID(id) || !IsValidHash(ver) || !IsValidHash(head) {
			return nil, fmt.Errorf("refs.txt line %d: invalid UUID or hash", i+1)
		}
		if prevID != "" && id <= prevID {
			return nil, fmt.Errorf("refs.txt line %d: not strictly sorted", i+1)
		}
		prevID = id
		refs = append(refs, SnapshotRef{ID: id, Version: ver, Head: head})
	}
	return refs, nil
}

// FormatSnapshotRefs formats refs.txt sorted by requirement ID.
func FormatSnapshotRefs(refs []SnapshotRef) []byte {
	if len(refs) == 0 {
		return []byte{}
	}
	sorted := make([]SnapshotRef, len(refs))
	copy(sorted, refs)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})
	var buf bytes.Buffer
	for _, r := range sorted {
		buf.WriteString(r.ID)
		buf.WriteByte(':')
		buf.WriteString(r.Version)
		buf.WriteByte(' ')
		buf.WriteString(r.Head)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}
