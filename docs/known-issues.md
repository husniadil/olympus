# Known issues and limits

What is still outstanding or deliberately out of scope. Each entry is the
current state, not a plan.

## Attach by a human is tested by hand

`attach` is covered end to end against a PTY the test owns. The tests check
that the terminal is handed back as it was found, that both resize routes reach
the pane, and that the slot is arbitrated across real processes, including a
holder killed with SIGKILL.

What only a person exercises is a human attaching: keystroke feel, detach keys,
and how a full-screen program looks to someone watching it.

## The conformance suite does not run on macOS in CI

CI runs on Linux only. The darwin build is checked by the cross-compile
`go vet` inside `make test-full`, but the suite against real backends on macOS
runs only on a developer machine. The meja failure below has only been seen
there.

## The per-client view leg is not in CI

The tests of a herdr server that moves one client's view (behavior §8.10:
`client_view_focus` and what rides on it) need the `husniadil/herdr` fork, and
run only where `OLYMPUS_TEST_HERDR_CLIENT_VIEW` names its binary. CI does not
set it. Redraw and a pane focused for one client have unit tests against a fake
API as well.

The leg is not added because one of its tests is intermittent.
`TestAPerClientViewGoPressesNoKey` failed 1 run in 16 against herdr
0.9.3+agm.6 on Linux (measured 2026-10-24): the server answered a waited
`client.view.focus` with the client still on its first workspace, its view
applied. Whether the server answers on an acknowledgement of the view before
the move, or the test moves a client still being placed, is not settled.

## MCP is stdio only

The MCP door speaks stdio and nothing else (behavior §15). There is no remote or
multi-client transport, and none is planned.

## A herdr session client can boot a server that just died

A path-addressed attach on herdr runs plain `herdr`, which starts a server when
none answers on its socket. Olympus asks the server once more immediately
before the client is built and refuses as not-found when it is gone, but a
server that dies between that check and the client starting is booted again,
under the configuration the client was given. herdr's client has no option to
attach only, so the window cannot be closed from Olympus.

## The CLI's type and send take the text as an argument

`olympus type` and `olympus send` take the text as an argument, so it is on
Olympus's own argv, in the process list, while the call runs, and a text past
128 KiB is refused by the kernel before Olympus starts. No multiplexer is handed
it on an argv (behavior §4.3), and the MCP and Go doors carry it in a request.
`olympus paste -` reads its text from stdin. The two verbs have no such form.

## zmx can still drop input that others queued

zmx's daemon holds at most 256 KiB of input for a session's pty, and drops a
write that would pass it with nothing said (behavior §4.3). Olympus refuses a
write of its own past that size as `USAGE`, but it cannot see what is already
queued. Where the session's program is not reading and another client's input
is waiting, a smaller Olympus write can still be dropped, and the call reports
success. A text past 4088 bytes goes as several sends, each checked against
the queue on its own, so the drop can take one piece of it: the pane then
holds the text with a piece missing, and the call still reports success.

zmx 0.6.0 screens a send the way it screens a client's keystrokes
(`isUserInput`), and drops one that holds no printable character, CR, LF, tab,
backspace or key sequence. A text past 4088 bytes goes as several sends, so on
0.6.0 a piece made only of other control bytes is lost.

## The herdr status token is not scoped to Olympus

herdr keeps one token map per workspace and one per pane, and whoever reports a
token only orders the reports. Another tool that writes a token named `status`
is read back by `status` as Olympus's own, and `status --set` or its clear
overwrites that tool's value. Scoping the token is a change to a reserved name (behavior
§17.1), so it waits for a contract decision.

## A failed MCP call still carries a structured result

A tool that fails returns `isError` with the error in its text content, and its
`structuredContent` names the resolved backend. The SDK also fills the rest of
the structured result from the tool's zero value, so a failed `run_command`
carries `exit_code: 0` beside the error. A client must read `isError` before
`structuredContent`. Dropping the zero data means publishing a separate output
schema for failures, which waits on the failure-envelope decision.

## Watching a meja session ends the client on it

meja keeps one client per session, and a follow is a client (behavior §5.6), so
`watch` ends whoever is attached, a person included, with `session taken over by
another client`. meja has no other way to tap the stream. Measured on 0.0.31:
`olympus watch` detached a client opened with `meja attach`. Whether `watch`
should refuse an occupied session instead is undecided.

## An undiagnosed meja failure on macOS

Every meja case in the root package intermittently fails at once with meja's
own `command requires an attached client`. It comes in bursts of a run or two,
then not again for dozens. It has only been seen on macOS.

From meja 0.0.26, ordinary input no longer takes the client path, so the burst
cannot occur there. That is a bypass on one leg, not a fix. The path still runs
on the 0.0.25 floor, still runs for copy mode, and `Follow` attaches a client on
every version.

### What is measured

- A transient client normally becomes usable in 25 to 50ms. The failures sit at
  the 5s budget, a 150x outlier, so something blocks rather than slows.
- Raising the budget to 30s halved the failures but did not remove them. The
  budget is not merely too tight.

### Falsified hypotheses

Each was proposed as the answer and ruled out by measurement:

- socket path length
- `-race`
- test parallelism
- an unanswered `DECRQM ?69` query from the client (answering it changes
  nothing, 15 samples each way, indistinguishable)

### A second, distinct client failure

meja also reports `target client disconnected`. It is not the same fault.

- `requires an attached client` is a refusal: the command did not run, so a
  retry is safe.
- `target client disconnected` is a loss mid-flight: whether the command ran is
  unknown, so a retry could deliver it twice. It is reported distinctly and not
  retried.

The two are not the edges of one client-lifetime window. Across five phases (no
client, settled client, client killed, killed and the server caught up, PTY
closed), only the first produced a message. A session whose client has died or
whose PTY is closed stays drivable, so teardown timing did not provoke the
disconnect.

The `§5.6 following` test has also failed on its own: twice in twenty-four
full-package runs, once as the disconnect while submitting and once as a stream
that never carried output it should have. `Follow` returned before its client
was attached, so an injection right after it could attach a second client, and
one took the session over from the other. `Follow` now waits for its client
(§2.10).

Repeating the test does not prove that was the cause. On Linux with the machine
loaded, 0.0.25 failed 2 of 379 runs before the change, both the disconnect, and
0 of 376 after. 0.0.31 failed none of 127 before or 129 after. The stream that
carried nothing did not recur on either, and macOS was not measured.

On the 0.0.25 floor a client that comes or goes while an injection is in flight
drops the command, because 0.0.25 routes a session's commands through its one
current client (`commandClientValue` in meja's `internal/server/command.go`).
Olympus's own injections and follows take turns (§2.10). An interactive attach
and a client Olympus did not start do not, so one that starts or ends during an
injection can still cause the disconnect.

### What is captured now

The client's output and whether its process was alive are captured at the
moment of failure and carried into the error (`backend/meja/clientdiag.go`), so
the next burst reports its own evidence. The server's side cannot be captured:
meja has no verb that lists clients, and `#{session_attached}` comes back
unsubstituted.
