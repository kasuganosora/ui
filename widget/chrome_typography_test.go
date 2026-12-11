package widget

import (
	"testing"

	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// Dense chrome (source lists, pane labels, find bars, tab strips) reads as a
// caption, not as body text. Hosts used to clone the whole page Config or
// accept 14pt labels in a 24pt control just to get one smaller caption.
// These guards pin the per-component typography and reading-gutter overrides
// to the draw geometry, so layout, hit tests and painting cannot drift.

func drawnTextRect(buf *render.CommandBuffer, lineH float32) uimath.Rect {
	for _, cmd := range buf.Commands() {
		if cmd.Type != render.CmdRect || cmd.Rect == nil {
			continue
		}
		r := cmd.Rect.Bounds
		if r.Height > lineH-0.01 && r.Height < lineH+0.01 {
			return r
		}
	}
	return uimath.Rect{}
}

func TestButtonOwnsFontSizeAndLabelInset(t *testing.T) {
	tree := newTestTree()
	cfg := cfgWithTextRenderer()
	btn := NewButton(tree, "All", cfg)
	setBounds(tree, btn, 10, 20, 120, 24)
	btn.SetAlign(ButtonAlignLeft)
	defer btn.Destroy()

	if btn.FontSize() != cfg.FontSize || btn.LabelInset() != cfg.SpaceSM {
		t.Fatalf("defaults drifted: font %.1f inset %.1f", btn.FontSize(), btn.LabelInset())
	}
	draw := func() uimath.Rect {
		buf := render.NewCommandBuffer()
		btn.Draw(buf)
		return drawnTextRect(buf, btn.FontSize()*1.2)
	}
	before := draw()
	if !approx(before.X, 18, 0.01) || !approx(before.Width, 104, 0.01) || !approx(before.Height, 16.8, 0.01) {
		t.Errorf("default label rect = %+v", before)
	}

	btn.SetFontSize(11)
	btn.SetLabelInset(12)
	if btn.FontSize() != 11 || btn.LabelInset() != 12 {
		t.Fatalf("overrides not owned: font %.1f inset %.1f", btn.FontSize(), btn.LabelInset())
	}
	after := draw()
	if !approx(after.X, 22, 0.01) || !approx(after.Width, 96, 0.01) || !approx(after.Height, 13.2, 0.01) {
		t.Errorf("caption label rect = %+v, want X=22 W=96 H=13.2", after)
	}
	if cfg.FontSize != 14 || cfg.SpaceSM != 8 {
		t.Error("page-level tokens changed")
	}

	btn.SetFontSize(0)
	btn.SetLabelInset(0)
	if reset := draw(); reset != before {
		t.Errorf("reset label rect = %+v, want %+v", reset, before)
	}
}

func TestInputOwnsFontSizeAndContentInset(t *testing.T) {
	tree := newTestTree()
	cfg := cfgWithTextRenderer()
	inp := NewInput(tree, cfg)
	setBounds(tree, inp, 10, 20, 200, 24)
	inp.SetValue("hello")
	defer inp.Destroy()

	if inp.FontSize() != cfg.FontSize || inp.ContentInset() != cfg.SpaceSM {
		t.Fatalf("defaults drifted: font %.1f inset %.1f", inp.FontSize(), inp.ContentInset())
	}
	draw := func() uimath.Rect {
		buf := render.NewCommandBuffer()
		inp.Draw(buf)
		return drawnTextRect(buf, inp.FontSize()*1.2)
	}
	before := draw()
	if !approx(before.X, 18, 0.01) || !approx(before.Width, 184, 0.01) || !approx(before.Height, 16.8, 0.01) {
		t.Errorf("default text rect = %+v", before)
	}

	inp.SetFontSize(11)
	inp.SetContentInset(12)
	if inp.FontSize() != 11 || inp.ContentInset() != 12 {
		t.Fatalf("overrides not owned: font %.1f inset %.1f", inp.FontSize(), inp.ContentInset())
	}
	if got, want := inp.measureRunes([]rune("hello")), float32(5*11*0.6); !approx(got, want, 0.01) {
		t.Errorf("measureRunes used the page font: %.1f, want %.1f", got, want)
	}
	after := draw()
	if !approx(after.X, 22, 0.01) || !approx(after.Width, 176, 0.01) || !approx(after.Height, 13.2, 0.01) {
		t.Errorf("caption text rect = %+v, want X=22 W=176 H=13.2", after)
	}
	if got := inp.hitTestChar(22); got != 0 {
		t.Errorf("hit test at the new inset returned rune %d, want 0", got)
	}
	if cfg.FontSize != 14 || cfg.SpaceSM != 8 {
		t.Error("page-level tokens changed")
	}

	inp.SetFontSize(0)
	inp.SetContentInset(0)
	if reset := draw(); reset != before {
		t.Errorf("reset text rect = %+v, want %+v", reset, before)
	}
}

func TestTabsOwnFontSizeForLabelsAndHitTests(t *testing.T) {
	tree := newTestTree()
	cfg := cfgWithTextRenderer()
	items := []TabPanel{{Value: "t1", Label: "First"}, {Value: "t2", Label: "Second"}}
	tabs := NewTabs(tree, items, cfg)
	setBounds(tree, tabs, 10, 10, 400, 300)
	defer tabs.Destroy()

	if tabs.FontSize() != cfg.FontSize {
		t.Fatalf("default font %.1f", tabs.FontSize())
	}
	tabWidth := func(i int) float32 {
		buf := render.NewCommandBuffer()
		tabs.Draw(buf)
		return tree.Get(tabs.tabIDs[i]).Layout().Bounds.Width
	}
	before := tabWidth(0)
	tabs.SetFontSize(11)
	tabs.SetTabPadding(8)
	if tabs.FontSize() != 11 || tabs.TabPadding() != 8 {
		t.Fatalf("overrides not owned: font %.1f pad %.1f", tabs.FontSize(), tabs.TabPadding())
	}
	want := cfg.TextRenderer.MeasureText("First", 11) + 16
	if after := tabWidth(0); !approx(after, want, 0.01) || after >= before {
		t.Errorf("caption tab width %.1f, want %.1f (before %.1f)", after, want, before)
	}
	buf := render.NewCommandBuffer()
	tabs.Draw(buf)
	if r := drawnTextRect(buf, 11*1.2); r.Width == 0 || !approx(r.Height, 13.2, 0.01) {
		t.Errorf("tab label was not painted at the caption size: %+v", r)
	}

	tabs.SetFontSize(0)
	if got := tabWidth(0); !approx(got, cfg.TextRenderer.MeasureText("First", 14)+16, 0.01) {
		t.Errorf("reset font width %.1f", got)
	}
	if cfg.FontSize != 14 {
		t.Error("page-level font changed")
	}
}
