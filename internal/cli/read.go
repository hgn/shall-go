package cli

import (
	"bytes"
	"io"
	"time"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// heldOutput keeps what a command prints until it has released the lock, so that a slow pipe
// never holds it.
type heldOutput struct {
	bytes.Buffer
	to io.Writer
}

// Unwrap lets the terminal be detected behind the buffer.
func (h *heldOutput) Unwrap() io.Writer {
	return h.to
}

// headPatience is how long a reader waits for the files before it reads HEAD instead.
const headPatience = time.Second

// openToRead opens the repository for a command that only reads. No write command changes its
// files until finishReading, so that everything the command reads belongs to one state
// (jzxtntzgyghnssmh:9e675959892781c1796abb0255d5f09ef6954d5b6fd96d3b0027153e10872310). If a write
// command takes long, the state before its change is read from HEAD: it refuses uncommitted
// Shall files, so they were the same.
func (a *App) openToRead() (*repo.Repository, error) {
	// outside of a repository there is nothing to lock, and Open says what is wrong
	top, common, err := gitx.FindRepoRoot(a.WorkDir)
	if err != nil {
		return repo.Open(a.WorkDir)
	}
	lock, readHead := repo.ReadLockOrHead(top, headPatience)
	a.hold(lock)
	if !readHead {
		return repo.Open(a.WorkDir)
	}
	head, err := gitx.HeadCommit(top)
	if err != nil {
		return nil, err
	}
	return repo.OpenAtCommit(top, head, common)
}

// hold keeps the lock and what is printed until finishReading.
func (a *App) hold(lock *repo.Lock) {
	a.reading = lock
	a.output = &heldOutput{to: a.Stdout}
	a.Stdout = a.output
}

// openBetweenWrites loads the repository while no write command changes it, for a command that
// goes on to use the network and must not hold the lock meanwhile.
func (a *App) openBetweenWrites() (*repo.Repository, error) {
	r, err := a.openToRead()
	a.finishReading()
	return r, err
}

func (a *App) finishReading() {
	a.reading.Release()
	a.reading = nil
	if h := a.output; h != nil {
		a.output, a.Stdout = nil, h.to
		//nolint:errcheck // h.to is the errWriter of Run, which keeps the error
		_, _ = h.to.Write(h.Bytes())
	}
}
