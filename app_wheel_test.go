package ui

import (
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
)

// App.handleEvent used to consume every wheel tick through Content's built-in
// scroller, so a widget with its own MouseWheel handler never saw the event
// in an HTML document. wheelTargetOwnsHandler is the gate that fixes it.
func TestWheelTargetOwnsHandler(t *testing.T) {
	tree := core.NewTree()
	app := &App{tree: tree}

	parent := tree.CreateElement(core.TypeCustom)
	child := tree.CreateElement(core.TypeDiv)
	tree.AppendChild(parent, child)

	if app.wheelTargetOwnsHandler(core.InvalidElementID) {
		t.Error("an invalid hit must not claim the wheel")
	}
	if app.wheelTargetOwnsHandler(child) {
		t.Error("a plain element must fall through to the HTML scrollers")
	}

	tree.AddHandler(parent, event.MouseWheel, func(*event.Event) {})
	if !app.wheelTargetOwnsHandler(parent) {
		t.Error("a direct handler was not detected")
	}
	if !app.wheelTargetOwnsHandler(child) {
		t.Error("a handler on an ancestor was not detected; the pointer normally lands on a child")
	}
}
