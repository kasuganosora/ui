//go:build darwin

package darwin

import (
	"fmt"
	"runtime"
	"testing"
)

// The App.Run loop drains a nested NSAutoreleasePool every iteration. Anything
// nsString returns must therefore be owned (+1) by the caller, not merely
// autoreleased, or it becomes a dangling pointer as soon as the loop iterates.

func TestNSStringIsOwned(t *testing.T) {
	skipIfNotDarwin(t)
	ensureFoundation()

	retainCount := objcSelector("retainCount")
	for _, want := range []string{
		"ownership-probe-unique-value-4821",
		"",
		"中文 / emoji ✓",
	} {
		t.Run(fmt.Sprintf("%q", want), func(t *testing.T) {
			ns := nsString(want)
			if ns == 0 {
				t.Fatal("nsString returned nil")
			}
			defer msgSend(ns, selRelease)
			if rc := msgSend(ns, retainCount); rc < 2 {
				t.Fatalf("nsString must return an owned NSString (+1 on top of the autorelease), retainCount=%d", rc)
			}
			if got := goString(ns); got != want {
				t.Fatalf("round trip = %q, want %q", got, want)
			}
		})
	}
}

func TestNSStringSurvivesAutoreleasePoolDrain(t *testing.T) {
	skipIfNotDarwin(t)
	ensureFoundation()

	p := &Platform{}
	drain := p.PushAutoreleasePool()
	want := "ownership-probe-across-pool-drain-7391"
	ns := nsString(want)
	if ns == 0 {
		drain()
		t.Fatal("nsString returned nil")
	}
	drain()

	// Churn the allocator so a dangling pointer cannot accidentally still read
	// the original bytes.
	for i := 0; i < 128; i++ {
		noise := nsString(fmt.Sprintf("noise-%d-noise-%d-noise", i, i*i))
		msgSend(noise, selRelease)
	}

	if got := goString(ns); got != want {
		t.Fatalf("NSString after pool drain = %q, want %q (object was autoreleased)", got, want)
	}
	msgSend(ns, selRelease)
}

func TestClipboardRoundTripAcrossAutoreleasePoolDrain(t *testing.T) {
	skipIfNotDarwin(t)
	ensureFoundation()
	// AppKit pasteboard access must happen on a thread with a Cocoa run-loop
	// state; pin this goroutine so the pool and pasteboard share one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	p := &Platform{}
	p.pasteboard = msgSend(id(classNSPasteboard), selGeneralPasteboard)
	if p.pasteboard == 0 {
		t.Skip("general pasteboard unavailable")
	}
	original := p.GetClipboardText()
	defer p.SetClipboardText(original)

	want := "curl -X GET 'http://example.test/api' -H 'Accept: application/json'"
	drain := p.PushAutoreleasePool()
	p.SetClipboardText(want)
	drain()

	// Read back after the pool drain, exactly as the next Run-loop iteration would.
	if got := p.GetClipboardText(); got != want {
		t.Fatalf("clipboard after pool drain = %q, want %q", got, want)
	}
}

func TestClipboardAcrossManyRunLoopIterations(t *testing.T) {
	skipIfNotDarwin(t)
	ensureFoundation()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	p := &Platform{}
	p.pasteboard = msgSend(id(classNSPasteboard), selGeneralPasteboard)
	if p.pasteboard == 0 {
		t.Skip("general pasteboard unavailable")
	}
	original := p.GetClipboardText()
	defer p.SetClipboardText(original)

	// Mirror App.Run: push a pool, run the iteration, drain, repeat.
	for i := 0; i < 60; i++ {
		drain := p.PushAutoreleasePool()
		want := fmt.Sprintf("curl -X GET 'http://example.test/api/%d'", i)
		p.SetClipboardText(want)
		for j := 0; j < 8; j++ {
			noise := nsString(fmt.Sprintf("iteration-%d-noise-%d", i, j))
			msgSend(noise, selRelease)
		}
		drain()
		if got := p.GetClipboardText(); got != want {
			t.Fatalf("iteration %d: clipboard = %q, want %q", i, got, want)
		}
	}
}
