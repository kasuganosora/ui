package textrender

import (
	"testing"

	"github.com/kasuganosora/ui/font"
	"github.com/kasuganosora/ui/font/atlas"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

func newSDFRenderer(t *testing.T, atlasSDF, rendererSDF bool) (*Renderer, font.ID, *atlas.Atlas) {
	t.Helper()
	engine := newMockEngine()
	mgr := font.NewManager(engine)
	id, err := mgr.Register("Test", font.WeightRegular, font.StyleNormal, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := atlas.New(atlas.Options{Width: 256, Height: 256, SDF: atlasSDF})
	r := New(Options{Manager: mgr, Atlas: a, SDF: rendererSDF})
	return r, id, a
}

func draw(t *testing.T, r *Renderer, id font.ID) int {
	t.Helper()
	buf := render.NewCommandBuffer()
	r.DrawText(buf, "Hi", DrawOptions{
		ShapeOpts: font.ShapeOptions{FontID: id, FontSize: 16},
		Color:     uimath.Color{R: 1, G: 1, B: 1, A: 1},
		Opacity:   1,
	})
	n := 0
	for _, c := range buf.Commands() {
		if c.Type == render.CmdText && c.Text != nil {
			n += len(c.Text.Glyphs)
		}
	}
	return n
}

// TestSDFFormatMismatchFailsLoudly guards the encode/decode contract: drawing
// with a renderer/atlas disagreement must not emit half-decoded glyphs.
func TestSDFFormatMismatchFailsLoudly(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		atlasSDF, rendererSDF bool
	}{
		{"renderer SDF, atlas coverage", false, true},
		{"renderer coverage, atlas SDF", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, id, a := newSDFRenderer(t, tc.atlasSDF, tc.rendererSDF)
			defer r.Destroy()
			if err := r.FormatError(); err == nil {
				t.Fatal("expected a format error")
			}
			if err := r.Upload(); err == nil {
				t.Error("Upload should surface the format error")
			}
			if got := draw(t, r, id); got != 0 {
				t.Errorf("mismatched setup emitted %d glyphs", got)
			}
			if a.FormatMismatches() != 0 {
				t.Errorf("atlas counted mismatches despite the renderer refusing: %d", a.FormatMismatches())
			}
		})
	}
}

func TestSDFMatchedFormatRendersGlyphs(t *testing.T) {
	for _, sdf := range []bool{false, true} {
		r, id, a := newSDFRenderer(t, sdf, sdf)
		if err := r.FormatError(); err != nil {
			t.Errorf("SDF=%v: unexpected format error: %v", sdf, err)
		}
		if got := draw(t, r, id); got != 2 {
			t.Errorf("SDF=%v: emitted %d glyphs, want 2", sdf, got)
		}
		if a.FormatMismatches() != 0 {
			t.Errorf("SDF=%v: %d format mismatches", sdf, a.FormatMismatches())
		}
		if err := r.Upload(); err != nil {
			t.Errorf("SDF=%v: Upload: %v", sdf, err)
		}
		r.Destroy()
	}
}
