package agentstate

import "testing"

// Two screens as Claude Code drew them under herdr, measured 2026-09-05: the
// agent waiting on a question, and the agent working with its composer and a
// four-line status area at the bottom.
const blockedScreen = `     View Observations Live @ http://localhost:37701

❯ Use the AskUserQuestion tool to ask me whether I prefer tea or coffee. Do nothing else.
────────────────────────────────────────────
 ☐ Minuman

Lo lebih suka teh atau kopi?

❯ 1. Teh
     Tea
  2. Kopi
     Coffee
  3. Type something.
────────────────────────────────────────────
  4. Chat about this

Enter to select · ↑/↓ to navigate · Esc to cancel
`

const workingScreen = `  Jadi herdr menyediakan sensor, agamemnon yang perlu menyediakan bel.

──────────────────────────────────────────── terminal library ─
❯
────────────────────────────────────────────
  MacBookPro · ~/github.com/husniadil/agent-teams              /rc
  husniadil/agent-teams · main ✓ · +7635/−1007
  Claude Fable 5.1 · medium · 19% · $ 847.22 · v2.1.259
  ⏵⏵ bypass permissions on (shift+tab to cycle)
`

func TestLineTakesTheQuestionAWaitingAgentAsked(t *testing.T) {
	if got := Line(Input{Screen: blockedScreen}, Blocked); got != "Lo lebih suka teh atau kopi?" {
		t.Errorf("blocked line: %q", got)
	}
}

func TestLineCutsTheComposerAndTheStatusArea(t *testing.T) {
	want := "Jadi herdr menyediakan sensor, agamemnon yang perlu menyediakan bel."
	if got := Line(Input{Screen: workingScreen}, Working); got != want {
		t.Errorf("working line: %q", got)
	}
}

func TestLineFallsBackWhereAWaitingAgentAsksNothing(t *testing.T) {
	got := Line(Input{Screen: "done\nPress y to continue\n"}, Blocked)
	if got != "Press y to continue" {
		t.Errorf("blocked without a question: %q", got)
	}
}

func TestLineDropsTheClientsOwnOverlay(t *testing.T) {
	got := Line(Input{Screen: "⏺ Done.  1 new message (click) ↓\n"}, Working)
	if got != "⏺ Done." {
		t.Errorf("overlay not dropped: %q", got)
	}
}

// Notices Claude Code draws between its work and its composer. The work line and
// the notices marked live are as drawn on 2026-12-27; the rest are not measured.
func TestLineTakesTheWorkAboveANotice(t *testing.T) {
	const work = "✽ Compositing Vampiric Complexions… (1m 16s · ↓ 1.3k tokens)"
	for _, notice := range []string{
		"                         1% until auto-compact", // live
		"     (ctrl+b to run in background)",             // live
		"       Context left until auto-compact: 12%",
		"                              96% context used",
		"  Context low (4% remaining) · Run /compact to compact & continue",
		"  ⎿  Tip: Use /btw to ask a side question without interrupting Claude", // live
	} {
		screen := "⏺ Running the suite.\n\n" + work + "\n" + notice + "\n" +
			"────────────────────────────────────────────\n❯\n" +
			"────────────────────────────────────────────\n" +
			"  ⏵⏵ auto mode on (shift+tab to cycle) · esc to interrupt\n"
		if got := Line(Input{Screen: screen}, Working); got != work {
			t.Errorf("under %q: %q", notice, got)
		}
	}
}

func TestLineKeepsWhatTheAgentSaysAboutANotice(t *testing.T) {
	for _, said := range []string{
		"⏺ It says 1% until auto-compact, so I will finish this first.",
		"Tip: run the suite with -short.",
	} {
		if got := Line(Input{Screen: said + "\n"}, Working); got != said {
			t.Errorf("%q: %q", said, got)
		}
	}
}

func TestLineIsEmptyWhereTheScreenSaysNothing(t *testing.T) {
	for _, screen := range []string{"", "\n\n───\n"} {
		if got := Line(Input{Screen: screen}, Idle); got != "" {
			t.Errorf("screen %q: %q", screen, got)
		}
	}
}
