package ttf

import "testing"

func TestCoverageToSDF(t *testing.T) {
	const w, h = 15, 15
	coverage := make([]byte, w*h)
	for y := 4; y < 11; y++ {
		for x := 4; x < 11; x++ {
			coverage[y*w+x] = 255
		}
	}
	sdf := coverageToSDF(coverage, w, h)
	if len(sdf) != w*h {
		t.Fatalf("sdf length = %d, want %d", len(sdf), w*h)
	}
	at := func(x, y int) int { return int(sdf[y*w+x]) }
	if got := at(7, 7); got <= 128 {
		t.Errorf("glyph centre = %d, want > 128 (inside)", got)
	}
	if got := at(0, 0); got >= 128 {
		t.Errorf("far outside = %d, want < 128", got)
	}
	// Just inside / just outside the outline bracket the neutral value.
	if got := at(5, 7); got <= 128 {
		t.Errorf("inside edge = %d, want > 128", got)
	}
	if got := at(3, 7); got >= 128 {
		t.Errorf("outside edge = %d, want < 128", got)
	}
	// Signed distance grows towards the glyph centre and falls off outside it.
	for x := 1; x < 6; x++ {
		if at(x, 7) > at(x+1, 7) {
			t.Errorf("outside distance not monotonic at x=%d", x)
		}
	}
	for x := 4; x < 7; x++ {
		if at(x, 7) > at(x+1, 7) {
			t.Errorf("inside distance not monotonic towards centre at x=%d", x)
		}
	}
	for x := 7; x < 10; x++ {
		if at(x, 7) < at(x+1, 7) {
			t.Errorf("inside distance not monotonic away from centre at x=%d", x)
		}
	}
	// The outline must fall between pixel centres: values in the half-pixel
	// band around 128 are what let atlas.decodeSDFToCoverage produce AA
	// greys instead of quantizing straight to 0/255.
	nearOutline := 0
	for _, v := range sdf {
		if v >= 120 && v <= 136 {
			nearOutline++
		}
	}
	if nearOutline == 0 {
		t.Error("no SDF values near the 0.5 outline (missing half-pixel offset)")
	}
	again := coverageToSDF(coverage, w, h)
	for i := range sdf {
		if sdf[i] != again[i] {
			t.Fatal("SDF encoding is not deterministic")
		}
	}
}

func TestCoverageToSDFHandlesEmptyInput(t *testing.T) {
	if got := coverageToSDF(nil, 4, 4); got != nil {
		t.Errorf("nil coverage produced %d bytes", len(got))
	}
	if got := coverageToSDF([]byte{255}, 0, 0); got != nil {
		t.Errorf("zero-sized bitmap produced %d bytes", len(got))
	}
	// All-inside and all-outside masks must not divide by zero or overflow.
	for _, fill := range []byte{0, 255} {
		mask := make([]byte, 16)
		for i := range mask {
			mask[i] = fill
		}
		if got := coverageToSDF(mask, 4, 4); len(got) != 16 {
			t.Errorf("uniform mask produced %d bytes", len(got))
		}
	}
}
