package vulkan

import (
	"testing"

	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// TestBlurScrimQuadCarriesRoundedCorners is the Vulkan-side counterpart of
// Metal's drawBlur vertex test: the fallback scrim must reach rect.frag.spv's
// roundedRectSDF with all four DPI-scaled radii and the correct rect size.
func TestBlurScrimQuadCarriesRoundedCorners(t *testing.T) {
	b := &Backend{width: 800, height: 600, dpiScale: 2}
	corners := uimath.Corners{TopLeft: 14, TopRight: 6, BottomRight: 18, BottomLeft: 0}
	bl := &render.BlurCmd{
		Bounds:  uimath.NewRect(40, 30, 320, 220),
		Radius:  12,
		Tint:    uimath.RGBA(0, 0, 0, 0.55),
		Corners: corners,
	}
	quad := b.rectQuad(render.Command{
		Rect: &render.RectCmd{
			Bounds:    bl.Bounds,
			FillColor: bl.Tint,
			Corners:   bl.ClampedCorners(),
		},
		Opacity: 0.8,
	})
	if len(quad) != 6 {
		t.Fatalf("scrim quad has %d vertices, want 6", len(quad))
	}
	for i, v := range quad {
		if v.RectW != 640 || v.RectH != 440 {
			t.Errorf("v%d rectSize = %v x %v, want 640 x 440", i, v.RectW, v.RectH)
		}
		want := [4]float32{28, 12, 36, 0}
		got := [4]float32{v.RadiusTL, v.RadiusTR, v.RadiusBR, v.RadiusBL}
		if got != want {
			t.Errorf("v%d radii = %v, want %v", i, got, want)
		}
		if v.ColorA < 0 || v.ColorA > 1 {
			t.Errorf("v%d alpha = %v, want a normalised opacity", i, v.ColorA)
		}
		if v.BorderWidth != 0 {
			t.Errorf("v%d has border width %v, the scrim must be a plain fill", i, v.BorderWidth)
		}
	}
	// The 1px AA pad extends UV outside 0..1 while rectSize stays the shape
	// size, so roundedRectSDF clips the padded fringe exactly like Metal.
	if quad[0].U >= 0 || quad[2].V <= 1 {
		t.Errorf("scrim quad lost its AA pad: uv = (%v,%v)..(%v,%v)",
			quad[0].U, quad[0].V, quad[2].U, quad[2].V)
	}
}

// TestBlurScrimClampsOversizedRadii mirrors Metal's clamp: no radius may
// exceed half the smaller bound after DPI scaling, or the SDF inverts.
func TestBlurScrimClampsOversizedRadii(t *testing.T) {
	b := &Backend{width: 800, height: 600, dpiScale: 2}
	bl := &render.BlurCmd{
		Bounds:  uimath.NewRect(0, 0, 100, 40),
		Corners: uimath.Corners{TopLeft: 90, TopRight: 3, BottomRight: 50, BottomLeft: -4},
	}
	quad := b.rectQuad(render.Command{
		Rect: &render.RectCmd{Bounds: bl.Bounds, Corners: bl.ClampedCorners()},
	})
	want := [4]float32{40, 6, 40, 0}
	got := [4]float32{quad[0].RadiusTL, quad[0].RadiusTR, quad[0].RadiusBR, quad[0].RadiusBL}
	if got != want {
		t.Errorf("clamped DPI radii = %v, want %v", got, want)
	}
}
