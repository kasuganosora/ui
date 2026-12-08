//go:build darwin

package metal

import (
	"image"
	"strings"
	"testing"
)

// Off-screen screenshot tests call CreateBackend directly, so readback must
// stay on by default; NewApp turns it off explicitly for real applications.
func TestFrameCaptureToggle(t *testing.T) {
	b := New()
	if !b.FrameCaptureEnabled() {
		t.Fatal("new backend must keep frame capture enabled for screenshot tests")
	}
	b.readbackMu.Lock()
	b.lastFrame = image.NewRGBA(image.Rect(0, 0, 1, 1))
	b.readbackMu.Unlock()

	b.SetFrameCapture(false)
	if b.FrameCaptureEnabled() {
		t.Error("SetFrameCapture(false) did not disable readback")
	}
	b.readbackMu.RLock()
	stale := b.lastFrame
	b.readbackMu.RUnlock()
	if stale != nil {
		t.Error("disabling capture left a stale frame that ReadPixels could return")
	}
	if _, err := b.ReadPixels(); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("ReadPixels must explain why it fails, got %v", err)
	}

	b.SetFrameCapture(true)
	if !b.FrameCaptureEnabled() {
		t.Error("SetFrameCapture(true) did not restore readback")
	}
}
