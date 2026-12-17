package widget

import (
	"testing"

	uimath "github.com/kasuganosora/ui/math"
)

func TestInputFillColorOverride(t *testing.T) {
	tree := newTestTree()
	inp := NewInput(tree, DefaultConfig())
	if inp.FillColor() != nil {
		t.Fatal("a fresh input must use Config.BgColor")
	}
	want := uimath.ColorHex("#17212B")
	inp.SetFillColor(want)
	got := inp.FillColor()
	if got == nil || *got != want {
		t.Fatalf("FillColor = %+v, want %+v", got, want)
	}
	inp.SetFillColor(uimath.ColorHex("#242F3D"))
	if *inp.FillColor() == want {
		t.Error("SetFillColor did not replace the previous override")
	}
}
