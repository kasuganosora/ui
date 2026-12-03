package main

import (
	"fmt"
	"testing"

	"github.com/kasuganosora/ui/render/capture"
	"github.com/kasuganosora/ui/widget"
)

// TestVisualDeclarativeTagSection renders the six declarative widget tags in
// the real demo document through a Metal framebuffer. The frame goes to /tmp
// so this check does not add binary golden files to the repository.
func TestVisualDeclarativeTagSection(t *testing.T) {
	env := newTestEnv(t, 1280, 800)
	defer env.close()

	root, doc := env.buildSectionUI(t, "sec-declarative")
	section := doc.QueryByID("sec-declarative")
	if section == nil {
		t.Fatal("sec-declarative missing")
	}

	cases := []struct {
		id   string
		want string
	}{
		{"dec-desc", "*widget.Descriptions"},
		{"dec-mb", "*widget.MenuBar"},
		{"dec-ri", "*widget.RangeInput"},
		{"dec-tp", "*widget.TimePicker"},
		{"dec-vg", "*widget.VirtualGrid"},
		{"dec-vl", "*widget.VirtualList"},
	}
	for _, tc := range cases {
		w := doc.QueryByID(tc.id)
		if w == nil {
			t.Fatalf("#%s is missing from the demo document", tc.id)
		}
		if got := fmt.Sprintf("%T", w); got != tc.want {
			t.Errorf("#%s resolved to %s, want %s", tc.id, got, tc.want)
		}
	}
	desc := doc.QueryByID("dec-desc").(*widget.Descriptions)
	if items := desc.Items(); len(items) != 3 || items[0].Value != "example.com" || items[2].Label != "Method" {
		t.Errorf("declarative descriptions body was not applied: %+v", items)
	}

	env.renderFrames(root, 3)
	// A title plus two rows of 36px items needs at least 108px; a shorter box
	// silently clips the last item with no warning.
	if got := desc.Bounds().Height; got < 108 {
		t.Errorf("descriptions bounds %.1f is too short for its 3 items", got)
	}
	for _, tc := range cases {
		w := doc.QueryByID(tc.id)
		b := env.tree.Get(w.ElementID()).Layout().Bounds
		if b.Width <= 0 || b.Height <= 0 {
			t.Errorf("#%s collapsed in AutoLayout: %+v", tc.id, b)
		}
	}

	img, err := capture.Screenshot(env.backend)
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	crop := env.cropLogical(img, env.tree.Get(section.ElementID()).Layout().Bounds)
	if err := capture.SavePNG(crop, "/tmp/goui_declarative_tags.png"); err != nil {
		t.Fatalf("save frame: %v", err)
	}
	verifyNotUniform(t, crop, "declarative tags")
	nc := countDistinctColors(crop, 0, 0, crop.Bounds().Dx(), crop.Bounds().Dy())
	if nc < minControlColors {
		t.Errorf("declarative section rendered only %d colors, want >= %d", nc, minControlColors)
	}
	t.Logf("declarative tags frame: %dx%d, distinct colors=%d",
		crop.Bounds().Dx(), crop.Bounds().Dy(), nc)
}
