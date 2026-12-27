package meja_test

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/husniadil/olympus/backend"
	"github.com/husniadil/olympus/backend/meja"
)

// §2.10 Injections into ONE session that overlap do not drop each other's
// commands. Through 0.0.25 meja routes every input command through the
// session's one current client, so an injection that borrowed another's
// transient client lost its command when that client was torn down. The engine's
// write lock hides this, and a caller may opt out of it (§11.1), so the backend
// is driven directly here, through a handle per writer.
//
// The loss needs a teardown to land inside another's command, so the volume is
// what makes this fail reliably without the client lock.
func TestOverlappingInjectionsIntoOneSessionAllLand(t *testing.T) {
	requireMeja(t)
	b, socket := newBackend(t)
	ctx := context.Background()
	if _, err := b.Create(ctx, backend.CreateSpec{Name: "one", Dir: t.TempDir(), Cols: 80, Rows: 24, Command: []string{"cat"}}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	const writers, rounds = 8, 100
	errs := make(chan error, writers*rounds)
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			own := meja.New(meja.WithSocketPath(socket))
			for range rounds {
				errs <- own.Paste(ctx, "one", "x")
			}
		}()
	}
	wg.Wait()
	close(errs)
	lost := 0
	for err := range errs {
		if err != nil {
			lost++
			t.Log(err)
		}
	}
	if lost > 0 {
		t.Errorf("%d of %d overlapping pastes failed", lost, writers*rounds)
	}
}

// §2.10 A follow that starts or ends does not drop an injection in flight. A
// follow's client is the session's current one while it lasts, so an injection
// borrows it, and one that arrives takes the session over from a transient
// client.
func TestAFollowComingAndGoingDropsNoInjection(t *testing.T) {
	requireMeja(t)
	b, socket := newBackend(t)
	ctx := context.Background()
	if _, err := b.Create(ctx, backend.CreateSpec{Name: "one", Dir: t.TempDir(), Cols: 80, Rows: 24, Command: []string{"cat"}}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		own := meja.New(meja.WithSocketPath(socket))
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			// Ended both ways a caller ends one: by closing the stream, and by
			// cancelling the context it was opened with.
			followCtx, cancel := context.WithCancel(ctx)
			stream, err := own.Follow(followCtx, "one")
			if err != nil {
				cancel()
				t.Errorf("Follow: %v", err)
				return
			}
			go func() { _, _ = io.Copy(io.Discard, stream) }()
			time.Sleep(20 * time.Millisecond)
			if i%2 == 0 {
				cancel()
				time.Sleep(5 * time.Millisecond)
			}
			_ = stream.Close()
			cancel()
		}
	}()
	const rounds = 600
	lost := 0
	for range rounds {
		if err := b.Paste(ctx, "one", "x"); err != nil {
			lost++
			t.Log(err)
		}
	}
	close(stop)
	<-stopped
	if lost > 0 {
		t.Errorf("%d of %d pastes failed while a follow came and went", lost, rounds)
	}
}
