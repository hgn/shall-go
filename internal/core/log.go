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

// LogEntry represents one [[entry]] in log.toml.
// Ref: sqjhygyjzytrwxpr
type LogEntry struct {
	ID         string
	Prev       []string
	Version    string
	Date       time.Time
	Author     string
	Agent      string
	Message    string
	LinkAdd    []string
	LinkRemove []string
	Set        map[string]any
}

// HashableMap returns the canonical map representation of a LogEntry without "id".
// Ref: nnhpgpwjnvmskkxk
func (e *LogEntry) HashableMap() map[string]any {
	prev := make([]any, len(e.Prev))
	for i, p := range e.Prev {
		prev[i] = p
	}
	m := map[string]any{
		"prev":    prev,
		"version": e.Version,
		"date":    FormatUTCDate(e.Date),
		"author":  e.Author,
		"message": e.Message,
	}
	if e.Agent != "" {
		m["agent"] = e.Agent
	}
	if len(e.LinkAdd) > 0 {
		la := make([]any, len(e.LinkAdd))
		for i, s := range e.LinkAdd {
			la[i] = s
		}
		m["link-add"] = la
	}
	if len(e.LinkRemove) > 0 {
		lr := make([]any, len(e.LinkRemove))
		for i, s := range e.LinkRemove {
			lr[i] = s
		}
		m["link-remove"] = lr
	}
	if len(e.Set) > 0 {
		m["set"] = convertSetForCanonical(e.Set)
	}
	return m
}

func convertSetForCanonical(set map[string]any) map[string]any {
	out := make(map[string]any, len(set))
	for k, v := range set {
		switch x := v.(type) {
		case []string:
			a := make([]any, len(x))
			for i, s := range x {
				a[i] = s
			}
			out[k] = a
		case []Attachment:
			a := make([]any, len(x))
			for i, att := range x {
				a[i] = att.ToMap()
			}
			out[k] = a
		default:
			out[k] = v
		}
	}
	return out
}

// ComputeID computes the SHA-256 ID of the log entry.
func (e *LogEntry) ComputeID() (string, error) {
	return HashValue(e.HashableMap())
}

// ParseLog parses log.toml strictly into a slice of LogEntry.
// Ref: zsnzwxnwzxhgjgmr, sqjhygyjzytrwxpr
func ParseLog(data []byte) ([]LogEntry, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML in log.toml: %w", err)
	}
	for k := range raw {
		if k != "entry" {
			return nil, fmt.Errorf("unknown top-level key %q in log.toml", k)
		}
	}
	list, err := logTables(raw)
	if err != nil {
		return nil, err
	}

	entries := make([]LogEntry, 0, len(list))
	for idx, m := range list {
		e, err := parseLogEntry(m)
		if err != nil {
			return nil, fmt.Errorf("log entry %d: %w", idx, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// logTables returns the entry tables of a decoded log.toml.
func logTables(raw map[string]any) ([]map[string]any, error) {
	eRaw, ok := raw["entry"]
	if !ok {
		return nil, errors.New("log.toml has no entries")
	}
	var list []map[string]any
	switch x := eRaw.(type) {
	case []map[string]any:
		list = x
	case []any:
		for _, item := range x {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("each log entry must be a table")
			}
			list = append(list, m)
		}
	default:
		return nil, errors.New("entry in log.toml must be an array of tables")
	}
	if len(list) == 0 {
		return nil, errors.New("log.toml has no entries")
	}
	return list, nil
}

// LastEntryDate reads the date of the last entry of a log that ParseLog refuses, if the file is
// still TOML and that entry has one.
func LastEntryDate(data []byte) (time.Time, bool) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return time.Time{}, false
	}
	list, err := logTables(raw)
	if err != nil {
		return time.Time{}, false
	}
	return entryDate(list[len(list)-1])
}

func entryDate(m map[string]any) (time.Time, bool) {
	dt, ok := m["date"].(time.Time)
	if !ok || !IsValidUTCWholeSecond(dt) {
		return time.Time{}, false
	}
	return dt.UTC(), true
}

func parseLogEntry(m map[string]any) (LogEntry, error) {
	for k := range m {
		switch k {
		case "id", "prev", "version", "date", "author", "agent", "message", "link-add", "link-remove", "set":
		default:
			return LogEntry{}, fmt.Errorf("unknown key %q", k)
		}
	}

	id, ok := m["id"].(string)
	if !ok || !IsNormalizedString(id) || !IsValidHash(id) {
		return LogEntry{}, errors.New("invalid or missing id")
	}
	prev, err := parseLogPrev(m["prev"])
	if err != nil {
		return LogEntry{}, err
	}
	ver, ok := m["version"].(string)
	if !ok || !IsNormalizedString(ver) || !IsValidHash(ver) {
		return LogEntry{}, errors.New("invalid or missing version")
	}
	date, ok := entryDate(m)
	if !ok {
		return LogEntry{}, errors.New("date must be a UTC TOML datetime with whole seconds")
	}
	author, ok := m["author"].(string)
	if !ok || author == "" || !IsNormalizedString(author) {
		return LogEntry{}, errors.New("invalid or missing author")
	}
	msg, ok := m["message"].(string)
	if !ok || msg == "" || !IsNormalizedString(msg) {
		return LogEntry{}, errors.New("invalid or missing message")
	}

	entry := LogEntry{
		ID:      id,
		Prev:    prev,
		Version: ver,
		Date:    date,
		Author:  author,
		Message: msg,
	}
	if err := parseLogOptionalFields(m, &entry); err != nil {
		return LogEntry{}, err
	}
	return entry, nil
}

func parseLogPrev(prevRaw any) ([]string, error) {
	if prevRaw == nil {
		return nil, errors.New("missing prev")
	}
	prevSlice, ok := prevRaw.([]any)
	if !ok || len(prevSlice) > 2 {
		return nil, errors.New("prev must be a list of 0 to 2 hashes")
	}
	prev := make([]string, len(prevSlice))
	for i, p := range prevSlice {
		ps, ok := p.(string)
		if !ok || !IsNormalizedString(ps) || !IsValidHash(ps) {
			return nil, fmt.Errorf("invalid prev hash %v", p)
		}
		prev[i] = ps
	}
	if len(prev) == 2 && prev[0] == prev[1] {
		return nil, errors.New("prev must not contain duplicate entries")
	}
	return prev, nil
}

func parseLogOptionalFields(m map[string]any, entry *LogEntry) error {
	if agRaw, exists := m["agent"]; exists {
		ag, ok := agRaw.(string)
		if !ok || ag == "" || !IsNormalizedString(ag) {
			return errors.New("agent must be a non-empty normalized string")
		}
		entry.Agent = ag
	}
	if laRaw, exists := m["link-add"]; exists {
		la, err := parseLogLinks(laRaw)
		if err != nil {
			return fmt.Errorf("link-add: %w", err)
		}
		if len(la) == 0 {
			return errors.New("link-add must not be empty when present")
		}
		entry.LinkAdd = la
	}
	if lrRaw, exists := m["link-remove"]; exists {
		lr, err := parseLogLinks(lrRaw)
		if err != nil {
			return fmt.Errorf("link-remove: %w", err)
		}
		if len(lr) == 0 {
			return errors.New("link-remove must not be empty when present")
		}
		entry.LinkRemove = lr
	}
	if sRaw, exists := m["set"]; exists {
		sm, ok := sRaw.(map[string]any)
		if !ok || len(sm) == 0 {
			return errors.New("set must be a non-empty table when present")
		}
		parsedSet, err := parseLogSet(sm)
		if err != nil {
			return fmt.Errorf("set: %w", err)
		}
		entry.Set = parsedSet
	}
	return nil
}

func parseLogLinks(raw any) ([]string, error) {
	slice, ok := raw.([]any)
	if !ok {
		return nil, errors.New("must be a list of strings")
	}
	res := make([]string, 0, len(slice))
	prev := ""
	for _, item := range slice {
		s, ok := item.(string)
		if !ok || !IsNormalizedString(s) {
			return nil, fmt.Errorf("invalid link string %v", item)
		}
		if _, err := ParseLinkText(s); err != nil {
			return nil, err
		}
		if prev != "" && s <= prev {
			return nil, fmt.Errorf("links must be sorted and unique (%q after %q)",
				FormatLinkString(s), FormatLinkString(prev))
		}
		prev = s
		res = append(res, s)
	}
	return res, nil
}

// ParseLinkText parses "<type> <id>".
func ParseLinkText(s string) (Link, error) {
	parts := strings.Split(s, " ")
	if len(parts) != 2 || !IsValidLinkType(parts[0]) || !IsValidReqID(parts[1]) {
		return Link{}, fmt.Errorf("invalid link %q", s)
	}
	return Link{Type: parts[0], Target: parts[1]}, nil
}

func parseLogSet(m map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(m))
	for k, v := range m {
		parsed, err := parseLogSetField(k, v)
		if err != nil {
			return nil, err
		}
		out[k] = parsed
	}
	return out, nil
}

func parseLogSetField(k string, v any) (any, error) {
	switch k {
	case "status":
		s, ok := v.(string)
		if !ok || !IsNormalizedString(s) || !IsValidStatus(s) {
			return nil, fmt.Errorf("invalid status %v", v)
		}
		return s, nil
	case "group":
		return parseNameList(v, "group", false)
	case "labels":
		return parseNameList(v, "labels", true)
	case "rationale":
		s, ok := v.(string)
		if !ok || !IsNormalizedString(s) {
			return nil, errors.New("rationale must be a normalized string")
		}
		return s, nil
	case "attachment":
		atts, err := parseAttachments(v, false)
		if err != nil {
			return nil, fmt.Errorf("attachment: %w", err)
		}
		return atts, nil
	default:
		if !IsValidCustomFieldName(k) {
			return nil, fmt.Errorf("unknown key %q in set", k)
		}
		if err := validateRawCustomValue(k, v); err != nil {
			return nil, err
		}
		return v, nil
	}
}

func parseNameList(raw any, field string, requireSorted bool) ([]string, error) {
	sl, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list of strings", field)
	}
	res := make([]string, len(sl))
	prev := ""
	for i, item := range sl {
		s, ok := item.(string)
		if !ok || !IsNormalizedString(s) || !IsValidName(s) {
			return nil, fmt.Errorf("invalid %s entry %v", field, item)
		}
		if requireSorted && prev != "" && s <= prev {
			return nil, fmt.Errorf("%s must be sorted and unique", field)
		}
		prev = s
		res[i] = s
	}
	return res, nil
}

// ValidateLogStructure checks DAG rules:
// - exactly one entry has empty prev
// - no two entries have the same ID
// - every entry stands after the entries it names in prev
// - exactly one entry is not named in prev of any other entry (the head), and it is the last one
// Ref: gqgjqvjgvyjzkgzt, qvvpzgptzkpjzyys, vxtppkhqjmmjnqkp
func ValidateLogStructure(entries []LogEntry) error {
	if len(entries) == 0 {
		return errors.New("log has no entries")
	}
	seen := make(map[string]int, len(entries))
	referenced := make(map[string]bool, len(entries))
	roots := 0
	for i, e := range entries {
		if _, dup := seen[e.ID]; dup {
			return fmt.Errorf("duplicate log entry ID %s", e.ID)
		}
		if len(e.Prev) == 0 {
			roots++
		}
		for _, p := range e.Prev {
			if _, ok := seen[p]; !ok {
				return fmt.Errorf("log entry %s references missing or later predecessor %s", e.ID, p)
			}
			referenced[p] = true
		}
		seen[e.ID] = i
	}
	if roots != 1 {
		return fmt.Errorf("expected exactly 1 root entry (empty prev), found %d", roots)
	}
	heads := 0
	lastHeadIdx := -1
	for i, e := range entries {
		if !referenced[e.ID] {
			heads++
			lastHeadIdx = i
		}
	}
	if heads != 1 {
		return fmt.Errorf("expected exactly 1 head entry, found %d", heads)
	}
	if lastHeadIdx != len(entries)-1 {
		return errors.New("head entry is not the last entry in log.toml")
	}
	return nil
}

// EntriesUpTo returns the entry head and all its predecessors, the log as it was when head was its
// newest entry. A merge adds the entries of the other side after those of the first predecessor,
// so visiting the predecessors in their order restores the order of that time, whatever has been
// merged since (whmwzxxrvzjxrgqk:8d9a97bfb998a2306beb2c8392705f70f485cf2151368b4bff1254eba580aba3).
func EntriesUpTo(entries []LogEntry, head string) []LogEntry {
	byID := make(map[string]LogEntry, len(entries))
	for _, e := range entries {
		byID[e.ID] = e
	}
	var out []LogEntry
	seen := make(map[string]bool, len(entries))
	var visit func(id string)
	visit = func(id string) {
		e, ok := byID[id]
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		for _, p := range e.Prev {
			visit(p)
		}
		out = append(out, e)
	}
	visit(head)
	return out
}

// ReplayedState holds the non-content state + version + modified date after replaying up to a log entry.
type ReplayedState struct {
	Version     string
	Date        time.Time
	Status      string
	Group       []string
	Labels      []string
	Rationale   string
	Attachments []Attachment
	Links       []Link
	Custom      map[string]any
}

// ReplayLog replays a structurally valid log up to targetEntryID (or the head if targetEntryID == "").
// Ref: phxqwxgntpkqrtnz, gvhnzxxrhgphpmsp, wssrjrtjrpyykwmp
func ReplayLog(entries []LogEntry, targetEntryID string) (*ReplayedState, error) {
	if len(entries) == 0 {
		return nil, errors.New("empty log")
	}
	byID := make(map[string]int, len(entries))
	for i, e := range entries {
		byID[e.ID] = i
	}
	if targetEntryID == "" {
		targetEntryID = entries[len(entries)-1].ID
	}
	if _, ok := byID[targetEntryID]; !ok {
		return nil, fmt.Errorf("log entry %s not found", targetEntryID)
	}

	// Build chain along first-prev from targetEntryID back to root, verifying all entries along the way.
	// Note: For full log check (all entries including non-first-parent branches), use ReplayAllEntries.
	states, err := ReplayAllEntries(entries)
	if err != nil {
		return nil, err
	}
	return states[targetEntryID], nil
}

// ReplayAllEntries replays every entry in the log (in file order, which is topological order)
// and returns the resulting state map by entry ID.
func ReplayAllEntries(entries []LogEntry) (map[string]*ReplayedState, error) {
	states := make(map[string]*ReplayedState, len(entries))
	for _, e := range entries {
		st, err := replayLogEntry(states, e)
		if err != nil {
			return nil, err
		}
		states[e.ID] = st
	}
	return states, nil
}

func replayLogEntry(states map[string]*ReplayedState, e LogEntry) (*ReplayedState, error) {
	var st *ReplayedState
	if len(e.Prev) == 0 {
		st = &ReplayedState{Custom: map[string]any{}}
	} else {
		prevSt, ok := states[e.Prev[0]]
		if !ok {
			return nil, fmt.Errorf("predecessor %s not replayed yet", e.Prev[0])
		}
		st = cloneReplayedState(prevSt)
	}

	applyLogSetToState(st, e.Set)
	if err := applyLogLinksToState(st, e); err != nil {
		return nil, err
	}
	st.Version = e.Version
	st.Date = e.Date

	if len(e.Prev) == 0 {
		if err := validateRootLogEntry(e, st); err != nil {
			return nil, err
		}
	}
	return st, nil
}

func applyLogSetToState(st *ReplayedState, set map[string]any) {
	for k, v := range set {
		switch k {
		case "status":
			st.Status = v.(string)
		case "group":
			st.Group = append([]string(nil), v.([]string)...)
		case "labels":
			st.Labels = append([]string(nil), v.([]string)...)
		case "rationale":
			st.Rationale = v.(string)
		case "attachment":
			atts := v.([]Attachment)
			if len(atts) == 0 {
				st.Attachments = nil
			} else {
				st.Attachments = append([]Attachment(nil), atts...)
			}
		default:
			if st.Custom == nil {
				st.Custom = map[string]any{}
			}
			st.Custom[k] = v
		}
	}
}

func applyLogLinksToState(st *ReplayedState, e LogEntry) error {
	linkSet := make(map[Link]bool, len(st.Links))
	for _, l := range st.Links {
		linkSet[l] = true
	}
	for _, ls := range e.LinkRemove {
		l, err := ParseLinkText(ls)
		if err != nil {
			return err
		}
		if !linkSet[l] {
			return fmt.Errorf("entry %s removes non-existent link %s", e.ID, FormatLinkString(ls))
		}
		delete(linkSet, l)
	}
	for _, ls := range e.LinkAdd {
		l, err := ParseLinkText(ls)
		if err != nil {
			return err
		}
		if linkSet[l] {
			return fmt.Errorf("entry %s adds existing link %s", e.ID, FormatLinkString(ls))
		}
		linkSet[l] = true
	}
	st.Links = make([]Link, 0, len(linkSet))
	for l := range linkSet {
		st.Links = append(st.Links, l)
	}
	SortLinks(st.Links)
	return nil
}

func validateRootLogEntry(e LogEntry, st *ReplayedState) error {
	if st.Status == "" {
		return fmt.Errorf("first entry %s did not set status", e.ID)
	}
	for _, reqKey := range []string{"group", "labels", "rationale"} {
		if _, ok := e.Set[reqKey]; !ok {
			return fmt.Errorf("first entry %s did not set %s", e.ID, reqKey)
		}
	}
	return nil
}

func cloneReplayedState(st *ReplayedState) *ReplayedState {
	cp := &ReplayedState{
		Version:   st.Version,
		Date:      st.Date,
		Status:    st.Status,
		Rationale: st.Rationale,
	}
	if len(st.Group) > 0 {
		cp.Group = append([]string(nil), st.Group...)
	}
	if len(st.Labels) > 0 {
		cp.Labels = append([]string(nil), st.Labels...)
	}
	if len(st.Attachments) > 0 {
		cp.Attachments = append([]Attachment(nil), st.Attachments...)
	}
	if len(st.Links) > 0 {
		cp.Links = append([]Link(nil), st.Links...)
	}
	if len(st.Custom) > 0 {
		cp.Custom = make(map[string]any, len(st.Custom))
		for k, v := range st.Custom {
			cp.Custom[k] = v
		}
	}
	return cp
}

// StatesMatchRequirement checks if a ReplayedState matches a Requirement's current state.
func StatesMatchRequirement(st *ReplayedState, req *Requirement, reqVersion string) error {
	if st.Version != reqVersion {
		return fmt.Errorf("version mismatch: log head has %s, requirement.toml content has %s", st.Version, reqVersion)
	}
	if st.Status != req.Status {
		return fmt.Errorf("status mismatch: log has %q, requirement.toml has %q", st.Status, req.Status)
	}
	if !EqualStringSlice(st.Group, req.Group) {
		return fmt.Errorf("group mismatch: log has %v, requirement.toml has %v", st.Group, req.Group)
	}
	if !EqualStringSlice(st.Labels, req.Labels) {
		return fmt.Errorf("labels mismatch: log has %v, requirement.toml has %v", st.Labels, req.Labels)
	}
	if st.Rationale != req.Rationale {
		return fmt.Errorf("rationale mismatch")
	}
	if len(st.Attachments) != len(req.Attachments) {
		return fmt.Errorf("attachments count mismatch: log has %d, requirement.toml has %d", len(st.Attachments), len(req.Attachments))
	}
	for i := range st.Attachments {
		if st.Attachments[i] != req.Attachments[i] {
			return fmt.Errorf("attachment mismatch at index %d", i)
		}
	}
	reqLinks := append([]Link(nil), req.Links...)
	SortLinks(reqLinks)
	if len(st.Links) != len(reqLinks) {
		return fmt.Errorf("links count mismatch: log has %d, requirement.toml has %d", len(st.Links), len(reqLinks))
	}
	for i := range st.Links {
		if st.Links[i] != reqLinks[i] {
			return fmt.Errorf("link mismatch: log has %s, requirement.toml has %s",
				FormatLinkText(st.Links[i].Type, st.Links[i].Target),
				FormatLinkText(reqLinks[i].Type, reqLinks[i].Target))
		}
	}
	if len(st.Custom) != len(req.Custom) {
		return fmt.Errorf("custom fields count mismatch: log has %d, requirement.toml has %d", len(st.Custom), len(req.Custom))
	}
	for k, v := range st.Custom {
		rv, ok := req.Custom[k]
		if !ok || rv != v {
			return fmt.Errorf("custom field %q mismatch: log has %v, requirement.toml has %v", k, v, rv)
		}
	}
	return nil
}

// FormatLogTOML serializes log entries to log.toml matching testdata/examples/log.toml.
func FormatLogTOML(entries []LogEntry) []byte {
	var buf bytes.Buffer
	for i, e := range entries {
		if i > 0 {
			buf.WriteByte('\n')
		}
		writeLogEntryTOML(&buf, e)
	}
	return buf.Bytes()
}

func writeLogEntryTOML(buf *bytes.Buffer, e LogEntry) {
	buf.WriteString("[[entry]]\n")
	fmt.Fprintf(buf, "id = %s\n", tomlQuoteString(e.ID))
	fmt.Fprintf(buf, "prev = %s\n", formatTOMLStringSlice(e.Prev))
	fmt.Fprintf(buf, "version = %s\n", tomlQuoteString(e.Version))
	fmt.Fprintf(buf, "date = %s\n", FormatUTCDate(e.Date))
	fmt.Fprintf(buf, "author = %s\n", tomlQuoteString(e.Author))
	if e.Agent != "" {
		fmt.Fprintf(buf, "agent = %s\n", tomlQuoteString(e.Agent))
	}
	fmt.Fprintf(buf, "message = %s\n", tomlQuoteString(e.Message))
	if len(e.LinkAdd) > 0 {
		la := append([]string(nil), e.LinkAdd...)
		sort.Strings(la)
		fmt.Fprintf(buf, "link-add = %s\n", formatTOMLStringSlice(la))
	}
	if len(e.LinkRemove) > 0 {
		lr := append([]string(nil), e.LinkRemove...)
		sort.Strings(lr)
		fmt.Fprintf(buf, "link-remove = %s\n", formatTOMLStringSlice(lr))
	}
	if len(e.Set) > 0 {
		writeLogSetTOML(buf, e.Set)
	}
}

func writeLogSetTOML(buf *bytes.Buffer, set map[string]any) {
	buf.WriteString("\n[entry.set]\n")
	order := []string{"status", "group", "labels", "rationale"}
	written := map[string]bool{}
	for _, k := range order {
		if v, ok := set[k]; ok {
			fmt.Fprintf(buf, "%s = %s\n", k, formatTOMLValue(v))
			written[k] = true
		}
	}
	var rest []string
	for k := range set {
		if !written[k] && k != "attachment" {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		fmt.Fprintf(buf, "%s = %s\n", k, formatTOMLValue(set[k]))
	}
	if aRaw, ok := set["attachment"]; ok {
		writeLogSetAttachmentsTOML(buf, aRaw.([]Attachment))
	}
}

func writeLogSetAttachmentsTOML(buf *bytes.Buffer, atts []Attachment) {
	if len(atts) == 0 {
		buf.WriteString("attachment = []\n")
		return
	}
	sorted := append([]Attachment(nil), atts...)
	SortAttachments(sorted)
	for _, a := range sorted {
		buf.WriteString("\n[[entry.set.attachment]]\n")
		fmt.Fprintf(buf, "name = %s\n", tomlQuoteString(a.Name))
		fmt.Fprintf(buf, "type = %s\n", tomlQuoteString(a.Type))
		fmt.Fprintf(buf, "hash = %s\n", tomlQuoteString(a.Hash))
		fmt.Fprintf(buf, "description = %s\n", tomlQuoteString(a.Description))
	}
}
