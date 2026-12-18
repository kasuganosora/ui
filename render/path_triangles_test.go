package render

import (
	"os"
	"strings"
	"testing"

	uimath "github.com/kasuganosora/ui/math"
)

func TestDrawTrianglesCopiesAndClipsToWholeTriangles(t *testing.T) {
	cb := NewCommandBuffer()
	white := uimath.ColorWhite
	vertices := []TriangleVertex{
		{X: 1, Y: 2, R: white.R, G: white.G, B: white.B, A: white.A},
		{X: 3, Y: 4, R: white.R, G: white.G, B: white.B, A: white.A},
		{X: 5, Y: 6, R: white.R, G: white.G, B: white.B, A: white.A},
		{X: 7, Y: 8}, // incomplete triangle, must be dropped
	}
	cb.DrawTriangles(vertices, 4, 0.5)
	vertices[0].X = 999 // caller may reuse its slice

	cmds := cb.Commands()
	if len(cmds) != 1 || cmds[0].Type != CmdTriangles {
		t.Fatalf("want one triangle command, got %+v", cmds)
	}
	got := cmds[0].Triangles
	if got == nil || len(got.Vertices) != 3 {
		t.Fatalf("want exactly 3 vertices, got %+v", got)
	}
	if got.Vertices[0].X != 1 || got.Vertices[2].Y != 6 {
		t.Errorf("vertices were not copied: %+v", got.Vertices)
	}
	if cmds[0].Opacity != 0.5 {
		t.Errorf("opacity = %v, want 0.5", cmds[0].Opacity)
	}
}

func TestTransformCommandTranslatesTriangles(t *testing.T) {
	cmd := Command{
		Type: CmdTriangles,
		Triangles: &TrianglesCmd{Vertices: []TriangleVertex{
			{X: 10, Y: 20}, {X: 30, Y: 40}, {X: 50, Y: 60},
		}},
		Opacity: 1,
	}
	transformCommand(&cmd, 5, -3, 0.5)
	if cmd.Triangles.Vertices[0].X != 15 || cmd.Triangles.Vertices[0].Y != 17 {
		t.Errorf("translation failed: %+v", cmd.Triangles.Vertices[0])
	}
	if cmd.Opacity != 0.5 {
		t.Errorf("opacity = %v, want 0.5", cmd.Opacity)
	}
}

func TestDrawPathFillsRealTriangles(t *testing.T) {
	path := NewPath()
	path.MoveTo(0, 0)
	path.LineTo(30, 0)
	path.LineTo(0, 30)
	path.Close()

	cb := NewCommandBuffer()
	cb.DrawPath(path, uimath.Color{}, 0, uimath.ColorRed, 1, 1)
	cmds := cb.Commands()
	if len(cmds) != 1 || cmds[0].Type != CmdTriangles {
		t.Fatalf("DrawPath fill must emit triangles, got %+v", cmds)
	}
	if n := len(cmds[0].Triangles.Vertices); n != 3 {
		t.Errorf("a triangle path should emit 3 vertices, got %d", n)
	}
	for _, v := range cmds[0].Triangles.Vertices {
		if v.R != uimath.ColorRed.R || v.A != uimath.ColorRed.A {
			t.Errorf("vertex colour = %+v, want red", v)
		}
	}
}

func TestDrawPathStrokeUsesRotatedQuads(t *testing.T) {
	path := NewPath()
	path.MoveTo(0, 0)
	path.LineTo(30, 30) // diagonal: the old fallback drew a horizontal rect

	cb := NewCommandBuffer()
	cb.DrawPath(path, uimath.ColorBlue, 2, uimath.Color{}, 1, 1)
	cmds := cb.Commands()
	if len(cmds) != 1 || cmds[0].Type != CmdTriangles {
		t.Fatalf("stroke must emit triangles, got %+v", cmds)
	}
	if cmds[0].ZOrder != 1 {
		t.Fatalf("stroke must keep the requested z-order, got %d", cmds[0].ZOrder)
	}
	vs := cmds[0].Triangles.Vertices
	if len(vs) != 6 {
		t.Fatalf("one segment needs 6 vertices, got %d", len(vs))
	}
	// The rotated quad must have both x and y offsets from the endpoints.
	hasOffAxis := false
	for _, v := range vs {
		if v.X < -1 || v.X > 31 || v.Y < -1 || v.Y > 31 {
			t.Errorf("stroke vertex out of bounds: %+v", v)
		}
		if (v.X != 0 && v.X != 30) || (v.Y != 0 && v.Y != 30) {
			hasOffAxis = true
		}
	}
	if !hasOffAxis {
		t.Error("stroke did not apply a perpendicular offset (still axis-aligned)")
	}
}

func polygonArea(pts []uimath.Vec2) float32 {
	var a float32
	for i := range pts {
		j := (i + 1) % len(pts)
		a += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
	}
	if a < 0 {
		a = -a
	}
	return a / 2
}

func TestTriangulatePolygonConcavePreservesArea(t *testing.T) {
	// L-shape, concave at (10,10).
	pts := []uimath.Vec2{
		{X: 0, Y: 0}, {X: 30, Y: 0}, {X: 30, Y: 10},
		{X: 10, Y: 10}, {X: 10, Y: 30}, {X: 0, Y: 30},
	}
	tris := triangulatePolygon(pts)
	if len(tris) < 2 {
		t.Fatalf("concave polygon needs at least 2 ears, got %d", len(tris))
	}
	var total float32
	for _, tri := range tris {
		total += polygonArea(tri[:])
	}
	want := polygonArea(pts)
	if absF(total-want) > 0.01 {
		t.Errorf("triangulated area = %v, want %v", total, want)
	}
}

// TestAllBackendsDrawTriangles guards the backend half of the path capability:
// the command exists but is useless if a platform's Submit ignores it.
func TestAllBackendsDrawTriangles(t *testing.T) {
	for _, file := range []string{
		"metal/backend.go",
		"gl/backend.go",
		"vulkan/render_commands.go",
		"dx9/backend.go",
		"dx11/backend.go",
		"../godot/backend.go",
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		src := string(data)
		if !strings.Contains(src, "render.CmdTriangles") {
			t.Errorf("%s does not handle CmdTriangles", file)
		}
	}
}
