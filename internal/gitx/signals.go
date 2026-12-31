package gitx

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
)

// ErrInterrupted is returned when a write operation is interrupted by SIGINT or SIGTERM.
var ErrInterrupted = errors.New("interrupted by signal")

var (
	// sigMu decides for every signal whether it ends the program: a guard and the end of the
	// program exclude each other.
	sigMu          sync.Mutex
	sigGuardCount  int
	sigPrompt      chan<- os.Signal
	sigInterrupted atomic.Bool

	sigOnce    sync.Once
	sigHandled atomic.Bool
	sigSettle  = make(chan chan struct{})
	sigIgnored bool
)

// HandleSignals takes over SIGINT and SIGTERM for the rest of the life of the program. Without a
// guard, they end it as they would by default. Call it before anything else.
//
// The handler must be there before the first change: a signal that nobody wants makes the Go
// runtime end the program from one thread while the others still run, so that a change begun
// in that moment was left half written.
func HandleSignals() {
	sigOnce.Do(func() {
		// a signal that is ignored at the start, as under nohup, stays ignored
		var wanted []os.Signal
		for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
			if !signal.Ignored(s) {
				wanted = append(wanted, s)
			}
		}
		sigIgnored = signal.Ignored(os.Interrupt)
		signals := make(chan os.Signal, 4)
		if len(wanted) > 0 { // Notify without signals means all of them
			signal.Notify(signals, wanted...)
		}
		go handleSignals(signals)
		sigHandled.Store(true)
	})
}

func handleSignals(signals <-chan os.Signal) {
	for {
		select {
		case s := <-signals:
			handleSignal(s)
		case done := <-sigSettle:
			for len(signals) > 0 {
				handleSignal(<-signals)
			}
			close(done)
		}
	}
}

func handleSignal(s os.Signal) {
	sigMu.Lock()
	defer sigMu.Unlock()
	prompted := s == os.Interrupt && sigPrompt != nil
	if prompted {
		select {
		case sigPrompt <- s:
		default:
		}
	}
	switch {
	case sigGuardCount > 0:
		sigInterrupted.Store(true)
	case !prompted:
		endBySignal(s) // does not return, so no guard can begin any more
	}
}

// SettleSignals returns when every signal that has arrived so far has had its effect.
func SettleSignals() {
	if !sigHandled.Load() {
		return
	}
	// signal.Stop returns when all signals that the runtime has accepted are in their channels
	probe := make(chan os.Signal, 1)
	signal.Notify(probe, probeSignal)
	signal.Stop(probe)
	done := make(chan struct{})
	sigSettle <- done
	<-done
}

// GuardSignals keeps SIGINT and SIGTERM from ending the program for the duration of a critical
// write section, so the process can cleanly finish atomic Git operations or roll back changes
// instead of terminating mid-write and leaving dirty Shall files or index.lock behind.
// A signal that arrived before ends the program here, before anything is changed.
// Call the returned release function via defer.
// Ref: gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func GuardSignals() func() {
	HandleSignals()
	SettleSignals()
	sigMu.Lock()
	if sigGuardCount == 0 {
		sigInterrupted.Store(false)
	}
	sigGuardCount++
	sigMu.Unlock()

	return sync.OnceFunc(func() {
		// a signal from within the guard must not end the program after it
		SettleSignals()
		sigMu.Lock()
		defer sigMu.Unlock()
		sigGuardCount--
	})
}

// PromptSignals sends SIGINT to prompt instead of ending the program, so that Ctrl-C can answer a
// question. SIGTERM keeps its effect. Call the returned function when no question is left.
func PromptSignals(prompt chan<- os.Signal) func() {
	HandleSignals()
	if sigIgnored {
		// Ctrl-C answers a question even in a program that was started with SIGINT ignored
		signal.Notify(prompt, os.Interrupt)
		return func() { signal.Stop(prompt) }
	}
	sigMu.Lock()
	sigPrompt = prompt
	sigMu.Unlock()
	return func() {
		SettleSignals() // a Ctrl-C that answered must not end the program now
		sigMu.Lock()
		defer sigMu.Unlock()
		sigPrompt = nil
	}
}

// IsInterrupted reports whether SIGINT or SIGTERM was received during the active signal guard.
func IsInterrupted() bool {
	return sigInterrupted.Load()
}
