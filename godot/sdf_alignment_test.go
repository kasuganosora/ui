package godot

import (
	"math"
	"testing"

	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

func newSoftFrame(t *testing.T, w, h int, dpi float32) *SoftwareBackend {
	t.Helper()
	b := NewSoftwareBackend()
	if err := b.Init(NewHeadlessWindow(w, h, dpi)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Destroy)
	b.BeginFrame()
	return b
}

// metalReferenceSDF is an independent float64 translation of Metal's
// roundedRectSDF, used as an oracle for the production float32 version.
func metalReferenceSDF(px, py, halfW, halfH float64, r sdfRadii) float64 {
	var radius float64
	switch {
	case px > 0 && py > 0:
		radius = float64(r.BR)
	case px > 0:
		radius = float64(r.TR)
	case py > 0:
		radius = float64(r.BL)
	default:
		radius = float64(r.TL)
	}
	qx := math.Abs(px) - halfW + radius
	qy := math.Abs(py) - halfH + radius
	return math.Min(math.Max(qx, qy), 0) +
		math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) - radius
}

func TestSoftwareSDFMatchesMetalMath(t *testing.T) {
	r := sdfRadii{TL: 2, TR: 6, BR: 10, BL: 14}
	const halfW, halfH = 40.0, 25.0
	for px := -50.0; px <= 50.0; px += 2.5 {
		for py := -40.0; py <= 40.0; py += 2.5 {
			want := metalReferenceSDF(px, py, halfW, halfH, r)
			got := float64(roundedRectSDF(float32(px), float32(py), halfW, halfH, r))
			if math.Abs(got-want) > 1e-3 {
				t.Fatalf("SDF(%v,%v) = %v, Metal reference %v", px, py, got, want)
			}
		}
	}
	// Asymmetric radii must actually be selected per quadrant.
	corner := func(px, py float32) float32 {
		return roundedRectSDF(px, py, halfW, halfH, r)
	}
	if corner(-39, -24) == corner(39, -24) || corner(39, 24) == corner(-39, 24) {
		t.Error("roundedRectSDF did not pick different radii for the four quadrants")
	}
}

func TestSoftwareRoundedRectAndOutsideOnlyAA(t *testing.T) {
	b := newSoftFrame(t, 100, 100, 1)
	buf := render.NewCommandBuffer()
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(0, 0, 100, 100),
		FillColor: uimath.NewColor(0, 1, 0, 1),
	}, 0, 1)
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(20, 20, 60, 60),
		FillColor: uimath.NewColor(1, 0, 0, 1),
		Corners:   uimath.CornersAll(14),
	}, 0, 1)
	b.Submit(buf)

	if c := b.pixelAt(50, 50); c.R != 255 || c.G != 0 {
		t.Errorf("rect interior = %v, want red", c)
	}
	for _, p := range [][2]int{{21, 21}, {21, 22}, {18, 50}, {50, 18}, {82, 50}} {
		c := b.pixelAt(p[0], p[1])
		if c.G < 250 || c.R > 5 {
			t.Errorf("outside %v = %v, want untouched green backdrop", p, c)
		}
	}
	// Metal's 1px padded quad puts the outside-only AA band one physical pixel
	// beyond the geometric edge; (19,50) must be a partial blend, while (20,50)
	// sits on the edge and is fully covered.
	if c := b.pixelAt(19, 50); c.R < 40 || c.R > 220 || c.G < 40 || c.G > 220 {
		t.Errorf("AA band pixel = %v, want a partial blend", c)
	}
	if c := b.pixelAt(20, 50); c.R < 250 {
		t.Errorf("geometric edge pixel = %v, want full fill (outside-only AA)", c)
	}
	partial := 0
	for y := 18; y <= 22; y++ {
		c := b.pixelAt(50, y)
		if c.R > 0 && c.R < 255 && c.G > 0 && c.G < 255 {
			partial++
		}
	}
	if partial == 0 {
		t.Error("no anti-aliased pixels on the rounded rect edge")
	}
}

func TestSoftwareImageCornersMask(t *testing.T) {
	b := newSoftFrame(t, 100, 100, 1)
	rgba := make([]byte, 32*32*4)
	for i := 0; i < 32*32; i++ {
		rgba[i*4], rgba[i*4+1], rgba[i*4+2], rgba[i*4+3] = 255, 255, 255, 255
	}
	tex, err := b.CreateTexture(render.TextureDesc{
		Width: 32, Height: 32, Format: render.TextureFormatRGBA8, Data: rgba,
	})
	if err != nil {
		t.Fatal(err)
	}
	buf := render.NewCommandBuffer()
	buf.DrawImage(render.ImageCmd{
		Texture: tex,
		SrcRect: uimath.NewRect(0, 0, 1, 1),
		DstRect: uimath.NewRect(20, 20, 60, 60),
		Tint:    uimath.NewColor(1, 1, 1, 1),
		Corners: uimath.CornersAll(14),
	}, 0, 1)
	b.Submit(buf)
	if c := b.pixelAt(50, 50); c.A != 255 || c.R != 255 {
		t.Errorf("image interior = %v, want opaque white", c)
	}
	if c := b.pixelAt(21, 21); c.A != 0 {
		t.Errorf("rounded image corner = %v, want transparent backdrop", c)
	}
	if c := b.pixelAt(21, 50); c.A != 255 {
		t.Errorf("straight image edge = %v, want opaque", c)
	}
}

func TestSoftwareShadowUsesMetalSDF(t *testing.T) {
	b := newSoftFrame(t, 120, 120, 1)
	buf := render.NewCommandBuffer()
	buf.DrawShadow(render.ShadowCmd{
		Bounds:     uimath.NewRect(30, 30, 60, 60),
		Corners:    uimath.CornersAll(12),
		BlurRadius: 6,
		Color:      uimath.NewColor(0, 0, 0, 0.8),
	}, 0, 1)
	b.Submit(buf)
	center := b.pixelAt(60, 60)
	if center.A < 180 {
		t.Errorf("shadow core alpha = %d, want opaque", center.A)
	}
	if c := b.pixelAt(0, 0); c.A != 0 {
		t.Errorf("far corner = %v, want no shadow", c)
	}
	corner := b.pixelAt(31, 31)
	if corner.A >= center.A {
		t.Errorf("rounded shadow corner alpha %d should be lower than core %d", corner.A, center.A)
	}
}

func TestSoftwareTrianglesDrawRealGeometry(t *testing.T) {
	b := newSoftFrame(t, 100, 100, 1)
	buf := render.NewCommandBuffer()
	buf.DrawTriangles([]render.TriangleVertex{
		{X: 20, Y: 20, R: 1, G: 0, B: 0, A: 1},
		{X: 80, Y: 20, R: 1, G: 0, B: 0, A: 1},
		{X: 20, Y: 80, R: 1, G: 0, B: 0, A: 1},
	}, 0, 1)
	b.Submit(buf)
	if c := b.pixelAt(30, 30); c.R != 255 || c.A != 255 {
		t.Errorf("triangle interior = %v, want red", c)
	}
	if c := b.pixelAt(70, 70); c.A != 0 {
		t.Errorf("outside triangle = %v, want empty", c)
	}
}

func blurBackdrop(t *testing.T, radius float32) *SoftwareBackend {
	t.Helper()
	b := newSoftFrame(t, 100, 100, 1)
	buf := render.NewCommandBuffer()
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(0, 0, 100, 100),
		FillColor: uimath.NewColor(0, 1, 0, 1),
	}, 0, 1)
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(30, 30, 40, 40),
		FillColor: uimath.NewColor(1, 0, 0, 1),
	}, 0, 1)
	buf.DrawBlur(render.BlurCmd{
		Bounds:  uimath.NewRect(20, 20, 60, 60),
		Radius:  radius,
		Tint:    uimath.NewColor(0, 0, 0, 0.55),
		Corners: uimath.CornersAll(14),
	}, 0, 1)
	b.Submit(buf)
	return b
}

func TestSoftwareRoundedBackdropBlurMatchesMetal(t *testing.T) {
	b := blurBackdrop(t, 12)
	for _, p := range [][2]int{{21, 21}, {18, 50}, {50, 18}, {82, 50}} {
		c := b.pixelAt(p[0], p[1])
		if c.G < 250 || c.R > 5 {
			t.Errorf("outside rounded blur %v = %v, want original green", p, c)
		}
	}
	if c := b.pixelAt(19, 50); c.G <= 100 || c.G >= 250 {
		t.Errorf("blur AA band pixel = %v, want a partial darkening", c)
	}
	inside := b.pixelAt(50, 25)
	if inside.G >= 180 {
		t.Errorf("inside straight edge = %v, want darkened scrim", inside)
	}
	// The CPU pass must really sample neighbouring pixels like Metal's 13-tap
	// blur, not just paint a flat scrim. Compare with the zero-radius path,
	// which by definition equals the GPU fallback scrim.
	flat := blurBackdrop(t, 0)
	edge := b.pixelAt(32, 50)
	flatEdge := flat.pixelAt(32, 50)
	if edge.G == flatEdge.G && edge.R == flatEdge.R {
		t.Errorf("blur edge %v equals flat scrim %v: backdrop was not sampled", edge, flatEdge)
	}
	if edge.G <= flatEdge.G {
		t.Errorf("blur edge %v should mix in the green neighbour more than scrim %v", edge, flatEdge)
	}
}

func TestSoftwareBlurClampsOversizedRadii(t *testing.T) {
	b := newSoftFrame(t, 140, 100, 1)
	b.drawBlur(&render.BlurCmd{
		Bounds:  uimath.NewRect(20, 20, 100, 40),
		Radius:  6,
		Tint:    uimath.NewColor(0, 0, 0, 0.6),
		Corners: uimath.NewCorners(90, 3, 50, -4),
	}, 1, 1)
	// An unclamped 90px radius would invert the SDF and leave the centre bare.
	center := b.pixelAt(70, 40)
	if center.A == 0 {
		t.Fatal("oversized radii left the blur centre unpainted")
	}
	// With dpi=1 there is no backdrop, so the tint is the only colour source.
	if center.R != 0 || center.G != 0 || center.B != 0 {
		t.Errorf("blur centre = %v, want black scrim", center)
	}
}

func TestSoftwareSDFScalesWithDPIImageCorners(t *testing.T) {
	// Same logical geometry as the Vulkan/GPU rectQuad contract: physical
	// bounds and radii must both be scaled by DPIScale, never just one of them.
	x, y, w, h, r := sdfBounds(uimath.NewRect(40, 30, 320, 220), uimath.NewCorners(14, 6, 18, 0), 2)
	if x != 80 || y != 60 || w != 640 || h != 440 {
		t.Fatalf("physical bounds = (%v,%v,%v,%v), want (80,60,640,440)", x, y, w, h)
	}
	if r != (sdfRadii{TL: 28, TR: 12, BR: 36}) {
		t.Fatalf("physical radii = %+v, want {28 12 36 0}", r)
	}

	b := newSoftFrame(t, 100, 100, 2)
	buf := render.NewCommandBuffer()
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(0, 0, 100, 100),
		FillColor: uimath.NewColor(0, 1, 0, 1),
	}, 0, 1)
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(20, 20, 60, 60),
		FillColor: uimath.NewColor(1, 0, 0, 1),
		Corners:   uimath.CornersAll(14),
	}, 0, 1)
	b.Submit(buf)
	// At 2x the corner radius is 28 physical px. (44,44) lies outside it;
	// without DPI scaling (radius 14) this pixel would be solid red.
	if c := b.pixelAt(44, 44); c.G < 150 {
		t.Errorf("2x corner pixel = %v, want green-ish backdrop (physical radius 28)", c)
	}
	if c := b.pixelAt(100, 100); c.R != 255 {
		t.Errorf("2x interior = %v, want red", c)
	}
	if c := b.pixelAt(39, 100); c.R < 40 || c.R > 220 {
		t.Errorf("2x AA band = %v, want a partial blend one physical px outside", c)
	}
}
