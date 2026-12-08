package widget_test

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/widget"
)

func newMenuDismissHost(t *testing.T) (*core.Tree, *widget.ContextMenu, *widget.Config, *int) {
	t.Helper()
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	tree.SetLayout(tree.Root(), core.LayoutResult{Bounds: uimath.NewRect(0, 0, 800, 600)})
	clicked := 0
	m := widget.NewContextMenu(tree, cfg)
	// Hosts attach widgets to the root themselves; do the same so HitTest and
	// hitOverlay can actually see the floating menu.
	tree.AppendChild(tree.Root(), m.ElementID())
	m.SetWidth(200)
	m.AddItem(widget.ContextMenuItem{Label: "one", OnClick: func() { clicked++ }})
	m.AddItem(widget.ContextMenuItem{Label: "two", OnClick: func() { clicked++ }})
	return tree, m, cfg, &clicked
}

// A menu that can only be closed by activating an item or pressing Escape is
// a trap: clicking anywhere else leaves it on screen. Drive the real
// HostInput gesture so the assertion covers HitTest + Dispatch + handlers.
func TestContextMenuDismissesOnOutsidePress(t *testing.T) {
	tree, m, _, _ := newMenuDismissHost(t)
	m.Show(300, 200)
	h := core.HostInput{Tree: tree}
	h.Handle(&event.Event{Type: event.MouseDown, Button: event.MouseButtonLeft, GlobalX: 40, GlobalY: 520})
	if m.IsVisible() {
		rect := m.MenuRect()
		t.Fatalf("menu stayed visible after an outside press; rect=%+v", rect)
	}
}

func TestContextMenuStaysOpenOnInsidePress(t *testing.T) {
	tree, m, cfg, _ := newMenuDismissHost(t)
	m.Show(300, 200)
	r := m.MenuRect()
	h := core.HostInput{Tree: tree}
	x, y := r.X+20, r.Y+cfg.SpaceXS+8
	h.Handle(&event.Event{Type: event.MouseDown, Button: event.MouseButtonLeft, GlobalX: x, GlobalY: y})
	if !m.IsVisible() {
		t.Fatal("menu dismissed on a press inside its own rectangle")
	}
	h.Handle(&event.Event{Type: event.MouseUp, Button: event.MouseButtonLeft, GlobalX: x, GlobalY: y})
	if m.IsVisible() {
		t.Fatal("item click did not close the menu")
	}
}

// Right-clicking another row should first dismiss and then let the row's
// handler re-open the menu; the root handler must not fight the new open.
func TestContextMenuRightClickElsewhereDismisses(t *testing.T) {
	tree, m, _, _ := newMenuDismissHost(t)
	m.Show(300, 200)
	h := core.HostInput{Tree: tree}
	h.Handle(&event.Event{Type: event.MouseDown, Button: event.MouseButtonRight, GlobalX: 60, GlobalY: 60})
	if m.IsVisible() {
		t.Fatal("right-click elsewhere did not dismiss the previous menu")
	}
	m.Show(60, 60)
	if !m.IsVisible() {
		t.Fatal("menu could not be re-opened at the new position")
	}
}

func TestContextMenuDismissDoesNotActivateItem(t *testing.T) {
	tree, m, _, clicked := newMenuDismissHost(t)
	m.Show(300, 200)
	h := core.HostInput{Tree: tree}
	h.Handle(&event.Event{Type: event.MouseDown, Button: event.MouseButtonLeft, GlobalX: 40, GlobalY: 520})
	h.Handle(&event.Event{Type: event.MouseUp, Button: event.MouseButtonLeft, GlobalX: 40, GlobalY: 520})
	if *clicked != 0 {
		t.Fatalf("outside click activated %d menu items", *clicked)
	}
}

func TestContextMenuHiddenHandlerIsInert(t *testing.T) {
	tree, m, _, _ := newMenuDismissHost(t)
	h := core.HostInput{Tree: tree}
	h.Handle(&event.Event{Type: event.MouseDown, Button: event.MouseButtonLeft, GlobalX: 40, GlobalY: 520})
	if m.IsVisible() {
		t.Fatal("a never-shown menu became visible")
	}
}
