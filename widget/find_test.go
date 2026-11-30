package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

func newPlainFindTest(t *testing.T) (*PlainTextView, *core.Tree, *Config, *mockPlatform) {
	t.Helper()
	tree := newTestTree()
	cfg := DefaultConfig()
	cfg.TextRenderer = &hexProbe{}
	clip := &mockPlatform{}
	cfg.Platform = clip
	tv := NewPlainTextView(tree, cfg)
	setBounds(tree, tv, 0, 0, 400, 300)
	return tv, tree, cfg, clip
}

func newHexFindTest(t *testing.T) (*HexView, *core.Tree, *Config) {
	t.Helper()
	tree := newTestTree()
	cfg := DefaultConfig()
	cfg.TextRenderer = &hexProbe{}
	h := NewHexView(tree, cfg)
	setBounds(tree, h, 0, 0, 600, 300)
	return h, tree, cfg
}

// textPoint converts a (line, rune column) pair into a window-space point for
// mouse hit testing, using the same geometry the widget draws with.
func textPoint(tv *PlainTextView, line, col int) (float32, float32) {
	b := tv.Bounds()
	textX := b.X + tv.pad + tv.gutterWidth() - tv.scrollX
	cw := tv.columnOffset([]rune("x"), 1)
	return textX + float32(col)*cw + 1, b.Y + tv.pad + float32(line)*tv.lineH + 1
}

func plainMouse(tree *core.Tree, id core.ElementID, typ event.Type, x, y float32) {
	core.NewDispatcher(tree).Dispatch(id, &event.Event{
		Type: typ, Button: event.MouseButtonLeft, GlobalX: x, GlobalY: y,
	})
}

func TestPlainTextViewFindNavigation(t *testing.T) {
	tv, _, _, _ := newPlainFindTest(t)
	tv.SetText("GET /one\nget /two\nOTHER")
	var lastIndex, lastCount int
	calls := 0
	tv.OnFindMatch(func(i, n int) { lastIndex, lastCount, calls = i, n, calls+1 })

	if n := tv.Find("get"); n != 2 {
		t.Fatalf("case-insensitive hits %d, want 2", n)
	}
	if lastIndex != 0 || lastCount != 2 || calls != 1 {
		t.Fatalf("find callback %d/%d calls=%d", lastIndex, lastCount, calls)
	}
	if r, ok := tv.CurrentMatch(); !ok || r.Start.Line != 0 || r.Start.Column != 0 || r.End.Column != 3 {
		t.Fatalf("current match %+v ok=%v", r, ok)
	}
	if got := tv.SelectedText(); got != "GET" {
		t.Fatalf("selected %q, want GET", got)
	}

	pos, ok := tv.FindNext()
	if !ok || pos.Line != 1 || pos.Column != 0 {
		t.Fatalf("next %+v ok=%v", pos, ok)
	}
	if got := tv.SelectedText(); got != "get" {
		t.Fatalf("selected %q, want get", got)
	}
	pos, ok = tv.FindNext() // wraps
	if !ok || pos.Line != 0 {
		t.Fatalf("wrap %+v ok=%v", pos, ok)
	}
	pos, ok = tv.FindPrev() // wraps backwards
	if !ok || pos.Line != 1 {
		t.Fatalf("prev wrap %+v ok=%v", pos, ok)
	}

	tv.SetCaseSensitive(true)
	if n := tv.Find("get"); n != 1 {
		t.Fatalf("case-sensitive hits %d, want 1", n)
	}
	if n := tv.Find("GET"); n != 1 {
		t.Fatalf("case-sensitive GET hits %d, want 1", n)
	}
	tv.ClearFind()
	if tv.MatchCount() != 0 {
		t.Fatal("clear did not remove hits")
	}
	if _, ok := tv.FindNext(); ok {
		t.Fatal("FindNext succeeded after ClearFind")
	}
}

func TestPlainTextViewMouseSelectionAndCopy(t *testing.T) {
	tv, tree, _, clip := newPlainFindTest(t)
	tv.SetText("alpha beta\ngamma delta\nepsilon")
	var ranges []TextRange
	tv.OnSelectionChange(func(r TextRange, ok bool) {
		if ok {
			ranges = append(ranges, r)
		}
	})

	x0, y0 := textPoint(tv, 0, 0)
	x5, _ := textPoint(tv, 0, 5)
	plainMouse(tree, tv.ElementID(), event.MouseDown, x0, y0)
	plainMouse(tree, tv.ElementID(), event.MouseMove, x5, y0)
	plainMouse(tree, tv.ElementID(), event.MouseUp, x5, y0)
	if got := tv.SelectedText(); got != "alpha" {
		t.Fatalf("drag selection %q, want alpha", got)
	}
	if !tv.CopySelection() || clip.clipboard != "alpha" {
		t.Fatalf("clipboard %q", clip.clipboard)
	}
	if len(ranges) == 0 {
		t.Fatal("OnSelectionChange never fired")
	}

	// Multi-line selection keeps the original line break.
	x6, _ := textPoint(tv, 0, 6)
	xg, yg := textPoint(tv, 1, 5)
	plainMouse(tree, tv.ElementID(), event.MouseDown, x6, y0)
	plainMouse(tree, tv.ElementID(), event.MouseMove, xg, yg)
	plainMouse(tree, tv.ElementID(), event.MouseUp, xg, yg)
	if got := tv.SelectedText(); got != "beta\ngamma" {
		t.Fatalf("multi-line selection %q", got)
	}

	// Ctrl+A / Ctrl+C through the keyboard handler.
	core.NewDispatcher(tree).Dispatch(tv.ElementID(), &event.Event{
		Type: event.KeyDown, Key: event.KeyA, Modifiers: event.Modifiers{Ctrl: true},
	})
	if got := tv.SelectedText(); got != tv.Text() {
		t.Fatalf("select all %q", got)
	}
	core.NewDispatcher(tree).Dispatch(tv.ElementID(), &event.Event{
		Type: event.KeyDown, Key: event.KeyC, Modifiers: event.Modifiers{Ctrl: true},
	})
	if clip.clipboard != tv.Text() {
		t.Fatal("Ctrl+C did not copy the whole document")
	}
}

func TestPlainTextViewFindAndSelectionArePainted(t *testing.T) {
	tv, _, cfg, _ := newPlainFindTest(t)
	tv.SetText("alpha beta\ngamma beta")
	buf := render.NewCommandBuffer()
	tv.Draw(buf)
	if countColor(buf, cfg.WarningColor.WithAlpha(0.52)) != 0 {
		t.Fatal("unexpected find highlight before searching")
	}

	tv.Find("beta")
	buf.Reset()
	tv.Draw(buf)
	if n := countColor(buf, cfg.WarningColor.WithAlpha(0.52)); n != 1 {
		t.Fatalf("current match highlights %d, want 1", n)
	}
	if n := countColor(buf, cfg.WarningColor.WithAlpha(0.24)); n != 1 {
		t.Fatalf("other match highlights %d, want 1", n)
	}
	if n := countColor(buf, cfg.PrimaryColor.WithAlpha(0.26)); n != 1 {
		t.Fatalf("selection highlights %d, want 1", n)
	}
}

func TestHexViewGoToOffsetAndFind(t *testing.T) {
	h, _, _ := newHexFindTest(t)
	h.SetData([]byte{0x00, 0xAB, 0xCD, 0x11, 0xAB, 0xCD, 0x22, 0xAB, 0xCD})

	if h.GoToOffset(-1) || h.GoToOffset(99) {
		t.Fatal("out-of-range offset accepted")
	}
	if !h.GoToOffset(7) || h.Cursor() != 7 {
		t.Fatalf("GoToOffset cursor %d", h.Cursor())
	}

	idx, count, calls := -1, -1, 0
	h.OnFindMatch(func(i, n int) { idx, count, calls = i, n, calls+1 })
	if n := h.FindBytes([]byte{0xAB, 0xCD}); n != 3 {
		t.Fatalf("FindBytes hits %d, want 3", n)
	}
	if idx != 0 || count != 3 || calls != 1 {
		t.Fatalf("find callback %d/%d calls=%d", idx, count, calls)
	}
	if s, e, ok := h.CurrentMatch(); !ok || s != 1 || e != 3 {
		t.Fatalf("first match %d..%d ok=%v", s, e, ok)
	}
	if got := h.SelectedBytes(); len(got) != 2 || got[0] != 0xAB || got[1] != 0xCD {
		t.Fatalf("selected bytes % x", got)
	}

	if s, ok := h.NextMatch(); !ok || s != 4 {
		t.Fatalf("next %d ok=%v", s, ok)
	}
	if s, ok := h.NextMatch(); !ok || s != 7 {
		t.Fatalf("second next %d ok=%v", s, ok)
	}
	if s, ok := h.NextMatch(); !ok || s != 1 {
		t.Fatalf("wrap %d ok=%v", s, ok)
	}
	if s, ok := h.PrevMatch(); !ok || s != 7 {
		t.Fatalf("prev wrap %d ok=%v", s, ok)
	}

	if n := h.FindHexString("AB CD"); n != 3 {
		t.Fatalf("FindHexString hits %d, want 3", n)
	}
	if got := h.FindPattern(); len(got) != 2 || got[0] != 0xAB {
		t.Fatalf("FindPattern % x", got)
	}
	// Mutating the caller's slice must not change the stored pattern.
	pattern := []byte{0xAB, 0xCD}
	h.FindBytes(pattern)
	pattern[0] = 0xFF
	if got := h.FindPattern(); got[0] != 0xAB {
		t.Fatal("FindBytes kept a reference to the caller's slice")
	}

	// Replacing data invalidates stale hit offsets.
	h.SetData([]byte{0x01, 0x02})
	if h.MatchCount() != 0 {
		t.Fatal("SetData left stale matches")
	}
	if _, ok := h.NextMatch(); ok {
		t.Fatal("NextMatch succeeded with no matches")
	}
	h.ClearFind()
	if len(h.FindPattern()) != 0 {
		t.Fatal("ClearFind kept the pattern")
	}
}

func TestHexViewFindHighlightsArePainted(t *testing.T) {
	h, _, cfg := newHexFindTest(t)
	h.SetData([]byte{0xAB, 0xCD, 0x00, 0xAB, 0xCD})
	buf := render.NewCommandBuffer()
	h.Draw(buf)
	if countColor(buf, cfg.WarningColor.WithAlpha(0.55)) != 0 {
		t.Fatal("match highlight painted before searching")
	}
	h.FindBytes([]byte{0xAB, 0xCD})
	buf.Reset()
	h.Draw(buf)
	// One current hit plus one other hit, each mirrored into hex and ASCII.
	if n := countColor(buf, cfg.WarningColor.WithAlpha(0.55)); n != 2 {
		t.Fatalf("current highlights %d, want 2", n)
	}
	if n := countColor(buf, cfg.WarningColor.WithAlpha(0.26)); n != 2 {
		t.Fatalf("other highlights %d, want 2", n)
	}
}

func countColor(buf *render.CommandBuffer, clr uimath.Color) int {
	n := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == clr {
			n++
		}
	}
	return n
}

func TestHexViewEditInvalidatesFind(t *testing.T) {
	h, tree, _ := newHexFindTest(t)
	h.SetData([]byte{0xAB, 0xCD, 0xAB, 0xCD})
	h.FindBytes([]byte{0xAB, 0xCD})
	if h.MatchCount() != 2 {
		t.Fatalf("hits %d", h.MatchCount())
	}
	h.SetEditable(true)
	core.NewDispatcher(tree).Dispatch(h.ElementID(), &event.Event{
		Type: event.KeyPress, Char: 'F',
	})
	if h.MatchCount() != 0 {
		t.Fatal("an edit left stale match offsets")
	}
}
