package meja

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/husniadil/olympus/backend"
)

// clientWait bounds how long an injection waits for its transient client.
var clientWait = 5 * time.Second

// clientRetry is how often the operation is retried while the client arrives.
const clientRetry = 10 * time.Millisecond

// withClient runs an input operation with a client attached to target.
//
// This exists because meja can route input THROUGH a client and refuse when a
// session has none. Through 0.0.25 that is every input command — send-keys and
// paste-buffer both answer "command requires an attached client" even with an
// explicit -t; from 0.0.26 it is copy mode alone. Observation needs no client
// on either (§2.10).
//
// Which is why the operation is ATTEMPTED before any client is built: asking
// the backend what it refuses is what let this survive 0.0.26 unchanged, where
// a hardcoded "meja always needs a client" would have attached one on every
// injection forever.
//
// The client is transient. Olympus's CLI is a process that runs once and exits,
// so there is no place to keep a durable one, and keeping one would be the
// daemon this project does not have. Measured cost of attach-inject-detach:
// 0.27s on 0.0.25, nearly all of it the client leaving (endClient).
//
// If a client is ALREADY attached — a human sitting in the session — no second
// one is created. That is not only an optimisation: attaching is not free, as
// the size rule below explains.
//
// The client lock is held from the first attempt to the teardown. The first
// attempt needs it as much as the rest: what it borrows may be another
// injection's transient client, about to be torn down under it.
func (m *Meja) withClient(ctx context.Context, target string, fn func() error) error {
	lock, err := m.lockClient(ctx, target, clientLockWait)
	if err != nil {
		return err
	}
	defer lock.release()

	// A session somebody is already following or attached to has a client, so
	// this first call is the one that usually succeeds — and the one that can
	// lose that client mid-flight. §5.6 failed exactly here in CI, following its
	// own client while injecting.
	switch err := fn(); {
	case err == nil:
		return nil
	case clientGone(err):
		return vanished(err, target)
	case !needsClient(err):
		return err
	}

	client, err := m.attachTransient(ctx, target)
	if err != nil {
		return err
	}
	defer client.stop()

	deadline := time.Now().Add(clientWait)
	for {
		// Retried against the real operation rather than polled against a
		// status field: the question is whether this command works yet, and
		// asking it directly cannot disagree with itself.
		err := fn()
		if err != nil && clientGone(err) {
			// Our own transient client died under the command. Same rule as
			// above: the retry loop is for a refusal, not for a loss.
			return vanished(err, target)
		}
		if err == nil || !needsClient(err) {
			return err
		}
		if time.Now().After(deadline) {
			// Gathered HERE, while the client still exists. A moment later
			// the deferred stop kills it and every distinguishing fact is
			// gone — which is the state this repository was in when every
			// meja case failed at once and the burst could not be diagnosed.
			return giveUp(err, target, client.evidence())
		}
		select {
		case <-ctx.Done():
			return backend.Wrapf(backend.CodeTimeout, ctx.Err(), "waiting for a client on %s", target)
		case <-time.After(clientRetry):
		}
	}
}

// resumable joins the steps of one injection into the operation withClient
// retries, so a retry resumes at the step that was refused instead of rerunning
// the ones that already landed. Text accepted while a client was attached,
// followed by a terminator refused because that client left, would otherwise be
// typed twice once the transient client arrives (§2.10).
func resumable(steps ...func() error) func() error {
	done := 0
	return func() error {
		for done < len(steps) {
			if err := steps[done](); err != nil {
				return err
			}
			done++
		}
		return nil
	}
}

func needsClient(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "requires an attached client")
}

// clientGone reports the OTHER client failure: one was attached and went away
// while the command was in flight. Kept separate from needsClient on purpose —
// see vanished for why the two must not share a predicate.
func clientGone(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "target client disconnected")
}

// attachTransient brings up a headless client and returns its teardown.
//
// It attaches at the session's CURRENT size, plus one row. meja sizes a session
// to its one client and does NOT restore the size when that client leaves, so a
// client of any other size silently and permanently reshapes the session.
// Measured: a human at 200x50 gives a 200x49 pane; a client at 80x24 shrinks it
// to 80x23 and it stays there after that client exits. The extra row is meja's status bar, which is subtracted from every
// client's height.
func (m *Meja) attachTransient(ctx context.Context, target string) (*transient, error) {
	cols, rows := m.paneSize(ctx, target)

	cmd := exec.CommandContext(ctx, "meja", append(m.addressing(), "attach", "-t", target)...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	// A cancelled context asks too, as endClient does.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = clientExit
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows + 1)})
	if err != nil {
		return nil, backend.Wrapf(backend.CodeBackendUnavailable, err, "attaching a client to %s", target)
	}

	c := &transient{cmd: cmd, pty: f, target: target, exited: make(chan struct{})}
	// Waited on from the start: until something does, a client that exited is a
	// zombie, which answers a signal as a live process would.
	go func() {
		_ = cmd.Wait()
		close(c.exited)
	}()
	// Drained, not ignored: a client whose output nobody reads fills its pipe
	// and blocks the server rendering to it. The tail is now KEPT while it is
	// drained — bounded, so a long-lived client cannot grow it — because
	// throwing it away is what left a failure with nothing to read.
	go c.drain()
	return c, nil
}

// transient is the headless client an injection borrows, and what can be said
// about it if the injection gives up.
type transient struct {
	cmd    *exec.Cmd
	pty    *os.File
	target string
	// exited closes once the process has been waited on.
	exited chan struct{}

	mu   sync.Mutex
	seen []byte
}

func (c *transient) drain() {
	buf := make([]byte, 4096)
	for {
		n, err := c.pty.Read(buf)
		if n > 0 {
			c.mu.Lock()
			c.seen = append(c.seen, buf[:n]...)
			if len(c.seen) > outputKept {
				c.seen = c.seen[len(c.seen)-outputKept:]
			}
			c.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// evidence reports what is observable about the client right now.
//
// Called before teardown, never after: killing the process is what makes "it
// exited" true, so asking afterwards would answer its own question.
func (c *transient) evidence() clientEvidence {
	c.mu.Lock()
	output := string(c.seen)
	c.mu.Unlock()

	ev := clientEvidence{Output: output}

	select {
	case <-c.exited:
		ev.Exited = true
		ev.Wait = c.cmd.ProcessState.String()
	default:
	}

	return ev
}

func (c *transient) stop() { endClient(c.cmd, c.pty, c.exited) }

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

// Type delivers literal text with no terminator.
//
// Through a buffer rather than send-keys -l, so the text is never on an argv
// (§4.3). paste-buffer -S -r with no -p writes the buffer's bytes as they are,
// unsanitized, with no newline translated and no bracket: the bytes send-keys
// -l wrote.
func (m *Meja) Type(ctx context.Context, target, text string) error {
	if text == "" {
		return nil
	}
	return m.injectBuffer(ctx, target, text, []string{"-S", "-r"})
}

// Paste delivers multi-line text through a paste buffer.
//
// Through a buffer rather than as literal keys so a consumer that detects
// bracketed paste sees one paste rather than a burst of typing (§4.4). -p
// frames it as a bracketed paste for a pane that asked for one.
func (m *Meja) Paste(ctx context.Context, target, text string) error {
	if text == "" {
		return nil
	}
	return m.injectBuffer(ctx, target, text, []string{"-p"})
}

// injectBuffer loads text into a buffer of its own and pastes it with the
// given paste-buffer flags, then runs any steps after it on the same client.
//
// The buffer is named per call: paste-buffer without -b pastes the most recent
// one, so two concurrent pastes into different sessions would cross (§4.1).
func (m *Meja) injectBuffer(ctx context.Context, target, text string, flags []string, after ...func() error) error {
	name := fmt.Sprintf("olympus-%d-%d", os.Getpid(), buffers.Add(1))
	paste := append([]string{"paste-buffer", "-b", name, "-t", target, "-d"}, flags...)
	steps := append([]func() error{
		func() error { return named(target, m.loadBuffer(ctx, name, text)) },
		func() error {
			_, err := m.run(ctx, nil, paste...)
			return named(target, err)
		},
	}, after...)
	err := m.withClient(ctx, target, resumable(steps...))
	if err != nil {
		// -d deletes the buffer only when the paste succeeds, so a failed one
		// would leave the text on the server. Its own failure never masks the
		// real error.
		_, _ = m.run(context.WithoutCancel(ctx), nil, "delete-buffer", "-b", name)
	}
	return err
}

// loadBuffer puts text in the named buffer without putting it on an argv.
//
// set-buffer takes the text as an argument, where every local user reads it in
// the process list and Linux refuses one past 128 KiB, and load-buffer refuses
// stdin ("load-buffer does not support stdin"). What load-buffer takes is a
// path, which the server opens and reads to its end (readPasteBufferFile, from
// 0.0.25). So the path is a FIFO in a directory of mode 0700 made for this call,
// and the text is written into it as the server reads. It never reaches a disk,
// and a crash leaves an empty pipe behind rather than the text.
func (m *Meja) loadBuffer(ctx context.Context, name, text string) error {
	dir, err := os.MkdirTemp("", "olympus-meja-")
	if err != nil {
		return backend.Wrapf(backend.CodeUnexpected, err, "making a directory for the text")
	}
	fifo := filepath.Join(dir, "text")
	defer release(dir, fifo)
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return backend.Wrapf(backend.CodeUnexpected, err, "making a pipe for the text")
	}

	done := make(chan struct{})
	fed := make(chan error, 1)
	go func() { fed <- feed(fifo, text, done) }()
	_, err = m.run(ctx, nil, "load-buffer", "-b", name, fifo)
	close(done)
	if ferr := <-fed; err == nil && ferr != nil {
		return backend.Wrapf(backend.CodeUnexpected, ferr, "writing the text to meja")
	}
	return err
}

// release removes the pipe's directory.
//
// A server whose open of the pipe landed after feed gave up is waiting for a
// writer, and removing the path does not end that wait. So a write end is held
// across the removal: it lets any such open return, and closing it after gives
// the read an empty pipe. Opened read-write, it never waits itself.
func release(dir, fifo string) {
	if f, err := os.OpenFile(fifo, os.O_RDWR|syscall.O_NONBLOCK, 0); err == nil {
		defer f.Close()
	}
	_ = os.RemoveAll(dir)
}

// feed writes text into the FIFO once the server opens it for reading, and
// gives up when done closes first.
//
// The write end is opened non-blocking, so it neither waits on a reader that
// never comes (a server that refused the command before opening the path) nor
// outlives the call: a failed open is retried until the reader arrives or done
// closes, and a write stalled on a reader that stopped reading is ended by
// closing the file once done closes.
//
// On Linux the runtime polls the pipe, so a write waits while it is full. On
// macOS it does not poll a FIFO (os/file_unix.go), so a full pipe is EAGAIN,
// and the rest is written once the server has read some, or abandoned when
// done closes.
func feed(fifo, text string, done <-chan struct{}) error {
	var f *os.File
	for {
		var err error
		f, err = os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.ENXIO) {
			return err
		}
		select {
		case <-done:
			// A server that opens the pipe from here on is let go by release.
			return nil
		case <-time.After(feedRetry):
		}
	}
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-done:
			_ = f.Close()
		case <-finished:
		}
	}()
	for {
		n, err := f.WriteString(text)
		text = text[n:]
		if !errors.Is(err, syscall.EAGAIN) {
			if err != nil {
				return err
			}
			return f.Close()
		}
		select {
		case <-done:
			_ = f.Close()
			return errors.New("the server stopped reading the text")
		case <-time.After(feedRetry):
		}
	}
}

// feedRetry is how often the write end is tried while the server has not yet
// opened the pipe.
const feedRetry = 2 * time.Millisecond

// Press sends named keys.
//
// A key meja has no name for is written as its bytes with -l, and -l covers a
// whole send-keys call, so the keys go out as runs: consecutive named keys in
// one call, each literal in its own, in the order given.
func (m *Meja) Press(ctx context.Context, target string, keys ...backend.Key) error {
	if len(keys) == 0 {
		return nil
	}
	var calls [][]string
	var names []string
	for _, k := range keys {
		if literal, ok := keyLiterals[k]; ok {
			if len(names) > 0 {
				calls = append(calls, append([]string{"send-keys", "-t", target}, names...))
				names = nil
			}
			calls = append(calls, []string{"send-keys", "-t", target, "-l", "--", literal})
			continue
		}
		name, ok := keyName(k)
		if !ok {
			// Raised before meja is invoked: an unknown key is the caller's
			// input, not the backend's failure.
			return backend.Errorf(backend.CodeUsage, "unknown key %q", string(k))
		}
		names = append(names, name)
	}
	if len(names) > 0 {
		calls = append(calls, append([]string{"send-keys", "-t", target}, names...))
	}
	steps := make([]func() error, len(calls))
	for i, args := range calls {
		steps[i] = func() error {
			_, err := m.run(ctx, nil, args...)
			return named(target, err)
		}
	}
	return m.withClient(ctx, target, resumable(steps...))
}

// Submit presses the terminator on its own.
func (m *Meja) Submit(ctx context.Context, target string) error {
	return m.Press(ctx, target, backend.KeyEnter)
}

// SendAtomic delivers text and its terminator without releasing the client
// between them.
//
// The two remain SEPARATE writes: a terminator folded into the text becomes a
// literal newline inside a consumer's input box instead of registering as a
// keypress (§4.5). What is atomic is the client, not the bytes — holding one
// client across both is what stops another caller's injection landing between
// them. The text goes through a buffer as Type's does, off the argv (§4.3).
func (m *Meja) SendAtomic(ctx context.Context, target, text string) error {
	// The Enter runs only once the paste has landed, so a failure after it was
	// tried has left the text in the input line.
	entered := false
	enter := func() error {
		entered = true
		_, err := m.run(ctx, nil, "send-keys", "-t", target, "Enter")
		return named(target, err)
	}
	if text == "" {
		return m.withClient(ctx, target, enter)
	}
	// Classified once withClient is done with the Enter's error, which it
	// reads to decide whether to wait for a client or call the command lost.
	err := m.injectBuffer(ctx, target, text, []string{"-S", "-r"}, enter)
	if err != nil && entered {
		return backend.Unsubmitted(err, target)
	}
	return err
}

// Interrupt asks the foreground program to stop.
func (m *Meja) Interrupt(ctx context.Context, target string) error {
	return m.Press(ctx, target, backend.KeyCtrlC)
}
