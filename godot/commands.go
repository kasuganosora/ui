package godot

import (
	"math"

	"github.com/kasuganosora/ui/render"
)

// drawTriangles rasterizes the solid-colour triangle list that DrawPath emits
// for vector icons, bubble tails and read receipts. Metal sends the same
// vertices through the rect pipeline with a screen-sized SDF box and zero
// radii, so the geometry is hard-clipped and only the per-vertex colour is
// interpolated. The CPU path reproduces that with barycentric weights.
func (b *SoftwareBackend) drawTriangles(tc *render.TrianglesCmd, opacity, dpi float32) {
	if len(tc.Vertices) < 3 || dpi <= 0 {
		return
	}
	edge := func(ax, ay, bx, by, px, py float32) float32 {
		return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
	}
	for i := 0; i+2 < len(tc.Vertices); i += 3 {
		v0, v1, v2 := tc.Vertices[i], tc.Vertices[i+1], tc.Vertices[i+2]
		x0, y0 := v0.X*dpi, v0.Y*dpi
		x1, y1 := v1.X*dpi, v1.Y*dpi
		x2, y2 := v2.X*dpi, v2.Y*dpi
		area := edge(x0, y0, x1, y1, x2, y2)
		if area == 0 {
			continue
		}
		inv := 1 / area
		minX := int(math.Floor(float64(min(min(x0, x1), x2))))
		maxX := int(math.Ceil(float64(max(max(x0, x1), x2))))
		minY := int(math.Floor(float64(min(min(y0, y1), y2))))
		maxY := int(math.Ceil(float64(max(max(y0, y1), y2))))
		for py := minY; py < maxY; py++ {
			fy := float32(py) + 0.5
			for px := minX; px < maxX; px++ {
				fx := float32(px) + 0.5
				w0 := edge(x1, y1, x2, y2, fx, fy) * inv
				w1 := edge(x2, y2, x0, y0, fx, fy) * inv
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				r := clampf(w0*v0.R+w1*v1.R+w2*v2.R, 0, 1)
				g := clampf(w0*v0.G+w1*v1.G+w2*v2.G, 0, 1)
				bl := clampf(w0*v0.B+w1*v1.B+w2*v2.B, 0, 1)
				a := clampf(w0*v0.A+w1*v1.A+w2*v2.A, 0, 1) * opacity
				b.blendPixel(px, py, uint8(r*255), uint8(g*255), uint8(bl*255), a)
			}
		}
	}
}

// drawBlur is the CPU counterpart of Metal's drawBlur/blurFragment: it really
// samples the already-painted backdrop (copied to a scratch buffer, like the
// Metal blit to a scratch texture), applies the same 13-tap Gaussian-ish
// kernel, mixes the scrim tint over it and confines everything to the same
// roundedRectSDF clip with the same outside-only AA band.
//
// The GPU backends other than Metal use a flat scrim via render.BlurFallback;
// SoftwareBackend has the framebuffer in memory, so it can match Metal rather
// than fall back. The CPU blends in sRGB byte space, consistent with every
// other command this backend draws.
func (b *SoftwareBackend) drawBlur(bl *render.BlurCmd, opacity, dpi float32) {
	if dpi <= 0 || bl.Bounds.Width <= 0 || bl.Bounds.Height <= 0 {
		return
	}
	if bl.Radius <= 0 {
		// A zero-radius blur is exactly the fallback scrim: no taps move.
		b.drawRect(blurScrimCommand(bl), opacity, dpi)
		return
	}
	x, y, w, h, _ := sdfBounds(bl.Bounds, bl.Corners, dpi)
	_, _, _, _, radii := sdfBounds(bl.Bounds, bl.ClampedCorners(), dpi)
	halfW, halfH := w/2, h/2
	cx, cy := x+halfW, y+halfH

	backdrop := append([]byte(nil), b.pixels...)
	step := max(bl.Radius*dpi, 0) * 0.20
	d := step * 0.7
	type tap struct {
		dx, dy, weight float32
	}
	taps := []tap{
		{0, 0, 0.14},
		{step * 0.5, 0, 0.10}, {-step * 0.5, 0, 0.10},
		{0, step * 0.5, 0.10}, {0, -step * 0.5, 0.10},
		{step, 0, 0.075}, {-step, 0, 0.075},
		{0, step, 0.075}, {0, -step, 0.075},
		{d, d, 0.04}, {-d, -d, 0.04},
		{d, -d, 0.04}, {-d, d, 0.04},
	}
	mixA := clampf(bl.Tint.A*opacity, 0, 1)
	tr := clampf(bl.Tint.R, 0, 1) * 255
	tg := clampf(bl.Tint.G, 0, 1) * 255
	tb := clampf(bl.Tint.B, 0, 1) * 255

	const pad = float32(1.0)
	x0 := int(math.Floor(float64(x - pad)))
	y0 := int(math.Floor(float64(y - pad)))
	x1 := int(math.Ceil(float64(x + w + pad)))
	y1 := int(math.Ceil(float64(y + h + pad)))
	for py := y0; py < y1; py++ {
		pY := float32(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			pX := float32(px) + 0.5 - cx
			coverage := surfaceCoverage(roundedRectSDF(pX, pY, halfW, halfH, radii))
			if coverage <= 0 {
				continue
			}
			var sr, sg, sb float32
			for _, t := range taps {
				r, g, bl8 := sampleBackdrop(backdrop, b.width, b.height,
					float32(px)+0.5+t.dx, float32(py)+0.5+t.dy)
				sr += r * t.weight
				sg += g * t.weight
				sb += bl8 * t.weight
			}
			r := sr*(1-mixA) + tr*mixA
			g := sg*(1-mixA) + tg*mixA
			blv := sb*(1-mixA) + tb*mixA
			b.blendPixel(px, py, uint8(clampf(r, 0, 255)), uint8(clampf(g, 0, 255)), uint8(clampf(blv, 0, 255)), coverage)
		}
	}
}

// sampleBackdrop is a clamped, bilinear read of the scratch framebuffer.
// fx/fy are physical pixel-centre coordinates. Metal's default sampler uses
// linear filtering with clamp-to-edge addressing, which is what this mirrors.
func sampleBackdrop(data []byte, w, h int, fx, fy float32) (r, g, b float32) {
	if w <= 0 || h <= 0 || len(data) < w*h*4 {
		return 0, 0, 0
	}
	sx := clampf(fx-0.5, 0, float32(w-1))
	sy := clampf(fy-0.5, 0, float32(h-1))
	x0 := int(sx)
	y0 := int(sy)
	x1 := min(x0+1, w-1)
	y1 := min(y0+1, h-1)
	tx := sx - float32(x0)
	ty := sy - float32(y0)
	read := func(x, y int) (float32, float32, float32) {
		i := (y*w + x) * 4
		return float32(data[i]), float32(data[i+1]), float32(data[i+2])
	}
	r00, g00, b00 := read(x0, y0)
	r10, g10, b10 := read(x1, y0)
	r01, g01, b01 := read(x0, y1)
	r11, g11, b11 := read(x1, y1)
	lerp := func(a, c, t float32) float32 { return a + (c-a)*t }
	top := func(a, b, c, d float32) float32 { return lerp(lerp(a, c, tx), lerp(b, d, tx), ty) }
	return top(r00, r01, r10, r11), top(g00, g01, g10, g11), top(b00, b01, b10, b11)
}
