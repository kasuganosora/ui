package atlas

import (
	"testing"

	"github.com/kasuganosora/ui/font"
)

func TestDecodeSDFToCoverage(t *testing.T) {
	// A horizontal ramp: outside (0) -> boundary (128) -> inside (255).
	w, h := 9, 3
	data := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			data[y*w+x] = byte(x * 255 / (w - 1))
		}
	}
	out := decodeSDFToCoverage(data, w, h)
	if len(out) != len(data) {
		t.Fatalf("length = %d, want %d", len(out), len(data))
	}
	if out[0] != 0 {
		t.Errorf("far outside decoded to %d, want 0", out[0])
	}
	if out[w-1] != 255 {
		t.Errorf("far inside decoded to %d, want 255", out[w-1])
	}
	// 128 is the neutral outline and must land near half coverage.
	if mid := out[w/2]; mid < 90 || mid > 165 {
		t.Errorf("outline decoded to %d, want ~128", mid)
	}
	for x := 1; x < w; x++ {
		if out[x] < out[x-1] {
			t.Errorf("coverage is not monotonic at x=%d: %d < %d", x, out[x], out[x-1])
		}
	}
	// Pure function: repeated decoding of the same input is identical.
	again := decodeSDFToCoverage(data, w, h)
	for i := range out {
		if out[i] != again[i] {
			t.Fatal("SDF decode is not deterministic")
		}
	}
}

func sdfSquare(w, h int) []byte {
	data := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x >= 2 && x < w-2 && y >= 2 && y < h-2 {
				data[y*w+x] = 220 // inside
			} else {
				data[y*w+x] = 40 // outside
			}
		}
	}
	// Neutral outline value on the boundary row so AA has a real edge.
	for x := 2; x < w-2; x++ {
		data[2*w+x] = 128
	}
	return data
}

func TestAtlasSDFDecodesToCoverageOnInsert(t *testing.T) {
	a := New(Options{Width: 64, Height: 64, SDF: true})
	if !a.SDF() {
		t.Fatal("atlas should report SDF mode")
	}
	w, h := 10, 10
	bm := font.GlyphBitmap{Width: w, Height: h, Data: sdfSquare(w, h), SDF: true}
	key := MakeKey(1, 2, 16)
	e := a.Insert(key, bm, font.GlyphMetrics{})
	if e == nil {
		t.Fatal("SDF glyph was rejected by an SDF atlas")
	}
	px := func(x, y int) byte { return a.pixels[(e.Region.Y+y)*a.width+e.Region.X+x] }
	if got := px(5, 5); got != 255 {
		t.Errorf("inside coverage = %d, want 255", got)
	}
	if got := px(0, 0); got != 0 {
		t.Errorf("outside coverage = %d, want 0", got)
	}
	if got := px(5, 2); got < 60 || got > 195 {
		t.Errorf("outline coverage = %d, want an AA transition", got)
	}
	if a.FormatMismatches() != 0 {
		t.Errorf("unexpected format mismatches: %d", a.FormatMismatches())
	}
	// Insert is idempotent: a cached key must not re-decode or repack.
	before := append([]byte(nil), a.pixels...)
	if again := a.Insert(key, bm, font.GlyphMetrics{}); again != e {
		t.Error("cached glyph returned a different entry")
	}
	for i := range before {
		if before[i] != a.pixels[i] {
			t.Fatal("repeated Insert mutated the atlas pixels")
		}
	}
}

func TestAtlasRejectsFormatMismatch(t *testing.T) {
	w, h := 6, 6
	bm := font.GlyphBitmap{Width: w, Height: h, Data: sdfSquare(w, h), SDF: true}
	coverage := font.GlyphBitmap{Width: w, Height: h, Data: sdfSquare(w, h), SDF: false}

	sdfAtlas := New(Options{Width: 64, Height: 64, SDF: true})
	if got := sdfAtlas.Insert(MakeKey(1, 1, 12), coverage, font.GlyphMetrics{}); got != nil {
		t.Error("coverage bitmap was accepted by an SDF atlas")
	}
	grayAtlas := New(Options{Width: 64, Height: 64})
	if got := grayAtlas.Insert(MakeKey(1, 1, 12), bm, font.GlyphMetrics{}); got != nil {
		t.Error("SDF bitmap was accepted by a coverage atlas")
	}
	if sdfAtlas.FormatMismatches() != 1 || grayAtlas.FormatMismatches() != 1 {
		t.Errorf("mismatch counters = %d / %d, want 1 / 1",
			sdfAtlas.FormatMismatches(), grayAtlas.FormatMismatches())
	}
	// Color emoji atlases stay RGBA coverage regardless of the glyph format.
	colorAtlas := New(Options{Width: 64, Height: 64, Color: true})
	rgba := make([]byte, w*h*4)
	colorBM := font.GlyphBitmap{Width: w, Height: h, Data: rgba, Color: true}
	if got := colorAtlas.Insert(MakeKey(1, 1, 12), colorBM, font.GlyphMetrics{}); got == nil {
		t.Error("color glyph was rejected")
	}
	if colorAtlas.FormatMismatches() != 0 {
		t.Error("color atlas reported a format mismatch")
	}
}
