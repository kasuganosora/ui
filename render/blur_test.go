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
