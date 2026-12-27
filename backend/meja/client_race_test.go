package meja_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/husniadil/olympus/backend"
	"github.com/husniadil/olympus/backend/meja"
	"github.com/husniadil/olympus/internal/privatedir"
)

// §2.10 Injections into ONE session that overlap all land. The engine's write
// lock hides an overlap, and a caller may opt out of it (§11.1), so the backend
// is driven directly here, through a handle per writer.
func TestOverlappingInjectionsIntoOneSessionAllLand(t *testing.T) {
	requireMeja(t)
	b, socket := newBackend(t)
	ctx := context.Background()
	if _, err := b.Create(ctx, backend.CreateSpec{Name: "one", Dir: t.TempDir(), Cols: 80, Rows: 24, Command: []string{"cat"}}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	const writers, rounds = 8, 10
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

// §2.10 A follow that starts or ends does not drop an injection in flight,
// because input does not go through the client a follow is.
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
	const rounds = 100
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

// §11.1 A lock directory Olympus refuses fails the writes that need it, never a
// read, so following still works.
func TestAFollowNeedsNoLockDirectory(t *testing.T) {
	requireMeja(t)
	b, _ := newBackend(t)
	ctx := context.Background()
	if _, err := b.Create(ctx, backend.CreateSpec{Name: "one", Dir: t.TempDir(), Cols: 80, Rows: 24, Command: []string{"cat"}}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, fmt.Sprintf("olympus-locks-%d", os.Getuid())), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	if err := privatedir.Ensure(filepath.Join(tmp, fmt.Sprintf("olympus-locks-%d", os.Getuid())), "lock directory"); err == nil {
		t.Fatal("the lock directory was not refused")
	}
	stream, err := b.Follow(ctx, "one")
	if err != nil {
		t.Fatalf("Follow: %v", err)
	}
	if _, err := stream.Read(make([]byte, 1)); err != nil {
		t.Errorf("the stream carries nothing: %v", err)
	}
	_ = stream.Close()
}
