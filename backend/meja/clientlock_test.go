package meja

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/husniadil/olympus/backend"
)

// §2.10 Two injections into one session never overlap, whichever handle and
// whichever spelling of the socket they come through: one that borrows the
// other's transient client loses its command when that client is torn down.
func TestInjectionsIntoOneSessionRunInTurn(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	var running, overlaps atomic.Int32
	var wg sync.WaitGroup
	for _, d := range []string{dir, link, dir, link} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := New(WithSocketPath(filepath.Join(d, "m.sock")))
			err := m.withClient(context.Background(), "one", func() error {
				if running.Add(1) > 1 {
					overlaps.Add(1)
				}
				time.Sleep(20 * time.Millisecond)
				running.Add(-1)
				return nil
			})
			if err != nil {
				t.Errorf("withClient: %v", err)
			}
		}()
	}
	wg.Wait()
	if n := overlaps.Load(); n > 0 {
		t.Errorf("%d injections ran while another held the session's client", n)
	}
}

// A caller that gives up waiting for the client says CONFLICT, and its abandoned
// wait does not keep the lock from the next caller once the holder is done.
func TestAnAbandonedClientWaitDoesNotKeepTheLock(t *testing.T) {
	m := New(WithSocketPath(filepath.Join(t.TempDir(), "m.sock")))
	ctx := context.Background()
	held, err := m.lockClient(ctx, "one", clientLockWait)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.lockClient(ctx, "one", 20*time.Millisecond); backend.CodeOf(err) != backend.CodeConflict {
		t.Errorf("a wait that ran out reports %v, want CONFLICT", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.lockClient(cancelled, "one", clientLockWait); backend.CodeOf(err) != backend.CodeTimeout {
		t.Errorf("a cancelled wait reports %v, want TIMEOUT", err)
	}
	held.release()
	next, err := m.lockClient(ctx, "one", clientLockWait)
	if err != nil {
		t.Fatalf("the lock was not passed on: %v", err)
	}
	next.release()
}
