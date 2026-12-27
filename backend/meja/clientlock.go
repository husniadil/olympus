package meja

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/husniadil/olympus/backend"
	"github.com/husniadil/olympus/internal/privatedir"
)

// A clientLock makes the follows of one session take turns arriving,
// across processes.
//
// meja keeps one client per session and a follow is a client, so a follow is
// refused where there is one already (§5.6). The lock covers the check and the
// arrival: without it two follows both find the session vacant, and the second
// ends the first (behavior §2.10).
//
// It is apart from the engine's write lock because a follow is a read, which
// must never wait on a writer's whole operation (§11.1). It is advisory: an
// interactive attach and a client Olympus did not start do not take it.
type clientLock struct{ file *os.File }

// clientLockWait bounds the wait. A holder waits up to clientWait for its own
// client, so this outlasts one that is about to give up.
const clientLockWait = 10 * time.Second

func (m *Meja) lockClient(ctx context.Context, target string, wait time.Duration) (*clientLock, error) {
	// The engine's lock directory (engine.LockDir), spelled out so the
	// mechanical layer does not import the engine above it.
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("olympus-locks-%d", os.Getuid()))
	if err := privatedir.Ensure(dir, "lock directory"); err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(m.lockScope() + "\x00" + target))
	path := filepath.Join(dir, "meja-client-"+hex.EncodeToString(digest[:8])+".lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, backend.Wrapf(backend.CodeUnexpected, err, "opening the client lock for %s", target)
	}
	// The kernel wakes a blocked waiter the moment the lock is free. A poll
	// can find it taken again on every try.
	taken := make(chan error, 1)
	go func() {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		for err == syscall.EINTR {
			err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		}
		taken <- err
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case err := <-taken:
		if err != nil {
			file.Close()
			return nil, backend.Wrapf(backend.CodeUnexpected, err, "taking the client lock for %s", target)
		}
		return &clientLock{file: file}, nil
	case <-ctx.Done():
		err = backend.Wrapf(backend.CodeTimeout, ctx.Err(), "waiting for the client of %s", target)
	case <-timer.C:
		err = backend.Errorf(backend.CodeConflict, "other callers kept the client of %s busy for %s", target, wait)
	}
	// Nothing interrupts a blocked flock, so the abandoned wait ends when the
	// lock comes free, and closing the file then passes it on.
	go func() {
		<-taken
		file.Close()
	}()
	return nil, err
}

// release drops the lock. The file stays, as the engine's locks do: removing it
// would race a process that has it open and is about to lock the unlinked inode.
func (l *clientLock) release() {
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
}

// lockScope is the server's one spelling: two paths to one socket take one lock.
func (m *Meja) lockScope() string {
	if m.socketPath == "" {
		return m.Scope()
	}
	abs, err := filepath.Abs(m.socketPath)
	if err != nil {
		return m.socketPath
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		return filepath.Join(dir, filepath.Base(abs))
	}
	return abs
}
