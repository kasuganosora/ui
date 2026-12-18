package render

import (
	"os"
	"strings"
	"testing"
)

// The Godot/embedding host is the sixth GUI backend. It is a CPU rasterizer
// (godot.SoftwareBackend) but it consumes the very same CommandBuffer as the
// five GPU backends, so its SDF, AA bands, physical-pixel scaling, rounded
// image mask, triangle geometry and backdrop blur must match Metal too.
// These source markers guard that the software path cannot silently regress
// to the old "square rects, solid shadow, no blur" behaviour; the matching
// pixel-level assertions live in godot/sdf_alignment_test.go.
func TestGodotSoftwareBackendMatchesMetal(t *testing.T) {
	checks := []struct {
		file string
		want []string
	}{
		{
			file: "../godot/sdf.go",
			want: []string{
				"func roundedRectSDF(",
				"radius = r.BR",
				"radius = r.TR",
				"radius = r.BL",
				"radius = r.TL",
				"math.Min(math.Max(float64(qx), float64(qy)), 0)",
				"math.Hypot(ox, oy)",
				"1 - sdfSmoothstep(0, surfaceAA, dist)", // outside-only surface AA
				"1 - sdfSmoothstep(-aa, aa, dist)",      // symmetric shadow AA
				"blurScrimCommand",
				"bl.ClampedCorners()",
			},
		},
		{
			file: "../godot/backend.go",
			want: []string{
				"render.CmdTriangles",
				"render.CmdBlur",
				"sdfBounds(rc.Bounds, rc.Corners, dpi)",
				"surfaceCoverage(dist)",
				"sdfBounds(dst, ic.Corners, dpi)",
				"fa*coverage",
				"shadowCoverage(dist, blurPhys)",
				"const pad = float32(1.0)",
			},
		},
		{
			file: "../godot/commands.go",
			want: []string{
				"func (b *SoftwareBackend) drawTriangles",
				"func (b *SoftwareBackend) drawBlur",
				"append([]byte(nil), b.pixels...)", // scratch backdrop copy
				"step := max(bl.Radius*dpi, 0) * 0.20",
				"0.14", "0.10", "0.075", "0.04", // 13-tap kernel weights
				"surfaceCoverage(roundedRectSDF",
				"bl.ClampedCorners()",
				"func sampleBackdrop",
			},
		},
	}
	for _, c := range checks {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(c.file)
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			for _, marker := range c.want {
				if !strings.Contains(src, marker) {
					t.Errorf("%s is missing the Metal-alignment marker %q", c.file, marker)
				}
			}
		})
	}

	// The software backend has the framebuffer in memory and therefore does a
	// real backdrop blur like Metal; it must not call the GPU-only fallback.
	commands, err := os.ReadFile("../godot/commands.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(commands), "render.BlurFallback()") {
		t.Error("godot/commands.go falls back to a flat scrim instead of blurring the backdrop")
	}
}
