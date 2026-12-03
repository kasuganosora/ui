package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	"github.com/kasuganosora/ui/render"
)

func newSplitterTest(t *testing.T, dir SplitterDirection) (*Splitter, *core.Tree, *Config) {
	t.Helper()
	tree := newTestTree()
	cfg := DefaultConfig()
	s := NewSplitter(tree, cfg)
	s.SetDirection(dir)
	setBounds(tree, s, 0, 0, 400, 300)
	return s, tree, cfg
}

func splitterMouse(tree *core.Tree, id core.ElementID, typ event.Type, btn event.MouseButton, x, y float32) {
	core.NewDispatcher(tree).Dispatch(id, &event.Event{
		Type: typ, Button: btn, GlobalX: x, GlobalY: y,
	})
}

func TestSplitterOnRatioChangeDuringDrag(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterHorizontal)
	var seen []float32
	s.OnRatioChange(func(r float32) { seen = append(seen, r) })

	// The centre of a 400px horizontal split is x=200. A press far away from
	// the bar must NOT start a drag, so the following move is ignored.
	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonLeft, 20, 150)
	if s.Dragging() {
		t.Fatal("a press away from the bar started a drag")
	}
	splitterMouse(tree, s.ElementID(), event.MouseMove, event.MouseButtonLeft, 300, 150)
	if len(seen) != 0 {
		t.Fatalf("off-bar drag changed ratio: %v", seen)
	}

	// A secondary press on the bar is not a resize gesture either.
	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonRight, 200, 150)
	if s.Dragging() {
		t.Fatal("right button started a drag")
	}

	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonLeft, 200, 150)
	if !s.Dragging() {
		t.Fatal("bar press did not start a drag")
	}
	splitterMouse(tree, s.ElementID(), event.MouseMove, event.MouseButtonLeft, 300, 150)
	if s.Ratio() != 0.75 {
		t.Fatalf("drag ratio %v, want 0.75", s.Ratio())
	}
	if len(seen) != 1 || seen[0] != 0.75 {
		t.Fatalf("callbacks %v", seen)
	}
	// A repeated identical position must not spam the host.
	splitterMouse(tree, s.ElementID(), event.MouseMove, event.MouseButtonLeft, 300, 150)
	if len(seen) != 1 {
		t.Fatalf("duplicate callbacks %v", seen)
	}
	splitterMouse(tree, s.ElementID(), event.MouseUp, event.MouseButtonLeft, 300, 150)
	if s.Dragging() {
		t.Fatal("MouseUp did not release the drag")
	}

	s.SetRatio(0.4)
	if s.Ratio() != 0.4 || len(seen) != 2 || seen[1] != 0.4 {
		t.Fatalf("SetRatio ratio=%v callbacks=%v", s.Ratio(), seen)
	}
	s.SetRatio(0.4)
	if len(seen) != 2 {
		t.Fatalf("no-op SetRatio fired a callback: %v", seen)
	}
	s.SetRatio(5)
	if s.Ratio() != s.maxRatio {
		t.Fatalf("SetRatio did not clamp to max: %v", s.Ratio())
	}
}

func TestSplitterVerticalRatioAndBounds(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterVertical)
	var last float32 = -1
	s.OnRatioChange(func(r float32) { last = r })
	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonLeft, 200, 150)
	splitterMouse(tree, s.ElementID(), event.MouseMove, event.MouseButtonLeft, 200, 225)
	if s.Ratio() != 0.75 || last != 0.75 {
		t.Fatalf("vertical ratio %v callback %v", s.Ratio(), last)
	}
	a, b := s.ChildBounds()
	if a.Y != 0 || a.Height != 225 || b.Y != 225 || b.Height != 75 {
		t.Fatalf("child bounds %+v / %+v", a, b)
	}

	// Min/max changes re-clamp the live ratio and notify the host.
	s.SetMaxRatio(0.6)
	if s.Ratio() != 0.6 {
		t.Fatalf("max clamp %v", s.Ratio())
	}
	// An inverted [min,max] is rejected rather than letting min win and
	// pushing Ratio() above maxRatio.
	s.SetMinRatio(0.65)
	if s.Ratio() != 0.6 || s.minRatio != 0.6 {
		t.Fatalf("inverted min clamp %v / min=%v", s.Ratio(), s.minRatio)
	}
}

func TestSplitterAttachAndDrawHTMLChildren(t *testing.T) {
	s, tree, cfg := newSplitterTest(t, SplitterHorizontal)

	// Programmatic panels must be attached so hit testing and layout see them.
	a := NewButton(tree, "a", cfg)
	b := NewButton(tree, "b", cfg)
	s.SetFirst(a)
	s.SetSecond(b)
	if got := tree.Get(a.ElementID()).ParentID(); got != s.ElementID() {
		t.Fatalf("first parent %d, want %d", got, s.ElementID())
	}
	setBounds(tree, a, 0, 0, 100, 100)
	setBounds(tree, b, 200, 0, 100, 100)
	buf := render.NewCommandBuffer()
	s.Draw(buf)
	if buf.Len() < 3 {
		t.Fatalf("children not drawn, commands %d", buf.Len())
	}

	// HTML <splitter> uses AppendChild without SetFirst/SetSecond. Those
	// children used to be invisible: Splitter only drew its two fields.
	html := NewSplitter(tree, cfg)
	setBounds(tree, html, 0, 0, 400, 300)
	c := NewButton(tree, "child", cfg)
	html.AppendChild(c)
	setBounds(tree, c, 10, 10, 80, 30)
	buf.Reset()
	html.Draw(buf)
	if buf.Len() < 2 {
		t.Fatalf("HTML child not drawn, commands %d", buf.Len())
	}
	panels := html.panels()
	if panels[0] != c {
		t.Fatal("appended child was not resolved as a panel")
	}
	html.ApplyChildBounds()
	if got := tree.Get(c.ElementID()).Layout().Bounds.Width; got != 200 {
		t.Fatalf("applied child width %v, want 200", got)
	}
}

func TestSplitterReleasesDragOnCancel(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterHorizontal)
	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonLeft, 200, 150)
	if !s.Dragging() {
		t.Fatal("drag did not start")
	}
	core.NewDispatcher(tree).Dispatch(s.ElementID(), &event.Event{Type: event.WindowBlur})
	if s.Dragging() {
		t.Fatal("WindowBlur left the splitter dragging")
	}
	splitterMouse(tree, s.ElementID(), event.MouseDown, event.MouseButtonLeft, 200, 150)
	core.NewDispatcher(tree).Dispatch(s.ElementID(), &event.Event{Type: event.TouchCancel})
	if s.Dragging() {
		t.Fatal("TouchCancel left the splitter dragging")
	}
}

// --- keyboard adjustment and reset ---------------------------------------

// The mouse-free path is only usable if the divider is a real tab stop and
// the tree's keyboard router reaches it. Dispatching a KeyDown straight at
// the element would pass even if SetFocusable were removed, so this case
// goes through Focused()/RouteKey instead.
func TestSplitterKeyboardReachability(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterHorizontal)
	id := s.ElementID()
	if !tree.IsFocusable(id) {
		t.Fatal("splitter divider is not a tab stop; Tab cannot reach keyboard resize")
	}
	tree.SetFocused(id, true)
	if got := tree.Focused(); got != id {
		t.Fatalf("focused element = %v, want the splitter %v", got, id)
	}
	tree.RouteKey(&event.Event{Type: event.KeyDown, Key: event.KeyArrowRight})
	if got := s.Ratio(); !approxF(got, 0.52) {
		t.Fatalf("routed ArrowRight ratio = %.3f, want 0.52", got)
	}
	tree.RouteKey(&event.Event{Type: event.KeyDown, Key: event.KeyHome})
	if got := s.Ratio(); !approxF(got, 0.5) {
		t.Fatalf("routed Home ratio = %.3f, want the reset 0.5", got)
	}
}

func TestSplitterKeyboardAdjustsRatio(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterHorizontal)
	var seen []float32
	s.OnRatioChange(func(r float32) { seen = append(seen, r) })
	id := s.ElementID()

	keyDown(tree, id, event.KeyArrowRight, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.52) {
		t.Fatalf("ArrowRight ratio = %.3f, want 0.52", got)
	}
	keyDown(tree, id, event.KeyArrowRight, event.Modifiers{Shift: true})
	if got := s.Ratio(); !approxF(got, 0.62) {
		t.Fatalf("Shift+ArrowRight ratio = %.3f, want 0.62", got)
	}
	keyDown(tree, id, event.KeyArrowLeft, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.60) {
		t.Fatalf("ArrowLeft ratio = %.3f, want 0.60", got)
	}
	// The cross-axis keys belong to the child panels, not the divider.
	keyDown(tree, id, event.KeyArrowUp, event.Modifiers{})
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.60) {
		t.Errorf("vertical arrows changed a horizontal split: %.3f", got)
	}
	if len(seen) != 3 {
		t.Errorf("OnRatioChange fired %d times, want 3 (no-op keys must be silent)", len(seen))
	}

	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.5) {
		t.Errorf("Home ratio = %.3f, want reset to 0.5", got)
	}
	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if len(seen) != 4 {
		t.Errorf("a no-op reset fired OnRatioChange: %d notifications", len(seen))
	}
}

func TestSplitterVerticalKeyboardAndResetRatio(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterVertical)
	s.SetResetRatio(0.7)
	if got := s.ResetRatioValue(); !approxF(got, 0.7) {
		t.Fatalf("reset ratio = %.3f, want 0.7", got)
	}
	id := s.ElementID()
	keyDown(tree, id, event.KeyArrowRight, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.5) {
		t.Errorf("horizontal arrow changed a vertical split: %.3f", got)
	}
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.52) {
		t.Errorf("ArrowDown ratio = %.3f, want 0.52", got)
	}
	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if got := s.Ratio(); !approxF(got, 0.7) {
		t.Errorf("Home ratio = %.3f, want custom reset 0.7", got)
	}
}

func TestSplitterDoubleClickResetsRatio(t *testing.T) {
	s, tree, _ := newSplitterTest(t, SplitterHorizontal)
	s.SetRatio(0.3)
	splitterMouse(tree, s.ElementID(), event.MouseDoubleClick, event.MouseButtonLeft, 200, 150)
	// The bar is now at 0.3*400 = x=120; a double-click at x=200 is off-bar.
	if got := s.Ratio(); !approxF(got, 0.3) {
		t.Fatalf("off-bar double-click reset the split: %.3f", got)
	}
	splitterMouse(tree, s.ElementID(), event.MouseDoubleClick, event.MouseButtonLeft, 120, 150)
	if got := s.Ratio(); !approxF(got, 0.5) {
		t.Errorf("on-bar double-click ratio = %.3f, want 0.5", got)
	}
}

func approxF(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 0.0001
}
