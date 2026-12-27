package mcp_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// These drive the tools against a real backend, because a tool that registers
// and returns a schema-valid shape can still do nothing at all.

var counter atomic.Int64

// isolate points the server at a private tmux socket. The MCP door reads its
// configuration from the process environment, since a stateless request carries
// none — which is exactly what makes this possible.
func isolate(t *testing.T) {
	t.Helper()
	skipUnlessFull(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	socket := fmt.Sprintf("olym-%d-%d", os.Getpid(), counter.Add(1))
	t.Setenv("OLYMPUS_BACKEND", "tmux")
	t.Setenv("OLYMPUS_SOCKET", socket)
	t.Cleanup(func() {
		_ = exec.Command("tmux", "-L", socket, "kill-server").Run()
		dir := os.Getenv("TMUX_TMPDIR")
		if dir == "" {
			dir = "/tmp"
		}
		_ = os.Remove(filepath.Join(dir, fmt.Sprintf("tmux-%d", os.Getuid()), socket))
	})
}

// callTool invokes a tool and returns its structured data, failing on a tool
// error.
func (w *wire) callTool(t *testing.T, name string, args map[string]any) map[string]any {
	t.Helper()
	response := w.call("tools/call", map[string]any{
		"name":      name,
		"arguments": args,
		"_meta":     modernMeta(modernVersion),
	})
	result := resultOf(t, response)
	if isError, _ := result["isError"].(bool); isError {
		encoded, _ := json.Marshal(result["content"])
		t.Fatalf("%s returned a tool error: %s", name, encoded)
	}
	structured, ok := result["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("%s returned no structured content: %v", name, result)
	}
	return structured
}

// callToolExpectingError invokes a tool that should fail, and returns the text.
func (w *wire) callToolExpectingError(t *testing.T, name string, args map[string]any) string {
	t.Helper()
	response := w.call("tools/call", map[string]any{
		"name":      name,
		"arguments": args,
		"_meta":     modernMeta(modernVersion),
	})
	result := resultOf(t, response)
	if isError, _ := result["isError"].(bool); !isError {
		t.Fatalf("%s succeeded, but should have failed: %v", name, result)
	}
	encoded, _ := json.Marshal(result["content"])
	return string(encoded)
}

func sessionName() string { return fmt.Sprintf("oly-m%d", counter.Add(1)) }

func TestSessionToolsWorkEndToEnd(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()

	started := w.callTool(t, "start_session", map[string]any{"name": name})
	if started["backend"] != "tmux" {
		t.Errorf("the result names backend %v, want tmux — the resolved backend must be disclosed", started["backend"])
	}

	listed := w.callTool(t, "list_sessions", map[string]any{})
	sessions, _ := listed["data"].([]any)
	if len(sessions) != 1 {
		t.Errorf("list_sessions returned %d sessions, want 1", len(sessions))
	}

	// new_session means "must not already exist", which is the whole reason it
	// exists alongside start_session.
	if text := w.callToolExpectingError(t, "new_session", map[string]any{"name": name}); !strings.Contains(text, "CONFLICT") {
		t.Errorf("new_session on an existing name did not report a conflict: %s", text)
	}

	// start_session reuses it instead.
	reused := w.callTool(t, "start_session", map[string]any{"name": name})
	data, _ := reused["data"].(map[string]any)
	if data["outcome"] != "reused" {
		t.Errorf("start_session reported outcome %v for an existing session, want reused", data["outcome"])
	}

	w.callTool(t, "stop_session", map[string]any{"target": name, "force": true})
}

func TestCaptureToolReadsSeveralTargets(t *testing.T) {
	isolate(t)
	w := newWire(t)
	first, second := sessionName(), sessionName()
	w.callTool(t, "start_session", map[string]any{"name": first})
	w.callTool(t, "start_session", map[string]any{"name": second})

	captured := w.callTool(t, "screen", map[string]any{"targets": []string{first, second}})
	data, _ := captured["data"].(map[string]any)
	screens, _ := data["screens"].(map[string]any)
	if len(screens) != 2 {
		t.Errorf("capture returned %d screens, want 2", len(screens))
	}
	if _, ok := data["meta"].(map[string]any); !ok {
		t.Errorf("capture returned no metadata, so a caller cannot tell an empty screen from a skipped one")
	}
}

func TestPaneAndCapabilityToolsAnswerDirectly(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	// Every pane on the backend, which is a different question from one
	// session's detail.
	all := w.callTool(t, "list_panes", map[string]any{})
	if panes, _ := all["data"].([]any); len(panes) == 0 {
		t.Error("list_panes with no target returned nothing")
	}

	caps := w.callTool(t, "capabilities", map[string]any{})
	data, _ := caps["data"].(map[string]any)
	if views, ok := data["views"].(bool); !ok || !views {
		t.Errorf("capabilities does not report view support for this backend: %v", data)
	}
}

// §6.10 through the MCP door: a run with no session of its own to point at.
func TestThrowawayRunTool(t *testing.T) {
	isolate(t)
	w := newWire(t)

	got := w.callTool(t, "run_command", map[string]any{
		"command":   `printf 'mcp-%d\n' 4`,
		"throwaway": true,
	})
	data, _ := got["data"].(map[string]any)
	output, _ := data["output"].(string)
	if !strings.Contains(output, "mcp-4") {
		t.Errorf("output %q does not contain the command's output", output)
	}

	// Nothing left behind.
	listed := w.callTool(t, "list_sessions", map[string]any{})
	if sessions, _ := listed["data"].([]any); len(sessions) != 0 {
		t.Errorf("the throwaway run left %d sessions behind", len(sessions))
	}

	// It cannot be detached: there would be nothing to poll.
	if text := w.callToolExpectingError(t, "start_run", map[string]any{
		"command": "sleep 1", "throwaway": true,
	}); !strings.Contains(text, "USAGE") {
		t.Errorf("a detached throwaway run was not rejected as a usage error: %s", text)
	}
}

// timeout_seconds must reach a throwaway run too: the throwaway branch creates
// its own session, and a branch that forgot to carry the run's options would
// bound every command by the default instead of by what was asked for.
func TestThrowawayRunToolHonorsTimeoutSeconds(t *testing.T) {
	isolate(t)
	w := newWire(t)

	started := time.Now()
	text := w.callToolExpectingError(t, "run_command", map[string]any{
		"command":         "sleep 120",
		"throwaway":       true,
		"timeout_seconds": 2,
	})
	elapsed := time.Since(started)

	if !strings.Contains(text, "TIMEOUT") {
		t.Errorf("a throwaway run past its budget did not report a timeout: %s", text)
	}
	if elapsed > 30*time.Second {
		t.Errorf("the run took %s, so timeout_seconds was not the budget it used", elapsed)
	}
}

// Verification and submission are independent, and both are reachable.
func TestSendToolCanVerifyWithoutSubmitting(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	// Warm the shell first, or the text lands before it is reading (§16).
	w.callTool(t, "run_command", map[string]any{"target": name, "command": `printf 'warm-%d\n' 1`})

	w.callTool(t, "send_text", map[string]any{
		"target": name, "text": `printf 'unsubmitted-%d\n' 2`, "no_submit": true,
	})

	// Polled, not captured once. send_text has already confirmed the text is on
	// screen, but this capture is a SEPARATE request against the terminal and
	// can outrun the pane's rendering — the same race that makes "assert
	// immediately after writing" unreliable everywhere else in this codebase.
	var screen string
	deadline := time.Now().Add(10 * time.Second)
	for {
		captured := w.callTool(t, "screen", map[string]any{"targets": []string{name}})
		data, _ := captured["data"].(map[string]any)
		screens, _ := data["screens"].(map[string]any)
		screen, _ = screens[name].(string)
		if strings.Contains(screen, "unsubmitted-%d") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the text was never placed in the input line: %q", screen)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Placed but never executed: the EXPANSION is what would prove execution,
	// and it must be absent.
	if strings.Contains(screen, "unsubmitted-2") {
		t.Errorf("the text was submitted despite no_submit: %q", screen)
	}

	// Atomic and no-submit are contradictory and must be refused rather than
	// silently resolved one way.
	if text := w.callToolExpectingError(t, "send_text", map[string]any{
		"target": name, "text": "x", "atomic": true, "no_submit": true,
	}); !strings.Contains(text, "USAGE") {
		t.Errorf("combining atomic with no_submit was not rejected: %s", text)
	}
}

// The server answers where IT is running, which is the same question the CLI
// answers — an agent whose server sits inside a session can hand that address
// to another agent.
func TestSelfTool(t *testing.T) {
	w := newWire(t)

	got := w.callTool(t, "self", map[string]any{})
	data, _ := got["data"].(map[string]any)
	if _, ok := data["inside"]; !ok {
		t.Fatalf("self returned no answer at all: %v", data)
	}
	// This test process is not inside an Olympus session, and the tool must
	// say so plainly rather than failing or inventing a session.
	if inside, _ := data["inside"].(bool); inside {
		nested, _ := data["nested"].([]any)
		if data["session"] == "" && len(nested) == 0 {
			t.Errorf("self claims to be inside a session it cannot name: %v", data)
		}
	}
}

// The status vocabulary must reach the MCP door too, or an agent driving
// Olympus through it has no way to answer "are you still working?" except by
// scraping a screen that cannot tell it apart from a prompt.
func TestSessionStatusTool(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	set := w.callTool(t, "session_status", map[string]any{"target": name, "set": "waiting on review"})
	data, _ := set["data"].(map[string]any)
	if data["status"] != "waiting on review" {
		t.Fatalf("setting a status returned %v", data)
	}

	got := w.callTool(t, "session_status", map[string]any{"target": name})
	data, _ = got["data"].(map[string]any)
	if data["status"] != "waiting on review" {
		t.Errorf("reading the status back returned %v", data)
	}
}

// isolateMeja points the door at a meja server nobody else uses.
//
// A socket PATH, never a profile: meja keeps session recovery files beside the
// socket, so a named profile would leave persisted sessions in the operator's
// own store (§2.9). Checked by RUNNING meja, because a dangling shim on PATH
// satisfies a lookup and fails every call.
func isolateMeja(t *testing.T) {
	t.Helper()
	if err := exec.Command("meja", "version").Run(); err != nil {
		t.Skip("meja is not installed or not runnable")
	}
	dir, err := os.MkdirTemp(os.TempDir(), "olym")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	socket := filepath.Join(dir, "m.sock")
	t.Setenv("OLYMPUS_BACKEND", "meja")
	t.Setenv("OLYMPUS_SOCKET_PATH", socket)
	t.Cleanup(func() {
		_ = exec.Command("meja", "-S", socket, "kill-server").Run()
		_ = os.RemoveAll(dir)
	})
}

// Every tool must reach meja, and every tool meja cannot serve must say so in
// the vocabulary a caller branches on.
//
// UNSUPPORTED and UNEXPECTED are the two answers that must never be confused:
// one means "this backend will never do that, choose another approach", the
// other means "something went wrong, retrying might help". A backend wired in
// carelessly reports the second for the first, and a caller then retries
// forever against a capability that does not exist.
func TestEveryMCPToolIsServedOrRefusedOnMeja(t *testing.T) {
	isolateMeja(t)
	w := newWire(t)
	name := sessionName()

	w.callTool(t, "start_session", map[string]any{"name": name})

	served := []struct {
		tool string
		args map[string]any
	}{
		{"list_sessions", map[string]any{}},
		{"list_panes", map[string]any{}},
		{"list_agents", map[string]any{}},
		{"list_kinds", map[string]any{}},
		{"session_info", map[string]any{"target": name}},
		{"capabilities", map[string]any{}},
		{"doctor", map[string]any{}},
		{"version", map[string]any{}},
		{"self", map[string]any{}},
		{"type_text", map[string]any{"target": name, "text": "echo served"}},
		{"press_keys", map[string]any{"target": name, "keys": []any{"enter"}}},
		{"screen", map[string]any{"targets": []any{name}}},
		{"paste_text", map[string]any{"target": name, "text": "one\ntwo"}},
		{"send_text", map[string]any{"target": name, "text": "echo confirmed"}},
		{"run_command", map[string]any{"target": name, "command": "echo ran"}},
		{"wait_for", map[string]any{"target": name, "pattern": "ran", "seconds": 15}},
		{"exit_status", map[string]any{"target": name, "marker": "OLYDONE"}},
	}
	// callTool fails the test on a tool error, which is what "not served" is.
	for _, c := range served {
		w.callTool(t, c.tool, c.args)
	}

	// meja has no read-only client, no key table and no option store, so these
	// have no mechanism rather than a broken one.
	refused := []struct {
		tool string
		args map[string]any
	}{
		{"create_view", map[string]any{"base": name}},
		{"list_views", map[string]any{"base": name}},
		{"server_env", map[string]any{"key": "PATH"}},
		{"list_servers", map[string]any{}},
		{"stop_server", map[string]any{"name": "default"}},
		{"list_clients", map[string]any{}},
		{"session_status", map[string]any{"target": name}},
		{"scroll_view", map[string]any{"view": name, "lines": 1}},
		{"focus_view", map[string]any{"view": name, "col": 0, "row": 0}},
	}
	// new_session means "must not already exist", so it needs its own name, and
	// its refusal on a taken one is part of what it is.
	fresh := name + "-fresh"
	w.callTool(t, "new_session", map[string]any{"name": fresh})
	if text := w.callToolExpectingError(t, "new_session", map[string]any{"name": fresh}); !strings.Contains(text, "CONFLICT") {
		t.Errorf("new_session on a taken meja name reports %q, want CONFLICT", text)
	}
	w.callTool(t, "stop_session", map[string]any{"target": fresh})

	// A detached run and its poll are one pair: the id exists only because the
	// run produced it, so testing either alone tests half a mechanism.
	started := w.callTool(t, "start_run", map[string]any{"target": name, "command": "echo polled"})
	startData, _ := started["data"].(map[string]any)
	id, _ := startData["command_id"].(string)
	if id == "" {
		t.Fatalf("start_run on meja returned no id to poll: %v", started)
	}
	w.callTool(t, "poll_run", map[string]any{"target": name, "id": id})

	for _, c := range refused {
		text := w.callToolExpectingError(t, c.tool, c.args)
		if !strings.Contains(text, "UNSUPPORTED") {
			t.Errorf("%s on meja reports %q, want UNSUPPORTED — a caller must be able to tell "+
				"'this backend never will' from 'try again'", c.tool, text)
		}
	}

	w.callTool(t, "stop_session", map[string]any{"target": name})
}

// An operator's own ZMX_DIR must not break a server running on another backend.
//
// It is zmx's OWN variable, exported for their own use of zmx, and api §4 says
// the zmx binary reads it whether or not Olympus passes it along. So passing it
// was redundant, and once an addressing option that does not apply became a
// usage error, redundant turned into fatal: every tool call would fail for an
// operator who happens to have it set.
func TestAForeignZmxDirDoesNotBreakAnotherBackend(t *testing.T) {
	isolate(t)
	t.Setenv("ZMX_DIR", "/tmp/some-operator-daemon")

	w := newWire(t)
	// callTool fails the test on a tool error, which is what "broke" is.
	got := w.callTool(t, "list_sessions", map[string]any{})
	if got["backend"] != "tmux" {
		t.Errorf("resolved %v, want tmux", got["backend"])
	}
}

// skipUnlessFull skips work that drives a real multiplexer when the gate is
// running in short mode.
//
// `make test` is the loop a change is iterated against, and it has to be fast
// enough to run on every edit; `make test-full` is the gate before a commit.
// Splitting them is NOT a reduction in coverage — nothing is deleted, and the
// full gate still runs everything. It is a split between the two questions being
// asked: "did I just break the logic" is answerable in seconds, and paying a
// minute and a half for it means the answer gets asked less often, which is how
// coverage is really lost.
func skipUnlessFull(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("driving a real multiplexer; run `make test-full` for this")
	}
}

// The MCP half of the same pin. Both doors mirror one type now, and this is what
// notices if either stops — the only cases reading this field were meja-specific
// and skip wherever meja is absent.
func TestStartRunReturnsAPollableCommandID(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	started := w.callTool(t, "start_run", map[string]any{"target": name, "command": "echo detached-ok"})
	data, _ := started["data"].(map[string]any)
	id, _ := data["command_id"].(string)
	if id == "" {
		t.Fatalf("start_run returned no command_id: %v", started)
	}

	// Present is not enough: the other tool has to accept it. Note the
	// asymmetry — start_run RETURNS `command_id` and poll_run TAKES `id`. Both
	// names are shipped and semver-bound, so neither can be renamed now; this
	// case exists partly so the pairing is written down somewhere executable.
	polled := w.callTool(t, "poll_run", map[string]any{"target": name, "id": id})
	polledData, _ := polled["data"].(map[string]any)
	if polledData["status"] == nil {
		t.Errorf("polling with the returned id reported no status: %v", polled)
	}
}

// start_run RETURNS `command_id` and poll_run has always TAKEN `id`. Both are
// shipped and semver-bound, so neither can be renamed — but a new name can be
// added (CLAUDE.md #3), and the obvious thing for a caller to try is the name
// they were just handed.
//
// Getting it wrong costs a round trip and a schema error that reads like the
// tool is broken, which is a poor way to learn that two names mean one thing.
func TestPollRunAlsoAcceptsTheNameStartRunHandedBack(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	started := w.callTool(t, "start_run", map[string]any{"target": name, "command": "echo aliased"})
	data, _ := started["data"].(map[string]any)
	id, _ := data["command_id"].(string)
	if id == "" {
		t.Fatalf("start_run returned no command_id: %v", started)
	}

	polled := w.callTool(t, "poll_run", map[string]any{"target": name, "command_id": id})
	polledData, _ := polled["data"].(map[string]any)
	if polledData["status"] == nil {
		t.Errorf("poll_run rejected the name start_run handed back: %v", polled)
	}
}

// The original name keeps working, unchanged. An alias that displaced it would
// be a rename wearing a friendlier word.
func TestPollRunStillAcceptsItsOriginalName(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	started := w.callTool(t, "start_run", map[string]any{"target": name, "command": "echo original"})
	data, _ := started["data"].(map[string]any)
	id, _ := data["command_id"].(string)

	polled := w.callTool(t, "poll_run", map[string]any{"target": name, "id": id})
	polledData, _ := polled["data"].(map[string]any)
	if polledData["status"] == nil {
		t.Errorf("poll_run rejected its own original parameter name: %v", polled)
	}
}

// Accepting either name means the schema can no longer REQUIRE one, so the
// requirement has to move rather than disappear. A poll with no id at all would
// otherwise scan the scrollback for a marker that cannot exist and report the
// run as died — a wrong answer dressed as a real one.
func TestPollRunWithNoIDAtAllIsAUsageError(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	text := w.callToolExpectingError(t, "poll_run", map[string]any{"target": name})
	if !strings.Contains(text, "USAGE") {
		t.Errorf("polling with no id is %q, want a usage error", text)
	}
}

// §6.2: the run tool's targeted branch used to go through withSession, which
// has no warnings channel — so a run that recovered its exit code without the
// start marker reported a partial output as if it were whole. The throwaway
// branch had its own channel and was fine, which is exactly the asymmetry a
// door test exists to catch.
//
// 12,000 lines is what it takes to push the start marker out of the deepest
// window a run asks for. tmux still holds the completion in its 50,000 lines of
// history, so the exit code is readable and only the start is out of reach.
func TestATruncatedRunToolDisclosesItsPartialOutput(t *testing.T) {
	isolate(t)
	w := newWire(t)

	target := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": target})

	// Warm the shell, or the injected line lands before it is reading (§16).
	w.callTool(t, "run_command", map[string]any{"target": target, "command": `printf 'warm-%d\n' 1`})

	got := w.callTool(t, "run_command", map[string]any{
		"target": target, "command": "seq 1 12000", "timeout_seconds": 60,
	})

	data, _ := got["data"].(map[string]any)
	if code, ok := data["exit_code"].(float64); !ok || int(code) != 0 {
		t.Errorf("data.exit_code is %v, want 0", data["exit_code"])
	}
	if !disclosesTruncation(got) {
		t.Errorf("warnings are %v, want one saying the output begins partway through", got["warnings"])
	}

	// The throwaway branch reaches the same disclosure by a different path.
	throwaway := w.callTool(t, "run_command", map[string]any{
		"command": "seq 1 12000", "throwaway": true, "timeout_seconds": 60,
	})
	if !disclosesTruncation(throwaway) {
		t.Errorf("the throwaway run's warnings are %v, want the same disclosure", throwaway["warnings"])
	}
}

// disclosesTruncation reads the envelope's warnings out of a tool's structured
// content, which is where the door puts them.
func disclosesTruncation(structured map[string]any) bool {
	warnings, _ := structured["warnings"].([]any)
	for _, entry := range warnings {
		warning, _ := entry.(map[string]any)
		if message, _ := warning["message"].(string); strings.Contains(message, "output begins partway through") {
			return true
		}
	}
	return false
}

// The agent vocabulary must reach the MCP door too: an agent driving Olympus
// through it otherwise has no way to learn which names `list_agents` can
// report, or which executables they are matched by. Like `self`, `doctor` and
// `version`, it resolves no backend — so it answers on a machine with no
// multiplexer installed, and this test needs none either.
func TestListKindsTool(t *testing.T) {
	w := newWire(t)

	got := w.callTool(t, "list_kinds", map[string]any{})
	rows, _ := got["data"].([]any)
	if len(rows) == 0 {
		t.Fatalf("list_kinds returned no vocabulary at all: %v", got)
	}

	var claude map[string]any
	for _, row := range rows {
		kind, _ := row.(map[string]any)
		if kind["name"] == "claude" {
			claude = kind
		}
	}
	if claude == nil {
		t.Fatalf("list_kinds does not report claude: %v", rows)
	}
	executables, _ := claude["executables"].([]any)
	if len(executables) == 0 || executables[0] != "claude" {
		t.Errorf("claude's executables do not lead with its canonical spelling: %v", executables)
	}
	if !slices.Contains(executables, any("claude-code")) {
		t.Errorf("claude's executables omit claude-code: %v", executables)
	}
	if packages, _ := claude["packages"].([]any); !slices.Contains(packages, any("claude-code")) {
		t.Errorf("claude's packages omit claude-code: %v", claude["packages"])
	}
}

// api §3 Setting and waiting at once is a usage error, reported as USAGE and
// before the target is looked up: a caller fixes the arguments, not the
// session.
func TestSessionStatusRejectsSetWithWaitAsUsage(t *testing.T) {
	isolate(t)
	w := newWire(t)
	text := w.callToolExpectingError(t, "session_status", map[string]any{"target": "oly-none", "set": "a", "wait": "b"})
	if !strings.Contains(text, "USAGE") || !strings.Contains(text, "cannot be combined") {
		t.Errorf("set with wait reported %s, want a USAGE error that says what is wrong", text)
	}
}

// behavior §4.10 A letter's case is a spelling, not a different key, at every
// door: the CLI's `press` takes "Enter", so press_keys takes it too.
func TestPressKeysTakesAKeyNameInAnyCase(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})
	w.callTool(t, "press_keys", map[string]any{"target": name, "keys": []string{"Enter", "C-C"}})
}

// doctor diagnoses the server the other tools address: the environment's
// addressing, not the default.
func TestDoctorReadsTheServersAddressing(t *testing.T) {
	isolate(t)
	w := newWire(t)
	got := w.callTool(t, "doctor", map[string]any{})
	data, _ := got["data"].(map[string]any)
	resolved, _ := data["resolved"].(map[string]any)
	if want := os.Getenv("OLYMPUS_SOCKET"); resolved["socket_or_dir"] != want {
		t.Errorf("doctor diagnosed %v, want the server's own socket %q", resolved["socket_or_dir"], want)
	}
}

// The MCP door takes what the CLI takes: session_status can pace its wait, and
// scroll_view without lines scrolls the ergonomic layer's default distance, as
// `view scroll` does.
func TestStatusIntervalAndScrollLinesMatchTheCLI(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	w.callTool(t, "session_status", map[string]any{"target": name, "set": "ready"})
	got := w.callTool(t, "session_status", map[string]any{"target": name, "wait": "ready", "interval_ms": 50})
	if data, _ := got["data"].(map[string]any); data["status"] != "ready" {
		t.Errorf("waiting with an interval returned %v", data)
	}

	created := w.callTool(t, "create_view", map[string]any{"base": name})
	view, _ := created["data"].(map[string]any)["name"].(string)
	w.callTool(t, "scroll_view", map[string]any{"view": view})
}

// §13.5: an empty tag is one the caller gave, and it is refused before the
// backend is asked, so it is USAGE even on tmux, which lists no clients.
func TestListClientsRefusesAnEmptyTag(t *testing.T) {
	isolate(t)
	w := newWire(t)
	if text := w.callToolExpectingError(t, "list_clients", map[string]any{}); !strings.Contains(text, "UNSUPPORTED") {
		t.Errorf("list_clients without a tag failed with %q, want UNSUPPORTED", text)
	}
	if text := w.callToolExpectingError(t, "list_clients", map[string]any{"tag": ""}); !strings.Contains(text, "USAGE") {
		t.Errorf("list_clients with an empty tag failed with %q, want USAGE", text)
	}
}

// api §2: a failure names the backend that answered, since that is when
// knowing which one did matters most. The structured content of a tool error
// used to carry an empty backend even after one had resolved.
func TestAToolFailureNamesTheResolvedBackend(t *testing.T) {
	isolate(t)
	w := newWire(t)

	result := resultOf(t, w.call("tools/call", map[string]any{
		"name":      "session_status",
		"arguments": map[string]any{"target": "oly-never-existed"},
		"_meta":     modernMeta(modernVersion),
	}))
	if isError, _ := result["isError"].(bool); !isError {
		t.Fatalf("a missing session did not fail: %v", result)
	}
	structured, _ := result["structuredContent"].(map[string]any)
	if structured["backend"] != "tmux" {
		t.Errorf("the failure's structured content names backend %v, want tmux", structured["backend"])
	}
}

// `"set": ""` clears a status, as `status --set ""` does on the CLI. An empty
// value used to be read as no value, so no door could clear one.
func TestSessionStatusClearsWithAnEmptySet(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})
	w.callTool(t, "session_status", map[string]any{"target": name, "set": "busy"})

	cleared := w.callTool(t, "session_status", map[string]any{"target": name, "set": ""})
	if data, _ := cleared["data"].(map[string]any); data["status"] != "" {
		t.Errorf("clearing answered %v, want an empty status", data)
	}
	read := w.callTool(t, "session_status", map[string]any{"target": name})
	if data, _ := read["data"].(map[string]any); data["status"] != "" {
		t.Errorf("after clearing, the status reads %v, want empty", data)
	}
	if text := w.callToolExpectingError(t, "session_status", map[string]any{"target": name, "set": "", "wait": "x"}); !strings.Contains(text, "USAGE") {
		t.Errorf("an empty set with a wait answered %s, want USAGE", text)
	}
}

// With no target, session_status addresses the session the server's own
// process runs in, and that session's server, as `status` with no target does
// on the CLI (api §5 "With no target"). The addressing in the environment
// points somewhere else, which is the case the fallback exists for.
func TestSessionStatusWithNoTargetAddressesTheCallingSession(t *testing.T) {
	isolate(t)
	w := newWire(t)
	name := sessionName()
	w.callTool(t, "start_session", map[string]any{"name": name})

	socket := os.Getenv("OLYMPUS_SOCKET")
	path, err := exec.Command("tmux", "-L", socket, "display-message", "-p", "-t", name, "#{socket_path}").Output()
	if err != nil {
		t.Fatalf("reading the socket path: %v", err)
	}
	pane, err := exec.Command("tmux", "-L", socket, "display-message", "-p", "-t", name, "#{pane_id}").Output()
	if err != nil {
		t.Fatalf("reading the pane id: %v", err)
	}
	t.Setenv("TMUX", strings.TrimSpace(string(path))+",1,0")
	t.Setenv("TMUX_PANE", strings.TrimSpace(string(pane)))
	for _, other := range []string{"ZMX_SESSION", "MEJA_SESSION_TARGET", "HERDR_PANE_ID"} {
		t.Setenv(other, "")
	}
	t.Setenv("OLYMPUS_SOCKET", socket+"-elsewhere")
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", socket+"-elsewhere", "kill-server").Run() })

	set := w.callTool(t, "session_status", map[string]any{"set": "ready"})
	if data, _ := set["data"].(map[string]any); data["session"] != name || data["status"] != "ready" {
		t.Fatalf("setting with no target answered %v, want %s and ready", data, name)
	}

	t.Setenv("OLYMPUS_SOCKET", socket)
	read := w.callTool(t, "session_status", map[string]any{"target": name})
	if data, _ := read["data"].(map[string]any); data["status"] != "ready" {
		t.Errorf("the session's own server reads %v, want ready", data)
	}
}
