package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
)

// These cases came out of the cross-project review. Each one reproduced a real
// failure before the fix; they now guard the corrected behaviour rather than
// just documenting the diagnosis.

// Without a RowKey column, identity falls back to row content. Reordering the
// data must keep the highlight on the same logical row.
func TestReviewTableIndexFallbackFollowsContent(t *testing.T) {
	tree := newTestTree()
	tbl := NewTable(tree, []TableColumn{{Title: "序号"}, {Title: "名称"}}, DefaultConfig())
	setBounds(tree, tbl, 0, 0, 400, 300)
	tbl.SetRows([][]string{{"1", "a"}, {"2", "b"}, {"3", "c"}})
	tbl.SetSelectionEnabled(true)
	tbl.SetSelectedRows([]int{1}) // "b"
	tbl.SetRows([][]string{{"2", "b"}, {"1", "a"}, {"3", "c"}})
	if got := tbl.SelectedRows(); len(got) != 1 || got[0] != 0 {
		t.Errorf("selection should follow \"b\" to row 0, got %v", got)
	}
}

// ClearSelection must also drop the Shift-range anchor.
func TestReviewClearSelectionResetsAnchor(t *testing.T) {
	tree := newTestTree()
	tbl := NewTable(tree, []TableColumn{{Title: "序号"}}, DefaultConfig())
	setBounds(tree, tbl, 0, 0, 400, 300)
	tbl.SetRows([][]string{{"1"}, {"2"}, {"3"}})
	tbl.SetSelectionEnabled(true)
	tbl.SetSelectedRows([]int{2})
	tbl.ClearSelection()
	core.NewDispatcher(tree).Dispatch(tbl.ElementID(), &event.Event{
		Type: event.MouseClick, GlobalX: 10, GlobalY: 72,
		Modifiers: event.Modifiers{Shift: true},
	})
	if got := tbl.SelectedRows(); len(got) != 1 || got[0] != 0 {
		t.Errorf("Shift+click after ClearSelection selected %v, want [0]", got)
	}
}

// Changing the case policy must rebuild the find cache.
func TestReviewSetCaseSensitiveRebuildsFind(t *testing.T) {
	tree := newTestTree()
	pv := NewPlainTextView(tree, DefaultConfig())
	setBounds(tree, pv, 0, 0, 400, 300)
	pv.SetText("GET get Get")
	if n := pv.Find("get"); n != 3 {
		t.Fatalf("case-insensitive Find = %d, want 3", n)
	}
	pv.SetCaseSensitive(true)
	if n := pv.MatchCount(); n != 1 {
		t.Errorf("MatchCount after SetCaseSensitive(true) = %d, want 1", n)
	}
}

// An inverted [min,max] must not let Ratio exceed maxRatio.
func TestReviewSplitterInvertedRatioBounds(t *testing.T) {
	s := NewSplitter(newTestTree(), DefaultConfig())
	s.SetMaxRatio(0.6)
	s.SetMinRatio(0.65)
	if s.Ratio() > 0.6 {
		t.Errorf("Ratio()=%v exceeds maxRatio=0.6", s.Ratio())
	}
}

// Replacing a Splitter panel must not leave the old one attached.
func TestReviewSplitterReplacementDetachesOldPanel(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	s := NewSplitter(tree, cfg)
	setBounds(tree, s, 0, 0, 400, 300)
	a := NewText(tree, "A", cfg)
	b := NewText(tree, "B", cfg)
	s.SetFirst(a)
	s.SetFirst(b)
	if len(s.Base.children) != 1 || s.Second() != nil {
		t.Errorf("old panel still attached: children=%d second=%v", len(s.Base.children), s.Second())
	}
}

// RemoveChild dereferences its argument once children exist, so setting a
// panel that was never set must not pass a nil Widget into it. This path
// panicked in TestSplitterWidgetFull when SetSecond was the first setter.
func TestReviewSplitterFirstAssignmentIsNilSafe(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	s := NewSplitter(tree, cfg)
	setBounds(tree, s, 0, 0, 400, 300)
	b := NewText(tree, "B", cfg)
	s.SetSecond(b) // no first panel yet
	if s.Second() != b || len(s.Base.children) != 1 {
		t.Fatalf("first SetSecond failed: second=%v children=%d", s.Second(), len(s.Base.children))
	}
	a := NewText(tree, "A", cfg)
	s.SetFirst(a) // children is now non-empty and first is still nil
	if s.First() != a || len(s.Base.children) != 2 {
		t.Fatalf("first SetFirst failed: first=%v children=%d", s.First(), len(s.Base.children))
	}
	b2 := NewText(tree, "B2", cfg)
	s.SetSecond(b2)
	if s.Second() != b2 || len(s.Base.children) != 2 {
		t.Errorf("replacement left stale panel: children=%d", len(s.Base.children))
	}
}

// Getters must not hand out the table's own slices; a caller mutating them
// used to silently rewrite the rendered data.
func TestReviewTableGettersReturnDetachedCopies(t *testing.T) {
	tree := newTestTree()
	cols := []TableColumn{{Title: "A"}, {Title: "B"}}
	tbl := NewTable(tree, cols, DefaultConfig())
	cols[0].Title = "MUTATED"
	if got := tbl.Columns(); len(got) != 2 || got[0].Title != "A" {
		t.Errorf("Columns() aliases the caller's slice: %v", got)
	}
	rows := [][]string{{"1", "a"}, {"2", "b"}}
	tbl.SetRows(rows)
	rows[0][0] = "MUTATED"
	if got := tbl.Rows(); got[0][0] != "1" {
		t.Errorf("Rows() aliases the caller's slice: %v", got)
	}
	got := tbl.Rows()
	got[1][1] = "MUTATED"
	if again := tbl.Rows(); again[1][1] != "b" {
		t.Errorf("Rows() aliases the table's own slice: %v", again)
	}
}

// Adding/clearing items must resize the hit rectangle, and Hide must clear
// the layout bounds even when the menu was never shown.
func TestReviewContextMenuBoundsFollowItemsAndHide(t *testing.T) {
	tree := newTestTree()
	cm := NewContextMenu(tree, DefaultConfig())
	cm.Show(20, 30)
	empty := cm.MenuRect().Height
	cm.AddItem(ContextMenuItem{Label: "one"})
	if cm.MenuRect().Height <= empty {
		t.Errorf("AddItem did not grow the menu: %v -> %v", empty, cm.MenuRect().Height)
	}
	cm.ClearItems()
	if cm.MenuRect().Height != empty {
		t.Errorf("ClearItems left stale bounds: %v, want %v", cm.MenuRect().Height, empty)
	}
	cm.Hide()
	if cm.visible {
		t.Error("Hide() left the menu visible")
	}
	if node := tree.Get(cm.ElementID()); node != nil && !node.Layout().Bounds.IsEmpty() {
		t.Errorf("Hide() left hit-testing bounds behind: %+v", node.Layout().Bounds)
	}
}
