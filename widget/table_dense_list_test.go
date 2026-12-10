package widget

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// A dense host list (network debugger, log viewer) needs a status gutter,
// per-cell badges and its own chrome. These guards pin the new API to the
// behaviour of the existing plain Table so neither side can drift.

func denseTable(t *testing.T) (*core.Tree, *Table, *Config, *tableTextProbe) {
	t.Helper()
	tree := core.NewTree()
	cfg := DefaultConfig()
	probe := &tableTextProbe{}
	cfg.TextRenderer = probe
	tb := NewTable(tree, []TableColumn{
		{ColKey: "id", Title: "#", Width: 34, Sorter: true},
		{ColKey: "url", Title: "URL", Width: 0, Sorter: true},
		{ColKey: "method", Title: "Method", Width: 58, Sorter: true},
	}, cfg)
	tb.SetRows([][]string{{"1", "https://a.example", "POST"}, {"2", "https://b.example", "GET"}})
	bounds(tree, tb.ElementID(), 0, 0, 400, 200)
	return tree, tb, cfg, probe
}

func rectsWithFill(buf *render.CommandBuffer, color uimath.Color) int {
	n := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == color {
			n++
		}
	}
	return n
}

func TestTableDenseDefaultsMatchPlainTable(t *testing.T) {
	_, tb, cfg, _ := denseTable(t)
	if tb.GutterWidth() != 0 || tb.HeaderHeight() != 48 {
		t.Fatalf("defaults drifted: gutter %.0f header %.0f", tb.GutterWidth(), tb.HeaderHeight())
	}
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	// Three interleaved column rules (two columns x two rows + two header
	// rules) plus the per-row bottom rules and the header bottom rule.
	if !tb.rowDividers || tb.columnDividers != nil || tb.sortIndicator {
		t.Fatal("new chrome leaked into the default table")
	}
	if w := tb.colWidths(); w[1] != 400-34-58 {
		t.Fatalf("auto column width %.0f", w[1])
	}
	_ = cfg
}

func TestTableGutterShiftsGeometryAndHitTests(t *testing.T) {
	tree, tb, _, _ := denseTable(t)
	const gutter = 30
	tb.SetGutterWidth(gutter)
	tb.SetHeaderHeight(27)
	if got := tb.GutterWidth(); got != gutter {
		t.Fatalf("gutter %.0f", got)
	}
	if w := tb.colWidths(); w[1] != 400-gutter-34-58 {
		t.Fatalf("auto column width ignored the gutter: %.0f", w[1])
	}
	// A click in the gutter must not address a column; the first column
	// starts exactly where the gutter ends.
	var got struct{ clicks, cols int }
	tb.OnRowClick(func(ctx RowEventContext) { got.clicks++; got.cols = ctx.ColIndex })
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft,
		gutter+10, rowY(tb, 0), event.Modifiers{})
	if got.clicks != 1 || got.cols != 0 {
		t.Fatalf("first column click: %+v", got)
	}
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft,
		gutter+34+10, rowY(tb, 0), event.Modifiers{})
	if got.clicks != 2 || got.cols != 1 {
		t.Fatalf("auto column click: %+v", got)
	}
	// Header sort follows the same origin.
	dispatchMouse(tree, tb.ElementID(), event.MouseClick, event.MouseButtonLeft,
		gutter+50, 10, event.Modifiers{})
	if tb.sortKey != "url" {
		t.Fatalf("header click in the auto column sorted %q", tb.sortKey)
	}
}

func TestTableStylerDecoratesPaintedCellsOnly(t *testing.T) {
	_, tb, _, probe := denseTable(t)
	const gutter = 30
	tb.SetGutterWidth(gutter)
	dot := uimath.ColorHex("#34C759")
	badge := uimath.ColorHex("#2F6DB5")
	white := uimath.RGBA(1, 1, 1, 1)
	calls := map[string]int{}
	tb.SetStyler(func(row, col int, value string) TableCellStyle {
		calls["total"]++
		if col == -1 {
			calls["gutter"]++
			return TableCellStyle{Dot: dot}
		}
		if col == 2 {
			calls["method"]++
			return TableCellStyle{Badge: badge, Icon: TableIconBrowser}
		}
		return TableCellStyle{}
	})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	if calls["gutter"] != 2 || calls["method"] != 2 || calls["total"] != 8 {
		t.Fatalf("styler calls: %+v (want 2 gutters, 2 methods, 8 total)", calls)
	}
	if n := rectsWithFill(buf, dot); n != 2 {
		t.Fatalf("painted %d status dots, want 2", n)
	}
	if n := rectsWithFill(buf, badge); n != 2 {
		t.Fatalf("painted %d method badges, want 2", n)
	}
	// The badge text stays at z=3 while its pill is at z=2, and the icon
	// shifts the text origin without truncating the URL column.
	x, _, ok := probe.find("POST")
	if !ok {
		t.Fatal("POST cell was not painted")
	}
	if x <= 30+34+tb.colWidths()[1] {
		t.Fatalf("method text origin %.0f is not in its column", x)
	}
	// Browser favicon: three concentric circles per cell.
	circles := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.Corners.IsUniform() && cmd.Rect.Corners.TopLeft > 0 {
			circles++
		}
	}
	if circles < 6 {
		t.Fatalf("favicon rings = %d, want at least 6", circles)
	}
	_ = white
}

func TestTableGutterDotOffsetIconSizeAndSeededSort(t *testing.T) {
	_, tb, _, probe := denseTable(t)
	tb.SetGutterWidth(30)
	tb.SetSort("id", false)
	tb.SetSortIndicator(true)
	dot := uimath.ColorHex("#60C253")
	tb.SetStyler(func(row, col int, value string) TableCellStyle {
		if col == -1 {
			return TableCellStyle{Dot: dot, DotOffset: 5}
		}
		if col == 2 {
			return TableCellStyle{Icon: TableIconLock, IconSize: 10}
		}
		return TableCellStyle{}
	})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == dot {
			want := float32(30)/2 - float32(9)/2 + 5
			if got := cmd.Rect.Bounds.X; got != want {
				t.Fatalf("gutter dot x %.1f, want %.1f", got, want)
			}
		}
	}
	if _, _, ok := probe.find("^"); !ok {
		t.Error("seeded sort did not paint the ascending caret")
	}
	// A 10pt icon reserves 14pt of text space; the default 14pt icon would
	// reserve 18pt and push the text of a narrow column into its neighbour.
	x, _, ok := probe.find("POST")
	if !ok {
		t.Fatal("decorated text was dropped")
	}
	inset := tableCellInset(tb.config, 58)
	if x != 30+34+tb.colWidths()[1]+inset+14 {
		t.Errorf("text origin %.1f does not follow IconSize", x)
	}
}

func TestTableChromeAndDividersAreIndependent(t *testing.T) {
	_, tb, cfg, probe := denseTable(t)
	header := uimath.ColorHex("#202020")
	stripe := uimath.ColorHex("#272727")
	selection := uimath.ColorHex("#D07B1E")
	divider := uimath.ColorHex("#3D3D3D")
	tb.SetChrome(TableChrome{Header: header, Stripe: stripe, Selection: selection, Divider: divider})
	tb.SetColumnDividers(true)
	tb.SetRowDividers(false)
	tb.SetSortIndicator(true)
	tb.SetSelectedRows([]int{1})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	if n := rectsWithFill(buf, header); n == 0 {
		t.Error("header fill ignored chrome")
	}
	if n := rectsWithFill(buf, stripe); n == 0 {
		t.Error("stripe ignored chrome")
	}
	if n := rectsWithFill(buf, selection); n == 0 {
		t.Error("selection ignored chrome")
	}
	if n := rectsWithFill(buf, divider); n == 0 {
		t.Error("column dividers were not painted")
	}
	if n := rectsWithFill(buf, cfg.Hairline()); n != 0 {
		t.Errorf("%d theme hairlines leaked through chrome", n)
	}
	if n := rectsWithFill(buf, cfg.PrimaryColor.WithAlpha(0.16)); n != 0 {
		t.Error("solid chrome selection still painted the translucent tint")
	}
	// Only the header bottom rule may be full-width; row-bottom rules are off.
	full := 0
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil &&
			cmd.Rect.FillColor == divider && cmd.Rect.Bounds.Width == 400 {
			full++
		}
	}
	if full != 1 {
		t.Errorf("%d full-width divider rules, want only the header bottom rule", full)
	}
	if _, _, ok := probe.find("^"); !ok {
		// sortKey is empty until a header click, so no caret is expected yet.
		tb.sortKey = "id"
		buf.Reset()
		tb.Draw(buf)
		if _, _, ok := probe.find("^"); !ok {
			t.Error("sort indicator caret was not painted")
		}
	}
}

// Dense menus (13 column toggles plus the row actions) must stay inside a
// real window without removing entries. The height setter is shared by
// layout, painting and hit testing.
func TestContextMenuDenseItemHeightIsHonoredByHitTests(t *testing.T) {
	tree := core.NewTree()
	cm := NewContextMenu(tree, DefaultConfig())
	for i := 0; i < 30; i++ {
		cm.AddItem(ContextMenuItem{Label: "item"})
	}
	cm.SetItemHeight(22)
	cm.Show(10, 10)
	want := 30*22 + DefaultConfig().SpaceXS*2
	if got := cm.MenuRect().Height; got != want {
		t.Fatalf("menu height %.0f, want %.0f", got, want)
	}
	if got := cm.itemAt(20, 10+DefaultConfig().SpaceXS+22*29+1); got != 29 {
		t.Fatalf("last dense item hit = %d, want 29", got)
	}
}

// A host that loosens its row rhythm must be able to grow the pill and the
// status dot with it, otherwise bigger rows just contain smaller badges.
func TestTableDenseStyleControlsBadgeHeightAndDotSize(t *testing.T) {
	_, tb, cfg, _ := denseTable(t)
	tb.SetGutterWidth(30)
	tb.SetRowHeight(28)
	badge := uimath.ColorHex("#2359A8")
	dot := uimath.ColorHex("#60C253")
	tb.SetStyler(func(row, col int, value string) TableCellStyle {
		if col == -1 {
			return TableCellStyle{Dot: dot, DotSize: 10}
		}
		if col == 2 {
			return TableCellStyle{Badge: badge, BadgeHeight: 14}
		}
		return TableCellStyle{}
	})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	pills, dots := 0, 0
	for _, cmd := range buf.Commands() {
		if cmd.Type != render.CmdRect || cmd.Rect == nil {
			continue
		}
		if cmd.Rect.FillColor == badge {
			pills++
			if cmd.Rect.Bounds.Height != 14 {
				t.Errorf("pill height %.0f, want 14", cmd.Rect.Bounds.Height)
			}
		}
		if cmd.Rect.FillColor == dot {
			dots++
			if cmd.Rect.Bounds.Width != 10 {
				t.Errorf("dot diameter %.0f, want 10", cmd.Rect.Bounds.Width)
			}
		}
	}
	if pills != 2 || dots != 2 {
		t.Fatalf("painted %d pills / %d dots, want 2 each", pills, dots)
	}
	// Vertical centring follows the taller row, and consecutive pills are
	// exactly one row apart.
	var ys []float64
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == badge {
			ys = append(ys, float64(cmd.Rect.Bounds.Y))
		}
	}
	if len(ys) != 2 {
		t.Fatalf("pill origins %v", ys)
	}
	wantY := float64(tb.HeaderHeight()) + (float64(tb.RowHeight())-14)/2
	for i, got := range ys {
		if got != wantY+float64(i)*float64(tb.RowHeight()) {
			t.Errorf("pill %d y %.1f, want %.1f", i, got, wantY+float64(i)*float64(tb.RowHeight()))
		}
	}
	_ = cfg
}

// The reading gutter is a table-level decision: page-level SpaceMD also
// sizes buttons, inputs and menus, so a host list must be able to widen its
// cell inset without loosening the rest of the window.
func TestTableCellInsetIsIndependentOfPageSpacing(t *testing.T) {
	_, tb, cfg, probe := denseTable(t)
	if tb.CellInset() != 0 {
		t.Fatal("default inset should be derived from the theme")
	}
	tb.SetGutterWidth(30)
	tb.SetCellInset(8)
	if got := tb.CellInset(); got != 8 {
		t.Fatalf("cell inset %.0f", got)
	}
	if got := tableCellInset(tb.config, 58); got != 58.0/4 {
		// 58pt column caps the page-level 16pt token at width/4.
		t.Errorf("page-level spacing changed to %.0f", got)
	}
	_ = cfg
	badge := uimath.ColorHex("#2359A8")
	tb.SetStyler(func(row, col int, value string) TableCellStyle {
		if col == 2 {
			return TableCellStyle{Badge: badge, BadgePad: 5, Icon: TableIconLock, IconSize: 10}
		}
		return TableCellStyle{}
	})
	buf := render.NewCommandBuffer()
	tb.Draw(buf)
	// The library fits the inset by need: only columns whose measured labels
	// cannot spare 2*inset widen, and never by more than 2*inset.
	// ColumnBounds is the public geometry source, so hosts no longer
	// reconstruct colWidths().
	methodBox := tb.ColumnBounds(2)
	if methodBox.Width < 58 || methodBox.Width > 58+16 {
		t.Fatalf("fitted method width %.0f, want 58..74", methodBox.Width)
	}
	if w := tb.ColumnBounds(0).Width; w < 34 || w > 34+16 {
		t.Errorf("fitted # width %.0f, want 34..50", w)
	}
	if w := tb.ColumnBounds(1).Width; w < 240 || w > 290 {
		t.Errorf("auto URL width %.0f, want 240..290", w)
	}
	methodX := methodBox.X
	x, _, ok := probe.find("POST")
	if !ok {
		t.Fatal("POST cell missing")
	}
	// inset + icon advance + badge pad
	want := methodX + 8 + (10 + 4) + 5
	if x != want {
		t.Errorf("decorated text x %.0f, want %.0f", x, want)
	}
	// The pill's left edge sits on the inset, not on the divider.
	for _, cmd := range buf.Commands() {
		if cmd.Type == render.CmdRect && cmd.Rect != nil && cmd.Rect.FillColor == badge {
			if got := cmd.Rect.Bounds.X; got != methodX+8+14 {
				t.Errorf("pill left edge %.0f, want %.0f", got, methodX+8+14)
			}
		}
	}
	// A narrow column caps the inset so it cannot eat the whole cell.
	if got := tb.insetFor(20); got != 5 {
		t.Errorf("inset for a 20pt column = %.0f, want 5", got)
	}
}
