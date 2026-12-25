//go:build darwin || linux

package engine_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/husniadil/olympus/backend"
	"github.com/husniadil/olympus/internal/engine"
)

// A caller whose stdin is a pipe has no window and therefore no resize signal,
// so the size has to travel in the stream itself.
func TestTheResizeControlIsParsedAndStripped(t *testing.T) {
	cols, rows, rest, found := engine.ParseResizeControl("before\x1b]olympus;resize;120;40\x07after")
	if !found {
		t.Fatal("the resize control was not recognised")
	}
	if cols != 120 || rows != 40 {
		t.Errorf("parsed %dx%d, want 120x40", cols, rows)
	}
	// Never written into the session: it was addressed to Olympus, and the
	// session would render it as junk.
	if rest != "beforeafter" {
		t.Errorf("the surrounding input came back as %q, want %q", rest, "beforeafter")
	}
}

// A bad control sequence must not kill the session. It is ignored — but still
// stripped, because it was addressed to us either way.
func TestAMalformedResizeControlIsIgnoredButStillStripped(t *testing.T) {
	cases := map[string]string{
		"not enough fields":  "a\x1b]olympus;resize;120\x07b",
		"non-numeric":        "a\x1b]olympus;resize;wide;tall\x07b",
		"zero size":          "a\x1b]olympus;resize;0;0\x07b",
		"too many fields":    "a\x1b]olympus;resize;1;2;3\x07b",
		"negative dimension": "a\x1b]olympus;resize;-1;40\x07b",
	}
	for what, input := range cases {
		_, _, rest, found := engine.ParseResizeControl(input)
		if found {
			t.Errorf("%s: was accepted as a valid resize", what)
		}
		if strings.Contains(rest, "olympus;resize") {
			t.Errorf("%s: the control leaked through to the session: %q", what, rest)
		}
	}
}

// An unterminated control is not a control yet — the rest of it may still be
// coming — so the input passes through untouched rather than being eaten.
func TestAnUnterminatedResizeControlIsLeftAlone(t *testing.T) {
	input := "keys\x1b]olympus;resize;120;40"
	_, _, rest, found := engine.ParseResizeControl(input)
	if found {
		t.Error("an unterminated control was accepted")
	}
	if rest != input {
		t.Errorf("input came back as %q, want it untouched", rest)
	}
}

func TestOrdinaryInputIsUntouched(t *testing.T) {
	input := "ls -la\r"
	_, _, rest, found := engine.ParseResizeControl(input)
	if found {
		t.Error("ordinary keystrokes were read as a resize control")
	}
	if rest != input {
		t.Errorf("input came back as %q, want it untouched", rest)
	}
}

func newGuard(t *testing.T) *engine.AttachGuard {
	t.Helper()
	guard, err := engine.NewAttachGuard(filepath.Join(t.TempDir(), "guard"))
	if err != nil {
		t.Fatalf("NewAttachGuard: %v", err)
	}
	return guard
}

func attachKey(session string) engine.LockKey {
	return engine.LockKey{Backend: backend.Zmx, Scope: "dir", Session: session}
}

func TestOneAttachSlotPerSession(t *testing.T) {
	guard := newGuard(t)
	ctx := context.Background()

	held, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}
	defer held.Release()

	// Without steal, a live holder is an immediate conflict — reported BEFORE
	// any terminal is built, since there is no point constructing one only to
	// throw it away.
	started := time.Now()
	_, err = guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if !errors.Is(err, backend.ErrConflict) {
		t.Errorf("a second attach got %v, want a conflict", err)
	}
	if elapsed := time.Since(started); elapsed > 200*time.Millisecond {
		t.Errorf("the conflict took %s, so it waited instead of failing immediately", elapsed)
	}
	// The stealer's side genuinely knows the holder's pid, so it may say so.
	if err != nil && !strings.Contains(err.Error(), "build") {
		t.Errorf("the conflict does not name the session: %v", err)
	}
}

func TestReleasingFreesTheAttachSlot(t *testing.T) {
	guard := newGuard(t)
	ctx := context.Background()

	held, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}
	if err := held.Release(); err != nil {
		t.Fatalf("releasing: %v", err)
	}

	next, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring after release: %v", err)
	}
	_ = next.Release()
}

// The flock, not the pidfile's content, is the exclusivity mechanism. A file
// left behind by a holder that crashed between writing it and exiting is
// reclaimed silently rather than blocking the slot forever.
func TestAStalePidfileIsReclaimedSilently(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "guard")
	guard, err := engine.NewAttachGuard(dir)
	if err != nil {
		t.Fatalf("NewAttachGuard: %v", err)
	}
	ctx := context.Background()

	// A first holder writes the file and goes away.
	first, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}
	_ = first.Release()

	// The file is still there, naming a pid that no longer holds anything.
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected the pidfile to remain: %v", err)
	}

	second, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("a stale pidfile blocked the slot: %v", err)
	}
	_ = second.Release()
}

// Different sessions never contend for one another's terminal.
func TestDifferentSessionsHaveDifferentAttachSlots(t *testing.T) {
	guard := newGuard(t)
	ctx := context.Background()

	first, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}
	defer first.Release()

	second, err := guard.Acquire(ctx, attachKey("deploy"), false, 200*time.Millisecond, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("a different session contended for the slot: %v", err)
	}
	_ = second.Release()
}

// Stealing from a holder that never releases must not block forever: it gives
// up with the same conflict shape, so the caller sees one failure mode rather
// than a hang.
func TestStealingFromAHungHolderGivesUpAsAConflict(t *testing.T) {
	guard := newGuard(t)
	ctx := context.Background()

	held, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}
	defer held.Release()

	// The holder here is this very process, which has no handler installed for
	// the steal signal in this test, so nothing releases.
	_, err = guard.Acquire(ctx, attachKey("build"), true, 150*time.Millisecond, 20*time.Millisecond)
	if !errors.Is(err, backend.ErrConflict) {
		t.Errorf("stealing from a hung holder got %v, want a conflict", err)
	}
}

// A steal succeeds once the holder lets go, which is what the signal is for.
func TestStealingSucceedsWhenTheHolderReleases(t *testing.T) {
	guard := newGuard(t)
	ctx := context.Background()

	held, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring: %v", err)
	}

	var once sync.Once
	go func() {
		time.Sleep(80 * time.Millisecond)
		once.Do(func() { _ = held.Release() })
	}()

	stolen, err := guard.Acquire(ctx, attachKey("build"), true, 3*time.Second, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("stealing from a holder that released: %v", err)
	}
	_ = stolen.Release()
	once.Do(func() { _ = held.Release() })
}

// The guard is a SEPARATE mechanism from the write lock. Reusing the write lock
// would let a caller waiting to type displace someone's live terminal, which is
// a different contention problem entirely.
func TestTheAttachGuardDoesNotContendWithTheWriteLock(t *testing.T) {
	dir := t.TempDir()
	guard, err := engine.NewAttachGuard(filepath.Join(dir, "guard"))
	if err != nil {
		t.Fatalf("NewAttachGuard: %v", err)
	}
	locks, err := engine.NewLocksIn(filepath.Join(dir, "locks"))
	if err != nil {
		t.Fatalf("NewLocksIn: %v", err)
	}
	ctx := context.Background()

	attached, err := guard.Acquire(ctx, attachKey("build"), false, time.Second, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("acquiring the attach slot: %v", err)
	}
	defer attached.Release()

	writing, err := locks.Acquire(ctx, attachKey("build"), 200*time.Millisecond)
	if err != nil {
		t.Fatalf("an attached session blocked a writer: %v", err)
	}
	_ = writing.Release()
}

// discard opens the null device, rather than fabricating a File around fd 0.
//
// `os.NewFile(0, os.DevNull)` does not open anything: it wraps the descriptor
// it is GIVEN and merely NAMES it after the null device. Two consequences, and
// the second is the one that cost a red CI run.
//
// The name is a lie — the File points at whatever fd 0 happens to be — which
// already broke a test elsewhere in this repository (see attach_resize_test.go).
//
// Worse, os.NewFile arms a finalizer, so the collector CLOSES FD 0 once the
// File goes unreachable. The descriptor is then free, and the next os.Pipe —
// the one os/exec makes whenever Stdout is not a File, which is every captured
// backend call — is handed it. A second finalizer, or any later close, then
// pulls that descriptor out from under a live reader. Measured: on Linux the
// copy fails with `read |0: bad file descriptor`, which is exactly how this
// arrived, as an unrelated zmx call failing on a docs-only commit. On macOS it
// is not an error at all but a fatal `kevent on fd 0 failed`.
//
// So: open it, and close it when the test is done.
func discard(t *testing.T) *os.File {
	t.Helper()
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("opening %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// The engine hands back the CLIENT's exit code: once the presence gate has
// passed it hands off, so the status belongs to whatever it ran.
func TestAttachReturnsTheClientsOwnExitCode(t *testing.T) {
	attachment := backend.Attachment{Cmd: exec.Command("sh", "-c", "exit 6")}

	code, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if code != 6 {
		t.Errorf("exit code %d, want the client's own 6", code)
	}
}

// §12.1 A client ended by a signal has no exit code of its own; Go reports -1,
// which a process exit turns into 255. The shell's 128+n is the status that
// composes in a pipeline.
func TestAClientEndedByASignalExitsAsAShellWould(t *testing.T) {
	attachment := backend.Attachment{Cmd: exec.Command("sh", "-c", "kill -TERM $$")}

	code, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if code != 128+int(syscall.SIGTERM) {
		t.Errorf("exit code %d, want %d for a client ended by SIGTERM", code, 128+int(syscall.SIGTERM))
	}
}

// A cancelled attach ends its client the way every other ending does: SIGTERM,
// then SIGKILL after a grace. SIGTERM alone waits forever on a client that
// ignores it.
func TestACancelledAttachDoesNotWaitOnAClientThatIgnoresSIGTERM(t *testing.T) {
	attachment := backend.Attachment{Cmd: exec.Command("sh", "-c", "trap '' TERM; while :; do sleep 0.1; done")}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	started := time.Now()
	if _, err := engine.Attach(ctx, attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("the attach took %s to end after cancellation, want it bounded by the kill grace", elapsed)
	}
}

// §8.2 A SIGTERM or SIGHUP to Olympus ends its client the way every other
// ending does: SIGTERM, then SIGKILL after a grace. That branch sent SIGTERM
// alone, so a client that ignored it held the attach open for as long as it
// chose to run, with the terminal already handed back.
//
// The signal is sent to this test process, which is what the operator's
// terminal closing does to Olympus. Attach has it registered by the time the
// client has painted anything, so it never reaches the default disposition.
func TestATerminalThatGoesAwayDoesNotWaitOnAClientThatIgnoresSIGTERM(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	attachment := backend.Attachment{Cmd: exec.Command("sh", "-c", "trap '' TERM; echo ready; while :; do sleep 0.1; done")}

	ended := make(chan error, 1)
	go func() {
		_, err := engine.Attach(context.Background(), attachment,
			engine.AttachIO{Out: out}, backend.AttachSpec{Role: backend.RoleController}, nil)
		ended <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		painted, _ := os.ReadFile(out.Name())
		if strings.Contains(string(painted), "ready") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the client never started")
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("Attach: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = attachment.Cmd.Process.Kill()
		t.Fatal("the attach did not end after its terminal went away: a client that ignores SIGTERM held it open")
	}
}

// An attach reads its caller's input only while it runs. Its reader went on
// waiting on the caller's stdin after Attach returned, and took whatever the
// caller read next: a Go caller that attached and then read a line lost it,
// written into a PTY that was already closed.
func TestAnEndedAttachLeavesTheCallersInputAlone(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close(); _ = r.Close() })
	attachment := backend.Attachment{Cmd: exec.Command("sh", "-c", "sleep 0.3")}

	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{In: r, Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	if _, err := w.WriteString("next\n"); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		buf := make([]byte, 16)
		n, _ := r.Read(buf)
		got <- string(buf[:n])
	}()
	select {
	case line := <-got:
		if line != "next\n" {
			t.Errorf("the caller read %q after the attach, want its own %q", line, "next\n")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the caller's next input never reached it: the ended attach's reader took it")
	}
}

// §8.3 The client is started with the size the caller gave, not handed it a
// moment later. A client that reads its size as it starts saw 0x0 when the
// PTY was sized after the start, and herdr's exits on that ("terminal reported
// a zero-sized grid"): a tab that ended as it opened, on a busy machine.
func TestAttachStartsTheClientAtTheGivenSize(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "size")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "stty size > "+out.Name()),
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController, Cols: 97, Rows: 31}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	got, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "31 97" {
		t.Errorf("the client started at %q, want the given 31 97", strings.TrimSpace(string(got)))
	}
}

// §8.8: a client that exits on its own must still reap whatever the backend
// created for the attach. Cleanup that only runs on the tidy path leaks forever.
func TestASpontaneousExitStillReaps(t *testing.T) {
	reaped := false
	attachment := backend.Attachment{
		Cmd:     exec.Command("sh", "-c", "exit 0"),
		Cleanup: func() error { reaped = true; return nil },
	}

	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if !reaped {
		t.Error("the attach exited without reaping what the backend created for it")
	}
}

// §8.10 The target watch closes on the first absent answer, and on nothing
// else: an error answer is a server that could not be asked, not a target
// that is gone, and is skipped.
func TestWatchTargetClosesOnAbsentAndSkipsErrors(t *testing.T) {
	answers := []backend.State{backend.StatePresent, backend.StateError, backend.StateError, backend.StateAbsent}
	var mu sync.Mutex
	asked := 0
	probe := func(context.Context) backend.State {
		mu.Lock()
		defer mu.Unlock()
		if asked < len(answers) {
			asked++
			return answers[asked-1]
		}
		return backend.StateAbsent
	}

	gone := engine.WatchTarget(context.Background(), probe, time.Millisecond)
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the watch never closed on an absent target")
	}
	mu.Lock()
	defer mu.Unlock()
	if asked != len(answers) {
		t.Errorf("the watch closed after %d answers, want %d: an error answer must not count as gone", asked, len(answers))
	}
}

// §8.10 A watch whose context ends stops without closing: a cancelled attach
// is not a target that went away.
func TestWatchTargetStopsWithoutClosingWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	gone := engine.WatchTarget(ctx, func(context.Context) backend.State { return backend.StatePresent }, time.Millisecond)
	cancel()
	select {
	case <-gone:
		t.Fatal("a cancelled watch closed as if the target were gone")
	case <-time.After(50 * time.Millisecond):
	}
}

// §8.10 An attach whose Probe answers absent ends: the client is terminated,
// the attach returns 0 with a notice, and the process is gone.
func TestAttachEndsWhenTheTargetIsGone(t *testing.T) {
	var mu sync.Mutex
	present := true
	attachment := backend.Attachment{
		Cmd: exec.Command("sleep", "60"),
		Probe: func(context.Context) backend.State {
			mu.Lock()
			defer mu.Unlock()
			if present {
				return backend.StatePresent
			}
			return backend.StateAbsent
		},
	}
	errOut := &strings.Builder{}

	type result struct {
		code int
		err  error
	}
	results := make(chan result, 1)
	go func() {
		code, err := engine.Attach(context.Background(), attachment,
			engine.AttachIO{Out: discard(t), Err: errOut}, backend.AttachSpec{Role: backend.RoleController}, nil)
		results <- result{code, err}
	}()

	// Still attached while the target is present.
	select {
	case r := <-results:
		t.Fatalf("the attach ended while the target was present: %d, %v", r.code, r.err)
	case <-time.After(3 * engine.TargetPollInterval):
	}
	mu.Lock()
	present = false
	mu.Unlock()

	var r result
	select {
	case r = <-results:
	case <-time.After(10 * time.Second):
		t.Fatal("the attach did not end within 10s of the target going absent")
	}
	if r.err != nil || r.code != 0 {
		t.Errorf("an attach ended by its target exits %d, %v; want 0 with no error", r.code, r.err)
	}
	if !strings.Contains(errOut.String(), "detached: the target is gone") {
		t.Errorf("no notice about the target on the narration channel: %q", errOut.String())
	}
	if attachment.Cmd.ProcessState == nil || !attachment.Cmd.ProcessState.Exited() && attachment.Cmd.ProcessState.String() == "" {
		t.Errorf("the client was not reaped: %v", attachment.Cmd.ProcessState)
	}
	if err := attachment.Cmd.Process.Signal(syscall.Signal(0)); err == nil {
		t.Error("the client process is still alive after the attach ended")
	}
}

// §8.10 A settle step runs once the client has painted and gone quiet, and
// not before, with the client's own input to write keys into: the client is
// connected and reading them by then.
func TestSettleRunsOnceTheClientIsUpAndCanTypeIntoIt(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	var mu sync.Mutex
	painted := ""
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatalf("temp file: %v", err)
	}
	defer out.Close()
	attachment := backend.Attachment{
		// Raw, or the PTY's line discipline holds the keys for a newline
		// that never comes.
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf painted; dd bs=1 count=4 of="+seen+" 2>/dev/null; sleep 0.3"),
		Settle: func(_ context.Context, keys io.Writer, _ backend.Expect) error {
			mu.Lock()
			defer mu.Unlock()
			b, _ := os.ReadFile(out.Name())
			painted = string(b)
			_, err := keys.Write([]byte("keys"))
			return err
		},
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: out}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(painted, "painted") {
		t.Errorf("the settle step ran before the client's first byte reached the terminal (saw %q)", painted)
	}
	got, err := os.ReadFile(seen)
	if err != nil || string(got) != "keys" {
		t.Errorf("the client read %q, %v; want the keys the settle step wrote", got, err)
	}
}

// §8.10 Where the attachment names a sequence the client writes once it
// reads keys, the settle step runs a beat after that sequence rather than
// waiting for the client to go quiet: a client that never stops painting
// never does, and waited out the cap on every attach (measured).
func TestSettleRunsABeatAfterTheMarkOnAClientThatNeverGoesQuiet(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	var mu sync.Mutex
	var settledAt time.Time
	started := time.Now()
	attachment := backend.Attachment{
		// Paints without a pause of settleQuiet for a while, the mark early
		// on, then reads. Twelve rounds of a forked sleep is well over a
		// second on a laptop.
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf 'setup\033[>7u'; i=0; while [ $i -lt 12 ]; do printf paint; sleep 0.05; i=$((i+1)); done; dd bs=1 count=4 of="+seen+" 2>/dev/null"),
		Settle: func(_ context.Context, keys io.Writer, _ backend.Expect) error {
			mu.Lock()
			settledAt = time.Now()
			mu.Unlock()
			_, err := keys.Write([]byte("keys"))
			return err
		},
		SettleAfter: []byte("\x1b[>7u"),
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if settledAt.IsZero() {
		t.Fatal("the settle step never ran")
	}
	// The mark comes with the first bytes; the step follows it by a beat,
	// well before the painting stops (a full second of it here).
	if took := settledAt.Sub(started); took > 900*time.Millisecond {
		t.Errorf("the settle step ran %v after the start: it waited for quiet rather than the mark", took)
	}
	got, err := os.ReadFile(seen)
	if err != nil || string(got) != "keys" {
		t.Errorf("the client read %q, %v; want the keys the settle step wrote", got, err)
	}
}

// §8.10 A settle step that fails ends the attach with its error: a client
// left showing the wrong workspace is worse than none.
func TestASettleFailureEndsTheAttach(t *testing.T) {
	attachment := backend.Attachment{
		Cmd:    exec.Command("sh", "-c", "printf painted; exec sleep 60"),
		Settle: func(context.Context, io.Writer, backend.Expect) error { return errors.New("no such workspace") },
	}
	errOut := &strings.Builder{}
	type result struct {
		code int
		err  error
	}
	results := make(chan result, 1)
	go func() {
		code, err := engine.Attach(context.Background(), attachment,
			engine.AttachIO{Out: discard(t), Err: errOut}, backend.AttachSpec{Role: backend.RoleController}, nil)
		results <- result{code, err}
	}()
	select {
	case r := <-results:
		if r.err == nil || !strings.Contains(r.err.Error(), "no such workspace") {
			t.Errorf("Attach returned %d, %v; want the settle step's error", r.code, r.err)
		}
		if !strings.Contains(errOut.String(), "could not be brought") {
			t.Errorf("stderr %q says nothing about the failed step", errOut.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the attach kept running after its settle step failed")
	}
}

// §8.3 Two controls in one read are both taken, a control split across two
// reads is held for its end, and a run of the prefix that never ends within
// a target's length is ordinary bytes.
func TestControlsAreParsedOneAfterAnotherAndAcrossReads(t *testing.T) {
	verb, payload, before, after, state := engine.ParseControl("a\x1b]olympus;resize;120;40\x07b\x1b]olympus;go;w8\x07c")
	if state != engine.ControlFound || verb != "resize" || payload != "120;40" || before != "a" {
		t.Fatalf("first control: %q %q before %q state %v", verb, payload, before, state)
	}
	verb, payload, before, after, state = engine.ParseControl(after)
	if state != engine.ControlFound || verb != "go" || payload != "w8" || before != "b" || after != "c" {
		t.Fatalf("second control: %q %q before %q after %q state %v", verb, payload, before, after, state)
	}
	_, _, before, after, state = engine.ParseControl("typed\x1b]olympus;go;w")
	if state != engine.ControlPartial || before != "typed" || after != "\x1b]olympus;go;w" {
		t.Errorf("a control cut by the read: before %q after %q state %v", before, after, state)
	}
	long := "\x1b]olympus;" + strings.Repeat("x", 600)
	if _, _, before, _, state = engine.ParseControl(long); state != engine.ControlNone || before != long {
		t.Errorf("an unterminated run past a target's length was not handed back as bytes: state %v", state)
	}
}

// §8.10 A go control moves the client in the stream's own order — what was
// typed before it went before, what was typed after waits — and nothing at
// all is forwarded before the client has settled on its first target.
func TestAGoControlRunsInTheStreamsOrderAfterSettle(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	var mu sync.Mutex
	var moved []string
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf painted; dd bs=1 count=7 of="+seen+" 2>/dev/null; sleep 0.3"),
		Settle: func(_ context.Context, keys io.Writer, _ backend.Expect) error {
			_, err := keys.Write([]byte("S"))
			return err
		},
		Go: func(_ context.Context, target string, keys io.Writer, _ backend.Expect) error {
			mu.Lock()
			moved = append(moved, target)
			mu.Unlock()
			_, err := keys.Write([]byte("G"))
			return err
		},
	}
	// Written before the client has painted, let alone settled: it must
	// still land after the settle step's key.
	if _, err := w.WriteString("ab\x1b]olympus;go;w2\x07cd\x1b]olympus;go;w3\x07"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{In: in, Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	_ = w.Close()
	got, err := os.ReadFile(seen)
	if err != nil || string(got) != "SabGcdG" {
		t.Errorf("the client read %q, %v; want the settle key, then the bytes and moves in order", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(moved, ",") != "w2,w3" {
		t.Errorf("moved to %v, want w2 then w3", moved)
	}
}

// §8.10 A go that fails ends the attach with its error, as a failed settle
// does: the client is not on the target the caller thinks it is.
func TestAGoFailureEndsTheAttach(t *testing.T) {
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "printf painted; exec sleep 60"),
		Go: func(context.Context, string, io.Writer, backend.Expect) error {
			return errors.New("no such workspace w9")
		},
	}
	errOut := &strings.Builder{}
	type result struct {
		code int
		err  error
	}
	results := make(chan result, 1)
	go func() {
		code, err := engine.Attach(context.Background(), attachment,
			engine.AttachIO{In: in, Out: discard(t), Err: errOut}, backend.AttachSpec{Role: backend.RoleController}, nil)
		results <- result{code, err}
	}()
	time.Sleep(300 * time.Millisecond)
	if _, err := w.WriteString("\x1b]olympus;go;w9\x07"); err != nil {
		t.Fatalf("write: %v", err)
	}
	select {
	case r := <-results:
		if r.err == nil || !strings.Contains(r.err.Error(), "no such workspace w9") {
			t.Errorf("Attach returned %d, %v; want the go's error", r.code, r.err)
		}
		if !strings.Contains(errOut.String(), "detached") {
			t.Errorf("the operator was not told: %q", errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the attach did not end on the failed go")
	}
	_ = w.Close()
}

// §8.10 A focus control runs in the stream's order as a go does, and one the
// backend cannot honour is dropped and said, with the bytes around it kept.
func TestAFocusControlRunsInOrderAndAnUnsupportedOneIsDropped(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	var mu sync.Mutex
	var focused []string
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf painted; dd bs=1 count=5 of="+seen+" 2>/dev/null; sleep 0.3"),
		Focus: func(_ context.Context, target string, keys io.Writer, _ backend.Expect) error {
			mu.Lock()
			focused = append(focused, target)
			mu.Unlock()
			if target == "w9:p9" {
				return backend.Errorf(backend.CodeUnsupported, "no pane focus here")
			}
			_, err := keys.Write([]byte("F"))
			return err
		},
	}
	errOut := &strings.Builder{}
	if _, err := w.WriteString("a\x1b]olympus;focus;w2:p1\x07b\x1b]olympus;focus;w9:p9\x07cd"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{In: in, Out: discard(t), Err: errOut}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	_ = w.Close()
	if got, _ := os.ReadFile(seen); string(got) != "aFbcd" {
		t.Errorf("the client read %q, want the bytes with the focus in its place", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(focused, ",") != "w2:p1,w9:p9" {
		t.Errorf("focused %v, want w2:p1 then w9:p9", focused)
	}
	if !strings.Contains(errOut.String(), "focus ignored") {
		t.Errorf("the operator was not told of the dropped focus: %q", errOut.String())
	}
}

// §8.10 An attach that cannot be moved drops a go and says so, and the
// bytes around it still reach the client.
func TestAGoOnAnUnmovableAttachIsIgnored(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf painted; dd bs=1 count=2 of="+seen+" 2>/dev/null; sleep 0.3"),
	}
	errOut := &strings.Builder{}
	if _, err := w.WriteString("a\x1b]olympus;go;w2\x07b"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{In: in, Out: discard(t), Err: errOut}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	_ = w.Close()
	if got, _ := os.ReadFile(seen); string(got) != "ab" {
		t.Errorf("the client read %q, want the bytes around the dropped go", got)
	}
	if !strings.Contains(errOut.String(), "cannot be moved") {
		t.Errorf("the operator was not told: %q", errOut.String())
	}
}

// §8.10 A walk expects the client's answer to a press — the title it paints
// as it lands — registered before the press, and learns within a beat
// whether the press was read.
func TestASettleStepSeesTheClientsAnswerToItsKey(t *testing.T) {
	var mu sync.Mutex
	var answered, unanswered bool
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "stty raw -echo; printf 'setup\033[>7u'; dd bs=1 count=1 2>/dev/null; printf '\033]0;box: two\007'; sleep 0.4"),
		Settle: func(_ context.Context, keys io.Writer, expect backend.Expect) error {
			seen := expect([]byte(": two"))
			if _, err := keys.Write([]byte("k")); err != nil {
				return err
			}
			a := seen(2 * time.Second)
			u := expect([]byte(": three"))(200 * time.Millisecond)
			mu.Lock()
			answered, unanswered = a, u
			mu.Unlock()
			return nil
		},
		SettleAfter: []byte("[>7u"),
	}
	if _, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil); err != nil {
		t.Fatalf("Attach: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !answered {
		t.Error("the title the client painted after the key was not seen")
	}
	if unanswered {
		t.Error("a title the client never painted was reported seen")
	}
}

// §8.10 The attachment's cleanup runs after its settle step has returned. A
// client that exits mid-settle used to have its cleanup run beside a settle
// still steering the server: herdr's cleanup drops the walk lock, and the rest
// of the walk then moved the focus under another attach that held it.
func TestCleanupWaitsForASettleStepStillRunning(t *testing.T) {
	var mu sync.Mutex
	var settleEnded, cleanedAt time.Time
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "printf painted; sleep 0.3"),
		Settle: func(ctx context.Context, _ io.Writer, _ backend.Expect) error {
			<-ctx.Done()
			time.Sleep(50 * time.Millisecond)
			mu.Lock()
			settleEnded = time.Now()
			mu.Unlock()
			return ctx.Err()
		},
		Cleanup: func() error {
			mu.Lock()
			cleanedAt = time.Now()
			mu.Unlock()
			return nil
		},
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = engine.Attach(context.Background(), attachment,
			engine.AttachIO{Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the attach did not return after its client exited")
	}
	mu.Lock()
	defer mu.Unlock()
	if settleEnded.IsZero() || cleanedAt.IsZero() {
		t.Fatalf("settle ended %v, cleanup ran %v; want both", settleEnded, cleanedAt)
	}
	if cleanedAt.Before(settleEnded) {
		t.Errorf("the cleanup ran %v before the settle step returned", settleEnded.Sub(cleanedAt))
	}
}

// §8.3 A control is never written into the session, even where a read ends
// inside its opening bytes. The input is read 4096 bytes at a time, so a
// control starting four bytes before that boundary arrives in two pieces.
func TestAControlWhosePrefixIsCutByARead(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	filler := strings.Repeat("a", 4092)
	in, feed, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	if _, err := feed.WriteString(filler + "\x1b]olympus;resize;100;40\x07world"); err != nil {
		t.Fatalf("feeding: %v", err)
	}
	_ = feed.Close()
	attachment := backend.Attachment{
		Cmd:    exec.Command("sh", "-c", "stty raw -echo; printf ready; dd bs=1 count=4097 of="+seen+" 2>/dev/null"),
		Settle: func(context.Context, io.Writer, backend.Expect) error { return nil },
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = engine.Attach(context.Background(), attachment,
			engine.AttachIO{In: in, Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the client never read what it was sent")
	}
	got, _ := os.ReadFile(seen)
	if want := filler + "world"; string(got) != want {
		t.Errorf("the session read %q after the filler, want %q", strings.TrimPrefix(string(got), filler), "world")
	}
}

// §8.10 A client that ends while a go is under way ends the attach at once,
// with its own status: the go was waiting for a client that has left.
func TestAClientThatEndsDuringAGoEndsTheAttach(t *testing.T) {
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer in.Close()
	defer w.Close()
	asked := make(chan struct{})
	attachment := backend.Attachment{
		Cmd: exec.Command("sh", "-c", "printf painted; sleep 0.5; exit 0"),
		Go: func(ctx context.Context, _ string, _ io.Writer, _ backend.Expect) error {
			close(asked)
			<-ctx.Done()
			return ctx.Err()
		},
	}
	if _, err := w.WriteString("\x1b]olympus;go;w2\x07"); err != nil {
		t.Fatalf("write: %v", err)
	}
	began := time.Now()
	code, err := engine.Attach(context.Background(), attachment,
		engine.AttachIO{In: in, Out: discard(t)}, backend.AttachSpec{Role: backend.RoleController}, nil)
	if code != 0 || err != nil {
		t.Errorf("Attach returned %d, %v; want the client's own exit", code, err)
	}
	select {
	case <-asked:
	default:
		t.Error("the go was never asked for")
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("the attach took %s to end after its client", took)
	}
}
