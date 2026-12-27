package meja

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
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
// cannot reshape the session — see attachTransient. meja keeps one client per
// session (§8.4), so a session that has one is refused rather than taken from
// whoever is on it.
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

	if err := m.vacant(ctx, target); err != nil {
		return nil, err
	}

	cols, rows := m.paneSize(ctx, target)
	// Not tied to ctx here: a cancelled context ends the client as Close does,
	// which the exec package's own kill would not (endClient).
	cmd := exec.Command("meja", append(m.addressing(), "attach", "-t", target)...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows + 1)})
	if err != nil {
		return nil, backend.Wrapf(backend.CodeBackendUnavailable, err, "following %s", target)
	}
	c := &followClient{pty: f, cmd: cmd, exited: make(chan struct{}), meja: m, target: target}
	go func() {
		_ = cmd.Wait()
		close(c.exited)
	}()
	c.detach = context.AfterFunc(ctx, c.end)
	m.awaitClient(ctx, target)
	return c, nil
}

// leaving is how long a session may still list a client that just ended.
const leaving = 500 * time.Millisecond

// vacant reports a session that has a client as CONFLICT.
func (m *Meja) vacant(ctx context.Context, target string) error {
	deadline := time.Now().Add(leaving)
	for {
		attached, err := m.attached(ctx, target)
		if err != nil {
			return err
		}
		if !attached {
			return nil
		}
		if time.Now().After(deadline) {
			return backend.Errorf(backend.CodeConflict,
				"session %s has a client attached, and meja keeps one per session, so following it would end that one; screen reads it without a client", target)
		}
		select {
		case <-ctx.Done():
			return backend.Wrapf(backend.CodeTimeout, ctx.Err(), "waiting for the client of %s to leave", target)
		case <-time.After(clientRetry):
		}
	}
}

// listedSession is a row of the table list-sessions prints: ID, NAME, STATUS.
var listedSession = regexp.MustCompile(`^(\d+)\s+(.*?)\s+(attached|detached)$`)

// attached reads whether a session has a client. Only the printed table says
// it: no -F field does. A table without the session is an error, since reading
// it as vacant would end a client nobody was told about.
func (m *Meja) attached(ctx context.Context, target string) (bool, error) {
	out, err := m.run(ctx, nil, "list-sessions")
	if err != nil {
		return false, named(target, err)
	}
	for _, line := range strings.Split(out, "\n") {
		row := listedSession.FindStringSubmatch(strings.TrimSpace(line))
		if row != nil && (row[2] == target || row[1] == strings.TrimPrefix(target, "$")) {
			return row[3] == "attached", nil
		}
	}
	return false, backend.Errorf(backend.CodeUnexpected, "meja does not say whether %s has a client:\n%s", target, out)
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

// A followClient is the tap and the client that produces it, closed together.
//
// Both are needed: closing only the PTY leaves a client attached, and a leaked
// one stays the session's client after its follow ended.
type followClient struct {
	pty    *os.File
	cmd    *exec.Cmd
	exited chan struct{}
	meja   *Meja
	target string
	// detach stops a cancelled context from ending the client.
	detach func() bool
	once   sync.Once
}

func (f *followClient) Read(p []byte) (int, error) { return f.pty.Read(p) }

func (f *followClient) Close() error {
	f.detach()
	f.end()
	return nil
}

// end takes the client off the session while no injection is using it. An
// injection that holds the lock past clientLeaveWait does not keep it there.
func (f *followClient) end() {
	f.once.Do(func() {
		if lock, err := f.meja.lockClient(context.Background(), f.target, clientLeaveWait); err == nil {
			defer lock.release()
		}
		endClient(f.cmd, f.pty, f.exited)
	})
}
