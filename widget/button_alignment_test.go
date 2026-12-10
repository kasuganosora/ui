package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

func buttonTextX(t *testing.T, b *Button, cfg *Config) float32 {
	t.Helper()
	buf := render.NewCommandBuffer()
	b.Draw(buf)
	for _, lc := range paintCommands(buf) {
		c := lc.cmd
		if c.Type == render.CmdText && c.Text != nil {
			return c.Text.X
		}
	}
	t.Fatal("button drew no text command")
	return 0
}

// A source-list row is a text-only, left-aligned button. Without an align
// option hosts had to fake it with oversized bounded buttons, which is what
// produced the clunky sidebar rows in dark desktop apps.
func TestButtonAlignKeepsTheLabelOnTheSpacingGrid(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	probe := &colorProbeDrawer{}
	cfg.TextRenderer = probe
	b := NewButton(tree, "Domains", cfg)
	setBounds(tree, b, 100, 0, 160, 24)
	tw := probe.MeasureText("Domains", cfg.FontSize)

	center := buttonTextX(t, b, cfg)
	if want := 100 + (160-tw)/2; center != want {
		t.Errorf("centre label at %.0f, want %.0f", center, want)
	}
	b.SetAlign(ButtonAlignLeft)
	if b.Align() != ButtonAlignLeft {
		t.Error("SetAlign did not stick")
	}
	if got := buttonTextX(t, b, cfg); got != 100+cfg.SpaceSM {
		t.Errorf("left label at %.0f, want %.0f (SpaceSM inset)", got, 100+cfg.SpaceSM)
	}
	b.SetAlign(ButtonAlignRight)
	if got := buttonTextX(t, b, cfg); got != 100+160-cfg.SpaceSM-tw {
		t.Errorf("right label at %.0f, want %.0f", got, 100+160-cfg.SpaceSM-tw)
	}
}

// Hover/pressed washes must come from the theme. Hardcoded #f3f3f3 /
// #e8e8e8 flashed white around every dark-theme chrome button.
func TestButtonHoverUsesThemeDerivedSurface(t *testing.T) {
	tree := core.NewTree()
	cfg := DefaultConfig()
	cfg.TextRenderer = &colorProbeDrawer{}
	cfg.TextColor = uimath.ColorHex("#D4D4D4")
	b := NewButton(tree, "All", cfg)
	b.SetVariant(ButtonText)
	setBounds(tree, b, 0, 0, 160, 24)

	buf := render.NewCommandBuffer()
	b.Draw(buf)
	bg := b.bgColor()
	if bg.A != 0 {
		t.Errorf("text button should be transparent, got %+v", bg)
	}
	if got := hoverSurface(cfg, 0.06); got != (func() uimath.Color {
		c := cfg.TextColor
		c.A = 0.06
		return c
	})() {
		t.Errorf("hover wash does not derive from TextColor: %+v", got)
	}
	// A light theme gets a dark wash, a dark theme a light one: no fixed
	// light-grey rectangle in either direction.
	light := DefaultConfig()
	light.TextColor = uimath.ColorHex("#111111")
	if hoverSurface(light, 0.12).R > hoverSurface(cfg, 0.12).R {
		t.Error("hover wash did not follow the theme's text luminance")
	}
}
