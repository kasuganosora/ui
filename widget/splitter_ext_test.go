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
