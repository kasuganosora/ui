package widget

import (
	"math"

	"github.com/kasuganosora/ui/core"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// CompactRowHeight is the height of a dense list/table/Key-Value row for a
// given font size. Row height has to be a function of type size: a fixed 36pt
// row around 12pt captions reads as three empty line boxes, and a resized
// font either cramps or strands the row (the same bug AppKit apps fix with
// height = 22 + (fontSize - 11) * 2). Results snap to the 4pt spacing grid
// so the row lands on the same rhythm as the surrounding padding.
func CompactRowHeight(cfg *Config, fontSize float32) float32 {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if fontSize <= 0 {
		fontSize = cfg.FontSizeSm
	}
	h := 22 + (fontSize-11)*2
	if min := cfg.Leading(fontSize) + cfg.SpaceXS; h < min {
		h = min
	}
	return float32(math.Round(float64(h/4))) * 4
}

// DescriptionItem is a label-value pair.
type DescriptionItem struct {
	Label string
	Value string
}

// Descriptions displays a list of label-value pairs.
type Descriptions struct {
	Base
	title    string
	items    []DescriptionItem
	columns  int
	bordered bool
	rowH     float32
	headerH  float32
}

func NewDescriptions(tree *core.Tree, cfg *Config) *Descriptions {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	rowH := CompactRowHeight(cfg, cfg.FontSizeSm)
	return &Descriptions{
		Base:     NewBase(tree, core.TypeCustom, cfg),
		columns:  3,
		bordered: true,
		rowH:     rowH,
		headerH:  rowH,
	}
}

func (d *Descriptions) Title() string            { return d.title }
func (d *Descriptions) Items() []DescriptionItem { return d.items }
func (d *Descriptions) Columns() int             { return d.columns }
func (d *Descriptions) Bordered() bool           { return d.bordered }
func (d *Descriptions) SetTitle(t string)        { d.title = t }
func (d *Descriptions) SetColumns(c int)         { d.columns = c }
func (d *Descriptions) SetBordered(b bool)       { d.bordered = b }

// RowHeight / HeaderHeight expose the real drawing rhythm so a host can
// compute how many rows fit its panel instead of guessing 36pt. Both setters
// ignore values that would clip the caption's line box.
func (d *Descriptions) RowHeight() float32    { return d.rowH }
func (d *Descriptions) HeaderHeight() float32 { return d.headerH }

func (d *Descriptions) SetRowHeight(h float32) {
	if h >= d.minRowHeight() {
		d.rowH = h
	}
}

// SetHeaderHeight accepts 0 for a title-less (column-header only) panel.
func (d *Descriptions) SetHeaderHeight(h float32) {
	if h >= 0 {
		d.headerH = h
	}
}

func (d *Descriptions) minRowHeight() float32 {
	return d.config.Leading(d.config.FontSizeSm) + d.config.SpaceXS
}

func (d *Descriptions) AddItem(item DescriptionItem) {
	d.items = append(d.items, item)
}

func (d *Descriptions) ClearItems() {
	d.items = d.items[:0]
}

func (d *Descriptions) Draw(buf *render.CommandBuffer) {
	bounds := d.Bounds()
	if bounds.IsEmpty() {
		return
	}
	cfg := d.config
	headerH := float32(0)

	// Title band follows the same row rhythm as the data rows: a 36pt band
	// above 24pt rows made the Key/Value panel look like it had a missing
	// first row.
	if d.title != "" && cfg.TextRenderer != nil {
		headerH = d.headerH
		lh := cfg.TextRenderer.LineHeight(cfg.FontSize)
		cfg.TextRenderer.DrawText(buf, d.title, bounds.X, bounds.Y+(headerH-lh)/2, cfg.FontSize, bounds.Width, cfg.TextColor, 1)
	}

	if d.columns <= 0 {
		d.columns = 1
	}
	colW := bounds.Width / float32(d.columns)
	labelW := colW * 0.4

	y := bounds.Y + headerH
	for i, item := range d.items {
		col := i % d.columns
		row := i / d.columns
		cx := bounds.X + float32(col)*colW
		cy := y + float32(row)*d.rowH

		if cy+d.rowH > bounds.Y+bounds.Height {
			break
		}

		// Border
		if d.bordered {
			buf.DrawRect(render.RectCmd{
				Bounds:      uimath.NewRect(cx, cy, colW, d.rowH),
				BorderColor: cfg.BorderColor,
				BorderWidth: 1,
			}, 1, 1)
			// Label background
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(cx, cy, labelW, d.rowH),
				FillColor: uimath.RGBA(0, 0, 0, 0.02),
			}, 1, 1)
		}

		if cfg.TextRenderer != nil {
			lh := cfg.TextRenderer.LineHeight(cfg.FontSizeSm)
			cfg.TextRenderer.DrawText(buf, item.Label, cx+cfg.SpaceSM, cy+(d.rowH-lh)/2, cfg.FontSizeSm, labelW-cfg.SpaceSM*2, cfg.TextSecondaryColor, 1)
			cfg.TextRenderer.DrawText(buf, item.Value, cx+labelW+cfg.SpaceSM, cy+(d.rowH-lh)/2, cfg.FontSizeSm, colW-labelW-cfg.SpaceSM*2, cfg.TextColor, 1)
		}
	}
}
