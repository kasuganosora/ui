package render

import (
	"os"
	"strings"
	"testing"

	uimath "github.com/kasuganosora/ui/math"
)

func TestDrawBlurPreservesBoundsAndScrim(t *testing.T) {
	cb := NewCommandBuffer()
	scrim := uimath.RGBA(0, 0, 0, 0.55)
	cb.DrawBlur(BlurCmd{
		Bounds: uimath.NewRect(10, 20, 320, 600),
		Radius: 18,
		Tint:   scrim,
	}, 5, 0.8)
	cmds := cb.Commands()
	if len(cmds) != 1 || cmds[0].Type != CmdBlur {
		t.Fatalf("want one blur command, got %+v", cmds)
	}
	b := cmds[0].Blur
	if b == nil || b.Bounds.X != 10 || b.Bounds.Width != 320 || b.Radius != 18 || b.Tint != scrim {
		t.Errorf("blur payload = %+v", b)
	}
	if cmds[0].Opacity != 0.8 {
		t.Errorf("opacity = %v, want 0.8", cmds[0].Opacity)
	}
}

func TestTransformCommandTranslatesBlur(t *testing.T) {
	cmd := Command{Type: CmdBlur, Blur: &BlurCmd{Bounds: uimath.NewRect(4, 8, 10, 10)}, Opacity: 1}
	transformCommand(&cmd, 6, -2, 0.5)
	if cmd.Blur.Bounds.X != 10 || cmd.Blur.Bounds.Y != 6 {
		t.Errorf("translated bounds = %+v", cmd.Blur.Bounds)
	}
}

// TestBlurBackendContract documents exactly where the real backdrop blur lives
// and prevents a backend from silently dropping the command. Every backend
// must at least draw the scrim, and the Metal backend must do the real pass.
func TestBlurBackendContract(t *testing.T) {
	for _, file := range []string{
		"metal/backend.go",
		"gl/backend.go",
		"vulkan/render_commands.go",
		"dx9/backend.go",
		"dx11/backend.go",
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		src := string(data)
		if !strings.Contains(src, "render.CmdBlur") {
			t.Errorf("%s does not handle CmdBlur", file)
		}
		if file != "metal/backend.go" && !strings.Contains(src, "render.BlurFallback()") {
			t.Errorf("%s silently drops CmdBlur instead of reporting the fallback", file)
		}
	}
	metal, err := os.ReadFile("metal/backend.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"selCopyFromTextureToTexture", "blurPipeline", "newRenderEncoder", "MTLLoadActionLoad"} {
		if !strings.Contains(string(metal), marker) {
			t.Errorf("metal/backend.go is missing the real blur pass marker %q", marker)
		}
	}
}

// TestDrawBlurPreservesCorners guards the data side: callers can ask for a
// rounded backdrop region and the four radii must survive the arena copy.
func TestDrawBlurPreservesCorners(t *testing.T) {
	cb := NewCommandBuffer()
	corners := uimath.Corners{TopLeft: 14, TopRight: 6, BottomRight: 18, BottomLeft: 0}
	cb.DrawBlur(BlurCmd{
		Bounds:  uimath.NewRect(20, 30, 400, 600),
		Radius:  18,
		Tint:    uimath.RGBA(0, 0, 0, 0.55),
		Corners: corners,
	}, 5, 1)
	cmds := cb.Commands()
	if len(cmds) != 1 || cmds[0].Type != CmdBlur || cmds[0].Blur == nil {
		t.Fatalf("want one blur command, got %+v", cmds)
	}
	if got := cmds[0].Blur.Corners; got != corners {
		t.Errorf("corners = %+v, want %+v", got, corners)
	}
	cmd := cmds[0]
	transformCommand(&cmd, 7, 9, 1)
	if cmd.Blur.Bounds.X != 27 || cmd.Blur.Bounds.Y != 39 {
		t.Errorf("translated bounds = %+v", cmd.Blur.Bounds)
	}
	if cmd.Blur.Corners != corners {
		t.Errorf("transform changed the radii: %+v", cmd.Blur.Corners)
	}
}

// TestBlurCornersBackendContract pins the rounded-blur shader and every
// fallback scrim. Only Metal has a real backdrop pass; the other backends
// still have to round the rect they draw instead of using a square scrim.
func TestBlurCornersBackendContract(t *testing.T) {
	checks := []struct {
		name string
		file string
		want []string
	}{
		{
			name: "metal blur shader",
			file: "metal/shaders.go",
			want: []string{
				"blurRadius [[attribute(5)]]",
				"float2 uv = in.clipPos.xy * texel;",
				"max(in.blurRadius, 0.0)",
				"roundedRectSDF(p, halfSize, in.radii)",
				"result.a *= 1.0 - smoothstep",
			},
		},
		{
			name: "metal blur vertices",
			file: "metal/backend.go",
			want: []string{
				"setAttr(5, mtlVertexFormatFloat, 56)",
				"uintptr(60)",
				"RadiusTL:   rad(bl.Corners.TopLeft)",
				"BlurRadius: bl.Radius * s",
				"Corners: bl.ClampedCorners()",
			},
		},
		{
			name: "vulkan scrim",
			file: "vulkan/render_commands.go",
			want: []string{
				"Corners: c.Blur.ClampedCorners()",
				"b.rectPipeline",
				"RadiusTL:    rect.Corners.TopLeft * s",
				"RadiusTR:    rect.Corners.TopRight * s",
				"RadiusBR:    rect.Corners.BottomRight * s",
				"RadiusBL:    rect.Corners.BottomLeft * s",
				"RectW: w * s, RectH: h * s",
			},
		},
		{
			name: "vulkan rect SDF shader",
			file: "vulkan/shaders/rect.frag.glsl",
			want: []string{
				"roundedRectSDF(p, halfSize, fragRadii)",
				"fillAlpha = 1.0 - smoothstep(0.0, aa, dist)",
				"fragColor.a * fillAlpha",
			},
		},
		{
			name: "gl scrim",
			file: "gl/backend.go",
			want: []string{"Corners: c.Blur.ClampedCorners()"},
		},
		{
			name: "dx9 scrim",
			file: "dx9/backend.go",
			want: []string{"Corners: c.Blur.ClampedCorners()"},
		},
		{
			name: "dx11 scrim",
			file: "dx11/backend.go",
			want: []string{"Corners: c.Blur.ClampedCorners()"},
		},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			data, err := os.ReadFile(c.file)
			if err != nil {
				t.Fatalf("read %s: %v", c.file, err)
			}
			for _, marker := range c.want {
				if !strings.Contains(string(data), marker) {
					t.Errorf("%s is missing %q", c.file, marker)
				}
			}
		})
	}
}

// TestDrawBlurClampsCorners is the Metal/Vulkan parity guard. Metal's real
// blur pass clamps radii to half the smaller bound; clamping at DrawBlur means
// the Vulkan fallback scrim gets exactly the same values instead of feeding an
// oversized radius into roundedRectSDF.
func TestDrawBlurClampsCorners(t *testing.T) {
	cb := NewCommandBuffer()
	cb.DrawBlur(BlurCmd{
		Bounds:  uimath.NewRect(0, 0, 100, 40),
		Radius:  12,
		Corners: uimath.Corners{TopLeft: 50, TopRight: 7, BottomRight: -3, BottomLeft: 20},
	}, 0, 1)
	got := cb.Commands()[0].Blur.Corners
	want := uimath.Corners{TopLeft: 20, TopRight: 7, BottomRight: 0, BottomLeft: 20}
	if got != want {
		t.Fatalf("clamped corners = %+v, want %+v", got, want)
	}
	// A degenerate bound cannot produce a negative clamp ceiling.
	cb.Reset()
	cb.DrawBlur(BlurCmd{Bounds: uimath.NewRect(0, 0, 0, 0), Corners: uimath.CornersAll(30)}, 0, 1)
	if got := cb.Commands()[0].Blur.Corners; got != (uimath.Corners{}) {
		t.Errorf("degenerate bounds corners = %+v, want zero", got)
	}
}

// TestVulkanBlurFallbackUsesCompiledSDF makes sure the fallback scrim really
// goes through the rounded-rect pipeline whose SPIR-V contains the SDF, not a
// separate flat-colour path that would ignore the radii.
func TestVulkanBlurFallbackUsesCompiledSDF(t *testing.T) {
	spv, err := os.ReadFile("vulkan/shaders/rect.frag.spv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spv), "roundedRectSDF") {
		t.Error("rect.frag.spv has no roundedRectSDF; the Vulkan scrim would be square")
	}
	src, err := os.ReadFile("vulkan/render_commands.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "c.Blur.ClampedCorners()") {
		t.Error("vulkan fallback does not use the shared corner clamp path")
	}
}
