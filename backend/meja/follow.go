package meja

import (
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/husniadil/olympus/backend"
)

// Follow streams a session's output as it is produced.
//
// meja has no output tap — no pipe-pane, no streaming command — but it does not
// need one: a client IS the tap. Everything the session renders is written to
// the attached client, so a headless client of our own, whose PTY we hand
// back, is a faithful copy of the stream rather than a reconstruction of it.
//
// What arrives is the RENDERED stream, escape sequences and all, which is the
// same shape zmx's follow delivers (§5.6). Polling a capture instead would be a
// different thing under the same name: it drops whatever is overwritten between
// two reads, and a follow that silently loses output is worse than none.
//
// The client is sized to the session's current geometry so that following
// cannot reshape the session. meja sizes a session to its one client and does
// NOT restore the size when that client leaves. Measured: a human at 200x50
// gives a 200x49 pane; a client at 80x24 shrinks it to 80x23 and it stays
// there after that client exits. The extra row is meja's status bar, which is
// subtracted from every client's height.
//
// meja keeps one client per session (§8.4), so a session that has one is refused rather than taken from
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

	// Held until the client is the session's, so the next follow finds the
	// session occupied (§2.10).
	//
	// A lock directory that is refused fails the writes that need it, never a
	// read (§11.1), so a follow goes on without the lock there.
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
	c := &followClient{pty: f, cmd: cmd, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(c.exited)
	}()
	c.detach = context.AfterFunc(ctx, c.end)
	m.awaitClient(ctx, target)
	return c, nil
}

// clientWait bounds how long a follow waits for its own client.
const clientWait = 5 * time.Second

// clientRetry is how often the session list is read while a client arrives or
// leaves.
const clientRetry = 10 * time.Millisecond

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

// awaitClient waits for the session to list a client, up to clientWait, so that
// whoever takes the client lock next finds this one. A client that never comes
// is left for the stream to report.
func (m *Meja) awaitClient(ctx context.Context, target string) {
	deadline := time.Now().Add(clientWait)
	for time.Now().Before(deadline) {
		if attached, err := m.attached(ctx, target); err == nil && attached {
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

// end takes the client off the session.
func (f *followClient) end() {
	f.once.Do(func() { endClient(f.cmd, f.pty, f.exited) })
}

// clientExit is how long a client is given to leave before it is killed.
const clientExit = 2 * time.Second

// endClient ends a client and returns once it has gone.
//
// It is asked rather than killed. A client that is asked tells the server, and
// is off the session in about 50ms. One that is killed cannot, and the server
// keeps it as the session's client until the connection times out: 6.3s,
// measured on 0.0.25 and 0.0.31.
func endClient(cmd *exec.Cmd, f *os.File, exited <-chan struct{}) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = f.Close()
	select {
	case <-exited:
	case <-time.After(clientExit):
		_ = cmd.Process.Kill()
		<-exited
	}
}

// paneSize reads the session's current geometry, falling back to a default.
func (m *Meja) paneSize(ctx context.Context, target string) (int, int) {
	out, err := m.run(ctx, nil, "list-panes", "-t", target, "-F", "#{pane_width}\t#{pane_height}")
	if err != nil {
		return 80, 24
	}
	fields := strings.Split(strings.TrimSpace(strings.Split(out, "\n")[0]), "\t")
	if len(fields) < 2 {
		return 80, 24
	}
	cols, errC := strconv.Atoi(fields[0])
	rows, errR := strconv.Atoi(fields[1])
	if errC != nil || errR != nil || cols <= 0 || rows <= 0 {
		return 80, 24
	}
	return cols, rows
}
