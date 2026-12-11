package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// A wide list clipped by MinWidth must still let the user reach its tail.
// scrollX is a library-owned model offset: geometry, painting, hit tests,
// wheel/arrow gestures and EnsureColumnVisible all read the same origin,
// while the fixed row gutter never moves.

func scrollTable(t *testing.T) (*core.Tree, *Table, uimath.Rect) {
	t.Helper()
	tree := newTestTree()
	tb := NewTable(tree, []TableColumn{
		{ColKey: "id", Title: "#", Width: 40, Sorter: true},
		{ColKey: "url", Title: "URL", MinWidth: 220, Sorter: true},
		{ColKey: "client", Title: "Client", Width: 110, Sorter: true},
		{ColKey: "method", Title: "Method", Width: 60, Sorter: true},
		{ColKey: "time", Title: "Time", Width: 70, Sorter: true},
		{ColKey: "comment", Title: "Comment", Width: 100, Sorter: true},
	}, cfgWithTextRenderer())
	tb.SetRowHeight(28)
	tb.SetHeaderHeight(32)
	tb.SetGutterWidth(20)
	tb.SetRows([][]string{
		{"1", "https://browser-intake-datadoghq.com/api/v2/rum", "Chrome", "POST", "22:40:03", "note"},
		{"2", "https://www.producthunt.com/feed", "Chrome", "GET", "22:40:04", "note"},
	})
	b := uimath.NewRect(10, 20, 400, 200)
	setBounds(tree, tb, b.X, b.Y, b.Width, b.Height)
	return tree, tb, b
}

func TestTableScrollXPansColumnsNotTheGutter(t *testing.T) {
	_, tb, b := scrollTable(t)
	if got := tb.MaxScrollX(); got != 220 {
		t.Fatalf("MaxScrollX = %.0f, want 220", got)
	}
	if tb.ScrollX() != 0 {
		t.Fatal("new table is already panned")
	}
	// columnOrigin = bounds.X + gutter - scrollX
	if got := tb.ColumnBounds(0).X; got != b.X+20 {
		t.Errorf("first column x = %.0f, want %.0f", got, b.X+20)
	}
	if got := tb.ColumnBounds(5).X; got != b.X+20+40+220+110+60+70 {
		t.Errorf("tail column x = %.0f", got)
	}

	tb.SetScrollX(1000)
	if got := tb.ScrollX(); got != 220 {
		t.Errorf("SetScrollX did not clamp: %.0f", got)
	}
	if got := tb.ColumnBounds(0).X; got != b.X+20-220 {
		t.Errorf("scrolled first column x = %.0f", got)
	}
	if tail := tb.ColumnBounds(5); tail.X+tail.Width != b.X+b.Width {
		t.Errorf("scrolled tail ends at %.0f, want the right edge %.0f",
			tail.X+tail.Width, b.X+b.Width)
	}
	// Hit tests follow the panned model: the tail column now occupies the
	// rightmost 100pt of the viewport.
	if row, col := tb.rowAt(b.X+b.Width-10, b.Y+32+10); row != 0 || col != 5 {
		t.Errorf("rowAt on the revealed tail = (%d,%d), want (0,5)", row, col)
	}
	tb.sortAt(b.X + b.Width - 10)
	if tb.sortKey != "comment" {
		t.Errorf("sort key on the revealed tail = %q, want comment", tb.sortKey)
	}

	// The gutter marker is painted at the fixed gutter centre, never at the
	// column origin, and the column viewport has its own nested scissor.
	tb.SetStyler(func(row, col int, value string) TableCellStyle {
		if col == -1 {
			return TableCellStyle{Dot: uimath.RGBA(0, 1, 0, 1)}
		}
		return TableCellStyle{}
	})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	colView := uimath.NewRect(b.X+20, b.Y, b.Width-20, b.Height)
	var boundsClips, colClips int
	for _, cmd := range buf.Commands() {
		if cmd.Type != render.CmdClip || cmd.Clip == nil {
			continue
		}
		switch cmd.Clip.Bounds {
		case b:
			boundsClips++
		case colView:
			colClips++
		}
	}
	if boundsClips < 1 || colClips < 2 {
		t.Errorf("clip commands: bounds=%d column-viewport=%d", boundsClips, colClips)
	}
	if got := buf.CurrentClip(); got.Width < 1e5 {
		t.Errorf("clip stack was not restored: %+v", got)
	}
}

func TestTableEnsureColumnVisiblePansTheMinimumAmount(t *testing.T) {
	_, tb, _ := scrollTable(t)
	tb.EnsureColumnVisible(5)
	if got := tb.ScrollX(); got != 220 {
		t.Errorf("showing the tail panned %.0f, want 220", got)
	}
	tb.SetScrollX(100)
	tb.EnsureColumnVisible(5)
	if got := tb.ScrollX(); got != 220 {
		t.Errorf("already-visible tail moved the view to %.0f", got)
	}
	tb.EnsureColumnVisible(0)
	if got := tb.ScrollX(); got != 0 {
		t.Errorf("showing the first column left scrollX at %.0f, want 0", got)
	}
	tb.SetColumnVisible(5, false)
	tb.SetScrollX(0)
	tb.EnsureColumnVisible(5)
	if got := tb.ScrollX(); got != 0 {
		t.Errorf("a hidden column panned the view to %.0f", got)
	}
}

func TestTableWheelAndArrowKeysPanHorizontally(t *testing.T) {
	tree, tb, _ := scrollTable(t)
	d := core.NewDispatcher(tree)

	wheel := func(e *event.Event) *event.Event {
		e.Type = event.MouseWheel
		d.Dispatch(tb.ElementID(), e)
		return e
	}
	if e := wheel(&event.Event{WheelDX: 1}); tb.ScrollX() != tableWheelStep || !e.IsStopped() {
		t.Errorf("horizontal wheel: scrollX %.0f, stopped %v", tb.ScrollX(), e.IsStopped())
	}
	if e := wheel(&event.Event{WheelDY: 1, Modifiers: event.Modifiers{Shift: true}}); tb.ScrollX() != 2*tableWheelStep || !e.IsStopped() {
		t.Errorf("shift+wheel: scrollX %.0f, stopped %v", tb.ScrollX(), e.IsStopped())
	}
	if e := wheel(&event.Event{WheelDY: 1}); tb.ScrollX() != 2*tableWheelStep || e.IsStopped() {
		t.Errorf("a vertical wheel must stay with the parent: scrollX %.0f, stopped %v",
			tb.ScrollX(), e.IsStopped())
	}

	key := func(k event.Key) *event.Event {
		e := &event.Event{Type: event.KeyDown, Key: k}
		d.Dispatch(tb.ElementID(), e)
		return e
	}
	if e := key(event.KeyArrowRight); tb.ScrollX() != 3*tableWheelStep || !e.IsStopped() {
		t.Errorf("ArrowRight: scrollX %.0f, stopped %v", tb.ScrollX(), e.IsStopped())
	}
	if e := key(event.KeyArrowLeft); tb.ScrollX() != 2*tableWheelStep || !e.IsStopped() {
		t.Errorf("ArrowLeft: scrollX %.0f, stopped %v", tb.ScrollX(), e.IsStopped())
	}
	tb.HandleWheel(-1)
	if got := tb.ScrollX(); got != tableWheelStep {
		t.Errorf("HandleWheel(-1) left scrollX at %.0f", got)
	}

	// A table without overflow does not steal Left/Right from a parent.
	fitTree, fit, _ := overflowTable(t, 0)
	setBounds(fitTree, fit, 10, 20, 520, 200)
	fd := core.NewDispatcher(fitTree)
	if fit.MaxScrollX() != 0 {
		t.Fatalf("fitting table has scroll range %.0f", fit.MaxScrollX())
	}
	e := &event.Event{Type: event.KeyDown, Key: event.KeyArrowRight}
	fd.Dispatch(fit.ElementID(), e)
	if e.IsStopped() || fit.ScrollX() != 0 {
		t.Errorf("fitting table consumed ArrowRight: stopped %v, scrollX %.0f",
			e.IsStopped(), fit.ScrollX())
	}
	// A wider viewport removes the overflow; the next draw must drop the
	// stale pan instead of leaving empty space on the right.
	tb.SetScrollX(tb.MaxScrollX())
	setBounds(tree, tb, 10, 20, 1000, 200)
	if tb.MaxScrollX() != 0 {
		t.Fatalf("wide viewport still has scroll range %.0f", tb.MaxScrollX())
	}
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	if got := tb.ScrollX(); got != 0 {
		t.Errorf("draw left a stale pan %.0f after the resize", got)
	}
	if got := tb.ColumnBounds(0).X; got != 10+20 {
		t.Errorf("first column x = %.0f after resize", got)
	}
}
