package olympus

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/husniadil/olympus/backend"
)

// liveTmux opens an Olympus on a private tmux server, and a way to ask that
// server directly.
func liveTmux(t *testing.T) (*Olympus, string, func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	dir, err := os.MkdirTemp(os.TempDir(), "olyt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "t.sock")
	t.Cleanup(func() { _ = exec.Command("tmux", "-S", socket, "kill-server").Run() })
	ol, err := Open(WithBackend("tmux"), WithSocketPath(socket))
	if err != nil {
		t.Fatal(err)
	}
	return ol, socket, func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-S", socket}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
}

// §2.11, §8.10: a window target passes the presence gate, which asks about the
// session, and a missing window or session is still not-found.
func TestFocusAndRenameTakeAWindowTargetOnTmux(t *testing.T) {
	ol, _, tmux := liveTmux(t)
	ctx := context.Background()
	if _, err := ol.Session(ctx, "base"); err != nil {
		t.Fatal(err)
	}
	tmux("new-window", "-d", "-t", "=base:", "-n", "second")

	if err := ol.Focus(ctx, "base:second"); err != nil {
		t.Fatalf("focusing a window: %v", err)
	}
	if got := tmux("display-message", "-p", "-t", "=base:", "#{window_name}"); got != "second" {
		t.Errorf("after the focus the session shows %q, want second", got)
	}
	if err := ol.Rename(ctx, "base:second", "third"); err != nil {
		t.Fatalf("renaming a window: %v", err)
	}
	if got := tmux("display-message", "-p", "-t", "=base:", "#{window_name}"); got != "third" {
		t.Errorf("after the rename the window is %q, want third", got)
	}
	for _, target := range []string{"base:nine", "nobody:third"} {
		if err := ol.Focus(ctx, target); backend.CodeOf(err) != backend.CodeSessionNotFound {
			t.Errorf("focusing %s: %v, want %s", target, err, backend.CodeSessionNotFound)
		}
		if err := ol.Rename(ctx, target, "x"); backend.CodeOf(err) != backend.CodeSessionNotFound {
			t.Errorf("renaming %s: %v, want %s", target, err, backend.CodeSessionNotFound)
		}
	}
}

// api §5: attached says whether anyone is attached, however many they are.
func TestAttachedHoldsForMoreThanOneClientOnTmux(t *testing.T) {
	ol, socket, tmux := liveTmux(t)
	ctx := context.Background()
	if _, err := ol.Session(ctx, "base"); err != nil {
		t.Fatal(err)
	}
	view, err := ol.CreateView(ctx, "base")
	if err != nil {
		t.Fatal(err)
	}
	attached := func() (session, onView bool) {
		t.Helper()
		sessions, err := ol.Sessions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sessions {
			if s.Name == "base" {
				session = s.Attached
			}
		}
		views, err := ol.Views(ctx, "base")
		if err != nil || len(views) != 1 {
			t.Fatalf("views: %v (%d)", err, len(views))
		}
		return session, views[0].Attached
	}
	if s, v := attached(); s || v {
		t.Fatalf("with no client attached is %v on the session and %v on the view", s, v)
	}
	for n, want := range []string{"1", "2"} {
		for _, name := range []string{"base", view.Name} {
			cmd := exec.Command("tmux", "-S", socket, "attach", "-t", "="+name)
			cmd.Env = append(os.Environ(), "TERM=xterm-256color", "TMUX=")
			f, err := pty.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = f.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() })
			deadline := time.Now().Add(10 * time.Second)
			for tmux("display-message", "-p", "-t", "="+name+":", "#{session_attached}") != want {
				if time.Now().After(deadline) {
					t.Fatalf("client %d never attached to %s", n+1, name)
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		if s, v := attached(); !s || !v {
			t.Errorf("with %s clients each, attached is %v on the session and %v on the view", want, s, v)
		}
	}
}

// §4.7: an atomic send refuses only what has no single submit point. The shell
// rules of a run command do not apply, since nothing is appended to the text.
func TestSendAtomicTakesAnySingleLine(t *testing.T) {
	for _, text := range []string{"it's fine", "look at # 3", "done;", `C:\`, "a &"} {
		f := &fakeBackend{caps: backend.Capabilities{Backend: backend.Zmx}}
		if err := (&Session{ol: fakeOlympus(f), name: "build"}).SendAtomic(context.Background(), text); err != nil {
			t.Errorf("SendAtomic(%q): %v", text, err)
		}
		if f.atomic != 1 {
			t.Errorf("SendAtomic(%q) reached the backend %d times, want 1", text, f.atomic)
		}
	}
	for _, text := range []string{"", "  ", "one\ntwo", "one\rtwo"} {
		f := &fakeBackend{caps: backend.Capabilities{Backend: backend.Zmx}}
		if err := (&Session{ol: fakeOlympus(f), name: "build"}).SendAtomic(context.Background(), text); backend.CodeOf(err) != backend.CodeUsage {
			t.Errorf("SendAtomic(%q): %v, want %s", text, err, backend.CodeUsage)
		}
		if f.atomic != 0 {
			t.Errorf("SendAtomic(%q) reached the backend", text)
		}
	}
}
