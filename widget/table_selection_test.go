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

// tableTextProbe records the geometry every glyph run is emitted with. It
// implements the tracking drawer so it sees the same path as a real app.
type tableTextProbe struct {
	texts []string
	xs    []float32
	maxWs []float32
}

func (p *tableTextProbe) record(text string, x, maxW float32) {
	p.texts = append(p.texts, text)
	p.xs = append(p.xs, x)
	p.maxWs = append(p.maxWs, maxW)
}

func (p *tableTextProbe) DrawText(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, _ uimath.Color, _ float32) {
	p.record(text, x, maxWidth)
}
func (p *tableTextProbe) DrawTextZ(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, _ uimath.Color, _ float32, _ int32) {
	p.record(text, x, maxWidth)
}
func (p *tableTextProbe) DrawTextTracked(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, _ uimath.Color, _ float32, _ int32, _ float32) {
	p.record(text, x, maxWidth)
}
func (p *tableTextProbe) LineHeight(size float32) float32 { return size * 1.2 }
func (p *tableTextProbe) MeasureText(text string, size float32) float32 {
	return float32(len([]rune(text))) * size * 0.55
}

func (p *tableTextProbe) find(text string) (x, maxW float32, ok bool) {
	for i, s := range p.texts {
		if s == text {
			return p.xs[i], p.maxWs[i], true
		}
	}
	return 0, 0, false
}

// A 48px fixed column used to lose 32 of its 48 pixels to the page-level
// 16px inset, leaving 16px for the content. The inset must be bounded by the
// column width; wider columns must keep their original geometry.
func TestTableCellInsetIsBoundedByColumnWidth(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	probe := &tableTextProbe{}
	cfg.TextRenderer = probe
	tb := NewTable(tree, []TableColumn{
		{Title: "#", ColKey: "id", Width: 48, Align: TableAlignCenter},
		{Title: "Host", ColKey: "host", Width: 130},
	}, cfg)
	tb.SetRows([][]string{{"12", "example.com"}})
	bounds(tree, tb.ElementID(), 0, 0, 178, 200)

	buf := render.NewCommandBuffer()
	tb.Draw(buf)

	// The text box reserves the caption's accumulated tracking so emitText
	// cannot draw past it. Header text uses FontSizeSm, cells use FontSize.
	for _, tc := range []struct {
		text string
		size float32
		raw  float32
	}{
		{"#", cfg.FontSizeSm, 24},
		{"12", cfg.FontSize, 24},
		{"Host", cfg.FontSizeSm, 98},
		{"example.com", cfg.FontSize, 98},
	} {
		_, maxW, ok := probe.find(tc.text)
		if !ok {
			t.Fatalf("cell %q was not emitted", tc.text)
		}
		want := tc.raw - cfg.Tracking(tc.size)*float32(len([]rune(tc.text)))
		if maxW < want-0.01 || maxW > want+0.01 {
			t.Errorf("cell %q maxWidth %.2f, want %.2f (inset + tracking reserve)", tc.text, maxW, want)
		}
	}
}

// A right-aligned label wider than its column is truncated, so its origin
// must stay inside the column instead of being computed from the untruncated
// width and spilling into the previous one.
func TestTableCellOriginStaysInsideNarrowColumn(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	probe := &tableTextProbe{}
	cfg.TextRenderer = probe
	tb := NewTable(tree, []TableColumn{
		{Title: "ID", ColKey: "id", Width: 100},
		{Title: "Size", ColKey: "size", Width: 48, Align: TableAlignRight},
	}, cfg)
	long := "12345678901234567890"
	tb.SetRows([][]string{{"a", long}})
	bounds(tree, tb.ElementID(), 0, 0, 148, 200)

	buf := render.NewCommandBuffer()
	tb.Draw(buf)

	x, maxW, ok := probe.find(long)
	if !ok {
		t.Fatal("long right-aligned cell was not emitted")
	}
	// Second column starts at x=100, inset is 48/4=12.
	if x < 112 {
		t.Errorf("right-aligned cell starts at %.1f, left of its column inset 112", x)
	}
	if maxW != 24 {
		t.Errorf("right-aligned cell maxWidth %.1f, want 24", maxW)
	}
}

// --- keyboard navigation and clipboard -----------------------------------

func newKeyboardTable(t *testing.T, rows int) (*Table, *core.Tree, *Config, *mockPlatform) {
	t.Helper()
	tree := core.NewTree()
	cfg := DefaultConfig()
	clip := &mockPlatform{}
	cfg.Platform = clip
	tb := NewTable(tree, []TableColumn{
		{Title: "ID", ColKey: "id", Width: 80},
		{Title: "Name", ColKey: "name", Width: 120},
	}, cfg)
	data := make([][]string, rows)
	for i := range data {
		data[i] = []string{string(rune('0' + i)), "row-" + string(rune('a'+i))}
	}
	tb.SetRows(data)
	bounds(tree, tb.ElementID(), 0, 0, 200, 200)
	return tb, tree, cfg, clip
}

func TestTableKeyboardNavigationAndReveal(t *testing.T) {
	tb, tree, _, _ := newKeyboardTable(t, 10)
	id := tb.ElementID()
	if tb.CursorRow() != -1 {
		t.Fatalf("cursor starts at %d, want -1", tb.CursorRow())
	}
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	if tb.CursorRow() != 1 {
		t.Fatalf("two ArrowDown gave cursor %d, want 1", tb.CursorRow())
	}
	keyDown(tree, id, event.KeyEnd, event.Modifiers{})
	if tb.CursorRow() != 9 {
		t.Errorf("End cursor = %d, want 9", tb.CursorRow())
	}
	start, end := tb.visibleSpan()
	if tb.CursorRow() < start || tb.CursorRow() >= end {
		t.Errorf("End did not reveal the cursor: visible [%d,%d), cursor 9", start, end)
	}
	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if tb.CursorRow() != 0 {
		t.Errorf("Home cursor = %d, want 0", tb.CursorRow())
	}
	start, _ = tb.visibleSpan()
	if start != 0 {
		t.Errorf("Home did not scroll back: visible start %d", start)
	}

	var got RowEventContext
	tb.OnRowClick(func(ctx RowEventContext) { got = ctx })
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	keyDown(tree, id, event.KeyEnter, event.Modifiers{})
	if got.RowIndex != 1 || !got.Keyboard {
		t.Errorf("Enter activation = %+v, want row 1 with Keyboard=true", got)
	}
}

func TestTableKeyboardSelectAllAndCopy(t *testing.T) {
	tb, tree, _, clip := newKeyboardTable(t, 3)
	tb.SetSelectionEnabled(true)
	id := tb.ElementID()

	keyDown(tree, id, event.KeyA, event.Modifiers{Ctrl: true})
	if got := tb.SelectedRows(); len(got) != 3 {
		t.Fatalf("Ctrl+A selected %v, want all 3 rows", got)
	}
	keyDown(tree, id, event.KeyC, event.Modifiers{Ctrl: true})
	want := "0\trow-a\n1\trow-b\n2\trow-c"
	if clip.clipboard != want {
		t.Errorf("copied %q, want %q", clip.clipboard, want)
	}

	tb.ClearSelection()
	tb.SetCursorRow(1)
	keyDown(tree, id, event.KeyC, event.Modifiers{Ctrl: true})
	if clip.clipboard != "1\trow-b" {
		t.Errorf("copy with empty selection = %q, want the cursor row", clip.clipboard)
	}
}

func TestTableMouseClickSyncsKeyboardCursor(t *testing.T) {
	tb, tree, _, _ := newKeyboardTable(t, 4)
	// Header is 48px, rows are 48px; y=48+48*2+1 is the third row.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 30, rowY(tb, 2), event.Modifiers{})
	if tb.CursorRow() != 2 {
		t.Fatalf("click left cursor at %d, want 2", tb.CursorRow())
	}
	// A click must also hand keyboard focus to the table. Without that, the
	// tree's RouteKey sends arrows to the previous focus owner (or the root)
	// even though cursorRow looks correct.
	if got := tree.Focused(); got != tb.ElementID() {
		t.Errorf("click left keyboard focus on %v, want the table %v", got, tb.ElementID())
	}
	if elem := tree.Get(tb.ElementID()); elem == nil || !elem.IsFocused() {
		t.Errorf("table element is not marked focused after a click")
	}
	tree.RouteKey(&event.Event{Type: event.KeyDown, Key: event.KeyArrowDown})
	if tb.CursorRow() != 3 {
		t.Errorf("routed ArrowDown after click gave %d, want 3", tb.CursorRow())
	}
}

// --- column visibility ---------------------------------------------------

// Hiding a column must not renumber the remaining ones: geometry, hit
// testing, sorting and clipboard output all have to keep addressing the
// original column indices while the hidden column disappears from the view.
func TestTableHiddenColumnKeepsOriginalIndices(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	probe := &tableTextProbe{}
	cfg.TextRenderer = probe
	clip := &mockPlatform{}
	cfg.Platform = clip
	tb := NewTable(tree, []TableColumn{
		{Title: "ID", ColKey: "id", Width: 80},
		{Title: "Host", ColKey: "host", Width: 120, Sorter: true},
		{Title: "Size", ColKey: "size", Width: 100},
	}, cfg)
	tb.SetRows([][]string{{"1", "example.com", "512"}})
	bounds(tree, tb.ElementID(), 0, 0, 300, 200)

	tb.SetColumnVisible(1, false)
	if tb.IsColumnVisible(1) || !tb.IsColumnVisible(0) || !tb.IsColumnVisible(2) {
		t.Fatalf("visibility flags wrong: %v %v %v", tb.IsColumnVisible(0), tb.IsColumnVisible(1), tb.IsColumnVisible(2))
	}
	if got := tb.VisibleColumns(); !sameInts(got, []int{0, 2}) {
		t.Fatalf("visible columns = %v, want [0 2]", got)
	}
	if widths := tb.colWidths(); widths[0] != 80 || widths[1] != 0 || widths[2] != 100 {
		t.Fatalf("widths after hiding = %v, want [80 0 100]", widths)
	}

	tb.Draw(render.NewCommandBuffer())
	if _, _, ok := probe.find("example.com"); ok {
		t.Error("hidden column's cell was still painted")
	}
	if _, _, ok := probe.find("Host"); ok {
		t.Error("hidden column's header was still painted")
	}
	x, _, ok := probe.find("Size")
	if !ok {
		t.Fatal("third column header was not painted")
	}
	if x >= 120 {
		t.Errorf("third column header x = %.1f, want it to start after the 80px first column", x)
	}

	var clicked CellEventContext
	tb.OnCellClick(func(ctx CellEventContext) { clicked = ctx })
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft, 130, rowY(tb, 0), event.Modifiers{})
	if clicked.ColIndex != 2 {
		t.Errorf("click on the visible third column reported ColIndex %d, want original index 2", clicked.ColIndex)
	}

	// A click in the space the hidden column used to occupy now belongs to
	// the third column, which is not sortable.
	tb.sortAt(100)
	if tb.sortKey != "" {
		t.Errorf("hidden column still sortable, sortKey = %q", tb.sortKey)
	}

	tb.SetSelectionEnabled(true)
	tb.SetCursorRow(0)
	if !tb.CopySelection() {
		t.Fatal("CopySelection returned false")
	}
	if clip.clipboard != "1\t512" {
		t.Errorf("clipboard = %q, want only the visible columns", clip.clipboard)
	}

	// Showing it again restores all four surfaces without rebuilding rows.
	tb.SetColumnVisible(1, true)
	if got := tb.VisibleColumns(); !sameInts(got, []int{0, 1, 2}) {
		t.Fatalf("visible columns after restore = %v, want [0 1 2]", got)
	}
	if widths := tb.colWidths(); widths[1] != 120 {
		t.Errorf("restored width = %v, want 120", widths[1])
	}
	probe.texts = nil
	tb.Draw(render.NewCommandBuffer())
	if _, _, ok := probe.find("example.com"); !ok {
		t.Error("restored column was not painted")
	}
	if !tb.CopySelection() || clip.clipboard != "1\texample.com\t512" {
		t.Errorf("clipboard after restore = %q", clip.clipboard)
	}

	// Out-of-range indices and repeated no-ops are harmless.
	tb.SetColumnVisible(9, false)
	tb.SetColumnVisible(-1, false)
	tb.SetColumnVisible(1, true)
	if got := tb.VisibleColumns(); !sameInts(got, []int{0, 1, 2}) {
		t.Errorf("invalid indices changed visible columns: %v", got)
	}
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
