package meja

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/husniadil/olympus/backend"
)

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
// given paste-buffer flags.
//
// The buffer is named per call: paste-buffer without -b pastes the most recent
// one, so two concurrent pastes into different sessions would cross (§4.1).
func (m *Meja) injectBuffer(ctx context.Context, target, text string, flags []string) error {
	name := fmt.Sprintf("olympus-%d-%d", os.Getpid(), buffers.Add(1))
	err := m.loadBuffer(ctx, name, text)
	if err == nil {
		_, err = m.run(ctx, nil, append([]string{"paste-buffer", "-b", name, "-t", target, "-d"}, flags...)...)
	}
	if err != nil {
		// -d deletes the buffer only when the paste succeeds, so a failed one
		// would leave the text on the server. Its own failure never masks the
		// real error.
		_, _ = m.run(context.WithoutCancel(ctx), nil, "delete-buffer", "-b", name)
	}
	return named(target, err)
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
	for _, args := range calls {
		if _, err := m.run(ctx, nil, args...); err != nil {
			return named(target, err)
		}
	}
	return nil
}

// Submit presses the terminator on its own.
func (m *Meja) Submit(ctx context.Context, target string) error {
	return m.Press(ctx, target, backend.KeyEnter)
}

// SendAtomic delivers text and its terminator.
//
// The two remain SEPARATE writes: a terminator folded into the text becomes a
// literal newline inside a consumer's input box instead of registering as a
// keypress (§4.5). The text goes through a buffer as Type's does, off the argv
// (§4.3).
func (m *Meja) SendAtomic(ctx context.Context, target, text string) error {
	if text == "" {
		return m.Submit(ctx, target)
	}
	if err := m.Type(ctx, target, text); err != nil {
		return err
	}
	if err := m.Submit(ctx, target); err != nil {
		// The paste landed, so the text is in the input line.
		return backend.Unsubmitted(err, target)
	}
	return nil
}

// Interrupt asks the foreground program to stop.
func (m *Meja) Interrupt(ctx context.Context, target string) error {
	return m.Press(ctx, target, backend.KeyCtrlC)
}
