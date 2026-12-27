# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses
[semantic versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.41.0]

### Changed

- **meja 0.0.26 is the oldest version supported**, up from 0.0.25. It is the
  first that takes input without an attached client. On an older one a send to
  a session with no client fails with `BACKEND_UNAVAILABLE`, and `doctor`
  reports it as below the floor. The headless client Olympus attached for each
  send there is gone.
- **With `--no-lock`, two atomic sends into one meja session can interleave**,
  one landing between the other's text and its Enter. The write lock, on unless a
  caller opts out, still prevents it.

## [0.40.11]

### Fixed

- **An attach on meja says what happens to other clients.** meja ends the
  previous client when a new one attaches. The notice said it stayed, and
  `--keep-others`, which meja cannot honour, said nothing.
- **`watch` on meja no longer ends the client on the session.** It detached
  whoever was attached. It now fails with `CONFLICT` and leaves them be, and so
  does a second `watch` on one session.
- **A cancelled attach on meja frees the session at once.** Its client was
  killed, and meja listed it as attached for about six seconds more.

## [0.40.10]

### Fixed

- **Overlapping writes into one meja session no longer drop each other.** On
  meja 0.0.25, with `--no-lock`, one could fail with `target client
  disconnected` when another's client went away. A follow starting or ending
  could do the same to any write.
- **`agents --last` reads the work above a notice.** Where Claude Code drew
  `1% until auto-compact`, a tip or its background hint over its input box,
  `last` was that notice rather than the line above it.

## [0.40.9]

### Fixed

- **`focus` and `rename` take `<session>:<window>` on tmux again.** Since 0.33.2
  both answered `SESSION_NOT_FOUND` for a window that exists.
- **`attached` is true on tmux with two or more clients.** Session and view rows
  reported it only when exactly one client was attached.
- **`send --atomic` takes any single line.** Text such as `it's fine` or
  `look at # 3` was refused as `USAGE` by the shell rules `run` applies to a
  command.
- **An empty client tag is `USAGE`.** `clients --tag ""` listed every client,
  and `attach --client-tag ""` launched one under a generated tag.
- **`doctor` no longer claims a herdr configuration the caller wrote.** With a
  `config.toml` of the caller's own beside the socket it reported Olympus's pins
  as in force, whatever that file set.
- **A meja client that exited is reported as exited.** The error for a client
  that never became usable always said it was still running.
- **`scroll_view` says the base scrolls too.** Its description said the base was
  left untouched.

## [0.40.8]

### Fixed

- **A session's directory is read on zmx 0.8.0 and newer.** zmx renamed the
  listing's `start_dir` to `cwd` and made it a `file://` URL, so `cwd` and
  `current_path` came back empty. Both forms are read now. On those versions
  the directory follows a shell that reports it with OSC 7, and is empty while
  the shell reports another machine's. The `DEGRADED` warning on a pane listing
  says so.

## [0.40.7]

### Changed

- **On herdr, the reads a caller polls run no process.** The snapshot every
  target is resolved in, the agent listing, a pane's process info and a capture
  go over herdr's API socket. Each ran `herdr` before, so `agents --last` ran
  four or more processes per agent and a bare attach ran two a second.

### Fixed

- **An attach ends with its client while a `go` or a `focus` is under way.**
  The move waited for a client that had already left, and held the attach open
  for up to 5 s after its last output.

## [0.40.6]

### Fixed

- **`send --help` and the behavior spec name a lost meja paste.** Both said
  only an Enter of unknown delivery leaves an atomic send unmarked. A paste
  lost with its client on meja is left unmarked the same way, with its text
  possibly in the input line, and both now say so.

## [0.40.5]

### Fixed

- **A failed Enter that left its text behind is marked `typed` whatever its
  code.** A send, a run, or a type or paste with its submit, whose retried
  Enter failed with a code of its own, such as a `TIMEOUT` waiting for meja's
  client, kept the code but not `typed`, though the text was in the input line.
  So did an atomic send on meja. Both are now marked `typed` and keep their
  code. A gone session (`SESSION_NOT_FOUND`) and an Enter of unknown delivery
  stay unmarked, on zmx's atomic send too, where a gone session used to become
  a `TIMEOUT`. `send --help` now names both exceptions.

## [0.40.4]

### Fixed

- **Two more ways to leave a text unsubmitted are marked `typed`.** A run whose
  context ended in the pause between its command line and its Enter, and an
  atomic send on meja whose Enter failed after the paste landed, returned an
  error without `typed`, though the text was in the input line and a second
  attempt would type it again. Both are now a `TIMEOUT` marked `typed`. On
  meja, as for a retried Enter, a failure of unknown delivery or with a code of
  its own keeps what it has.
- **`send --help` says exactly when a failure is typed.** It said every Enter
  that could not be delivered was marked `typed`, where only one that failed
  with no code of its own is, and called `--atomic` retry-safe without saying a
  failure marked `typed` has left its text behind.

## [0.40.3]

### Fixed

- **A text left unsubmitted by a failed Enter is marked `typed`.** A send, a
  run, or a type or paste with its submit, whose Enter failed again on its one
  retry, and an atomic send on zmx whose Enter failed, return `TIMEOUT` with the
  whole text still in the input line. The error now carries `typed: true`, as
  the other failures that leave text behind already did, so a caller reading
  it knows a second send would type the text again.

## [0.40.2]

### Fixed

- **A zmx write that fails part way says the text is partly there.** zmx takes
  a long text as several sends. One that failed after an earlier send landed
  returned the bare failure, usually `UNEXPECTED`, though part of the text was
  already in the input line and a second attempt would type it again. It is
  now a `TIMEOUT` marked `typed` that names how many bytes arrived, or keeps
  its own code where it has one.
- **tmux types the text's bytes as they are.** tmux's type wrote each newline
  as a carriage return, which an agent's input box reads as Enter, and from
  tmux 3.7 wrote an ESC or a DEL as the two characters `^[` or `^?`. The atomic
  submit did the same with control bytes since 0.40.1. Both now write the bytes
  given, as `send-keys -l` did and as the other backends do. Paste is
  unchanged.
- **meja on macOS takes a text larger than a pipe holds.** Type, paste and both
  sends on meja failed as `UNEXPECTED` ("resource temporarily unavailable")
  once the text filled the pipe it reaches meja through, since Go does not wait
  on a full pipe on macOS. The rest of the text is now written as meja reads.
- **A cancelled meja input no longer leaves meja waiting on its pipe.** A call
  cancelled before meja opened the pipe could leave meja's open waiting for a
  writer for good, holding a thread of its server.

## [0.40.1]

### Fixed

- **tmux's atomic submit keeps its text off the argv.** `send --atomic`, and
  `send_text` with `atomic`, ran tmux's `send-keys` with the text as an
  argument, where any local user reads it in the process list while the call
  runs, and a text past 128 KiB failed as `UNEXPECTED`. The text now reaches
  tmux on stdin, loaded into a buffer and pasted in the same invocation as the
  Enter, so the submit is still one unit.
- **zmx keeps injected text off the argv, and delivers a long text whole.**
  Type, paste and both sends on zmx ran `zmx send` with the text as an
  argument. The text now goes on its stdin. zmx's daemon dropped a send past
  about 4 KiB more often than not, with exit status 0, so a long text now goes
  as several sends in order. A text past the 256 KiB zmx queues at once is
  refused as `USAGE`, naming the limit, where zmx would drop it.
- **meja keeps injected text off the argv.** Type, paste and both sends on
  meja ran `send-keys -l` or `set-buffer` with the text as an argument. The
  text now reaches meja's `load-buffer` through a pipe made for the call. A
  text past the 8 MiB a meja paste buffer holds is `USAGE`, naming the limit.
- **Typing nothing on zmx is a presence check.** An empty type or paste ran an
  empty `zmx send`, which zmx refuses, and failed as `UNEXPECTED`.

## [0.40.0]

### Added

- **`SessionWarnings`** on the Go handle: the disclosures a session listing
  owes, as `PaneWarnings` is for a pane listing.
- **`session_status` with no target addresses the calling session.** Over MCP,
  as `status` does on the CLI, the session the server's own process runs in is
  addressed on that session's backend and server. `target` is now optional.

### Changed

- **A build with no version to read reports `0.0.0-dev`.** The placeholder
  named 0.14.1, a release long past that a floor check would take for a real
  version. It now names none and sits below every release.
- **The write lock's key is the path an address leads to.** An Olympus older
  than this release, running beside one this release or newer, takes a
  different lock for the same session, so the two do not serialize against
  each other.

### Fixed

- **A status can be cleared.** `status --set ""` and `session_status` with
  `"set": ""` clear the status. An empty value was read as no value at all,
  so each door read it as a read, and none could take a status back.
- **herdr's history cap is disclosed by what it cut.** A depth under 1,000
  lines that the screen took past the cap was cut without a word, and a cut
  that was disclosed named 1,000 lines of history where the answer held 1,000
  less the screen. The disclosure now follows what the backend reports it cut,
  with the depth the answer really holds.
- **Two spellings of one server take one write lock.** The lock was keyed on
  the address as written, so a tmux socket name and its path, a zmx daemon by
  its default directory and by that directory named, or a socket reached
  through a symlinked directory serialized against nothing. The key is now the
  path the address leads to.
- **`clients --tag` with no server running answers `[]`.** It answered
  `SESSION_NOT_FOUND`, where api §5 and the untagged listing answer the empty
  list. A running server with no client carrying the tag is still not found.
- **An attach ends when its terminal goes away, whatever the client does.**
  On SIGTERM or SIGHUP the attach handed the terminal back and sent its
  client SIGTERM alone, so a client that ignored it held the attach open. It
  is now killed after the same grace every other ending gives it.
- **A verified send into a shell is not confirmed by an old copy.** Text
  already on screen, from the last time the same command ran, confirmed a
  delivery that never landed. The screen is now counted before typing, and the
  text must show in more places than it did.
- **A shared herdr focus is disclosed on the session listing.** `ls` and
  `list_sessions` on a herdr below 0.9.0 carry the warning §0.8 lists for a
  `focused` flag that marks what every client shows. It was listed and never
  sent.
- **An ended attach leaves its caller's input alone.** Its reader stayed
  blocked on stdin after `Attach` returned and took the caller's next input.
  It now waits for input or for the client's end, and `Attach` returns only
  once it is done.
- **`olympus --json` with no verb answers an envelope.** It printed the help
  prose on stdout and exited 0. It is now a `USAGE` failure envelope, exit 2.
  Without `--json` the help is unchanged.
- **A herdr server Olympus started reports its own prefix.** `info` on such a
  server named the operator's prefix, while its session client reads the
  configuration Olympus wrote for it. It now names that configuration's, else
  herdr's default. A bare client keeps the operator's prefix, as before.
- **herdr's configuration home is found as herdr finds it.** An empty
  `XDG_CONFIG_HOME` or `HOME` was read as unset, where herdr reads it as a
  directory, so the ambient socket and the operator's prefix could name a
  different place from herdr's.
- **`run` refuses a command its wrapper cannot parse.** A trailing `;`, `&` or
  `|`, an unquoted `#` comment, or a quote left open ran nothing or hid the
  completion marker, and the run waited out its timeout as if the command were
  slow. They are now `USAGE` before anything is typed. Quoted, escaped or
  inside a word, the characters are accepted as before.
- **`agents` lists a pane a view shares once.** On tmux, while a view existed,
  an agent appeared twice, the second row under the view's name. The row is
  now the base session's.
- **A failed throwaway run keeps its cleanup failure.** A `run` without a
  target that failed and then could not kill its session returned the run's
  error alone at both doors, so the leaked session went unreported. The
  cleanup failure now rides beside the error: on stderr, and as a warning in
  the `--json` failure and the MCP result's structured content.

## [0.39.0]

### Changed

- **Breaking for the CLI: `start` and `new` take a command only after `--`.**
  A second word without it was executed as the session's process, so a
  mistyped flag value or a stray word started a program. It is now a usage
  error that shows where the command goes: `start <name> -- <command...>`.
  A caller that passed the command bare puts `--` before it. MCP's `start`
  and `new` take the command as a parameter and are unchanged.

## [0.38.3]

### Fixed

- **A second Ctrl-C ends a hung Olympus.** The signal handler stayed in place
  until the verb returned, so a cleanup that hung caught every later
  interrupt too. It is now unregistered at the first one, as `main`'s comment
  always said.
- **`server_env` keeps an empty value.** A key set to the empty string
  answered `"value": ""` at the CLI and no `value` at all over MCP, which
  reads as absent. MCP now answers as the CLI does.

## [0.38.2]

### Fixed

- **Each user has a lock directory of their own.** The lock directory is now
  `<temp>/olympus-locks-<uid>`. On a shared temp root a single name belonged to
  whichever user ran Olympus first, and every other user's Open failed on the
  ownership check, reads included. A lock directory that cannot be used now
  fails only the write that needs it.
- **A paste's text cannot close its own bracket.** `ESC[200~` and `ESC[201~`
  are taken out of a paste's text before a backend sees it. An end marker in
  the text closed the bracketed paste early, and a consumer honouring it ran
  every line after it.
- **Text typed on herdr stays off an argv.** Type and atomic submit on herdr
  go over the API socket, as Paste did, so the text is not in the process list
  and is not refused past 128 KiB. An unclassified herdr error names at most
  120 bytes of its invocation. zmx, meja and tmux's atomic submit still carry
  the text on an argv (`docs/known-issues.md`).
- **`info` finds a herdr workspace by id.** Two workspaces with one label
  paired one's session row with the other's panes. The panes' session id is
  matched first, and the name is the fallback.
- **A size a backend ignores is disclosed.** `start` and `new`, on the CLI and
  over MCP, carry the degraded-operation warning when a size was asked of
  zmx, meja or herdr, which cannot size a session at spawn.

## [0.38.1]

### Fixed

- **herdr's default socket directory must be this user's own.**
  `<temp>/olympus-herdr` is a fixed name in the shared temp root, and a
  directory another user made first, or a symlink in its place, was used as
  found. Its owner chose the configuration a server Olympus started read, whose
  `default_shell` ran in every pane, and could put a listener at the socket. It
  now gets the check the lock directories get: refused unless it is a real
  directory this user owns, and tightened to 0700. A socket the caller chose is
  left where it is.

## [0.38.0]

### Added

- **A captured agent row says when its input box is not shown.** `agents
  --last` marks `no_input_box` on a row whose agent draws an input box and
  whose screen showed none, such as Claude Code with its rewind list open,
  which herdr reads as idle. Never on a blocked row. It is read off the
  capture `--last` already makes, so it costs nothing more.

## [0.37.0]

### Added

- **`error.reason` says which of a code's causes a failure is.** Its one value
  so far, `no_input_box`, marks an `AGENT_BLOCKED` whose agent showed no input
  box (something open over it, or not drawn yet), typed or not. Without it, an
  `AGENT_BLOCKED` is an agent waiting on a person. The two were told apart
  only by the message, which is not part of the contract. The MCP door adds a
  `reason: no_input_box` line, and the Go door reads it with `ReasonOf`.

## [0.36.0]

### Changed

- **A send into an agent is pasted.** Claude Code takes one unbracketed read
  of more than 800 characters as a paste, and a terminal splits a long write
  into reads of about 1,024 bytes, so a typed line of 1,157 characters reached
  it as a paste followed by typing and it kept only the last 135 characters.
  A verified send into a pane holding a known agent now goes through paste,
  framed where the program asked for bracketed paste. Shells keep typing.
- **herdr frames a paste.** `paste` goes through the server's input request,
  which frames the text where the pane's program asked for bracketed paste and
  adds no Enter, instead of the raw write it shared with `type`.
- **zmx frames a paste.** zmx has no framing, so Olympus reads the pane's
  bracketed-paste mode off `zmx history --vt` and frames the text itself where
  it is set. A two-line paste into zsh on zmx now holds both lines until the
  Enter, as on tmux. A program that never asked still gets the raw text.
- **An agent's input box must hold the whole text.** A send used to count
  either end of the text in the box as its echo, so a box holding only the
  tail was confirmed and the Enter submitted the tail alone. Now the whole
  text must be there, or a new paste placeholder with none of the text beside
  it. A box that shows part of it fails the send with `TIMEOUT` marked
  `typed`, with no resend and no Enter.
- **A tall input box is scrolled to its start before it is called
  incomplete.** Claude Code caps its box at about half the pane and shows the
  rows at the cursor, so a text taller than the cap shows only its tail. Where
  the box shows the tail and not the head, the send presses `c-a` once, looks
  for the head, and presses `c-e` back.
- **`error.typed` is also set on a `TIMEOUT`** whose input box showed only
  part of the text. It was set only on `AGENT_BLOCKED` before.

## [0.35.0]

### Changed

- **A pane on the alternate screen is sent the text once.** A full-screen
  program can act on keys without showing them, so a verified send that never
  saw its text there used to type it a second time: a pager's `q` quit the
  pager, the resend typed `q` at the shell underneath, and the send reported
  success because that second `q` was seen. The flag is now read
  before typing, and where it is set a miss fails after one window with a
  `TIMEOUT` that says the text was not sent again. A backend that does not
  report the flag keeps the resend.
- **herdr reports the alternate screen where its server does.** A pane row
  carrying `alternate_screen` sets the capture metadata's flag, and a row
  without it reads as false, as before. Upstream herdr's rows do not carry it,
  so `tracks_alt_screen` stays false there, and a false capability no longer
  means the flag is never set.

## [0.34.3]

### Changed

- **Agent states are read with herdr's manifests from just after 0.9.3**
  (commit `07e3840b`, which restored the Codex title idle rule 0.9.3
  dropped). Codex reads a working turn whose interrupt hint is remapped or
  hidden, a failed reconnect as no longer working, and its mention popup and
  new trust dialog as waiting on a person. Kiro reads its approval prompts as
  waiting and its activity from its live controls and OSC progress. Grok
  reads activity with custom or disabled titles and while background
  commands run. Pi reads its newer working line. The two Codex rules Olympus
  carries (the trust dialog under the shell line, the hooks review dialog)
  are kept, and Kiro's spinner rule, which Olympus had rewritten for RE2,
  is gone upstream.
- CI's newest leg runs herdr 0.9.3.

## [0.34.2]

### Fixed

- **A herdr pane never gets a relative XDG home.** 0.34.1 fell back to
  `os.UserHomeDir` when `HOME` was empty, which on macOS and Linux reads
  nothing but `HOME`, so the pane kept the server's homes. A relative `HOME`
  was joined as it was, sending the relative path 0.34.1 exists to prevent.
  The caller's home is now `HOME` only when it is absolute, else the account's
  entry in the user database, else none, and the pane keeps the server's.
- **A tmux server that was just killed reads as no server.** `kill-server`
  returns before the server stops accepting, so the next call could connect to
  it while it exited and be told `server exited unexpectedly`. Create took that
  for a running server and skipped the pins on the fresh one it started, and a
  listing straight after a stop failed as `UNEXPECTED`. That message is now
  absence, like `no server running`, when it is the whole message. Create is
  the exception: a server that exits under its own `new-session` is still
  `UNEXPECTED`, not a session that was not found.

## [0.34.1]

### Fixed

- **A herdr pane gets the caller's XDG homes as paths, never as an empty
  value.** With `XDG_CONFIG_HOME` or `XDG_STATE_HOME` unset, 0.34.0 sent them
  empty. Claude Code and herdr read an empty home as a relative path, so they
  wrote their state into the pane's working directory, and a herdr command
  run there started a second herdr server in it. An unset, empty or relative
  home now travels as its XDG default under the caller's home directory.

## [0.34.0]

### Changed

- **Breaking for MCP clients: `version`, `list_kinds` and `self` no longer
  name a `backend`.** They resolve none, and the CLI never named one for them.
  `doctor` still does. A client that read `backend` off those three results
  reads nothing now.
- **`self`, `kinds` and `version` refuse the addressing options** (`--backend`,
  `--socket`, `--socket-path`, `--server`, `--zmx-dir`, `--no-lock`) as USAGE
  rather than ignoring them.
- **An Open that fails after resolving names its backend.** An addressing
  option the resolved backend cannot use is USAGE with `backend` set, at both
  doors, and `ResolvedBackendOf` reads it in Go.
- **api §2 says what an MCP result carries:** `backend`, `data` and
  `warnings`, with a failure reported by `isError`. It never carried `ok` or
  `error`, as the doc said it did.

### Added

- **`ReadExitStatus`** returns the exit-status reading with its capture's
  warnings, and both doors now disclose them, such as a history request clamped
  to herdr's depth.
- **MCP `session_status` takes `interval_ms`,** and `scroll_view`'s `lines`
  is optional with the same default as the CLI.
- **A docs test** parses every `olympus ...` command the docs print and holds
  the api §1 table to the command tree and the served tools.

### Fixed

- **Concurrent MCP calls no longer swap text between sessions.** tmux and meja
  named paste buffers per handle, and the MCP door builds a handle per call.
- **herdr panes keep the caller's own configuration and state directories**
  instead of Olympus's private ones. A duplicate workspace name is refused on
  rename, a vanished server is not-found rather than UNEXPECTED, a server that
  exits during startup fails at once with its stderr, a confirmed stop ends
  ownership, and a path-addressed attach refuses a server that stopped
  answering instead of letting the client boot a new one.
- **A run no longer reports certainty it lacks.** A meja Enter whose delivery
  is unknown is not retried, a failed listing polls pending with a reason, a
  row zmx marks gone polls died, a command ending in an unpaired backslash is
  USAGE instead of a false exit 0, leading blank output lines survive, and a
  small poll window does not settle for a truncated completion.
- **Input arrives as sent.** Punctuation-only text is verified as typed, an
  agent blocked only in its title refuses a send as the listing reports it,
  empty text on tmux is a presence check, and a trailing ";" is escaped in a
  working directory, window target, view name and server environment key.
- **Sessions are addressed and cleaned up correctly.** A stale `watch` pipe is
  taken over instead of blocking every later watch, zmx looks under
  `XDG_RUNTIME_DIR` and refuses a name with "/", a dotted tmux name is refused
  where tmux would rewrite it, meja's identity variables no longer leak into
  sessions, and a view name must carry the reserved prefix.
- **Lock directories must be ours.** The lock, attach-guard and herdr walk-lock
  directories refuse a symlink or another user's directory and are tightened
  to 0700.
- **The doors pass through what they are given.** `stop --force` wins over
  `--presses`, `attach --view` without `--bare` is refused, `--json=1` selects
  JSON, `status --timeout 0` is the default, an empty poll id is USAGE, a
  signalled attach client reports 128+n, and the human `poll` output says why
  it is pending.

## [0.33.2]

### Fixed

- **The doors agree, and options are decided once in the ergonomic layer.**
  `press_keys` refused "Enter" where `press` took it, so a key's case is now
  settled in `Session.Press`. `olympus mcp` silently ignored the addressing
  flags and now refuses them. The MCP doctor diagnosed the default server
  rather than the one its tools address, and doctor never applied a server name
  or the checks Open makes. `session_status` reported set-with-wait as
  UNEXPECTED, and a `--json` or `-q` after `--` switched Olympus's output mode.
- **A detached run polled on herdr through an id no longer reads as died while
  it runs.** A corpse request answers by whether the name existed rather than
  CONFLICT or UNSUPPORTED, a wait on a missing session fails at once, a
  one-sided size keeps the other side's default, a zero wait interval no longer
  spins, `agents --last` no longer reads a line off another pane's screen, one
  failed capture no longer blanks every row, a start directory that is not one
  is USAGE on every backend, and Attach no longer leaks a goroutine per call.
- **A named herdr server is booted as its session.** It was started with only
  its socket, and herdr then read and wrote the default session's saved layout,
  overwriting the operator's own. A client that exited mid-walk had cleanup run
  while the walk was still steering the server; the engine now cancels the
  settle step and waits for it. An attach control whose opening bytes a read
  cut in two is held rather than written into the session, a watched mark that
  arrived with the timeout is not reported missing, a failed observe client
  ends a follow with its error, and a quoted "#" in a prefix is the key.
- **tmux sessions and windows are addressed exactly.** A session with a dot in
  its name can be probed and killed, window names and status targets no longer
  match by prefix, and a colon in a created name no longer leaks a half-built
  session. A trailing ";" or "\;" in any argument is escaped unconditionally.
  A connect failure other than "nothing listening" is an unreachable backend,
  screen metadata comes from the pane the capture reads, a second follow of one
  pane is a conflict, and a view resolves to its base after the base is
  renamed.
- **meja pastes stay in their own session.** Each paste uses a buffer of its
  own, framed as a bracketed paste and deleted when the paste fails. Killing a
  missing meja session is success as on tmux and zmx, and a meja that cannot be
  run is no longer read as one.
- **The live tests run every package under a HOME of their own,** and the
  alt-screen case waits until the program has switched. The binary is
  unchanged by both.

### Changed

- **Human capabilities output names every capability,** the README lists exit
  code 8, the agents help names letta, `view ls` says its output is not stable,
  and `self --json` says why a session's name could not be read. A checkout
  build reports the version the toolchain derives from git.

## [0.33.1]

### Fixed

- **The live tests run under a HOME of their own.** A pane's login shell read
  the operator's profile, which put another herdr on PATH ahead of the one
  under test, so `self` and a session's own status failed on a developer's
  machine against herdr 0.8.2. The binary is unchanged. Behavior spec §2.9.

## [0.33.0]

### Fixed

- **A bare client walked on herdr 0.9.1 lands where it was sent.** herdr
  0.9.1's client counts a workspace step from its own last snapshot, and one
  that had not caught up stayed where it was while painting a title, which the
  walk took as the step read. What was typed after a `go` then went into the
  workspace the client never left. A step is now read only once the server's
  focus is on the next workspace, and is pressed again where it is not.
  Behavior spec §8.10.

### Changed

- **Agent detection follows herdr 0.9.1.** The vendored manifests are herdr
  v0.9.1's. Claude Code's `✳` activity spinner reads as working, a Bash
  approval with the cursor on its first option reads as blocked, Pi's working
  border and Cline's launcher and idle states are read, and Letta Code
  (`letta`, `letta-code`) is an agent with a manifest of its own. Behavior
  spec §3.7.

## [0.32.0]

### Fixed

- **A box drawn wrong is redrawn before a send is refused.** Claude Code once
  drew its input line over its box's bottom rule, so the box read as absent
  and every send to it was refused as `AGENT_BLOCKED` until something made it
  draw again. Before refusing, Olympus now asks a herdr server that advertises
  `pane_redraw` (the fork's `0.9.0+agm.4`) to have the pane redraw, and reads
  the screen again for up to a second. A rewind list, a picker or a prompt
  that the redraw shows is still refused. Behavior spec §7.5.

## [0.31.0]

### Fixed

- **A long send into Claude Code or Codex is delivered once.** Claude Code
  draws a paste of about 3,000 characters as `[Pasted text #N]`, and Codex
  one of 2,000 as `[Pasted Content N chars]`. No echo matched either: the send
  timed out and its resend left the paste twice. A placeholder that was not
  there before typing is now the echo, once its count holds across two
  captures, and on Codex only one naming the text's length. Behavior spec
  §7.6.
- **A send into an agent with something open over its input is refused.** A
  send into Claude Code showing its rewind list or its model picker was
  reported delivered, matched against the list, and its Enter would have
  answered that. An agent that draws an input box and shows none (something
  open over it, or not drawn yet) is now refused with `AGENT_BLOCKED`, typing
  nothing, and a box that goes while the echo is polled for stops the send as
  `AGENT_BLOCKED` marked `typed`. Behavior spec §7.5, §7.6.

## [0.30.0]

### Fixed

- **Two Codex dialogs read as blocked.** Codex's directory trust dialog was
  missed when the shell line that started Codex was still in the region read,
  and its "Hooks need review" dialog was not recognised at all, so a send
  typed into it and moved its choice. Both are `blocked` now, and a send into
  either is refused with `AGENT_BLOCKED`. Behavior spec §3.7.

### Changed

- **Codex's rules are herdr's published 2026.09.14.1.** Its working line is
  read above the current prompt, and a queued follow-up no longer hides it.

## [0.29.0]

### Added

- **`error.typed` on `AGENT_BLOCKED`.** A verified send stopped because the
  agent started waiting on a person after the text was typed now says so:
  `"typed": true` in the envelope's error, a `typed: true` line in an MCP
  tool error, and `TypedOf` in Go. A caller that sends again once the prompt
  closes can tell that the first copy may still be in the input box. Behavior
  spec §7.5, api §2.

## [0.28.0]

### Changed

- **A send into an agent waiting on a person is refused.** Before this, a
  verified send into a Claude Code pane showing a permission prompt or a
  question typed into that prompt, and when the text was already on screen
  the Enter answered it: measured, it approved a Bash command and chose a
  question's first option. `send` and `send --atomic` now read the target
  first and fail with `AGENT_BLOCKED`, exit 8, typing nothing; a verified
  send also stops without a terminator if the prompt opens while its echo is
  polled for. A caller that answered prompts with `send` answers them with
  `press`. Go: `ErrBlocked`. Behavior spec §7.5.
- **A send into an agent's input box looks for the echo in that box.** Where
  the agent's manifest names the box it draws, the text already in its
  transcript no longer counts as the echo of a send. Shells, REPLs and other
  agents keep the whole-screen match. Behavior spec §7.6.

### Added

- **`AGENT_BLOCKED`**, exit 8, in the error vocabulary. Behavior spec §12.

## [0.27.0]

### Added

- **An attach focuses a pane without zooming it.** The in-band control
  `\x1b]olympus;focus;<pane>\x07` puts a bare herdr client on the pane's
  tab with that pane focused and the tab not zoomed, as a click on the pane
  leaves it, where a go onto a pane zooms it. It needs a herdr server that
  advertises `client_view_pane` (the fork's `0.9.0+agm.3`), and moves no
  other client and not the server's focus. A focus the attach cannot honour
  is dropped and said on stderr; a target that is not a pane ends the attach
  as `USAGE`. Go: `Attachment.Focus`. Behavior spec §8.3, §8.10.

## [0.26.0]

### Added

- **`clients` lists the clients on a server and what each shows.** One row
  per client: `id`, `tag`, and the `session_id`, `window_id` and `pane_id` it
  is on (on herdr a workspace, a tab and that tab's focused pane), with
  `zoomed` and `view_applied` where the server reports them and omitted where
  it does not. It answers which workspace, tab and pane a person's client
  shows now, including a pane they focused with the client's own keys.
  `--tag <tag>` narrows it to one client, and no client carrying the tag is
  `SESSION_NOT_FOUND`. Only a herdr server that advertises
  `client_view_focus` can say; every other backend and server is
  `UNSUPPORTED`. The MCP tool is `list_clients` (`tag`), the Go method
  `Olympus.Clients` with `WithClientTag`. API §1, §5; behavior spec §13.5.
- **`attach --bare --client-tag <tag>` launches the client with the caller's
  tag.** On a herdr server that advertises `client_view_focus`, a bare client
  was always launched with a tag Olympus drew, which an interactive attach
  has no way to report back; now a caller can name it and find it with
  `clients --tag`. The tag is 1 to 128 bytes with no control characters.
  It is refused as `USAGE` without `--bare`, on any other backend, and on a
  herdr server without `client_view_focus`, rather than dropped. Go:
  `BareClientTag`. API §1; behavior spec §8.10, §13.5, §17.1.

## [0.25.0]

### Added

- **`press` spells shift and alt with an arrow, and alt with a symbol.**
  `s-up`, `s-down`, `s-left`, `s-right`, `m-up`, `m-down`, `m-left`,
  `m-right`, and `m-<symbol>` for any digit or punctuation mark with alt held,
  spelled as the character itself (`m-0`, `m-/`, `m-;`, `m-\`), on every
  backend. Each is measured arriving as its bytes with `cat -v` wherever
  control keys are delivered. tmux takes the `;` of `M-;` as a command
  separator even inside a key name, so that one is sent as `M-\;`.
  Behavior spec §4.9, §4.10.

### Fixed

- **An attach client starts at its size.** The PTY was sized just after the
  client started, so a client that reads its size as it starts could see 0x0;
  herdr's exits on that with "terminal reported a zero-sized grid", which
  under load ended about one attach in 120 as it opened. The size is now set
  as the PTY is made. Behavior spec §8.3.
- **What is typed after a bare herdr client goes onto a pane lands in that
  pane far more often.** On a server that advertises `client_view_focus`, the
  pane was zoomed after the client's view moved, and the wait for the zoom's
  repaint was met by a frame the view change painted late; herdr then dropped
  the input the client addressed to the pane it still had focused (3 of 20
  goes onto a pane in another tab under load). The zoom now runs before the
  view moves, and before the client is spawned for an attach, so the state
  the client is sent already has the pane focused; a zoom that leaves the
  focus where it was is no longer waited for. The frame end that confirms a
  view change can still be a late frame, since herdr reports no sign a client
  has applied what it was sent (3 of 60 under the same load, none of 60
  without). Behavior spec §8.10, §8.11.
- **What is typed after a bare herdr client goes onto a pane lands in that
  pane on a server that reports when a client has applied its view.** Where
  the server advertises `client_view_ack` and the client acknowledges the
  snapshots it applies, a settle or go runs the zoom steps and then asks the
  server to answer once the client has applied its view:
  `client.view.focus` with `wait: true` for a move, `client.view.wait`
  otherwise, a go onto another pane of the tab the client shows included.
  The client the answer carries must show the target (workspace, tab, and
  for a pane that pane focused, zoomed as the zoom step left it). A client
  that has not applied it within five seconds fails the go as `TIMEOUT`
  rather than having input forwarded. herdr's own `timeout` refusal is now
  classified as `TIMEOUT`. Under load, sixteen goes in a row between split
  panes dropped a marker in 3 of 30 runs by the frame and in none of 30 by
  the acknowledgement. A server without the capability keeps the frame
  confirmation. Behavior spec §8.10, §8.11.

## [0.24.1]

### Fixed

- **Two bare herdr clients on one server each land where a go sends them.**
  With two clients attached, herdr paints the foreground client the title of
  the server's focus and skips a title it has already sent, so a walk press
  that landed painted nothing, was made again, and every later go landed one
  workspace off. On a herdr server whose `ping` advertises
  `client_view_focus`, a bare client is now launched with `--workspace` and a
  `--client-tag` of its own, placed and moved with the socket's
  `client.view.focus`, and probed through `client.list`: no key is pressed, no
  title is waited for, no walk lock is taken, and the server's focus is not
  steered. What is typed after a go is forwarded once the client has painted
  its new view. The capability is asked, never inferred from the version; a
  server without it is walked exactly as before and never handed the new
  flags. Behavior spec §8.10, §8.11, §17.1.

## [0.24.0]

### Added

- **`press` spells the keys a phone key bar sends.** `delete`, `s-tab`,
  `c-up`, `c-down`, `c-left`, `c-right`, `m-enter`, and `m-<letter>` for any
  letter with alt held, on every backend. Each is measured arriving as its
  bytes with `cat -v` wherever control keys are delivered. meja needed its own
  spelling for two of them: it types tmux's `DC` and `BTab` as letters and
  drops the shift from `S-Tab`, so forward delete is `Delete` there and back-tab
  is written as its bytes through `send-keys -l`. Behavior spec §4.9, §4.10.

## [0.23.2]

### Fixed

- **A walk onto a workspace nobody named lands.** Each press waited for the
  window title to carry the workspace's label, but herdr names an unnamed
  workspace's list row from its process's directory and its title from the
  directory its terminal last reported, and the two differ. The client
  landed, the label never came, the press was made again and walked it off,
  and the attach ended with "its workspace key went unread" (measured with a
  Claude Code pane: three of three failed, four of four land now). Any window
  title confirms a press. Behavior spec §8.10.

## [0.23.1]

### Fixed

- **A verified send of a long text lands once.** An input box narrower than
  the text scrolls to the cursor, which is the end, so the text's first 24
  characters were above the box while its last were on screen. The check
  looked for the head alone, read that as a dropped delivery, and resent: the
  text doubled in the input line and was never submitted (measured with a
  1,500-character prompt into a 52-column pane). The needle is taken from both
  ends now, and either one seen counts. A paste the client collapses to a
  short slice still shows neither end. Behavior spec §7.1.

## [0.23.0]

### Added

- **`kinds` says how an agent resumes.** Each row may carry `resume`, the
  arguments that open the agent's own list of past conversations (`claude
  --resume`, `codex resume`, `cursor --resume`, `droid --resume`), omitted
  where Olympus does not know the way. A consumer starting an agent kept a
  table of four; the vocabulary is Olympus's, so the fact lives with it. API
  reference "Agent kind row".

## [0.22.0]

### Added

- **A bare herdr client can be moved.** The in-band `go` control on a
  piped attach (`\x1b]olympus;go;<target>\x07`, beside the resize control)
  walks the live client from the workspace it is on to another target on
  its server with its own keys, in the stream's own order — bytes before it
  land before the move, bytes after wait — and the probe follows, so the
  attach ends with the target the client is ON. A consumer keeps one client
  per server and switches workspaces without a spawn. Nothing is forwarded
  before the client has settled on its first target; every control in a
  read is taken, and one cut by a read is held for its end. Behavior spec
  §8.3, §8.10, §17.1.
- **Every walk press is confirmed by the client.** The client paints its
  window title as it lands on a workspace, so each press waits for that
  title and is made once more when it does not come; then the switch's
  frame is waited out before any typed byte goes on. Under load one press
  in three went unread with a fixed beat, and a marker typed between the
  title and the end of the frame never echoed (measured 2026-09-13; eight
  of eight land with both). The controls are read on a terminal stdin as
  well as a pipe, since a consumer's bridge drives the attach under a PTY
  of its own. Behavior spec §8.3, §8.10.

## [0.21.2]

### Fixed

- **Two bare clients attached a beat apart both land where they were sent.**
  The walk counted its steps from the server's focus when it RAN, but the
  client came up on the focus when it CONNECTED, and the walk of another
  bare client in between moved the focus (measured 2026-09-13: the second
  client spawned on `w14`, the first's walk moved the focus to `wY`, and the
  second walked `wY → wZ` from `w14` and landed on `wY`). The focus and the
  steps are read when the attach is built now, and the bare attaches onto
  one server are built one at a time under a lock per server, held to a
  beat after the last key of the walk, or to the cleanup of a client that
  ended before it walked. Behavior spec §8.10.

## [0.21.1]

### Fixed

- **The bare walk waits long enough for the client to read its keys.** 0.21.0
  walked a beat (100ms) after the client asked for the kitty keyboard
  protocol; idle that was enough, but under load — the app opening a set of
  tabs, several clients attaching to one server at once — the client was not
  yet reading keys, and the walk was lost, leaving a client on the wrong
  workspace (the two-clients e2e failed 6 of 6 at 250ms, passed 6 of 6 at
  400ms; measured 2026-09-13). The beat is 400ms now. A client that goes
  quiet before then still settles on quiet, so this only lengthens the walk
  of a client on a workspace that never goes quiet, which still beats the
  two-second cap it waited before. Behavior spec §8.10.

## [0.21.0]

### Fixed

- **A bare attach on herdr walks the client as soon as it reads keys.** The
  engine waited for the client to go quiet for a quarter of a second after
  its first byte, and a client on a workspace whose pane never stops
  painting (an agent streaming) never does, so every such attach waited out
  the two-second cap before the walk (measured: 2.1s to the walked frame).
  herdr's client asks the terminal for the kitty keyboard protocol as it
  comes up and reads a key a beat later, so the backend names that push as
  the attachment's `SettleAfter` and the engine walks the client 100ms
  after seeing it (measured: 0.2s to the walked frame). Quiet and the cap
  remain the way for a client that names no mark. Behavior spec §8.10.
- **`backend.Attachment` gains `SettleAfter`**: a sequence in the client's
  output after which the engine runs `Settle` a beat later. Only herdr sets
  it.

### Changed

- **A bare herdr client answers to the operator's prefix and splits.** The
  stripped configuration parked the prefix on F19 and unbound every pane
  key, on the reading that a bare pane holds nothing to split; the
  operator split one from herdr's own client and asked why the bare one
  could not. The prefix is now the one the operator's configuration names
  (§13.3), the pane keys behind it (split, close pane, zoom, resize, focus
  between panes) keep herdr's own bindings, and `pane_borders = true`
  draws a divider between split panes and nothing around a lone one. What
  leaves the workspace or changes what the session holds (tabs, workspaces,
  worktrees, the sidebar, the picker) stays unbound. Behavior spec §8.9.

## [0.20.0]

### Fixed

- **A bare attach on herdr 0.9.0 no longer moves every other client.** From
  0.9.0 a herdr client that has moved between workspaces on its own keeps
  its own view, but a `workspace focus` on the server still moves every
  client; the steering an `attach --bare` performed on the server before
  spawning the client moved the tabs already open onto the new one's
  workspace (measured with two clients and a marker typed into each). A
  bare client is now walked onto its workspace with the client's own keys
  once it is up: the bare configuration binds F17 and F18 to the previous
  and next workspace, and the attach presses them, the shorter way round.
  The listing's `focused` flag was dropped in 0.19.0 on the reading that
  each client kept its own view; that reading came off window titles,
  which repaint for the focused client alone, and the flag stays dropped
  for the reason that is true: the server's focus says where the next
  client comes up, not what the walked ones show. Below 0.9.0, and for
  `--client` without `--bare` (the operator's configuration, whose keys
  this cannot count on), the server is steered as before. Behavior spec
  §8.10.
- **`backend.Attachment` gains `Settle`**: a step the engine runs once the
  client is up, with the client's own input, ending the attach with its
  error if it fails. Only herdr sets it.

## [0.19.1]

### Fixed

- **A finished agent on herdr reads as `idle` rather than `unknown`.** herdr
  spells an idle agent two ways: `done` for one nobody has looked at since it
  stopped, `idle` for one somebody has (`pane_agent_status`, since herdr
  0.4.5). Only the second was in the vocabulary, so every agent that had just
  ended a turn was reported as `unknown` — the state a caller reads as "no
  evidence" for the one thing it most wants to know is over. Both are `idle`
  now. Whether a person has looked is a fact about the OPERATOR rather than
  about the agent, and only a backend that draws the panes can know it, so it
  stays out of a vocabulary four backends share; a caller that wants it wants a
  field of its own. Recorded in behavior §3.7 and api §6.

## [0.19.0]

### Fixed

- **Stopping a workspace that has a worktree beside it now stops it.** herdr
  refuses a plain `workspace close` on a workspace with linked worktree
  workspaces and names the `--group` flag that closes the group, offering no
  close that takes the parent alone. That refusal reached the caller as an
  unexpected error and the session stayed up: a stop that did not stop. `stop`
  and `kill` now ask for the narrow close first and widen only on the refusal,
  which is the same on every herdr that has the flag, so no version is read.
  The other workspaces in the group are sessions of their own, so this ends
  more than the target names — recorded in behavior §3.6, the one place a verb
  reaches past its own target.

### Changed

- **A session listing off herdr 0.9.0 or newer no longer carries `focused`.**
  Below 0.9.0 every session client on a server shows the server's focused
  workspace, which is what makes the flag worth reporting to a consumer
  steering clients. From 0.9.0 each client keeps whatever it was last steered
  onto, so the server's focus says where the NEXT client will land rather than
  what the running ones display — a different question from the one the flag is
  read for. Measured with two clients on one server: on 0.8.2 focusing a third
  workspace moved both, on 0.9.0 it moved the foreground client alone. The flag
  is now set on no row there rather than on one that would answer wrongly, and
  a listing carrying it nowhere means the backend cannot say. Steering itself
  is unchanged and still decides what a client coming up will show, so
  `Capabilities.Focus` stays true.

## [0.18.0]

### Added

- **A server can be told to come up.** Creation was the only thing that
  started one, so a machine that had just rebooted had no way to say "come
  up" — and that is the moment it matters most, because a backend that
  RESTORES what it was running does that when its server boots. herdr does:
  its named session comes back with the panes it was running. The only way to
  reach that restore was to create a session nobody asked for. `servers start
  [name]`, `start_server` and `StartServer` say come up and say only that: no
  session, no window, no pane. With no name it is the backend's default
  server, which is the one a caller after a reboot means. A server already
  answering is reported `running` and left entirely alone; one that comes up
  is `started`. Starting is not owning: the server runs on the operator's own
  configuration and Stop still refuses it. tmux and zmx answer unsupported —
  theirs come up with their first session. (`terminal-behavior.md` §13.4.)

## [0.17.0]

### Added

- **An agent row can carry the line the agent said.** `status` says somebody
  is needed; it never said what for, so a caller acting on a blocked row had
  to capture the pane itself and cut the question out of it — which one did,
  re-porting herdr's region rules into another language to do it. `agents
  --last`, `Agents(ctx, WithLast())` and `list_agents {"last": true}` now
  answer with `last`: the agent's last line, or the question a blocked row is
  waiting on, read with the manifests' own regions. Opt-in, because it costs
  one capture per row and a row whose status the backend reported was never
  captured otherwise. (behavior §3.7, api §5.)

## [0.16.0]

### Changed

- **A create starts a herdr server selected by name, and starting it is not
  owning it.** A server chosen with `--server` was never started: its socket
  lives in the operator's configuration tree, where the state-home derivation
  would put Olympus's own directories, so a server that was not answering was
  reported unavailable. The hazard was the writing, not the boot — and the
  refusal made the one server a caller cannot start the very one they named,
  which after a reboot is every session on a box whose herdr comes up with its
  operator. Such a server is now started on the operator's own configuration,
  with no pins written under their tree and no ownership recorded, so the
  ownership-scoped `Stop` still refuses it and `stop_server` by name remains
  the way to take it down. Spec §13.2 and §2.9.1 amended with the code.

## [0.15.0]

### Added

- **An agent row carries the agent's own conversation.** `agent_session` on
  `agents` is the reference the backend holds to the agent's conversation —
  what the agent itself takes to resume it — copied exactly as the backend
  spells it (`source`, `agent`, `kind` of `id` or `path`, `value`). herdr
  stores one when the agent's integration hook reports it; every other
  backend, and a pane whose agent never reported, leaves the field off.
  Olympus neither stores nor infers a conversation.

## [0.14.1]

### Fixed

- **A tmux viewer no longer stops `send`.** A viewer attach asked tmux for a
  read-only client. tmux 3.7 picks that client as the session's target client
  when it is the only one attached, and then refuses every `send-keys` to the
  session with "client is read-only" — so one passive watcher stopped every
  `send`, and the text sat in the input line unsubmitted. The engine already
  drops a viewer's input and resize itself, so tmux is now asked only to ignore
  the client's size (`-f ignore-size`), which is the half that protects other
  clients.

## [0.14.0]

### Added

- **`kinds`**: the agent vocabulary as a verb — which agents Olympus knows,
  and by what executables (`olympus kinds`, `list_kinds`, `Kinds`). One row
  per canonical name, ordered by name, carrying every argv0 token that names
  it (`executables`, canonical spelling first) and the package directories
  that identify it (`packages`, omitted where there are none). Both lists are
  derived from the detection tables themselves, so the verb cannot disagree
  with what `agents` matches on, and it resolves no backend: it answers with
  no multiplexer installed at all.

## [0.13.0]

### Added

- **`pid` on an agent row**: the agent's own process, where one is known —
  the process that named it on a `command` row, the pane's foreground
  process group leader on a herdr row (one `pane process-info` per agent
  row), omitted where none is (§3.7). A consumer that wants to know how an
  agent was started reads that process itself; the row claims nothing.

## [0.12.0]

### Added

- **`blocked` is an agent status**: the agent waiting on a person — a
  permission prompt, a question, a trust dialog — reported wherever it is
  known and never folded into `unknown` or `idle` (§3.7). It is the state a
  caller most needs to act on.
- **Screen-derived status on tmux, zmx and meja**: a command-detected agent
  row now carries `working`, `idle` or `blocked`, read off a capture of the
  pane by the agent's own detection manifest — herdr's manifests, vendored
  under `internal/agentstate/manifests/` (Apache 2.0, © herdr authors; see
  NOTICE) and evaluated by a port of herdr's engine. One capture of the
  visible screen per row per call, for the 21 agents that have a manifest;
  what no rule recognises stays `unknown`, never a guess. The `agent_status`
  capability is true on every backend.
- **`status_source` on agent rows**: `native` where the backend reported the
  status itself (herdr), `screen` where it was read off a capture; omitted
  when the status is `unknown`.

### Changed

- **herdr's `blocked` is no longer folded into `unknown`**: `herdr agent
  list` has reported it all along, and Olympus mapped it to `unknown` because
  the vocabulary had no word for it.

## [0.11.0]

### Added

- **Pane rows carry `pid`**: the pane's own process id where the backend
  reports one — tmux's `#{pane_pid}`, the `pid=` field of zmx's listing —
  and omitted where it does not (meja, herdr; §3.4). It is the root `agents`
  walks.

### Changed

- **`agents` walks the pane's process tree** instead of matching the
  foreground command's name (§3.7). The foreground command is the pane's
  process-group leader by its executable, so an agent started from an
  interactive shell read as the shell (or as `node` for a script), and a zmx
  session spawned onto a shell read as that shell forever — measured with
  three real agents in three panes and none of them listed. Where the pane
  has a `pid`, the pane's own process is asked first, then the shell's
  direct children, then the best-scoring process below; a runtime or shell
  (`node`, `bun`, `python`, `sh`…) is named by the script it runs rather
  than by itself, so `node …/bin/codex` is codex, and an agent installed
  through npm is recognised from its package directory (`claude-code`,
  `@openai/codex`, `@google/gemini-cli`). A pane with no `pid` still falls
  back to the foreground command, and so does the whole listing if `ps`
  cannot be run.
- **The agent vocabulary is herdr's alias table, reported under canonical
  names.** `pi`, `omp`, `copilot`, `devin`, `agy`, `cline`, `droid`, `kimi`,
  `kiro`, `kilo`, `hermes`, `qodercli`, `qwen`, `mastracode`, `maki`, `muse`
  and `grok` join the names already known, every alias herdr recognises
  (`claude-code`, `devin-cli`, `github-copilot`, `muse-bin-<version>`, …)
  maps to its canonical name, and names are matched lowercased. One
  shipped value moves with it: a pane running `cursor-agent` now reports
  `agent: "cursor"`, as herdr's own rows do, rather than `cursor-agent`.

## [0.10.0]

### Added

- **`agents` lists the coding agents running in panes** — `olympus agents`,
  the `list_agents` MCP tool, `Olympus.Agents` in Go — on every backend
  (§3.7). Each row names its pane and session, the agent (`claude`, `codex`,
  `gemini`, `aider`, `opencode`, `goose`, `amp`, `cursor-agent`), its `cwd`,
  and how it was found: `detected_by: "herdr"` rows come from herdr's own
  detection and carry `status` (`working`, `idle`), `title` and the agent's
  `usage` bars; `detected_by: "command"` rows, on tmux, zmx and meja, are
  panes whose foreground command is a known agent, and their status is
  `unknown` rather than guessed. The listing is never unsupported and never
  null.
- **`agent_status` capability**: whether agent rows can carry a status and a
  title. True on herdr, false elsewhere. Reported by `capabilities`, `doctor`
  and `info` alongside the others.

## [0.9.3]

### Added

- **Session rows on herdr carry `focused`**: true on the one workspace the
  server is showing, which is what every session client on that server
  displays (§8.10). A consumer that steers clients onto targets can now tell
  a client whose target is not what it is showing, and say so, instead of
  letting the label claim one workspace over another's screen. Absent on
  the other backends, whose clients each show their own session (§3.4).

## [0.9.2]

### Fixed

- **`--server <name>` on tmux is not-found for a name with no socket behind
  it**, as §13.2 always said and every other backend did. It used to pass
  straight through to `-L`, so every verb on an unknown name behaved as if
  the server were merely stopped: `stop` on a server that never existed
  reported `gone`, a success. Creating a server by name is `--socket`, which
  takes any name; `--server` only selects.

## [0.9.1]

### Fixed

- **A workspace or tab attach on herdr zooms out of the zoom a pane attach
  left.** Steering onto a pane zooms it within its tab (§8.10), and that zoom
  is server state that outlived the attach; steering onto the workspace or
  the tab then showed that one pane still, and nothing a caller could target
  brought the split back. The workspace and tab steps now end with
  `pane zoom --off` on the tab's focused pane when its layout is zoomed. A
  tab that is not zoomed gets no extra request; a pane attach is unchanged.

## [0.9.0]

### Added

- **`info` carries `prefix`, and meja reports its fixed `C-b`.** A caller
  holding a target learns the server's prefix from the session's own detail
  rather than a server listing — which meja cannot give, since nothing
  enumerates its profiles. meja's prefix is fixed by the program and
  documented as such, so it is reported as the constant it is; zmx still
  reports none. Behavior spec §13.3.

## [0.8.0]

### Added

- **Server rows carry `prefix`.** `olympus servers` reports each server's
  prefix key in tmux's spelling (`C-b`, `C-Space`, `M-a`, `F19`): tmux's
  global option for a running server, herdr's `[keys] prefix` from the
  config.toml the server resolves under, with the default where none is set.
  Read, never written — a caller offering a prefix key on a soft keyboard
  needs to know it; changing it stays in the multiplexer's configuration.
  Behavior spec §13.3.

## [0.7.0]

### Added

- **`rename <target> <name>`, `rename_session`, `Olympus.Rename`.** Give a
  session, window, tab or pane a new name in place. On herdr the level the
  target names is renamed (workspace, tab or pane), with a label spelled like
  an id refused as it is at creation; on tmux a session, a
  `<session>:<window>`, or a pane's title, with a colon in a session name
  refused rather than rewritten. `UNSUPPORTED` on zmx and meja, whose names
  are fixed at creation; the new capability `rename` says which. Behavior spec
  §2.11, §13.

## [0.6.0]

### Added

- **`focus <target>`, `focus_session`, `Olympus.Focus`.** Steer a server's
  focus onto a target without attaching. On herdr that is a workspace, tab or
  pane, the same steering a session-client attach performs first; on tmux a
  `<session>:<window>` or a pane id, since clients attached to one plain
  session share its current window and pane. Every client on a server shows
  the server's one focus, so a caller holding two clients onto two targets
  saw both render the target attached last; it now re-steers when it brings
  one to the front. `UNSUPPORTED` on zmx and meja, whose sessions are one
  pane; the new capability `focus` says which. Behavior spec §8.10, §13.

## [0.5.0]

### Added

- **A bare attach on tmux can be named and made mouse-less.** `olympus attach
  <session>[:<window>] --bare --view <name> --no-mouse`, and `BareViewName` /
  `BareWithoutMouse` in Go. An attach is interactive and has no channel to
  report a generated view name back, yet a consumer that scrolls the view
  (`view scroll`) or focuses a pane in it (`view focus`) while the attach runs
  has to address it; the name must begin with `olympus-view-` (§17.1) or it is
  `USAGE` before a view exists. `--no-mouse` is for a client that keeps its
  own text selection. Either flag on a backend whose bare attach makes no view
  is `USAGE`, not ignored. Behavior spec §8.9.
- **A tmux capture may name a window.** `screen <session>:<window>` reads that
  window's active pane, by index or by name, so the reader of a view pinned to
  a window has the same window's history. Every other verb stays
  session-scoped; `stop <session>:<window>` is not a way to close a window.
  Behavior spec §5.1.
- **Two capabilities: `session_client` and `bare`.** Whether a backend has a
  session client distinct from its raw per-pane stream (herdr) and whether an
  attach can be bare (herdr, tmux), so a consumer offering a "clean" or
  "mirror" attach branches on the capability rather than on the backend's
  name. Reported by `capabilities`, `doctor` and `info`. Behavior spec §13.

### Fixed

- **herdr's `servers` capability was reported false.** `olympus servers` has
  listed herdr's named sessions since 0.3.0, but `capabilities` said the
  backend could not enumerate them. It now says `true`.
- **`HERDR_ENV` is stripped from a herdr attach client.** herdr's session
  client refuses to start with the nesting marker set ("nested herdr is
  disabled"), so an Olympus driven from inside a herdr pane could never open
  one with `--client` or `--bare`. The marker decides nothing about which
  server is attached. Behavior spec §1.3.

## [0.4.4]

### Added

- **Focus a view's pane by cell.** `olympus view focus <view> --col N --row M`,
  the `focus_view` tool and `olympus.FocusView` select the pane of the view's
  current window that contains a 0-based cell of the client area, and report
  its id. For a view attached with mouse reporting off — a browser keeping its
  native text selection — where a click never reaches tmux and the §9.3 binding
  cannot fire. A border cell or one outside every pane selects nothing and
  reports an empty `pane`, a result rather than an error; the base follows,
  since the active pane is the shared window's. zmx, meja and herdr answer
  `UNSUPPORTED`. Behavior spec §9.6.

## [0.4.3]

### Fixed

- **A click in a view selects the pane.** The pass-through key table bound
  only the wheel, so a bare attach on tmux (`--bare`, a view) could not move
  between panes by mouse or touch. It now binds `MouseDown1Pane` to select the
  pane and forward the click, as tmux's root table does; the base follows,
  since the active pane is the shared window's. No drag binding. Behavior spec
  §9.3.

## [0.4.2]

### Fixed

- **`ls` no longer lists views.** A view (`olympus-view-<base>-<nonce>`, §17.1)
  is a tmux session to tmux, so the listing offered it as one, and a caller
  attaching what `ls` returned could open a view onto a view. The ergonomic
  layer's `Sessions` — `ls` and `list_sessions` — now leaves the reserved shape
  out; `view ls` is where views are enumerated. Behavior spec §9.5.

## [0.4.1]

### Fixed

- **A herdr session-client attach now ends with its target.** `olympus attach
  <target> --client` or `--bare` on herdr attaches herdr's own client to the
  whole session, so when the workspace, tab or pane it was steered onto closed
  — `exit` in the workspace's only pane — herdr moved the client to whatever it
  focused next and the attach never returned, leaving a caller that closes on
  exit showing a workspace it never asked for. Olympus now polls the target's
  presence while the client runs; when it is gone the attach prints `detached:
  the target is gone`, terminates the client (SIGTERM, then SIGKILL after a
  short grace) and exits `0`. The raw pane attach and the tmux bare attach
  already ended with their target and are unchanged. Behavior spec §8.10.
- **Go:** `backend.Attachment` gains `Probe`, the presence question the attach
  engine polls for exactly this; a backend whose client already ends with its
  target leaves it nil.

## [0.4.0]

### Changed — BREAKING on the herdr backend

herdr's hierarchy now maps onto Olympus's the way tmux's does: a **workspace**
is a session, a **tab** is a window, and a **pane** is a pane. Previously every
pane was a session. Olympus has no external consumers yet, so the mapping
changed in place; everything that meant something different before is listed
here. Behavior spec §3.6 is the single description; §8.10 covers attach.

- **`ls` lists workspaces, not panes.** A row's `name` is the workspace's label
  where it has one and its id (`w25`) where the label is empty — herdr labels a
  workspace from its directory when nobody names it, so `~` and `tmp` are what
  unlabelled workspaces are usually called, and the `id` beside the `name` is
  how a caller addresses one exactly. A pane label no longer names anything.
- **`panes` rows name their workspace.** `session_name` and `session_id` are the
  owning workspace's; `window_index` is the tab's number. `panes <workspace>`
  lists every pane in it, `panes <tab>` the tab's, `panes <pane>` that one.
- **Three target shapes, pane-precise.** `w5` (or a label) is a workspace,
  `w5:t2` a tab, `w5:p3` a pane. A verb aimed at a workspace or a tab acts on
  the pane it is showing; a pane target acts on exactly that pane — herdr is
  the one backend where a pane id does NOT resolve to its owning session, and
  the write lock is keyed on the target as given (spec §10.1).
- **`stop` closes the level you named.** A workspace with every tab and pane in
  it (`workspace close`), a tab with every pane in it (`tab close`), or one pane
  (`pane close`). Before, `stop` always closed one pane.
- **`start`/`new` return the workspace.** The created session's `id` is now the
  workspace id (`w5`) rather than the root pane's id; the name, the labelled root
  pane and the ensure semantics are unchanged.
- **`attach --client` and `--bare` take an ordinary target and steer the server
  onto it** — `workspace focus`, then `tab focus`, then `pane zoom --on` for a
  pane — before spawning herdr's session client. The target is no longer a herdr
  session name: the server is `--server <name>`, and the client attaches that
  named session (`herdr session attach <name>`), or plain `herdr` on the
  resolved socket when the server was addressed by path. A session-client
  attach therefore makes server calls, and is not-found before any client is
  spawned. There is deliberately no `<server>/<target>` grammar.
- **`self` inside a pane names its workspace**, not the pane.
- **`status` on a workspace is the workspace's metadata** (`workspace
  report-metadata`); on a pane it stays the pane's.
- **A session may not be named like a workspace id, a tab id or a pane id.**
  Creation rejects all three shapes as `USAGE`; before, only the pane shape was
  refused.
- **Go:** `herdr.WithServerSocket` takes the server's name as well as its
  socket, `backend.IndexedTabID` and `backend.IndexedWorkspaceID` join
  `IndexedPaneID`, and `olympus.OpenSessionName` is now used only by the bare
  attach on tmux.
- **CLI/MCP shapes are unchanged**: no field, flag, tool or code was added or
  removed; what changed is what the herdr rows and targets mean.

## [0.3.0]

### Added

- **Attach one tmux window, bare, without disturbing anyone.** `olympus attach
  <session>[:<window>] --bare` on tmux creates a throwaway view onto the
  session — a grouped session, already chrome-free: no status bar, no prefix —
  pinned to the named window (an index or a name), attaches the client to the
  view, and kills the view when the attach ends, on every exit path. A grouped
  session keeps its own current window, so the base and its other clients keep
  showing whatever they were showing; the active pane within a window is the
  window's and stays shared with the base. `--viewer` makes the view read-only;
  `--keep-others` has nothing to displace and is accepted. `--bare` keeps its
  herdr meaning (the session client with its chrome hidden, implying
  `--client`), and `--client` stays herdr-only; zmx and meja refuse `--bare` as
  `UNSUPPORTED`. Behavior spec §8.9.
- **Views can be pinned to a window.** `olympus view create <base> --window
  <w>`, the `window` argument of `create_view`, and `olympus.WithViewWindow`
  open the view on one of the base's windows instead of the one it is showing,
  leaving the base where it was. The window is matched exactly, by index or by
  whole name, against the base's own window list before the view exists; a
  window the base does not have is `SESSION_NOT_FOUND` with nothing created. A
  pinned view selects no pane, since the pane is shared with the base.
  `backend.ViewSpec` gains `Window`. Behavior spec §9.4.
- **Servers: the level above sessions, uniform across backends.** `olympus
  servers` lists the servers the resolved backend can see — tmux's named
  sockets in its per-user directory, herdr's named sessions from `herdr session
  list`, zmx's one socket directory — each with its socket, whether it is
  running, and whether it is the backend's default. `olympus servers stop
  <name>` stops one with every session on it, reporting `gone` or `killed`. A
  new global `--server <name>` selects a server by name for any verb, resolved
  into the backend's own address; it is `USAGE` together with `--socket`,
  `--socket-path` or `--zmx-dir`, `SESSION_NOT_FOUND` for an unknown name, and
  `UNSUPPORTED` on meja, which cannot enumerate its profiles. On herdr a server
  selected by name is addressed by its socket alone — the configuration and
  state redirect that `--socket-path` performs is deliberately not applied,
  since the socket lives inside the operator's configuration tree — and is
  never started by Olympus. The MCP door gains `list_servers` and `stop_server`
  (27 tools) and reads `OLYMPUS_SERVER`; the Go package gains `Servers`,
  `StopServer`, `WithServer` and the optional `backend.ServerLister` and
  `backend.ServerStopper` interfaces. Capabilities gain `servers`. Behavior
  spec §13.2.

## [0.2.5]

### Added

- **A session-client attach mode for herdr.** `olympus attach --client` attaches
  herdr's own session client — the one with mouse selection, wheel scroll and
  copy-on-select — instead of the raw per-pane stream `terminal attach` gives;
  the target is then a herdr SESSION name. `--bare` adds that client with its
  chrome hidden (an embedded stripped config), so it renders as a plain pane, and
  implies `--client`. Both are herdr-only and refused with a clear error on the
  other backends. The default attach is unchanged (raw per-pane), so existing
  callers are untouched. `AttachSpec` gains additive `SessionClient`/`Bare` fields
  that the other backends ignore. Herdr's `session attach` addresses a config-dir
  session name and ignores `HERDR_SOCKET_PATH`, so this path is a self-contained
  client launch (`Olympus.OpenSessionName`) rather than a re-pointing of the
  socket-addressed pane API.

## [0.2.4]

### Fixed

- **A herdr pane id past the ninth allocation was not recognised as one.**
  herdr spells every public id — workspace, tab and pane — as a base-32 number
  over the alphabet `123456789ABCDEFGHJKMNPQRSTVWXYZ0`: digits for the first
  nine, letters from the tenth, so the tenth workspace is `wA` and the tenth
  pane of a workspace is `w1:pA`. The workspace counter also survives a server
  restart. The pane-id predicate read digits alone, so on any server that had
  lived long enough a real id such as `w4Y:p1` (workspace 158) was taken for a
  session name: `start` accepted it as one, and the pane-id branch of target
  resolution never ran for it. Both segments now accept the alphabet, and the
  spelling is recorded in the behavior specification, §10.

- The window index of a herdr pane was 0 from the tenth tab onward, for the
  same reason: the tab segment was parsed as decimal. It is now decoded with
  the same alphabet, exported as `backend.PublicNumber`, so `w1:tA` reports
  window 10. Measured on a private server by creating nine tabs.

- The herdr package comment still described listing as reporting only the
  panes that carry a label; every pane is listed, under its label or its id
  (§3.4).

## [0.2.3]

### Fixed

- **A history depth on herdr returned fewer lines than no history at all.**
  herdr's `--lines` counts up from the bottom of the grid, visible screen
  included, while a depth is scrollback above the screen — so a request
  shorter than the viewport came back shorter than a plain capture. The
  viewport height is now added before asking. The server's cap of 1,000 lines
  includes the screen, so the history behind it is 1,000 less the viewport;
  recorded in the behavior specification, §6.4.

- A follow on herdr that the server ended — the terminal closed, or the server
  shutting down — reached the caller as a clean end of stream. It now ends
  with the server's own reason, so "no more output" and "no longer watching"
  are different answers.

- `self` inside an unlabelled herdr pane reported no session name, while a
  listing outside named that pane by its id. Both now give the id.

- A herdr handle that lost the race to start a server on an empty socket still
  recorded that server as its own, so its `Stop` would have taken somebody
  else's server down with every pane on it. Ownership is now recorded once the
  server answers and withdrawn when the spawned child exits with an error.

- A detached poll never disclosed a backend's read-depth cap on its own default
  window. The disclosure was computed from the raw `--lines` option, which is
  zero until the engine substitutes its default of 10,000 — so on herdr, whose
  server caps a read at 1,000 lines, every poll that did not pass `--lines`
  searched a tenth of the depth it reported nothing about. The window is now
  resolved in one place (`engine.Runner.PollWindow`) and both the search and the
  disclosure read it from there.

- A run whose output outgrew the backend's read depth timed out while the
  completion marker — and the exit code it carries — was legible on the screen
  it had just captured. Parsing required both markers at every window, a rule
  that is right while the window can still grow and wrong once it cannot: on
  herdr, whose server caps a read at 1,000 lines, any command producing more
  than that failed after the full timeout, and its detached form reported
  pending forever. A run at its maximum window, and every poll, now take the
  exit code the completion carries, report the output that remained above it,
  and disclose that the output begins partway through. The exit code is exact.
  Recorded in the behavior specification, §6.2.

### Added

- A run that times out with no start marker on its deepest capture now says so
  instead of reporting a bare timeout indistinguishable from a slow command.
  The message reports what was observed and names both causes it cannot tell
  apart: output scrolled past the backend's read depth, and a full-screen
  program covering the screen. Measured on herdr, those produce an identical
  capture and that backend does not track the alternate screen, so asserting
  either one would be a guess. A timeout whose start marker is on screen is
  left alone. Recorded in the behavior specification, §6.4.

## [0.2.2]

### Changed

- The conformance suite's shell-warming probe (`backendtest.Env.Warm`) now goes
  through the backend's atomic submit instead of composing an injection with a
  separate terminator. No production caller composes those two — every
  inject-then-submit path goes through one verb that owns its terminator and
  retries it — so the harness was proving a path nothing ships. Atomic delivery
  is also the only shape that is safe to re-send, which is what the warming loop
  does. Recorded in the behavior specification, §16.

## [0.2.1]

### Fixed

- The two herdr tests added in 0.2.0 assumed a headless server boots with a
  pane of its own. It does not in a clean environment (measured: zero panes),
  so the 0.2.0 release failed its own gate on every CI leg and published
  nothing. The tests now find the pane they created by the id herdr answered
  with. No behaviour change.

## [0.2.0]

### Added

- A fourth backend, **herdr**. It resolves last, after meja, so no host changes
  which backend answers, and `--backend herdr` selects it explicitly. An Olympus
  session is one named herdr pane; `--socket-path` addresses the server, and the
  configuration and state directories move with it because herdr keeps a saved
  layout in its configuration directory rather than beside its socket.
- `spawn_command` in `capabilities`: whether a session can be started ON a
  command. It is true on tmux, zmx and meja and false on herdr, whose panes run
  the shell its own configuration names — a command there is refused rather than
  typed into a shell (behavior §2.3.1).

### Changed

- On herdr every pane is a session, named by its pane label where it has one and
  by its pane id (`w25:p8`) where it has not. Only panes carrying a label were
  listed before, which hid every pane another tool created — the case the
  backend exists for (behavior §3.4).
- Pointing `--socket-path` at a herdr server that is already running is a
  supported mode: Olympus drives it and never starts, reconfigures or stops it,
  and refuses a stop it did not start with `CONFLICT` (behavior §2.9.1).
- Every backend now strips herdr's session, socket and pane-identity variables
  on its spawn paths, alongside tmux's and zmx's (behavior §1.1). Without it a
  session created on one backend from inside a herdr pane inherited that pane's
  identity and reported it as its own address.
- A backend that honours a history or poll-window request up to a ceiling
  discloses the clamp only when the request exceeded it. A backend that ignores
  the request entirely still discloses on every call (behavior §0.8).

## [0.1.2]

### Changed

- `CreateSpec.Env` is gone; it was never set or read. Each backend builds its
  own spawn environment.
- `Session.TypeAndSubmit` is the one-call form of type-then-Enter for doors.

### Fixed

- meja sessions are spawned with the sanitized environment §1.1 requires:
  `TERM` forced, `LANG` defaulted, `TMUX`/`TMUX_PANE`/`ZMX_SESSION`/
  `ZMX_SESSION_PREFIX` stripped. They inherited the caller's environment.
- Every composed inject-then-submit path retries the Enter once (§4.4):
  verified sends, runs, and `type --submit` / `type_text` with `submit`. Only
  paste-and-submit did before.
- A single-target `screen` (and `wait_for`, `exit_status`) drops a history
  request on an alternate-screen target with a warning, as the multi-target
  read already did (§5.3).
- `scroll_view` resolves its target like every other target-taking verb, so a
  pane id works there too (§10).

## [0.1.1]

### Added

- `skills/olympus/SKILL.md`: a skill an agent harness can load, covering when
  Olympus is the right tool over a plain shell, which verb fits which situation,
  the traps that only appear when verbs are combined, and the MCP tool names as
  the same vocabulary under a different spelling.

### Changed

- meja's two client failures are told apart. A refusal (`command requires an
  attached client`) means the command did not run and is retried; a loss
  mid-flight (`target client disconnected`) means it may have run and is
  reported rather than retried, since resending could deliver an injection
  twice. Both now carry what was observable about the client — whether it was
  alive, and what it last wrote — instead of only meja's own words.
- Backend versions in CI and in the release gate are pinned rather than
  installed as `@latest`.

### Fixed

- Throwaway runs ignored `--timeout` and `timeout_seconds`: `RunOnce` took only
  session options, so both doors built the run timeout and then dropped it on
  the throwaway branch, and every throwaway run used the 60s default.
- A binary installed with `go install ...@v0.1.1` reported the development
  placeholder version. When the release did not stamp `Version`, it is now read
  from the module version the Go toolchain recorded at build time.

- Documented that meja 0.0.26 no longer routes ordinary input through an
  attached client (behavior §2.10); the injection path already attempted the
  operation first, so it works unchanged on both, and the supported floor
  stays 0.0.25.

## [0.1.0]

The first release. Everything below is the initial surface rather than a change
against a previous version, and the fixes are recorded because the specification
and the tests that found them are part of what ships.

### Added

- The mechanical layer: `backend` types, the error vocabulary with its exit
  mapping, target resolution, and the `Backend` interface.
- `backend/backendtest`, the conformance suite, exported so a third-party
  backend can prove itself against the same one the shipped backends run.
- The tmux and zmx backends, both green on the full suite.
- Shared engines: the per-session write lock, verified delivery, idempotent
  ensure, the sentinel run protocol, graceful kill, and exit-marker inspection.
- The ergonomic Go surface: `Open`, `Session`, options, typed errors.
- The CLI, with the structured envelope and the documented exit codes.
- The MCP door, dual-era on the official Go SDK, targeting revision
  `2026-07-28`.
- Attach: PTY ownership, raw mode, two-layer terminal restore, the resize
  protocol, and the attach guard.
- Multi-target capture: several sessions read in one call.
- `panes`, `new` and `capabilities` as verbs and tools in their own right.
- Throwaway runs: `run` with no target creates a session for the run and kills
  it afterwards.
- `paste --enter`, `send --no-enter`, and tunables on every operation that has a
  budget or a window.
- `watch`, following a session's output live, built on each backend's own
  streaming primitive rather than on polling a capture.
- An open key vocabulary: the whole control range (`c-a`…`c-z`) and `f1`…`f12`,
  derived rather than enumerated.
- `control_keys` capability, reporting whether a backend actually delivers
  control keys — which decides whether a full-screen program can be driven.
- `--socket-path`, addressing the tmux socket by path rather than by name, so it
  can live in a directory the caller controls.
- Self-identification: `self` as a verb, a tool and `olympus.Self`, so a process
  inside a session can name it — the address it hands another program to be
  replied to. Being outside one is an answer, not a failure, and nested sessions
  report the ambiguity rather than guessing which is inner.
- Managed tmux options: `default-command` and `history-limit` are pinned on
  servers Olympus **starts**, ahead of the pane that reads them, and disclosed by
  `doctor` in both output modes. A server that was already running is left
  exactly as it is — `set-option -g` reaches every session on it — and `doctor`
  reports which case applies and what is actually in effect. A private socket is not a private
  configuration, and an operator's `default-command` was measurably corrupting
  the run protocol's exit marker.
- A third backend, **meja**, green on the full conformance suite and reachable
  from all three doors. It is last in the fallback order, so it answers only
  when neither zmx nor tmux is installed. Its injections run under a transient
  headless client — meja refuses input on a session with none — sized to the
  session's current geometry, because meja shrinks a session to its smallest
  client and never restores it. Views, server environment, session status and
  remain-on-exit are capability-gated rather than faked.
- Session status: an opaque label a process inside a session leaves for whoever
  drives it from outside, as `status`, the `session_status` tool, and
  `SetStatus`/`Status`/`WaitForStatus`. It answers what a capture cannot — a
  program at a prompt and one mid-work render identically. Olympus defines no
  vocabulary of states; backends that cannot carry one refuse both directions.
  With no target it uses the session the caller is in, resolving that session's
  server along with its name.
- Views: the read-only posture and wheel bindings, with the base probed before
  anything is created. OSC 8 hyperlinks are declared per attach client with
  tmux's `-T`, so no server option is rewritten.

- A second gate. `make test` is the loop — seconds, and nothing that drives a
  terminal — while `make test-full` is what CI runs and what a commit needs. The
  split is not a reduction: `test-full` still runs everything.
- `docs/adding-a-backend.md`, the contributor route for a fourth backend: spike
  first, the isolation rules, the conformance suite as the definition of
  correct, and the lessons that each cost a day here.
- `doctor` reports `problem` for a backend that is on PATH but cannot be run —
  what a version-manager shim left by an uninstalled tool looks like — instead
  of leaving a reader to infer it from a missing version.
- `poll_run` accepts `command_id` as well as `id`, the name `start_run` hands
  back.
- A named compile error on unsupported platforms. Olympus is macOS and Linux
  only, and a Windows build said so with six `undefined: syscall.*` errors.

### Changed

- **`key` is now `press`**, and the MCP tool `send_keys` is now `press_keys`.
  One operation had three names, and api §1.1 decides which wins: verbs are named
  for intent, not mechanism.
- **The MCP tool `capture` is now `screen`**, and `Olympus.Capture` is now
  `Olympus.Screens`, matching the `Screens` type it has always returned. What
  looked like one inconsistently-named operation was two: one target and many.
- **`attach --json` and `watch --json` are now `USAGE` errors.** Both write the
  terminal rather than a description of it — attach hands stdout to the
  multiplexer's client, watch streams raw output — so no envelope can hold them,
  and api §2.3's promise is kept by refusing rather than by pretending.

### Fixed

Nothing here has shipped yet, so these are corrections made before a first
release rather than changes to released behaviour. They are listed because each
changed what the code does, not just how it is written.

- **`wait` matched patterns against the whole screen** instead of per line, so
  every anchored pattern (`^42$`, `^>>>\s*$`) silently never matched while plain
  substrings kept working. Patterns are line-oriented now, and each line is
  tried both as captured and with trailing padding trimmed.
- **A pane on the alternate screen came back empty.** A full-screen program
  could be started and never observed. Such a pane is captured now; only a
  history request against it is refused, since the alternate screen genuinely
  has no scrollback.
- **Views reported the base and the view swapped**, because the base was taken
  to be the first row listed and tmux lists by name.
- **The zmx supersession sweep was a no-op**, running with the very environment
  variable it needs in order to aim.
- **tmux `Create` reported an infrastructure failure** when a session's command
  finished before creation returned, which is ordinary for a short command.
- **`doctor` could hang forever.** Its version probes inherited the caller's
  context, which from the CLI is `Background`, so one hanging backend binary hung
  the command whose entire job is explaining a broken environment. Probes are
  bounded now — and bounding them was not enough on its own: cancelling a context
  kills the child, while a grandchild keeps the output pipe open and the read
  keeps waiting, measured at 30s against 3s until `WaitDelay` was set on every
  backend subprocess.
- **`doctor`, `version` and `self` failed over MCP when no multiplexer was
  installed**, because every tool opened a backend handle before dispatch. Those
  three answer about Olympus and this process, and are most needed exactly then.
- **`info` dropped the `panes` key** whenever the list came back empty, including
  for a session that is present — a listing racing a kill. Iterating it without a
  guard is the normal way to consume it.
- **A verified send failed against the most ordinary shell there is.** The
  normalization cap was applied to the line being SEARCHED as well as to the
  needle, so a default bash prompt on the same line consumed the whole budget
  before the typed text began.
- **tmux 3.5a returned empty listings.** It escapes the field separator into the
  four characters `\037`, where 3.7b passes the byte through — so every row
  parsed as one field and was discarded, on a version well inside the supported
  range.

[Unreleased]: https://github.com/husniadil/olympus/compare/v0.41.0...HEAD
[0.41.0]: https://github.com/husniadil/olympus/compare/v0.40.11...v0.41.0
[0.40.11]: https://github.com/husniadil/olympus/compare/v0.40.10...v0.40.11
[0.40.10]: https://github.com/husniadil/olympus/compare/v0.40.9...v0.40.10
[0.40.9]: https://github.com/husniadil/olympus/compare/v0.40.8...v0.40.9
[0.40.8]: https://github.com/husniadil/olympus/compare/v0.40.7...v0.40.8
[0.40.7]: https://github.com/husniadil/olympus/compare/v0.40.6...v0.40.7
[0.40.6]: https://github.com/husniadil/olympus/compare/v0.40.5...v0.40.6
[0.40.5]: https://github.com/husniadil/olympus/compare/v0.40.4...v0.40.5
[0.40.4]: https://github.com/husniadil/olympus/compare/v0.40.3...v0.40.4
[0.40.3]: https://github.com/husniadil/olympus/compare/v0.40.2...v0.40.3
[0.40.2]: https://github.com/husniadil/olympus/compare/v0.40.1...v0.40.2
[0.40.1]: https://github.com/husniadil/olympus/compare/v0.40.0...v0.40.1
[0.40.0]: https://github.com/husniadil/olympus/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/husniadil/olympus/compare/v0.38.3...v0.39.0
[0.38.3]: https://github.com/husniadil/olympus/compare/v0.38.2...v0.38.3
[0.38.2]: https://github.com/husniadil/olympus/compare/v0.38.1...v0.38.2
[0.38.1]: https://github.com/husniadil/olympus/compare/v0.38.0...v0.38.1
[0.38.0]: https://github.com/husniadil/olympus/compare/v0.37.0...v0.38.0
[0.37.0]: https://github.com/husniadil/olympus/compare/v0.36.0...v0.37.0
[0.36.0]: https://github.com/husniadil/olympus/compare/v0.35.0...v0.36.0
[0.35.0]: https://github.com/husniadil/olympus/compare/v0.34.3...v0.35.0
[0.34.3]: https://github.com/husniadil/olympus/compare/v0.34.2...v0.34.3
[0.34.2]: https://github.com/husniadil/olympus/compare/v0.34.1...v0.34.2
[0.34.1]: https://github.com/husniadil/olympus/compare/v0.34.0...v0.34.1
[0.34.0]: https://github.com/husniadil/olympus/compare/v0.33.2...v0.34.0
[0.33.2]: https://github.com/husniadil/olympus/compare/v0.33.1...v0.33.2
[0.33.1]: https://github.com/husniadil/olympus/compare/v0.33.0...v0.33.1
[0.33.0]: https://github.com/husniadil/olympus/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/husniadil/olympus/compare/v0.31.0...v0.32.0
[0.31.0]: https://github.com/husniadil/olympus/compare/v0.30.0...v0.31.0
[0.30.0]: https://github.com/husniadil/olympus/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/husniadil/olympus/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/husniadil/olympus/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/husniadil/olympus/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/husniadil/olympus/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/husniadil/olympus/compare/v0.24.1...v0.25.0
[0.24.1]: https://github.com/husniadil/olympus/compare/v0.24.0...v0.24.1
[0.24.0]: https://github.com/husniadil/olympus/compare/v0.23.2...v0.24.0
[0.23.2]: https://github.com/husniadil/olympus/compare/v0.23.1...v0.23.2
[0.23.1]: https://github.com/husniadil/olympus/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/husniadil/olympus/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/husniadil/olympus/compare/v0.21.2...v0.22.0
[0.21.2]: https://github.com/husniadil/olympus/compare/v0.21.1...v0.21.2
[0.21.1]: https://github.com/husniadil/olympus/compare/v0.21.0...v0.21.1
[0.21.0]: https://github.com/husniadil/olympus/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/husniadil/olympus/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/husniadil/olympus/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/husniadil/olympus/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/husniadil/olympus/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/husniadil/olympus/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/husniadil/olympus/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/husniadil/olympus/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/husniadil/olympus/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/husniadil/olympus/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/husniadil/olympus/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/husniadil/olympus/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/husniadil/olympus/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/husniadil/olympus/compare/v0.9.3...v0.10.0
[0.9.3]: https://github.com/husniadil/olympus/compare/v0.9.2...v0.9.3
[0.9.2]: https://github.com/husniadil/olympus/compare/v0.9.1...v0.9.2
[0.9.1]: https://github.com/husniadil/olympus/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/husniadil/olympus/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/husniadil/olympus/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/husniadil/olympus/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/husniadil/olympus/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/husniadil/olympus/compare/v0.4.4...v0.5.0
[0.4.4]: https://github.com/husniadil/olympus/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/husniadil/olympus/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/husniadil/olympus/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/husniadil/olympus/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/husniadil/olympus/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/husniadil/olympus/compare/v0.2.5...v0.3.0
[0.2.5]: https://github.com/husniadil/olympus/releases/tag/v0.2.5
[0.2.4]: https://github.com/husniadil/olympus/releases/tag/v0.2.4
[0.2.3]: https://github.com/husniadil/olympus/releases/tag/v0.2.3
[0.2.2]: https://github.com/husniadil/olympus/releases/tag/v0.2.2
[0.2.1]: https://github.com/husniadil/olympus/releases/tag/v0.2.1
[0.2.0]: https://github.com/husniadil/olympus/releases/tag/v0.2.0
[0.1.2]: https://github.com/husniadil/olympus/releases/tag/v0.1.2
[0.1.1]: https://github.com/husniadil/olympus/releases/tag/v0.1.1
[0.1.0]: https://github.com/husniadil/olympus/releases/tag/v0.1.0
