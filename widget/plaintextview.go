package widget

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	"github.com/kasuganosora/ui/layout"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// TextPosition is a zero-based line and rune column inside a PlainTextView.
// Columns count runes, not bytes, so UTF-8 payloads keep their hit targets
// aligned with the drawn glyphs.
type TextPosition struct {
	Line   int
	Column int
}

// TextRange is a half-open [Start, End) span in document order. A range whose
// Start equals End is empty.
type TextRange struct {
	Start TextPosition
	End   TextPosition
}

func (r TextRange) empty() bool {
	return r.Start.Line == r.End.Line && r.Start.Column == r.End.Column
}

func textPosLess(a, b TextPosition) bool {
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Column < b.Column
}

type textHit struct {
	line, start, end int
}

// PlainTextSpan colours a run of one line. Start/End are half-open rune
// columns, matching TextPosition, so a multi-byte payload cannot split a
// glyph. The widget clamps out-of-range spans and ignores empty ones.
type PlainTextSpan struct {
	Start int
	End   int
	Color uimath.Color
}

// plainTextZ is one above the highest fill inside PlainTextView (gutter z=1).
const plainTextZ int32 = 2

// PlainTextView is a read-only, virtualised plain-text surface for long
// payloads such as HTTP headers, response bodies and logs.
//
// The existing TextView renders a markdown subset and reflows its content;
// TextArea is an editable input with no scrolling at all. Neither can show a
// captured payload verbatim, which is why this widget keeps the original line
// breaks, adds optional line numbers and emits only the visible lines.
type PlainTextView struct {
	Base

	lines           []string
	lineH           float32
	pad             float32
	scrollY         float32
	scrollX         float32
	edgeY           ScrollEdge
	showLineNumbers bool
	focused         bool
	longestW        float32
	onLineClick     func(line int)
	onSelection     func(r TextRange, ok bool)

	// Selection and find state. Both are expressed in rune columns so a
	// multi-byte payload cannot split a glyph when highlighted or copied.
	selAnchor   TextPosition
	selCursor   TextPosition
	selActive   bool
	selecting   bool
	findTerm    string
	findFold    bool
	findHits    []textHit
	findIndex   int
	onFindMatch func(index, count int)

	// Optional syntax colouring. The widget owns no grammar: hosts supply a
	// callback that returns coloured runs for one line. It is invoked only for
	// lines that are actually painted.
	highlighter func(line int, text string) []PlainTextSpan
}

// NewPlainTextView creates an empty read-only text surface.
func NewPlainTextView(tree *core.Tree, cfg *Config) *PlainTextView {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	lineH := cfg.Leading(cfg.FontSizeSm)
	if lineH < cfg.FontSizeSm*1.1 {
		lineH = cfg.FontSizeSm * 1.1
	}
	t := &PlainTextView{
		Base:            NewBase(tree, core.TypeCustom, cfg),
		lineH:           lineH,
		pad:             cfg.SpaceSM,
		showLineNumbers: true,
		findFold:        true,
		findIndex:       -1,
	}

	t.style.Display = layout.DisplayBlock
	t.style.Overflow = layout.OverflowScroll
	t.style.WhiteSpace = layout.WhiteSpacePre
	t.style.Height = layout.Px(t.PreferredHeight())

	tree.SetFocusable(t.id, true)
	tree.AddHandler(t.id, event.MouseWheel, func(e *event.Event) {
		t.HandleWheelXY(e.WheelDX, e.WheelDY)
	})
	tree.AddHandler(t.id, event.MouseDown, func(e *event.Event) {
		if !targetPhase(e) || e.Button != event.MouseButtonLeft {
			return
		}
		tree.SetFocused(t.id, true)
		if line := t.LineAt(e.GlobalY); line >= 0 {
			if t.onLineClick != nil {
				t.onLineClick(line)
			}
		}
		pos := t.positionAt(e.GlobalX, e.GlobalY)
		if !e.Modifiers.Shift || !t.selActive {
			t.selAnchor = pos
		}
		t.selCursor = pos
		t.selActive = true
		t.selecting = true
		t.emitSelection()
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.MouseMove, func(e *event.Event) {
		if !t.selecting {
			return
		}
		pos := t.positionAt(e.GlobalX, e.GlobalY)
		if pos == t.selCursor {
			return
		}
		t.selCursor = pos
		t.emitSelection()
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.MouseUp, func(e *event.Event) {
		if e.Button == event.MouseButtonLeft {
			t.selecting = false
		}
	})
	tree.AddHandler(t.id, event.Focus, func(e *event.Event) {
		t.focused = true
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.Blur, func(e *event.Event) {
		t.focused = false
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.KeyDown, func(e *event.Event) {
		if !targetPhase(e) {
			return
		}
		if e.Modifiers.Ctrl || e.Modifiers.Super {
			switch e.Key {
			case event.KeyC:
				if t.CopySelection() {
					e.StopPropagation()
				}
				return
			case event.KeyA:
				t.SelectAll()
				e.StopPropagation()
				return
			}
		}
		page := int(t.viewportHeight()/t.lineH) * int(t.lineH)
		if page < int(t.lineH) {
			page = int(t.lineH)
		}
		switch e.Key {
		case event.KeyArrowDown:
			t.scrollBy(t.lineH)
		case event.KeyArrowUp:
			t.scrollBy(-t.lineH)
		case event.KeyPageDown:
			t.scrollBy(float32(page))
		case event.KeyPageUp:
			t.scrollBy(float32(-page))
		case event.KeyHome:
			t.SetScrollY(0)
		case event.KeyEnd:
			t.SetScrollY(t.maxScrollY())
		default:
			return
		}
		e.StopPropagation()
	})
	return t
}

// --- public API -----------------------------------------------------------

// SetText replaces the content. Lines are kept verbatim, including empty ones.
func (t *PlainTextView) SetText(s string) {
	t.lines = strings.Split(s, "\n")
	t.scrollY, t.scrollX = 0, 0
	t.edgeY.Reset()
	t.selActive = false
	t.selecting = false
	t.rebuildFind()
	t.measureLongest()
	t.tree.MarkDirty(t.id)
}

// Text returns the original content.
func (t *PlainTextView) Text() string { return strings.Join(t.lines, "\n") }

// Lines returns a detached copy of the line slice.
func (t *PlainTextView) Lines() []string { return append([]string(nil), t.lines...) }

func (t *PlainTextView) LineCount() int { return len(t.lines) }
func (t *PlainTextView) SetShowLineNumbers(v bool) {
	t.showLineNumbers = v
	// The gutter width changed, so the horizontal range changed too.
	t.scrollX = clampScrollValue(t.scrollX, 0, t.maxScrollX())
	t.tree.MarkDirty(t.id)
}
func (t *PlainTextView) ShowLineNumbers() bool    { return t.showLineNumbers }
func (t *PlainTextView) OnLineClick(fn func(int)) { t.onLineClick = fn }

// SetHighlighter installs a per-line colouring callback, or disables
// highlighting when fn is nil. Unlike word wrapping, this does not change the
// line model: selection, find hits and pointer hit testing still address the
// original logical lines and rune columns.
func (t *PlainTextView) SetHighlighter(fn func(line int, text string) []PlainTextSpan) {
	t.highlighter = fn
	t.tree.MarkDirty(t.id)
}
func (t *PlainTextView) ScrollY() float32     { return t.scrollY }
func (t *PlainTextView) ScrollX() float32     { return t.scrollX }
func (t *PlainTextView) TotalHeight() float32 { return float32(len(t.lines)) * t.lineH }

// PreferredHeight is the viewport height AutoLayout should reserve. The full
// payload can be thousands of lines tall; the widget scrolls inside a fixed
// viewport instead of growing the page.
func (t *PlainTextView) PreferredHeight() float32 { return t.lineH*18 + t.pad*2 }

// HandleWheel keeps the single-axis gesture API used by the other virtual
// surfaces in this package.
func (t *PlainTextView) HandleWheel(dy float32) { t.HandleWheelXY(0, dy) }

// HandleWheelXY handles vertical and horizontal wheel deltas. A positive dy
// moves toward later lines, matching VirtualGrid/HexView.
func (t *PlainTextView) HandleWheelXY(dx, dy float32) {
	if dy != 0 {
		t.scrollY = applyScrollGesture(&t.edgeY, t.scrollY, dy*t.lineH*3, 0,
			t.maxScrollY(), t.viewportHeight(), t.config.Animate())
	}
	if dx != 0 {
		t.scrollX = clampScrollValue(t.scrollX+dx*t.charWidth()*8, 0, t.maxScrollX())
	}
	if dx != 0 || dy != 0 {
		t.tree.MarkDirty(t.id)
	}
}

// SetScrollY is a programmatic vertical jump with no rubber-banding.
func (t *PlainTextView) SetScrollY(y float32) {
	t.edgeY.Reset()
	t.scrollY = clampScrollValue(y, 0, t.maxScrollY())
	t.tree.MarkDirty(t.id)
}

// SetScrollX is a programmatic horizontal jump.
func (t *PlainTextView) SetScrollX(x float32) {
	t.scrollX = clampScrollValue(x, 0, t.maxScrollX())
	t.tree.MarkDirty(t.id)
}

// ScrollToLine reveals a zero-based line without changing horizontal offset.
func (t *PlainTextView) ScrollToLine(n int) {
	t.SetScrollY(float32(clampInt(n, 0, maxInt(0, len(t.lines)-1))) * t.lineH)
}

// LineAt returns the zero-based line under a window-space Y, or -1.
func (t *PlainTextView) LineAt(gy float32) int {
	b := t.Bounds()
	if b.IsEmpty() {
		return -1
	}
	n := int((gy - b.Y - t.pad + t.scrollY) / t.lineH)
	if n < 0 || n >= len(t.lines) {
		return -1
	}
	// A partially visible row is never painted, so it must not be clickable
	// either: the strip below the last whole line is blank by design.
	rowBottom := b.Y + t.pad + float32(n)*t.lineH - t.scrollY + t.lineH
	if rowBottom > b.Y+b.Height {
		return -1
	}
	return n
}

// VisibleLines returns the inclusive range of lines currently in the viewport.
// It is the observable counterpart of the virtualisation: tests can prove a
// huge payload never emits commands for off-screen lines.
func (t *PlainTextView) VisibleLines() (start, end int) {
	if len(t.lines) == 0 {
		return 0, 0
	}
	start = int(t.scrollY / t.lineH)
	if start < 0 {
		start = 0
	}
	end = int((t.scrollY+t.viewportHeight())/t.lineH) + 1
	if end > len(t.lines) {
		end = len(t.lines)
	}
	return start, end
}

func (t *PlainTextView) scrollBy(delta float32) {
	t.edgeY.Reset()
	t.scrollY = clampScrollValue(t.scrollY+delta, 0, t.maxScrollY())
	t.tree.MarkDirty(t.id)
}

// --- find / selection -----------------------------------------------------

// OnSelectionChange fires whenever the selected range changes. ok is false
// when the selection was cleared. The range is a value, so callers can keep it.
func (t *PlainTextView) OnSelectionChange(fn func(r TextRange, ok bool)) {
	t.onSelection = fn
}

// OnFindMatch fires after Find/FindNext/FindPrev with the current zero-based
// match index and the total count. It lets a host render "3 / 12" without
// polling the widget.
func (t *PlainTextView) OnFindMatch(fn func(index, count int)) { t.onFindMatch = fn }

// SetCaseSensitive controls whether Find folds case. Case-insensitive is the
// default, matching the way HTTP headers and JSON keys are usually searched.
func (t *PlainTextView) SetCaseSensitive(v bool) {
	t.findFold = !v
	// findHits is built from the folded haystack; changing the policy
	// without rebuilding leaves MatchCount and the highlights stale.
	t.rebuildFind()
	t.tree.MarkDirty(t.id)
}

// CaseSensitive reports whether Find compares case exactly.
func (t *PlainTextView) CaseSensitive() bool { return !t.findFold }

// Find highlights every occurrence of term and selects the first one. It
// returns the number of matches; an empty term clears the search. Matching is
// case-insensitive unless SetCaseSensitive(true) was called.
func (t *PlainTextView) Find(term string) int {
	t.findTerm = term
	t.rebuildFind()
	t.tree.MarkDirty(t.id)
	if len(t.findHits) == 0 {
		return 0
	}
	t.focusFind(0)
	return len(t.findHits)
}

// FindNext wraps to the first match after the last one. It returns the matched
// position and false when there is nothing to find.
func (t *PlainTextView) FindNext() (TextPosition, bool) {
	if len(t.findHits) == 0 {
		return TextPosition{}, false
	}
	return t.focusFind((t.findIndex + 1) % len(t.findHits))
}

// FindPrev wraps to the last match before the first one.
func (t *PlainTextView) FindPrev() (TextPosition, bool) {
	if len(t.findHits) == 0 {
		return TextPosition{}, false
	}
	return t.focusFind((t.findIndex - 1 + len(t.findHits)) % len(t.findHits))
}

func (t *PlainTextView) MatchCount() int { return len(t.findHits) }

// CurrentMatch returns the highlighted occurrence as a text range.
func (t *PlainTextView) CurrentMatch() (TextRange, bool) {
	if t.findIndex < 0 || t.findIndex >= len(t.findHits) {
		return TextRange{}, false
	}
	return t.hitRange(t.findHits[t.findIndex]), true
}

// ClearFind removes all match highlights without touching the selection.
func (t *PlainTextView) ClearFind() {
	t.findTerm = ""
	t.findHits = nil
	t.findIndex = -1
	t.tree.MarkDirty(t.id)
}

func (t *PlainTextView) rebuildFind() {
	t.findHits = nil
	t.findIndex = -1
	if t.findTerm == "" {
		return
	}
	needle := []rune(t.fold(t.findTerm))
	for li, line := range t.lines {
		hay := []rune(t.fold(line))
		for c := 0; c+len(needle) <= len(hay); {
			matched := true
			for k := range needle {
				if hay[c+k] != needle[k] {
					matched = false
					break
				}
			}
			if matched {
				t.findHits = append(t.findHits, textHit{line: li, start: c, end: c + len(needle)})
				c += len(needle) // non-overlapping occurrences
			} else {
				c++
			}
		}
	}
}

func (t *PlainTextView) fold(s string) string {
	if !t.findFold {
		return s
	}
	return strings.Map(unicode.ToLower, s)
}

func (t *PlainTextView) hitRange(h textHit) TextRange {
	return TextRange{
		Start: TextPosition{Line: h.line, Column: h.start},
		End:   TextPosition{Line: h.line, Column: h.end},
	}
}

func (t *PlainTextView) focusFind(i int) (TextPosition, bool) {
	if i < 0 || i >= len(t.findHits) {
		return TextPosition{}, false
	}
	t.findIndex = i
	r := t.hitRange(t.findHits[i])
	t.selAnchor, t.selCursor, t.selActive = r.Start, r.End, true
	t.ScrollToLine(r.Start.Line)
	t.emitSelection()
	t.tree.MarkDirty(t.id)
	if t.onFindMatch != nil {
		t.onFindMatch(i, len(t.findHits))
	}
	return r.Start, true
}

// Selection returns the normalised (start before end) selected range.
func (t *PlainTextView) Selection() (TextRange, bool) {
	if !t.selActive {
		return TextRange{}, false
	}
	a, b := t.selAnchor, t.selCursor
	if textPosLess(b, a) {
		a, b = b, a
	}
	r := TextRange{Start: a, End: b}
	return r, !r.empty()
}

// SetSelection highlights an explicit range and scrolls its start into view.
func (t *PlainTextView) SetSelection(r TextRange) {
	if len(t.lines) > 0 {
		last := len(t.lines) - 1
		r.Start.Line = clampInt(r.Start.Line, 0, last)
		r.End.Line = clampInt(r.End.Line, 0, last)
	}
	t.selAnchor, t.selCursor, t.selActive = r.Start, r.End, true
	t.ScrollToLine(r.Start.Line)
	t.emitSelection()
	t.tree.MarkDirty(t.id)
}

// ClearSelection removes the highlight.
func (t *PlainTextView) ClearSelection() {
	t.selActive = false
	t.selecting = false
	t.emitSelection()
	t.tree.MarkDirty(t.id)
}

// SelectAll highlights the whole document.
func (t *PlainTextView) SelectAll() {
	if len(t.lines) == 0 {
		return
	}
	last := len(t.lines) - 1
	t.selAnchor = TextPosition{Line: 0, Column: 0}
	t.selCursor = TextPosition{Line: last, Column: len([]rune(t.lines[last]))}
	t.selActive = true
	t.emitSelection()
	t.tree.MarkDirty(t.id)
}

// SelectedText returns the highlighted text with original line breaks intact.
func (t *PlainTextView) SelectedText() string {
	r, ok := t.Selection()
	if !ok {
		return ""
	}
	if len(t.lines) == 0 {
		return ""
	}
	var sb strings.Builder
	for li := clampInt(r.Start.Line, 0, len(t.lines)-1); li <= r.End.Line && li < len(t.lines); li++ {
		runes := []rune(t.lines[li])
		from, to := 0, len(runes)
		if li == r.Start.Line {
			from = clampInt(r.Start.Column, 0, len(runes))
		}
		if li == r.End.Line {
			to = clampInt(r.End.Column, 0, len(runes))
		}
		if to < from {
			to = from
		}
		if li > r.Start.Line {
			sb.WriteByte('\n')
		}
		sb.WriteString(string(runes[from:to]))
	}
	return sb.String()
}

// CopySelection writes the highlighted text to the host clipboard. It returns
// false when the host has no clipboard or nothing is selected.
func (t *PlainTextView) CopySelection() bool {
	if t.config.Platform == nil {
		return false
	}
	s := t.SelectedText()
	if s == "" {
		return false
	}
	t.config.Platform.SetClipboardText(s)
	return true
}

func (t *PlainTextView) emitSelection() {
	if t.onSelection == nil {
		return
	}
	r, ok := t.Selection()
	t.onSelection(r, ok)
}

// positionAt maps a window-space point to a text position. Lines outside the
// viewport clamp to the first/last line; columns clamp to the line length.
func (t *PlainTextView) positionAt(gx, gy float32) TextPosition {
	if len(t.lines) == 0 {
		return TextPosition{}
	}
	line := t.LineAt(gy)
	if line < 0 {
		if gy < t.Bounds().Y {
			line = 0
		} else {
			line = len(t.lines) - 1
		}
	}
	runes := []rune(t.lines[line])
	rel := gx - (t.Bounds().X + t.pad + t.gutterWidth() - t.scrollX)
	// Binary search keeps a 10k-column line cheap: each probe measures one
	// prefix with the same renderer that draws the glyphs.
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if t.columnOffset(runes, mid) <= rel {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return TextPosition{Line: line, Column: lo}
}

// columnOffset is the drawn width of the first col runes, measured with zero
// tracking — the same convention as emitTextExact in Draw.
func (t *PlainTextView) columnOffset(runes []rune, col int) float32 {
	if col <= 0 {
		return 0
	}
	if t.config.TextRenderer != nil {
		if w := t.config.TextRenderer.MeasureText(string(runes[:col]), t.config.FontSizeSm); w > 0 {
			return w
		}
	}
	return float32(col) * t.charWidth()
}

// --- geometry -------------------------------------------------------------

func (t *PlainTextView) charWidth() float32 {
	if t.config.TextRenderer != nil {
		if w := t.config.TextRenderer.MeasureText("0", t.config.FontSizeSm); w > 0 {
			return w
		}
	}
	return t.config.FontSizeSm * 0.55
}

func (t *PlainTextView) measureLongest() {
	cw := t.charWidth()
	t.longestW = 0
	for _, line := range t.lines {
		w := float32(len([]rune(line))) * cw
		if t.config.TextRenderer != nil {
			w = t.config.TextRenderer.MeasureText(line, t.config.FontSizeSm)
		}
		if w > t.longestW {
			t.longestW = w
		}
	}
}

func (t *PlainTextView) gutterWidth() float32 {
	if !t.showLineNumbers || len(t.lines) == 0 {
		return 0
	}
	digits := len(strconv.Itoa(len(t.lines)))
	return t.charWidth()*float32(digits+2) + t.pad
}

func (t *PlainTextView) viewportHeight() float32 {
	v := t.Bounds().Height - t.pad*2
	if v < t.lineH {
		v = t.lineH
	}
	return v
}

func (t *PlainTextView) viewportWidth() float32 {
	v := t.Bounds().Width - t.pad*2 - t.gutterWidth()
	if v < t.charWidth() {
		v = t.charWidth()
	}
	return v
}

func (t *PlainTextView) maxScrollY() float32 {
	m := t.TotalHeight() - t.viewportHeight()
	if m < 0 {
		return 0
	}
	return m
}

func (t *PlainTextView) maxScrollX() float32 {
	m := t.longestW - t.viewportWidth()
	if m < 0 {
		return 0
	}
	return m
}

func (t *PlainTextView) settleScroll() {
	if next, changed := settleScrollGesture(&t.edgeY, t.scrollY, 0,
		t.maxScrollY(), t.viewportHeight()); changed {
		t.scrollY = next
		t.tree.MarkDirty(t.id)
	}
}

// --- drawing --------------------------------------------------------------

// paintHighlights emits find matches and the selection for one visible line.
// Everything lands at z=1; glyphs are z=2, so the text stays readable on top
// of its own highlight. Stable z-sorting keeps matches below the selection
// when both cover the same run of text.
func (t *PlainTextView) paintHighlights(buf *render.CommandBuffer, cfg *Config, li int, y, textX float32) {
	hasFind := len(t.findHits) > 0
	sel, hasSel := t.Selection()
	if !hasFind && !hasSel {
		return
	}
	runes := []rune(t.lines[li])
	span := func(from, to int) (float32, float32) {
		x0 := textX + t.columnOffset(runes, from)
		x1 := textX + t.columnOffset(runes, to)
		return x0, x1 - x0
	}
	fill := func(from, to int, clr uimath.Color) {
		if to <= from {
			return
		}
		x, w := span(from, to)
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(x, y, w, t.lineH),
			FillColor: clr,
		}, 1, 1)
	}
	if hasFind {
		match := cfg.WarningColor
		match.A = 0.24
		current := cfg.WarningColor
		current.A = 0.52
		for i, hit := range t.findHits {
			if hit.line != li {
				continue
			}
			clr := match
			if i == t.findIndex {
				clr = current
			}
			fill(hit.start, hit.end, clr)
		}
	}
	if hasSel && li >= sel.Start.Line && li <= sel.End.Line {
		from, to := 0, len(runes)
		if li == sel.Start.Line {
			from = clampInt(sel.Start.Column, 0, len(runes))
		}
		if li == sel.End.Line {
			to = clampInt(sel.End.Column, 0, len(runes))
		}
		if to > from {
			fill(from, to, cfg.PrimaryColor.WithAlpha(0.26))
		} else if li != sel.End.Line {
			// An empty line inside a multi-line selection still needs a mark.
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(textX, y, t.charWidth()*0.5, t.lineH),
				FillColor: cfg.PrimaryColor.WithAlpha(0.26),
			}, 1, 1)
		}
	}
}

// emitHighlighted paints one line as a sequence of coloured runs. Segments
// are emitted with the same zero-tracking helper as the unhighlighted path,
// so their x offsets line up exactly with selection and find highlights.
func (t *PlainTextView) emitHighlighted(buf *render.CommandBuffer, cfg *Config, li int, line string, x, y, size float32) {
	runes := []rune(line)
	spans := t.highlighter(li, line)
	clean := make([]PlainTextSpan, 0, len(spans))
	for _, s := range spans {
		if s.Start < 0 {
			s.Start = 0
		}
		if s.End > len(runes) {
			s.End = len(runes)
		}
		if s.Start >= s.End {
			continue
		}
		clean = append(clean, s)
	}
	if len(clean) == 0 {
		emitTextExact(cfg, buf, line, x, y, size, 0, cfg.TextColor, 1, plainTextZ)
		return
	}
	sort.SliceStable(clean, func(a, b int) bool { return clean[a].Start < clean[b].Start })

	cursor := 0
	for _, s := range clean {
		if s.End <= cursor {
			continue // overlapping spans: the earlier one wins
		}
		if s.Start < cursor {
			s.Start = cursor
		}
		if s.Start > cursor {
			emitTextExact(cfg, buf, string(runes[cursor:s.Start]),
				x+t.columnOffset(runes, cursor), y, size, 0, cfg.TextColor, 1, plainTextZ)
		}
		emitTextExact(cfg, buf, string(runes[s.Start:s.End]),
			x+t.columnOffset(runes, s.Start), y, size, 0, s.Color, 1, plainTextZ)
		cursor = s.End
	}
	if cursor < len(runes) {
		emitTextExact(cfg, buf, string(runes[cursor:]),
			x+t.columnOffset(runes, cursor), y, size, 0, cfg.TextColor, 1, plainTextZ)
	}
}

func (t *PlainTextView) Draw(buf *render.CommandBuffer) {
	b := t.Bounds()
	if b.IsEmpty() {
		return
	}
	cfg := t.config
	t.settleScroll()
	buf.PushClip(b)

	border := cfg.BorderColor
	if t.focused {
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
	gutter := t.gutterWidth()
	textX := b.X + t.pad + gutter - t.scrollX
	if gutter > 0 {
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(b.X+gutter-1, b.Y, 1, b.Height),
			FillColor: cfg.Hairline(),
		}, 1, 1)
	}

	start, end := t.VisibleLines()
	for i := start; i < end; i++ {
		y := b.Y + t.pad + float32(i)*t.lineH - t.scrollY
		// Never paint a half line: clipping a glyph box at the bottom border
		// reads as a corrupted row. The next scroll tick reveals it whole.
		if y+t.lineH <= b.Y || y+t.lineH > b.Y+b.Height {
			continue
		}
		t.paintHighlights(buf, cfg, i, y, textX)
		if gutter > 0 {
			emitCaptionText(cfg, buf, strconv.Itoa(i+1), b.X+t.pad, y+(t.lineH-lh)/2,
				size, gutter, cfg.TextSecondaryColor, 1, plainTextZ)
		}
		if t.lines[i] != "" {
			// maxW=0 disables wrapping: long payload lines stay one line and
			// are clipped to the viewport, with horizontal scrolling available.
			// Zero tracking keeps the drawn width equal to measureLongest(), so
			// maxScrollX() can actually reach the end of a 1200-byte line.
			baseline := y + (t.lineH-lh)/2
			if t.highlighter == nil {
				emitTextExact(cfg, buf, t.lines[i], textX, baseline,
					size, 0, cfg.TextColor, 1, plainTextZ)
			} else {
				t.emitHighlighted(buf, cfg, i, t.lines[i], textX, baseline, size)
			}
		}
	}
	buf.PopClip()
}
