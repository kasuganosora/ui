package widget

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	"github.com/kasuganosora/ui/layout"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// hexTextZ is one above the highest fill inside HexView (selection z=1,
// caret z=2). Backends submit commands by ascending ZOrder, so glyphs must
// sit above their own highlight or the highlight hides them.
const hexTextZ int32 = 3

// maxHexHistory bounds both undo and redo stacks. Each entry is a full copy of
// the buffer, so an unbounded history on a multi-megabyte capture would be a
// memory leak rather than a convenience.
const maxHexHistory = 32

// hexSnapshot is the complete editable state before one undoable edit. Data
// alone is not enough: restoring bytes while leaving the caret on a different
// byte (or halfway through a nibble) makes the next keystroke land somewhere
// the user did not intend.
type hexSnapshot struct {
	data   []byte
	cursor int
	nibble int
	anchor int
	zone   hexZone
}

// hexZone selects which half of the row receives keyboard input. Clicking a
// hex cell or an ASCII cell switches the zone; Tab is owned by the focus
// router, so it cannot be used for this.
type hexZone uint8

const (
	zoneHex hexZone = iota
	zoneASCII
)

// HexView shows a byte buffer as an offset / hex / ASCII dump and, when
// editable, lets the user overwrite bytes with the keyboard. Only the visible
// rows are emitted, so a multi-megabyte capture stays cheap to render.
//
// It deliberately owns no file or selection policy: hosts drive it through
// SetData/Data and observe edits with OnDataChange. That keeps the widget
// reusable outside a debugger (binary templates, packet fixtures, ROMs).
type HexView struct {
	Base

	data        []byte
	bytesPerRow int
	rowH        float32
	headerH     float32
	pad         float32
	showASCII   bool
	editable    bool

	scrollY float32
	edge    ScrollEdge

	cursor  int // byte index, always clamped into [0, len(data)-1] or 0
	nibble  int // 0 = high nibble, 1 = low nibble, only in zoneHex
	anchor  int // selection anchor, -1 = no selection
	zone    hexZone
	hover   int
	focused bool // mirrored from Focus/Blur; Element().IsFocused() needs a tree

	undo []hexSnapshot
	redo []hexSnapshot

	// openNibbleByte is the byte whose high nibble was just written. The
	// matching low nibble completes the same byte edit and must reuse that
	// undo entry instead of creating a half-byte step. -1 means no open edit.
	openNibbleByte int

	// Byte-sequence search state. Hits are start offsets into data; the
	// current hit is additionally selected so a host can edit it directly.
	findPattern []byte
	findHits    []int
	findIndex   int

	onDataChange      func([]byte)
	onSelectionChange func(start, end int)
	onFindMatch       func(index, count int)
}

// NewHexView creates a 16-bytes-per-row hex view. It starts read-only; call
// SetEditable(true) to enable byte editing.
func NewHexView(tree *core.Tree, cfg *Config) *HexView {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	size := cfg.FontSizeSm
	rowH := cfg.Leading(size)
	if rowH < size*1.1 {
		rowH = size * 1.1
	}
	h := &HexView{
		Base:        NewBase(tree, core.TypeCustom, cfg),
		bytesPerRow: 16,
		rowH:        rowH,
		// The divider lives at headerH-1. Reserve the full glyph box plus a
		// gap, otherwise the 1px rule cuts straight through the column labels
		// (visible in real Metal frames at 2x DPI).
		headerH:        rowH + cfg.SpaceSM + 4,
		pad:            cfg.SpaceSM,
		showASCII:      true,
		anchor:         -1,
		hover:          -1,
		findIndex:      -1,
		openNibbleByte: -1,
	}

	// CSSLayout/AutoLayout need a height hint that is independent of the data
	// size: the widget is a viewport, not a growing container. Hosts that lay
	// out absolutely simply override Bounds with tree.SetLayout.
	h.style.Display = layout.DisplayBlock
	h.style.Overflow = layout.OverflowScroll
	h.style.WhiteSpace = layout.WhiteSpacePre
	h.style.Height = layout.Px(h.PreferredHeight())

	// Keyboard events are routed by focus, not hit testing, so the widget
	// must be a tab stop. Clicking still focuses explicitly for hosts that
	// do not run HostInput.acquireFocus.
	tree.SetFocusable(h.id, true)
	tree.AddHandler(h.id, event.MouseDown, func(e *event.Event) {
		if !targetPhase(e) || e.Button != event.MouseButtonLeft {
			return
		}
		tree.SetFocused(h.id, true)
		h.setCursorFromPoint(e.GlobalX, e.GlobalY, e.Modifiers.Shift)
		h.tree.MarkDirty(h.id)
	})
	tree.AddHandler(h.id, event.MouseMove, func(e *event.Event) {
		idx := h.byteAtPoint(e.GlobalX, e.GlobalY)
		if idx != h.hover {
			h.hover = idx
			h.tree.MarkDirty(h.id)
		}
	})
	tree.AddHandler(h.id, event.MouseLeave, func(e *event.Event) {
		if h.hover != -1 {
			h.hover = -1
			h.tree.MarkDirty(h.id)
		}
	})
	tree.AddHandler(h.id, event.MouseWheel, func(e *event.Event) {
		h.HandleWheel(e.WheelDY)
	})
	tree.AddHandler(h.id, event.Focus, func(e *event.Event) {
		h.focused = true
		h.tree.MarkDirty(h.id)
	})
	tree.AddHandler(h.id, event.Blur, func(e *event.Event) {
		h.focused = false
		h.tree.MarkDirty(h.id)
	})
	tree.AddHandler(h.id, event.KeyPress, func(e *event.Event) {
		if !targetPhase(e) || e.Char == 0 || e.Modifiers.Ctrl || e.Modifiers.Super {
			return
		}
		if h.zone == zoneHex {
			if n, ok := hexNibbleValue(e.Char); ok {
				h.writeHexNibble(n)
				e.StopPropagation()
			}
			return
		}
		if h.writeASCII(e.Char) {
			e.StopPropagation()
		}
	})
	tree.AddHandler(h.id, event.KeyDown, func(e *event.Event) {
		if !targetPhase(e) {
			return
		}
		if !h.handleKeyDown(e) {
			return
		}
		h.tree.MarkDirty(h.id)
		e.StopPropagation()
	})
	return h
}

// --- public API -----------------------------------------------------------

// SetData replaces the buffer. The slice is copied so a proxy goroutine can
// keep writing to its own buffer without racing the GUI thread. This is a
// host-driven document replacement, not a user edit, so it clears both the
// undo and redo history.
func (h *HexView) SetData(b []byte) {
	h.data = append([]byte(nil), b...)
	h.undo = nil
	h.redo = nil
	h.openNibbleByte = -1
	h.scrollY = 0
	h.edge.Reset()
	h.anchor = -1
	h.hover = -1
	h.nibble = 0
	h.zone = zoneHex
	h.invalidateFind()
	h.clampCursor()
	h.tree.MarkDirty(h.id)
	h.emitSelection()
}

// Data returns a detached copy of the current (possibly edited) buffer.
func (h *HexView) Data() []byte { return append([]byte(nil), h.data...) }

// Len is the current byte count.
func (h *HexView) Len() int { return len(h.data) }

func (h *HexView) SetEditable(v bool)  { h.editable = v; h.tree.MarkDirty(h.id) }
func (h *HexView) Editable() bool      { return h.editable }
func (h *HexView) SetShowASCII(v bool) { h.showASCII = v; h.tree.MarkDirty(h.id) }
func (h *HexView) ShowASCII() bool     { return h.showASCII }
func (h *HexView) BytesPerRow() int    { return h.bytesPerRow }
func (h *HexView) Cursor() int         { return h.cursor }
func (h *HexView) Zone() string {
	if h.zone == zoneASCII {
		return "ascii"
	}
	return "hex"
}

// SetBytesPerRow accepts 8, 16 or 32. Other values keep the current layout.
func (h *HexView) SetBytesPerRow(n int) {
	switch n {
	case 8, 16, 32:
		h.bytesPerRow = n
		h.reveal()
		h.tree.MarkDirty(h.id)
	}
}

// OnDataChange fires after every byte edit, paste, undo or redo with a
// detached snapshot. It is not fired by SetData (that is a host-driven
// replace, and it clears the edit history).
func (h *HexView) OnDataChange(fn func([]byte)) { h.onDataChange = fn }

// OnSelectionChange fires with the inclusive selected byte range, or (-1, -1)
// when there is no selection.
func (h *HexView) OnSelectionChange(fn func(start, end int)) { h.onSelectionChange = fn }

// Selection returns the inclusive selected range, or (0, 0, false).
func (h *HexView) Selection() (start, end int, ok bool) {
	if h.anchor < 0 || len(h.data) == 0 {
		return 0, 0, false
	}
	lo, hi := h.selectionRange()
	return lo, hi, true
}

// SelectedBytes returns the highlighted bytes, or nil when nothing is selected.
func (h *HexView) SelectedBytes() []byte {
	if h.anchor < 0 || len(h.data) == 0 {
		return nil
	}
	lo, hi := h.selectionRange()
	return append([]byte(nil), h.data[lo:hi+1]...)
}

// SetSelection highlights an inclusive byte range. Pass -1 to clear.
func (h *HexView) SetSelection(start, end int) {
	if start < 0 || end < 0 || len(h.data) == 0 {
		h.anchor = -1
	} else {
		h.anchor = clampInt(start, 0, len(h.data)-1)
		h.cursor = clampInt(end, 0, len(h.data)-1)
	}
	h.openNibbleByte = -1
	h.reveal()
	h.tree.MarkDirty(h.id)
	h.emitSelection()
}

// SetCursor moves the caret and scrolls just enough to keep it visible.
func (h *HexView) SetCursor(idx int) {
	h.cursor = clampInt(idx, 0, maxInt(0, len(h.data)-1))
	h.nibble = 0
	h.anchor = -1
	h.openNibbleByte = -1
	h.reveal()
	h.tree.MarkDirty(h.id)
	h.emitSelection()
}

// HandleWheel is the public gesture entry point. A positive delta scrolls
// toward later rows, matching VirtualGrid/DataTable in this package.
func (h *HexView) HandleWheel(dy float32) {
	if dy == 0 {
		return
	}
	delta := dy * h.rowH * 3
	h.scrollY = applyScrollGesture(&h.edge, h.scrollY, delta, 0, h.maxScroll(),
		h.viewportHeight(), h.config.Animate())
	h.tree.MarkDirty(h.id)
}

// ScrollY returns the current scroll offset in logical pixels.
func (h *HexView) ScrollY() float32 { return h.scrollY }

// SetScrollY is a programmatic jump: no rubber-banding, exact landing.
func (h *HexView) SetScrollY(y float32) {
	h.edge.Reset()
	h.scrollY = clampScrollValue(y, 0, h.maxScroll())
	h.tree.MarkDirty(h.id)
}

// ScrollToByte moves the viewport to the row containing idx.
func (h *HexView) ScrollToByte(idx int) {
	idx = clampInt(idx, 0, maxInt(0, len(h.data)-1))
	h.edge.Reset()
	h.scrollY = clampScrollValue(float32(idx/h.bytesPerRow)*h.rowH, 0, h.maxScroll())
	h.tree.MarkDirty(h.id)
}

// --- byte search ----------------------------------------------------------

// OnFindMatch fires after FindBytes/NextMatch/PrevMatch with the zero-based
// match index and the total count, so a host can show "2 / 5".
func (h *HexView) OnFindMatch(fn func(index, count int)) { h.onFindMatch = fn }

// GoToOffset moves the caret and viewport to an absolute byte offset. It
// returns false for an out-of-range offset; offset 0 is valid for an empty
// buffer but has nothing to reveal.
func (h *HexView) GoToOffset(offset int) bool {
	if offset < 0 || offset >= len(h.data) {
		return false
	}
	h.SetCursor(offset)
	return true
}

// FindBytes highlights every non-overlapping occurrence of pattern and
// selects the first one. It returns the number of hits; a nil or empty
// pattern clears the search. The pattern is copied, so the caller can reuse
// its buffer while the widget is open.
func (h *HexView) FindBytes(pattern []byte) int {
	h.findPattern = append([]byte(nil), pattern...)
	h.findHits = nil
	h.findIndex = -1
	if len(h.findPattern) > 0 && len(h.data) > 0 {
		for at := 0; at+len(h.findPattern) <= len(h.data); {
			i := bytes.Index(h.data[at:], h.findPattern)
			if i < 0 {
				break
			}
			start := at + i
			h.findHits = append(h.findHits, start)
			at = start + len(h.findPattern)
		}
	}
	h.tree.MarkDirty(h.id)
	if len(h.findHits) == 0 {
		return 0
	}
	h.focusFind(0)
	return len(h.findHits)
}

// FindHexString is FindBytes for the hex notation also accepted by paste
// ("48 65 6C", "0x48,0x65", ...). Invalid input clears the search.
func (h *HexView) FindHexString(s string) int {
	pattern, ok := parseHexString(s)
	if !ok {
		return h.FindBytes(nil)
	}
	return h.FindBytes(pattern)
}

// NextMatch wraps to the first hit after the last one.
func (h *HexView) NextMatch() (int, bool) {
	if len(h.findHits) == 0 {
		return -1, false
	}
	return h.focusFind((h.findIndex + 1) % len(h.findHits))
}

// PrevMatch wraps to the last hit before the first one.
func (h *HexView) PrevMatch() (int, bool) {
	if len(h.findHits) == 0 {
		return -1, false
	}
	return h.focusFind((h.findIndex - 1 + len(h.findHits)) % len(h.findHits))
}

func (h *HexView) MatchCount() int { return len(h.findHits) }

// CurrentMatch returns the [start, end) byte span of the active hit.
func (h *HexView) CurrentMatch() (start, end int, ok bool) {
	if h.findIndex < 0 || h.findIndex >= len(h.findHits) {
		return 0, 0, false
	}
	start = h.findHits[h.findIndex]
	return start, start + len(h.findPattern), true
}

// FindPattern returns a detached copy of the active search bytes.
func (h *HexView) FindPattern() []byte { return append([]byte(nil), h.findPattern...) }

// ClearFind removes every match highlight without changing the selection.
func (h *HexView) ClearFind() {
	h.invalidateFind()
	h.findPattern = nil
	h.tree.MarkDirty(h.id)
}

func (h *HexView) invalidateFind() {
	h.findHits = nil
	h.findIndex = -1
}

func (h *HexView) focusFind(i int) (int, bool) {
	if i < 0 || i >= len(h.findHits) {
		return -1, false
	}
	h.findIndex = i
	start := h.findHits[i]
	h.SetSelection(start, start+len(h.findPattern)-1)
	if h.onFindMatch != nil {
		h.onFindMatch(i, len(h.findHits))
	}
	return start, true
}

// TotalHeight is the height of all rows, independent of the viewport.
func (h *HexView) TotalHeight() float32 { return float32(h.rowCount()) * h.rowH }

// PreferredHeight is the viewport height AutoLayout should reserve for this
// widget. A virtualised surface must not grow with its payload: returning
// TotalHeight here would push a 4096-byte capture thousands of pixels down.
func (h *HexView) PreferredHeight() float32 { return h.headerH + h.rowH*12 + h.pad*2 }

// --- undo / redo ----------------------------------------------------------

// CanUndo reports whether Undo has a step to restore.
func (h *HexView) CanUndo() bool { return len(h.undo) > 0 }

// CanRedo reports whether Redo has a step to restore.
func (h *HexView) CanRedo() bool { return len(h.redo) > 0 }

// UndoDepth and RedoDepth expose the bounded history size for hosts that show
// a menu item enabled/disabled state.
func (h *HexView) UndoDepth() int { return len(h.undo) }
func (h *HexView) RedoDepth() int { return len(h.redo) }

// Undo restores the state before the last edit. Two hex nibble keystrokes on
// the same byte form one step, so a single Undo restores the whole byte.
func (h *HexView) Undo() bool {
	if len(h.undo) == 0 {
		return false
	}
	prev := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	h.redo = append(h.redo, h.snapshot())
	if len(h.redo) > maxHexHistory {
		h.redo = h.redo[len(h.redo)-maxHexHistory:]
	}
	h.restore(prev)
	return true
}

// Redo re-applies the most recently undone edit. Any new edit clears the redo
// stack, matching the standard linear history model.
func (h *HexView) Redo() bool {
	if len(h.redo) == 0 {
		return false
	}
	next := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	h.undo = append(h.undo, h.snapshot())
	if len(h.undo) > maxHexHistory {
		h.undo = h.undo[len(h.undo)-maxHexHistory:]
	}
	h.restore(next)
	return true
}

func (h *HexView) snapshot() hexSnapshot {
	return hexSnapshot{
		data:   append([]byte(nil), h.data...),
		cursor: h.cursor,
		nibble: h.nibble,
		anchor: h.anchor,
		zone:   h.zone,
	}
}

func (h *HexView) restore(s hexSnapshot) {
	h.data = append([]byte(nil), s.data...)
	h.cursor = s.cursor
	h.nibble = s.nibble
	h.anchor = s.anchor
	h.zone = s.zone
	if h.nibble < 0 || h.nibble > 1 || h.zone == zoneASCII {
		h.nibble = 0
	}
	h.openNibbleByte = -1
	h.clampCursor()
	h.reveal()
	h.tree.MarkDirty(h.id)
	h.emitData()
	h.emitSelection()
}

// --- editing --------------------------------------------------------------

func (h *HexView) handleKeyDown(e *event.Event) bool {
	ctrl := e.Modifiers.Ctrl || e.Modifiers.Super
	shift := e.Modifiers.Shift
	if ctrl {
		switch e.Key {
		case event.KeyZ:
			if shift {
				return h.Redo()
			}
			return h.Undo()
		case event.KeyY:
			// Windows/Linux convention; macOS uses Cmd+Shift+Z above.
			return h.Redo()
		case event.KeyA:
			if len(h.data) == 0 {
				return false
			}
			h.anchor = 0
			h.cursor = len(h.data) - 1
			h.openNibbleByte = -1
			h.emitSelection()
			return true
		case event.KeyC:
			return h.copySelection()
		case event.KeyV:
			return h.pasteHex()
		}
		return false
	}
	switch e.Key {
	case event.KeyArrowLeft:
		h.moveCursor(-1, shift)
	case event.KeyArrowRight:
		h.moveCursor(1, shift)
	case event.KeyArrowUp:
		h.moveCursor(-h.bytesPerRow, shift)
	case event.KeyArrowDown:
		h.moveCursor(h.bytesPerRow, shift)
	case event.KeyHome:
		h.setCursor(h.cursor/h.bytesPerRow*h.bytesPerRow, shift)
	case event.KeyEnd:
		rowEnd := (h.cursor/h.bytesPerRow+1)*h.bytesPerRow - 1
		h.setCursor(rowEnd, shift)
	case event.KeyPageUp, event.KeyPageDown:
		rows := int(h.viewportHeight()/h.rowH) * h.bytesPerRow
		if rows < h.bytesPerRow {
			rows = h.bytesPerRow
		}
		delta := rows
		if e.Key == event.KeyPageUp {
			delta = -delta
		}
		h.moveCursor(delta, shift)
	case event.KeyBackspace:
		// Step back to correct the previous byte; never destroys data.
		h.nibble = 0
		h.moveCursor(-1, false)
	default:
		return false
	}
	return true
}

func (h *HexView) writeHexNibble(n byte) {
	if !h.editable || len(h.data) == 0 || h.cursor >= len(h.data) {
		return
	}
	old := h.data[h.cursor]
	if h.nibble == 0 {
		// Start a byte-level transaction: the low nibble that follows will
		// reuse this undo entry instead of adding a half-byte step.
		h.recordUndo()
		h.openNibbleByte = h.cursor
		h.data[h.cursor] = (n << 4) | (old & 0x0f)
		h.nibble = 1
	} else {
		if h.openNibbleByte != h.cursor {
			// A low nibble typed after an intervening action (cursor move,
			// undo, click) is its own edit.
			h.recordUndo()
		} else {
			h.redo = nil
		}
		h.openNibbleByte = -1
		h.data[h.cursor] = (old & 0xf0) | n
		h.nibble = 0
		h.moveCursor(1, false)
	}
	h.anchor = -1
	h.reveal()
	h.tree.MarkDirty(h.id)
	h.emitData()
	h.emitSelection()
}

func (h *HexView) writeASCII(ch rune) bool {
	if !h.editable || len(h.data) == 0 || h.cursor >= len(h.data) {
		return false
	}
	if ch < 0x20 || ch > 0x7e {
		return false
	}
	h.recordUndo()
	h.data[h.cursor] = byte(ch)
	h.anchor = -1
	h.moveCursor(1, false)
	h.tree.MarkDirty(h.id)
	h.emitData()
	h.emitSelection()
	return true
}

// recordUndo captures the state before a mutation and invalidates the redo
// branch. It also closes any open nibble transaction; the one caller that
// wants to keep it open re-arms openNibbleByte immediately afterwards.
func (h *HexView) recordUndo() {
	h.undo = append(h.undo, h.snapshot())
	if len(h.undo) > maxHexHistory {
		h.undo = h.undo[len(h.undo)-maxHexHistory:]
	}
	h.redo = nil
	h.openNibbleByte = -1
}

func (h *HexView) copySelection() bool {
	if h.config.Platform == nil || h.anchor < 0 || len(h.data) == 0 {
		return false
	}
	b := h.SelectedBytes()
	var sb strings.Builder
	for i, v := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", v)
	}
	h.config.Platform.SetClipboardText(sb.String())
	return true
}

func (h *HexView) pasteHex() bool {
	if !h.editable || h.config.Platform == nil || len(h.data) == 0 {
		return false
	}
	parsed, ok := parseHexString(h.config.Platform.GetClipboardText())
	if !ok || len(parsed) == 0 {
		return false
	}
	h.recordUndo()
	end := h.cursor + len(parsed)
	if end > len(h.data) {
		end = len(h.data)
	}
	copy(h.data[h.cursor:end], parsed)
	h.cursor = end - 1
	h.anchor = -1
	h.nibble = 0
	h.reveal()
	h.tree.MarkDirty(h.id)
	h.emitData()
	h.emitSelection()
	return true
}

// parseHexString accepts "48656C6C6F", "48 65 6C 6C 6F", "0x48, 0x65" and
// mixed whitespace/newlines. Anything else makes the paste a no-op.
func parseHexString(s string) ([]byte, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	clean := strings.NewReplacer("0x", "", "0X", "", ",", " ", "\n", " ", "\t", " ", "\r", " ").Replace(s)
	clean = strings.Join(strings.Fields(clean), "")
	var out []byte
	for i := 0; i < len(clean); i += 2 {
		if i+1 >= len(clean) {
			return nil, false
		}
		hi, ok1 := hexNibbleValue(rune(clean[i]))
		lo, ok2 := hexNibbleValue(rune(clean[i+1]))
		if !ok1 || !ok2 {
			return nil, false
		}
		out = append(out, hi<<4|lo)
	}
	return out, len(out) > 0
}

func hexNibbleValue(ch rune) (byte, bool) {
	switch {
	case ch >= '0' && ch <= '9':
		return byte(ch - '0'), true
	case ch >= 'a' && ch <= 'f':
		return byte(ch-'a') + 10, true
	case ch >= 'A' && ch <= 'F':
		return byte(ch-'A') + 10, true
	}
	return 0, false
}

func (h *HexView) moveCursor(delta int, extend bool) {
	if len(h.data) == 0 {
		return
	}
	h.setCursor(h.cursor+delta, extend)
}

func (h *HexView) setCursor(idx int, extend bool) {
	if len(h.data) == 0 {
		h.cursor = 0
		return
	}
	idx = clampInt(idx, 0, len(h.data)-1)
	if extend {
		if h.anchor < 0 {
			h.anchor = h.cursor
		}
	} else {
		h.anchor = -1
	}
	h.cursor = idx
	h.nibble = 0
	// Any caret movement breaks a half-typed byte into two separate edits.
	h.openNibbleByte = -1
	h.reveal()
	h.emitSelection()
}

func (h *HexView) clampCursor() {
	if len(h.data) == 0 {
		h.cursor = 0
		h.anchor = -1
		return
	}
	h.cursor = clampInt(h.cursor, 0, len(h.data)-1)
	if h.anchor >= len(h.data) {
		h.anchor = -1
	}
}

func (h *HexView) selectionRange() (int, int) {
	lo, hi := h.anchor, h.cursor
	if lo > hi {
		lo, hi = hi, lo
	}
	return clampInt(lo, 0, maxInt(0, len(h.data)-1)),
		clampInt(hi, 0, maxInt(0, len(h.data)-1))
}

func (h *HexView) emitData() {
	// Any edit can change match positions; stale highlights would point at
	// bytes that no longer contain the pattern.
	h.invalidateFind()
	if h.onDataChange != nil {
		h.onDataChange(h.Data())
	}
}

func (h *HexView) emitSelection() {
	if h.onSelectionChange == nil {
		return
	}
	if h.anchor < 0 || len(h.data) == 0 {
		h.onSelectionChange(-1, -1)
		return
	}
	lo, hi := h.selectionRange()
	h.onSelectionChange(lo, hi)
}

// --- geometry -------------------------------------------------------------

func (h *HexView) rowCount() int {
	if len(h.data) == 0 {
		return 0
	}
	return (len(h.data) + h.bytesPerRow - 1) / h.bytesPerRow
}

func (h *HexView) viewportHeight() float32 {
	v := h.Bounds().Height - h.headerH - h.pad*2
	if v < h.rowH {
		v = h.rowH
	}
	return v
}

func (h *HexView) maxScroll() float32 {
	m := h.TotalHeight() - h.viewportHeight()
	if m < 0 {
		return 0
	}
	return m
}

func (h *HexView) settleScroll() {
	if next, changed := settleScrollGesture(&h.edge, h.scrollY, 0, h.maxScroll(),
		h.viewportHeight()); changed {
		h.scrollY = next
		h.tree.MarkDirty(h.id)
	}
}

func (h *HexView) reveal() {
	if len(h.data) == 0 || h.rowH <= 0 {
		return
	}
	// A programmatic jump cancels an in-flight rubber-band/spring;
	// otherwise settleScroll() pulls the cursor back out of view.
	h.edge.Reset()
	top := float32(h.cursor/h.bytesPerRow) * h.rowH
	view := h.viewportHeight()
	if top < h.scrollY {
		h.scrollY = top
	} else if top+h.rowH > h.scrollY+view {
		h.scrollY = top + h.rowH - view
	}
	h.scrollY = clampScrollValue(h.scrollY, 0, h.maxScroll())
}

// charWidth is the fixed advance of one glyph. The library has no monospace
// font slot, so all columns are laid out from this measured step, the same
// technique Editor.drawLine uses for token columns.
func (h *HexView) charWidth() float32 {
	if h.config.TextRenderer != nil {
		w := h.config.TextRenderer.MeasureText("0", h.config.FontSizeSm)
		if w > 0 {
			return w
		}
	}
	return h.config.FontSizeSm * 0.55
}

func (h *HexView) metrics() (charW, cellW, offsetW, gutter, asciiW float32) {
	charW = h.charWidth()
	cellW = charW * 3 // two hex digits + separator
	offsetW = charW * 10
	gutter = charW * 2
	asciiW = charW * float32(h.bytesPerRow)
	return
}

func (h *HexView) contentX() float32 { return h.Bounds().X + h.pad }

func (h *HexView) hexX() float32 {
	_, _, offsetW, _, _ := h.metrics()
	return h.contentX() + offsetW
}

func (h *HexView) asciiX() float32 {
	_, cellW, offsetW, gutter, _ := h.metrics()
	return h.contentX() + offsetW + float32(h.bytesPerRow)*cellW + gutter
}

// byteAtPoint maps a window-space point to a byte index. It returns -1 when
// the point is outside the data grid. GlobalX/Y and Bounds share the same
// window coordinate space (see Table.handleClick / Editor.posAt).
func (h *HexView) byteAtPoint(gx, gy float32) int {
	b := h.Bounds()
	if b.IsEmpty() || len(h.data) == 0 {
		return -1
	}
	localY := gy - b.Y - h.headerH - h.pad + h.scrollY
	if localY < 0 {
		return -1
	}
	row := int(localY / h.rowH)
	charW, cellW, offsetW, gutter, asciiW := h.metrics()
	localX := gx - h.contentX()
	col := -1
	switch {
	case localX >= offsetW && localX < offsetW+float32(h.bytesPerRow)*cellW:
		col = int((localX - offsetW) / cellW)
	case h.showASCII && localX >= offsetW+float32(h.bytesPerRow)*cellW+gutter &&
		localX < offsetW+float32(h.bytesPerRow)*cellW+gutter+asciiW:
		col = int((localX - (offsetW + float32(h.bytesPerRow)*cellW + gutter)) / charW)
	}
	if col < 0 || col >= h.bytesPerRow {
		return -1
	}
	idx := row*h.bytesPerRow + col
	if idx < 0 || idx >= len(h.data) {
		return -1
	}
	return idx
}

func (h *HexView) setCursorFromPoint(gx, gy float32, extend bool) {
	b := h.Bounds()
	if b.IsEmpty() {
		return
	}
	_, cellW, offsetW, gutter, asciiW := h.metrics()
	localX := gx - h.contentX()
	hexStart := offsetW
	hexEnd := offsetW + float32(h.bytesPerRow)*cellW
	asciiStart := hexEnd + gutter
	idx := h.byteAtPoint(gx, gy)
	if idx < 0 {
		// A click on the header/empty strip must not change the edit zone.
		return
	}
	if h.showASCII && localX >= asciiStart && localX < asciiStart+asciiW {
		h.zone = zoneASCII
	} else if localX >= hexStart && localX < hexEnd {
		h.zone = zoneHex
	}
	h.setCursor(idx, extend)
	h.nibble = 0
}

// --- drawing --------------------------------------------------------------

// paintFindHighlights paints the slice of every hit that intersects one
// visible row, in both the hex and ASCII panes. Matches spanning a row break
// are drawn as one clipped segment per row.
func (h *HexView) paintFindHighlights(buf *render.CommandBuffer, cfg *Config,
	first, n int, y, hexX, asciiX, cellW, charW float32) {
	if len(h.findHits) == 0 || len(h.findPattern) == 0 {
		return
	}
	match := cfg.WarningColor
	match.A = 0.26
	current := cfg.WarningColor
	current.A = 0.55
	for i, m := range h.findHits {
		lo, hi := m, m+len(h.findPattern)
		if hi <= first || lo >= first+n {
			continue
		}
		s := lo - first
		if s < 0 {
			s = 0
		}
		e := hi - first
		if e > n {
			e = n
		}
		if e <= s {
			continue
		}
		clr := match
		if i == h.findIndex {
			clr = current
		}
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(hexX+float32(s)*cellW, y, float32(e-s)*cellW, h.rowH),
			FillColor: clr,
		}, 1, 1)
		if h.showASCII {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(asciiX+float32(s)*charW, y, float32(e-s)*charW, h.rowH),
				FillColor: clr,
			}, 1, 1)
		}
	}
}

func (h *HexView) Draw(buf *render.CommandBuffer) {
	b := h.Bounds()
	if b.IsEmpty() {
		return
	}
	cfg := h.config
	h.settleScroll()
	buf.PushClip(b)

	border := cfg.BorderColor
	if h.focused {
		border = cfg.FocusBorderColor
	}
	buf.DrawRect(render.RectCmd{
		Bounds:      b,
		FillColor:   cfg.BgColor,
		BorderColor: border,
		BorderWidth: cfg.BorderWidth,
		Corners:     uimath.CornersAll(cfg.BorderRadius),
	}, 0, 1)

	size := cfg.FontSizeSm
	lh := size * 1.1
	if cfg.TextRenderer != nil {
		lh = cfg.TextRenderer.LineHeight(size)
	}
	charW, cellW, offsetW, gutter, _ := h.metrics()
	contentX := h.contentX()
	hexX := h.hexX()
	asciiX := h.asciiX()
	headerY := b.Y + h.pad

	// Header cells are positioned individually. Emitting the whole index row as
	// one run accumulates §15 tracking across the columns and drifts the labels
	// away from their bytes; emitTextExact pins every cell to the same grid as
	// the selection rects, caret and hit testing.
	for i := 0; i < h.bytesPerRow; i++ {
		emitTextExact(cfg, buf, fmt.Sprintf("%02X", i), hexX+float32(i)*cellW,
			headerY, size, 0, cfg.TextSecondaryColor, 1, hexTextZ)
	}
	if h.showASCII {
		emitTextExact(cfg, buf, "ASCII", asciiX, headerY, size, 0,
			cfg.TextSecondaryColor, 1, hexTextZ)
	}
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(b.X, b.Y+h.headerH-1, b.Width, 1),
		FillColor: cfg.Hairline(),
	}, 1, 1)
	if h.showASCII {
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(asciiX-gutter/2, b.Y, 1, b.Height),
			FillColor: cfg.Hairline(),
		}, 1, 1)
	}

	sel := cfg.PrimaryColor
	sel.A = 0.30
	hoverClr := cfg.HoverColor
	hoverClr.A = 0.12
	active := cfg.PrimaryColor
	active.A = 0.14

	startRow := int(h.scrollY / h.rowH)
	if startRow < 0 {
		startRow = 0
	}
	endRow := int((h.scrollY+h.viewportHeight())/h.rowH) + 1
	if endRow > h.rowCount() {
		endRow = h.rowCount()
	}
	lo, hi, hasSelection := h.Selection()

	for row := startRow; row < endRow; row++ {
		y := b.Y + h.headerH + h.pad + float32(row)*h.rowH - h.scrollY
		if y+h.rowH <= b.Y+h.headerH {
			continue
		}
		if y >= b.Y+b.Height {
			break
		}
		textY := y + (h.rowH-lh)/2
		first := row * h.bytesPerRow
		if first >= len(h.data) {
			break
		}
		n := h.bytesPerRow
		if first+n > len(h.data) {
			n = len(h.data) - first
		}

		// Offset column.
		emitTextExact(cfg, buf, fmt.Sprintf("%08X", first), contentX, textY,
			size, offsetW, cfg.TextSecondaryColor, 1, hexTextZ)

		// Find highlights are emitted first so the active selection tint
		// (same z, later insertion) still wins on the focused match.
		h.paintFindHighlights(buf, cfg, first, n, y, hexX, asciiX, cellW, charW)

		// Highlight fills are emitted before glyphs, all at z=1.
		if hasSelection {
			sLo, sHi := lo-first, hi-first
			if sHi >= 0 && sLo < n {
				if sLo < 0 {
					sLo = 0
				}
				if sHi >= n {
					sHi = n - 1
				}
				buf.DrawRect(render.RectCmd{
					Bounds: uimath.NewRect(hexX+float32(sLo)*cellW, y,
						float32(sHi-sLo+1)*cellW, h.rowH),
					FillColor: sel,
				}, 1, 1)
				if h.showASCII {
					buf.DrawRect(render.RectCmd{
						Bounds: uimath.NewRect(asciiX+float32(sLo)*charW, y,
							float32(sHi-sLo+1)*charW, h.rowH),
						FillColor: sel,
					}, 1, 1)
				}
			}
		}
		if row == h.cursor/h.bytesPerRow && len(h.data) > 0 {
			col := h.cursor - first
			if col >= 0 && col < n {
				buf.DrawRect(render.RectCmd{
					Bounds:    uimath.NewRect(hexX+float32(col)*cellW, y, cellW, h.rowH),
					FillColor: active,
				}, 1, 1)
				if h.showASCII {
					buf.DrawRect(render.RectCmd{
						Bounds:    uimath.NewRect(asciiX+float32(col)*charW, y, charW, h.rowH),
						FillColor: active,
					}, 1, 1)
				}
			}
		}
		if h.hover >= first && h.hover < first+n {
			col := h.hover - first
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(hexX+float32(col)*cellW, y, cellW, h.rowH),
				FillColor: hoverClr,
			}, 1, 1)
		}

		// One run per cell. A proportional font — and any per-glyph tracking —
		// would otherwise accumulate an error across the row: at 16 columns the
		// last byte used to sit almost a full cell away from its column header.
		// Every consumer (selection rect, caret, byteAtPoint) uses this same
		// fixed step, so exact positioning keeps them in sync.
		for c := 0; c < n; c++ {
			v := h.data[first+c]
			emitTextExact(cfg, buf, fmt.Sprintf("%02X", v),
				hexX+float32(c)*cellW, textY, size, 0, cfg.TextColor, 1, hexTextZ)
			if h.showASCII {
				ch := byte('.')
				if v >= 0x20 && v <= 0x7e {
					ch = v
				}
				emitTextExact(cfg, buf, string(ch),
					asciiX+float32(c)*charW, textY, size, 0,
					cfg.TextSecondaryColor, 1, hexTextZ)
			}
		}

		// Caret: a thin bar on the active nibble (hex zone) or whole cell.
		// It sits above the glyphs (hexTextZ+1), otherwise the first digit of
		// the cell paints over the bar and the caret disappears entirely.
		if h.focused && h.editable && row == h.cursor/h.bytesPerRow && len(h.data) > 0 {
			col := h.cursor - first
			if col >= 0 && col < n {
				cx := hexX + float32(col)*cellW
				if h.zone == zoneASCII && h.showASCII {
					cx = asciiX + float32(col)*charW
					buf.DrawRect(render.RectCmd{
						Bounds:    uimath.NewRect(cx, y+1, 1, h.rowH-2),
						FillColor: cfg.PrimaryColor,
					}, hexTextZ+1, 1)
				} else {
					cx += float32(h.nibble) * charW
					buf.DrawRect(render.RectCmd{
						Bounds:    uimath.NewRect(cx, y+1, 1, h.rowH-2),
						FillColor: cfg.PrimaryColor,
					}, hexTextZ+1, 1)
				}
			}
		}
	}

	if len(h.data) == 0 {
		emitTextExact(cfg, buf, "(空缓冲区)", contentX+offsetW,
			b.Y+h.headerH+h.pad, size, 0, cfg.TextSecondaryColor, 1, hexTextZ)
	}
	buf.PopClip()
}

// clampInt / maxInt are local so HexView does not depend on helpers that may
// move with the layout package.
func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
