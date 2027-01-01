package core

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// LabelAssumption is the label of a requirement that has to be true but that the project cannot
// control, and the term that explains it (hpzxrhtrngjhkqvs:68132e4f80ecb1156b50d90b653bd1b3797e46becc31058885621ee5c842a060).
const LabelAssumption = "assumption"

const (
	TermStatusActive  = "active"
	TermStatusRemoved = "removed"
)

// DefaultTermSpec holds a default glossary term and its description (ryvhrqzqtsnmyxwt:ed19223f22ac41cf361e4cbf36d4aaf091f77d0061a202df7078059424762431, kssrnhpzrwyvvgwx:8cc7f77999281d2319ad714213c36a7d45c7d821fe04b9acd303a4572d639371).
type DefaultTermSpec struct {
	Term        string
	Description string
}

// DefaultTerms returns the default terms added by `shall init` (kssrnhpzrwyvvgwx:8cc7f77999281d2319ad714213c36a7d45c7d821fe04b9acd303a4572d639371).
func DefaultTerms() []DefaultTermSpec {
	return []DefaultTermSpec{
		{
			Term:        "MUST",
			Description: `The statement that contains this word applies without exception. The word only has this meaning in capital letters ("MUST"), and only for its own statement. A requirement can contain several statements with different keywords.`,
		},
		{
			Term:        "MUST NOT",
			Description: `What the statement with these words describes is forbidden without exception. The words only have this meaning in capital letters ("MUST NOT"), and only for its own statement. A requirement can contain several statements with different keywords.`,
		},
		{
			Term:        "SHOULD",
			Description: `The statement that contains this word is expected to be met. In a particular case there can be good reasons to deviate, after the consequences have been understood and weighed. The word only has this meaning in capital letters ("SHOULD"), and only for its own statement. A requirement can contain several statements with different keywords.`,
		},
		{
			Term:        "SHOULD NOT",
			Description: `What the statement with these words describes is to be avoided. In a particular case there can be good reasons to do it, after the consequences have been understood and weighed. The words only have this meaning in capital letters ("SHOULD NOT"), and only for its own statement. A requirement can contain several statements with different keywords.`,
		},
		{
			Term:        "MAY",
			Description: `What the statement with this word describes is optional. Both doing it and leaving it out are fine, and others have to be able to cope with both. The word only has this meaning in capital letters ("MAY"), and only for its own statement. A requirement can contain several statements with different keywords.`,
		},
		{
			Term:        LabelAssumption,
			Description: `Something that has to be true but that the project cannot control, such as a network that reaches every room. It is relied on, not built.`,
		},
	}
}

// TermLogEntry represents one [[entry]] in terms/<hash>.toml.
// Ref: kvtmjwnwtvjwknxq
type TermLogEntry struct {
	Date         time.Time
	Author       string
	Agent        string
	Message      string
	Term         string
	Status       string
	Description  string
	Abbreviation string
}

// Equal returns true if two term log entries have identical values for every key (ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0).
func (e TermLogEntry) Equal(o TermLogEntry) bool {
	return e.Date.UTC().Equal(o.Date.UTC()) &&
		e.Author == o.Author &&
		e.Agent == o.Agent &&
		e.Message == o.Message &&
		e.Term == o.Term &&
		e.Status == o.Status &&
		e.Description == o.Description &&
		e.Abbreviation == o.Abbreviation
}

// Term represents a glossary entry stored in terms/<hash>.toml.
// Ref: sttgjpxpxrstmyzh, tppxxwsshrwntnxh
type Term struct {
	Term         string
	Status       string
	Description  string
	Abbreviation string
	Entries      []TermLogEntry
}

// Clone returns a deep copy of the Term.
func (t *Term) Clone() *Term {
	if t == nil {
		return nil
	}
	cp := *t
	cp.Entries = append([]TermLogEntry(nil), t.Entries...)
	return &cp
}

// SameState returns true if two terms have the same spelling, status, description, and abbreviation (tygqhgxqnmzhsjjv:4454b580db056245807ad23281ac4fdc057cccce7d3555ab4a8f46ea85a81e72).
func (t *Term) SameState(o *Term) bool {
	if t == nil || o == nil {
		return t == o
	}
	return t.Term == o.Term &&
		t.Status == o.Status &&
		t.Description == o.Description &&
		t.Abbreviation == o.Abbreviation
}

// Modified returns the date of the last log entry, or zero time if empty.
func (t *Term) Modified() time.Time {
	if len(t.Entries) == 0 {
		return time.Time{}
	}
	return t.Entries[len(t.Entries)-1].Date
}

// LastEntryMatchesState checks that the last log entry agrees with the term's state (ppywwwzvjvspnngs:e3c41f8e0a81e6b09038d27e8e9636365cd95ed84eaf7bc29b57980f42c06785).
func (t *Term) LastEntryMatchesState() error {
	if len(t.Entries) == 0 {
		return errors.New("term log has no entries")
	}
	last := t.Entries[len(t.Entries)-1]
	if last.Term != t.Term {
		return fmt.Errorf("term spelling mismatch: file has %q, last log entry has %q", t.Term, last.Term)
	}
	if last.Status != t.Status {
		return fmt.Errorf("term status mismatch: file has %q, last log entry has %q", t.Status, last.Status)
	}
	if last.Description != t.Description {
		return fmt.Errorf("term description mismatch between file and last log entry")
	}
	if last.Abbreviation != t.Abbreviation {
		return fmt.Errorf("term abbreviation mismatch: file has %q, last log entry has %q", t.Abbreviation, last.Abbreviation)
	}
	return nil
}

// TermLower maps every Unicode code point in s to its simple lowercase mapping (jyqswvxkwzssqsmm:81848ebf0a557722538915015f0d2200cd8378521752ef6fca6537ad499a9319).
func TermLower(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// TermHash returns the 64-hex SHA-256 of the UTF-8 bytes of TermLower(term) (jyqswvxkwzssqsmm:81848ebf0a557722538915015f0d2200cd8378521752ef6fca6537ad499a9319).
func TermHash(term string) string {
	return SHA256Bytes([]byte(TermLower(term)))
}

// IsValidTermStatus reports whether s is "active" or "removed" (tppxxwsshrwntnxh:1830e1561e0a23a0c599cd56300cc2021160fff1d00902bf09fab73a55fed4b4).
func IsValidTermStatus(s string) bool {
	return s == TermStatusActive || s == TermStatusRemoved
}

// ValidateTermName validates a term (1..128 runes) or abbreviation (1..32 runes) (vywqkjknwrpqztvm:271a493920f656671f7e9324ad2a8b339c1116886fde85409cb9a7e20a24153f, jzwvnrqgtxwqkzzr:e6a861b0d870985d02ba5fe4e34e93108bb07b8dd7fc11d676a4e23d18974d7d).
func ValidateTermName(s string, maxRunes int, kind string) error {
	if !IsNormalizedString(s) {
		return fmt.Errorf("%s is not normalized", kind)
	}
	n := utf8.RuneCountInString(s)
	if n < 1 || n > maxRunes {
		return fmt.Errorf("%s must have 1 to %d characters (got %d)", kind, maxRunes, n)
	}
	prevSpace := false
	for i, r := range s {
		if r == '\n' || r == '\t' || r == '\r' {
			return fmt.Errorf("%s must be a single line without LF or tab", kind)
		}
		if unicode.IsSpace(r) {
			if r != ' ' {
				return fmt.Errorf("%s must not contain whitespace other than single spaces", kind)
			}
			if i == 0 || prevSpace {
				return fmt.Errorf("%s must not have leading or repeated spaces", kind)
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
	}
	if prevSpace {
		return fmt.Errorf("%s must not have trailing space", kind)
	}
	return nil
}

// ValidateTermDescription validates a term description (1..512 runes, single line without LF or tab) (vywqkjknwrpqztvm:271a493920f656671f7e9324ad2a8b339c1116886fde85409cb9a7e20a24153f, jzwvnrqgtxwqkzzr:e6a861b0d870985d02ba5fe4e34e93108bb07b8dd7fc11d676a4e23d18974d7d).
func ValidateTermDescription(s string) error {
	if !IsNormalizedString(s) {
		return errors.New("description is not normalized")
	}
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 512 {
		return fmt.Errorf("description must have 1 to 512 characters (got %d)", n)
	}
	if strings.ContainsAny(s, "\n\t\r") {
		return errors.New("description must be a single line without LF or tab")
	}
	return nil
}

// ExtractTermName leniently extracts the "term" string from a TOML file if readable
// and valid, for reporting Finding.Terms on damaged term files (xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5).
func ExtractTermName(data []byte) string {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return ""
	}
	s, ok := raw["term"].(string)
	if !ok || ValidateTermName(s, 128, "term") != nil {
		return ""
	}
	return s
}

// ParseTerm strictly parses a terms/<hash>.toml file (sttgjpxpxrstmyzh:0c39310300369db792bf368d7100f8ee291879eb7d24ebb4b1b735f971fa778b, kvtmjwnwtvjwknxq:29251e44536cc14937b39cd4cdaebf7269b8ce0899ce1ad889f5edc9bd211903, vywqkjknwrpqztvm:271a493920f656671f7e9324ad2a8b339c1116886fde85409cb9a7e20a24153f, jzwvnrqgtxwqkzzr:e6a861b0d870985d02ba5fe4e34e93108bb07b8dd7fc11d676a4e23d18974d7d, tppxxwsshrwntnxh:1830e1561e0a23a0c599cd56300cc2021160fff1d00902bf09fab73a55fed4b4).
func ParseTerm(data []byte) (*Term, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in term file: %w", err)
	}
	for k := range raw {
		switch k {
		case "term", "status", "description", "abbreviation", "entry":
		default:
			return nil, fmt.Errorf("unknown key %q in term file", k)
		}
	}

	termVal, ok := raw["term"].(string)
	if !ok {
		return nil, errors.New("missing or non-string key term")
	}
	if err := ValidateTermName(termVal, 128, "term"); err != nil {
		return nil, err
	}

	statusVal, ok := raw["status"].(string)
	if !ok || !IsValidTermStatus(statusVal) {
		return nil, fmt.Errorf("invalid term status %v", raw["status"])
	}

	descVal, ok := raw["description"].(string)
	if !ok {
		return nil, errors.New("missing or non-string key description")
	}
	if err := ValidateTermDescription(descVal); err != nil {
		return nil, err
	}

	abbrVal := ""
	if rawAbbr, exists := raw["abbreviation"]; exists {
		s, ok := rawAbbr.(string)
		if !ok {
			return nil, errors.New("abbreviation must be a string")
		}
		if err := ValidateTermName(s, 32, "abbreviation"); err != nil {
			return nil, err
		}
		abbrVal = s
	}

	rawEntries, ok := raw["entry"].([]map[string]any)
	if !ok {
		// BurntSushi/toml may decode [[entry]] as []map[string]any or []any
		if anySlice, ok2 := raw["entry"].([]any); ok2 {
			rawEntries = make([]map[string]any, len(anySlice))
			for i, item := range anySlice {
				m, mok := item.(map[string]any)
				if !mok {
					return nil, fmt.Errorf("term log entry %d is not a table", i)
				}
				rawEntries[i] = m
			}
		} else {
			return nil, errors.New("term file must contain [[entry]] log entries")
		}
	}
	if len(rawEntries) == 0 {
		return nil, errors.New("term file must contain at least one [[entry]]")
	}

	entries := make([]TermLogEntry, 0, len(rawEntries))
	for i, m := range rawEntries {
		e, err := parseTermLogEntry(m, i)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}

	return &Term{
		Term:         termVal,
		Status:       statusVal,
		Description:  descVal,
		Abbreviation: abbrVal,
		Entries:      entries,
	}, nil
}

func parseTermLogEntry(m map[string]any, idx int) (TermLogEntry, error) {
	for k := range m {
		switch k {
		case "date", "author", "agent", "message", "term", "status", "description", "abbreviation":
		default:
			return TermLogEntry{}, fmt.Errorf("term log entry %d: unknown key %q", idx, k)
		}
	}

	dateVal, ok := m["date"].(time.Time)
	if !ok {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: date must be a UTC TOML datetime", idx)
	}
	if _, offset := dateVal.Zone(); offset != 0 || dateVal.Nanosecond() != 0 {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: date must be UTC with whole seconds", idx)
	}

	authorVal, ok := m["author"].(string)
	if !ok || !IsNormalizedString(authorVal) || !strings.Contains(authorVal, "<") || !strings.Contains(authorVal, ">") {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: invalid author", idx)
	}

	agentVal := ""
	if rawAgent, exists := m["agent"]; exists {
		s, ok := rawAgent.(string)
		if !ok || s == "" || !IsNormalizedString(s) {
			return TermLogEntry{}, fmt.Errorf("term log entry %d: agent must be a non-empty normalized string", idx)
		}
		agentVal = s
	}

	msgVal, ok := m["message"].(string)
	if !ok || msgVal == "" || !IsNormalizedString(msgVal) {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: message must be a non-empty normalized string", idx)
	}

	termVal, ok := m["term"].(string)
	if !ok {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: missing term", idx)
	}
	if err := ValidateTermName(termVal, 128, "term"); err != nil {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: %w", idx, err)
	}

	statusVal, ok := m["status"].(string)
	if !ok || !IsValidTermStatus(statusVal) {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: invalid status %v", idx, m["status"])
	}

	descVal, ok := m["description"].(string)
	if !ok {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: missing description", idx)
	}
	if err := ValidateTermDescription(descVal); err != nil {
		return TermLogEntry{}, fmt.Errorf("term log entry %d: %w", idx, err)
	}

	abbrVal := ""
	if rawAbbr, exists := m["abbreviation"]; exists {
		s, ok := rawAbbr.(string)
		if !ok {
			return TermLogEntry{}, fmt.Errorf("term log entry %d: abbreviation must be a string", idx)
		}
		if err := ValidateTermName(s, 32, "abbreviation"); err != nil {
			return TermLogEntry{}, fmt.Errorf("term log entry %d: %w", idx, err)
		}
		abbrVal = s
	}

	return TermLogEntry{
		Date:         dateVal.UTC(),
		Author:       authorVal,
		Agent:        agentVal,
		Message:      msgVal,
		Term:         termVal,
		Status:       statusVal,
		Description:  descVal,
		Abbreviation: abbrVal,
	}, nil
}

// FormatTermTOML serializes a Term to canonical TOML 1.0 format.
func FormatTermTOML(t *Term) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "term = %s\n", tomlQuoteString(t.Term))
	fmt.Fprintf(&buf, "status = %s\n", tomlQuoteString(t.Status))
	fmt.Fprintf(&buf, "description = %s\n", tomlQuoteString(t.Description))
	if t.Abbreviation != "" {
		fmt.Fprintf(&buf, "abbreviation = %s\n", tomlQuoteString(t.Abbreviation))
	}
	for _, e := range t.Entries {
		buf.WriteString("\n[[entry]]\n")
		fmt.Fprintf(&buf, "date = %s\n", FormatUTCDate(e.Date))
		fmt.Fprintf(&buf, "author = %s\n", tomlQuoteString(e.Author))
		if e.Agent != "" {
			fmt.Fprintf(&buf, "agent = %s\n", tomlQuoteString(e.Agent))
		}
		fmt.Fprintf(&buf, "message = %s\n", tomlQuoteString(e.Message))
		fmt.Fprintf(&buf, "term = %s\n", tomlQuoteString(e.Term))
		fmt.Fprintf(&buf, "status = %s\n", tomlQuoteString(e.Status))
		fmt.Fprintf(&buf, "description = %s\n", tomlQuoteString(e.Description))
		if e.Abbreviation != "" {
			fmt.Fprintf(&buf, "abbreviation = %s\n", tomlQuoteString(e.Abbreviation))
		}
	}
	return buf.Bytes()
}
