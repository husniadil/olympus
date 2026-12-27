package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/husniadil/olympus"
	"github.com/husniadil/olympus/backend"
)

// ToolNames is the registered tool surface, pinned.
//
// Exported and asserted so a tool cannot silently appear or vanish: this door's
// tool names are semver-bound, and a client written against them breaks
// invisibly if one is renamed (behavior §15.7, api §7).
var ToolNames = []string{
	"start_session",
	"new_session",
	"list_sessions",
	"stop_session",
	"session_info",
	"session_status",
	"focus_session",
	"rename_session",
	"self",
	"list_panes",
	"type_text",
	"send_text",
	"press_keys",
	"paste_text",
	"screen",
	"wait_for",
	"run_command",
	"start_run",
	"poll_run",
	"exit_status",
	"create_view",
	"scroll_view",
	"focus_view",
	"list_views",
	"server_env",
	"list_servers",
	"start_server",
	"stop_server",
	"list_clients",
	"list_agents",
	"list_kinds",
	"capabilities",
	"doctor",
	"version",
}

// Parameter and result shapes. They mirror the ergonomic layer and the CLI:
// the door translates, it does not decide, so a default or a field invented
// here would be a second contract (behavior §15.6).

type serverParams struct {
	Name string `json:"name" jsonschema:"the server to stop, as listed by list_servers"`
}

type startServerParams struct {
	Name string `json:"name,omitempty" jsonschema:"the server to start, as listed by list_servers; omit for the backend's default one"`
}

type targetParams struct {
	Target string `json:"target" jsonschema:"the session to address"`
}

type stopParams struct {
	Target string `json:"target" jsonschema:"the session to end"`
	Force  bool   `json:"force,omitempty" jsonschema:"skip the graceful attempt entirely"`
	// Presses and InterruptSeconds shape the graceful attempt. The timeout
	// bounds the POLL phase only, so total wall time is presses*gap plus it.
	Presses          int `json:"presses,omitempty" jsonschema:"interrupts to send before waiting (default 1)"`
	InterruptSeconds int `json:"interrupt_timeout_seconds,omitempty" jsonschema:"how long to wait for the interrupt before forcing (default 2)"`
}

type startParams struct {
	Name    string   `json:"name" jsonschema:"the session name"`
	Dir     string   `json:"dir,omitempty" jsonschema:"working directory for the session"`
	Cols    int      `json:"cols,omitempty" jsonschema:"initial width; ignored by backends with no spawn-time sizing"`
	Rows    int      `json:"rows,omitempty" jsonschema:"initial height; ignored by backends with no spawn-time sizing"`
	Command []string `json:"command,omitempty" jsonschema:"argv to spawn instead of a login shell; executed, never typed. Refused on a backend that cannot choose a pane's process; capabilities reports it as spawn_command"`
	// KeepCorpse applies on the create path only and is unsupported on a
	// backend with no corpse concept, which rejects it before doing anything.
	KeepCorpse bool `json:"keep_corpse,omitempty" jsonschema:"leave a dead session to inspect after its command exits"`
}

// sizeWarnings are the disclosures a create owes a caller that asked for a
// size (behavior §0.8): a backend with no spawn-time sizing ignored it.
func sizeWarnings(ol *olympus.Olympus, in startParams) []olympus.Warning {
	if in.Cols <= 0 && in.Rows <= 0 {
		return nil
	}
	return ol.SizeWarnings()
}

// sessionOptions turns the shared create parameters into options, so
// start_session and new_session cannot drift apart.
func sessionOptions(in startParams) []olympus.SessionOption {
	var opts []olympus.SessionOption
	if in.Dir != "" {
		opts = append(opts, olympus.In(in.Dir))
	}
	if in.Cols > 0 || in.Rows > 0 {
		opts = append(opts, olympus.Size(in.Cols, in.Rows))
	}
	if len(in.Command) > 0 {
		opts = append(opts, olympus.Command(in.Command...))
	}
	if in.KeepCorpse {
		opts = append(opts, olympus.KeepCorpse())
	}
	return opts
}

type textParams struct {
	Target string `json:"target" jsonschema:"the session to address"`
	Text   string `json:"text" jsonschema:"the text to deliver"`
	// Submit applies to type_text: an unverified terminator afterwards.
	Submit bool `json:"submit,omitempty" jsonschema:"send the terminator afterwards, without verifying the text landed"`
	// NoSubmit applies to send_text: verify without submitting.
	NoSubmit bool `json:"no_submit,omitempty" jsonschema:"confirm the text landed but leave it unsubmitted"`
	// Atomic applies to send_text: deliver and submit as one unit, skipping the
	// on-screen check. It cannot be combined with verification.
	Atomic bool `json:"atomic,omitempty" jsonschema:"deliver and submit as one unit, without verifying; single-line only"`
	// Seconds applies to send_text: one attempt's verify budget, spent twice,
	// or once on the alternate screen.
	Seconds int `json:"timeout_seconds,omitempty" jsonschema:"per-attempt verify budget in seconds, spent twice, or once on the alternate screen (default 5)"`
	// Enter applies to paste_text: submit the final line afterwards.
	Enter bool `json:"enter,omitempty" jsonschema:"submit the final line afterwards, retrying the terminator once"`
}

type keysParams struct {
	Target string   `json:"target" jsonschema:"the session to address"`
	Keys   []string `json:"keys" jsonschema:"named keys: enter, escape, tab, s-tab, backspace, delete, space, up, down, left, right, c-up, c-down, c-left, c-right, s-up, s-down, s-left, s-right, m-up, m-down, m-left, m-right, home, end, page-up, page-down, m-enter; c-<letter> and m-<letter> for any letter; m-<symbol> for any digit or punctuation mark, spelled as itself (m-0, m-/, m-;); f1 to f12"`
}

type captureParams struct {
	Targets []string `json:"targets" jsonschema:"one or more sessions to capture in a single call"`
	Colors  bool     `json:"colors,omitempty" jsonschema:"keep ANSI escapes in the captured text"`
	History int      `json:"history,omitempty" jsonschema:"lines of scrollback to include above the visible screen"`
}

type waitParams struct {
	Target   string `json:"target" jsonschema:"the session to address"`
	Pattern  string `json:"pattern" jsonschema:"a regular expression to wait for"`
	Seconds  int    `json:"seconds,omitempty" jsonschema:"how long to wait, in seconds"`
	Interval int    `json:"interval_ms,omitempty" jsonschema:"how often to re-read the screen, in milliseconds"`
}

type renameParams struct {
	Target string `json:"target" jsonschema:"the session, window, tab or pane to rename"`
	Name   string `json:"name" jsonschema:"the new name"`
}

type renameResult struct {
	Target string `json:"target"`
	Name   string `json:"name"`
}

type focusSessionParams struct {
	Target string `json:"target" jsonschema:"the workspace, tab or pane to bring the server's focus onto"`
}

type focusSessionResult struct {
	Target string `json:"target"`
}

type statusParams struct {
	Target string `json:"target,omitempty" jsonschema:"the session to address; omit for the session this server's own process runs in, on that session's server"`
	// Set is a pointer so an empty value is a write: "" clears the status,
	// where an omitted set reads it.
	Set     *string `json:"set,omitempty" jsonschema:"record this status on the session instead of reading it; an empty value clears it"`
	Wait    string  `json:"wait,omitempty" jsonschema:"block until the session reports exactly this status"`
	Seconds int     `json:"seconds,omitempty" jsonschema:"how long to wait, in seconds"`
	// Interval matches wait_for's, the same pacing under the same name.
	Interval int `json:"interval_ms,omitempty" jsonschema:"how often a wait re-reads the status, in milliseconds"`
}

// A statusResult is what the status tool answers with, in every mode, so a
// caller does not need three shapes for one tool.
type statusResult struct {
	Session string `json:"session"`
	Status  string `json:"status"`
}

type listPaneParams struct {
	Target string `json:"target,omitempty" jsonschema:"limit to one session; omit for every pane on the backend"`
}

type commandParams struct {
	Target  string `json:"target,omitempty" jsonschema:"the session to run in; omit when throwaway is set"`
	Command string `json:"command" jsonschema:"the command to run; must be a single line"`
	Seconds int    `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for the command, in seconds (default 60)"`
	// Throwaway runs in a session created for this run and killed afterwards.
	// It cannot be combined with starting a detached run: the session is gone
	// the moment the run returns, leaving nothing to poll.
	Throwaway bool `json:"throwaway,omitempty" jsonschema:"run in a throwaway session, killed afterwards; excludes target"`
}

type pollParams struct {
	Target string `json:"target" jsonschema:"the session the run was started in"`
	ID     string `json:"id,omitempty" jsonschema:"the id start_run returned"`
	// CommandID is the same value under the name start_run hands back.
	//
	// The asymmetry is historical: this tool has always taken `id` and
	// start_run has always returned `command_id`, and both are shipped, so
	// neither can be renamed (§7). A new name CAN be added, and the obvious
	// thing for a caller to try is the one they were just given — getting it
	// wrong costs a round trip and a schema error that reads like a broken tool.
	CommandID string `json:"command_id,omitempty" jsonschema:"the id start_run returned; the same thing as id, under the name start_run uses"`
	Lines     int    `json:"lines,omitempty" jsonschema:"scrollback window to search; ignored where scrollback is native"`
}

// runID resolves the two accepted spellings to one value, preferring the
// original so a caller that sends both is not surprised by which won.
func (p pollParams) runID() string {
	if p.ID != "" {
		return p.ID
	}
	return p.CommandID
}

type markerParams struct {
	Target string `json:"target" jsonschema:"the session to address"`
	Marker string `json:"marker" jsonschema:"the completion marker to look for, separator included — for the wrapper 'cmd; echo DONE:$?' the marker is 'DONE:', not 'DONE'; there is deliberately no default"`
	Lines  int    `json:"lines,omitempty" jsonschema:"scrollback window to search; ignored where scrollback is native"`
}

type viewParams struct {
	Base    string `json:"base" jsonschema:"the session to look onto"`
	Name    string `json:"name,omitempty" jsonschema:"view session name (default olympus-view-<base>-<nonce>)"`
	NoMouse bool   `json:"no_mouse,omitempty" jsonschema:"do not enable wheel scrolling into the view's history"`
	Window  string `json:"window,omitempty" jsonschema:"pin the view to this window of the base, by index or name; default is the window the base is showing"`
}

type scrollParams struct {
	View string `json:"view" jsonschema:"the view to scroll"`
	// A pointer so an absent count takes the ergonomic layer's default while
	// an explicit zero still means zero.
	Lines *int `json:"lines,omitempty" jsonschema:"lines to scroll, 10 when omitted; negative scrolls back toward the live bottom"`
}

type focusParams struct {
	View string `json:"view" jsonschema:"the view to focus a pane in"`
	Col  int    `json:"col" jsonschema:"column of the cell, 0-based from the left edge of the client area"`
	Row  int    `json:"row" jsonschema:"row of the cell, 0-based from the top edge of the client area"`
}

type focusResult struct {
	View string `json:"view"`
	Col  int    `json:"col"`
	Row  int    `json:"row"`
	// Pane is the id selected, or empty when the cell was on a border or
	// outside every pane — a result, not an error.
	Pane string `json:"pane"`
}

type listViewParams struct {
	Base string `json:"base,omitempty" jsonschema:"limit to one base session"`
}

type envParams struct {
	Key string `json:"key" jsonschema:"the environment key to read"`
}

type emptyParams struct{}

type clientsParams struct {
	Tag *string `json:"tag,omitempty" jsonschema:"only the client carrying this tag, the one a bare attach was given with --client-tag; not found when no client carries it"`
}

type agentsParams struct {
	Last bool `json:"last,omitempty" jsonschema:"also read the one line each agent last said (or the question a blocked one waits on), and mark one whose input box is not shown (no_input_box); costs one capture per row"`
}

type acknowledged struct {
	Target string `json:"target"`
}

type markerResult struct {
	Found bool `json:"found"`
	// ExitCode is present only when a well-formed marker was found. A marker
	// that is present but malformed reports not-found, which is a false
	// negative in the safe direction.
	ExitCode *int `json:"exit_code,omitempty"`
}

// Value is omitted only when the key is absent (api §5): a key set to the
// empty string answers "value": "" here as at the CLI door.
type envResult struct {
	Key     string  `json:"key"`
	Present bool    `json:"present"`
	Value   *string `json:"value,omitempty"`
}

type versionResult struct {
	Version string `json:"version"`
}

func register(s *sdk.Server) {
	addTool(s, "start_session", "Create a session, or reuse one that is already alive.",
		func(ctx context.Context, ol *olympus.Olympus, in startParams) (backend.Session, []olympus.Warning, error) {
			session, err := ol.Session(ctx, in.Name, sessionOptions(in)...)
			if err != nil {
				return backend.Session{}, nil, err
			}
			row := session.Row()
			row.Outcome = session.Outcome()
			return row, sizeWarnings(ol, in), nil
		})

	addTool(s, "list_sessions", "List sessions on the resolved backend. Sessions are backend-scoped and never migrate.",
		func(ctx context.Context, ol *olympus.Olympus, _ emptyParams) ([]backend.Session, []olympus.Warning, error) {
			sessions, err := ol.Sessions(ctx)
			if err != nil {
				return nil, nil, err
			}
			if sessions == nil {
				// Never null: an empty collection is an empty list.
				sessions = []backend.Session{}
			}
			return sessions, ol.SessionWarnings(sessions), nil
		})

	addTool(s, "stop_session", "End a session, interrupting it before forcing. Reports gone, graceful, or killed; all three are successes.",
		func(ctx context.Context, ol *olympus.Olympus, in stopParams) (olympus.Stopped, []olympus.Warning, error) {
			var opts []olympus.StopOption
			if in.Force {
				opts = append(opts, olympus.Force())
			}
			if in.Presses > 0 {
				opts = append(opts, olympus.Presses(in.Presses))
			}
			if in.InterruptSeconds > 0 {
				opts = append(opts, olympus.InterruptTimeout(time.Duration(in.InterruptSeconds)*time.Second))
			}
			stopped, err := ol.Stop(ctx, in.Target, opts...)
			return stopped, stopped.Warnings, err
		})

	addTool(s, "session_info", "Report a session's detail and whether it is present. Does NOT fail on a target that does not exist: state is present, absent, or error.",
		func(ctx context.Context, ol *olympus.Olympus, in targetParams) (olympus.Info, []olympus.Warning, error) {
			info, err := ol.Info(ctx, in.Target)
			return info, info.Warnings, err
		})

	addTool(s, "type_text", "Place literal text in the input line WITHOUT submitting it.",
		func(ctx context.Context, ol *olympus.Olympus, in textParams) (acknowledged, []olympus.Warning, error) {
			return withSession(ctx, ol, in.Target, func(s *olympus.Session) (acknowledged, error) {
				// With submit this is a composed inject-then-submit, so it
				// goes through the one call that retries the terminator
				// (§4.4).
				if in.Submit {
					return acknowledged{Target: s.Name()}, s.TypeAndSubmit(ctx, in.Text)
				}
				return acknowledged{Target: s.Name()}, s.Type(ctx, in.Text)
			})
		})

	addTool(s, "send_text", "Deliver text, confirm it is on screen, and only then submit it. A target whose agent is waiting on a person, or shows something open over its input box, is refused with AGENT_BLOCKED and nothing is typed; answer or close it with press_keys. The second adds reason: no_input_box. If the prompt opens, or the input box goes away, after the text was typed, the send stops before the Enter, the error adds typed: true, and the text may still be in the input box. An input box that shows only part of the text fails with TIMEOUT and typed: true, unsubmitted: read it with screen and clear it before sending again.",
		func(ctx context.Context, ol *olympus.Olympus, in textParams) (acknowledged, []olympus.Warning, error) {
			return withSession(ctx, ol, in.Target, func(s *olympus.Session) (acknowledged, error) {
				if in.Atomic {
					// Verification and atomicity cannot be combined: a
					// verified send's terminator is a separate call, and any
					// cross-invocation retry re-types the text and doubles it.
					if in.NoSubmit {
						return acknowledged{}, backend.Errorf(backend.CodeUsage,
							"atomic and no_submit cannot be combined: an atomic send is defined by delivering the terminator with the text")
					}
					return acknowledged{Target: s.Name()}, s.SendAtomic(ctx, in.Text)
				}
				var opts []olympus.SendOption
				if in.NoSubmit {
					opts = append(opts, olympus.WithoutSubmit())
				}
				if in.Seconds > 0 {
					opts = append(opts, olympus.VerifyBudget(time.Duration(in.Seconds)*time.Second))
				}
				return acknowledged{Target: s.Name()}, s.Send(ctx, in.Text, opts...)
			})
		})

	addTool(s, "press_keys", "Press named keys. Key names are Olympus's own and are translated per backend.",
		func(ctx context.Context, ol *olympus.Olympus, in keysParams) (acknowledged, []olympus.Warning, error) {
			keys := make([]backend.Key, 0, len(in.Keys))
			for _, name := range in.Keys {
				keys = append(keys, backend.Key(name))
			}
			return withSession(ctx, ol, in.Target, func(s *olympus.Session) (acknowledged, error) {
				return acknowledged{Target: s.Name()}, s.Press(ctx, keys...)
			})
		})

	addTool(s, "paste_text", "Place multi-line text in the input line. The final line is never submitted without a separate terminator.",
		func(ctx context.Context, ol *olympus.Olympus, in textParams) (acknowledged, []olympus.Warning, error) {
			return withSession(ctx, ol, in.Target, func(s *olympus.Session) (acknowledged, error) {
				if in.Enter {
					return acknowledged{Target: s.Name()}, s.PasteAndSubmit(ctx, in.Text)
				}
				return acknowledged{Target: s.Name()}, s.Paste(ctx, in.Text)
			})
		})

	addTool(s, "screen", "Read the screens of one or more sessions in a single call. A target on the alternate screen is captured like any other, and meta.alt_screen tells you there is no scrollback behind it: a history request against such a target is dropped, with a warning.",
		func(ctx context.Context, ol *olympus.Olympus, in captureParams) (olympus.Screens, []olympus.Warning, error) {
			var opts []olympus.ScreenOption
			if in.Colors {
				opts = append(opts, olympus.WithColors())
			}
			if in.History > 0 {
				opts = append(opts, olympus.WithHistory(in.History))
			}
			captured, err := ol.Screens(ctx, in.Targets, opts...)
			return captured, captured.Warnings, err
		})

	addTool(s, "new_session", "Create a session, failing with a conflict if the name is taken. Use start_session to create-or-reuse; this is for a caller that means the session must not already exist.",
		func(ctx context.Context, ol *olympus.Olympus, in startParams) (backend.Session, []olympus.Warning, error) {
			session, err := ol.Create(ctx, in.Name, sessionOptions(in)...)
			if err != nil {
				return backend.Session{}, nil, err
			}
			return session.Row(), sizeWarnings(ol, in), nil
		})

	addTool(s, "list_panes", "List panes: every pane on the backend, or one session's. A pane id is not unique across rows once views exist, since a base and its views share the underlying pane.",
		func(ctx context.Context, ol *olympus.Olympus, in listPaneParams) ([]backend.Pane, []olympus.Warning, error) {
			panes, err := ol.Panes(ctx, in.Target)
			return panes, ol.PaneWarnings(), err
		})

	addTool(s, "rename_session", "Give a target a new name in place: what listings and every client show afterwards, and what it answers to. On herdr the level named is renamed (workspace, tab or pane); on tmux a session, a `<session>:<window>`, or a pane's title. Unsupported where names are fixed at creation (zmx, meja); `capabilities` reports it as rename.",
		func(ctx context.Context, ol *olympus.Olympus, in renameParams) (renameResult, []olympus.Warning, error) {
			if err := ol.Rename(ctx, in.Target, in.Name); err != nil {
				return renameResult{}, nil, err
			}
			return renameResult{Target: in.Target, Name: in.Name}, nil, nil
		})
	addTool(s, "focus_session", "Steer the server's focus onto a target — the workspace, tab or pane its session client shows — without attaching. Every session client on a server shows the server's one focus, so a caller holding clients onto several targets re-steers when it brings one to the front. On tmux a `<session>:<window>` or a pane id; on herdr a workspace, tab or pane. Unsupported where a session is one pane (zmx, meja); `capabilities` reports it as focus.",
		func(ctx context.Context, ol *olympus.Olympus, in focusSessionParams) (focusSessionResult, []olympus.Warning, error) {
			if err := ol.Focus(ctx, in.Target); err != nil {
				return focusSessionResult{}, nil, err
			}
			return focusSessionResult{Target: in.Target}, nil, nil
		})
	addToolWith(s, "session_status", "Read, set, or wait for a session's status: an opaque label a process INSIDE a session leaves for whoever drives it from outside. It answers what a capture cannot — a program at a prompt and a program mid-work render identically. Olympus never interprets the value and defines no vocabulary of states. With no target it addresses the session this server's own process runs in, on that session's server. An empty set clears the status. Not every backend can carry one; `capabilities` reports it as session_status.",
		openStatusTarget,
		func(ctx context.Context, ol *olympus.Olympus, in statusParams) (statusResult, []olympus.Warning, error) {
			if in.Set != nil && in.Wait != "" {
				return statusResult{}, nil, backend.Errorf(backend.CodeUsage, "set and wait cannot be combined")
			}
			target := in.Target
			if target == "" {
				// openStatusTarget already refused a process outside a
				// session, so this answers.
				here, err := olympus.Self(ctx)
				if err != nil {
					return statusResult{}, nil, err
				}
				target = here.Session
			}
			session, err := ol.Open(ctx, target)
			if err != nil {
				return statusResult{}, nil, err
			}
			out := statusResult{Session: target}
			switch {
			case in.Set != nil:
				if err := session.SetStatus(ctx, *in.Set); err != nil {
					return statusResult{}, nil, err
				}
				out.Status = *in.Set
			case in.Wait != "":
				var opts []olympus.WaitOption
				if in.Seconds > 0 {
					opts = append(opts, olympus.WaitTimeout(time.Duration(in.Seconds)*time.Second))
				}
				if in.Interval > 0 {
					opts = append(opts, olympus.WaitInterval(time.Duration(in.Interval)*time.Millisecond))
				}
				got, err := session.WaitForStatus(ctx, in.Wait, opts...)
				if err != nil {
					return statusResult{}, nil, err
				}
				out.Status = got
			default:
				got, err := session.Status(ctx)
				if err != nil {
					return statusResult{}, nil, err
				}
				out.Status = got
			}
			return out, nil, nil
		})

	addFreestandingTool(s, "self", "Report which session this MCP server is running inside, if any. Being outside one is an answer, not a failure. Nested sessions report no single address, because the environment cannot say which is inner.", false,
		func(ctx context.Context, _ emptyParams) (olympus.Identity, []olympus.Warning, error) {
			// Answers about this PROCESS, so the handle's configured backend
			// is deliberately not consulted: it describes what this server
			// would address, not where it is.
			here, err := olympus.Self(ctx)
			if err != nil && !here.Inside {
				return olympus.Identity{}, nil, err
			}
			if err != nil {
				return here, []olympus.Warning{{Code: olympus.WarningDegraded,
					Message: "the session's name could not be read: " + err.Error()}}, nil
			}
			return here, nil, nil
		})

	addTool(s, "capabilities", "Report what the resolved backend can do. Branch on these rather than on an unsupported error.",
		func(ctx context.Context, ol *olympus.Olympus, _ emptyParams) (backend.Capabilities, []olympus.Warning, error) {
			return ol.Capabilities(), nil, nil
		})

	addTool(s, "wait_for", "Block until a regular expression matches a line of the visible screen, and report the screen with the matched line. The pattern is tried against each line on its own, so ^ and $ anchor to a line: write `^>>>\\s*$` for a REPL prompt, and match text the program prints rather than a shell prompt, whose shape varies by shell and theme. Waits 30 seconds by default, re-reading every 250 ms; running out of time is a TIMEOUT error, and a session that disappears fails at once with SESSION_NOT_FOUND.",
		func(ctx context.Context, ol *olympus.Olympus, in waitParams) (olympus.Screen, []olympus.Warning, error) {
			session, err := ol.Open(ctx, in.Target)
			if err != nil {
				return olympus.Screen{}, nil, err
			}
			var opts []olympus.WaitOption
			if in.Seconds > 0 {
				opts = append(opts, olympus.WaitTimeout(time.Duration(in.Seconds)*time.Second))
			}
			if in.Interval > 0 {
				opts = append(opts, olympus.WaitInterval(time.Duration(in.Interval)*time.Millisecond))
			}
			screen, err := session.WaitFor(ctx, in.Pattern, opts...)
			return screen, screen.Warnings, err
		})

	addTool(s, "run_command", "Run a command and wait for it. A non-zero exit code is a RESULT in exit_code, not a failure.",
		func(ctx context.Context, ol *olympus.Olympus, in commandParams) (olympus.Result, []olympus.Warning, error) {
			var opts []olympus.RunOption
			if in.Seconds > 0 {
				opts = append(opts, olympus.RunTimeout(time.Duration(in.Seconds)*time.Second))
			}
			if in.Throwaway {
				if in.Target != "" {
					return olympus.Result{}, nil, backend.Errorf(backend.CodeUsage,
						"a throwaway run creates its own session, so it takes no target")
				}
				result, warnings, err := ol.RunOnce(ctx, in.Command, opts)
				if err != nil {
					// A cleanup failure is reported beside the run's own
					// (behavior §6.10).
					return olympus.Result{}, nil, withWarnings(err, warnings)
				}
				return result, warnings, nil
			}
			// Not through withSession: it has no warnings channel, and a run
			// that recovered its exit code without the start marker owes the
			// caller that disclosure (§6.2).
			session, err := ol.Open(ctx, in.Target)
			if err != nil {
				return olympus.Result{}, nil, err
			}
			result, err := session.Exec(ctx, in.Command, opts...)
			return result, result.Warnings, err
		})

	addTool(s, "start_run", "Start a command and return an id to poll. Nothing is written down; the id is the whole handle.",
		func(ctx context.Context, ol *olympus.Olympus, in commandParams) (olympus.Started, []olympus.Warning, error) {
			if in.Throwaway {
				// A throwaway session is killed the moment the run returns,
				// leaving nothing to poll (behavior §6.10).
				return olympus.Started{}, nil, backend.Errorf(backend.CodeUsage,
					"a detached run needs a target: a throwaway session is killed when the run returns, leaving nothing to poll")
			}
			return withSession(ctx, ol, in.Target, func(s *olympus.Session) (olympus.Started, error) {
				job, err := s.Start(ctx, in.Command)
				if err != nil {
					return olympus.Started{}, err
				}
				return olympus.Started{CommandID: job.ID()}, nil
			})
		})

	addTool(s, "poll_run", "Ask whether a detached run has finished. Branch on status first: exit_code is present only when completed.",
		func(ctx context.Context, ol *olympus.Olympus, in pollParams) (olympus.PollResult, []olympus.Warning, error) {
			session, err := ol.Open(ctx, in.Target)
			if err != nil {
				if backend.CodeOf(err) == backend.CodeSessionNotFound {
					// Poll answers about the COMMAND, never about the backend:
					// a target that never existed and one that vanished are
					// indistinguishable from here (behavior §6.8).
					return olympus.PollResult{State: "died", Reason: "the session is no longer present"}, nil, nil
				}
				return olympus.PollResult{}, nil, err
			}
			var opts []olympus.RunOption
			if in.Lines > 0 {
				opts = append(opts, olympus.PollWindow(in.Lines))
			}
			// Neither spelling given leaves the id empty, which the ergonomic
			// layer refuses as USAGE: the schema accepts either name, so it
			// can no longer require one.
			result, err := session.Poll(ctx, in.runID(), opts...)
			return result, result.Warnings, err
		})

	addTool(s, "exit_status", "Read a caller-supplied completion marker off the screen, for the wrapper pattern `cmd; echo DONE:$?`. The marker is the whole prefix, separator included — `DONE:`, not `DONE` — and the exit code is the token immediately after it; Olympus skips no separator of its own. The marker is always yours to choose; there is no default. An unmatched marker reports not-found, which legitimately means the command has not finished, so a wrong marker waits forever without erroring.",
		func(ctx context.Context, ol *olympus.Olympus, in markerParams) (markerResult, []olympus.Warning, error) {
			session, err := ol.Open(ctx, in.Target)
			if err != nil {
				return markerResult{}, nil, err
			}
			got, err := session.ReadExitStatus(ctx, in.Marker, in.Lines)
			return markerResult{Found: got.Found, ExitCode: got.ExitCode}, got.Warnings, err
		})

	addTool(s, "create_view", "Create an independently-scrollable view onto a session. Not every backend has this concept.",
		func(ctx context.Context, ol *olympus.Olympus, in viewParams) (backend.View, []olympus.Warning, error) {
			var opts []olympus.ViewOption
			if in.NoMouse {
				opts = append(opts, olympus.WithoutMouse())
			}
			if in.Name != "" {
				opts = append(opts, olympus.WithViewName(in.Name))
			}
			if in.Window != "" {
				opts = append(opts, olympus.WithViewWindow(in.Window))
			}
			view, err := ol.CreateView(ctx, in.Base, opts...)
			return view, nil, err
		})

	addTool(s, "scroll_view", "Scroll a view back into its history. The scroll position is shared with the base, so the base and its other views scroll too.",
		func(ctx context.Context, ol *olympus.Olympus, in scrollParams) (acknowledged, []olympus.Warning, error) {
			lines := olympus.DefaultScrollLines
			if in.Lines != nil {
				lines = *in.Lines
			}
			return acknowledged{Target: in.View}, nil, ol.ScrollView(ctx, in.View, lines)
		})

	addTool(s, "focus_view", "Select the pane of a view's current window that contains a cell (col, row), 0-based within the client area, and report its id. For a view attached with mouse reporting off, where a click never reaches the multiplexer. The active pane is shared with the base, so the base follows. A cell on a border or outside every pane selects nothing and reports an empty pane, which is a result rather than an error.",
		func(ctx context.Context, ol *olympus.Olympus, in focusParams) (focusResult, []olympus.Warning, error) {
			pane, err := ol.FocusView(ctx, in.View, in.Col, in.Row)
			return focusResult{View: in.View, Col: in.Col, Row: in.Row, Pane: pane}, nil, err
		})

	addTool(s, "list_views", "List views, optionally for one base session.",
		func(ctx context.Context, ol *olympus.Olympus, in listViewParams) ([]backend.View, []olympus.Warning, error) {
			views, err := ol.Views(ctx, in.Base)
			if views == nil {
				views = []backend.View{}
			}
			return views, nil, err
		})

	addTool(s, "server_env", "Read a key from the multiplexer server's global environment. An unset key is a real answer, not an error.",
		func(ctx context.Context, ol *olympus.Olympus, in envParams) (envResult, []olympus.Warning, error) {
			value, present, err := ol.ServerEnv(ctx, in.Key)
			if err != nil {
				return envResult{}, nil, err
			}
			out := envResult{Key: in.Key, Present: present}
			if present {
				out.Value = &value
			}
			return out, nil, nil
		})

	addTool(s, "list_servers", "List the resolved backend's servers: the level above sessions, each behind its own socket. Not every backend can enumerate them.",
		func(ctx context.Context, ol *olympus.Olympus, _ emptyParams) ([]backend.Server, []olympus.Warning, error) {
			servers, err := ol.Servers(ctx)
			if servers == nil {
				servers = []backend.Server{}
			}
			return servers, nil, err
		})

	addTool(s, "start_server", "Bring a server up without creating a session on it, and wait for it to answer. Omit the name for the backend's default server. A backend that restores what it was running brings those panes back with it, which is what this is for after a machine reboots. Reports running (it was already up) or started.",
		func(ctx context.Context, ol *olympus.Olympus, in startServerParams) (olympus.StartedServer, []olympus.Warning, error) {
			started, err := ol.StartServer(ctx, in.Name)
			return started, nil, err
		})

	addTool(s, "stop_server", "Stop a server by name, with every session on it. Reports gone (it was not running) or killed.",
		func(ctx context.Context, ol *olympus.Olympus, in serverParams) (olympus.StoppedServer, []olympus.Warning, error) {
			stopped, err := ol.StopServer(ctx, in.Name)
			return stopped, nil, err
		})

	addTool(s, "list_clients", "List the clients attached to the server and what each shows: its id and tag, the session, window and pane it is on (on herdr a workspace, a tab and a pane, each a target), whether that window is zoomed, and whether the client has applied its view. It answers which workspace, tab and pane a person's client is on right now, including a pane they focused with the client's own keys. Give tag for the one client carrying it; none carrying it is SESSION_NOT_FOUND. Only a herdr server that advertises client_view_focus reports this; every other backend and server is UNSUPPORTED. zoomed and view_applied are omitted where the server does not report them.",
		func(ctx context.Context, ol *olympus.Olympus, in clientsParams) ([]backend.Client, []olympus.Warning, error) {
			var opts []olympus.ClientsOption
			if in.Tag != nil {
				opts = append(opts, olympus.WithClientTag(*in.Tag))
			}
			clients, err := ol.Clients(ctx, opts...)
			if clients == nil {
				clients = []backend.Client{}
			}
			return clients, nil, err
		})

	addTool(s, "list_agents", "List the coding agents running in panes: which pane, which agent, its status (working, idle, blocked) and its title where the backend detects agents itself. Every backend answers; a row found by command has its status read off the pane's screen (status_source: screen), and a screen no rule recognises is unknown. Ask for last to also get the line each agent said, which is what tells you WHAT a blocked one is waiting on.",
		func(ctx context.Context, ol *olympus.Olympus, in agentsParams) ([]backend.Agent, []olympus.Warning, error) {
			var opts []olympus.AgentOption
			if in.Last {
				opts = append(opts, olympus.WithLast())
			}
			agents, err := ol.Agents(ctx, opts...)
			if agents == nil {
				agents = []backend.Agent{}
			}
			return agents, nil, err
		})

	// The vocabulary is Olympus's own table, not a backend's, so this tool
	// resolves none: an agent asking what Olympus knows must get an answer on
	// a machine with no multiplexer installed.
	addFreestandingTool(s, "list_kinds", "List the agent vocabulary list_agents reports names in: one row per canonical agent name, with every executable token that names it and the package directories that identify it. Derived from the detection tables themselves, so it cannot disagree with what list_agents matches on.", false,
		func(ctx context.Context, _ emptyParams) ([]backend.AgentKind, []olympus.Warning, error) {
			return olympus.Kinds(), nil, nil
		})

	addFreestandingTool(s, "doctor", "Report what is installed, which backend resolves and why, where sessions live, and what each backend can do.", true,
		func(ctx context.Context, _ emptyParams) (olympus.Diagnosis, []olympus.Warning, error) {
			return olympus.Diagnose(ctx, addressing()...), nil, nil
		})

	// A version tool must exist so a consumer can floor-check without shelling
	// out, and it reports the same literal the server identity carries
	// (behavior §15.6).
	addFreestandingTool(s, "version", "Report the Olympus version.", false,
		func(ctx context.Context, _ emptyParams) (versionResult, []olympus.Warning, error) {
			return versionResult{Version: olympus.Version}, nil, nil
		})
}

// withSession opens a handle without creating anything, so no tool can bring a
// session into being by being asked about it.
func withSession[Out any](ctx context.Context, ol *olympus.Olympus, target string, fn func(*olympus.Session) (Out, error)) (Out, []olympus.Warning, error) {
	var zero Out
	session, err := ol.Open(ctx, target)
	if err != nil {
		return zero, nil, err
	}
	out, err := fn(session)
	return out, nil, err
}
