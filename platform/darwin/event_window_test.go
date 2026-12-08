//go:build darwin

package darwin

import "testing"

func TestEventHasPointerPosition(t *testing.T) {
	skipIfNotDarwin(t)
	cases := []struct {
		name string
		typ  uint64
		want bool
	}{
		{"left down", NSEventTypeLeftMouseDown, true},
		{"left up", NSEventTypeLeftMouseUp, true},
		{"right down", NSEventTypeRightMouseDown, true},
		{"right up", NSEventTypeRightMouseUp, true},
		{"moved", NSEventTypeMouseMoved, true},
		{"dragged", NSEventTypeLeftMouseDragged, true},
		{"entered", NSEventTypeMouseEntered, true},
		{"exited", NSEventTypeMouseExited, true},
		{"scroll", NSEventTypeScrollWheel, true},
		{"other down", NSEventTypeOtherMouseDown, true},
		{"other dragged", NSEventTypeOtherMouseDragged, true},
		{"gesture", NSEventTypeGesture, true},
		{"key down", NSEventTypeKeyDown, false},
		{"key up", NSEventTypeKeyUp, false},
		{"flags", NSEventTypeFlagsChanged, false},
		{"appkit defined", NSEventTypeAppKitDefined, false},
		{"system defined", NSEventTypeSystemDefined, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := eventHasPointerPosition(tc.typ); got != tc.want {
				t.Fatalf("eventHasPointerPosition(%d) = %v, want %v", tc.typ, got, tc.want)
			}
		})
	}
}

func TestDroppedPointerEventDiagnostics(t *testing.T) {
	skipIfNotDarwin(t)
	p := &Platform{}
	if got := p.DroppedPointerEvents(); got != 0 {
		t.Fatalf("fresh platform dropped=%d, want 0", got)
	}
	// reactivateIfNeeded must be safe on a platform with no NSApplication and
	// no windows (the state used by headless/unit hosts).
	p.reactivateIfNeeded()
	p.mu.Lock()
	p.droppedPointerEvents = 7
	p.mu.Unlock()
	if got := p.DroppedPointerEvents(); got != 7 {
		t.Fatalf("dropped=%d, want 7", got)
	}
}
