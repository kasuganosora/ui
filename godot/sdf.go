package godot

import (
	"math"

	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// This file is the CPU counterpart of the Metal shaders in
// render/metal/shaders.go. SoftwareBackend renders the same command buffer as
// the GPU backends, so its rounded rects, image masks, shadows, triangles and
// backdrop blurs must use the same signed-distance function and the same
// anti-aliasing bands. Everything here works in physical pixels, matching the
// GPU vertex streams that scale logical coordinates by DPIScale.

// sdfRadii is the physical-pixel (TL, TR, BR, BL) tuple passed to
// roundedRectSDF. Metal's float4 r is laid out in the same order.
type sdfRadii struct {
	TL, TR, BR, BL float32
}

func scaledCorners(c uimath.Corners, dpi float32) sdfRadii {
	return sdfRadii{
		TL: c.TopLeft * dpi,
		TR: c.TopRight * dpi,
		BR: c.BottomRight * dpi,
		BL: c.BottomLeft * dpi,
	}
}

// roundedRectSDF is the exact CPU translation of Metal's roundedRectSDF:
//
//	radius = (p.x > 0) ? ((p.y > 0) ? r.z : r.y)
//	                   : ((p.y > 0) ? r.w : r.x);
//	q = abs(p) - b + radius;
//	return min(max(q.x, q.y), 0) + length(max(q, 0)) - radius;
//
// p is relative to the rect center with Y growing downwards (UV is top-down),
// so r.z/r.w are the bottom corners. b is the physical half-size.
func roundedRectSDF(px, py, halfW, halfH float32, r sdfRadii) float32 {
	var radius float32
	if px > 0 {
		if py > 0 {
			radius = r.BR
		} else {
			radius = r.TR
		}
	} else {
		if py > 0 {
			radius = r.BL
		} else {
			radius = r.TL
		}
	}
	qx := float32(math.Abs(float64(px))) - halfW + radius
	qy := float32(math.Abs(float64(py))) - halfH + radius
	inside := float32(math.Min(math.Max(float64(qx), float64(qy)), 0))
	var ox, oy float64
	if qx > 0 {
		ox = float64(qx)
	}
	if qy > 0 {
		oy = float64(qy)
	}
	return inside + float32(math.Hypot(ox, oy)) - radius
}

func sdfSmoothstep(e0, e1, x float32) float32 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := clampf((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

// surfaceAA is the CPU equivalent of Metal's fwidth(dist): the SDF is
// Lipschitz-1 in physical pixels, so a one-pixel step has fwidth ~= 1.
const surfaceAA = float32(1.0)

// surfaceCoverage mirrors rectFragment / imageFragment / blurFragment:
// aa = fwidth(dist); fillAlpha = 1 - smoothstep(0, aa, dist).
// The AA band lies OUTSIDE the geometric edge only.
func surfaceCoverage(dist float32) float32 {
	return 1 - sdfSmoothstep(0, surfaceAA, dist)
}

// shadowCoverage mirrors Metal's shadowFragment, including the symmetric
// AA band (aa = max(fwidth(dist), 0.5)) and the Gaussian soft-shadow
// falloff. blur is the physical-pixel shadow blur radius.
func shadowCoverage(dist, blur float32) float32 {
	aa := float32(math.Max(float64(surfaceAA), 0.5))
	if blur < 1 {
		return 1 - sdfSmoothstep(-aa, aa, dist)
	}
	sigma := blur * 0.5
	outside := float32(math.Max(float64(dist), 0))
	t := outside / sigma
	alpha := float32(math.Exp(-float64(t*t) * 0.5))
	alpha *= 1 - sdfSmoothstep(-aa, aa, dist-sigma*3)
	return clampf(alpha, 0, 1)
}

// sdfBounds returns the physical-pixel rect and physical radii for a command
// whose geometry is given in logical coordinates.
func sdfBounds(bounds uimath.Rect, corners uimath.Corners, dpi float32) (x, y, w, h float32, radii sdfRadii) {
	x = bounds.X * dpi
	y = bounds.Y * dpi
	w = bounds.Width * dpi
	h = bounds.Height * dpi
	radii = scaledCorners(corners, dpi)
	return
}

// blurScrimCommand builds the same rounded scrim the GPU fallback backends
// emit, so a software-rendered CmdBlur has identical corners to Metal even if
// a future change turns off the real CPU backdrop blur.
func blurScrimCommand(bl *render.BlurCmd) *render.RectCmd {
	return &render.RectCmd{
		Bounds:    bl.Bounds,
		FillColor: bl.Tint,
		Corners:   bl.ClampedCorners(),
	}
}
