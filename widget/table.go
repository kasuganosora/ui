package widget

import (
	"sort"
	"strings"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// TableColumnAlign represents column alignment.
type TableColumnAlign int

const (
	TableAlignLeft TableColumnAlign = iota // default
	TableAlignCenter
	TableAlignRight
)

// TableColumnFixed represents column fixed position.
type TableColumnFixed int

const (
	TableFixedNone TableColumnFixed = iota
	TableFixedLeft
	TableFixedRight
)

// TableColumn defines a column in the table.
type TableColumn struct {
	ColKey   string           // column key for data mapping
	Title    string           // column header text
	Width    float32          // column width, 0 = auto
	Align    TableColumnAlign // horizontal alignment
	Fixed    TableColumnFixed // fixed column position
	Ellipsis bool             // text overflow ellipsis
	Sorter   bool             // whether column is sortable
}

// RowEventContext provides context for row events. GlobalX/GlobalY and
// ColIndex are populated by Table for every row event; a context-menu host
// uses the coordinates to place its menu at the pointer.
type RowEventContext struct {
	RowIndex  int
	ColIndex  int
	GlobalX   float32
	GlobalY   float32
	Modifiers event.Modifiers
}

// CellEventContext provides context for cell events.
type CellEventContext struct {
	RowIndex int
	ColIndex int
}

// Table is a data table with column headers and rows.
type Table struct {
	Base
	columns    []TableColumn
	rows       [][]string
	rowHeight  float32
	headerH    float32
	stripe     bool   // striped rows
	bordered   bool   // show borders
	hover      bool   // show hover state
	size       Size   // table size
	rowKey     string // field name for unique row id
	hoveredRow int    // -1 = none

	onRowClick        func(ctx RowEventContext)  // called on row click
	onCellClick       func(ctx CellEventContext) // called on cell click
	onPageChange      func(pageInfo PageInfo)    // called on page change
	onSortChange      func(sort SortInfo)        // called on sort change
	onRowContextMenu  func(ctx RowEventContext)  // called on right-button press
	onSelectionChange func(rows []int)           // called when SelectedRows() changes

	// Selection is stored by row identity rather than by index: sorting a
	// column or rebuilding the data set must not silently move the highlight
	// onto an unrelated row. When the configured RowKey column exists its
	// value is the identity; otherwise the full row content is used.
	selected         map[string]bool
	anchorRow        int
	anchorKey        string // identity of the Shift anchor, survives data rebuilds
	selectionEnabled bool
	multiSelect      bool

	sortKey  string
	sortDesc bool
	pageSize int
	page     int
	scrollY  float32
}

// SortInfo describes a column sort state.
type SortInfo struct {
	SortBy     string // column key
	Descending bool
}

// PageInfo describes pagination state for table events.
type PageInfo struct {
	Current  int
	Previous int
	PageSize int
}

func NewTable(tree *core.Tree, columns []TableColumn, cfg *Config) *Table {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	cols := make([]TableColumn, len(columns))
	copy(cols, columns)
	t := &Table{
		Base:        NewBase(tree, core.TypeDiv, cfg),
		columns:     cols,
		rowHeight:   48,
		headerH:     48,
		stripe:      true,
		bordered:    true,
		hover:       true,
		size:        SizeMedium,
		rowKey:      "id",
		hoveredRow:  -1,
		selected:    make(map[string]bool),
		anchorRow:   -1,
		multiSelect: true,
	}

	tree.AddHandler(t.id, event.MouseMove, func(e *event.Event) {
		t.updateHover(e.GlobalY)
	})
	tree.AddHandler(t.id, event.MouseLeave, func(e *event.Event) {
		if t.hoveredRow != -1 {
			t.hoveredRow = -1
			t.tree.MarkDirty(t.id)
		}
	})
	tree.AddHandler(t.id, event.MouseClick, func(e *event.Event) {
		t.handleClick(e.GlobalX, e.GlobalY, e.Modifiers)
	})
	// Context menus open on the secondary button's *press*, not on its release.
	// HostInput deliberately does not synthesise MouseClick for that button, so
	// registering here cannot also trigger OnRowClick / OnCellClick.
	tree.AddHandler(t.id, event.MouseDown, func(e *event.Event) {
		if e.Button != event.MouseButtonRight {
			return
		}
		ri, ci := t.rowAt(e.GlobalX, e.GlobalY)
		if ri < 0 {
			return
		}
		if t.selectionEnabled && !t.isSelected(ri) {
			t.anchorRow = ri
			t.applySelection(map[string]bool{t.rowIdentity(ri): true})
		}
		if t.onRowContextMenu != nil {
			t.onRowContextMenu(RowEventContext{
				RowIndex: ri, ColIndex: ci,
				GlobalX: e.GlobalX, GlobalY: e.GlobalY,
				Modifiers: e.Modifiers,
			})
		}
	})

	return t
}

func (t *Table) Columns() []TableColumn {
	return append([]TableColumn(nil), t.columns...)
}
func (t *Table) Rows() [][]string {
	// Getters detach just like SetRows does; a caller mutating the returned
	// slice must not silently change the table without a repaint.
	out := make([][]string, len(t.rows))
	for i := range t.rows {
		out[i] = append([]string(nil), t.rows[i]...)
	}
	return out
}
func (t *Table) RowCount() int          { return len(t.rows) }
func (t *Table) SetStripe(s bool)       { t.stripe = s }
func (t *Table) SetBordered(b bool)     { t.bordered = b }
func (t *Table) SetHover(h bool)        { t.hover = h }
func (t *Table) SetRowHeight(h float32) { t.rowHeight = h }
func (t *Table) SetSize(s Size)         { t.size = s }
func (t *Table) SetRowKey(k string)     { t.rowKey = k }
func (t *Table) RowKey() string         { return t.rowKey }

// OnRowClick sets the callback for row click events.
func (t *Table) OnRowClick(fn func(ctx RowEventContext)) { t.onRowClick = fn }

// OnCellClick sets the callback for cell click events.
func (t *Table) OnCellClick(fn func(ctx CellEventContext)) { t.onCellClick = fn }

// OnPageChange sets the callback for page change events.
func (t *Table) OnPageChange(fn func(pageInfo PageInfo)) { t.onPageChange = fn }

// OnSortChange sets the callback for sort change events.
func (t *Table) OnSortChange(fn func(sort SortInfo)) { t.onSortChange = fn }

// OnSelectionChange sets the callback fired whenever the set of selected
// rows changes. The slice is a detached, ascending copy owned by the caller.
func (t *Table) OnSelectionChange(fn func(rows []int)) { t.onSelectionChange = fn }

// OnRowContextMenu sets the callback fired on a right-button press over a
// data row. The context carries the pointer position for menu placement.
func (t *Table) OnRowContextMenu(fn func(ctx RowEventContext)) { t.onRowContextMenu = fn }

// SetSelectionEnabled lets pointer clicks drive row selection. It is off by
// default so tables that only use OnRowClick keep their existing behaviour.
// Programmatic SetSelectedRows works regardless of this flag.
func (t *Table) SetSelectionEnabled(v bool) { t.selectionEnabled = v }

// SelectionEnabled reports whether pointer clicks drive row selection.
func (t *Table) SelectionEnabled() bool { return t.selectionEnabled }

// SetMultiSelect enables Ctrl/Cmd toggling and Shift range selection. It only
// takes effect while selection is enabled.
func (t *Table) SetMultiSelect(v bool) { t.multiSelect = v }

// MultiSelect reports whether Ctrl/Cmd and Shift selection are available.
func (t *Table) MultiSelect() bool { return t.multiSelect }

// rowIdentity returns a stable identity for a row. Sorting or replacing the
// data set keeps the highlight attached to the same logical record.
func (t *Table) rowIdentity(ri int) string {
	if ri < 0 || ri >= len(t.rows) {
		return ""
	}
	if ci := t.keyColumn(); ci >= 0 && ci < len(t.rows[ri]) && t.rows[ri][ci] != "" {
		return "k:" + t.rows[ri][ci]
	}
	// Without a RowKey column the row content is the only stable identity.
	// An index fallback made the highlight jump onto an unrelated record
	// after sorting or rebuilding the data set.
	return "r:" + strings.Join(t.rows[ri], "\x1f")
}

// keyColumn resolves RowKey against ColKey (falling back to the column title).
func (t *Table) keyColumn() int {
	if t.rowKey == "" {
		return -1
	}
	for i, col := range t.columns {
		key := col.ColKey
		if key == "" {
			key = col.Title
		}
		if key == t.rowKey {
			return i
		}
	}
	return -1
}

func (t *Table) isSelected(ri int) bool {
	return len(t.selected) > 0 && t.selected[t.rowIdentity(ri)]
}

// SelectedRows returns the ascending indices of selected rows currently in
// the data set. Identities whose record disappeared are dropped implicitly.
func (t *Table) SelectedRows() []int {
	if len(t.selected) == 0 {
		return nil
	}
	out := make([]int, 0, len(t.selected))
	for ri := range t.rows {
		if t.selected[t.rowIdentity(ri)] {
			out = append(out, ri)
		}
	}
	return out
}

// SetSelectedRows replaces the selection with the given row indices. Out of
// range indices are ignored.
func (t *Table) SetSelectedRows(rows []int) {
	next := make(map[string]bool, len(rows))
	for _, ri := range rows {
		if id := t.rowIdentity(ri); id != "" {
			next[id] = true
		}
	}
	t.anchorRow, t.anchorKey = -1, ""
	if len(next) > 0 {
		// The Shift anchor is the first selected row; keep its identity so
		// a later sort or rebuild can map it back to the right index.
		for _, ri := range rows {
			if ri >= 0 && ri < len(t.rows) && (t.anchorRow < 0 || ri < t.anchorRow) {
				t.anchorRow = ri
			}
		}
		if t.anchorRow >= 0 {
			t.anchorKey = t.rowIdentity(t.anchorRow)
		}
	}
	t.applySelection(next)
}

// ClearSelection removes every selected row.
func (t *Table) ClearSelection() {
	t.anchorRow, t.anchorKey = -1, ""
	t.applySelection(nil)
}

func (t *Table) applySelection(next map[string]bool) {
	before := t.SelectedRows()
	if next == nil {
		t.selected = make(map[string]bool)
	} else {
		t.selected = next
	}
	after := t.SelectedRows()
	t.tree.MarkDirty(t.id)
	if sameRows(before, after) {
		return
	}
	if t.onSelectionChange != nil {
		t.onSelectionChange(after)
	}
}

func sameRows(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// setAnchor records both the index and its identity. The index alone goes
// stale as soon as the data is sorted or rebuilt.
func (t *Table) setAnchor(ri int) {
	t.anchorRow = ri
	t.anchorKey = t.rowIdentity(ri)
}

func (t *Table) selectAt(ri int, mods event.Modifiers) {
	id := t.rowIdentity(ri)
	if id == "" {
		return
	}
	next := make(map[string]bool)
	switch {
	case t.multiSelect && (mods.Ctrl || mods.Super):
		for k, v := range t.selected {
			if v {
				next[k] = true
			}
		}
		if next[id] {
			delete(next, id)
		} else {
			next[id] = true
		}
		t.setAnchor(ri)
	case t.multiSelect && mods.Shift && t.anchorRow >= 0:
		lo, hi := t.anchorRow, ri
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi && i < len(t.rows); i++ {
			next[t.rowIdentity(i)] = true
		}
	default:
		next[id] = true
		t.setAnchor(ri)
	}
	t.applySelection(next)
}

func (t *Table) HoveredRow() int { return t.hoveredRow }

func (t *Table) SetScrollY(y float32) {
	if y < 0 {
		y = 0
	}
	t.scrollY = y
}

func (t *Table) SetPageSize(n int) {
	if n < 0 {
		n = 0
	}
	t.pageSize = n
	t.page = 0
}

func (t *Table) NextPage() {
	if t.pageSize <= 0 || len(t.rows) == 0 {
		return
	}
	pages := (len(t.rows) + t.pageSize - 1) / t.pageSize
	if t.page+1 >= pages {
		return
	}
	prev := t.page
	t.page++
	if t.onPageChange != nil {
		t.onPageChange(PageInfo{Current: t.page, Previous: prev, PageSize: t.pageSize})
	}
}

func (t *Table) visibleSpan() (start, end int) {
	n := len(t.rows)
	if n == 0 {
		return 0, 0
	}
	if t.pageSize > 0 {
		start = t.page * t.pageSize
		if start > n {
			start = n
		}
		end = start + t.pageSize
		if end > n {
			end = n
		}
		return start, end
	}
	viewH := t.Bounds().Height - t.headerH
	if viewH < t.rowHeight {
		viewH = t.rowHeight
	}
	count := int(viewH/t.rowHeight) + 1
	if count < 1 {
		count = 1
	}
	start = int(t.scrollY / t.rowHeight)
	if start < 0 {
		start = 0
	}
	if start > n {
		start = n
	}
	end = start + count
	if end > n {
		end = n
	}
	return start, end
}

func (t *Table) sortAt(gx float32) {
	widths := t.colWidths()
	x := t.Bounds().X
	col := -1
	for i, w := range widths {
		if gx >= x && gx < x+w {
			col = i
			break
		}
		x += w
	}
	if col < 0 || col >= len(t.columns) || !t.columns[col].Sorter {
		return
	}
	key := t.columns[col].ColKey
	if key == "" {
		key = t.columns[col].Title
	}
	if t.sortKey == key {
		t.sortDesc = !t.sortDesc
	} else {
		t.sortKey = key
		t.sortDesc = false
	}
	sort.SliceStable(t.rows, func(i, j int) bool {
		ai, aj := "", ""
		if col < len(t.rows[i]) {
			ai = t.rows[i][col]
		}
		if col < len(t.rows[j]) {
			aj = t.rows[j][col]
		}
		if t.sortDesc {
			return ai > aj
		}
		return ai < aj
	})
	// Selection follows the record, not its former index.
	t.syncSelection()
	if t.onSortChange != nil {
		t.onSortChange(SortInfo{SortBy: key, Descending: t.sortDesc})
	}
}

func (t *Table) TotalHeight() float32 {
	return t.headerH + float32(len(t.rows))*t.rowHeight
}

func (t *Table) SetRows(rows [][]string) {
	t.rows = make([][]string, len(rows))
	for i, row := range rows {
		t.rows[i] = make([]string, len(row))
		copy(t.rows[i], row)
	}
	t.syncSelection()
}

func (t *Table) AddRow(row []string) {
	r := make([]string, len(row))
	copy(r, row)
	t.rows = append(t.rows, r)
	t.syncSelection()
}

func (t *Table) ClearRows() {
	t.rows = t.rows[:0]
	t.syncSelection()
}

// syncSelection drops identities whose record no longer exists and keeps the
// Shift anchor inside the data set. It deliberately does not fire
// OnSelectionChange: callers rebuild rows on their own refresh cycle and a
// callback here could re-enter that cycle from inside a layout update.
func (t *Table) syncSelection() {
	if len(t.selected) > 0 {
		valid := make(map[string]bool, len(t.rows))
		for ri := range t.rows {
			valid[t.rowIdentity(ri)] = true
		}
		for id := range t.selected {
			if !valid[id] {
				delete(t.selected, id)
			}
		}
	}
	// Re-resolve the Shift anchor by identity: the rows may have been
	// sorted or rebuilt since the click that established it.
	if t.anchorKey != "" {
		resolved := -1
		for ri := range t.rows {
			if t.rowIdentity(ri) == t.anchorKey {
				resolved = ri
				break
			}
		}
		t.anchorRow = resolved
	} else if t.anchorRow >= len(t.rows) {
		t.anchorRow = len(t.rows) - 1
	}
	t.tree.MarkDirty(t.id)
}

// rowAt resolves a pointer position to a data row and column. It returns
// (-1, -1) for the header, the area below the last row, and empty regions.
func (t *Table) rowAt(gx, gy float32) (int, int) {
	bounds := t.Bounds()
	if gy < bounds.Y || gy >= bounds.Y+bounds.Height {
		return -1, -1
	}
	if gy < bounds.Y+t.headerH {
		return -1, -1
	}
	start, end := t.visibleSpan()
	local := int((gy - bounds.Y - t.headerH) / t.rowHeight)
	rowIdx := start + local
	if rowIdx < start || rowIdx >= end || rowIdx >= len(t.rows) {
		return -1, -1
	}
	colIdx := -1
	rx := gx - bounds.X
	cx := float32(0)
	for ci, cw := range t.colWidths() {
		if rx >= cx && rx < cx+cw {
			colIdx = ci
			break
		}
		cx += cw
	}
	return rowIdx, colIdx
}

func (t *Table) handleClick(gx, gy float32, mods event.Modifiers) {
	bounds := t.Bounds()
	if gy < bounds.Y+t.headerH {
		if gy >= bounds.Y {
			t.sortAt(gx)
		}
		return
	}
	rowIdx, colIdx := t.rowAt(gx, gy)
	if rowIdx < 0 {
		return
	}
	if t.selectionEnabled {
		t.selectAt(rowIdx, mods)
	}
	ctx := RowEventContext{
		RowIndex: rowIdx, ColIndex: colIdx,
		GlobalX: gx, GlobalY: gy, Modifiers: mods,
	}
	if t.onRowClick != nil {
		t.onRowClick(ctx)
	}
	if t.onCellClick != nil && colIdx >= 0 {
		t.onCellClick(CellEventContext{RowIndex: rowIdx, ColIndex: colIdx})
	}
}

func (t *Table) updateHover(globalY float32) {
	if !t.hover {
		return
	}
	bounds := t.Bounds()
	ry := globalY - bounds.Y - t.headerH
	newHovered := -1
	if ry >= 0 {
		start, end := t.visibleSpan()
		idx := start + int(ry/t.rowHeight)
		if idx >= start && idx < end {
			newHovered = idx
		}
	}
	if newHovered != t.hoveredRow {
		t.hoveredRow = newHovered
		t.tree.MarkDirty(t.id)
	}
}

func (t *Table) colWidths() []float32 {
	numCols := len(t.columns)
	widths := make([]float32, numCols)
	bounds := t.Bounds()
	totalFixed := float32(0)
	autoCount := 0
	for i, col := range t.columns {
		if col.Width > 0 {
			widths[i] = col.Width
			totalFixed += col.Width
		} else {
			autoCount++
		}
	}
	if autoCount > 0 {
		autoW := (bounds.Width - totalFixed) / float32(autoCount)
		if autoW < 40 {
			autoW = 40
		}
		for i, col := range t.columns {
			if col.Width <= 0 {
				widths[i] = autoW
			}
		}
	}
	return widths
}

func (t *Table) Draw(buf *render.CommandBuffer) {
	bounds := t.Bounds()
	if bounds.IsEmpty() || len(t.columns) == 0 {
		return
	}
	cfg := t.config
	colWidths := t.colWidths()
	totalH := t.TotalHeight()
	if totalH > bounds.Height {
		totalH = bounds.Height
	}
	// Surfaces and rules come from the theme instead of baked-in greys, so a
	// dark theme, reduced transparency and increased contrast all reach the
	// table. The tint is 5% of the text colour — visually the same light grey
	// as the old hardcoded header, but derived.
	surface := cfg.BgColor.Lerp(cfg.TextColor, 0.05)
	surface.A = 1
	hairline := cfg.Hairline()

	// Outer border
	if t.bordered {
		buf.DrawRect(render.RectCmd{
			Bounds:      uimath.NewRect(bounds.X, bounds.Y, bounds.Width, totalH),
			BorderColor: cfg.BorderColor,
			BorderWidth: 1,
			Corners:     uimath.CornersAll(cfg.BorderRadius),
		}, 0, 1)
	}

	// --- Header ---
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(bounds.X, bounds.Y, bounds.Width, t.headerH),
		FillColor: surface,
		Corners:   uimath.CornersAll(cfg.BorderRadius),
	}, 1, 1)
	// Flatten bottom corners of header (overlap with square rect)
	if t.headerH < totalH {
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(bounds.X, bounds.Y+t.headerH-cfg.BorderRadius, bounds.Width, cfg.BorderRadius),
			FillColor: surface,
		}, 1, 1)
	}

	// Header text
	headerTextColor := cfg.TextSecondaryColor
	cx := bounds.X
	for i, col := range t.columns {
		if cfg.TextRenderer != nil {
			lh := cfg.TextRenderer.LineHeight(cfg.FontSizeSm)
			tw := cfg.TextRenderer.MeasureText(col.Title, cfg.FontSizeSm)
			tx := cx + cfg.SpaceMD
			switch col.Align {
			case TableAlignCenter:
				tx = cx + (colWidths[i]-tw)/2
			case TableAlignRight:
				tx = cx + colWidths[i] - tw - cfg.SpaceMD
			}
			emitText(cfg, buf, col.Title, tx, bounds.Y+(t.headerH-lh)/2, cfg.FontSizeSm, colWidths[i]-cfg.SpaceMD*2, headerTextColor, 1, tableTextZ)
		}

		// Vertical column divider in header (bordered mode)
		if t.bordered && i < len(t.columns)-1 {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(cx+colWidths[i]-0.5, bounds.Y+8, 1, t.headerH-16),
				FillColor: hairline,
			}, 2, 1)
		}
		cx += colWidths[i]
	}

	// Header bottom border
	buf.DrawRect(render.RectCmd{
		Bounds:    uimath.NewRect(bounds.X, bounds.Y+t.headerH-1, bounds.Width, 1),
		FillColor: hairline,
	}, 2, 1)

	// --- Data Rows (only the visible window) ---
	start, end := t.visibleSpan()
	for ri := start; ri < end; ri++ {
		row := t.rows[ri]
		local := ri - start
		ry := bounds.Y + t.headerH + float32(local)*t.rowHeight
		if t.pageSize == 0 && ry >= bounds.Y+bounds.Height {
			break
		}

		// Hover / stripe background
		if (t.hover && ri == t.hoveredRow) || (t.stripe && ri%2 == 1) {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(bounds.X+1, ry, bounds.Width-2, t.rowHeight),
				FillColor: surface,
			}, 1, 1)
		}
		// Selection wins over hover and stripe. It is painted after them in the
		// same z batch so the stable z-sort keeps the tint on top, while the
		// rules below (z=2) still sit above the fill.
		if t.isSelected(ri) {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(bounds.X+1, ry, bounds.Width-2, t.rowHeight),
				FillColor: cfg.PrimaryColor.WithAlpha(0.16),
			}, 1, 1)
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(bounds.X+1, ry+1, 3, t.rowHeight-2),
				FillColor: cfg.PrimaryColor,
			}, 2, 1)
		}

		// Row bottom divider
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(bounds.X, ry+t.rowHeight-1, bounds.Width, 1),
			FillColor: hairline,
		}, 2, 1)

		// Cell text
		cx = bounds.X
		for ci, cell := range row {
			if ci >= len(t.columns) {
				break
			}
			col := t.columns[ci]
			if cfg.TextRenderer != nil {
				lh := cfg.TextRenderer.LineHeight(cfg.FontSize)
				tw := cfg.TextRenderer.MeasureText(cell, cfg.FontSize)
				tx := cx + cfg.SpaceMD
				switch col.Align {
				case TableAlignCenter:
					tx = cx + (colWidths[ci]-tw)/2
				case TableAlignRight:
					tx = cx + colWidths[ci] - tw - cfg.SpaceMD
				}
				emitText(cfg, buf, cell, tx, ry+(t.rowHeight-lh)/2, cfg.FontSize, colWidths[ci]-cfg.SpaceMD*2, cfg.TextColor, 1, tableTextZ)
			}

			// Vertical column divider (bordered mode)
			if t.bordered && ci < len(t.columns)-1 {
				buf.DrawRect(render.RectCmd{
					Bounds:    uimath.NewRect(cx+colWidths[ci]-0.5, ry, 1, t.rowHeight),
					FillColor: hairline,
				}, 2, 1)
			}
			cx += colWidths[ci]
		}
	}
}
