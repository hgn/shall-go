//go:build windows

package cli

import (
	"io"
	"os"
	"testing"
)

func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	t.Skip("PTY not available on Windows")
	return nil, nil
}

func closeIgnoreErr(c io.Closer) {
	//nolint:errcheck // best-effort close in test helper (may already be closed)
	_ = c.Close()
}

func appendSafeBuffer(buf *safeBuffer, data []byte) {
	//nolint:errcheck // bytes.Buffer.Write never fails
	_, _ = buf.Write(data)
}
