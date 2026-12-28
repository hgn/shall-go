package gitx

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// TreeEntry is one entry in a Git tree object.
type TreeEntry struct {
	Mode  string
	Name  string
	OID   string
	IsDir bool
}

// BatchReader wraps a persistent `git --no-replace-objects cat-file --batch` process.
type BatchReader struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	hashLen int // 20 for sha1, 32 for sha256
}

// NewBatchReader starts a persistent `git --no-replace-objects cat-file --batch` process.
func NewBatchReader(gitDir string, sampleHash string) (*BatchReader, error) {
	hashLen := 20
	if len(sampleHash) == 64 {
		hashLen = 32
	}
	cmd := exec.CommandContext(context.Background(), "git", "--no-replace-objects", "cat-file", "--batch")
	cmd.Dir = gitDir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		//nolint:errcheck // best-effort cleanup on pipe setup failure
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &BatchReader{
		cmd:     cmd,
		stdin:   stdin,
		stdout:  bufio.NewReaderSize(stdout, 64*1024),
		hashLen: hashLen,
	}, nil
}

// Close terminates the underlying git process.
func (b *BatchReader) Close() {
	if b == nil {
		return
	}
	//nolint:errcheck // best-effort termination of git cat-file batch subprocess
	_ = b.stdin.Close()
	//nolint:errcheck // best-effort wait for git cat-file batch subprocess
	_ = b.cmd.Wait()
}

// ReadObject fetches a Git object (commit, tree, or blob) by ref/OID.
// Returns os.ErrNotExist if the object is missing.
func (b *BatchReader) ReadObject(spec string) (oid string, objType string, data []byte, err error) {
	if _, err := io.WriteString(b.stdin, spec+"\n"); err != nil {
		return "", "", nil, err
	}
	header, err := b.stdout.ReadString('\n')
	if err != nil {
		return "", "", nil, err
	}
	header = strings.TrimRight(header, "\r\n")
	if strings.HasSuffix(header, " missing") {
		return "", "", nil, os.ErrNotExist
	}
	parts := strings.Split(header, " ")
	if len(parts) != 3 {
		return "", "", nil, fmt.Errorf("unexpected cat-file header %q", header)
	}
	oid = parts[0]
	objType = parts[1]
	size, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", "", nil, err
	}
	data = make([]byte, size)
	if _, err := io.ReadFull(b.stdout, data); err != nil {
		return "", "", nil, err
	}
	// Consume trailing LF
	if _, err := b.stdout.ReadByte(); err != nil {
		return "", "", nil, err
	}
	return oid, objType, data, nil
}

// ReadTree reads and parses a Git tree object into TreeEntry items.
func (b *BatchReader) ReadTree(spec string) ([]TreeEntry, error) {
	_, objType, data, err := b.ReadObject(spec)
	if err != nil {
		return nil, err
	}
	if objType != "tree" {
		return nil, fmt.Errorf("expected tree for %s, got %s", spec, objType)
	}
	return ParseTreeObject(data, b.hashLen)
}

// ParseTreeObject parses Git's binary tree format: "<mode> <name>\0<raw-hash>".
func ParseTreeObject(data []byte, hashLen int) ([]TreeEntry, error) {
	var entries []TreeEntry
	i := 0
	for i < len(data) {
		sp := -1
		for j := i; j < len(data); j++ {
			if data[j] == ' ' {
				sp = j
				break
			}
		}
		if sp < 0 {
			return nil, errors.New("corrupt git tree object: missing space")
		}
		mode := string(data[i:sp])
		nul := -1
		for j := sp + 1; j < len(data); j++ {
			if data[j] == 0 {
				nul = j
				break
			}
		}
		if nul < 0 || nul+1+hashLen > len(data) {
			return nil, errors.New("corrupt git tree object: truncated entry")
		}
		name := string(data[sp+1 : nul])
		oid := hex.EncodeToString(data[nul+1 : nul+1+hashLen])
		entries = append(entries, TreeEntry{
			Mode:  mode,
			Name:  name,
			OID:   oid,
			IsDir: mode == "40000" || mode == "040000",
		})
		i = nul + 1 + hashLen
	}
	return entries, nil
}
