package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// A native-style wide list keeps the URL (or message) column readable and
// lets the tail columns run past the viewport. The library owns that geometry:
// MinWidth is resolved into colWidths/ColumnBounds/ContentWidth, and Draw
// pushes a scissor so the overflow is clipped instead of painting over the
// neighbouring pane.

func overflowTable(t *testing.T, minWidth float32) (*core.Tree, *Table, uimath.Rect) {
	t.Helper()
	tree := newTestTree()
	tb := NewTable(tree, []TableColumn{
		{ColKey: "id", Title: "#", Width: 40, Sorter: true},
		{ColKey: "url", Title: "URL", MinWidth: minWidth, Sorter: true},
		{ColKey: "client", Title: "Client", Width: 110, Sorter: true},
		{ColKey: "method", Title: "Method", Width: 60, Sorter: true},
		{ColKey: "time", Title: "Time", Width: 70, Sorter: true},
		{ColKey: "comment", Title: "Comment", Width: 100, Sorter: true},
	}, cfgWithTextRenderer())
	tb.SetRowHeight(28)
	tb.SetHeaderHeight(32)
	tb.SetRows([][]string{
		{"1", "https://browser-intake-datadoghq.com/api/v2/rum", "Chrome", "POST", "22:40:03", "note"},
		{"2", "https://www.producthunt.com/feed", "Chrome", "GET", "22:40:04", "note"},
	})
	b := uimath.NewRect(10, 20, 400, 200)
	setBounds(tree, tb, b.X, b.Y, b.Width, b.Height)
	return tree, tb, b
}

func clipCommands(buf *render.CommandBuffer) []uimath.Rect {
	var out []uimath.Rect
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdClip && cmd.Clip != nil {
			out = append(out, cmd.Clip.Bounds)
		}
	}
	return out
}

func TestTableMinWidthMakesTailColumnsOverflow(t *testing.T) {
	_, tb, b := overflowTable(t, 220)
	if got := tb.ColumnBounds(1).Width; got != 220 {
		t.Fatalf("URL width = %.0f, want MinWidth 220", got)
	}
	// gutter 0 + 40 + 220 + 110 + 60 + 70 + 100 = 600 > 400
	if got := tb.ContentWidth(); got != 600 {
		t.Errorf("content width = %.0f, want 600", got)
	}
	if tb.ContentWidth() <= b.Width {
		t.Error("content width should exceed the viewport")
	}
	// The last column starts well past the right edge; ColumnBounds still
	// reports the full model geometry so hit targets and guards stay honest.
	last := tb.ColumnBounds(5)
	if last.X != b.X+500 || last.Width != 100 {
		t.Errorf("tail column bounds = %+v", last)
	}
	if first := tb.ColumnBounds(0); first.X != b.X || first.Width != 40 {
		t.Errorf("leading column bounds = %+v", first)
	}
}

func TestTableOverflowPushesAScissorOnlyWhenNeeded(t *testing.T) {
	_, tb, b := overflowTable(t, 220)
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	clips := clipCommands(buf)
	if len(clips) != 2 {
		t.Fatalf("clip commands = %d, want push+pop", len(clips))
	}
	if clips[0] != b {
		t.Errorf("scissor = %+v, want table bounds %+v", clips[0], b)
	}
	if got := buf.CurrentClip(); got != uimath.NewRect(0, 0, 1e6, 1e6) {
		t.Errorf("clip stack was not restored: %+v", got)
	}
	// OrderedForPaint must bake the scissor into every draw, even after
	// stable-sorting the text (z=3) above the fills (z=1).
	ordered := render.OrderedForPaint(buf.Commands())
	if len(ordered) == 0 || ordered[0].Type != render.CmdClip || ordered[0].Clip.Bounds != b {
		t.Fatalf("paint sequence does not start with the table scissor: %+v", ordered[0])
	}
	for _, cmd := range ordered[1:] {
		if cmd.Type == render.CmdClip && cmd.Clip.Bounds != b {
			t.Errorf("a draw escaped the overflow scissor: %+v", cmd.Clip)
		}
	}

	// Without MinWidth the auto column simply takes the leftover space and
	// the table keeps emitting exactly the old, clip-free commands.
	fitTree, fit, _ := overflowTable(t, 0)
	// Give the plain table enough room so its auto column takes the leftover
	// 140pt instead of hitting the 40pt floor.
	setBounds(fitTree, fit, 10, 20, 520, 200)
	buf2 := render.NewCommandBuffer()
	fit.Draw(buf2)
	if got := clipCommands(buf2); len(got) != 0 {
		t.Errorf("a fitting table pushed %d clip commands", len(got))
	}
	if fit.ContentWidth() > fit.Bounds().Width+0.5 {
		t.Errorf("fitting table overflows: %.0f > %.0f", fit.ContentWidth(), fit.Bounds().Width)
	}
	if got := fit.ColumnBounds(1).Width; got != 140 {
		t.Errorf("auto width = %.0f, want the 140pt leftover", got)
	}
}

func TestTableOverflowKeepsHitTestsOnScreen(t *testing.T) {
	_, tb, b := overflowTable(t, 220)
	// The header of the last visible column ("Method", x=10+40+220+110=380)
	// is still inside the viewport, so sortAt must resolve it.
	tb.sortAt(b.X + 40 + 220 + 110 + 10)
	if tb.sortKey != "method" {
		t.Errorf("sort key = %q, want method", tb.sortKey)
	}
	// No pointer can reach the off-screen tail, and rowAt must not invent a
	// column index for a coordinate beyond the table bounds.
	if _, col := tb.rowAt(b.X+b.Width+50, b.Y+32+10); col != -1 {
		t.Errorf("rowAt past the right edge resolved column %d", col)
	}
	if row, col := tb.rowAt(b.X+50, b.Y+32+10); row != 0 || col != 1 {
		t.Errorf("rowAt inside the URL column = (%d,%d), want (0,1)", row, col)
	}
	// Hiding a column removes its width from the model.
	tb.SetColumnVisible(5, false)
	if got := tb.ContentWidth(); got != 500 {
		t.Errorf("content width with Comment hidden = %.0f, want 500", got)
	}
	if r := tb.ColumnBounds(5); r.Width != 0 {
		t.Errorf("hidden column bounds = %+v", r)
	}
}
