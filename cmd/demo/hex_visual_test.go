package main

import (
	"testing"

	"github.com/kasuganosora/ui/render/capture"
)

// TestVisualHexViewSection renders the new hex editor section into a real
// Metal framebuffer. The frame is written to /tmp rather than testdata/ so
// this check does not add binary golden files to the repository.
func TestVisualHexViewSection(t *testing.T) {
	env := newTestEnv(t, 1280, 800)
	defer env.close()

	root, doc := env.buildSectionUI(t, "sec-hexview")
	section := doc.QueryByID("sec-hexview")
	if section == nil {
		t.Fatal("sec-hexview missing")
	}
	env.renderFrames(root, 3)

	img, err := capture.Screenshot(env.backend)
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	crop := env.cropLogical(img, env.tree.Get(section.ElementID()).Layout().Bounds)
	if err := capture.SavePNG(crop, "/tmp/goui_hexview_section.png"); err != nil {
		t.Fatalf("save frame: %v", err)
	}
	verifyNotUniform(t, crop, "hexview")
	if nc := countDistinctColors(crop, 0, 0, crop.Bounds().Dx(), crop.Bounds().Dy()); nc < minControlColors {
		t.Errorf("hexview section rendered only %d colors, want >= %d", nc, minControlColors)
	}
	t.Logf("hexview frame: %dx%d, distinct colors=%d", crop.Bounds().Dx(), crop.Bounds().Dy(),
		countDistinctColors(crop, 0, 0, crop.Bounds().Dx(), crop.Bounds().Dy()))
}

// TestVisualPlainTextViewSection does the same for the read-only long-text
// surface, proving real glyphs (not placeholder blocks) reach the framebuffer.
func TestVisualPlainTextViewSection(t *testing.T) {
	env := newTestEnv(t, 1280, 800)
	defer env.close()

	root, doc := env.buildSectionUI(t, "sec-plaintextview")
	section := doc.QueryByID("sec-plaintextview")
	if section == nil {
		t.Fatal("sec-plaintextview missing")
	}
	env.renderFrames(root, 3)

	img, err := capture.Screenshot(env.backend)
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	crop := env.cropLogical(img, env.tree.Get(section.ElementID()).Layout().Bounds)
	if err := capture.SavePNG(crop, "/tmp/goui_plaintextview_section.png"); err != nil {
		t.Fatalf("save frame: %v", err)
	}
	verifyNotUniform(t, crop, "plaintextview")
	if nc := countDistinctColors(crop, 0, 0, crop.Bounds().Dx(), crop.Bounds().Dy()); nc < minControlColors {
		t.Errorf("plaintextview section rendered only %d colors, want >= %d", nc, minControlColors)
	}
	t.Logf("plaintextview frame: %dx%d, distinct colors=%d", crop.Bounds().Dx(), crop.Bounds().Dy(),
		countDistinctColors(crop, 0, 0, crop.Bounds().Dx(), crop.Bounds().Dy()))
}
