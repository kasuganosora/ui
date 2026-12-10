package widget

import (
	"strings"
	"testing"
)

// Hosts should read the shared spacing scale instead of defining a parallel
// one; these are the AppKit/Proxyman density values the widget set uses.
func TestSpacingScaleAndControlLadder(t *testing.T) {
	want := []float32{4, 8, 12, 16, 20, 24, 32}
	got := []float32{Space1, Space2, Space3, Space4, Space5, Space6, Space8}
	for i := range want {
		if got[i] != want[i] || !OnGrid(got[i]) {
			t.Errorf("space%d = %.0f, want %.0f on the grid", i+1, got[i], want[i])
		}
	}
	if ControlSmall != 20 || ControlRegular != 24 || ControlLarge != 28 || ControlXL != 36 {
		t.Error("control height ladder drifted from the macOS hit-target steps")
	}
	if OnGrid(15) || !OnGrid(CompactRowHeight(DefaultConfig(), 12)) {
		t.Error("grid check disagrees with the library's compact row token")
	}
}

func TestTrackingForIsTheSharedPolicy(t *testing.T) {
	cfg := DefaultConfig()
	for _, size := range []float32{7, 7.5, 10, 12, 14, 24, 72} {
		if cfg.Tracking(size) != TrackingFor(size) {
			t.Errorf("Config.Tracking(%g) drifted from TrackingFor", size)
		}
	}
	if TrackingFor(7.5) <= 0 || TrackingFor(14) != 0 || TrackingFor(72) >= 0 {
		t.Error("tracking policy no longer opens captions / tightens headings")
	}
}

// A caption drawn through emitText gets tracking per glyph. FitText must
// budget that width and leave exactly one ellipsis, not a rune-count guess.
func TestFitTextAndFitFieldsUseDrawnWidth(t *testing.T) {
	cfg := DefaultConfig()
	probe := &tableTextProbe{}
	cfg.TextRenderer = probe
	long := strings.Repeat("w", 60)
	budget := MeasuredWidth(cfg, "www", 7.5) + 4
	fitted := FitText(cfg, long, budget, 7.5)
	if fitted == long || !strings.HasSuffix(fitted, "…") || len(fitted) >= len(long) {
		t.Fatalf("FitText did not truncate: %q", fitted)
	}
	if w := MeasuredWidth(cfg, fitted, 7.5); w > budget {
		t.Errorf("fitted caption needs %.1fpt, budget %.1fpt", w, budget)
	}
	if FitText(cfg, "ok", budget, 7.5) != "ok" {
		t.Error("a caption that fits was modified")
	}
	parts := []string{"first", "second", "third", "fourth"}
	fields := FitFields(cfg, parts, " · ", budget, 7.5)
	if strings.HasSuffix(fields, " · ") || fields == strings.Join(parts, " · ") {
		t.Errorf("FitFields left a dangling separator or nothing dropped: %q", fields)
	}
	if w := MeasuredWidth(cfg, fields, 7.5); w > budget {
		t.Errorf("fitted fields need %.1fpt, budget %.1fpt", w, budget)
	}
	if FitFields(cfg, nil, " · ", budget, 7.5) != "" {
		t.Error("empty field list should stay empty")
	}
}

// ColumnBounds is the public geometry source. Hidden columns must not shift
// their neighbours, and the inset must be added outside the content width.
func TestTableColumnBoundsArePublicGeometry(t *testing.T) {
	_, tb, _, _ := denseTable(t)
	tb.SetGutterWidth(30)
	if b := tb.ColumnBounds(0); b.X != 30 || b.Width != 34 || b.Y != 0 || b.Height != 200 {
		t.Errorf("plain column bounds %+v", b)
	}
	if b := tb.ColumnBounds(1); b.X != 64 || b.Width != 278 {
		t.Errorf("auto column bounds %+v", b)
	}
	if b := tb.ColumnBounds(-1); !b.IsEmpty() {
		t.Errorf("out-of-range column should be empty, got %+v", b)
	}
	tb.SetCellInset(8)
	if b := tb.ColumnBounds(0); b.X != 30 || b.Width != 50 {
		t.Errorf("inset-compensated column %+v", b)
	}
	if b := tb.ColumnBounds(2); b.X != 326 || b.Width != 74 {
		t.Errorf("second fixed column %+v", b)
	}
	tb.SetColumnVisible(0, false)
	if b := tb.ColumnBounds(0); b.Width != 0 || !b.IsEmpty() {
		t.Errorf("hidden column %+v", b)
	}
	if b := tb.ColumnBounds(1); b.X != 30 {
		t.Errorf("hidden column shifted its neighbour: %+v", b)
	}
}
