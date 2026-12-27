package meja

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/husniadil/olympus/backend"
)

// §2.10 One session has one client lock, whichever spelling of the socket it is
// reached by: two follows holding a lock each would both find it vacant.
func TestTheClientLockIsOneAcrossSpellings(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	held, err := New(WithSocketPath(filepath.Join(dir, "m.sock"))).lockClient(ctx, "one", clientLockWait)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()
	if _, err := New(WithSocketPath(filepath.Join(link, "m.sock"))).lockClient(ctx, "one", 20*time.Millisecond); backend.CodeOf(err) != backend.CodeConflict {
		t.Errorf("the lock taken through another spelling reports %v, want CONFLICT", err)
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
