package meja

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/creack/pty"

	"github.com/husniadil/olympus/backend"
)

// Follow streams a session's output as it is produced.
//
// meja has no output tap — no pipe-pane, no streaming command — but it does not
// need one: a client IS the tap. Everything the session renders is written to
// every attached client, so a headless client of our own, whose PTY we hand
// back, is a faithful copy of the stream rather than a reconstruction of it.
//
// What arrives is the RENDERED stream, escape sequences and all, which is the
// same shape zmx's follow delivers (§5.6). Polling a capture instead would be a
// different thing under the same name: it drops whatever is overwritten between
// two reads, and a follow that silently loses output is worse than none.
//
// The client is sized to the session's current geometry so that following
// cannot reshape the session — see attachTransient. It does end any client
// already on the session, a person's included: meja keeps one (§8.4).
func (m *Meja) Follow(ctx context.Context, target string) (io.ReadCloser, error) {
	// Probed first, so following nothing is not-found rather than a stream that
	// simply never produces anything (§10).
	if state := m.Probe(ctx, target); state != backend.StatePresent {
		if state == backend.StateAbsent {
			return nil, backend.Errorf(backend.CodeSessionNotFound, "no session %s", target)
		}
		return nil, backend.Errorf(backend.CodeBackendUnavailable, "cannot reach meja to follow %s", target)
	}

	// Held until the client is the session's current one, so it neither takes
	// the session over from an injection's transient client nor is taken over
	// by one (§2.10).
	//
	// A lock directory that is refused fails the writes that need it, never a
	// read (§11.1), so a follow goes on without the lock there. No injection
	// holds it either.
	lock, err := m.lockClient(ctx, target, clientLockWait)
	switch {
	case err == nil:
		defer lock.release()
	case backend.CodeOf(err) != backend.CodeUnexpected:
		return nil, err
	}

	cols, rows := m.paneSize(ctx, target)
	cmd := exec.CommandContext(ctx, "meja", append(m.addressing(), "attach", "-t", target)...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	// A cancelled context ends the client as Close does.
	cmd.Cancel = func() error { return m.dismiss(target, cmd) }
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows + 1)})
	if err != nil {
		return nil, backend.Wrapf(backend.CodeBackendUnavailable, err, "following %s", target)
	}
	m.awaitClient(ctx, target)
	return &followClient{pty: f, cmd: cmd, dismiss: func() { _ = m.dismiss(target, cmd) }}, nil
}

// awaitClient waits for the session to have a client, up to clientWait.
//
// It asks with an input command that can deliver nothing, a paste of a buffer
// that does not exist: refused for want of a client until one is attached, and
// for want of the buffer after. A meja that needs no client answers the second
// at once. A client that never comes is left for the stream to report.
func (m *Meja) awaitClient(ctx context.Context, target string) {
	name := fmt.Sprintf("olympus-%d-%d", os.Getpid(), buffers.Add(1))
	deadline := time.Now().Add(clientWait)
	for time.Now().Before(deadline) {
		if _, err := m.run(ctx, nil, "paste-buffer", "-b", name, "-t", target); !needsClient(err) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(clientRetry):
		}
	}
}

// dismiss kills a follow's client while no injection is using it. One that
// holds the lock past clientLeaveWait does not keep the client alive.
func (m *Meja) dismiss(target string, cmd *exec.Cmd) error {
	if lock, err := m.lockClient(context.Background(), target, clientLeaveWait); err == nil {
		defer lock.release()
	}
	return cmd.Process.Kill()
}

// A followClient is the tap and the client that produces it, closed together.
//
// Both are needed: closing only the PTY leaves a client attached, and a leaked
// one stays the session's client after its follow ended.
type followClient struct {
	pty     *os.File
	cmd     *exec.Cmd
	dismiss func()
}

func (f *followClient) Read(p []byte) (int, error) { return f.pty.Read(p) }

func (f *followClient) Close() error {
	// Killed before its PTY closes: closing that ends the client too, and only
	// dismiss waits for an injection using it.
	f.dismiss()
	err := f.pty.Close()
	_, _ = f.cmd.Process.Wait()
	return err
}
