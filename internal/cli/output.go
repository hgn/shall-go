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
// Ref: hmmpnxmrgpwgqszm
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// ErrorOutput is the JSON error payload for exit code 2.
// Ref: htrmwhmhkhzyqtsp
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

// unwrapOSFile extracts the underlying *os.File from w, unwrapping any io.Writer
// wrapper implementing Unwrap() io.Writer (such as errWriter in App.Run).
func unwrapOSFile(w any) (*os.File, bool) {
	for w != nil {
		if f, ok := w.(*os.File); ok {
			return f, true
		}
		if u, ok := w.(interface{ Unwrap() io.Writer }); ok {
			next := u.Unwrap()
			if next == w {
				return nil, false
			}
			w = next
			continue
		}
		return nil, false
	}
	return nil, false
}

// IsTerminal returns true if w is (or wraps) an *os.File connected to a TTY on Linux.
func IsTerminal(w any) bool {
	f, ok := unwrapOSFile(w)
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
// Ref: wznkqkrvtppygmwn
func TerminalWidth(w any) int {
	f, ok := unwrapOSFile(w)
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
// Ref: ryktsxtxpnhwhphz, xghmmtpkvgghnsxs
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
// Ref: xsyxyyvppgqvptzm, ynkspzjtvrnwqkkk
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
	outf(w, "Sync needed (%s): run shall sync.\n", strings.Join(parts, ", "))
}

// outf writes formatted output to w. Write errors on App.Stdout are captured by errWriter in App.Run.
func outf(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// outln writes a line to w. Write errors on App.Stdout are captured by errWriter in App.Run.
func outln(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		return
	}
}

// PrintFindingsText prints errors and notices in concise human-readable text.
func PrintFindingsText(w io.Writer, errors, notices []repo.Finding) {
	for _, e := range errors {
		if len(e.IDs) > 0 {
			shortIDs := make([]string, len(e.IDs))
			for i, id := range e.IDs {
				shortIDs[i] = Shorten(id, 8)
			}
			outf(w, "error [%s] (%s): %s\n", e.Code, strings.Join(shortIDs, ", "), e.Message)
		} else {
			outf(w, "error [%s]: %s\n", e.Code, e.Message)
		}
	}
	for _, n := range notices {
		if len(n.IDs) > 0 {
			shortIDs := make([]string, len(n.IDs))
			for i, id := range n.IDs {
				shortIDs[i] = Shorten(id, 8)
			}
			outf(w, "notice [%s] (%s): %s\n", n.Code, strings.Join(shortIDs, ", "), n.Message)
		} else {
			outf(w, "notice [%s]: %s\n", n.Code, n.Message)
		}
	}
}
