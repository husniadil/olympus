package herdr

import (
	"context"
	"encoding/json"

	"github.com/husniadil/olympus/backend"
)

// readLineCap is the most lines herdr will return in one read, the visible
// screen INCLUDED: its `--lines` counts up from the bottom of the grid rather
// than from the top of the screen, so the history behind the screen is this
// less the viewport height.
//
// A larger request is not an error: the server clamps it silently
// (src/app/api_helpers.rs:117). Clamping here too keeps the number Olympus
// asked for and the number it could have received the same, so a caller reading
// this code is not told one thing and given another.
const readLineCap = 1000

// Screen captures one target (§5.1, §5.2).
func (h *Herdr) Screen(ctx context.Context, target string, opts backend.ScreenOpts) (backend.Capture, error) {
	row, err := h.resolvePane(ctx, target)
	if err != nil {
		return backend.Capture{}, err
	}

	read := struct {
		PaneID string `json:"pane_id"`
		Source string `json:"source"`
		Lines  int    `json:"lines,omitempty"`
		Format string `json:"format"`
	}{PaneID: row.PaneID, Source: "visible", Format: "text"}
	var cap int
	var cut bool
	if opts.HistoryLines > 0 {
		// "recent" is the visible screen with scrollback above it, to the
		// requested depth. It is not the default here because the default has
		// a depth of its own — 80 lines — and a caller who asked for the
		// visible screen would silently get history they did not want.
		//
		// The depth is scrollback ABOVE the screen, and herdr counts from the
		// bottom of the grid, so the viewport is added before asking. Handing
		// the depth over verbatim returned fewer lines than a plain capture
		// whenever it was shorter than the screen. Measured.
		viewport := 0
		if row.Scroll != nil {
			viewport = row.Scroll.ViewportRows
		}
		read.Source = "recent"
		read.Lines, cap, cut = historyRequest(opts.HistoryLines, viewport)
	}
	if opts.Colors {
		// Not a no-op: the default read strips every ANSI escape byte, and
		// this preserves them.
		read.Format = "ansi"
	}

	out, err := h.ask(ctx, "pane.read", read)
	if err != nil {
		return backend.Capture{}, err
	}
	var reply struct {
		Result struct {
			Read struct {
				Text string `json:"text"`
			} `json:"read"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return backend.Capture{}, backend.Wrapf(backend.CodeUnexpected, err, "reading the herdr answer to pane.read")
	}
	// Built from the row this capture already resolved through, rather than by
	// calling ScreenMeta: the metadata comes out of the pane listing, and
	// asking for it again would put another request on a path callers poll
	// (§5).
	return backend.Capture{Text: reply.Result.Read.Text, Meta: metaOf(row), HistoryCut: cut, HistoryCap: cap}, nil
}

// historyRequest is what a depth of history above a screen of viewport rows
// asks herdr for, and, when the cap cut it, how much history the answer can
// still hold. The cut is judged on the depth plus the screen, since that is
// what herdr counts: a depth under the cap is still cut when the screen takes
// it past (§6.4).
func historyRequest(depth, viewport int) (lines, history int, cut bool) {
	lines = depth + viewport
	if lines <= readLineCap {
		return lines, 0, false
	}
	return readLineCap, max(readLineCap-viewport, 0), true
}

// ScreenMeta reports capture metadata without capturing (§5.5).
//
// The alt-screen flag is the pane row's `alternate_screen` where the server
// sends one. A server that does not reads as false, and the tracks_alt_screen
// capability stays false because it is static and cannot vouch for every
// server: a true flag is an observation, a false one is not (§5.3, §13).
//
// The scroll position IS real, unlike on zmx and meja: a pane row carries how
// far its viewport has been scrolled up from the live bottom, which is the same
// quantity §5.5 defines.
func (h *Herdr) ScreenMeta(ctx context.Context, target string) (backend.ScreenMeta, error) {
	row, err := h.resolvePane(ctx, target)
	if err != nil {
		return backend.ScreenMeta{}, err
	}
	return metaOf(row), nil
}

func metaOf(row paneRow) backend.ScreenMeta {
	meta := backend.ScreenMeta{AltScreen: row.AlternateScreen}
	if row.Scroll != nil {
		meta.ScrollPosition = row.Scroll.OffsetFromBottom
	}
	return meta
}
