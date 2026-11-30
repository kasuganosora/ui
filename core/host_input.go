package core

import "github.com/kasuganosora/ui/event"

// HostInput is the pointer and key routing shared by the app, embedded,
// headless, and Godot hosts. It owns pointer capture so a drag can leave
// the widget that received the press, and it sends keys through RouteKey.
type HostInput struct {
	Tree    *Tree
	pressed eventTarget
	hover   ElementID
}

type eventTarget = ElementID

// Handle routes one host event.
//
// Click contract: a MouseDown and MouseUp on the same target synthesize
// exactly one MouseClick. A MouseUp on a different target synthesizes
// none. An explicit MouseClick is always delivered on its own, including
// one that arrives in a later frame or on another target. Producers that
// already send Down and Up must not also send Click; Godot's
// InjectMouseClick follows that rule. TouchCancel and WindowBlur release
// capture with a MouseUp and no click. A press that does not land on a
// focusable element clears focus, except when the press is inside the
// element that already has focus so an input keeps IME.
func (h *HostInput) Handle(evt *event.Event) {
	if h == nil || h.Tree == nil || evt == nil {
		return
	}
	if evt.Type.IsKeyboard() || evt.Type.IsIME() {
		h.Tree.RouteKey(evt)
		return
	}
	if evt.Type == event.TouchCancel || evt.Type == event.WindowBlur {
		h.releaseCapture()
		return
	}
	if evt.Type.IsMouse() {
		h.pointer(evt)
	}
}

func (h *HostInput) pointer(evt *event.Event) {
	hit := h.Tree.HitTest(evt.GlobalX, evt.GlobalY)
	d := NewDispatcher(h.Tree)
	switch evt.Type {
	case event.MouseMove:
		h.moveHover(hit)
		target := hit
		if h.pressed != InvalidElementID {
			target = h.pressed
		}
		if target != InvalidElementID {
			d.Dispatch(target, evt)
		}
	case event.MouseDown:
		h.acquireFocus(hit)
		if hit != InvalidElementID {
			d.Dispatch(hit, evt)
			// Only the primary button starts the click gesture. A secondary
			// press must reach handlers (context menus, etc.) without claiming
			// pointer capture, publishing a pressed highlight, or producing a
			// synthetic MouseClick on release.
			if evt.Button == event.MouseButtonLeft {
				h.pressed = hit
				// §1: publish the press on pointer-down so every renderer can
				// respond immediately, before the synthesized click on release.
				h.Tree.SetPressed(h.Tree.InteractiveTarget(hit))
			}
		}
	case event.MouseUp:
		target := hit
		if evt.Button == event.MouseButtonLeft && h.pressed != InvalidElementID {
			// Only a primary release belongs to the captured gesture. A
			// secondary release must go to whatever is under the pointer,
			// not to the element still holding the left-button capture.
			target = h.pressed
		}
		if target != InvalidElementID {
			d.Dispatch(target, evt)
		}
		if evt.Button != event.MouseButtonLeft {
			// Keep any in-flight primary gesture alive; a right release is
			// neither a click nor a cancellation of a left drag.
			break
		}
		if h.pressed != InvalidElementID && h.pressed == hit {
			click := *evt
			click.Type = event.MouseClick
			click.Phase = 0
			d.Dispatch(target, &click)
		}
		h.pressed = InvalidElementID
		h.Tree.SetPressed(InvalidElementID)
	case event.MouseClick:
		h.acquireFocus(hit)
		if hit != InvalidElementID {
			d.Dispatch(hit, evt)
		}
	case event.MouseWheel:
		target := hit
		if h.pressed != InvalidElementID {
			target = h.pressed
		}
		if target != InvalidElementID {
			d.Dispatch(target, evt)
		}
	}
}

func (h *HostInput) moveHover(hit ElementID) {
	if hit == h.hover {
		return
	}
	d := NewDispatcher(h.Tree)
	if h.hover != InvalidElementID {
		h.Tree.SetHovered(h.hover, false)
		d.Dispatch(h.hover, &event.Event{Type: event.MouseLeave})
	}
	if hit != InvalidElementID {
		h.Tree.SetHovered(hit, true)
		d.Dispatch(hit, &event.Event{Type: event.MouseEnter})
	}
	h.hover = hit
}

func (h *HostInput) releaseCapture() {
	if h.pressed != InvalidElementID {
		NewDispatcher(h.Tree).Dispatch(h.pressed, &event.Event{Type: event.MouseUp})
	}
	h.pressed = InvalidElementID
	h.Tree.SetPressed(InvalidElementID)
}

func (h *HostInput) acquireFocus(hit ElementID) {
	for id := hit; id != InvalidElementID; {
		elem := h.Tree.Get(id)
		if elem == nil {
			return
		}
		if dismiss, _ := elem.properties["dismiss"].(bool); dismiss {
			return
		}
		if elem.focusable && h.Tree.ChainAllows(id) {
			h.Tree.SetFocused(id, true)
			return
		}
		id = elem.parent
	}
	focused := h.Tree.Focused()
	if focused != InvalidElementID && h.Tree.InScope(hit, focused) {
		return
	}
	h.Tree.ClearFocus()
}
