//go:build darwin

package metal

import (
	"strings"
	"testing"
)

// TestImageFragmentHonoursCorners guards the MSL half of ImageCmd.Corners.
// Before this, the Metal textured pipeline had no SDF mask at all, so rounded
// avatars and thumbnails came out square (the GL backend was the same, while
// Vulkan already had roundedBoxSDF).
func TestImageFragmentHonoursCorners(t *testing.T) {
	const marker = "fragment float4 imageFragment("
	start := strings.Index(metalShaderSource, marker)
	if start < 0 {
		t.Fatal("imageFragment not found in shader source")
	}
	rest := metalShaderSource[start:]
	end := strings.Index(rest, "\n}")
	if end < 0 {
		t.Fatal("imageFragment body is not terminated")
	}
	body := rest[:end]
	for _, want := range []string{
		"roundedRectSDF(p, halfSize, in.radii)",
		"fwidth(dist)",
		"result.a *= 1.0 - smoothstep",
		"in.rectSize.x > 0.0",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("imageFragment is missing %q: %s", want, body)
		}
	}
}

// TestTexturedVertexCarriesSDF checks that the shared textured vertex shader
// forwards the corner data (text leaves it zero, so textFragment is unaffected).
func TestTexturedVertexCarriesSDF(t *testing.T) {
	const marker = "vertex TexturedVarying texturedVertex("
	start := strings.Index(metalShaderSource, marker)
	if start < 0 {
		t.Fatal("texturedVertex not found in shader source")
	}
	body := metalShaderSource[start:]
	end := strings.Index(body, "\n}")
	if end < 0 {
		t.Fatal("texturedVertex body is not terminated")
	}
	body = body[:end]
	for _, want := range []string{"out.rectSize", "out.radii"} {
		if !strings.Contains(body, want) {
			t.Errorf("texturedVertex is missing %q", want)
		}
	}
}
