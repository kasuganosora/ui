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

func TestHexViewUndo(t *testing.T) {
	h, tree, _, _ := newHexTest(t, 700, 220)
	h.SetData([]byte{0x12})
	h.SetEditable(true)
	id := h.ElementID()
	press(tree, id, 'F')
	press(tree, id, 'F')
	if got := h.Data()[0]; got != 0xFF {
		t.Fatalf("setup failed: %02X", got)
	}
	keyDown(tree, id, event.KeyZ, event.Modifiers{Ctrl: true})
	// Undo is per nibble: the second 'F' changed F2 -> FF, so one step
	// restores the whole buffer to F2.
	if got := h.Data()[0]; got != 0xF2 {
		t.Errorf("one undo should restore F2, got %02X", got)
	}
	keyDown(tree, id, event.KeyZ, event.Modifiers{Ctrl: true})
	if got := h.Data()[0]; got != 0x12 {
		t.Errorf("second undo should restore 12, got %02X", got)
	}
	if h.Undo() {
		t.Error("undo stack should be empty")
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
