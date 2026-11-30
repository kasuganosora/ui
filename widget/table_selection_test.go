package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

func newSelectionTable(t *testing.T) (*core.Tree, *Table) {
	t.Helper()
	tree := core.NewTree()
	tb := NewTable(tree, []TableColumn{
		{Title: "ID", ColKey: "id", Width: 80},
		{Title: "Name", ColKey: "name", Width: 120, Sorter: true},
	}, nil)
	tb.SetRows([][]string{
		{"a", "zulu"}, {"b", "alpha"}, {"c", "mike"}, {"d", "bravo"}, {"e", "yankee"},
	})
	bounds(tree, tb.ElementID(), 0, 0, 200, 400)
	return tree, tb
}

func dispatchMouse(tree *core.Tree, id core.ElementID, typ event.Type, btn event.MouseButton, x, y float32, mods event.Modifiers) {
	core.NewDispatcher(tree).Dispatch(id, &event.Event{
		Type: typ, Button: btn, GlobalX: x, GlobalY: y, Modifiers: mods,
	})
}

func rowY(tb *Table, row int) float32 {
	return tb.Bounds().Y + tb.headerH + float32(row)*tb.rowHeight + 1
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func primaryRects(buf *render.CommandBuffer, cfg *Config) int {
	n := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type != render.CmdRect || cmd.Rect == nil {
			continue
		}
		if cmd.Rect.FillColor == cfg.PrimaryColor {
			n++
		}
	}
	return n
}

func TestTableSelectionDisabledByDefault(t *testing.T) {
	tree, tb := newSelectionTable(t)
	if tb.SelectionEnabled() {
		t.Fatal("selection must be opt-in so existing click-only tables stay unchanged")
	}
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 2), event.Modifiers{})
	if got := tb.SelectedRows(); len(got) != 0 {
		t.Fatalf("unexpected selection %v", got)
	}
	cfg := tb.config
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	if primaryRects(buf, cfg) != 0 {
		t.Fatal("no row should be highlighted")
	}
}

func TestTableSelectionClickToggleRangeAndClear(t *testing.T) {
	tree, tb := newSelectionTable(t)
	tb.SetSelectionEnabled(true)
	var changes [][]int
	tb.OnSelectionChange(func(rows []int) {
		changes = append(changes, append([]int(nil), rows...))
	})

	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 1), event.Modifiers{})
	if got := tb.SelectedRows(); !sameInts(got, []int{1}) {
		t.Fatalf("plain click selection %v", got)
	}

	// Cmd (Super) toggles a second row without dropping the first.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 3), event.Modifiers{Super: true})
	if got := tb.SelectedRows(); !sameInts(got, []int{1, 3}) {
		t.Fatalf("cmd toggle selection %v", got)
	}
	// Ctrl toggles the same row off.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 3), event.Modifiers{Ctrl: true})
	if got := tb.SelectedRows(); !sameInts(got, []int{1}) {
		t.Fatalf("ctrl toggle selection %v", got)
	}

	// Shift extends from the last anchor (row 3) to row 0.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 0), event.Modifiers{Shift: true})
	if got := tb.SelectedRows(); !sameInts(got, []int{0, 1, 2, 3}) {
		t.Fatalf("shift range selection %v", got)
	}

	tb.ClearSelection()
	if got := tb.SelectedRows(); got != nil {
		t.Fatalf("clear left %v", got)
	}
	tb.ClearSelection() // idempotent: no duplicate callback
	if len(changes) != 5 {
		t.Fatalf("selection callbacks %d, want 5", len(changes))
	}
}

func TestTableSelectionSingleModeIgnoresModifiers(t *testing.T) {
	tree, tb := newSelectionTable(t)
	tb.SetSelectionEnabled(true)
	tb.SetMultiSelect(false)
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 0), event.Modifiers{})
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 4), event.Modifiers{Ctrl: true})
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 10, rowY(tb, 2), event.Modifiers{Shift: true})
	if got := tb.SelectedRows(); !sameInts(got, []int{2}) {
		t.Fatalf("single-select mode produced %v", got)
	}
}

func TestTableSelectionFollowsRecordThroughSortAndRebuild(t *testing.T) {
	tree, tb := newSelectionTable(t)
	tb.SetSelectedRows([]int{1}) // record "b"
	if !tb.isSelected(1) {
		t.Fatal("programmatic selection not applied")
	}
	// Sort by the Name column; record "b" (alpha) moves to index 0.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 100, 10, event.Modifiers{})
	if tb.Rows()[0][0] != "b" {
		t.Fatalf("sort did not move the record: %v", tb.Rows())
	}
	if got := tb.SelectedRows(); !sameInts(got, []int{0}) {
		t.Fatalf("selection did not follow the record: %v", got)
	}
	// A rebuilt data set keeps the record and drops vanished identities.
	tb.SetRows([][]string{{"a", "zulu"}, {"b", "alpha"}, {"c", "mike"}})
	if got := tb.SelectedRows(); !sameInts(got, []int{1}) {
		t.Fatalf("selection after rebuild %v", got)
	}
	tb.SetRows([][]string{{"x", "one"}})
	if got := tb.SelectedRows(); len(got) != 0 {
		t.Fatalf("stale identity survived: %v", got)
	}
}

func TestTableSelectionHighlightIsPainted(t *testing.T) {
	_, tb := newSelectionTable(t)
	cfg := tb.config
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	if primaryRects(buf, cfg) != 0 {
		t.Fatal("unselected table painted a primary accent")
	}
	tb.SetSelectedRows([]int{0, 2})
	buf.Reset()
	tb.Draw(buf)
	if n := primaryRects(buf, cfg); n != 2 {
		t.Fatalf("accent bars %d, want 2", n)
	}
	tinted := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil &&
			cmd.Rect.FillColor == cfg.PrimaryColor.WithAlpha(0.16) {
			tinted++
		}
	}
	if tinted != 2 {
		t.Fatalf("selection tints %d, want 2", tinted)
	}
}

func TestTableRowContextMenu(t *testing.T) {
	tree, tb := newSelectionTable(t)
	tb.SetSelectionEnabled(true)
	clicks := 0
	tb.OnRowClick(func(RowEventContext) { clicks++ })
	var got RowEventContext
	calls := 0
	tb.OnRowContextMenu(func(ctx RowEventContext) { got, calls = ctx, calls+1 })

	x, y := float32(100), rowY(tb, 3)
	dispatchMouse(tree, tb.ElementID(), event.MouseDown, event.MouseButtonRight, x, y, event.Modifiers{Ctrl: true})
	if calls != 1 {
		t.Fatalf("context menu callbacks %d", calls)
	}
	if got.RowIndex != 3 || got.ColIndex != 1 || got.GlobalX != x || got.GlobalY != y {
		t.Fatalf("context %+v", got)
	}
	if clicks != 0 {
		t.Fatal("a right press must not fire OnRowClick")
	}
	if sel := tb.SelectedRows(); !sameInts(sel, []int{3}) {
		t.Fatalf("right press should target the row, got %v", sel)
	}

	// A primary press is not a context menu.
	dispatchMouse(tree, tb.ElementID(), event.MouseDown, event.MouseButtonLeft, x, y, event.Modifiers{})
	if calls != 1 {
		t.Fatal("left press opened a context menu")
	}
	// Header and empty space do not open a row menu.
	dispatchMouse(tree, tb.ElementID(), event.MouseDown, event.MouseButtonRight, 10, 5, event.Modifiers{})
	dispatchMouse(tree, tb.ElementID(), event.MouseDown, event.MouseButtonRight, 10, 399, event.Modifiers{})
	if calls != 1 {
		t.Fatalf("header/empty area opened a menu (%d calls)", calls)
	}
}

func TestTableThemeSurfaceIsDerived(t *testing.T) {
	_, tb := newSelectionTable(t)
	cfg := tb.config
	cfg.BgColor = uimath.ColorHex("#101010")
	cfg.TextColor = uimath.ColorWhite
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	want := cfg.BgColor.Lerp(cfg.TextColor, 0.05)
	want.A = 1
	found := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == want {
			found++
		}
	}
	if found == 0 {
		t.Fatal("header/stripe surface ignored the theme")
	}
}
