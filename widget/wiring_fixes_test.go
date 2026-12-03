package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	"github.com/kasuganosora/ui/render"
)

func paintDirty(tree *core.Tree, id core.ElementID) bool {
	e := tree.Get(id)
	return e != nil && e.IsDirty(core.DirtyPaint)
}

func TestContextMenuMouseActivation(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	cm := NewContextMenu(tree, cfg)
	clicked := []string{}
	cm.AddItem(ContextMenuItem{Label: "Copy URL", OnClick: func() { clicked = append(clicked, "url") }})
	cm.AddItem(ContextMenuItem{Label: "Disabled", Disabled: true, OnClick: func() { clicked = append(clicked, "bad") }})
	cm.AddDivider()
	cm.AddItem(ContextMenuItem{Label: "Replay", OnClick: func() { clicked = append(clicked, "replay") }})
	cm.SetWidth(200)
	cm.Show(40, 50)

	rect := cm.MenuRect()
	if rect.X != 40 || rect.Y != 50 || rect.Width != 200 {
		t.Fatalf("menu rect %+v", rect)
	}
	if got := tree.Get(cm.ElementID()).Layout().Bounds; got != rect {
		t.Fatalf("hit bounds %+v, want %+v", got, rect)
	}
	// First item centre: y = 50 + SpaceXS + 16.
	y := rect.Y + cfg.SpaceXS + menuItemH/2
	core.NewDispatcher(tree).Dispatch(cm.ElementID(), &event.Event{
		Type: event.MouseClick, Button: event.MouseButtonLeft, GlobalX: 60, GlobalY: y,
	})
	if len(clicked) != 1 || clicked[0] != "url" {
		t.Fatalf("first click %v", clicked)
	}
	if cm.IsVisible() {
		t.Fatal("activating an item did not hide the menu")
	}
	if got := tree.Get(cm.ElementID()).Layout().Bounds; got.Width != 0 {
		t.Fatalf("hidden menu still intercepts clicks: %+v", got)
	}

	cm.Show(40, 50)
	// Divider and disabled rows must not activate anything.
	disabledY := rect.Y + cfg.SpaceXS + menuItemH + menuItemH/2
	divY := rect.Y + cfg.SpaceXS + menuItemH*2 + menuDivH/2
	for _, y := range []float32{disabledY, divY, rect.Y + rect.Height + 10} {
		core.NewDispatcher(tree).Dispatch(cm.ElementID(), &event.Event{
			Type: event.MouseClick, Button: event.MouseButtonLeft, GlobalX: 60, GlobalY: y,
		})
	}
	if len(clicked) != 1 {
		t.Fatalf("disabled/divider/outside clicks activated %v", clicked)
	}

	// Hover feedback is visible as a distinct overlay fill.
	cm.Show(40, 50)
	core.NewDispatcher(tree).Dispatch(cm.ElementID(), &event.Event{
		Type: event.MouseMove, GlobalX: 60,
		GlobalY: rect.Y + cfg.SpaceXS + menuItemH/2,
	})
	hoverClr := cfg.HoverColor.WithAlpha(0.12)
	buf := render.NewCommandBuffer()
	cm.Draw(buf)
	found := 0
	for _, cmd := range buf.Overlays() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == hoverClr {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("hover highlight overlays %d, want 1", found)
	}
}

func TestNotificationAndTabsSettersRepaint(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	n := NewNotification(tree, "title", "content", cfg)
	n.Close()
	id := n.ElementID()

	check := func(name string, act func()) {
		tree.ClearDirty(id, core.DirtyPaint)
		act()
		if !paintDirty(tree, id) {
			t.Errorf("%s did not mark the toast dirty", name)
		}
	}
	check("SetTitle", func() { n.SetTitle("new") })
	check("SetContent", func() { n.SetContent("new") })
	check("SetTheme", func() { n.SetTheme(NotificationThemeSuccess) })
	check("SetPosition", func() { n.SetPosition(10, 20) })
	check("SetWidth", func() { n.SetWidth(280) })
	check("Show", func() { n.Show() })
	check("Close", func() { n.Close() })
	if n.Width() != 280 {
		t.Fatalf("width %v", n.Width())
	}

	tabs := NewTabs(tree, []TabPanel{
		{Value: "a", Label: "AAA"}, {Value: "b", Label: "BBB"},
	}, cfg)
	tid := tabs.ElementID()
	tree.ClearDirty(tid, core.DirtyPaint)
	tabs.SetValue("b")
	if !paintDirty(tree, tid) || tabs.Value() != "b" {
		t.Fatal("Tabs.SetValue did not repaint or set the value")
	}
	tree.ClearDirty(tid, core.DirtyPaint)
	tabs.SetValue("b")
	if paintDirty(tree, tid) {
		t.Fatal("a no-op SetValue caused a repaint")
	}
}

// --- Tree multi-selection -------------------------------------------------

func newMultiTree(t *testing.T) (*Tree, *core.Tree, []*TreeNode) {
	t.Helper()
	tree := newTestTree()
	tr := NewTree(tree, DefaultConfig())
	tr.SetItemHeight(28)
	setBounds(tree, tr, 0, 0, 300, 300)
	a := &TreeNode{Key: "a", Label: "A"}
	b := &TreeNode{Key: "b", Label: "B"}
	c := &TreeNode{Key: "c", Label: "C"}
	d := &TreeNode{Key: "d", Label: "D"}
	tr.SetRoots([]*TreeNode{a, b, c, d})
	tr.SetMultiSelect(true)
	return tr, tree, []*TreeNode{a, b, c, d}
}

func treeClick(tree *core.Tree, tr *Tree, y float32, mods event.Modifiers) {
	core.NewDispatcher(tree).Dispatch(tr.ElementID(), &event.Event{
		Type: event.MouseClick, Button: event.MouseButtonLeft,
		GlobalX: 120, GlobalY: y, Modifiers: mods,
	})
}

func sameStrings(a, b []string) bool {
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

func TestTreeCtrlShiftClickSelection(t *testing.T) {
	tr, tree, nodes := newMultiTree(t)
	var reports [][]string
	tr.OnSelectionChange(func(keys []string) { reports = append(reports, keys) })

	treeClick(tree, tr, 14, event.Modifiers{})           // row a
	treeClick(tree, tr, 70, event.Modifiers{Ctrl: true}) // row c
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"a", "c"}) {
		t.Fatalf("Ctrl+click selection = %v, want [a c]", got)
	}
	// Ctrl+click moves the Shift anchor to c, so a following Shift+click on d
	// selects c..d rather than a..d — the standard list-selection contract.
	treeClick(tree, tr, 98, event.Modifiers{Shift: true})
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"c", "d"}) {
		t.Errorf("Shift+click selection = %v, want [c d]", got)
	}
	for i, n := range nodes {
		want := i >= 2
		if n.Selected != want {
			t.Errorf("node %q highlight = %v, want %v", n.Key, n.Selected, want)
		}
	}
	if len(reports) != 3 {
		t.Errorf("OnSelectionChange fired %d times, want 3", len(reports))
	}

	treeClick(tree, tr, 42, event.Modifiers{Ctrl: true}) // toggle b on
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"b", "c", "d"}) {
		t.Errorf("Ctrl toggle = %v, want [b c d]", got)
	}
	treeClick(tree, tr, 14, event.Modifiers{}) // plain click collapses to one
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"a"}) {
		t.Errorf("plain click selection = %v, want [a]", got)
	}
}

func TestTreeProgrammaticSelectionAndSingleMode(t *testing.T) {
	tr, _, _ := newMultiTree(t)
	tr.SetSelectedKeys([]string{"b", "d", "missing"})
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"b", "d"}) {
		t.Fatalf("SetSelectedKeys = %v, want [b d] (unknown keys ignored)", got)
	}
	tr.SelectAll()
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("SelectAll = %v", got)
	}
	tr.ClearSelection()
	if len(tr.SelectedKeys()) != 0 {
		t.Errorf("ClearSelection left %v", tr.SelectedKeys())
	}

	tr.SetSelectedKeys([]string{"a", "b", "c"})
	tr.SetMultiSelect(false)
	if tr.MultiSelect() {
		t.Error("multi-select was not disabled")
	}
	if got := tr.SelectedKeys(); len(got) != 1 {
		t.Errorf("disabling multi-select left %v, want one key", got)
	}
}

func TestTreeKeyboardShiftRangeSelection(t *testing.T) {
	tr, tree, _ := newMultiTree(t)
	id := tr.ElementID()
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{}) // cursor 0, selects a
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{Shift: true})
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{Shift: true})
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"a", "b", "c"}) {
		t.Fatalf("Shift+ArrowDown range = %v, want [a b c]", got)
	}
	keyDown(tree, id, event.KeyEnd, event.Modifiers{})
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"d"}) {
		t.Errorf("End selection = %v, want [d]", got)
	}
	keyDown(tree, id, event.KeyA, event.Modifiers{Ctrl: true})
	if got := tr.SelectedKeys(); !sameStrings(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("Ctrl+A selection = %v", got)
	}
}

func TestTreeMouseSelectAndExpand(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	tr := NewTree(tree, cfg)
	tr.SetItemHeight(28)
	setBounds(tree, tr, 0, 0, 300, 300)
	child := &TreeNode{Key: "api/a", Label: "GET /a"}
	root := &TreeNode{Key: "api", Label: "api.example.com", Children: []*TreeNode{child}, Expanded: true}
	tr.SetRoots([]*TreeNode{root})

	var selected string
	tr.OnSelect(func(n *TreeNode) { selected = n.Key })
	click := func(x, y float32) {
		core.NewDispatcher(tree).Dispatch(tr.ElementID(), &event.Event{
			Type: event.MouseClick, Button: event.MouseButtonLeft, GlobalX: x, GlobalY: y,
		})
	}
	click(120, 42) // second row = the child
	if selected != "api/a" || tr.SelectedKey() != "api/a" {
		t.Fatalf("mouse selection %q / %q", selected, tr.SelectedKey())
	}
	if !child.Selected || root.Selected {
		t.Fatal("Selected flags not normalised")
	}
	click(8, 14) // disclosure arrow on the first row
	if root.Expanded {
		t.Fatal("arrow click did not collapse the node")
	}
	click(8, 14)
	if !root.Expanded {
		t.Fatal("arrow click did not expand the node")
	}
	click(120, 999) // outside the list
	if selected != "api/a" {
		t.Fatalf("out-of-range click changed selection to %q", selected)
	}
}

// A host that hides inactive views by zeroing their bounds must not get a
// stray L-shaped axis at the window origin. plotBounds() falls back to the
// canvas' intrinsic 320x200 when the layout is empty, so the guard in Draw is
// the only thing keeping those two dark 1px rectangles out of the frame.
func TestHiddenPlotDoesNotPaintAxes(t *testing.T) {
	tree := newTestTree()
	cfg := DefaultConfig()
	plot := NewPlot(tree, cfg)
	plot.SetBars([]float32{2, 8, 4})

	setBounds(tree, plot, 0, 0, 0, 0)
	buf := render.NewCommandBuffer()
	plot.Draw(buf)
	if n := len(buf.Commands()) + len(buf.Overlays()); n != 0 {
		t.Fatalf("hidden plot emitted %d commands; its axes would bleed over other widgets", n)
	}

	// With real bounds the axes must still be drawn — this is not a blanket
	// "never paint" change.
	setBounds(tree, plot, 0, 0, 320, 200)
	buf = render.NewCommandBuffer()
	plot.Draw(buf)
	axes := 0
	for _, list := range [][]render.Command{buf.Commands(), buf.Overlays()} {
		for _, cmd := range list {
			if cmd.Type != render.CmdRect || cmd.Rect == nil {
				continue
			}
			if cmd.Rect.FillColor == cfg.TextColor &&
				(cmd.Rect.Bounds.Width == 1 || cmd.Rect.Bounds.Height == 1) {
				axes++
			}
		}
	}
	if axes != 2 {
		t.Fatalf("visible plot painted %d axis lines, want 2", axes)
	}
}
