package widget

import (
	"testing"

	"github.com/kasuganosora/ui/render"
)

// A long tab strip should not need a cloned Config just to change its own
// padding: cfg.SpaceMD also sizes buttons, inputs and menus on the same page.
func TestTabsOwnTheirHeaderPadding(t *testing.T) {
	tree := newTestTree()
	cfg := cfgWithTextRenderer()
	items := []TabPanel{{Value: "t1", Label: "First"}, {Value: "t2", Label: "Second"}}
	tabs := NewTabs(tree, items, cfg)
	setBounds(tree, tabs, 10, 10, 400, 300)
	defer tabs.Destroy()

	tabWidth := func(i int) float32 {
		buf := render.NewCommandBuffer()
		tabs.Draw(buf)
		return tree.Get(tabs.tabIDs[i]).Layout().Bounds.Width
	}
	labelW := cfg.TextRenderer.MeasureText("First", cfg.FontSize)
	before := tabWidth(0)
	if before != labelW+cfg.SpaceMD*2 {
		t.Fatalf("default tab width %.1f, want %.1f", before, labelW+cfg.SpaceMD*2)
	}

	tabs.SetTabPadding(5.5)
	if tabs.TabPadding() != 5.5 {
		t.Errorf("TabPadding = %.1f", tabs.TabPadding())
	}
	after := tabWidth(0)
	if after != labelW+11 {
		t.Errorf("padded tab width %.1f, want %.1f", after, labelW+11)
	}
	if cfg.SpaceMD != 16 {
		t.Errorf("page-level SpaceMD changed to %.1f", cfg.SpaceMD)
	}
	if second := tabWidth(1); second <= after {
		t.Errorf("second tab width %.1f did not grow with its longer label", second)
	}

	tabs.SetTabPadding(0)
	if got := tabWidth(0); got != before {
		t.Errorf("reset padding width %.1f, want %.1f", got, before)
	}
}

func TestTabsHoverUsesTheme(t *testing.T) {
	for _, placement := range []TabPlacement{TabPlacementTop, TabPlacementLeft} {
		for _, theme := range []TabTheme{TabThemeNormal, TabThemeCard} {
			tree := newTestTree()
			cfg := cfgWithTextRenderer()
			cfg.TextColor, cfg.BgColor = cfg.BgColor, cfg.TextColor
			tabs := NewTabs(tree, []TabPanel{{Value: "one", Label: "One"}, {Value: "two", Label: "Two"}}, cfg)
			tabs.SetPlacement(placement)
			tabs.SetTheme(theme)
			setBounds(tree, tabs, 10, 10, 400, 300)
			tree.SetHovered(tabs.tabIDs[1], true)
			buf := render.NewCommandBuffer()
			tabs.Draw(buf)
			bounds := tree.Get(tabs.tabIDs[1]).Layout().Bounds
			found := false
			for _, cmd := range buf.Commands() {
				if cmd.Rect != nil && cmd.Rect.Bounds.X == bounds.X && cmd.Rect.Bounds.Y == bounds.Y &&
					cmd.Rect.FillColor == hoverSurface(cfg, 0.06) {
					found = true
				}
			}
			tabs.Destroy()
			if !found {
				t.Errorf("missing themed hover for placement %v, theme %v", placement, theme)
			}
		}
	}
}
