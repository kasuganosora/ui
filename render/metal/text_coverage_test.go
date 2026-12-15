//go:build darwin

package metal

import (
	"strings"
	"testing"
)

// TestTextFragmentUsesCoverage guards the atlas-format contract: the font
// rasterizers emit 8-bit grayscale coverage (FreeType FT_RENDER_MODE_NORMAL
// and the pure Go outline engine), so the Metal text shader must use the
// sampled value as alpha directly. Thresholding it as an SDF around 0.5
// discards the antialiasing and produces thin, chipped, blurry strokes.
func TestTextFragmentUsesCoverage(t *testing.T) {
	const marker = "fragment float4 textFragment("
	start := strings.Index(metalShaderSource, marker)
	if start < 0 {
		t.Fatal("textFragment not found in shader source")
	}
	rest := metalShaderSource[start:]
	end := strings.Index(rest, "\n}")
	if end < 0 {
		t.Fatal("textFragment body is not terminated")
	}
	body := rest[:end]
	for _, forbidden := range []string{"smoothstep", "fwidth", "sdf", "0.5"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("textFragment must not threshold coverage as an SDF (found %q)", forbidden)
		}
	}
	if !strings.Contains(body, "tex.sample") || !strings.Contains(body, "coverage") {
		t.Errorf("textFragment does not sample coverage: %s", body)
	}
}
