package widget

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// hexProbe records every glyph run emitted by the hex/plain text views, along
// with the z-order used. It implements ZTextDrawer but not CaptionTextDrawer,
// so caption helpers deliberately fall through to the recorded path too.
type hexProbe struct {
	texts []string
	xs    []float32
	ys    []float32
	zs    []int32
}

func (p *hexProbe) DrawText(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32) {
	p.DrawTextZ(buf, text, x, y, fontSize, maxWidth, color, opacity, 0)
}

func (p *hexProbe) DrawTextZ(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32) {
	p.texts = append(p.texts, text)
	p.xs = append(p.xs, x)
	p.ys = append(p.ys, y)
	p.zs = append(p.zs, z)
	buf.DrawText(render.TextCmd{X: x, Y: y, FontSize: fontSize}, z, opacity)
}

// trackingProbe reports the letter-spacing every glyph run was drawn with.
// Grid surfaces must pass 0; a non-zero value would reintroduce column drift.
type trackingProbe struct {
	hexProbe
	trackings    []float32
	trackedTexts []string
}

func (p *trackingProbe) DrawTextTracked(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32, tracking float32) {
	p.trackings = append(p.trackings, tracking)
	p.trackedTexts = append(p.trackedTexts, text)
	p.DrawTextZ(buf, text, x, y, fontSize, maxWidth, color, opacity, z)
}

func (p *trackingProbe) DrawCaptionText(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32, tracking float32) {
	p.trackings = append(p.trackings, tracking)
	p.trackedTexts = append(p.trackedTexts, text)
	p.DrawTextZ(buf, text, x, y, fontSize, maxWidth, color, opacity, z)
}

func (p *hexProbe) LineHeight(size float32) float32 { return size * 1.2 }
func (p *hexProbe) MeasureText(text string, size float32) float32 {
	return float32(len([]rune(text))) * size * 0.55
}

func newHexTest(t *testing.T, width, height float32) (*HexView, *core.Tree, *Config, *hexProbe) {
	t.Helper()
	tree := newTestTree()
	probe := &hexProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	h := NewHexView(tree, cfg)
	setBounds(tree, h, 0, 0, width, height)
	return h, tree, cfg, probe
}

func press(tree *core.Tree, id core.ElementID, ch rune) {
	core.NewDispatcher(tree).Dispatch(id, &event.Event{Type: event.KeyPress, Char: ch})
}

func keyDown(tree *core.Tree, id core.ElementID, k event.Key, mods event.Modifiers) {
	core.NewDispatcher(tree).Dispatch(id, &event.Event{Type: event.KeyDown, Key: k, Modifiers: mods})
}

// --- HexView: rendering ---------------------------------------------------

func TestHexViewDrawsOffsetHexAndASCII(t *testing.T) {
	h, tree, _, probe := newHexTest(t, 800, 260)
	h.SetData([]byte("Hello\x00\xffWorld"))
	probe.texts = nil

	buf := render.NewCommandBuffer()
	h.Draw(buf)

	seen := make(map[string]bool)
	for _, s := range probe.texts {
		seen[s] = true
	}
	// HexView draws one run per cell so columns cannot drift; the payload is
	// still fully represented, just split at cell boundaries.
	for _, want := range []string{
		"00000000", "48", "65", "6C", "6F", "00", "FF", "H", "e", "l", "o", ".", "ASCII",
	} {
		if !seen[want] {
			t.Errorf("frame is missing %q; emitted: %v", want, probe.texts)
		}
	}
	if buf.Len() == 0 {
		t.Fatal("HexView emitted no commands")
	}
	for i, z := range probe.zs {
		if z != hexTextZ {
			t.Errorf("glyph %q has z=%d, want %d (must sit above highlight z=1)",
				probe.texts[i], z, hexTextZ)
		}
	}
	_ = tree
}

func TestHexViewVirtualisesLargeBuffers(t *testing.T) {
	h, _, _, probe := newHexTest(t, 700, 120) // about 5 visible rows
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte(i)
	}
	h.SetData(data)
	probe.texts = nil

	buf := render.NewCommandBuffer()
	h.Draw(buf)

	offsets := 0
	for _, s := range probe.texts {
		if len(s) == 8 && isAllHexUpper(s) {
			offsets++
		}
	}
	if offsets == 0 {
		t.Fatal("no offset column was drawn")
	}
	if offsets > 8 {
		t.Errorf("drew %d offset rows for a 256-row buffer in a 120px viewport; virtualisation failed", offsets)
	}

	h.SetScrollY(float32(200) * h.rowH)
	probe.texts = nil
	h.Draw(render.NewCommandBuffer())
	found := false
	for _, s := range probe.texts {
		if s == "00000C80" { // row 200 * 16 = 3200
			found = true
		}
	}
	if !found {
		t.Errorf("scrolled frame does not contain the expected offset 00000C80: %v", probe.texts)
	}
}

func isAllHexUpper(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9') && !(r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

// TestHexViewGridColumnsAreExact is the regression for the drift seen in real
// Metal frames: with 16 bytes per row the last column header used to sit
// almost a whole cell away from its byte, and selection/caret/hit-testing were
// all computed from the un-drifted grid.
func TestHexViewGridColumnsAreExact(t *testing.T) {
	tree := newTestTree()
	probe := &trackingProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	h := NewHexView(tree, cfg)
	setBounds(tree, h, 0, 0, 900, 260)

	data := make([]byte, 32)
	for i := range data {
		data[i] = byte(0x40 + i)
	}
	h.SetData(data)
	probe.texts, probe.xs, probe.zs = nil, nil, nil
	probe.trackings, probe.trackedTexts = nil, nil
	h.Draw(render.NewCommandBuffer())

	for i, got := range probe.trackings {
		if got != 0 {
			t.Fatalf("grid run %q used tracking %g; the fixed-step column math assumes zero",
				probe.trackedTexts[i], got)
		}
	}
	if len(probe.trackings) != len(probe.texts) {
		t.Fatalf("only %d/%d runs went through the zero-tracking path",
			len(probe.trackings), len(probe.texts))
	}

	indexOf := func(s string) int {
		for i, v := range probe.texts {
			if v == s {
				return i
			}
		}
		return -1
	}
	_, cellW, _, _, _ := h.metrics()
	hexX, asciiX, charW := h.hexX(), h.asciiX(), h.charWidth()
	near := func(got, want float32) bool { return math.Abs(float64(got-want)) < 0.01 }

	for i := 0; i < 16; i++ {
		wantX := hexX + float32(i)*cellW
		label := fmt.Sprintf("%02X", i)
		j := indexOf(label)
		if j < 0 {
			t.Fatalf("missing column header %q", label)
		}
		if !near(probe.xs[j], wantX) {
			t.Errorf("header %q x=%.2f, want %.2f", label, probe.xs[j], wantX)
		}
		value := fmt.Sprintf("%02X", 0x40+i)
		k := indexOf(value)
		if k < 0 {
			t.Fatalf("missing first-row hex cell %q", value)
		}
		if !near(probe.xs[k], wantX) {
			t.Errorf("hex cell %q x=%.2f, want %.2f (header and data must share the grid)",
				value, probe.xs[k], wantX)
		}
		ch := string(rune(0x40 + i))
		m := indexOf(ch)
		if m < 0 {
			t.Fatalf("missing first-row ASCII cell %q", ch)
		}
		if !near(probe.xs[m], asciiX+float32(i)*charW) {
			t.Errorf("ASCII cell %q x=%.2f, want %.2f", ch, probe.xs[m],
				asciiX+float32(i)*charW)
		}
	}
}

func TestHexViewHeaderDividerClearsGlyphs(t *testing.T) {
	h, _, cfg, _ := newHexTest(t, 800, 260)
	lh := cfg.TextRenderer.LineHeight(cfg.FontSizeSm)
	glyphBottom := h.pad + lh
	if h.headerH-1 <= glyphBottom {
		t.Errorf("1px divider at y=%.1f cuts through header glyphs ending at y=%.1f",
			h.headerH-1, glyphBottom)
	}
}

// --- HexView: editing -----------------------------------------------------

func TestHexViewReadOnlyByDefault(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x00, 0x00})
	press(tree, h.ElementID(), 'A')
	press(tree, h.ElementID(), 'F')
	if got := h.Data(); got[0] != 0 || got[1] != 0 {
		t.Fatalf("read-only HexView was modified: %v", got)
	}
}

func TestHexViewWritesNibblesAndAdvances(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x00, 0x00})
	h.SetEditable(true)
	var changes int
	h.OnDataChange(func(b []byte) { changes++ })

	press(tree, h.ElementID(), 'A') // high nibble of byte 0
	if got := h.Data()[0]; got != 0xA0 {
		t.Fatalf("after 'A' byte 0 = %02X, want A0", got)
	}
	if h.Cursor() != 0 || h.nibble != 1 {
		t.Errorf("caret should stay on the low nibble, got cursor=%d nibble=%d", h.Cursor(), h.nibble)
	}
	press(tree, h.ElementID(), 'F') // low nibble of byte 0, then advance
	if got := h.Data()[0]; got != 0xAF {
		t.Fatalf("after 'F' byte 0 = %02X, want AF", got)
	}
	if h.Cursor() != 1 {
		t.Errorf("caret should advance to byte 1, got %d", h.Cursor())
	}
	if changes != 2 {
		t.Errorf("OnDataChange fired %d times, want 2", changes)
	}
}

func TestHexViewASCIIZoneWritesWholeBytes(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 800, 220)
	h.SetData([]byte("...."))
	h.SetEditable(true)

	charW, _, _, _, _ := h.metrics()
	y := h.Bounds().Y + h.headerH + h.pad + h.rowH/2
	x := h.asciiX() + 2*charW + charW/2
	core.NewDispatcher(tree).Dispatch(h.ElementID(), &event.Event{
		Type: event.MouseDown, GlobalX: x, GlobalY: y,
	})
	if h.Zone() != "ascii" {
		t.Fatalf("clicking the ASCII column should switch zone, got %q", h.Zone())
	}
	if h.Cursor() != 2 {
		t.Fatalf("clicking the third ASCII cell should select byte 2, got %d", h.Cursor())
	}
	press(tree, h.ElementID(), 'Z')
	if got := h.Data()[2]; got != 'Z' {
		t.Errorf("ASCII edit wrote %02X, want 5A ('Z')", got)
	}
	if h.Cursor() != 3 {
		t.Errorf("ASCII edit should advance to byte 3, got %d", h.Cursor())
	}
}

func TestHexViewNavigationSelectionAndSelectedBytes(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	data := make([]byte, 64)
	for i := range data {
		data[i] = byte(i)
	}
	h.SetData(data)
	id := h.ElementID()

	keyDown(tree, id, event.KeyArrowRight, event.Modifiers{})
	if h.Cursor() != 1 {
		t.Fatalf("ArrowRight cursor = %d, want 1", h.Cursor())
	}
	keyDown(tree, id, event.KeyArrowDown, event.Modifiers{})
	if h.Cursor() != 17 {
		t.Fatalf("ArrowDown cursor = %d, want 17", h.Cursor())
	}
	keyDown(tree, id, event.KeyArrowLeft, event.Modifiers{Shift: true})
	lo, hi, ok := h.Selection()
	if !ok || lo != 16 || hi != 17 {
		t.Errorf("selection = (%d,%d,%v), want (16,17,true)", lo, hi, ok)
	}
	if got := h.SelectedBytes(); len(got) != 2 || got[0] != 16 || got[1] != 17 {
		t.Errorf("SelectedBytes = %v, want [16 17]", got)
	}
	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if h.Cursor() != 16 {
		t.Errorf("Home should go to row start 16, got %d", h.Cursor())
	}
}

// One hex byte is typed as two nibbles, but users expect Cmd+Z to undo the
// whole byte in one step. The old implementation pushed a snapshot per nibble,
// leaving the caret on a half-typed byte after undo.
func TestHexViewUndoRedoByteTransaction(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x12, 0x34})
	h.SetEditable(true)
	id := h.ElementID()
	var changes int
	var last []byte
	h.OnDataChange(func(b []byte) { changes++; last = b })

	press(tree, id, 'F')
	press(tree, id, 'F')
	if got := h.Data(); got[0] != 0xFF || got[1] != 0x34 {
		t.Fatalf("setup failed: % X", got)
	}
	if h.UndoDepth() != 1 {
		t.Fatalf("two nibble writes produced %d undo steps, want 1", h.UndoDepth())
	}
	if !h.CanUndo() || h.CanRedo() {
		t.Fatalf("history state = (undo=%v redo=%v), want (true false)", h.CanUndo(), h.CanRedo())
	}

	keyDown(tree, id, event.KeyZ, event.Modifiers{Ctrl: true})
	if got := h.Data(); got[0] != 0x12 || got[1] != 0x34 {
		t.Errorf("one undo should restore the whole byte, got % X", got)
	}
	if h.Cursor() != 0 || h.nibble != 0 {
		t.Errorf("undo should restore caret to byte 0 / nibble 0, got %d / %d", h.Cursor(), h.nibble)
	}
	if h.Undo() {
		t.Error("undo stack should be empty")
	}
	if !h.CanRedo() || h.RedoDepth() != 1 {
		t.Fatalf("redo state = (%v, depth %d), want (true, 1)", h.CanRedo(), h.RedoDepth())
	}

	keyDown(tree, id, event.KeyZ, event.Modifiers{Ctrl: true, Shift: true})
	if got := h.Data(); got[0] != 0xFF || got[1] != 0x34 {
		t.Errorf("Cmd+Shift+Z should redo the byte edit, got % X", got)
	}
	if h.Cursor() != 1 {
		t.Errorf("redo should restore the post-edit caret at byte 1, got %d", h.Cursor())
	}
	if h.Redo() {
		t.Error("redo stack should be empty")
	}
	if changes != 4 || last == nil || last[0] != 0xFF {
		t.Errorf("OnDataChange fired %d times, last=% X, want 4 edits with FF", changes, last)
	}
}

func TestHexViewCtrlYRedoes(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x00})
	h.SetEditable(true)
	id := h.ElementID()
	press(tree, id, 'A')
	press(tree, id, 'B')
	if !h.Undo() {
		t.Fatal("undo should succeed")
	}
	keyDown(tree, id, event.KeyY, event.Modifiers{Ctrl: true})
	if got := h.Data()[0]; got != 0xAB {
		t.Errorf("Ctrl+Y produced %02X, want AB", got)
	}
}

func TestHexViewNewEditClearsRedo(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x12, 0x34})
	h.SetEditable(true)
	id := h.ElementID()
	press(tree, id, 'F')
	press(tree, id, 'F') // byte 0 -> FF, caret advances to byte 1
	press(tree, id, 'A')
	press(tree, id, 'B') // byte 1 -> AB
	if h.UndoDepth() != 2 {
		t.Fatalf("setup undo depth = %d, want 2", h.UndoDepth())
	}
	if !h.Undo() || !h.CanRedo() {
		t.Fatal("setup: expected a pending redo")
	}
	press(tree, id, 'B') // a fresh edit forks history at byte 1
	if h.CanRedo() || h.Redo() {
		t.Error("redo must be discarded after a new edit")
	}
	if got := h.Data(); got[0] != 0xFF || got[1] != 0xB4 {
		t.Errorf("forked buffer = % X, want FF B4", got)
	}
	if h.UndoDepth() != 2 {
		t.Errorf("undo depth = %d, want 2 (older edit + fork)", h.UndoDepth())
	}
	h.Undo()
	h.Undo()
	if got := h.Data(); got[0] != 0x12 || got[1] != 0x34 {
		t.Errorf("undoing the forked branch should reach the original buffer, got % X", got)
	}
}

func TestHexViewUndoRestoresSelectionAndZone(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x11, 0x22, 0x33, 0x44})
	h.SetEditable(true)
	id := h.ElementID()
	h.SetCursor(1)
	keyDown(tree, id, event.KeyArrowRight, event.Modifiers{Shift: true})
	if lo, hi, ok := h.Selection(); !ok || lo != 1 || hi != 2 {
		t.Fatalf("setup selection = (%d,%d,%v), want (1,2,true)", lo, hi, ok)
	}
	press(tree, id, 'A') // clears the selection as a side effect of editing
	if _, _, ok := h.Selection(); ok {
		t.Fatal("setup: edit should have cleared the selection")
	}
	if !h.Undo() {
		t.Fatal("undo should succeed")
	}
	if lo, hi, ok := h.Selection(); !ok || lo != 1 || hi != 2 {
		t.Errorf("undo selection = (%d,%d,%v), want (1,2,true)", lo, hi, ok)
	}
	if h.Zone() != "hex" {
		t.Errorf("undo changed zone to %q", h.Zone())
	}
	if got := h.Data()[2]; got != 0x33 {
		t.Errorf("undo left byte 2 as %02X, want 33", got)
	}
}

func TestHexViewSetDataClearsHistory(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x12})
	h.SetEditable(true)
	id := h.ElementID()
	press(tree, id, 'F')
	press(tree, id, 'F')
	if !h.Undo() {
		t.Fatal("setup: undo should succeed")
	}
	h.SetData([]byte{0x77, 0x88})
	if h.CanUndo() || h.CanRedo() || h.Undo() || h.Redo() {
		t.Error("SetData must clear both history stacks")
	}
	if got := h.Data(); got[0] != 0x77 || got[1] != 0x88 {
		t.Errorf("SetData produced % X", got)
	}
}

func TestHexViewHistoryIsBounded(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x00})
	h.SetEditable(true)
	id := h.ElementID()
	digits := []rune("0123456789ABCDEF")
	for i := 0; i < 40; i++ {
		press(tree, id, digits[i%len(digits)])
		press(tree, id, 'F')
	}
	if h.UndoDepth() != maxHexHistory {
		t.Fatalf("undo depth = %d, want cap %d", h.UndoDepth(), maxHexHistory)
	}
	for i := 0; i < maxHexHistory; i++ {
		if !h.Undo() {
			t.Fatalf("undo %d of %d failed", i+1, maxHexHistory)
		}
	}
	if h.Undo() || h.RedoDepth() != maxHexHistory {
		t.Errorf("redo depth = %d after full undo, want %d", h.RedoDepth(), maxHexHistory)
	}
}

func TestHexViewClipboardCopyPaste(t *testing.T) {
	h, tree, cfg, _ := newHexTest(t, 700, 220)
	clip := &mockPlatform{}
	cfg.Platform = clip
	h.SetData([]byte{0x00, 0x01, 0x02, 0x03})
	h.SetEditable(true)
	id := h.ElementID()

	keyDown(tree, id, event.KeyA, event.Modifiers{Ctrl: true})
	keyDown(tree, id, event.KeyC, event.Modifiers{Ctrl: true})
	if clip.clipboard != "00 01 02 03" {
		t.Fatalf("copied %q, want %q", clip.clipboard, "00 01 02 03")
	}

	clip.clipboard = "0xDE, 0xAD BE EF"
	h.SetCursor(0)
	keyDown(tree, id, event.KeyV, event.Modifiers{Ctrl: true})
	if got := h.Data(); string(got) != string([]byte{0xDE, 0xAD, 0xBE, 0xEF}) {
		t.Errorf("paste produced % X, want DE AD BE EF", got)
	}
}

func TestParseHexString(t *testing.T) {
	cases := []struct {
		in   string
		want []byte
		ok   bool
	}{
		{"48656C6C6F", []byte("Hello"), true},
		{"48 65 6C 6C 6F", []byte("Hello"), true},
		{"0x48, 0x65\n0x6C", []byte("Hel"), true},
		{"", nil, false},
		{"GG", nil, false},
		{"ABC", nil, false},
	}
	for _, tc := range cases {
		got, ok := parseHexString(tc.in)
		if ok != tc.ok {
			t.Errorf("parseHexString(%q) ok=%v, want %v", tc.in, ok, tc.ok)
			continue
		}
		if ok && string(got) != string(tc.want) {
			t.Errorf("parseHexString(%q) = % X, want % X", tc.in, got, tc.want)
		}
	}
}

func TestHexViewSetDataDetachesAndWheelDirection(t *testing.T) {
	h, _, _, _ := newHexTest(t, 700, 120)
	src := make([]byte, 4096)
	h.SetData(src)
	src[0] = 0xFF
	if h.Data()[0] != 0 {
		t.Fatal("SetData kept the caller's slice; GUI/proxy would share memory")
	}
	h.HandleWheel(1)
	if h.ScrollY() <= 0 {
		t.Errorf("positive wheel delta should scroll toward later rows, got %f", h.ScrollY())
	}
	h.HandleWheel(-1)
	h.SetScrollY(1e9)
	if h.ScrollY() != h.maxScroll() {
		t.Errorf("SetScrollY did not clamp: %f vs max %f", h.ScrollY(), h.maxScroll())
	}
	h.ScrollToByte(3200)
	if h.ScrollY() != float32(200)*h.rowH {
		t.Errorf("ScrollToByte(3200) = %f, want %f", h.ScrollY(), float32(200)*h.rowH)
	}
}

// --- PlainTextView --------------------------------------------------------

// spanProbe records the colour and origin of every emitted glyph run so the
// syntax highlighting hook can be checked against the real draw path.
type spanProbe struct {
	texts  []string
	xs     []float32
	colors []uimath.Color
}

func (p *spanProbe) record(text string, x float32, c uimath.Color) {
	p.texts = append(p.texts, text)
	p.xs = append(p.xs, x)
	p.colors = append(p.colors, c)
}
func (p *spanProbe) DrawText(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, c uimath.Color, opacity float32) {
	p.record(text, x, c)
}
func (p *spanProbe) DrawTextZ(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, c uimath.Color, opacity float32, z int32) {
	p.record(text, x, c)
}
func (p *spanProbe) DrawTextTracked(_ *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, c uimath.Color, opacity float32, z int32, tracking float32) {
	p.record(text, x, c)
}
func (p *spanProbe) LineHeight(size float32) float32 { return size * 1.2 }
func (p *spanProbe) MeasureText(text string, size float32) float32 {
	return float32(len([]rune(text))) * size * 0.55
}

func (p *spanProbe) run(text string) (float32, uimath.Color, bool) {
	for i, s := range p.texts {
		if s == text {
			return p.xs[i], p.colors[i], true
		}
	}
	return 0, uimath.Color{}, false
}

func TestPlainTextViewHighlighterSplitsLineIntoColouredRuns(t *testing.T) {
	tree := newTestTree()
	probe := &spanProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	v := NewPlainTextView(tree, cfg)
	setBounds(tree, v, 0, 0, 600, 200)
	v.SetText("hello world")

	red := uimath.ColorHex("#ff0000")
	blue := uimath.ColorHex("#0000ff")
	var calls []string
	v.SetHighlighter(func(line int, text string) []PlainTextSpan {
		calls = append(calls, fmt.Sprintf("%d:%s", line, text))
		return []PlainTextSpan{
			{Start: 0, End: 5, Color: red},
			{Start: 6, End: 11, Color: blue},
		}
	})
	v.Draw(render.NewCommandBuffer())

	if len(calls) != 1 || calls[0] != "0:hello world" {
		t.Fatalf("highlighter calls = %v, want one call for the only visible line", calls)
	}
	xHello, cHello, ok := probe.run("hello")
	if !ok || cHello != red {
		t.Errorf("first span = %q / %v, want hello in red", "hello", cHello)
	}
	_, cGap, ok := probe.run(" ")
	if !ok || cGap != cfg.TextColor {
		t.Errorf("gap between spans should use the default text colour, got %v", cGap)
	}
	xWorld, cWorld, ok := probe.run("world")
	if !ok || cWorld != blue {
		t.Errorf("second span = %q / %v, want world in blue", "world", cWorld)
	}
	if xWorld <= xHello {
		t.Errorf("segments are not laid out left to right: %.1f vs %.1f", xHello, xWorld)
	}

	// Disabling the hook restores the single-run path.
	probe.texts, probe.xs, probe.colors = nil, nil, nil
	v.SetHighlighter(nil)
	v.Draw(render.NewCommandBuffer())
	if _, _, ok := probe.run("hello world"); !ok {
		t.Errorf("after disabling, emitted runs = %v, want one verbatim line", probe.texts)
	}
}

func TestPlainTextViewHighlighterClampsAndSkipsInvalidSpans(t *testing.T) {
	tree := newTestTree()
	probe := &spanProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	v := NewPlainTextView(tree, cfg)
	setBounds(tree, v, 0, 0, 600, 200)
	v.SetText("abcd")
	red := uimath.ColorHex("#ff0000")
	blue := uimath.ColorHex("#0000ff")
	v.SetHighlighter(func(int, string) []PlainTextSpan {
		return []PlainTextSpan{
			{Start: -10, End: 99, Color: red}, // clamped to the whole line
			{Start: 2, End: 2, Color: blue},   // empty, ignored
			{Start: 1, End: 3, Color: blue},   // overlaps, earlier span wins
		}
	})
	v.Draw(render.NewCommandBuffer())
	x, c, ok := probe.run("abcd")
	if !ok || c != red {
		t.Errorf("clamped span = %v / %v, want the whole line in red; runs=%v", x, c, probe.texts)
	}

	// A callback returning nothing must still paint the line.
	probe.texts, probe.xs, probe.colors = nil, nil, nil
	v.SetHighlighter(func(int, string) []PlainTextSpan { return nil })
	v.Draw(render.NewCommandBuffer())
	if _, _, ok := probe.run("abcd"); !ok {
		t.Errorf("empty span list dropped the line: %v", probe.texts)
	}
}

func newPlainTextTest(t *testing.T, width, height float32) (*PlainTextView, *core.Tree, *hexProbe) {
	t.Helper()
	tree := newTestTree()
	probe := &hexProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	v := NewPlainTextView(tree, cfg)
	setBounds(tree, v, 0, 0, width, height)
	return v, tree, probe
}

func TestPlainTextViewKeepsVerbatimLines(t *testing.T) {
	v, _, _ := newPlainTextTest(t, 600, 200)
	src := "HTTP/1.1 200 OK\n  indented\n\nlast"
	v.SetText(src)
	if v.Text() != src {
		t.Errorf("round trip changed the payload: %q", v.Text())
	}
	if v.LineCount() != 4 {
		t.Errorf("LineCount = %d, want 4", v.LineCount())
	}
	if got := v.Lines()[1]; got != "  indented" {
		t.Errorf("leading spaces were lost: %q", got)
	}
}

func TestPlainTextViewVirtualisesLongPayload(t *testing.T) {
	v, _, probe := newPlainTextTest(t, 600, 140)
	var sb strings.Builder
	for i := 0; i < 5000; i++ {
		sb.WriteString("line-")
		sb.WriteString(string(rune('A' + i%26)))
		if i < 4999 {
			sb.WriteByte('\n')
		}
	}
	v.SetText(sb.String())
	probe.texts = nil
	v.Draw(render.NewCommandBuffer())

	if len(probe.texts) > 30 {
		t.Errorf("emitted %d glyph runs for 5000 lines in a 140px viewport; virtualisation failed",
			len(probe.texts))
	}
	start, end := v.VisibleLines()
	if start != 0 || end-start > 12 {
		t.Errorf("VisibleLines = (%d,%d), expected a small window at the top", start, end)
	}

	v.ScrollToLine(2500)
	probe.texts = nil
	v.Draw(render.NewCommandBuffer())
	joined := strings.Join(probe.texts, "|")
	if !strings.Contains(joined, "2501") {
		t.Errorf("line numbers did not follow the scroll: %v", probe.texts)
	}
	start, _ = v.VisibleLines()
	if start < 2490 || start > 2510 {
		t.Errorf("VisibleLines start = %d after ScrollToLine(2500)", start)
	}
}

func TestPlainTextViewWheelAndKeyboard(t *testing.T) {
	v, tree, _ := newPlainTextTest(t, 600, 140)
	var sb strings.Builder
	// One very long line gives the horizontal axis a real scroll range.
	sb.WriteString(strings.Repeat("X", 1200))
	sb.WriteByte('\n')
	for i := 0; i < 200; i++ {
		sb.WriteString("payload\n")
	}
	v.SetText(sb.String())
	id := v.ElementID()

	v.HandleWheel(1)
	if v.ScrollY() <= 0 {
		t.Errorf("positive wheel delta should scroll down, got %f", v.ScrollY())
	}
	afterWheel := v.ScrollY()
	keyDown(tree, id, event.KeyPageDown, event.Modifiers{})
	if v.ScrollY() <= afterWheel {
		t.Error("PageDown did not advance the viewport")
	}
	keyDown(tree, id, event.KeyHome, event.Modifiers{})
	if v.ScrollY() != 0 {
		t.Errorf("Home should return to the top, got %f", v.ScrollY())
	}
	v.HandleWheelXY(1, 0)
	if v.ScrollX() <= 0 {
		t.Errorf("horizontal wheel should increase scrollX, got %f", v.ScrollX())
	}
}

func TestPlainTextViewPayloadUsesZeroTracking(t *testing.T) {
	tree := newTestTree()
	probe := &trackingProbe{}
	cfg := DefaultConfig()
	cfg.TextRenderer = probe
	v := NewPlainTextView(tree, cfg)
	setBounds(tree, v, 0, 0, 600, 200)
	v.SetText("alpha\nbeta")
	probe.texts, probe.zs = nil, nil
	probe.trackings, probe.trackedTexts = nil, nil
	v.Draw(render.NewCommandBuffer())

	found := 0
	for i, text := range probe.trackedTexts {
		if text != "alpha" && text != "beta" {
			continue
		}
		found++
		if probe.trackings[i] != 0 {
			t.Errorf("payload line %q used tracking %g; measureLongest() and maxScrollX() assume zero",
				text, probe.trackings[i])
		}
	}
	if found != 2 {
		t.Fatalf("expected both payload lines to be drawn, saw %d; texts=%v", found, probe.texts)
	}
}

func TestPlainTextViewDoesNotPaintHalfLine(t *testing.T) {
	v, tree, probe := newPlainTextTest(t, 600, 200)
	// Three whole rows plus a sliver: the fourth row would be clipped mid-glyph.
	setBounds(tree, v, 0, 0, 600, v.lineH*3+v.pad*2+1)
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "line-%d", i)
		if i < 99 {
			sb.WriteByte('\n')
		}
	}
	v.SetText(sb.String())
	probe.texts = nil
	v.Draw(render.NewCommandBuffer())

	start, end := v.VisibleLines()
	if end-start < 4 {
		t.Fatalf("viewport exposes %d row slots, need a partial row to test", end-start)
	}
	painted := 0
	for _, s := range probe.texts {
		if strings.HasPrefix(s, "line-") {
			painted++
		}
	}
	if painted >= end-start {
		t.Errorf("painted %d payload rows for %d visible slots; a clipped row should be skipped",
			painted, end-start)
	}
	_ = start
	if line := v.LineAt(v.Bounds().Y + v.Bounds().Height - 1); line >= 0 {
		t.Errorf("blank bottom strip reported line %d; hit testing must match the painted rows", line)
	}
}

func TestPlainTextViewLineNumbersAndZOrder(t *testing.T) {
	v, _, probe := newPlainTextTest(t, 600, 200)
	v.SetText("alpha\nbeta\ngamma")
	probe.texts = nil
	buf := render.NewCommandBuffer()
	v.Draw(buf)
	withNumbers := len(probe.texts)
	for _, z := range probe.zs {
		if z < plainTextZ {
			t.Errorf("glyph emitted at z=%d below gutter fill z=1", z)
		}
	}
	if !strings.Contains(strings.Join(probe.texts, "|"), "1") {
		t.Error("line numbers are missing")
	}

	v.SetShowLineNumbers(false)
	probe.texts = nil
	v.Draw(render.NewCommandBuffer())
	if len(probe.texts) >= withNumbers {
		t.Errorf("disabling line numbers did not reduce glyph runs: %d -> %d",
			withNumbers, len(probe.texts))
	}
}
