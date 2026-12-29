package exit

import (
	"bytes"
	"log"
	"os"
	"sync"
	"testing"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestExit(t *testing.T) {
	var b lockedBuffer
	var exitCode int
	var exitCalls int
	var sig1, sig2 bool

	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetFlags(0)
	log.SetOutput(&b)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	origOsExit := osExit
	osExit = func(code int) {
		exitCode = code
		exitCalls++
	}
	t.Cleanup(func() {
		osExit = origOsExit
		quit = make(chan bool)
		exitOnce = sync.Once{}
	})

	Listen(func(os.Signal) { sig1 = true })
	Listen(func(os.Signal) { sig2 = true })

	// Trigger a concurrent exit via Fatal and Fatalf and wait for both
	// goroutines to finish logging and exiting before inspecting state.
	var done sync.WaitGroup
	done.Go(func() { Fatal("a") })
	done.Go(func() { Fatalf("b") })

	// wait for listeners to return
	Wait()
	done.Wait()

	out := b.String()
	if out != "a\nb\n" && out != "b\na\n" {
		t.Errorf("unexpected log output: got %q, want %q or %q", out, "a\nb\n", "b\na\n")
	}
	if exitCalls != 1 || exitCode != 1 {
		t.Errorf("osExit called %d times with code %d, want 1 time with code 1", exitCalls, exitCode)
	}
	if !sig1 || !sig2 {
		t.Errorf("signal handlers not completed")
	}
}
