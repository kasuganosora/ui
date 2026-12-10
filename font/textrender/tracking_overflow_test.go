package textrender

import (
	"strings"
	"testing"

	"github.com/kasuganosora/ui/font"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// A long caption with positive letter spacing used to push its truncation
// ellipsis past MaxWidth: shaping measured plain advances while the renderer
// added Tracking per emitted glyph. That is how a "…" ended up sitting on a
// table column divider instead of inside the cell's reading gutter.
func TestTrackedTruncationStaysInsideMaxWidth(t *testing.T) {
	r, id := setup(t)
	defer r.Destroy()

	const (
		size     float32 = 10.0
		maxWidth float32 = 400.0
		originX  float32 = 40.0
		tracking float32 = 0.3 // Config.Tracking(10)
	)
	text := strings.Repeat("x", 200)

	draw := func(spacing float32) []render.GlyphInstance {
		buf := render.NewCommandBuffer()
		r.DrawText(buf, text, DrawOptions{
			ShapeOpts: font.ShapeOptions{
				FontID: id, FontSize: size, MaxWidth: maxWidth,
				Truncate: font.TruncateChar, MaxLines: 1,
			},
			OriginX: originX, OriginY: 20, Tracking: spacing,
			Color: uimath.Color{R: 1, G: 1, B: 1, A: 1}, Opacity: 1,
		})
		cmds := buf.Commands()
		if len(cmds) != 1 || cmds[0].Text == nil {
			t.Fatalf("expected one TextCmd, got %d", len(cmds))
		}
		return cmds[0].Text.Glyphs
	}

	glyphs := draw(tracking)
	plain := draw(0)
	if len(glyphs) == 0 || len(glyphs) >= len(text) {
		t.Fatalf("text should be truncated to one line, got %d glyphs", len(glyphs))
	}
	right := originX + maxWidth
	if last := glyphs[len(glyphs)-1]; last.X+last.Width > right+1 {
		t.Errorf("tracked ellipsis ends at %.1f, past the %.1f text box", last.X+last.Width, right)
	}
	if p := plain[len(plain)-1]; p.X+p.Width > right+1 {
		t.Errorf("untracked ellipsis ends at %.1f, past the %.1f text box", p.X+p.Width, right)
	}
	if len(plain) <= len(glyphs) {
		t.Errorf("untracked run has %d glyphs, tracked run %d; budget over-reserved",
			len(plain), len(glyphs))
	}
	// Tracking is still applied visually (it accumulates, so with sub-pixel
	// spacing it only becomes visible after several glyphs); the fix reserves
	// its budget instead of removing the letter spacing.
	shared := len(glyphs)
	if shift := glyphs[shared-1].X - plain[shared-1].X; shift <= 0 {
		t.Errorf("tracking did not accumulate: last shared glyph shift %.2f", shift)
	}
	// The overflow must be solved by reserving width, not by clipping away the
	// ellipsis: the last glyph of a truncated line is still the "…" glyph.
	dots := drawGlyphs(t, r, id, "…", size)
	if len(dots) != 1 {
		t.Fatalf("expected one ellipsis glyph, got %d", len(dots))
	}
	if last := glyphs[len(glyphs)-1]; last.U0 != dots[0].U0 || last.V0 != dots[0].V0 {
		t.Error("truncation ellipsis was clipped away by the text box")
	}
}

func drawGlyphs(t *testing.T, r *Renderer, id font.ID, text string, size float32) []render.GlyphInstance {
	t.Helper()
	buf := render.NewCommandBuffer()
	r.DrawText(buf, text, DrawOptions{
		ShapeOpts: font.ShapeOptions{FontID: id, FontSize: size}, Opacity: 1,
	})
	cmds := buf.Commands()
	if len(cmds) != 1 || cmds[0].Text == nil {
		t.Fatalf("expected one TextCmd for %q", text)
	}
	return cmds[0].Text.Glyphs
}

// Short text must not be touched: no second shaping pass, no clipped glyphs.
func TestTrackedShortTextIsUnchanged(t *testing.T) {
	r, id := setup(t)
	defer r.Destroy()

	buf := render.NewCommandBuffer()
	r.DrawText(buf, "AB", DrawOptions{
		ShapeOpts: font.ShapeOptions{
			FontID: id, FontSize: 10, MaxWidth: 100,
			Truncate: font.TruncateChar, MaxLines: 1,
		},
		OriginX: 10, Tracking: 0.3, Opacity: 1,
	})
	cmds := buf.Commands()
	if len(cmds) != 1 || cmds[0].Text == nil || len(cmds[0].Text.Glyphs) != 2 {
		t.Fatal("expected two glyph instances")
	}
	if got := cmds[0].Text.Glyphs[1].X - cmds[0].Text.Glyphs[0].X; got != 6 {
		t.Errorf("short tracked spacing %.2f, want 6.00 (sub-pixel tracking floors away)", got)
	}
}
