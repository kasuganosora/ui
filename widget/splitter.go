package widget

import (
	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// SplitterDirection controls the split orientation.
type SplitterDirection uint8

const (
	SplitterHorizontal SplitterDirection = iota
	SplitterVertical
)

// splitterHitPad widens the draggable strip beyond the visible 4px bar. A
// 4px target is below any reasonable pointer target size; the extra padding
// is only used for hit testing, never for painting.
const splitterHitPad float32 = 6

// splitterKeyStep is the fraction of the pane an arrow key moves the divider
// by. Shift multiplies it by 5 for coarse adjustment.
const splitterKeyStep float32 = 0.02

// Splitter divides space into two resizable panels.
type Splitter struct {
	Base
	direction  SplitterDirection
	ratio      float32 // 0-1 split position
	minRatio   float32
	maxRatio   float32
	barSize    float32
	dragging   bool
	first      Widget
	second     Widget
	resetRatio float32 // Home / double-click restores this split

	onRatioChange func(float32)
}

func NewSplitter(tree *core.Tree, cfg *Config) *Splitter {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	s := &Splitter{
		Base:       NewBase(tree, core.TypeCustom, cfg),
		ratio:      0.5,
		minRatio:   0.1,
		maxRatio:   0.9,
		barSize:    4,
		resetRatio: 0.5,
	}
	// Keyboard adjustment makes the divider reachable without a pointer, and
	// keeps the same OnRatioChange notification as dragging so hosts do not
	// need a second code path. bindArrows cannot expose Shift, so this widget
	// owns its KeyDown handler directly.
	tree.SetFocusable(s.id, true)
	tree.AddHandler(s.id, event.KeyDown, func(e *event.Event) {
		if !targetPhase(e) {
			return
		}
		if e.Key == event.KeyHome {
			if s.ResetRatio() {
				e.StopPropagation()
			}
			return
		}
		dir := 0
		switch e.Key {
		case event.KeyArrowLeft:
			if s.direction == SplitterHorizontal {
				dir = -1
			}
		case event.KeyArrowRight:
			if s.direction == SplitterHorizontal {
				dir = 1
			}
		case event.KeyArrowUp:
			if s.direction == SplitterVertical {
				dir = -1
			}
		case event.KeyArrowDown:
			if s.direction == SplitterVertical {
				dir = 1
			}
		}
		if dir == 0 {
			return
		}
		step := splitterKeyStep
		if e.Modifiers.Shift {
			step *= 5
		}
		if s.nudgeRatio(dir, step) {
			e.StopPropagation()
		}
	})
	tree.AddHandler(s.id, event.MouseDoubleClick, func(e *event.Event) {
		if !targetPhase(e) || e.Button != event.MouseButtonLeft || !s.hitsBar(e.GlobalX, e.GlobalY) {
			return
		}
		if s.ResetRatio() {
			e.StopPropagation()
		}
	})
	tree.AddHandler(s.id, event.MouseDown, func(e *event.Event) {
		// Only the bar starts a drag. Previously a click anywhere inside the
		// splitter moved the divider on the next MouseMove, which made child
		// controls unusable. Secondary buttons never drag either.
		if e.Button != event.MouseButtonLeft || !s.hitsBar(e.GlobalX, e.GlobalY) {
			return
		}
		s.dragging = true
		s.tree.SetFocused(s.id, true)
		s.tree.MarkDirty(s.id)
	})
	tree.AddHandler(s.id, event.MouseUp, func(e *event.Event) {
		if e.Button != event.MouseButtonLeft {
			return
		}
		if s.dragging {
			s.dragging = false
			s.tree.MarkDirty(s.id)
		}
	})
	tree.AddHandler(s.id, event.TouchCancel, func(e *event.Event) { s.releaseDrag() })
	tree.AddHandler(s.id, event.WindowBlur, func(e *event.Event) { s.releaseDrag() })
	tree.AddHandler(s.id, event.MouseMove, func(e *event.Event) {
		if s.dragging {
			s.updateFromMouse(e.GlobalX, e.GlobalY)
		}
	})
	return s
}

func (s *Splitter) releaseDrag() {
	if !s.dragging {
		return
	}
	s.dragging = false
	s.tree.MarkDirty(s.id)
}

// OnRatioChange registers a callback fired whenever the divider actually
// moves — both during a drag and on programmatic SetRatio. Hosts use it to
// re-layout the two panels; Splitter deliberately does not own their layout.
func (s *Splitter) OnRatioChange(fn func(float32)) { s.onRatioChange = fn }

func (s *Splitter) SetDirection(d SplitterDirection) {
	if s.direction == d {
		return
	}
	s.direction = d
	s.tree.MarkDirty(s.id)
}
func (s *Splitter) Direction() SplitterDirection { return s.direction }
func (s *Splitter) Ratio() float32               { return s.ratio }
func (s *Splitter) Dragging() bool               { return s.dragging }

// SetRatio moves the divider programmatically and notifies the host.
func (s *Splitter) SetRatio(r float32) { s.setRatio(clampF(r, s.minRatio, s.maxRatio)) }

// SetResetRatio sets the split that Home and a double-click on the bar
// restore. It does not move the divider; call ResetRatio for that.
func (s *Splitter) SetResetRatio(r float32) {
	s.resetRatio = clampF(r, s.minRatio, s.maxRatio)
}

// ResetRatio restores the configured split. It reports whether the ratio
// actually changed, so callers can decide whether to swallow the event.
func (s *Splitter) ResetRatio() bool { return s.setRatio(s.resetRatio) }

// ResetRatioValue is the split restored by ResetRatio.
func (s *Splitter) ResetRatioValue() float32 { return s.resetRatio }

// NudgeRatio moves the divider by one keyboard step in the given direction.
// It is also the programmatic equivalent of an arrow key press.
func (s *Splitter) NudgeRatio(dir int) bool { return s.nudgeRatio(dir, splitterKeyStep) }

func (s *Splitter) nudgeRatio(dir int, step float32) bool {
	if dir == 0 {
		return false
	}
	if dir < 0 {
		dir = -1
	} else {
		dir = 1
	}
	return s.setRatio(s.ratio + float32(dir)*step)
}

// setRatio reports whether a change was applied. A no-op must not fire
// OnRatioChange or mark the tree dirty.
func (s *Splitter) setRatio(r float32) bool {
	r = clampF(r, s.minRatio, s.maxRatio)
	if r == s.ratio {
		return false
	}
	s.ratio = r
	s.tree.MarkDirty(s.id)
	if s.onRatioChange != nil {
		s.onRatioChange(r)
	}
	return true
}

func (s *Splitter) SetMinRatio(r float32) {
	// Reject an inverted interval: Ratio() must always lie in [min,max].
	// Letting min win silently produced a ratio above maxRatio.
	if r > s.maxRatio {
		r = s.maxRatio
	}
	s.minRatio = r
	s.setRatio(s.ratio)
}

func (s *Splitter) SetMaxRatio(r float32) {
	if r < s.minRatio {
		r = s.minRatio
	}
	s.maxRatio = r
	s.setRatio(s.ratio)
}

// SetFirst / SetSecond also attach the widget to the tree. Previously the
// fields were only used by Draw, so the children were absent from hit testing
// and from any layout pass.
func (s *Splitter) SetFirst(w Widget) {
	if s.first == w {
		return
	}
	// The panel may be unset on the very first call; RemoveChild dereferences
	// its argument, so only detach a panel that actually exists.
	if s.first != nil {
		s.Base.RemoveChild(s.first)
	}
	s.first = w
	s.attach(w)
	s.tree.MarkDirty(s.id)
}

func (s *Splitter) SetSecond(w Widget) {
	if s.second == w {
		return
	}
	if s.second != nil {
		s.Base.RemoveChild(s.second)
	}
	s.second = w
	s.attach(w)
	s.tree.MarkDirty(s.id)
}

func (s *Splitter) First() Widget  { return s.first }
func (s *Splitter) Second() Widget { return s.second }

func (s *Splitter) attach(w Widget) {
	if w == nil {
		return
	}
	for _, c := range s.Base.children {
		if c.ElementID() == w.ElementID() {
			return
		}
	}
	s.Base.AppendChild(w)
}

// barPosition returns the center of the divider along the split axis.
func (s *Splitter) barPosition() float32 {
	b := s.Bounds()
	if s.direction == SplitterHorizontal {
		return b.X + b.Width*s.ratio
	}
	return b.Y + b.Height*s.ratio
}

func (s *Splitter) hitsBar(mx, my float32) bool {
	b := s.Bounds()
	if b.IsEmpty() {
		return false
	}
	pos := s.barPosition()
	half := s.barSize/2 + splitterHitPad
	if s.direction == SplitterHorizontal {
		return mx >= pos-half && mx <= pos+half && my >= b.Y && my <= b.Y+b.Height
	}
	return my >= pos-half && my <= pos+half && mx >= b.X && mx <= b.X+b.Width
}

// ChildBounds returns the two panel rectangles for the current ratio. Hosts
// that lay out absolutely can set these on the child widgets directly.
func (s *Splitter) ChildBounds() (uimath.Rect, uimath.Rect) {
	b := s.Bounds()
	if s.direction == SplitterHorizontal {
		x := b.X + b.Width*s.ratio
		return uimath.NewRect(b.X, b.Y, x-b.X, b.Height),
			uimath.NewRect(x, b.Y, b.X+b.Width-x, b.Height)
	}
	y := b.Y + b.Height*s.ratio
	return uimath.NewRect(b.X, b.Y, b.Width, y-b.Y),
		uimath.NewRect(b.X, y, b.Width, b.Y+b.Height-y)
}

// ApplyChildBounds writes the two panel rectangles into the tree layout. It is
// opt-in: CSS/HTML documents own their own layout and must not be overridden
// on every frame.
func (s *Splitter) ApplyChildBounds() {
	a, b := s.ChildBounds()
	for i, w := range s.panels() {
		if w == nil {
			continue
		}
		r := a
		if i == 1 {
			r = b
		}
		s.tree.SetLayout(w.ElementID(), core.LayoutResult{Bounds: r})
	}
	s.tree.MarkDirty(s.id)
}

// panels prefers the explicitly assigned widgets and falls back to the first
// two appended children, which is how HTML <splitter> wires its content.
func (s *Splitter) panels() [2]Widget {
	var out [2]Widget
	out[0], out[1] = s.first, s.second
	k := 0
	if out[0] != nil {
		k++
	}
	if out[1] != nil {
		k++
	}
	for _, c := range s.Base.children {
		if k >= 2 {
			break
		}
		if c == out[0] || c == out[1] {
			continue
		}
		out[k] = c
		k++
	}
	return out
}

func (s *Splitter) updateFromMouse(mx, my float32) {
	bounds := s.Bounds()
	if bounds.IsEmpty() {
		return
	}
	if s.direction == SplitterHorizontal {
		if bounds.Width <= 0 {
			return
		}
		s.setRatio((mx - bounds.X) / bounds.Width)
		return
	}
	if bounds.Height <= 0 {
		return
	}
	s.setRatio((my - bounds.Y) / bounds.Height)
}

func (s *Splitter) Draw(buf *render.CommandBuffer) {
	bounds := s.Bounds()
	if bounds.IsEmpty() {
		return
	}

	barClr := uimath.RGBA(0, 0, 0, 0.06)
	if s.dragging {
		barClr = uimath.RGBA(0, 0, 0, 0.15)
	}

	if s.direction == SplitterHorizontal {
		barX := bounds.X + bounds.Width*s.ratio - s.barSize/2
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(barX, bounds.Y, s.barSize, bounds.Height),
			FillColor: barClr,
		}, 1, 1)
	} else {
		barY := bounds.Y + bounds.Height*s.ratio - s.barSize/2
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(bounds.X, barY, bounds.Width, s.barSize),
			FillColor: barClr,
		}, 1, 1)
	}

	// Draw every attached child once. Drawing only s.first/s.second meant an
	// HTML <splitter> (which uses AppendChild) rendered nothing but the bar.
	s.DrawChildren(buf)
}

func clampF(v, min, max float32) float32 {
	if max < min {
		max = min
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
