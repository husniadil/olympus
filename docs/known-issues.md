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
runs only on a developer machine.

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

## A meja follow that carried nothing, once

The `§5.6 following` test failed once with a stream that never carried output it
should have. `Follow` returned before its client was attached then, and waits for
it now (behavior §2.10). Whether that was the cause is not proven: about 380
runs on 0.0.25 and 130 on 0.0.31, on Linux under load, did not bring it back
before the change or after it. macOS was not measured.
