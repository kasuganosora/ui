package layout

import (
	"math"
	"testing"
)

const epsilon = 0.01

func approx(a, b float32) bool {
	return float32(math.Abs(float64(a-b))) < epsilon
}

func expectResult(t *testing.T, e *Engine, id NodeID, name string, x, y, w, h float32) {
	t.Helper()
	r := e.GetResult(id)
	if !approx(r.X, x) || !approx(r.Y, y) || !approx(r.Width, w) || !approx(r.Height, h) {
		t.Errorf("%s: expected (%.1f, %.1f, %.1f, %.1f), got (%.1f, %.1f, %.1f, %.1f)",
			name, x, y, w, h, r.X, r.Y, r.Width, r.Height)
	}
}

// === Value tests ===

func TestValuePx(t *testing.T) {
	v := Px(100)
	resolved, ok := v.Resolve(500)
	if !ok || resolved != 100 {
		t.Errorf("Px(100) should resolve to 100, got %v", resolved)
	}
}

func TestValuePercent(t *testing.T) {
	v := Pct(50)
	resolved, ok := v.Resolve(400)
	if !ok || resolved != 200 {
		t.Errorf("Pct(50) of 400 should be 200, got %v", resolved)
	}
}

func TestValueAuto(t *testing.T) {
	v := Auto
	_, ok := v.Resolve(500)
	if ok {
		t.Error("Auto should not resolve")
	}
	if !v.IsAuto() {
		t.Error("Auto.IsAuto() should be true")
	}
}

func TestValueZero(t *testing.T) {
	v := Zero
	resolved, ok := v.Resolve(500)
	if !ok || resolved != 0 {
		t.Errorf("Zero should resolve to 0, got %v", resolved)
	}
}

// === Style tests ===

func TestDefaultStyle(t *testing.T) {
	s := DefaultStyle()
	if s.Display != DisplayBlock {
		t.Error("default display should be block")
	}
	if s.FlexShrink != 1 {
		t.Error("default flex-shrink should be 1")
	}
	if s.AlignItems != AlignStretch {
		t.Error("default align-items should be stretch")
	}
}

func TestStyleIsRow(t *testing.T) {
	s := Style{FlexDirection: FlexDirectionRow}
	if !s.IsRow() {
		t.Error("Row should be row")
	}
	s.FlexDirection = FlexDirectionColumn
	if s.IsRow() {
		t.Error("Column should not be row")
	}
}

func TestStyleIsReverse(t *testing.T) {
	s := Style{FlexDirection: FlexDirectionRowReverse}
	if !s.IsReverse() {
		t.Error("RowReverse should be reverse")
	}
	s.FlexDirection = FlexDirectionRow
	if s.IsReverse() {
		t.Error("Row should not be reverse")
	}
}

func TestStyleGaps(t *testing.T) {
	s := Style{FlexDirection: FlexDirectionRow, Gap: 10, RowGap: 20, ColumnGap: 30}
	if s.MainGap() != 30 {
		t.Errorf("row main gap should be column gap 30, got %v", s.MainGap())
	}
	if s.CrossGap() != 20 {
		t.Errorf("row cross gap should be row gap 20, got %v", s.CrossGap())
	}

	s.FlexDirection = FlexDirectionColumn
	if s.MainGap() != 20 {
		t.Errorf("column main gap should be row gap 20, got %v", s.MainGap())
	}
	if s.CrossGap() != 30 {
		t.Errorf("column cross gap should be column gap 30, got %v", s.CrossGap())
	}
}

func TestStyleGapFallback(t *testing.T) {
	s := Style{FlexDirection: FlexDirectionRow, Gap: 10}
	if s.MainGap() != 10 {
		t.Errorf("should fallback to Gap, got %v", s.MainGap())
	}
	if s.CrossGap() != 10 {
		t.Errorf("should fallback to Gap, got %v", s.CrossGap())
	}
}

// === Resolve tests ===

func TestResolveSize(t *testing.T) {
	v := resolveSize(Px(100), 500, Auto, Auto)
	if v != 100 {
		t.Errorf("expected 100, got %v", v)
	}
}

func TestResolveSizeWithMin(t *testing.T) {
	v := resolveSize(Px(50), 500, Px(100), Auto)
	if v != 100 {
		t.Errorf("expected min clamped to 100, got %v", v)
	}
}

func TestResolveSizeWithMax(t *testing.T) {
	v := resolveSize(Px(200), 500, Auto, Px(100))
	if v != 100 {
		t.Errorf("expected max clamped to 100, got %v", v)
	}
}

func TestResolveEdges(t *testing.T) {
	ev := EdgeValues{
		Top:    Px(10),
		Right:  Pct(10),
		Bottom: Px(20),
		Left:   Px(5),
	}
	top, right, bottom, left := resolveEdges(ev, 200)
	if top != 10 || right != 20 || bottom != 20 || left != 5 {
		t.Errorf("edges: expected (10, 20, 20, 5), got (%.0f, %.0f, %.0f, %.0f)",
			top, right, bottom, left)
	}
}

// === Engine basic tests ===

func TestEngineNewAndClear(t *testing.T) {
	e := New()
	if e.NodeCount() != 0 {
		t.Error("new engine should have 0 nodes")
	}
	e.AddNode(DefaultStyle())
	if e.NodeCount() != 1 {
		t.Error("should have 1 node")
	}
	e.Clear()
	if e.NodeCount() != 0 {
		t.Error("cleared engine should have 0 nodes")
	}
}

func TestResultBounds(t *testing.T) {
	r := Result{X: 10, Y: 20, Width: 100, Height: 50}
	b := r.Bounds()
	if b.X != 10 || b.Y != 20 || b.Width != 100 || b.Height != 50 {
		t.Error("Bounds mismatch")
	}
}

// === Block layout tests ===

func TestBlockSingleChild(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, root, "root", 0, 0, 400, 300)
	expectResult(t, e, child, "child", 0, 0, 400, 100)
}

func TestBlockMultipleChildren(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(600)})
	a := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	b := e.AddNode(Style{Display: DisplayBlock, Height: Px(150)})
	c := e.AddNode(Style{Display: DisplayBlock, Height: Px(200)})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(400, 600)

	expectResult(t, e, a, "a", 0, 0, 400, 100)
	expectResult(t, e, b, "b", 0, 100, 400, 150)
	expectResult(t, e, c, "c", 0, 250, 400, 200)
}

func TestBlockWithPadding(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayBlock,
		Width:   Px(400), Height: Px(300),
		Padding: EdgeValues{Top: Px(10), Right: Px(20), Bottom: Px(10), Left: Px(20)},
	})
	child := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Child should be inset by padding
	expectResult(t, e, child, "child", 20, 10, 360, 100)
}

func TestBlockWithMargin(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display: DisplayBlock, Height: Px(100),
		Margin: EdgeValues{Top: Px(10), Left: Px(20), Right: Px(20)},
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, child, "child", 20, 10, 360, 100)
}

func TestBlockAutoHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400)}) // height = auto
	a := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	b := e.AddNode(Style{Display: DisplayBlock, Height: Px(150)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(400, 600)

	r := e.GetResult(root)
	if !approx(r.Height, 250) {
		t.Errorf("auto height: expected 250, got %.1f", r.Height)
	}
}

func TestBlockAutoHeightWithPadding(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayBlock, Width: Px(400),
		Padding: EdgeValues{Top: Px(10), Bottom: Px(10)},
	})
	child := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 600)

	r := e.GetResult(root)
	if !approx(r.Height, 120) {
		t.Errorf("auto height with padding: expected 120, got %.1f", r.Height)
	}
}

func TestBlockPercentWidth(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{Display: DisplayBlock, Width: Pct(50), Height: Px(100)})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, child, "child", 0, 0, 200, 100)
}

func TestBlockDisplayNone(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	a := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	hidden := e.AddNode(Style{Display: DisplayNone, Height: Px(100)})
	b := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	e.SetChildren(root, []NodeID{a, hidden, b})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, a, "a", 0, 0, 400, 100)
	// b should be right after a, not after hidden
	expectResult(t, e, b, "b", 0, 100, 400, 100)
}

// === Flexbox layout tests ===

func TestFlexRowEqualChildren(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100)})
	b := e.AddNode(Style{FlexBasis: Px(100)})
	c := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 100, 100)
	expectResult(t, e, c, "c", 200, 0, 100, 100)
}

func TestFlexRowGrow(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(50), FlexGrow: 1})
	b := e.AddNode(Style{FlexBasis: Px(50), FlexGrow: 2})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Free space = 300 - 100 = 200
	// a gets 200 * 1/3 ≈ 66.67, total = 116.67
	// b gets 200 * 2/3 ≈ 133.33, total = 183.33
	ra := e.GetResult(a)
	rb := e.GetResult(b)
	if !approx(ra.Width, 116.67) {
		t.Errorf("a width: expected ~116.67, got %.2f", ra.Width)
	}
	if !approx(rb.Width, 183.33) {
		t.Errorf("b width: expected ~183.33, got %.2f", rb.Width)
	}
}

func TestFlexRowShrink(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(200), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(150), FlexShrink: 1})
	b := e.AddNode(Style{FlexBasis: Px(150), FlexShrink: 1})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 100)

	// Overflow = 300 - 200 = 100
	// Each shrinks by 50
	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 100, 100)
}

func TestFlexColumn(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionColumn,
		Width: Px(200), Height: Px(300),
	})
	a := e.AddNode(Style{FlexBasis: Px(100)})
	b := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 300)

	expectResult(t, e, a, "a", 0, 0, 200, 100)
	expectResult(t, e, b, "b", 0, 100, 200, 100)
}

func TestFlexColumnGrow(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionColumn,
		Width: Px(200), Height: Px(300),
	})
	a := e.AddNode(Style{FlexBasis: Px(50), FlexGrow: 1})
	b := e.AddNode(Style{FlexBasis: Px(50), FlexGrow: 1})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 300)

	// Free space = 300 - 100 = 200, each grows by 100
	expectResult(t, e, a, "a", 0, 0, 200, 150)
	expectResult(t, e, b, "b", 0, 150, 200, 150)
}

func TestFlexJustifyCenter(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		JustifyContent: JustifyCenter,
		Width:          Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	b := e.AddNode(Style{FlexBasis: Px(50)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Free space = 300 - 100 = 200, offset = 100
	expectResult(t, e, a, "a", 100, 0, 50, 100)
	expectResult(t, e, b, "b", 150, 0, 50, 100)
}

func TestFlexJustifySpaceBetween(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		JustifyContent: JustifySpaceBetween,
		Width:          Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	b := e.AddNode(Style{FlexBasis: Px(50)})
	c := e.AddNode(Style{FlexBasis: Px(50)})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Free space = 300 - 150 = 150, spacing = 150/2 = 75
	expectResult(t, e, a, "a", 0, 0, 50, 100)
	expectResult(t, e, b, "b", 125, 0, 50, 100)
	expectResult(t, e, c, "c", 250, 0, 50, 100)
}

func TestFlexJustifyFlexEnd(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		JustifyContent: JustifyFlexEnd,
		Width:          Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 200, 0, 100, 100)
}

func TestFlexJustifySpaceEvenly(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		JustifyContent: JustifySpaceEvenly,
		Width:          Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	b := e.AddNode(Style{FlexBasis: Px(50)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Free space = 200, slots = 3, spacing = 200/3 ≈ 66.67
	ra := e.GetResult(a)
	if !approx(ra.X, 66.67) {
		t.Errorf("a.X: expected ~66.67, got %.2f", ra.X)
	}
}

func TestFlexAlignCenter(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		AlignItems: AlignCenter,
		Width:      Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100), Height: Px(40)})
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Cross centered: (100 - 40) / 2 = 30
	expectResult(t, e, a, "a", 0, 30, 100, 40)
}

func TestFlexAlignFlexEnd(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		AlignItems: AlignFlexEnd,
		Width:      Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100), Height: Px(40)})
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 0, 60, 100, 40)
}

func TestFlexAlignStretch(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		AlignItems: AlignStretch,
		Width:      Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100)}) // no explicit height
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Stretch should fill cross axis
	expectResult(t, e, a, "a", 0, 0, 100, 100)
}

func TestFlexGap(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
		Gap: 10,
	})
	a := e.AddNode(Style{FlexBasis: Px(90)})
	b := e.AddNode(Style{FlexBasis: Px(90)})
	c := e.AddNode(Style{FlexBasis: Px(90)})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 0, 0, 90, 100)
	expectResult(t, e, b, "b", 100, 0, 90, 100)
	expectResult(t, e, c, "c", 200, 0, 90, 100)
}

func TestFlexWithPadding(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
		Padding: EdgeValues{Top: Px(10), Right: Px(10), Bottom: Px(10), Left: Px(10)},
	})
	a := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(300, 100)

	// Content area is 280x80, child starts at (10, 10)
	expectResult(t, e, a, "a", 10, 10, 100, 80)
}

func TestFlexWrap(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		FlexWrap: FlexWrapWrap,
		Width:    Px(200), Height: Px(200),
	})
	a := e.AddNode(Style{FlexBasis: Px(120)})
	b := e.AddNode(Style{FlexBasis: Px(120)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 200)

	ra := e.GetResult(a)
	rb := e.GetResult(b)
	// a on first line, b wraps to second line
	if ra.Y != 0 {
		t.Errorf("a should be on first line, Y=%.1f", ra.Y)
	}
	if rb.Y == 0 {
		t.Errorf("b should wrap to second line, Y=%.1f", rb.Y)
	}
}

func TestFlexNoChildren(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
	})
	e.SetChildren(root, []NodeID{})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, root, "root", 0, 0, 300, 100)
}

func TestFlexDisplayNone(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100)})
	hidden := e.AddNode(Style{Display: DisplayNone, FlexBasis: Px(100)})
	b := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a, hidden, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 100, 100)
}

// === Absolute positioning tests ===

func TestAbsolutePosition(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionAbsolute,
		Left:     Px(50), Top: Px(30),
		Width: Px(100), Height: Px(80),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, child, "absolute child", 50, 30, 100, 80)
}

func TestAbsoluteInferWidth(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionAbsolute,
		Left:     Px(50), Right: Px(50),
		Top: Px(0), Height: Px(100),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Width = 400 - 50 - 50 = 300
	expectResult(t, e, child, "infer width", 50, 0, 300, 100)
}

func TestAbsoluteInferHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionAbsolute,
		Top:      Px(20), Bottom: Px(30),
		Left: Px(0), Width: Px(100),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Height = 300 - 20 - 30 = 250
	expectResult(t, e, child, "infer height", 0, 20, 100, 250)
}

// === Relative positioning tests ===

func TestRelativePositionInBlock(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child1 := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Left:     Px(10), Top: Px(20),
		Width: Px(100), Height: Px(50),
	})
	child2 := e.AddNode(Style{Display: DisplayBlock, Width: Px(100), Height: Px(50)})
	e.SetChildren(root, []NodeID{child1, child2})
	e.AddRoot(root)
	e.Compute(400, 300)

	// child1 flows at (0,0) then offset by left:10, top:20
	expectResult(t, e, child1, "relative child1", 10, 20, 100, 50)
	// child2 flows as if child1 is at its normal position (y=50), unaffected by offset
	expectResult(t, e, child2, "sibling child2", 0, 50, 100, 50)
}

func TestRelativePositionRightBottom(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Right:    Px(15), Bottom: Px(10),
		Width: Px(100), Height: Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Flows at (0,0), then offset by right:-15, bottom:-10
	expectResult(t, e, child, "relative right/bottom", -15, -10, 100, 50)
}

func TestRelativePositionInFlex(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(400), Height: Px(100),
	})
	child1 := e.AddNode(Style{
		Position: PositionRelative,
		Top:      Px(5), Left: Px(10),
		Width: Px(100), Height: Px(50),
	})
	child2 := e.AddNode(Style{Width: Px(100), Height: Px(50)})
	e.SetChildren(root, []NodeID{child1, child2})
	e.AddRoot(root)
	e.Compute(400, 100)

	// child1 flows at (0,0) in flex row, then offset
	expectResult(t, e, child1, "relative in flex", 10, 5, 100, 50)
	// child2 positioned at x=100 (unaffected by child1's offset)
	expectResult(t, e, child2, "flex sibling", 100, 0, 100, 50)
}

func TestRelativePositionNoOffset(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Width:    Px(100), Height: Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// No offset values → stays at normal flow position
	expectResult(t, e, child, "relative no offset", 0, 0, 100, 50)
}

func TestRelativePositionLeftTakesPriorityOverRight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Left:     Px(20), Right: Px(50),
		Top: Px(10), Bottom: Px(30),
		Width: Px(100), Height: Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Left takes priority over Right; Top takes priority over Bottom (CSS spec)
	expectResult(t, e, child, "left wins over right", 20, 10, 100, 50)
}

func TestRelativePositionRightOnlyInFlex(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(400), Height: Px(100),
	})
	child := e.AddNode(Style{
		Position: PositionRelative,
		Right:    Px(10),
		Width:    Px(80), Height: Px(40),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 100)

	// Right only → X offset = -10 from normal flow position (0)
	expectResult(t, e, child, "right only in flex", -10, 0, 80, 40)
}

func TestRelativePositionBottomOnlyInBlock(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Bottom:   Px(5),
		Width:    Px(100), Height: Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Bottom only → Y offset = -5 from normal flow position (0)
	expectResult(t, e, child, "bottom only", 0, -5, 100, 50)
}

func TestRelativePositionPercentOffset(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(200)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Left:     Pct(10), Top: Pct(25),
		Width: Px(100), Height: Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 200)

	// Left: 10% of parent width (400) = 40, Top: 25% of parent height (200) = 50
	expectResult(t, e, child, "percent offset", 40, 50, 100, 50)
}

func TestRelativePositionDoesNotAffectAutoHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400)})
	child1 := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Top:      Px(100),
		Width:    Px(100), Height: Px(30),
	})
	child2 := e.AddNode(Style{Display: DisplayBlock, Width: Px(100), Height: Px(30)})
	e.SetChildren(root, []NodeID{child1, child2})
	e.AddRoot(root)
	e.Compute(400, 600)

	// Root auto height should be based on normal flow (30 + 30 = 60), not offset position
	rootResult := e.GetResult(root)
	if !approx(rootResult.Height, 60) {
		t.Errorf("root auto height: expected 60, got %.1f", rootResult.Height)
	}
	// child2 at y=30, unaffected by child1's offset
	expectResult(t, e, child2, "sibling unaffected", 0, 30, 100, 30)
}

func TestRelativePositionMultipleChildrenInFlex(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(300), Height: Px(100),
	})
	c1 := e.AddNode(Style{
		Position: PositionRelative,
		Top:      Px(5), Left: Px(3),
		Width: Px(100), Height: Px(50),
	})
	c2 := e.AddNode(Style{
		Position: PositionRelative,
		Bottom:   Px(5), Right: Px(3),
		Width: Px(100), Height: Px(50),
	})
	c3 := e.AddNode(Style{Width: Px(100), Height: Px(50)})
	e.SetChildren(root, []NodeID{c1, c2, c3})
	e.AddRoot(root)
	e.Compute(300, 100)

	// c1: flows at (0,0), offset (+3, +5)
	expectResult(t, e, c1, "flex child1", 3, 5, 100, 50)
	// c2: flows at (100,0), offset (-3, -5)
	expectResult(t, e, c2, "flex child2", 97, -5, 100, 50)
	// c3: flows at (200,0), no offset
	expectResult(t, e, c3, "flex child3", 200, 0, 100, 50)
}

func TestRelativePositionAbsoluteChildIgnored(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	absChild := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionAbsolute,
		Left:     Px(10), Top: Px(10),
		Width: Px(50), Height: Px(50),
	})
	relChild := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionRelative,
		Left:     Px(5),
		Width:    Px(100), Height: Px(30),
	})
	e.SetChildren(root, []NodeID{absChild, relChild})
	e.AddRoot(root)
	e.Compute(400, 300)

	// Absolute child positioned normally
	expectResult(t, e, absChild, "absolute child", 10, 10, 50, 50)
	// Relative child at flow position (0,0) offset +5 on X
	expectResult(t, e, relChild, "relative child", 5, 0, 100, 30)
}

// === Nested layout tests ===

func TestNestedFlexInBlock(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(400)})
	flexRow := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Height: Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100), FlexGrow: 1})
	b := e.AddNode(Style{FlexBasis: Px(100), FlexGrow: 1})
	e.SetChildren(flexRow, []NodeID{a, b})
	e.SetChildren(root, []NodeID{flexRow})
	e.AddRoot(root)
	e.Compute(400, 400)

	expectResult(t, e, flexRow, "flex row", 0, 0, 400, 100)
	expectResult(t, e, a, "a", 0, 0, 200, 100)
	expectResult(t, e, b, "b", 200, 0, 200, 100)
}

func TestNestedBlockInFlex(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(400), Height: Px(300),
	})
	sidebar := e.AddNode(Style{Display: DisplayBlock, FlexBasis: Px(100)})
	sItem := e.AddNode(Style{Display: DisplayBlock, Height: Px(50)})
	e.SetChildren(sidebar, []NodeID{sItem})

	content := e.AddNode(Style{Display: DisplayBlock, FlexGrow: 1})
	e.SetChildren(root, []NodeID{sidebar, content})
	e.AddRoot(root)
	e.Compute(400, 300)

	expectResult(t, e, sidebar, "sidebar", 0, 0, 100, 300)
	expectResult(t, e, sItem, "sItem", 0, 0, 100, 50)
	expectResult(t, e, content, "content", 100, 0, 300, 300)
}

// === MinWidth / MaxWidth constraint tests ===

func TestBlockMinWidth(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(200)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Width:    Px(50),
		MinWidth: Px(100),
		Height:   Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 200)

	r := e.GetResult(child)
	if !approx(r.Width, 100) {
		t.Errorf("min-width: expected 100, got %.1f", r.Width)
	}
}

func TestBlockMaxWidth(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(200)})
	child := e.AddNode(Style{
		Display:  DisplayBlock,
		Width:    Px(300),
		MaxWidth: Px(200),
		Height:   Px(50),
	})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 200)

	r := e.GetResult(child)
	if !approx(r.Width, 200) {
		t.Errorf("max-width: expected 200, got %.1f", r.Width)
	}
}

// === Reuse / multiple computes ===

func TestEngineReuse(t *testing.T) {
	e := New()

	// First layout
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(400), Height: Px(300)})
	child := e.AddNode(Style{Display: DisplayBlock, Height: Px(100)})
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(400, 300)
	expectResult(t, e, child, "first", 0, 0, 400, 100)

	// Clear and do a different layout
	e.Clear()
	root2 := e.AddNode(Style{Display: DisplayBlock, Width: Px(200), Height: Px(200)})
	child2 := e.AddNode(Style{Display: DisplayBlock, Height: Px(50)})
	e.SetChildren(root2, []NodeID{child2})
	e.AddRoot(root2)
	e.Compute(200, 200)
	expectResult(t, e, child2, "second", 0, 0, 200, 50)
}

// === Flex auto height tests ===

func TestFlexColumnAutoHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionColumn,
		Width:         Px(200),
		// Height auto (zero value)
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	b := e.AddNode(Style{FlexBasis: Px(80)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 600)

	r := e.GetResult(root)
	if !approx(r.Height, 130) {
		t.Errorf("flex column auto height: expected 130, got %.1f", r.Height)
	}
}

func TestFlexColumnAutoHeightWithGap(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionColumn,
		Width:         Px(200),
		Gap:           10,
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	b := e.AddNode(Style{FlexBasis: Px(80)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 600)

	r := e.GetResult(root)
	// 50 + 80 + 10 gap = 140
	if !approx(r.Height, 140) {
		t.Errorf("flex column auto height with gap: expected 140, got %.1f", r.Height)
	}
}

func TestFlexColumnAutoHeightWithPadding(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionColumn,
		Width:         Px(200),
		Padding:       EdgeValues{Top: Px(10), Bottom: Px(10)},
	})
	a := e.AddNode(Style{FlexBasis: Px(50)})
	e.SetChildren(root, []NodeID{a})
	e.AddRoot(root)
	e.Compute(200, 600)

	r := e.GetResult(root)
	// 50 + 10 top + 10 bottom = 70
	if !approx(r.Height, 70) {
		t.Errorf("flex column auto height with padding: expected 70, got %.1f", r.Height)
	}
}

func TestFlexRowAutoHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionRow,
		Width:         Px(300),
	})
	a := e.AddNode(Style{FlexBasis: Px(100), Height: Px(60)})
	b := e.AddNode(Style{FlexBasis: Px(100), Height: Px(40)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 600)

	r := e.GetResult(root)
	// Auto height = max cross (60)
	if !approx(r.Height, 60) {
		t.Errorf("flex row auto height: expected 60, got %.1f", r.Height)
	}
}

// === Flex Order tests ===

func TestFlexOrder(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionRow,
		Width:         Px(300),
		Height:        Px(100),
	})
	a := e.AddNode(Style{FlexBasis: Px(100), Order: 2})
	b := e.AddNode(Style{FlexBasis: Px(100), Order: 1})
	c := e.AddNode(Style{FlexBasis: Px(100), Order: 0})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(300, 100)

	// c (order 0) first, then b (order 1), then a (order 2)
	rc := e.GetResult(c)
	rb := e.GetResult(b)
	ra := e.GetResult(a)
	if !approx(rc.X, 0) {
		t.Errorf("c (order 0) should be at X=0, got %.1f", rc.X)
	}
	if !approx(rb.X, 100) {
		t.Errorf("b (order 1) should be at X=100, got %.1f", rb.X)
	}
	if !approx(ra.X, 200) {
		t.Errorf("a (order 2) should be at X=200, got %.1f", ra.X)
	}
}

func TestFlexOrderStableSort(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionRow,
		Width:         Px(300),
		Height:        Px(100),
	})
	// All same order: should preserve source order
	a := e.AddNode(Style{FlexBasis: Px(100)})
	b := e.AddNode(Style{FlexBasis: Px(100)})
	c := e.AddNode(Style{FlexBasis: Px(100)})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(300, 100)

	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 100, 100)
	expectResult(t, e, c, "c", 200, 0, 100, 100)
}

// === Intrinsic sizing tests ===

func TestFlexIntrinsicSizingNestedColumn(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionRow,
		Width:         Px(400),
		Height:        Px(300),
	})
	// Child is a column flex with no explicit width; contains children with explicit heights
	col := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionColumn,
	})
	c1 := e.AddNode(Style{Height: Px(40), Width: Px(80)})
	c2 := e.AddNode(Style{Height: Px(60), Width: Px(120)})
	e.SetChildren(col, []NodeID{c1, c2})

	filler := e.AddNode(Style{FlexGrow: 1})
	e.SetChildren(root, []NodeID{col, filler})
	e.AddRoot(root)
	e.Compute(400, 300)

	// col should have intrinsic width = max child width = 120
	rc := e.GetResult(col)
	if !approx(rc.Width, 120) {
		t.Errorf("intrinsic column width: expected 120, got %.1f", rc.Width)
	}
}

// === Fixed positioning tests ===

func TestFixedPosition(t *testing.T) {
	e := New()
	root := e.AddNode(Style{Display: DisplayBlock, Width: Px(800), Height: Px(600)})
	// A fixed element inside a deeply nested structure
	container := e.AddNode(Style{
		Display: DisplayBlock, Width: Px(400), Height: Px(300),
		Padding: EdgeValues{Left: Px(50), Top: Px(50)},
	})
	fixed := e.AddNode(Style{
		Display:  DisplayBlock,
		Position: PositionFixed,
		Left:     Px(10), Top: Px(20),
		Width: Px(100), Height: Px(50),
	})
	normal := e.AddNode(Style{Display: DisplayBlock, Height: Px(80)})
	e.SetChildren(container, []NodeID{fixed, normal})
	e.SetChildren(root, []NodeID{container})
	e.AddRoot(root)
	e.Compute(800, 600)

	// Fixed element: positioned relative to viewport (800x600), not parent
	expectResult(t, e, fixed, "fixed", 10, 20, 100, 50)
	// Normal element should flow at container content start (50, 50), not after fixed
	// Container width=400, padding left=50 only, so content width = 350
	expectResult(t, e, normal, "normal after fixed", 50, 50, 350, 80)
}

func TestFixedPositionInFlex(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionRow,
		Width: Px(600), Height: Px(400),
	})
	a := e.AddNode(Style{FlexBasis: Px(200)})
	fixed := e.AddNode(Style{
		Position: PositionFixed,
		Left:     Px(0), Top: Px(0),
		Width: Px(600), Height: Px(40),
	})
	b := e.AddNode(Style{FlexBasis: Px(200)})
	e.SetChildren(root, []NodeID{a, fixed, b})
	e.AddRoot(root)
	e.Compute(600, 400)

	// Fixed element relative to viewport
	expectResult(t, e, fixed, "fixed in flex", 0, 0, 600, 40)
	// a and b should be laid out as if fixed doesn't exist
	expectResult(t, e, a, "a", 0, 0, 200, 400)
	expectResult(t, e, b, "b", 200, 0, 200, 400)
}

// === Overflow content tracking tests ===

func TestOverflowScrollContentSize(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:       DisplayFlex,
		FlexDirection: FlexDirectionColumn,
		Width:         Px(200),
		Height:        Px(100),
		Overflow:      OverflowScroll,
	})
	a := e.AddNode(Style{FlexBasis: Px(80)})
	b := e.AddNode(Style{FlexBasis: Px(80)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 100)

	r := e.GetResult(root)
	// Content height = 80 + 80 = 160 (overflows the 100px container)
	if !approx(r.ContentHeight, 160) {
		t.Errorf("overflow content height: expected 160, got %.1f", r.ContentHeight)
	}
}

func TestOverflowAutoBlockContentSize(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:  DisplayBlock,
		Width:    Px(200),
		Height:   Px(100),
		Overflow: OverflowAuto,
	})
	a := e.AddNode(Style{Display: DisplayBlock, Height: Px(60)})
	b := e.AddNode(Style{Display: DisplayBlock, Height: Px(80)})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 100)

	r := e.GetResult(root)
	// Content height = 60 + 80 = 140
	if !approx(r.ContentHeight, 140) {
		t.Errorf("overflow auto block content height: expected 140, got %.1f", r.ContentHeight)
	}
}

// === CSS Grid layout tests ===

func TestGridBasic2x2(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(200),
		Height:              Px(200),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(100), TrackPx(100)},
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	c := e.AddNode(Style{})
	d := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b, c, d})
	e.AddRoot(root)
	e.Compute(200, 200)

	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 100, 100)
	expectResult(t, e, c, "c", 0, 100, 100, 100)
	expectResult(t, e, d, "d", 100, 100, 100, 100)
}

func TestGridWithGap(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(210),
		Height:              Px(210),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(100), TrackPx(100)},
		Gap:                 10,
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	c := e.AddNode(Style{})
	d := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b, c, d})
	e.AddRoot(root)
	e.Compute(210, 210)

	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 110, 0, 100, 100)
	expectResult(t, e, c, "c", 0, 110, 100, 100)
	expectResult(t, e, d, "d", 110, 110, 100, 100)
}

func TestGridFrUnits(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(300),
		Height:              Px(100),
		GridTemplateColumns: []TrackSize{TrackFr(1), TrackFr(2)},
		GridTemplateRows:    []TrackSize{TrackPx(100)},
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	// 1fr = 100, 2fr = 200
	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 200, 100)
}

func TestGridFrWithFixedColumn(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(400),
		Height:              Px(100),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackFr(1), TrackFr(1)},
		GridTemplateRows:    []TrackSize{TrackPx(100)},
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	c := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(400, 100)

	// Remaining = 400 - 100 = 300, each fr = 150
	expectResult(t, e, a, "a", 0, 0, 100, 100)
	expectResult(t, e, b, "b", 100, 0, 150, 100)
	expectResult(t, e, c, "c", 250, 0, 150, 100)
}

func TestGridExplicitPlacement(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(300),
		Height:              Px(200),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(100), TrackPx(100)},
	})
	// Place item at column 3, row 1 (1-based)
	a := e.AddNode(Style{GridColumnStart: 3, GridRowStart: 1})
	// Auto-placed item fills first available cell
	b := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 200)

	expectResult(t, e, a, "a at col3,row1", 200, 0, 100, 100)
	expectResult(t, e, b, "b auto", 0, 0, 100, 100)
}

func TestGridColumnSpan(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(300),
		Height:              Px(200),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(100), TrackPx(100)},
	})
	// Spans 2 columns
	a := e.AddNode(Style{GridColumnStart: 1, GridColumnEnd: 3, GridRowStart: 1})
	b := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 200)

	// a spans col 1-2 (0-based: 0,1), width = 100 + 100 = 200
	expectResult(t, e, a, "a spanning", 0, 0, 200, 100)
	// b auto-placed at first available: col 2 row 0
	expectResult(t, e, b, "b auto", 200, 0, 100, 100)
}

func TestGridAutoHeight(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(200),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(50), TrackPx(80)},
		Gap:                 10,
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	c := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b, c})
	e.AddRoot(root)
	e.Compute(200, 600)

	r := e.GetResult(root)
	// Auto height = 50 + 10 gap + 80 = 140
	if !approx(r.Height, 140) {
		t.Errorf("grid auto height: expected 140, got %.1f", r.Height)
	}
}

func TestGridPercentColumns(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(400),
		Height:              Px(100),
		GridTemplateColumns: []TrackSize{TrackPct(25), TrackPct(75)},
		GridTemplateRows:    []TrackSize{TrackPx(100)},
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(400, 100)

	expectResult(t, e, a, "a 25%", 0, 0, 100, 100)
	expectResult(t, e, b, "b 75%", 100, 0, 300, 100)
}

func TestGridWithPadding(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display:             DisplayGrid,
		Width:               Px(220),
		Height:              Px(120),
		GridTemplateColumns: []TrackSize{TrackPx(100), TrackPx(100)},
		GridTemplateRows:    []TrackSize{TrackPx(100)},
		Padding:             EdgeValues{Top: Px(10), Left: Px(10)},
	})
	a := e.AddNode(Style{})
	b := e.AddNode(Style{})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(220, 120)

	expectResult(t, e, a, "a", 10, 10, 100, 100)
	expectResult(t, e, b, "b", 110, 10, 100, 100)
}

// --- flex item margins ----------------------------------------------------

// Margins must be part of the space an item consumes. Previously they were
// only added to x/y and to the main-axis advance, so flex-grow distributed
// the container width as if the margins did not exist and the items overflowed.
func TestFlexItemMarginsReduceAvailableSpace(t *testing.T) {
	e := New()
	rootStyle := DefaultStyle()
	rootStyle.Display = DisplayFlex
	rootStyle.Width = Px(300)
	rootStyle.Height = Px(100)
	root := e.AddNode(rootStyle)

	margin := EdgeValues{Top: Px(20), Right: Px(20), Bottom: Px(20), Left: Px(20)}
	item := func() NodeID {
		s := DefaultStyle()
		s.FlexGrow = 1
		s.Margin = margin
		return e.AddNode(s)
	}
	a, b := item(), item()
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(300, 100)

	// 300 - (4 * 20) margins = 220, split evenly => 110px content each.
	// Cross stretch must also leave room for the vertical margins.
	expectResult(t, e, a, "first", 20, 20, 110, 60)
	expectResult(t, e, b, "second", 170, 20, 110, 60)

	ra, rb := e.GetResult(a), e.GetResult(b)
	if outer := rb.X + rb.Width + 20; !approx(outer, 300) {
		t.Errorf("items overflow the container: outer right edge %.1f, want 300", outer)
	}
	if outer := ra.Y + ra.Height + 20; !approx(outer, 100) {
		t.Errorf("items overflow the cross axis: outer bottom %.1f, want 100", outer)
	}
}

// Wrapping decisions must use the outer main size too.
func TestFlexWrapAccountsForMargins(t *testing.T) {
	e := New()
	rootStyle := DefaultStyle()
	rootStyle.Display = DisplayFlex
	rootStyle.FlexWrap = FlexWrapWrap
	rootStyle.Width = Px(200)
	rootStyle.Height = Px(200)
	root := e.AddNode(rootStyle)

	item := func() NodeID {
		s := DefaultStyle()
		s.Width = Px(90)
		s.Height = Px(30)
		s.Margin = EdgeValues{Top: Px(10), Right: Px(10), Bottom: Px(10), Left: Px(10)}
		return e.AddNode(s)
	}
	a, b := item(), item()
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(200, 200)

	// Each item is 90 + 10 + 10 = 110px outer, so two do not fit in 200px.
	ra, rb := e.GetResult(a), e.GetResult(b)
	if rb.Y <= ra.Y {
		t.Errorf("second item did not wrap despite margins: a.y=%.1f b.y=%.1f", ra.Y, rb.Y)
	}
}

// A single line still fills the container cross axis, but a margin'd item
// must be inset by its own cross margins rather than painted full height.
func TestFlexStretchLeavesRoomForCrossMargins(t *testing.T) {
	e := New()
	rootStyle := DefaultStyle()
	rootStyle.Display = DisplayFlex
	rootStyle.Width = Px(200)
	rootStyle.Height = Px(100)
	root := e.AddNode(rootStyle)

	s := DefaultStyle()
	s.FlexGrow = 1
	s.Margin = EdgeValues{Top: Px(10), Bottom: Px(10)}
	child := e.AddNode(s)
	e.SetChildren(root, []NodeID{child})
	e.AddRoot(root)
	e.Compute(200, 100)
	expectResult(t, e, child, "child", 0, 10, 200, 80)
}

// A percent height on a column flex item resolves against the container's
// inner height (the main axis), never its width (the cross axis). Non-square
// containers made the old crossSize resolution visibly wrong.
func TestFlexColumnPercentHeightUsesMainSize(t *testing.T) {
	e := New()
	root := e.AddNode(Style{
		Display: DisplayFlex, FlexDirection: FlexDirectionColumn,
		Width: Px(500), Height: Px(800),
	})
	a := e.AddNode(Style{Height: Pct(48), FlexGrow: 0, FlexShrink: 0})
	b := e.AddNode(Style{Height: Px(100), FlexGrow: 0, FlexShrink: 0})
	e.SetChildren(root, []NodeID{a, b})
	e.AddRoot(root)
	e.Compute(500, 800)

	expectResult(t, e, a, "percent height", 0, 0, 500, 384)
	expectResult(t, e, b, "fixed height", 0, 384, 500, 100)
}
