package backend

// A Name identifies a backend. It is the key sessions are scoped by: the same
// session name on tmux and on zmx are different sessions, which is why every
// envelope discloses the resolved backend (behavior §0.4).
type Name string

const (
	Tmux  Name = "tmux"
	Zmx   Name = "zmx"
	Meja  Name = "meja"
	Herdr Name = "herdr"
)

// A Liveness classifies whether a row's session is alive, produced by the
// backend and never by a consumer parsing error strings (behavior §3.2).
type Liveness string

const (
	// LivenessPresent is a live session the backend vouches for.
	LivenessPresent Liveness = "present"
	// LivenessGone is positive evidence of death: safe to finalize and reap.
	LivenessGone Liveness = "gone"
	// LivenessUnknown is a row that exists but could not be confirmed this
	// pass. Consumers MUST treat it as present for reap purposes — never
	// finalize on doubt.
	LivenessUnknown Liveness = "unknown"
)

// OrUnknown resolves an unset classification to LivenessUnknown. The zero value
// of a tri-state is the doubtful arm, not the confident one: a backend that
// forgets to classify a row must not thereby claim it is gone, and must not
// emit an empty string no consumer branches on.
func (l Liveness) OrUnknown() Liveness {
	if l == "" {
		return LivenessUnknown
	}
	return l
}

// A State is the presence probe's tri-state answer (behavior §3.5). It is
// deliberately distinct from Liveness: this answers "does the target exist",
// where StateError means the backend could not be asked at all.
type State string

const (
	StatePresent State = "present"
	StateAbsent  State = "absent"
	StateError   State = "error"
)

// An Outcome reports what starting a session actually did (behavior §2.6). It
// appears only on start.
type Outcome string

const (
	OutcomeCreated Outcome = "created"
	OutcomeReused  Outcome = "reused"
	OutcomeReaped  Outcome = "reaped"
)

// A Session is one listed session row.
type Session struct {
	Name     string   `json:"name"`
	ID       string   `json:"id"`
	Attached bool     `json:"attached"`
	Dead     bool     `json:"dead"`
	Liveness Liveness `json:"liveness"`
	CWD      string   `json:"cwd"`
	// Focused marks the one session EVERY client attached to the server is
	// showing, on a backend where clients share one view (herdr below 0.9.0:
	// the focused workspace, which every session client displays). A consumer
	// steering clients (§8.10) reads it to tell a client whose target is not
	// what it is showing.
	//
	// Absent on backends whose clients each show their own session, and absent
	// on herdr from 0.9.0, where a client keeps whatever it was last steered
	// onto (§3.4). The server still HAS a focus there and steering still
	// works; it just says where the next client will land rather than what the
	// running ones display, which is not the question the flag is read for. No
	// row carrying it means "cannot say", never "the focus is elsewhere".
	Focused bool `json:"focused,omitempty"`
	// Outcome is set by start and left empty everywhere else, so a listing row
	// never implies an action was taken.
	Outcome Outcome `json:"outcome,omitempty"`
}

// A Pane is one listed pane row.
//
// Three of these fields mean genuinely different things per backend and MUST be
// documented at every door rather than reported as equivalent (behavior §3.4):
// CreatedAt is session-granular on both backends; CurrentPath is live on tmux
// and on zmx is the spawn directory until a shell reports another;
// CurrentCommand is the live foreground process on tmux and the static spawn
// argv on zmx.
//
// ID is not unique across rows once a grouped view exists, since a base session
// and its views share the same underlying pane. A consumer needing one row per
// logical session dedupes by ID, keeping the earliest CreatedAt.
type Pane struct {
	ID          string `json:"pane_id"`
	SessionName string `json:"session_name"`
	SessionID   string `json:"session_id"`
	WindowIndex int    `json:"window_index"`
	Dead        bool   `json:"dead"`
	// CreatedAt is Unix seconds.
	CreatedAt      int64    `json:"created_at"`
	CurrentPath    string   `json:"current_path"`
	CurrentCommand string   `json:"current_command"`
	Liveness       Liveness `json:"liveness"`
	// WindowName is the name of the window (tmux) or tab (herdr) the pane
	// sits in, and Title the pane's own title (tmux) or label (herdr) — the
	// two names Rename can set below the session (behavior §2.11). Empty
	// where the backend has no such name, or none has been given.
	WindowName string `json:"window_name,omitempty"`
	Title      string `json:"title,omitempty"`
	// PID is the pane's process id where the backend reports one: the process
	// the pane was spawned on (tmux `#{pane_pid}`, zmx's `pid=` field). Zero
	// where the backend does not report one (meja, herdr) — see behavior
	// §3.4. It is the root the agent listing walks (§3.7).
	PID int `json:"pid,omitempty"`
}

// A ScreenMeta carries what a capture could not put in the text itself
// (behavior §5.5). AltScreen is what makes an empty capture mean "skipped by
// design" rather than "nothing there".
type ScreenMeta struct {
	AltScreen bool `json:"alt_screen"`
	// ScrollPosition is lines scrolled up from the live bottom, 0 when not in
	// copy mode. tmux-only; zmx is always the zero value.
	ScrollPosition int `json:"scroll_position"`
}

// Capabilities are the static, subprocess-free backend facts a consumer
// feature-probes before hitting an unsupported error (behavior §13).
//
// Backend is carried on the value so a Capabilities is self-describing in Go,
// but is not marshalled: on the wire capabilities always hang off a row that
// already names the backend, and repeating it there would be a second place
// for the two to disagree.
//
// There is deliberately no capability for whether a session outlives its
// command. That is a property of the caller's own wrapper, not of backend
// mechanics.
type Capabilities struct {
	Backend          Name `json:"-"`
	NativeScrollback bool `json:"native_scrollback"`
	Views            bool `json:"views"`
	RemainOnExit     bool `json:"remain_on_exit"`
	ServerEnv        bool `json:"server_env"`
	// ControlKeys reports whether control keys reach the session.
	//
	// This is the capability that decides whether a full-screen program can be
	// DRIVEN, as opposed to merely started and read. An editor is left with
	// Ctrl-X and saved with Ctrl-O; a pager is scrolled with Ctrl-F. Where
	// these are not delivered a caller can open such a program and watch it,
	// and never get out of it.
	//
	// Measured, rather than assumed from the backend's documentation: sending
	// each byte to `cat -v` and reading back what arrived. tmux delivers the
	// control range, tab and escape. zmx delivers printable text, tab and the
	// terminator, but drops the control letters, a lone escape, and the arrow
	// and home keys — while passing page-up and the function keys. The boundary
	// is not fully characterized and is not worth characterizing: what a caller
	// needs to know is that control keys cannot be relied on there.
	ControlKeys bool `json:"control_keys"`
	// SpawnSizing reports whether a session's size can be chosen when it is
	// created.
	//
	// A capability rather than a warning alone because the caller's approach
	// changes: with it, ask for the size you need; without it, the session
	// takes the backend's own and a caller who needs a specific width has to
	// resize after attaching, or accept whatever it gets. Measured — a 120x40
	// request becomes 120x40 on tmux and 80x23 on meja.
	SpawnSizing bool `json:"spawn_sizing"`
	// SpawnCommand reports whether a session can be spawned directly onto an
	// argv, executed rather than typed (behavior §2.3).
	//
	// It is a capability rather than an assumption because a backend can own
	// the process it starts without letting a caller choose it: a multiplexer
	// whose panes always run the shell its own configuration names has nowhere
	// to put a per-session argv, and CreateSpec.Command is then a request it
	// cannot honour at all. Measured — tmux, zmx and meja each exec the argv;
	// herdr has no per-pane program, so it refuses the field.
	//
	// The caller's approach changes with it, which is what makes it a
	// capability and not a degraded-operation warning: with it, spawn the
	// program; without it, start a shell and drive the program from inside,
	// accepting that the command line is echoed into the session's own output
	// and that shell metacharacters are the caller's to quote.
	SpawnCommand bool `json:"spawn_command"`
	// SessionStatus reports whether a session can carry an opaque label a
	// process inside it sets for whoever drives it from outside.
	//
	// It is a capability rather than an assumption because a backend needs
	// somewhere to keep it that outlives the process that set it: the reporter
	// is inside the session and the reader is outside, and they never run at
	// the same moment. A backend without such a place MUST refuse the write
	// rather than swallow it, or a caller waits forever for a state that can
	// never be reported.
	SessionStatus bool `json:"session_status"`
	// TracksAltScreen reports whether capture metadata's alt-screen flag
	// means anything on this backend. Without it a caller cannot tell "this
	// pane is not on the alternate screen" from "this backend does not
	// track that", and an empty capture is ambiguous in exactly the way the
	// flag exists to prevent (behavior §5.3).
	TracksAltScreen bool `json:"tracks_alt_screen"`
	// Servers reports whether the backend can enumerate its servers — the
	// level above sessions, each behind its own socket (§13.2). With it, a
	// caller can discover a server by name and select it with --server;
	// without it, the only way to address a server is to already know its
	// socket. It says nothing about stopping one: a backend can enumerate
	// servers it has no way to stop, and reports that as unsupported.
	Servers bool `json:"servers"`
	// SessionClient reports whether the backend has a session client that is
	// distinct from its raw per-pane stream — chrome, selection, scrollback,
	// copy — which an attach can ask for (behavior §8.10). Only herdr draws
	// the distinction; everywhere else the ordinary attach already is the
	// session client, and asking for one is refused as a caller mistake.
	SessionClient bool `json:"session_client"`
	// Bare reports whether an attach can show a session as a plain pane with
	// no chrome: herdr's session client with its chrome hidden, or a throwaway
	// view on tmux (behavior §8.9). A caller offering a "clean" attach branches
	// on this rather than on the backend's name.
	Bare bool `json:"bare"`
	// Focus reports whether the server's focus can be steered onto a target
	// without attaching (behavior §8.10). True where a server-side focus is
	// what a client reads when it comes up (herdr's session client, tmux's
	// plain session); false where a session is one pane and there is nothing
	// to steer.
	//
	// It says the steering works, not that every client follows it. On herdr
	// from 0.9.0 a client already attached keeps its own view, so steering
	// decides what the NEXT client shows; Session.Focused is where that
	// difference is reported.
	Focus bool `json:"focus"`
	// Rename reports whether a target can be given a new name in place
	// (behavior §2.11): a session, and a window, tab or pane where the
	// backend names those too. False where names are fixed at creation.
	Rename bool `json:"rename"`
	// AgentStatus reports whether agent rows can carry a status (behavior
	// §3.7): the backend detects agents itself, or its panes can be
	// captured so the ergonomic layer can read a status off the screen. A
	// row says which in status_source. Without it every row's status is
	// unknown.
	AgentStatus bool `json:"agent_status"`
}
