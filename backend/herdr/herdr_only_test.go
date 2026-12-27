package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/husniadil/olympus/backend"
)

// §2.3.1 A backend that cannot spawn a command refuses it before doing anything.
//
// Before anything, and not merely eventually: the refusal must not depend on a
// server being reachable, or the contract would read differently on a cold host
// than on a warm one. This asserts it against a socket no server could ever
// answer on.
func TestSpawningACommandIsRefusedWithoutTouchingAServer(t *testing.T) {
	t.Parallel()
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))

	_, err := b.Create(context.Background(), backend.CreateSpec{
		Name:    "oly-unit-1",
		Command: []string{"sh", "-c", "sleep 30"},
		Cols:    80,
		Rows:    24,
	})
	if err == nil {
		t.Fatal("creating a session on an argv succeeded")
	}
	if !errors.Is(err, backend.ErrUnsupported) {
		t.Errorf("creating a session on an argv is %q, want %q", backend.CodeOf(err), backend.CodeUnsupported)
	}
	if b.Capabilities().SpawnCommand {
		t.Error("the capability says a command can be spawned, but Create refuses one")
	}
}

// §2.7 remain-on-exit is refused the same way, and for the same reason: a pane
// whose process exits is closed, so there is no corpse to inspect.
func TestRemainOnExitIsRefusedWithoutTouchingAServer(t *testing.T) {
	t.Parallel()
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))

	_, err := b.Create(context.Background(), backend.CreateSpec{Name: "oly-unit-2", RemainOnExit: true})
	if !errors.Is(err, backend.ErrUnsupported) {
		t.Errorf("creating with remain-on-exit is %q, want %q", backend.CodeOf(err), backend.CodeUnsupported)
	}
}

// §2.5 The socket path carries a budget, and it is the DERIVED client socket
// that has to fit.
//
// herdr binds two sockets and makes the second by inserting "-client" into the
// first, so a path that fits on its own can still produce one that does not.
// Without this check the failure names neither Olympus nor the path: the server
// exits with a sockaddr_un message and every later call reports no server.
func TestAnOverlongSocketPathIsRejectedByName(t *testing.T) {
	t.Parallel()
	long := filepath.Join(os.TempDir(), strings.Repeat("d", 100), "h.sock")
	b := New(WithSocketPath(long))

	_, err := b.Sessions(context.Background())
	if err == nil {
		t.Fatal("an over-long socket path was accepted")
	}
	if backend.CodeOf(err) != backend.CodeUsage {
		t.Errorf("an over-long socket path is %q, want %q", backend.CodeOf(err), backend.CodeUsage)
	}
	if !strings.Contains(err.Error(), long) {
		t.Errorf("the error %q does not name the path it rejected", err.Error())
	}
}

// §2.9 Configuration and state move WITH the socket, not merely alongside it.
//
// This is the isolation trap this backend pays for: herdr keeps the unnamed
// session's persisted layout in its configuration directory rather than beside
// its socket, so a private socket alone would still have a test server
// overwrite the operator's saved workspaces. The pairing is derived rather than
// configurable so it cannot be half-applied.
func TestStateFollowsTheSocket(t *testing.T) {
	t.Parallel()
	dir := shortDir(t)
	b := New(WithSocketPath(filepath.Join(dir, "h.sock")))

	home := b.StateHome()
	if !strings.HasPrefix(home, dir) {
		t.Errorf("state home %q is not inside the socket's own directory %q", home, dir)
	}
	if home == dir {
		t.Errorf("state home is the socket's directory itself, so herdr's own files would sit beside the socket")
	}
}

// §17.2 The default posture is Olympus's own server, never the operator's.
func TestTheDefaultSocketIsNotTheOperatorsOwn(t *testing.T) {
	t.Parallel()
	got := DefaultSocketPath()
	if !strings.Contains(got, DefaultSocketName) {
		t.Errorf("the default socket %q is not inside Olympus's reserved directory", got)
	}
	if strings.Contains(got, filepath.Join(".config", "herdr")) {
		t.Errorf("the default socket %q is the operator's own server", got)
	}
}

// §8.7 There is no read-only terminal client, so a viewer attach is refused
// rather than downgraded into a controller nobody expects to be one.
func TestAViewerAttachIsRefused(t *testing.T) {
	t.Parallel()
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))

	_, err := b.Attach(context.Background(), "oly-unit-3", backend.AttachSpec{Role: backend.RoleViewer})
	if !errors.Is(err, backend.ErrUnsupported) {
		t.Errorf("a viewer attach is %q, want %q", backend.CodeOf(err), backend.CodeUnsupported)
	}
}

// §3.3 No server running is an empty list, not an error. Asserted against a
// socket nothing has ever bound, so the answer cannot come from a leftover.
func TestListingWithNoServerIsEmpty(t *testing.T) {
	t.Parallel()
	requireHerdrRunnable(t)
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))

	sessions, err := b.Sessions(context.Background())
	if err != nil {
		t.Fatalf("listing with no server running returned an error: %v", err)
	}
	if len(sessions) != 0 {
		t.Errorf("listing with no server running returned %d sessions", len(sessions))
	}
	if got := b.Probe(context.Background(), "oly-unit-4"); got != backend.StateAbsent {
		t.Errorf("probing with no server running is %q, want %q", got, backend.StateAbsent)
	}
}

// §3.4 created_at is derived from the terminal id's embedded timestamp, because
// herdr exposes no creation time anywhere in its API.
//
// Pinned against a real id rather than a synthetic one: the whole risk of the
// derivation is that herdr's format moves, and a fixture invented here would
// only pin what this file already believes. This id came off a live server.
func TestCreatedAtIsDerivedFromTheTerminalID(t *testing.T) {
	t.Parallel()
	// term_65a32838b72772 was allocated at 2026-08-30T00:01:02Z.
	const observed = "term_65a32838b72772"
	const want = 1788022862

	if got := createdAt(observed); got != want {
		t.Errorf("created_at for %s is %d, want %d", observed, got, want)
	}
	// A shape this backend cannot read must produce an implausible epoch
	// rather than a wrong one, so the conformance suite fails loudly instead
	// of the column quietly going zero-ish.
	for _, id := range []string{"", "terminal-7", "term_zzz"} {
		if got := createdAt(id); got != 0 {
			t.Errorf("created_at for an unreadable id %q is %d, want 0", id, got)
		}
	}
}

// §1.1 The spawn hygiene is applied per pane, through the creation request,
// because a pane inherits the SERVER's environment and that is not ours to
// change from a client.
func TestSpawnHygieneTravelsWithTheCreationRequest(t *testing.T) {
	t.Parallel()
	args := strings.Join(spawnEnvArgs(), " ")
	for _, want := range []string{
		"TERM=xterm-256color",
		"TMUX=",
		"TMUX_PANE=",
		"ZMX_SESSION=",
		"ZMX_SESSION_PREFIX=",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("the creation request does not carry %q", want)
		}
	}
	if !strings.Contains(args, "LANG=") {
		t.Error("the creation request does not default LANG")
	}
}

// §1.1 herdr's own session and socket variables are stripped from every
// invocation.
//
// HERDR_SESSION selects a NAMED server whose socket lives under herdr's
// configuration directory. herdr resolves HERDR_SOCKET_PATH first and forces
// the session override off when it is set (src/session.rs:81-83), so this is
// defence rather than a fix — but the ordering is herdr's to change, and the
// consequence of it changing is a test suite driving the operator's live
// session.
func TestHerdrsOwnAddressingVariablesAreStripped(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERDR_SESSION", "operator")
	t.Setenv("HERDR_CLIENT_SOCKET_PATH", "/tmp/somebody-elses-client.sock")

	b := New(WithSocketPath(filepath.Join(dir, "h.sock")))
	env := strings.Join(b.env(invocationEnv()), "\n")
	for _, banned := range []string{"HERDR_SESSION=operator", "HERDR_CLIENT_SOCKET_PATH="} {
		if strings.Contains(env, banned) {
			t.Errorf("an invocation carries %q, which retargets it at a server the caller did not choose", banned)
		}
	}
	if want := "HERDR_SOCKET_PATH=" + filepath.Join(dir, "h.sock"); !strings.Contains(env, want) {
		t.Errorf("an invocation does not carry %q", want)
	}
}

// §1.3 The nesting marker is stripped from an attach client's environment.
// herdr's session client refuses to start inside a herdr pane ("nested herdr
// is disabled by default"), so an Olympus driven from one could never open a
// session client; the marker decides nothing about which server is attached.
func TestTheNestingMarkerIsStrippedFromAnAttachClient(t *testing.T) {
	t.Setenv("HERDR_ENV", "1")
	b := New(WithSocketPath(filepath.Join(t.TempDir(), "h.sock")))
	for _, kv := range b.clientEnv() {
		if hasKey(kv, "HERDR_ENV") {
			t.Fatalf("an attach client carries %q, which makes herdr refuse to start as nested", kv)
		}
	}
}

// Stop is safe against a server that is not running: it is the desired state
// already, and a cleanup that failed for having succeeded would fail every case.
func TestStoppingAServerThatIsNotRunningSucceeds(t *testing.T) {
	t.Parallel()
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.Stop(ctx); err != nil {
		t.Errorf("stopping a server that is not running: %v", err)
	}
}

// shortDir is a private directory whose PATH is short enough for a unix socket.
//
// Deliberately not t.TempDir(): that one embeds the test's name, and the socket
// path budget is small enough that a descriptive name alone exhausts it — which
// is exactly what these tests would then be measuring. Measured: a t.TempDir()
// under macOS leaves 107 bytes for a 103-byte budget before the test has
// contributed anything.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(os.TempDir(), "olyh")
	if err != nil {
		t.Fatalf("creating a private directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// liveBackend brings up a server on a private socket and stops it afterwards.
//
// Stopping is not optional and not best-effort: a leaked server holds a login
// shell open for as long as the machine runs, and these cases start one each.
func liveBackend(t *testing.T) *Herdr {
	t.Helper()
	if testing.Short() {
		t.Skip("driving a real multiplexer; run `make test-full` for this")
	}
	requireHerdrRunnable(t)
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := b.ensureServer(ctx); err != nil {
		t.Fatalf("starting a private server: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer stopCancel()
		if err := b.Stop(stopCtx); err != nil {
			t.Errorf("stopping the test server at %s: %v", b.Scope(), err)
		}
	})
	return b
}

// §17.5 The configuration file is Olympus's only where Olympus wrote it. One the
// caller put there is left alone, so its values are not reported as pins.
func TestACallersOwnConfigurationIsNotReportedAsPinned(t *testing.T) {
	if testing.Short() {
		t.Skip("driving a real multiplexer; run `make test-full` for this")
	}
	requireHerdrRunnable(t)
	b := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))
	if err := os.MkdirAll(filepath.Dir(b.managedConfigPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.managedConfigPath(), []byte("[update]\nversion_check = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := b.ensureServer(ctx); err != nil {
		t.Fatalf("starting a private server: %v", err)
	}
	t.Cleanup(func() {
		if err := b.Stop(context.Background()); err != nil {
			t.Errorf("stopping the test server at %s: %v", b.Scope(), err)
		}
	})
	if got, pinned, err := b.EffectiveOptions(ctx); err != nil || pinned || len(got) != 0 {
		t.Errorf("with the caller's own configuration EffectiveOptions = %v, %v, %v; want nothing, not pinned", got, pinned, err)
	}

	// Olympus's own file is still its own once a caller adds to it.
	own := liveBackend(t)
	f, err := os.OpenFile(own.managedConfigPath(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[keys]\nprefix = \"alt+a\"\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, pinned, err := own.EffectiveOptions(ctx); err != nil || !pinned || len(got) != 2 {
		t.Errorf("with Olympus's own configuration EffectiveOptions = %v, %v, %v; want both pins", got, pinned, err)
	}
}

// raw runs a herdr command against a backend's server, the way something that
// is not Olympus would.
func raw(t *testing.T, b *Herdr, args ...string) string {
	t.Helper()
	cmd := exec.Command("herdr", args...)
	cmd.Env = b.env(invocationEnv())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("herdr %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// §3.6 A workspace nothing made through Olympus is still a session, addressed
// by its id and by whatever label herdr gave it.
//
// This is the case the backend exists for. The workspaces worth driving are
// usually the ones something else created — a box's own headless herdr, a
// human's `workspace create`, another tool's fleet — and none of them carry a
// label Olympus chose. herdr labels a workspace from its directory when nobody
// names it (measured: "~" for the home directory, "tmp" for /tmp), so the
// session is named by that label, and by its id in every case.
func TestAWorkspaceNobodyMadeThroughOlympusIsASession(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()

	// Created the way anything that is not Olympus creates one: no label of
	// Olympus's choosing. A headless server may boot with no workspace at all
	// (measured: a fresh server in a clean environment lists zero), so the
	// created one is found by the id herdr answered with rather than by
	// counting.
	created := raw(t, b, "workspace", "create", "--no-focus")
	var reply struct {
		Result struct {
			Workspace workspaceRow `json:"workspace"`
			RootPane  paneRow      `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(created), &reply); err != nil || reply.Result.Workspace.WorkspaceID == "" {
		t.Fatalf("workspace create answered no workspace id: %v\n%s", err, created)
	}
	pane := reply.Result.RootPane
	target := reply.Result.Workspace.WorkspaceID

	// herdr reads the label from the directory the shell is in at that moment,
	// so the one create answered may be gone by now. The listing is held to
	// what herdr says on both sides of it.
	label := func() string {
		t.Helper()
		var reply struct {
			Result struct {
				Workspace workspaceRow `json:"workspace"`
			} `json:"result"`
		}
		out := raw(t, b, "workspace", "get", target)
		if err := json.Unmarshal([]byte(out), &reply); err != nil {
			t.Fatalf("workspace get: %v\n%s", err, out)
		}
		return displayName(reply.Result.Workspace)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		before := label()
		sessions, err := b.Sessions(ctx)
		if err != nil {
			t.Fatalf("Sessions: %v", err)
		}
		i := slices.IndexFunc(sessions, func(s backend.Session) bool { return s.ID == target })
		if i < 0 {
			t.Fatalf("the workspace %s is not listed among %d sessions", target, len(sessions))
		}
		if after := label(); before == after {
			if sessions[i].Name != after {
				t.Errorf("workspace %s is named %q, want its label or id %q", target, sessions[i].Name, after)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the label of %s never settled", target)
		}
	}

	if got := b.Probe(ctx, target); got != backend.StatePresent {
		t.Errorf("probing a workspace by id is %q, want %q", got, backend.StatePresent)
	}
	panes, err := b.Panes(ctx, target)
	if err != nil {
		t.Fatalf("Panes(%s): %v", target, err)
	}
	if len(panes) != 1 || panes[0].SessionID != target || panes[0].ID != pane.PaneID || panes[0].WindowIndex != 1 {
		t.Errorf("a pane listing for %s reports %+v; want its one root pane in window 1", target, panes)
	}

	// Driven by workspace id, which acts on the pane the workspace shows.
	warmShell(t, b, target)
	if err := b.SendAtomic(ctx, target, `printf 'unlabelled-%d\n' 4`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	waitForScreen(t, b, target, "unlabelled-4")
	// And by pane id, which is the same pane.
	waitForScreen(t, b, pane.PaneID, "unlabelled-4")

	// And attached, which is the operation that has to turn a workspace into
	// the server-owned terminal behind the pane it shows.
	attachAndType(t, b, target, "attached-by-id")

	if err := b.Kill(ctx, target); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if got := b.Probe(ctx, target); got != backend.StateAbsent {
		t.Errorf("a killed workspace probes %q, want %q", got, backend.StateAbsent)
	}
	if got := b.Probe(ctx, pane.PaneID); got != backend.StateAbsent {
		t.Errorf("the pane of a killed workspace probes %q, want %q", got, backend.StateAbsent)
	}
}

// §3.6 A session spans every pane of its workspace, in every tab. Driving the
// session drives the pane it is showing; stopping it takes every pane with it.
func TestAWorkspaceSessionSpansItsPanes(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	created, err := b.Create(ctx, backend.CreateSpec{Name: "span"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !backend.IndexedWorkspaceID(created.ID) {
		t.Fatalf("the created session's id is %q, want a workspace id", created.ID)
	}

	sessions, err := b.Sessions(ctx)
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}
	var found bool
	for _, s := range sessions {
		if s.Name == "span" && s.ID == created.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the created workspace is not listed by label and id: %+v", sessions)
	}

	root, err := b.Panes(ctx, "span")
	if err != nil || len(root) != 1 {
		t.Fatalf("Panes(span) = %v, %v; want the one root pane", root, err)
	}
	split := raw(t, b, "pane", "split", root[0].ID, "--direction", "down", "--no-focus")
	var reply struct {
		Result struct {
			Pane paneRow `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(split), &reply); err != nil || reply.Result.Pane.PaneID == "" {
		t.Fatalf("pane split answered no pane id: %v\n%s", err, split)
	}
	second := reply.Result.Pane.PaneID
	tab := raw(t, b, "tab", "create", "--workspace", created.ID, "--no-focus")
	var tabReply struct {
		Result struct {
			Tab      tabRow  `json:"tab"`
			RootPane paneRow `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(tab), &tabReply); err != nil || tabReply.Result.Tab.TabID == "" {
		t.Fatalf("tab create answered no tab id: %v\n%s", err, tab)
	}

	panes, err := b.Panes(ctx, "span")
	if err != nil {
		t.Fatalf("Panes(span): %v", err)
	}
	windows := map[string]int{}
	for _, p := range panes {
		if p.SessionName != "span" || p.SessionID != created.ID {
			t.Errorf("pane %s names session %q/%q, want span/%s", p.ID, p.SessionName, p.SessionID, created.ID)
		}
		windows[p.ID] = p.WindowIndex
	}
	want := map[string]int{root[0].ID: 1, second: 1, tabReply.Result.RootPane.PaneID: 2}
	if len(windows) != len(want) {
		t.Fatalf("Panes(span) lists %v, want %v", windows, want)
	}
	for id, index := range want {
		if windows[id] != index {
			t.Errorf("pane %s is in window %d, want %d", id, windows[id], index)
		}
	}
	tabPanes, err := b.Panes(ctx, tabReply.Result.Tab.TabID)
	if err != nil || len(tabPanes) != 1 || tabPanes[0].ID != tabReply.Result.RootPane.PaneID {
		t.Errorf("Panes(tab) = %v, %v; want the tab's one pane", tabPanes, err)
	}

	// Typing into the session lands in the pane the workspace shows — the
	// root, which the split left focused — and not in the other pane.
	warmShell(t, b, "span")
	if err := b.SendAtomic(ctx, "span", `printf 'span-%d\n' 5`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	waitForScreen(t, b, root[0].ID, "span-5")
	if screenHas(t, b, second, "span-5", time.Second) {
		t.Errorf("text typed into the workspace reached the pane it was not showing")
	}
	// A pane target reaches exactly that pane.
	warmShell(t, b, second)
	if err := b.SendAtomic(ctx, second, `printf 'second-%d\n' 6`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	waitForScreen(t, b, second, "second-6")
	if screenHas(t, b, root[0].ID, "second-6", time.Second) {
		t.Errorf("text typed into a pane reached the workspace's focused pane instead")
	}

	// A status on the workspace is the workspace's; a pane's is its own.
	if err := b.SetStatus(ctx, "span", "reviewing"); err != nil {
		t.Fatalf("SetStatus(span): %v", err)
	}
	if err := b.SetStatus(ctx, second, "idle"); err != nil {
		t.Fatalf("SetStatus(%s): %v", second, err)
	}
	if got, _ := b.Status(ctx, "span"); got != "reviewing" {
		t.Errorf("Status(span) = %q, want %q", got, "reviewing")
	}
	if got, _ := b.Status(ctx, second); got != "idle" {
		t.Errorf("Status(%s) = %q, want %q", second, got, "idle")
	}

	// Stopping the session takes every pane, in every tab.
	if err := b.Kill(ctx, "span"); err != nil {
		t.Fatalf("Kill(span): %v", err)
	}
	for _, target := range []string{"span", created.ID, root[0].ID, second, tabReply.Result.Tab.TabID, tabReply.Result.RootPane.PaneID} {
		if got := b.Probe(ctx, target); got != backend.StateAbsent {
			t.Errorf("after stopping the session %s probes %q, want %q", target, got, backend.StateAbsent)
		}
	}
}

// §2.9.1 A server this handle did not start is driven, never started and never
// stopped.
//
// The whole reason this backend can be pointed at an existing server is that
// something else owns it — a box's headless herdr with a fleet of agents in it,
// or the operator's own. Reading, driving and attaching must all work there;
// stopping must not, because it would take every pane on it down including
// every one the caller never mentioned.
func TestAServerThisHandleDidNotStartIsDrivenButNotStopped(t *testing.T) {
	owner := liveBackend(t)
	ctx := context.Background()

	// A second handle on the same socket, which is exactly what a consumer
	// pointed at a box's own herdr holds.
	foreign := New(WithSocketPath(owner.Scope()))
	if foreign.startedTheServer() {
		t.Fatal("a handle that started nothing claims it started the server")
	}
	// Give the server a pane the way something that is not Olympus would;
	// a headless server does not necessarily boot with one.
	raw(t, owner, "workspace", "create", "--no-focus")

	sessions, err := foreign.Sessions(ctx)
	if err != nil {
		t.Fatalf("listing a foreign server: %v", err)
	}
	if len(sessions) == 0 {
		t.Fatal("a foreign server with a pane on it listed nothing")
	}
	target := sessions[0].Name

	if _, err := foreign.Screen(ctx, target, backend.ScreenOpts{}); err != nil {
		t.Fatalf("capturing on a foreign server: %v", err)
	}
	warmShell(t, foreign, target)
	if err := foreign.SendAtomic(ctx, target, `printf 'foreign-%d\n' 9`); err != nil {
		t.Fatalf("driving a foreign server: %v", err)
	}
	waitForScreen(t, foreign, target, "foreign-9")
	attachAndType(t, foreign, target, "attached-foreign")

	// Creation must not start a second server, and must not pin anything.
	//
	// The pins are checked by MODIFICATION TIME rather than by absence: both
	// handles address one socket and therefore derive one state directory, so
	// the file the owner wrote when it booted the server is legitimately
	// there. What must not happen is this handle writing it again — which is
	// what would happen for a real foreign server, whose directory holds no
	// such file and never read one.
	pinned, err := os.Stat(foreign.managedConfigPath())
	if err != nil {
		t.Fatalf("the owner's own server was started without its pins: %v", err)
	}
	if _, err := foreign.Create(ctx, backend.CreateSpec{Name: "oly-foreign-created"}); err == nil {
		t.Cleanup(func() { _ = foreign.Kill(context.Background(), "oly-foreign-created") })
	} else {
		t.Fatalf("creating a session on a foreign server: %v", err)
	}
	if foreign.startedTheServer() {
		t.Error("creating a session on a server that was already answering recorded it as ours")
	}
	if after, err := os.Stat(foreign.managedConfigPath()); err != nil || !after.ModTime().Equal(pinned.ModTime()) {
		t.Errorf("a handle that started nothing rewrote the managed configuration")
	}

	// And the refusal this whole mode rests on.
	err = foreign.Stop(ctx)
	if err == nil {
		t.Fatal("a handle stopped a server it did not start, taking every pane on it down")
	}
	if backend.CodeOf(err) != backend.CodeConflict {
		t.Errorf("stopping a foreign server is %q, want %q", backend.CodeOf(err), backend.CodeConflict)
	}
	if owner.Probe(ctx, target) == backend.StateAbsent {
		t.Error("the refused stop still took the server down")
	}

	// The attach client is the one invocation whose configuration directory
	// decides behaviour, so a foreign server's must not be overridden.
	attachment, err := foreign.Attach(ctx, target, backend.AttachSpec{Role: backend.RoleController})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	for _, kv := range attachment.Cmd.Env {
		if strings.HasPrefix(kv, "XDG_CONFIG_HOME=") && strings.Contains(kv, foreign.StateHome()) {
			t.Errorf("an attach onto a foreign server imposes Olympus's own configuration directory: %s", kv)
		}
	}
}

// warmShell blocks until the pane's shell has provably executed something.
//
// Expansion-based on purpose: PTY echo paints typed bytes onto the screen, so a
// literal string appearing there proves only that it was typed (§16).
func warmShell(t *testing.T, b *Herdr, target string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		if err := b.SendAtomic(ctx, target, `printf 'ready-%d\n' 7`); err != nil {
			t.Fatalf("warming %s: %v", target, err)
		}
		if screenHas(t, b, target, "ready-7", 2*time.Second) {
			return
		}
	}
	t.Fatalf("warming %s: the shell never executed a command", target)
}

func waitForScreen(t *testing.T, b *Herdr, target, want string) {
	t.Helper()
	if !screenHas(t, b, target, want, 20*time.Second) {
		capture, _ := b.Screen(context.Background(), target, backend.ScreenOpts{})
		t.Fatalf("waiting for %q on %s: never appeared. Screen was:\n%s", want, target, capture.Text)
	}
}

func screenHas(t *testing.T, b *Herdr, target, want string, budget time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(budget)
	for {
		capture, err := b.Screen(context.Background(), target, backend.ScreenOpts{})
		if err == nil && strings.Contains(capture.Text, want) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// attachAndType runs a real attach client in a PTY and types through it.
//
// Asserting on the returned command's argv would prove only that a pane id was
// translated into a terminal id. What has to hold is that the client reaches
// the pane and that keystrokes arrive there, which is only observable by
// running it — and it is the operation a caller pointed at somebody else's
// server most wants to work.
func attachAndType(t *testing.T, b *Herdr, target, marker string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	attachment, err := b.Attach(ctx, target, backend.AttachSpec{Role: backend.RoleController, Supersede: true})
	if err != nil {
		t.Fatalf("Attach(%s): %v", target, err)
	}
	defer func() { _ = attachment.Close() }()

	file, err := pty.StartWithSize(attachment.Cmd, &pty.Winsize{Cols: 100, Rows: 30})
	if err != nil {
		t.Fatalf("running the attach client: %v", err)
	}
	defer func() {
		_ = file.Close()
		if attachment.Cmd.Process != nil {
			_ = attachment.Cmd.Process.Kill()
		}
		_ = attachment.Cmd.Wait()
	}()
	// The client has to finish its handshake and paint before a keystroke
	// means anything; a write into a client that is not reading yet is lost.
	go func() { _, _ = io.Copy(io.Discard, file) }()
	time.Sleep(2 * time.Second)

	if _, err := file.Write([]byte("printf '" + marker + "-%d\\n' 3\r")); err != nil {
		t.Fatalf("typing through the attach client: %v", err)
	}
	waitForScreen(t, b, target, marker+"-3")
}

// §5.2 A history depth counts scrollback ABOVE the visible screen.
//
// herdr's own `--lines` counts from the bottom of the grid, screen included, so
// handing it the requested depth verbatim returned FEWER lines than a plain
// capture whenever the depth was shorter than the viewport. Measured before
// the fix: a 39-row screen, a request for 10 lines of history, 10 lines back.
func TestAHistoryDepthIsCountedAboveTheVisibleScreen(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	const name = "oly-history-depth"
	if _, err := b.Create(ctx, backend.CreateSpec{Name: name, Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = b.Kill(context.Background(), name) })
	warmShell(t, b, name)
	if err := b.SendAtomic(ctx, name, `clear; for i in $(seq 1 60); do echo depth-$i; done`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	waitForScreen(t, b, name, "depth-60")

	visible, err := b.Screen(ctx, name, backend.ScreenOpts{})
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	withHistory, err := b.Screen(ctx, name, backend.ScreenOpts{HistoryLines: 5})
	if err != nil {
		t.Fatalf("Screen with history: %v", err)
	}
	count := func(s string) int { return len(strings.Split(strings.TrimRight(s, "\n"), "\n")) }
	if got, want := count(withHistory.Text), count(visible.Text); got < want {
		t.Errorf("5 lines of history returned %d lines, fewer than the %d-line visible screen", got, want)
	}
	if !strings.Contains(withHistory.Text, "depth-60") {
		t.Error("a capture with history lost the bottom of the visible screen")
	}
}

// §5.6 A follow that the server ends is an error, never a clean end of stream.
//
// The observe stream carries a `terminal.closed` envelope when the terminal is
// gone or the server is shutting down, and it exits 0 having said so. Skipping
// it with the other non-frame envelopes handed the caller io.EOF, which reads
// as "no more output" when the truth was "no longer watching".
func TestAClosedFollowReportsWhyItEnded(t *testing.T) {
	t.Parallel()
	frames := `{"type":"terminal.frame","bytes":"aGVsbG8="}` + "\n" +
		`{"type":"terminal.closed","reason":"terminal target term_x not found"}` + "\n"
	reader, writer := io.Pipe()
	go decodeFrames(strings.NewReader(frames), writer, func() error { return nil })
	got, err := io.ReadAll(reader)
	if string(got) != "hello" {
		t.Errorf("frames before the close decoded to %q, want %q", got, "hello")
	}
	if err == nil || !strings.Contains(err.Error(), "term_x not found") {
		t.Errorf("a closed follow ended with %v, want the server's reason", err)
	}
}

// §5.6 An observe client that fails is an error at the end of the stream,
// never a clean end: a pane that closed between resolving it and observing it
// makes the client exit non-zero with nothing on stdout.
func TestAFailedObserveEndsTheFollowWithItsError(t *testing.T) {
	t.Parallel()
	frames := `{"type":"terminal.frame","bytes":"aGVsbG8="}` + "\n"
	reader, writer := io.Pipe()
	go decodeFrames(strings.NewReader(frames), writer, func() error { return errors.New("exit status 1") })
	got, err := io.ReadAll(reader)
	if string(got) != "hello" {
		t.Errorf("frames before the failure decoded to %q, want %q", got, "hello")
	}
	if err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("a failed observe ended with %v, want its error", err)
	}
}

// §3.6 A process inside a pane is told the name of the WORKSPACE that owns it
// — the same name a listing gives that workspace — so `self` inside a pane and
// `ls` outside it agree about what the session is called.
func TestSessionOfAPaneIsItsWorkspace(t *testing.T) {
	b := liveBackend(t)
	created, err := b.Create(context.Background(), backend.CreateSpec{Name: "owner"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	panes, err := b.Panes(context.Background(), created.Name)
	if err != nil || len(panes) != 1 {
		t.Fatalf("Panes(%s) = %v, %v; want one pane", created.Name, panes, err)
	}

	name, err := b.SessionOf(context.Background(), panes[0].ID)
	if err != nil {
		t.Fatalf("SessionOf(%s): %v", panes[0].ID, err)
	}
	if name != "owner" {
		t.Errorf("SessionOf(%s) = %q, want the workspace's name %q", panes[0].ID, name, "owner")
	}
}

// §2.9 A handle that LOST the race to start a server has not started one.
//
// Two handles on one empty socket both see nothing answering and both spawn a
// server; herdr refuses the second with "already running" and it exits. Before
// the fix the loser had already recorded the server as its own, so its Stop
// would have taken the winner's server down with every pane on it. This drives
// the loser's spawn directly against a server that is already up, which is
// exactly the state the race leaves it in.
func TestALostStartRaceDoesNotClaimTheServer(t *testing.T) {
	owner := liveBackend(t)
	ctx := context.Background()
	loser := New(WithSocketPath(owner.socketPath))

	if err := loser.startServer(ctx); err != nil {
		t.Fatalf("startServer against a live socket: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for loser.startedTheServer() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if loser.startedTheServer() {
		t.Fatal("the handle whose server exited still claims to have started the one answering")
	}
	err := loser.Stop(ctx)
	if !errors.Is(err, backend.ErrConflict) {
		t.Errorf("Stop from the loser is %v, want %q", err, backend.CodeConflict)
	}
	if !owner.serverAnswers(ctx) {
		t.Fatal("the winner's server is gone")
	}
}

// §3.4 The window index of a pane in the tenth tab is 10, not 0.
//
// herdr spells a tab number as a public number, so the tenth tab of a
// workspace is "w1:tA". Measured on a private server.
func TestTheTenthTabHasWindowIndexTen(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()

	created, err := b.Create(ctx, backend.CreateSpec{Name: "tabs"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	var tenth string
	for i := 0; i < 9; i++ {
		out := raw(t, b, "tab", "create", "--workspace", strings.SplitN(created.ID, ":", 2)[0])
		var reply struct {
			Result struct {
				Tab struct {
					TabID string `json:"tab_id"`
				} `json:"tab"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &reply); err != nil || reply.Result.Tab.TabID == "" {
			t.Fatalf("tab create answered no tab id: %v\n%s", err, out)
		}
		tenth = reply.Result.Tab.TabID
	}
	if !strings.HasSuffix(tenth, ":tA") {
		t.Fatalf("the tenth tab is %q, expected it to be spelled tA", tenth)
	}

	panes, err := b.Panes(ctx, "")
	if err != nil {
		t.Fatalf("Panes: %v", err)
	}
	var found bool
	for _, p := range panes {
		if strings.HasPrefix(p.ID, strings.TrimSuffix(tenth, "tA")) && p.WindowIndex == 10 {
			found = true
		}
	}
	if !found {
		t.Errorf("no pane reports window index 10 for tab %s; rows: %+v", tenth, panes)
	}
}

// A session row says whether its workspace is the one the server is showing:
// the focus every session client on the server displays. Steering one
// workspace clears the other.
func TestSessionsMarkTheFocusedWorkspace(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	create := func() string {
		var reply struct {
			Result struct {
				Workspace workspaceRow `json:"workspace"`
			} `json:"result"`
		}
		out := raw(t, b, "workspace", "create", "--no-focus")
		if err := json.Unmarshal([]byte(out), &reply); err != nil || reply.Result.Workspace.WorkspaceID == "" {
			t.Fatalf("workspace create answered no workspace id: %v\n%s", err, out)
		}
		return reply.Result.Workspace.WorkspaceID
	}
	first := create()
	second := create()
	if err := b.Focus(ctx, first); err != nil {
		t.Fatalf("Focus(%s): %v", first, err)
	}
	focusedOf := func() map[string]bool {
		sessions, err := b.Sessions(ctx)
		if err != nil {
			t.Fatalf("Sessions: %v", err)
		}
		m := map[string]bool{}
		for _, s := range sessions {
			m[s.ID] = s.Focused
		}
		return m
	}
	// What the flag must say depends on whether every client on this server
	// shows one workspace (§3.4). Below 0.9.0 it follows the steering; from
	// 0.9.0 no row carries it, because the server's focus then says where the
	// next client will land rather than what the running ones display.
	snap, err := b.snapshot(ctx)
	if err != nil {
		t.Fatalf("reading the server version: %v", err)
	}
	shared := sharedClientFocus(snap.Version)
	t.Logf("herdr %s: shared client focus = %v", snap.Version, shared)

	if got := focusedOf(); shared != (got[first] && !got[second]) {
		t.Fatalf("herdr %s after focusing %s: focused flags %v, shared=%v",
			snap.Version, first, got, shared)
	}
	if err := b.Focus(ctx, second); err != nil {
		t.Fatalf("Focus(%s): %v", second, err)
	}
	if got := focusedOf(); shared != (!got[first] && got[second]) {
		t.Fatalf("herdr %s after focusing %s: focused flags %v, shared=%v",
			snap.Version, second, got, shared)
	}
	if !shared {
		// Not merely "not the one steered onto": no row at all, so a consumer
		// reads the listing as cannot-say rather than as focus-is-elsewhere.
		for id, focused := range focusedOf() {
			if focused {
				t.Errorf("herdr %s carries focused on %s, where clients keep their own view",
					snap.Version, id)
			}
		}
	}
}

// §1.1 A pane gets the caller's configuration and state homes, not the ones
// this backend moved its own server onto.
//
// The server Olympus starts runs with XDG_CONFIG_HOME and XDG_STATE_HOME
// pointed at its private state (§2.9), and a pane inherits the server's
// environment. Every program in the session would otherwise read its
// configuration from a directory holding nothing but herdr's. An unset home
// travels as its XDG default: an empty value was joined as a relative path
// by Claude Code and herdr, which put their state in the pane's directory.
func TestTheCreationRequestCarriesTheCallersXDGHomes(t *testing.T) {
	t.Setenv("HOME", "/probe/home")
	t.Setenv("XDG_CONFIG_HOME", "/probe/config")
	t.Setenv("XDG_STATE_HOME", "")
	if err := os.Unsetenv("XDG_STATE_HOME"); err != nil {
		t.Fatal(err)
	}
	has := func(args []string, want string) bool {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--env" && args[i+1] == want {
				return true
			}
		}
		return false
	}
	args := spawnEnvArgs()
	for _, want := range []string{"XDG_CONFIG_HOME=/probe/config", "XDG_STATE_HOME=/probe/home/.local/state"} {
		if !has(args, want) {
			t.Errorf("the creation request does not carry --env %q: %v", want, args)
		}
	}
	// Empty and relative are unset by the same rules.
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "state")
	args = spawnEnvArgs()
	for _, want := range []string{"XDG_CONFIG_HOME=/probe/home/.config", "XDG_STATE_HOME=/probe/home/.local/state"} {
		if !has(args, want) {
			t.Errorf("the creation request does not carry --env %q: %v", want, args)
		}
	}
	// A HOME that is unset or relative is no home to join a default under:
	// whatever travels is absolute, or nothing does.
	for _, home := range []string{"", "probe"} {
		t.Setenv("HOME", home)
		args = spawnEnvArgs()
		for i := 0; i+1 < len(args); i++ {
			name, v, _ := strings.Cut(args[i+1], "=")
			if args[i] == "--env" && strings.HasPrefix(name, "XDG_") && !filepath.IsAbs(v) {
				t.Errorf("with HOME=%q the creation request carries --env %q, not a path", home, args[i+1])
			}
		}
	}
}

// §1.1 The same, measured in a pane on a server this backend started.
func TestAPaneDoesNotInheritTheServersPrivateXDGHomes(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	t.Setenv("XDG_CONFIG_HOME", "/probe/config")
	if _, err := b.Create(ctx, backend.CreateSpec{Name: "xdg"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	warmShell(t, b, "xdg")
	if err := b.SendAtomic(ctx, "xdg", `printf 'cfg=[%s] state=[%s]\n' "$XDG_CONFIG_HOME" "$XDG_STATE_HOME"`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	waitForScreen(t, b, "xdg", "cfg=[/probe/config] state=["+os.Getenv("XDG_STATE_HOME")+"]")
}

// §17.5 A server this backend starts reads the configuration beside its own
// state, so a caller's HERDR_CONFIG_PATH, which names a config FILE regardless
// of the directory, is dropped from its environment. A server started by name
// runs on the operator's configuration, where that variable is theirs to set.
func TestAServerThisBackendOwnsIgnoresTheCallersConfigPath(t *testing.T) {
	t.Setenv("HERDR_CONFIG_PATH", "/probe/config.toml")
	own := New(WithSocketPath(filepath.Join(t.TempDir(), "h.sock")))
	for _, kv := range own.serverEnv() {
		if hasKey(kv, "HERDR_CONFIG_PATH") {
			t.Errorf("an owned server starts with %q, which replaces the managed configuration", kv)
		}
	}
	named := New(WithServerSocket("work", filepath.Join(t.TempDir(), "h.sock")))
	found := false
	for _, kv := range named.serverEnv() {
		found = found || kv == "HERDR_CONFIG_PATH=/probe/config.toml"
	}
	if !found {
		t.Error("a server started by name lost the operator's HERDR_CONFIG_PATH")
	}
}

// fakeHerdr puts a shell script named herdr first on PATH, for the paths a
// real server cannot be made to take on demand.
func fakeHerdr(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

const fakeNoServer = `echo '{"error":{"code":"server_not_running","message":"no server running"}}'; exit 1`

// §17.3 A server child that exits without a server answering fails the start
// at once, with what it wrote to stderr, rather than after the whole start
// budget with nothing to say why.
func TestAServerThatExitsAtBootFailsAtOnceWithItsStderr(t *testing.T) {
	fakeHerdr(t, `case "$1" in
server) echo "boot failed: probe" >&2; exit 1 ;;
*) `+fakeNoServer+` ;;
esac
`)
	t.Setenv(serverStartEnv, "20s")
	h := New(WithSocketPath(filepath.Join(shortDir(t), "h.sock")))
	began := time.Now()
	err := h.ensureServer(context.Background())
	if elapsed := time.Since(began); elapsed > 5*time.Second {
		t.Errorf("the failed start took %s, the start budget rather than the child's exit", elapsed)
	}
	if backend.CodeOf(err) != backend.CodeBackendUnavailable {
		t.Errorf("the failed start is %q, want %q (err %v)", backend.CodeOf(err), backend.CodeBackendUnavailable, err)
	}
	if err == nil || !strings.Contains(err.Error(), "boot failed: probe") {
		t.Errorf("the failed start does not carry the server's stderr: %v", err)
	}
}

// §2.9.1 A stop forgets the ownership it ended. A second Stop on the same
// handle, after somebody else's server took the socket, must refuse it
// rather than stop it on the strength of a server that is gone.
func TestAStoppedServerIsNoLongerThisHandles(t *testing.T) {
	fakeHerdr(t, `up="$HERDR_SOCKET_PATH.up"
case "$1 $2" in
"server stop") rm -f "$up"; echo '{"result":{}}'; exit 0 ;;
"server "*) : > "$up"; while [ -f "$up" ]; do sleep 0.05; done; exit 0 ;;
"pane list") if [ -f "$up" ]; then echo '{"result":{"panes":[]}}'; exit 0; fi; `+fakeNoServer+` ;;
esac
exit 1
`)
	socket := filepath.Join(shortDir(t), "h.sock")
	up := socket + ".up"
	t.Cleanup(func() { _ = os.Remove(up) })
	h := New(WithSocketPath(socket))
	ctx := context.Background()
	if err := h.ensureServer(ctx); err != nil {
		t.Fatalf("starting the fake server: %v", err)
	}
	if err := h.Stop(ctx); err != nil {
		t.Fatalf("stopping the server this handle started: %v", err)
	}
	// Somebody else's server now answers on the socket.
	if err := os.WriteFile(up, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(ctx); !errors.Is(err, backend.ErrConflict) {
		t.Errorf("a second Stop is %v, want %q", err, backend.CodeConflict)
	}
	if _, err := os.Stat(up); err != nil {
		t.Error("the second Stop took down a server this handle did not start")
	}
}

// §2.11 A workspace cannot be renamed onto another session's name, for the
// same reason a create refuses one: the name is the session's identity. A
// rename onto its own name is not a collision.
func TestRenamingAWorkspaceOntoAnotherSessionsNameIsRefused(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	for _, name := range []string{"one", "two"} {
		if _, err := b.Create(ctx, backend.CreateSpec{Name: name}); err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
	}
	if err := b.Rename(ctx, "two", "one"); backend.CodeOf(err) != backend.CodeUsage {
		t.Errorf("renaming two onto one is %q, want %q (err %v)", backend.CodeOf(err), backend.CodeUsage, err)
	}
	if err := b.Rename(ctx, "one", "one"); err != nil {
		t.Errorf("renaming one onto its own name: %v", err)
	}
}

// §4.6 A paste reaches a program that asked for bracketed paste as one framed
// paste.
//
// Through the input request that frames text for a pane in that mode and adds
// no Enter. The raw write it replaced reached such a program as typing, and a
// paste-aware one read a long text as several pastes split where the
// terminal's reads fell: Claude Code kept only the last.
func TestAPasteReachesABracketedPasteProgramFramed(t *testing.T) {
	b := liveBackend(t)
	ctx := context.Background()
	const name = "oly-paste-framed"
	if _, err := b.Create(ctx, backend.CreateSpec{Name: name, Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = b.Kill(context.Background(), name) })
	warmShell(t, b, name)
	if err := b.SendAtomic(ctx, name, `printf '\033[?2004h'; exec cat -v`); err != nil {
		t.Fatalf("SendAtomic: %v", err)
	}
	// cat -v draws ESC as ^[, so a framed paste reads back as its markers.
	time.Sleep(500 * time.Millisecond)
	if err := b.Paste(ctx, name, "framed-7"); err != nil {
		t.Fatalf("Paste: %v", err)
	}
	if err := b.Submit(ctx, name); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	waitForScreen(t, b, name, "^[[200~framed-7^[[201~")
}
