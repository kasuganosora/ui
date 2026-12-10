package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/render"
)

// The Key/Value panel used to hardcode a 36pt row and a 36pt title band
// around 12pt captions. Row rhythm has to follow the type size (AppKit apps
// use 22 + (fontSize-11)*2) and land on the 4pt spacing grid, otherwise the
// inspector reads as three empty line boxes per item.
func TestDescriptionsRowHeightFollowsTypeAndGrid(t *testing.T) {
	cfg := DefaultConfig()
	h := CompactRowHeight(cfg, cfg.FontSizeSm)
	if h != 24 {
		t.Fatalf("compact 12pt row = %.0f, want 24", h)
	}
	if mod := int(h) % 4; mod != 0 {
		t.Errorf("row height %.0f is off the 4pt grid", h)
	}
	if CompactRowHeight(cfg, 11) >= CompactRowHeight(cfg, 14) {
		t.Error("row height did not grow with the font size")
	}
	if min := cfg.Leading(cfg.FontSizeSm); h <= min {
		t.Errorf("row %.0f does not clear the caption line box %.0f", h, min)
	}
	tree := core.NewTree()
	d := NewDescriptions(tree, cfg)
	if d.RowHeight() != h || d.HeaderHeight() != h {
		t.Errorf("defaults: row %.0f header %.0f, want %.0f", d.RowHeight(), d.HeaderHeight(), h)
	}
	// A host may request a comfortable row for a wide panel, but never one
	// that clips the caption's line box.
	d.SetRowHeight(28)
	if d.RowHeight() != 28 {
		t.Errorf("SetRowHeight(28) = %.0f", d.RowHeight())
	}
	d.SetRowHeight(8)
	if d.RowHeight() != 28 {
		t.Errorf("clipping row height was accepted: %.0f", d.RowHeight())
	}
	d.SetHeaderHeight(0)
	if d.HeaderHeight() != 0 {
		t.Errorf("title-less header band = %.0f", d.HeaderHeight())
	}
}

// Draw must use the token-derived band and rows: hosts compute how many items
// fit from RowHeight()/HeaderHeight(), so a second hardcoded geometry would
// silently clip the last row again.
func TestDescriptionsDrawsOnTheSameRhythm(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	cfg.TextRenderer = &colorProbeDrawer{}
	d := NewDescriptions(tree, cfg)
	d.SetTitle("Key")
	d.SetColumns(1)
	for i := 0; i < 3; i++ {
		d.AddItem(DescriptionItem{Label: "k", Value: "v"})
	}
	setBounds(tree, d, 0, 0, 320, 200)
	buf := render.NewCommandBuffer()
	d.Draw(buf)
	var rowTops []float32
	for _, lc := range paintCommands(buf) {
		c := lc.cmd
		if c.Type != render.CmdRect || c.Rect == nil || c.Rect.BorderWidth == 0 {
			continue
		}
		rowTops = append(rowTops, c.Rect.Bounds.Y)
	}
	if len(rowTops) != 3 {
		t.Fatalf("drew %d bordered rows, want 3: %v", len(rowTops), rowTops)
	}
	h := d.RowHeight()
	if rowTops[0] != d.HeaderHeight() {
		t.Errorf("first row at %.0f, want header band %.0f", rowTops[0], d.HeaderHeight())
	}
	for i := 1; i < len(rowTops); i++ {
		if got := rowTops[i] - rowTops[i-1]; got != h {
			t.Errorf("row gap %.0f, want %.0f", got, h)
		}
	}
}
