package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// WriteJSON writes a single compact JSON object followed by a newline to w.
// Ref: 14465d48-06c0-479f-84e8-15ad84a78ddf
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// ErrorOutput is the JSON error payload for exit code 2.
// Ref: 1a84c141-31fe-47a9-86e8-6cbe709f3c55
type ErrorOutput struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Message string         `json:"message"`
	Errors  []repo.Finding `json:"errors,omitempty"`
}

// CommandError carries an error message and optional integrity check findings.
type CommandError struct {
	Message  string
	Findings []repo.Finding
}

func (e *CommandError) Error() string {
	return e.Message
}

func ErrWithFindings(msg string, findings []repo.Finding) *CommandError {
	return &CommandError{Message: msg, Findings: findings}
}

// IsTerminal returns true if w is an *os.File connected to a TTY on Linux.
func IsTerminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	var ws struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	return errno == 0
}

// TerminalWidth returns the terminal width in columns, or 100 if not a terminal.
// Ref: cf53738b-a66e-404c-b5cc-1d0d9e05fcd8
func TerminalWidth(w any) int {
	f, ok := w.(*os.File)
	if !ok {
		return 100
	}
	var ws struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno != 0 || ws.Col == 0 {
		return 100
	}
	return int(ws.Col)
}

// MinUniquePrefixLen computes the shortest prefix length >= minLen such that all values in allValues are distinct.
// Ref: 8e3a9dad-651c-4161-bf99-2dad8fdb23b0, d0144a63-b001-459d-b91c-aadfaf453179
func MinUniquePrefixLen(allValues []string, minLen int) int {
	if len(allValues) <= 1 {
		return minLen
	}
	uniq := make(map[string]bool, len(allValues))
	vals := make([]string, 0, len(allValues))
	maxLen := minLen
	for _, v := range allValues {
		if !uniq[v] {
			uniq[v] = true
			vals = append(vals, v)
			if len(v) > maxLen {
				maxLen = len(v)
			}
		}
	}
	if len(vals) <= 1 {
		return minLen
	}
	sort.Strings(vals)
	need := minLen
	for i := 0; i < len(vals)-1; i++ {
		a, b := vals[i], vals[i+1]
		k := 0
		for k < len(a) && k < len(b) && a[k] == b[k] {
			k++
		}
		if k+1 > need {
			need = k + 1
		}
	}
	if need > maxLen {
		need = maxLen
	}
	return need
}

func Shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// PrintSyncNeededText prints the sync-needed reminder for text output.
// Ref: d9edeeb6-607b-46af-a40e-c1b3986fdaa5, e5396f2a-b85c-4733-b351-dfa12376a9de
func PrintSyncNeededText(w io.Writer, sn *gitx.SyncNeededInfo) {
	if sn == nil || (sn.Unsent == 0 && sn.Unmerged == 0) {
		return
	}
	var parts []string
	if sn.Unsent > 0 {
		parts = append(parts, fmt.Sprintf("%d unsent", sn.Unsent))
	}
	if sn.Unmerged > 0 {
		parts = append(parts, fmt.Sprintf("%d unmerged", sn.Unmerged))
	}
	fmt.Fprintf(w, "Sync needed (%s): run shall sync.\n", strings.Join(parts, ", "))
}

// PrintFindingsText prints errors and notices in concise human-readable text.
func PrintFindingsText(w io.Writer, errors, notices []repo.Finding) {
	for _, e := range errors {
		if len(e.IDs) > 0 {
			shortIDs := make([]string, len(e.IDs))
			for i, id := range e.IDs {
				shortIDs[i] = Shorten(id, 8)
			}
			fmt.Fprintf(w, "error [%s] (%s): %s\n", e.Code, strings.Join(shortIDs, ", "), e.Message)
		} else {
			fmt.Fprintf(w, "error [%s]: %s\n", e.Code, e.Message)
		}
	}
	for _, n := range notices {
		if len(n.IDs) > 0 {
			shortIDs := make([]string, len(n.IDs))
			for i, id := range n.IDs {
				shortIDs[i] = Shorten(id, 8)
			}
			fmt.Fprintf(w, "notice [%s] (%s): %s\n", n.Code, strings.Join(shortIDs, ", "), n.Message)
		} else {
			fmt.Fprintf(w, "notice [%s]: %s\n", n.Code, n.Message)
		}
	}
}
