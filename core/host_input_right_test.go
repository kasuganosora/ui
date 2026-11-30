package core

import (
	"testing"

	"github.com/kasuganosora/ui/event"
)

// A secondary-button press must reach handlers (context menus) without being
// mistaken for the primary click gesture: no press highlight, no pointer
// capture, and no synthesized MouseClick on release.
func TestHostInputRightButtonIsNotAClick(t *testing.T) {
	tree, id, clicks := newPressFixture()
	downs, ups := 0, 0
	tree.AddHandler(id, event.MouseDown, func(e *event.Event) {
		if e.Button == event.MouseButtonRight {
			downs++
		}
	})
	tree.AddHandler(id, event.MouseUp, func(e *event.Event) {
		if e.Button == event.MouseButtonRight {
			ups++
		}
	})
	h := HostInput{Tree: tree}

	rightDown := &event.Event{Type: event.MouseDown, Button: event.MouseButtonRight, GlobalX: 10, GlobalY: 10}
	rightUp := &event.Event{Type: event.MouseUp, Button: event.MouseButtonRight, GlobalX: 10, GlobalY: 10}
	h.Handle(rightDown)
	if downs != 1 {
		t.Fatalf("right press not delivered (%d)", downs)
	}
	if tree.Pressed() != InvalidElementID {
		t.Fatalf("right press published a highlight: %d", tree.Pressed())
	}
	h.Handle(rightUp)
	if ups != 1 {
		t.Fatalf("right release not delivered (%d)", ups)
	}
	if *clicks != 0 {
		t.Fatalf("right click synthesized %d primary clicks", *clicks)
	}

	// The ordinary left gesture still works on the same host.
	h.Handle(downAt(10, 10))
	h.Handle(upAt(10, 10))
	if *clicks != 1 {
		t.Fatalf("left clicks %d, want 1", *clicks)
	}
}

func TestHostInputRightReleaseDoesNotCancelLeftDrag(t *testing.T) {
	tree, id, clicks := newPressFixture()
	h := HostInput{Tree: tree}

	h.Handle(downAt(10, 10))
	if tree.Pressed() != id {
		t.Fatal("left press missing")
	}
	// A secondary release during an active drag must not clear capture.
	h.Handle(&event.Event{Type: event.MouseUp, Button: event.MouseButtonRight, GlobalX: 10, GlobalY: 10})
	if tree.Pressed() != id {
		t.Fatal("right release cancelled the primary capture")
	}
	if *clicks != 0 {
		t.Fatal("right release synthesized a click")
	}
	h.Handle(upAt(10, 10))
	if *clicks != 1 {
		t.Fatalf("left clicks %d, want 1", *clicks)
	}
	if tree.Pressed() != InvalidElementID {
		t.Fatal("press highlight not released")
	}
}
