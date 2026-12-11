package widget

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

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
	MinWidth float32          // resolved width floor; 0 = library default
	Align    TableColumnAlign // horizontal alignment
	Fixed    TableColumnFixed // fixed column position
	Ellipsis bool             // text overflow ellipsis
	Sorter   bool             // whether column is sortable
}

// TableIcon is a small geometric glyph drawn in a cell's leading inset.
// Icons are paint-only: they never enter the row model, the clipboard output
// or the sorter, so a host can decorate a text column without changing any
// of the table's behaviours.
type TableIcon int

const (
	TableIconNone    TableIcon = iota
	TableIconBrowser           // concentric coloured rings (a browser favicon)
	TableIconLock              // closed padlock
	TableIconUnlock            // open padlock
	TableIconCopy              // overlapping squares (a "tools" affordance)
)

// TableCellStyle is the optional per-cell paint override returned by a
// TableStyler. A zero-alpha colour inherits the shared theme, so callers
// only set what they actually need.
type TableCellStyle struct {
	TextColor   uimath.Color // overrides cfg.TextColor for this cell
	Badge       uimath.Color // rounded pill behind the cell text
	BadgeText   uimath.Color // text colour on that pill (white when unset)
	BadgePad    float32      // horizontal padding inside the pill (default 5)
	BadgeHeight float32      // pill height; 0 = line height + 2
	Dot         uimath.Color // filled dot drawn in the leading inset
	DotOffset   float32      // shifts a gutter dot's centre (col == -1)
	DotSize     float32      // dot diameter; 0 = min(rowHeight*0.4, 9)
	Icon        TableIcon    // geometric glyph drawn in the leading inset
	IconColor   uimath.Color // primary colour of that glyph (white when unset)
	IconSize    float32      // glyph size; 0 = min(rowHeight-4, 14)
}

// TableStyler supplies decoration for one virtualised cell. col == -1
// addresses the fixed row gutter (see SetGutterWidth); value is empty there.
// Only cells that are actually painted ask for a style.
type TableStyler func(row, col int, value string) TableCellStyle

// TableChrome overrides the four surfaces a dense host list needs to control
// independently of the page theme: header fill, zebra stripe, selected row
// and the hairlines. Zero-alpha colours fall back to the theme-derived
// values, so an ordinary Table keeps its existing appearance.
type TableChrome struct {
	Header    uimath.Color
	Stripe    uimath.Color
	Selection uimath.Color
	Divider   uimath.Color
}

// RowEventContext provides context for row events. GlobalX/GlobalY and
// ColIndex are populated by Table for every row event; a context-menu host
// uses the coordinates to place its menu at the pointer. Keyboard is true for
// Enter activation, where the coordinates are the table origin rather than a
// pointer position.
type RowEventContext struct {
	RowIndex  int
	ColIndex  int
	GlobalX   float32
	GlobalY   float32
	Modifiers event.Modifiers
	Keyboard  bool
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

	// Keyboard cursor. It is independent of selection: a host that disabled
	// row selection can still receive Enter / OnRowClick from the keyboard.
	cursorRow int
	focused   bool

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
	scrollX  float32 // horizontal offset of the column model; gutter stays put

	// Hidden columns keep their place in the data model: row data, sorting and
	// cell events still address original column indices, while geometry,
	// painting and clipboard output skip the hidden ones.
	hiddenCols map[int]bool

	// Dense host lists (a network debugger, a log viewer) paint a fixed row
	// gutter, per-cell badges and their own chrome. All of these default to
	// zero, which reproduces the plain Table exactly.
	gutterWidth    float32
	cellInset      float32 // 0 = cfg.SpaceMD derived; host lists set their own
	styler         TableStyler
	chrome         TableChrome
	columnDividers *bool
	rowDividers    bool
	sortIndicator  bool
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
		cursorRow:   -1,
		selected:    make(map[string]bool),
		hiddenCols:  make(map[int]bool),
		anchorRow:   -1,
		multiSelect: true,
		rowDividers: true,
	}

	// Keyboard navigation mirrors mouse selection without stealing the
	// vertical keys from a parent scroller: Up/Down/Home/End/PageUp/
	// PageDown are consumed here, plus Left/Right only when the table has
	// horizontal overflow to scroll.
	tree.SetFocusable(t.id, true)
	tree.AddHandler(t.id, event.Focus, func(e *event.Event) {
		t.focused = true
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.Blur, func(e *event.Event) {
		t.focused = false
		t.tree.MarkDirty(t.id)
	})
	tree.AddHandler(t.id, event.KeyDown, func(e *event.Event) {
		if !targetPhase(e) || len(t.rows) == 0 {
			return
		}
		ctrl := e.Modifiers.Ctrl || e.Modifiers.Super
		if ctrl {
			switch e.Key {
			case event.KeyC:
				if t.CopySelection() {
					e.StopPropagation()
				}
				return
			case event.KeyA:
				if t.selectionEnabled && t.multiSelect {
					all := make([]int, len(t.rows))
					for i := range all {
						all[i] = i
					}
					t.SetSelectedRows(all)
					e.StopPropagation()
				}
				return
			}
		}
		start, end := t.visibleSpan()
		step := end - start
		if step < 1 {
			step = 1
		}
		switch e.Key {
		case event.KeyArrowDown:
			t.moveCursor(1, e.Modifiers.Shift)
		case event.KeyArrowUp:
			t.moveCursor(-1, e.Modifiers.Shift)
		case event.KeyPageDown:
			t.moveCursor(step, e.Modifiers.Shift)
		case event.KeyPageUp:
			t.moveCursor(-step, e.Modifiers.Shift)
		case event.KeyHome:
			t.SetCursorRow(0)
		case event.KeyEnd:
			t.SetCursorRow(len(t.rows) - 1)
		case event.KeyArrowLeft:
			if t.MaxScrollX() <= 0 {
				return // let a parent horizontal scroller have the key
			}
			t.ScrollByX(-tableWheelStep)
		case event.KeyArrowRight:
			if t.MaxScrollX() <= 0 {
				return
			}
			t.ScrollByX(tableWheelStep)
		case event.KeyEnter:
			if t.cursorRow >= 0 && t.onRowClick != nil {
				t.onRowClick(RowEventContext{
					RowIndex: t.cursorRow, ColIndex: -1,
					GlobalX: t.Bounds().X, GlobalY: t.Bounds().Y,
					Modifiers: e.Modifiers, Keyboard: true,
				})
			}
		default:
			return
		}
		e.StopPropagation()
	})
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
	// Horizontal wheel / trackpad panning. A vertical delta is deliberately
	// left to the parent scroller; Shift+wheel converts it to horizontal pan
	// for mice without a second axis. Only a consumed horizontal step stops
	// propagation, so an ordinary wheel still scrolls the page vertically.
	tree.AddHandler(t.id, event.MouseWheel, func(e *event.Event) {
		dx := e.WheelDX
		if dx == 0 && e.Modifiers.Shift && e.WheelDY != 0 {
			dx = e.WheelDY
		}
		if dx == 0 {
			return
		}
		before := t.scrollX
		t.ScrollByX(dx * tableWheelStep)
		if t.scrollX != before {
			e.StopPropagation()
		}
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

// SetColumnVisible hides or shows one column without touching the row model.
// Out-of-range indices are ignored and a no-op does not trigger a repaint.
func (t *Table) SetColumnVisible(index int, visible bool) {
	if index < 0 || index >= len(t.columns) {
		return
	}
	if t.hiddenCols == nil {
		t.hiddenCols = make(map[int]bool)
	}
	hidden := !visible
	if t.hiddenCols[index] == hidden {
		return
	}
	if visible {
		delete(t.hiddenCols, index)
	} else {
		t.hiddenCols[index] = true
	}
	t.tree.MarkDirty(t.id)
}

// IsColumnVisible reports whether the column at an original index is shown.
func (t *Table) IsColumnVisible(index int) bool {
	if index < 0 || index >= len(t.columns) {
		return false
	}
	return !t.hiddenCols[index]
}

// VisibleColumns returns the original indices of the columns currently shown.
func (t *Table) VisibleColumns() []int { return t.visibleCols() }

func (t *Table) visibleCols() []int {
	out := make([]int, 0, len(t.columns))
	for i := range t.columns {
		if !t.hiddenCols[i] {
			out = append(out, i)
		}
	}
	return out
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
func (t *Table) RowHeight() float32     { return t.rowHeight }
func (t *Table) SetSize(s Size)         { t.size = s }
func (t *Table) SetRowKey(k string)     { t.rowKey = k }
func (t *Table) RowKey() string         { return t.rowKey }

// SetHeaderHeight / HeaderHeight expose the header band's rhythm. Dense
// lists use a 20–28pt header while ordinary tables keep the 48pt default.
func (t *Table) SetHeaderHeight(h float32) {
	if h < 0 {
		h = 0
	}
	t.headerH = h
	t.tree.MarkDirty(t.id)
}
func (t *Table) HeaderHeight() float32 { return t.headerH }

// SetGutterWidth reserves a fixed strip at the left of every row for a
// status marker. It is outside the column model: sorting, hidden columns,
// clipboard output and row data still address columns from index 0.
func (t *Table) SetGutterWidth(w float32) {
	if w < 0 {
		w = 0
	}
	t.gutterWidth = w
	t.tree.MarkDirty(t.id)
}
func (t *Table) GutterWidth() float32 { return t.gutterWidth }

// SetCellInset overrides the leading/trailing space between a cell's text
// and its column dividers. cfg.SpaceMD is a page-level token shared by every
// widget (buttons, inputs, menus), so a dense table cannot use it to express
// its own reading gutter without changing the whole window. The inset also
// drives decoration geometry and the header's sort caret.
func (t *Table) SetCellInset(v float32) {
	if v < 0 {
		v = 0
	}
	t.cellInset = v
	t.tree.MarkDirty(t.id)
}

func (t *Table) CellInset() float32 { return t.cellInset }

// insetCompensationFor widens a fixed column by exactly as much as its widest
// label needs to keep the explicit reading gutter. Blanket compensation (2*inset
// on every column) would steal nearly 200pt from an auto column in a 13-column
// list, so the library measures real glyph advances and decoration space and
// gives back only the shortfall, capped at 2*inset. Hosts therefore declare
// the widths they measured on their design reference and let the table fit.
func (t *Table) insetCompensationFor(ci int) float32 {
	if t.cellInset <= 0 || ci < 0 || ci >= len(t.columns) {
		return 0
	}
	col := t.columns[ci]
	if col.Width <= 0 {
		return 0
	}
	inset := t.cellInset
	need := MeasuredWidth(t.config, col.Title, t.config.FontSizeSm)
	end := len(t.rows)
	if end > 256 {
		end = 256
	}
	for ri := 0; ri < end; ri++ {
		row := t.rows[ri]
		if ci >= len(row) {
			continue
		}
		cell := row[ci]
		advance := float32(0)
		if t.styler != nil {
			style := t.styler(ri, ci, cell)
			if style.Icon != TableIconNone {
				sz := style.IconSize
				if sz <= 0 {
					sz = t.rowHeight - 4
					if sz > 14 {
						sz = 14
					}
				}
				advance = sz + 4
			}
			if style.Dot.A > 0 {
				d := style.DotSize
				if d <= 0 {
					d = t.rowHeight * 0.4
					if d > 9 {
						d = 9
					}
				}
				if d+5 > advance {
					advance = d + 5
				}
			}
			if style.Badge.A > 0 {
				pad := style.BadgePad
				if pad <= 0 {
					pad = 5
				}
				if 2*pad > advance {
					advance = 2 * pad
				}
			}
		}
		if w := MeasuredWidth(t.config, cell, t.config.FontSize) + advance; w > need {
			need = w
		}
	}
	want := need + 2*inset
	if want <= col.Width {
		return 0
	}
	extra := want - col.Width
	if extra > 2*inset {
		extra = 2 * inset
	}
	return float32(math.Ceil(float64(extra)))
}

// ContentWidth is the resolved width of the gutter plus every visible
// column. It can exceed Bounds().Width when a column declares MinWidth:
// the surplus is clipped at the table's right edge instead of squeezing the
// declared column, so a native-style wide list scrolls/overflows horizontally.
func (t *Table) ContentWidth() float32 {
	widths := t.colWidths()
	w := t.gutterWidth
	for _, i := range t.visibleCols() {
		w += widths[i]
	}
	return w
}

// ColumnBounds returns the resolved rectangle of a column in window
// coordinates, including the row gutter offset, any inset compensation and
// any MinWidth floor. It reports the full model geometry even for a column
// whose right half is clipped by an overflowing table; use ContentWidth()
// and the table bounds to decide whether a column is on screen.
// Hidden columns get an empty rect. Hosts should use this instead of
// reconstructing colWidths() for hit targets, pixel guards or divider
// sampling.
func (t *Table) ColumnBounds(col int) uimath.Rect {
	bounds := t.Bounds()
	if col < 0 || col >= len(t.columns) {
		return uimath.Rect{}
	}
	widths := t.colWidths()
	x := t.columnOrigin()
	for _, i := range t.visibleCols() {
		if i == col {
			return uimath.NewRect(x, bounds.Y, widths[i], bounds.Height)
		}
		x += widths[i]
	}
	return uimath.Rect{} // hidden
}

func (t *Table) insetFor(colWidth float32) float32 {
	inset := t.cellInset
	if inset <= 0 {
		return tableCellInset(t.config, colWidth)
	}
	if cap := colWidth / 4; inset > cap {
		inset = cap
	}
	if inset < 1 {
		inset = 1
	}
	return inset
}

// SetStyler installs the per-cell decoration callback. Passing nil restores
// plain text cells. col == -1 addresses the row gutter.
func (t *Table) SetStyler(fn TableStyler) {
	t.styler = fn
	t.tree.MarkDirty(t.id)
}

// SetChrome overrides the header / stripe / selection / hairline colours.
// Zero-alpha fields inherit the theme-derived colour.
func (t *Table) SetChrome(c TableChrome) {
	t.chrome = c
	t.tree.MarkDirty(t.id)
}

// SetColumnDividers decouples the vertical hairlines from the outer border.
// A borderless host list still wants column separators; a bordered table
// keeps them by default.
func (t *Table) SetColumnDividers(v bool) {
	t.columnDividers = &v
	t.tree.MarkDirty(t.id)
}

// SetRowDividers controls the 1pt rule at the bottom of every row. Striped
// dense lists rely on the alternating fill instead.
func (t *Table) SetRowDividers(v bool) {
	t.rowDividers = v
	t.tree.MarkDirty(t.id)
}

// SetSortIndicator draws a caret at the right edge of the sorted column's
// header, matching the visual affordance of a click-to-sort list header.
func (t *Table) SetSortIndicator(v bool) {
	t.sortIndicator = v
	t.tree.MarkDirty(t.id)
}

// SetSort seeds the header indicator for hosts that keep the row order in
// their own data model. It does not reorder t.rows; OnSortChange remains the
// single source of truth for interactive sorts.
func (t *Table) SetSort(key string, desc bool) {
	t.sortKey, t.sortDesc = key, desc
	t.tree.MarkDirty(t.id)
}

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

// IsRowSelected lets a styler adapt text and badges to the row's selection
// state without rebuilding a SelectedRows set on every painted cell.
func (t *Table) IsRowSelected(ri int) bool { return t.isSelected(ri) }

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

// CursorRow is the row addressed by keyboard navigation, or -1 when no row
// has been visited yet.
func (t *Table) CursorRow() int { return t.cursorRow }

// SetCursorRow moves the keyboard cursor, keeps it visible and, when row
// selection is enabled, selects that row. Out-of-range indices are clamped.
func (t *Table) SetCursorRow(ri int) {
	if len(t.rows) == 0 {
		t.cursorRow = -1
		return
	}
	ri = clampInt(ri, 0, len(t.rows)-1)
	t.cursorRow = ri
	t.revealCursor()
	if t.selectionEnabled {
		t.setAnchor(ri)
		t.applySelection(map[string]bool{t.rowIdentity(ri): true})
	}
	t.tree.MarkDirty(t.id)
}

func (t *Table) moveCursor(delta int, extend bool) {
	// The first navigation key lands on row 0 rather than stepping past it.
	if t.cursorRow < 0 {
		next := 0
		t.cursorRow = next
		t.revealCursor()
		if t.selectionEnabled {
			t.selectAt(next, event.Modifiers{Shift: extend && t.multiSelect})
		}
		t.tree.MarkDirty(t.id)
		return
	}
	next := clampInt(t.cursorRow+delta, 0, len(t.rows)-1)
	t.cursorRow = next
	t.revealCursor()
	if t.selectionEnabled {
		t.selectAt(next, event.Modifiers{Shift: extend && t.multiSelect})
	}
	t.tree.MarkDirty(t.id)
}

// revealCursor scrolls (or switches page) just enough to show the cursor row.
func (t *Table) revealCursor() {
	if t.cursorRow < 0 {
		return
	}
	if t.pageSize > 0 {
		page := t.cursorRow / t.pageSize
		if page != t.page {
			prev := t.page
			t.page = page
			if t.onPageChange != nil {
				t.onPageChange(PageInfo{Current: page, Previous: prev, PageSize: t.pageSize})
			}
		}
		return
	}
	start, end := t.visibleSpan()
	count := end - start
	if count < 1 {
		count = 1
	}
	switch {
	case t.cursorRow < start:
		t.SetScrollY(float32(t.cursorRow) * t.rowHeight)
	case t.cursorRow >= end:
		t.SetScrollY(float32(t.cursorRow-count+1) * t.rowHeight)
	}
}

// CopySelection writes the selected rows (or the cursor row when there is no
// selection) to the clipboard as tab-separated values. Returns false when
// there is nothing to copy or the host did not supply a Platform.
func (t *Table) CopySelection() bool {
	if t.config.Platform == nil {
		return false
	}
	rows := t.SelectedRows()
	if len(rows) == 0 && t.cursorRow >= 0 {
		rows = []int{t.cursorRow}
	}
	if len(rows) == 0 {
		return false
	}
	visible := t.visibleCols()
	var sb strings.Builder
	for i, ri := range rows {
		if i > 0 {
			sb.WriteByte('\n')
		}
		if ri < 0 || ri >= len(t.rows) {
			continue
		}
		for pos, ci := range visible {
			if pos > 0 {
				sb.WriteByte('\t')
			}
			if ci < len(t.rows[ri]) {
				sb.WriteString(t.rows[ri][ci])
			}
		}
	}
	t.config.Platform.SetClipboardText(sb.String())
	return true
}

func (t *Table) SetScrollY(y float32) {
	if y < 0 {
		y = 0
	}
	t.scrollY = y
}

// tableWheelStep is the distance one horizontal wheel tick / arrow key pans
// a wide list. It matches the 40–48pt step the other scrollable surfaces use.
const tableWheelStep float32 = 48

// columnOrigin is the absolute x of the first visible column. The row gutter
// is outside the column model, so it never moves with scrollX.
func (t *Table) columnOrigin() float32 {
	return t.Bounds().X + t.gutterWidth - t.scrollX
}

// MaxScrollX is how far the column model can be panned: everything past the
// table's right edge once the fixed gutter is accounted for. A table that
// fits has no horizontal scroll range at all.
func (t *Table) MaxScrollX() float32 {
	extra := t.ContentWidth() - t.Bounds().Width
	if extra < 0 {
		return 0
	}
	return extra
}

func (t *Table) ScrollX() float32 { return t.scrollX }

// clampScrollX keeps the pan inside the current model. Event paths use it so
// a hit test between a resize and the next draw cannot use a stale offset.
func (t *Table) clampScrollX() {
	if max := t.MaxScrollX(); t.scrollX > max {
		t.scrollX = max
	}
}

// SetScrollX is a programmatic horizontal jump. It clamps to [0, MaxScrollX]
// so a resize that removes the overflow cannot leave the list panned into
// empty space.
func (t *Table) SetScrollX(x float32) {
	t.scrollX = clampScrollValue(x, 0, t.MaxScrollX())
	t.tree.MarkDirty(t.id)
}

// ScrollByX applies a relative gesture delta in points.
func (t *Table) ScrollByX(delta float32) { t.SetScrollX(t.scrollX + delta) }

// HandleWheel is the user-gesture entry point for horizontal scrolling. A
// positive delta pans toward later columns; vertical deltas belong to the
// parent scroller and are handled by the MouseWheel handler instead.
func (t *Table) HandleWheel(dx float32) { t.ScrollByX(dx * tableWheelStep) }

// EnsureColumnVisible pans the minimum amount needed to bring one column
// fully inside the column viewport. Hidden columns are ignored. Hosts call
// this after showing a column from a visibility menu so the new tail is not
// silently off screen.
func (t *Table) EnsureColumnVisible(col int) {
	r := t.ColumnBounds(col)
	if r.Width <= 0 {
		return
	}
	b := t.Bounds()
	left := b.X + t.gutterWidth
	right := b.X + b.Width
	if r.X < left {
		t.SetScrollX(t.scrollX - (left - r.X))
	} else if r.X+r.Width > right {
		t.SetScrollX(t.scrollX + (r.X + r.Width - right))
	}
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
	t.clampScrollX()
	bounds := t.Bounds()
	if gx < bounds.X || gx >= bounds.X+bounds.Width {
		return // an overflowing tail column is clipped, not clickable
	}
	widths := t.colWidths()
	x := t.columnOrigin()
	col := -1
	for _, i := range t.visibleCols() {
		w := widths[i]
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
	if t.cursorRow >= len(t.rows) {
		t.cursorRow = len(t.rows) - 1
	}
	t.tree.MarkDirty(t.id)
}

// rowAt resolves a pointer position to a data row and column. It returns
// (-1, -1) for the header, the area below the last row, and empty regions.
func (t *Table) rowAt(gx, gy float32) (int, int) {
	t.clampScrollX()
	bounds := t.Bounds()
	if gx < bounds.X || gx >= bounds.X+bounds.Width ||
		gy < bounds.Y || gy >= bounds.Y+bounds.Height {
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
	rx := gx - t.columnOrigin()
	cx := float32(0)
	widths := t.colWidths()
	for _, ci := range t.visibleCols() {
		cw := widths[ci]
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
	// Keep the keyboard cursor in sync with the mouse so Enter / arrow keys
	// continue from the last clicked row.
	t.tree.SetFocused(t.id, true)
	t.cursorRow = rowIdx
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

// tableCellText computes the text origin and the width the shaper may use
// for one cell. cfg.SpaceMD (16px) is a page-level spacing token: applying it
// verbatim to a 48px column leaves only 16px of text space, which is why
// narrow fixed columns looked truncated on high-DPI displays. Cap the inset
// at a quarter of the column so wide columns keep their original geometry
// while narrow ones retain most of their width.
//
// Note: glyph advances are logical pixels at every DPI (the font engine
// divides physical metrics by the DPI scale), so this is a spacing issue,
// not a DPI unit mismatch.
func tableCellText(cfg *Config, cx, colWidth, textWidth float32, text string, size float32, align TableColumnAlign, inset float32) (tx, maxW float32) {
	maxW = colWidth - inset*2
	// emitText applies size-specific tracking per glyph after the shaper has
	// measured plain advances. Reserve that accumulation in the text box so
	// a long caption (or its ellipsis) cannot creep into the reading gutter
	// or onto the next column's divider.
	if tr := cfg.Tracking(size); tr > 0 && maxW > 1 {
		reserve := tr * float32(utf8.RuneCountInString(text))
		if reserve >= maxW {
			maxW = 1
		} else {
			maxW -= reserve
		}
	}
	if maxW < 1 {
		maxW = 1
	}
	switch align {
	case TableAlignCenter:
		tx = cx + (colWidth-textWidth)/2
	case TableAlignRight:
		tx = cx + colWidth - textWidth - inset
	default:
		tx = cx + inset
	}
	// A label wider than its column is truncated to maxW, so starting it at
	// the untruncated centre/right origin would spill into the previous
	// column. Keep the origin inside the inset box.
	if tx < cx+inset {
		tx = cx + inset
	}
	return tx, maxW
}

func (t *Table) colWidths() []float32 {
	widths := make([]float32, len(t.columns))
	bounds := t.Bounds()
	visible := t.visibleCols()
	totalFixed := float32(0)
	autoCount := 0
	for _, i := range visible {
		col := t.columns[i]
		if col.Width > 0 {
			// An explicit cell inset is fitted, not charged to every column:
			// insetCompensationFor widens only narrow columns by their
			// measured shortfall so the gutter never clips a header.
			widths[i] = col.Width + t.insetCompensationFor(i)
			if col.MinWidth > widths[i] {
				widths[i] = col.MinWidth
			}
			totalFixed += widths[i]
		} else {
			autoCount++
		}
	}
	if autoCount > 0 {
		autoW := (bounds.Width - t.gutterWidth - totalFixed) / float32(autoCount)
		if autoW < 40 {
			autoW = 40
		}
		for _, i := range visible {
			if t.columns[i].Width <= 0 {
				widths[i] = autoW
				// A host that measures its reference frame can insist on a
				// readable URL (or message) column. The surplus is not taken
				// from the other columns: the tail runs past Bounds().Width
				// and Draw clips it at the table's right edge.
				if min := t.columns[i].MinWidth; min > widths[i] {
					widths[i] = min
				}
			}
		}
	}
	// Hidden columns stay at width 0 so callers can index by the original
	// column index without a second mapping table.
	return widths
}

func (t *Table) Draw(buf *render.CommandBuffer) {
	bounds := t.Bounds()
	if bounds.IsEmpty() || len(t.columns) == 0 {
		return
	}
	cfg := t.config
	colWidths := t.colWidths()
	visible := t.visibleCols()
	// MinWidth can make the model wider than the viewport. Push a scissor so
	// a tail column (or a long cell inside a partially visible column) is cut
	// at the table edge instead of painting over its neighbours, and so a
	// scrolled-away leading column cannot paint into the fixed row gutter.
	// Ordinary tables that fit emit exactly the same commands as before.
	contentW := t.gutterWidth
	for _, i := range visible {
		contentW += colWidths[i]
	}
	// A resize can remove the overflow while scrollX is still panned. Clamp
	// here (the one place that always runs after a layout) so the column
	// origin never reports empty space to the right of the model.
	if maxX := contentW - bounds.Width; maxX <= 0 {
		t.scrollX = 0
	} else if t.scrollX > maxX {
		t.scrollX = maxX
	}
	overflow := contentW > bounds.Width+0.5
	if overflow {
		buf.PushClip(bounds)
		defer buf.PopClip()
	}
	totalH := t.TotalHeight()
	if totalH > bounds.Height {
		totalH = bounds.Height
	}
	// Surfaces and rules come from the theme instead of baked-in greys, so a
	// dark theme, reduced transparency and increased contrast all reach the
	// table. Chrome overrides let a dense host list match a specific design
	// without hard-coding colours in the widget.
	surface := cfg.BgColor.Lerp(cfg.TextColor, 0.05)
	surface.A = 1
	if t.chrome.Header.A > 0 {
		surface = t.chrome.Header
	}
	stripe := surface
	if t.chrome.Stripe.A > 0 {
		stripe = t.chrome.Stripe
	}
	hairline := cfg.Hairline()
	if t.chrome.Divider.A > 0 {
		hairline = t.chrome.Divider
	}
	dividers := t.bordered
	if t.columnDividers != nil {
		dividers = *t.columnDividers
	}
	selColor := cfg.PrimaryColor.WithAlpha(0.16)
	if t.chrome.Selection.A > 0 {
		selColor = t.chrome.Selection
	}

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

	// Header text. A scrolled-away leading column is clipped to the column
	// viewport, not just to the table bounds, so it cannot paint over the
	// fixed status gutter.
	colView := uimath.NewRect(bounds.X+t.gutterWidth, bounds.Y,
		bounds.Width-t.gutterWidth, bounds.Height)
	headerTextColor := cfg.TextSecondaryColor
	cx := t.columnOrigin()
	if overflow && t.gutterWidth > 0 {
		buf.PushClip(colView)
	}
	for pos, i := range visible {
		col := t.columns[i]
		cw := colWidths[i]
		if cfg.TextRenderer != nil {
			lh := cfg.TextRenderer.LineHeight(cfg.FontSizeSm)
			tw := cfg.TextRenderer.MeasureText(col.Title, cfg.FontSizeSm)
			sorted := t.sortIndicator && col.Sorter && t.sortKey == t.columnKey(i) && t.headerH >= 16
			align := col.Align
			if sorted {
				// The caret owns the column's trailing edge. A right-aligned
				// or centred title moves to the leading inset so the two
				// never overlap, matching a native sortable list header.
				align = TableAlignLeft
			}
			tx, maxW := tableCellText(cfg, cx, cw, tw, col.Title, cfg.FontSizeSm, align, t.insetFor(cw))
			emitText(cfg, buf, col.Title, tx, bounds.Y+(t.headerH-lh)/2, cfg.FontSizeSm, maxW, headerTextColor, 1, tableTextZ)
			if sorted {
				mark := "^"
				if t.sortDesc {
					mark = "v"
				}
				mw := cfg.TextRenderer.MeasureText(mark, cfg.FontSizeSm)
				emitText(cfg, buf, mark, cx+cw-t.insetFor(cw)-mw,
					bounds.Y+(t.headerH-lh)/2, cfg.FontSizeSm, mw+1, headerTextColor, 1, tableTextZ)
			}
		}

		// Vertical column divider in header
		if dividers && pos < len(visible)-1 {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(cx+cw-0.5, bounds.Y+4, 1, t.headerH-8),
				FillColor: hairline,
			}, 2, 1)
		}
		cx += cw
	}
	if overflow && t.gutterWidth > 0 {
		buf.PopClip()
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
				FillColor: stripe,
			}, 1, 1)
		}
		// Selection wins over hover and stripe. It is painted after them in the
		// same z batch so the stable z-sort keeps the tint on top, while the
		// rules below (z=2) still sit above the fill.
		if t.isSelected(ri) {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(bounds.X+1, ry, bounds.Width-2, t.rowHeight),
				FillColor: selColor,
			}, 1, 1)
			// A solid selection colour already marks the row; the default
			// translucent tint needs the primary-colour edge to be readable.
			if t.chrome.Selection.A == 0 {
				buf.DrawRect(render.RectCmd{
					Bounds:    uimath.NewRect(bounds.X+1, ry+1, 3, t.rowHeight-2),
					FillColor: cfg.PrimaryColor,
				}, 2, 1)
			}
		}

		// Keyboard cursor: a focus ring distinct from the selection tint, so
		// navigation is visible even when the host disabled row selection.
		if t.focused && ri == t.cursorRow && !t.isSelected(ri) {
			buf.DrawRect(render.RectCmd{
				Bounds:      uimath.NewRect(bounds.X+1, ry+1, bounds.Width-2, t.rowHeight-2),
				BorderColor: cfg.FocusBorderColor,
				BorderWidth: 1,
			}, 2, 1)
		}

		// Row bottom divider
		if t.rowDividers {
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(bounds.X, ry+t.rowHeight-1, bounds.Width, 1),
				FillColor: hairline,
			}, 2, 1)
		}

		// The row gutter is outside the column model; its marker comes from
		// the same styler as the cells, with col == -1.
		if t.gutterWidth > 0 && t.styler != nil {
			gs := t.styler(ri, -1, "")
			if gs.Dot.A > 0 {
				d := gs.DotSize
				if d <= 0 {
					d = t.rowHeight * 0.4
					if d > 9 {
						d = 9
					}
				}
				buf.DrawRect(render.RectCmd{
					Bounds:    uimath.NewRect(bounds.X+t.gutterWidth/2-d/2+gs.DotOffset, ry+(t.rowHeight-d)/2, d, d),
					FillColor: gs.Dot,
					Corners:   uimath.CornersAll(d / 2),
				}, 2, 1)
			}
		}

		// Cell text. Iterate visible column indices so a hidden column does
		// not shift the remaining cells into the wrong geometry.
		cx = t.columnOrigin()
		if overflow && t.gutterWidth > 0 {
			buf.PushClip(colView)
		}
		for pos, ci := range visible {
			col := t.columns[ci]
			cw := colWidths[ci]
			if ci < len(row) && cfg.TextRenderer != nil {
				cell := row[ci]
				style := TableCellStyle{}
				if t.styler != nil {
					style = t.styler(ri, ci, cell)
				}
				inset := t.insetFor(cw)
				advance := float32(0)
				if style.Icon != TableIconNone {
					sz := style.IconSize
					if sz <= 0 {
						sz = t.rowHeight - 4
						if sz > 14 {
							sz = 14
						}
					}
					drawTableIcon(buf, style, cx+inset, ry+(t.rowHeight-sz)/2, sz)
					advance = sz + 4
				}
				if style.Dot.A > 0 {
					d := style.DotSize
					if d <= 0 {
						d = t.rowHeight * 0.4
						if d > 9 {
							d = 9
						}
					}
					buf.DrawRect(render.RectCmd{
						Bounds:    uimath.NewRect(cx+inset, ry+(t.rowHeight-d)/2, d, d),
						FillColor: style.Dot,
						Corners:   uimath.CornersAll(d / 2),
					}, 2, 1)
					advance = d + 5
				}
				lh := cfg.TextRenderer.LineHeight(cfg.FontSize)
				tw := cfg.TextRenderer.MeasureText(cell, cfg.FontSize)
				tx, maxW := tableCellText(cfg, cx, cw, tw, cell, cfg.FontSize, col.Align, inset)
				if advance > 0 {
					if col.Align == TableAlignLeft {
						tx += advance
					}
					maxW = cw - inset*2 - advance
					if maxW < 1 {
						maxW = 1
					}
				}
				if style.Badge.A > 0 && cell != "" {
					pad := style.BadgePad
					if pad <= 0 {
						pad = 5
					}
					bw := tw + pad*2
					if bw > maxW {
						bw = maxW
					}
					bh := style.BadgeHeight
					if bh <= 0 {
						bh = lh + 2
					}
					if bh > t.rowHeight-2 {
						bh = t.rowHeight - 2
					}
					buf.DrawRect(render.RectCmd{
						Bounds:    uimath.NewRect(tx, ry+(t.rowHeight-bh)/2, bw, bh),
						FillColor: style.Badge,
						Corners:   uimath.CornersAll(3),
					}, 2, 1)
					// The pill owns the text's leading pad; move the glyphs
					// inside it so the inset stays the true reading gutter.
					tx += pad
					maxW -= pad
					if maxW < 1 {
						maxW = 1
					}
				}
				color := cfg.TextColor
				if style.TextColor.A > 0 {
					color = style.TextColor
				}
				if style.Badge.A > 0 {
					if style.BadgeText.A > 0 {
						color = style.BadgeText
					} else {
						color = uimath.RGBA(1, 1, 1, 1)
					}
				}
				emitText(cfg, buf, cell, tx, ry+(t.rowHeight-lh)/2, cfg.FontSize, maxW, color, 1, tableTextZ)
			}

			// Vertical column divider
			if dividers && pos < len(visible)-1 {
				buf.DrawRect(render.RectCmd{
					Bounds:    uimath.NewRect(cx+cw-0.5, ry, 1, t.rowHeight),
					FillColor: hairline,
				}, 2, 1)
			}
			cx += cw
		}
		if overflow && t.gutterWidth > 0 {
			buf.PopClip()
		}
	}
}

// tableCellInset is the single source of truth for the cell's leading and
// trailing gutter. Both the text alignment and the decoration geometry use
// it, so an icon or a dot cannot desynchronise from the painted text.
func tableCellInset(cfg *Config, colWidth float32) float32 {
	inset := cfg.SpaceMD
	if inset > colWidth/4 {
		inset = colWidth / 4
	}
	if inset < 1 {
		inset = 1
	}
	return inset
}

func (t *Table) columnKey(i int) string {
	if i < 0 || i >= len(t.columns) {
		return ""
	}
	if k := t.columns[i].ColKey; k != "" {
		return k
	}
	return t.columns[i].Title
}

// drawTableIcon paints one of the small geometric glyphs a dense list uses
// in place of an image asset. Everything here is a rect command at z=2, so
// the cell text (z=3) still wins if they ever overlap.
func drawTableIcon(buf *render.CommandBuffer, style TableCellStyle, x, y, size float32) {
	ink := style.IconColor
	if ink.A == 0 {
		ink = uimath.RGBA(0.85, 0.85, 0.85, 1)
	}
	rect := func(bx, by, bw, bh float32, fill, border uimath.Color, corners uimath.Corners) {
		buf.DrawRect(render.RectCmd{
			Bounds:      uimath.NewRect(bx, by, bw, bh),
			FillColor:   fill,
			BorderColor: border,
			BorderWidth: 1,
			Corners:     corners,
		}, 2, 1)
	}
	transparent := uimath.RGBA(0, 0, 0, 0)
	switch style.Icon {
	case TableIconBrowser:
		// Chrome-like favicon: warm outer ring, white separator, blue core.
		rect(x, y, size, size, uimath.RGBA(0.93, 0.72, 0.25, 1), transparent, uimath.CornersAll(size/2))
		d := size * 0.30
		rect(x+d/2, y+d/2, size-d, size-d, uimath.RGBA(0.95, 0.95, 0.95, 1), transparent, uimath.CornersAll((size-d)/2))
		e := size * 0.35
		rect(x+e, y+e, size-2*e, size-2*e, uimath.RGBA(0.24, 0.49, 0.85, 1), transparent, uimath.CornersAll((size-2*e)/2))
	case TableIconLock, TableIconUnlock:
		shackleW := size * 0.55
		shackleH := size * 0.42
		sx := x + (size-shackleW)/2
		if style.Icon == TableIconUnlock {
			sx += size * 0.16
		}
		rect(sx, y, shackleW, shackleH, transparent, ink, uimath.NewCorners(shackleW/2, shackleW/2, 0, 0))
		bh := size * 0.58
		rect(x, y+size-bh, size, bh, transparent, ink, uimath.CornersAll(2))
	case TableIconCopy:
		q := size * 0.62
		rect(x, y+size*0.12, q, q, transparent, ink, uimath.CornersAll(2))
		rect(x+size-q, y+size-q-size*0.12, q, q, transparent, ink, uimath.CornersAll(2))
	}
	_ = ink
}
