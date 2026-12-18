package render

import (
	"os"
	"strings"
	"testing"

	uimath "github.com/kasuganosora/ui/math"
)

// TestImageCornersPreservedByCommandBuffer guards the data side of the
// contract: a caller can express rounded images and the corners survive the
// command buffer's arena copy.
func TestImageCornersPreservedByCommandBuffer(t *testing.T) {
	cb := NewCommandBuffer()
	corners := uimath.Corners{TopLeft: 12, TopRight: 4, BottomRight: 8, BottomLeft: 16}
	cb.DrawImage(ImageCmd{
		Texture: 7,
		DstRect: uimath.NewRect(10, 20, 64, 48),
		SrcRect: uimath.NewRect(0, 0, 1, 1),
		Tint:    uimath.ColorWhite,
		Corners: corners,
	}, 3, 1)
	commands := cb.Commands()
	if len(commands) != 1 || commands[0].Type != CmdImage {
		t.Fatalf("expected one image command, got %+v", commands)
	}
	if got := commands[0].Image.Corners; got != corners {
		t.Errorf("corners = %+v, want %+v", got, corners)
	}
}

// TestAllTexturedBackendsMaskImageCorners is the cross-backend guard for a bug
// that cost a lot of debugging: ImageCmd.Corners existed and was honoured by
// the Vulkan pipeline, but the Metal and GL pipelines silently ignored it, so
// avatars and thumbnails were square on macOS/Windows. Every textured pipeline
// must carry the SDF fields in its vertex layout AND apply the mask in its
// fragment shader.
func TestAllTexturedBackendsMaskImageCorners(t *testing.T) {
	checks := []struct {
		name string
		file string
		want []string
	}{
		{
			name: "metal vertex layout",
			file: "metal/backend.go",
			want: []string{"RectW, RectH", "RadiusTL, RadiusTR, RadiusBR, RadiusBL", "setAttr(3", "setAttr(4", "setAttr(5", "uintptr(60)"},
		},
		{
			name: "metal vertex shader",
			file: "metal/shaders.go",
			want: []string{"rectSize   [[attribute(3)]]", "radii      [[attribute(4)]]", "out.rectSize", "out.radii"},
		},
		{
			name: "metal image shader",
			file: "metal/shaders.go",
			want: []string{"roundedRectSDF(p, halfSize, in.radii)", "result.a *= 1.0 - smoothstep"},
		},
		{
			name: "gl vertex layout",
			file: "gl/types.go",
			want: []string{"RectW, RectH", "RadiusTL, RadiusTR, RadiusBR, RadiusBL"},
		},
		{
			name: "gl VAO",
			file: "gl/backend.go",
			want: []string{"glEnableVertexAttribArray, 3", "glEnableVertexAttribArray, 4"},
		},
		{
			name: "gl textured shader",
			file: "gl/shader.go",
			want: []string{"layout(location = 3) in vec2 inRectSize", "layout(location = 4) in vec4 inRadii", "roundedRectSDF(p, fragRectSize * 0.5, fragRadii)", "result.a *= 1.0 - smoothstep"},
		},
		{
			name: "vulkan textured shader",
			file: "vulkan/shaders/textured.frag.glsl",
			want: []string{"roundedBoxSDF(p, b, fragRadius)", "result.a *= 1.0 - smoothstep"},
		},
		{
			name: "vulkan vertex builder",
			file: "vulkan/render_textured.go",
			want: []string{"ic.Corners.TopLeft * s", "ic.Corners.BottomLeft * s"},
		},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			data, err := os.ReadFile(c.file)
			if err != nil {
				t.Fatalf("read %s: %v", c.file, err)
			}
			src := string(data)
			for _, marker := range c.want {
				if !strings.Contains(src, marker) {
					t.Errorf("%s is missing %q", c.file, marker)
				}
			}
		})
	}
}
