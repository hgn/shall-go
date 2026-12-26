package core

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	SpecVersion = "0.1"
	MaxSafeInt  = (int64(1) << 53) - 1
	MinSafeInt  = -MaxSafeInt
)

var (
	reName         = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	reSnapshotName = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)
	reUUIDv4       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	reHash         = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reCommit       = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	// RFC 6838 restricted-name: lowercase, no parameters.
	// type-name "/" subtype-name where each starts with [a-z0-9] and has up to 127 chars of [a-z0-9!#$&^_.+-].
	reMediaType = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]{0,126}/[a-z0-9][a-z0-9!#$&^_.+-]{0,126}$`)
)

// ExtensionMediaTypes maps lowercase file extensions (without dot) to media types.
// Ref: 51a04b27-6a15-4cfd-bb28-f1446a3d3b1a
var ExtensionMediaTypes = map[string]string{
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"webp": "image/webp",
	"svg":  "image/svg+xml",
	"pdf":  "application/pdf",
	"txt":  "text/plain",
	"md":   "text/markdown",
	"csv":  "text/csv",
	"html": "text/html",
	"json": "application/json",
	"mp4":  "video/mp4",
	"webm": "video/webm",
	"mp3":  "audio/mpeg",
	"wav":  "audio/wav",
	"xml":  "application/xml",
	"zip":  "application/zip",
}

// MediaTypeFromFilename returns the media type for a filename based on its extension.
func MediaTypeFromFilename(filename string) (string, error) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	if ext == "" {
		return "", fmt.Errorf("cannot determine media type from filename %q: no extension", filename)
	}
	mt, ok := ExtensionMediaTypes[ext]
	if !ok {
		return "", fmt.Errorf("unknown media type for extension %q", ext)
	}
	return mt, nil
}

// DeriveAttachmentName derives a valid attachment name from a file path.
// Ref: ce286fb2-517d-49ff-83a1-2cad8303bfef
func DeriveAttachmentName(filename string) (string, error) {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = strings.ToLower(stem)

	var b strings.Builder
	inHyphen := false
	for _, r := range stem {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			inHyphen = false
		} else {
			if b.Len() > 0 && !inHyphen {
				b.WriteByte('-')
				inHyphen = true
			}
		}
	}
	name := strings.TrimRight(b.String(), "-")
	if !IsValidName(name) {
		return "", fmt.Errorf("cannot derive valid attachment name from %q", filename)
	}
	return name, nil
}

// NewUUIDv4 generates a random UUID version 4 in lowercase with hyphens.
// Ref: b246bfe4-0c4e-469c-ab4c-6fce290620bd
func NewUUIDv4() (string, error) {
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return "", err
	}
	u[6] = (u[6] & 0x0f) | 0x40 // version 4
	u[8] = (u[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		u[0:4], u[4:6], u[6:8], u[8:10], u[10:16]), nil
}

func IsValidUUID(s string) bool         { return reUUIDv4.MatchString(s) }
func IsValidHash(s string) bool         { return reHash.MatchString(s) }
func IsValidCommit(s string) bool       { return reCommit.MatchString(s) }
func IsValidName(s string) bool         { return reName.MatchString(s) }
func IsValidSnapshotName(s string) bool { return reSnapshotName.MatchString(s) }
func IsValidMediaType(s string) bool    { return reMediaType.MatchString(s) }

func IsValidCustomFieldName(s string) bool {
	if !strings.HasPrefix(s, "x-") {
		return false
	}
	return IsValidName(strings.TrimPrefix(s, "x-"))
}

// NormalizeString converts s to NFC, replaces CRLF and CR with LF,
// strips leading and trailing Unicode White_Space, and rejects control
// characters other than LF and TAB.
// Ref: beff216a-ce66-4dfe-904c-93f233c548c4, 7d0685c7-f306-4c74-a09d-42f0fdf27559
func NormalizeString(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", errors.New("string is not valid UTF-8")
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = norm.NFC.String(s)
	s = strings.TrimFunc(s, func(r rune) bool {
		return unicode.Is(unicode.White_Space, r)
	})
	for _, r := range s {
		if r == '\n' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return "", fmt.Errorf("string contains disallowed control character U+%04X", r)
		}
	}
	return s, nil
}

// IsNormalizedString returns true if s is already normalized and has no disallowed control chars.
// Ref: 4592e918-d8bc-4a8d-a00e-781bb5715d42
func IsNormalizedString(s string) bool {
	n, err := NormalizeString(s)
	if err != nil {
		return false
	}
	return n == s
}

// IsBinaryData returns true if data is not valid UTF-8 or contains control characters
// other than LF, CR and TAB.
// Ref: 4c258b43-893c-4b86-9c05-0b767b50715c
func IsBinaryData(data []byte) bool {
	if !utf8.Valid(data) {
		return true
	}
	for _, r := range string(data) {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// SHA256Bytes returns the SHA-256 hex digest (64 lowercase hex digits) of b.
func SHA256Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// CanonicalJSON encodes v according to RFC 8785 (JCS) for Shall's allowed value types:
// strings, booleans, integers in [-(2^53-1), 2^53-1], lists, and tables (map[string]any).
// time.Time values are encoded as UTC RFC3339 whole-second strings (2026-12-25T18:00:00Z).
// Ref: 395fcda1-65e1-477c-a6e3-2f3b0cdbc65b, 19ca5469-97dc-410b-bf84-4afba6710853
func CanonicalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeCanonical(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// HashValue computes the SHA-256 of the RFC 8785 canonical JSON of v.
func HashValue(v any) (string, error) {
	b, err := CanonicalJSON(v)
	if err != nil {
		return "", err
	}
	return SHA256Bytes(b), nil
}

func writeCanonical(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case string:
		writeCanonicalString(buf, x)
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case int:
		return writeCanonicalInt(buf, int64(x))
	case int64:
		return writeCanonicalInt(buf, x)
	case time.Time:
		writeCanonicalString(buf, FormatUTCDate(x))
	case []string:
		buf.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeCanonicalString(buf, item)
		}
		buf.WriteByte(']')
	case []any:
		buf.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonical(buf, item); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			return lessUTF16(keys[i], keys[j])
		})
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeCanonicalString(buf, k)
			buf.WriteByte(':')
			if err := writeCanonical(buf, x[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("unsupported value type %T for canonical JSON", v)
	}
	return nil
}

func writeCanonicalInt(buf *bytes.Buffer, n int64) error {
	if n < MinSafeInt || n > MaxSafeInt {
		return fmt.Errorf("integer %d out of safe range [%d, %d]", n, MinSafeInt, MaxSafeInt)
	}
	buf.WriteString(strconv.FormatInt(n, 10))
	return nil
}

func writeCanonicalString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r >= 0 && r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

// lessUTF16 compares two strings in UTF-16 code unit order per RFC 8785 Section 3.2.3.
func lessUTF16(a, b string) bool {
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

// FormatUTCDate formats a time in UTC with whole seconds: 2026-12-25T18:00:00Z.
func FormatUTCDate(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
}

// FormatTextDate formats a time for text output: 2026-12-26 12:05Z.
// Ref: fbb8e897-bd81-4ee2-81d6-6d7f7d05d82f
func FormatTextDate(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04Z")
}

// IsValidUTCWholeSecond checks that a TOML datetime is UTC with whole seconds.
func IsValidUTCWholeSecond(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	_, off := t.Zone()
	if off != 0 {
		return false
	}
	if t.Location().String() != "UTC" && t.Location().String() != "" {
		// Reject local-datetime or non-UTC zones even if system happens to be UTC
		return false
	}
	return t.Nanosecond() == 0
}
