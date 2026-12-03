package widget

import (
	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// TreeNode represents a node in the tree.
type TreeNode struct {
	Key      string
	Label    string
	Children []*TreeNode
	Expanded bool
	Selected bool
	Icon     string
	Data     interface{}
	Checked  bool
	Lazy     func(*TreeNode)
}

// Tree is an expandable tree view widget.
type Tree struct {
	Base
	roots      []*TreeNode
	indent     float32
	itemHeight float32
	onSelect   func(node *TreeNode)
	onExpand   func(node *TreeNode)
	cursor     int
	selected   string
	dragKey    string

	// Optional multi-selection. When disabled the tree keeps its original
	// single-selection behaviour; when enabled, Ctrl toggles and Shift
	// extends from an anchor, and every change is reported to the host.
	multiSelect       bool
	selectedKeys      map[string]bool
	anchorKey         string
	onSelectionChange func([]string)
}

func NewTree(tree *core.Tree, cfg *Config) *Tree {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	tr := &Tree{
		Base:         NewBase(tree, core.TypeCustom, cfg),
		indent:       20,
		itemHeight:   32,
		cursor:       -1,
		selectedKeys: make(map[string]bool),
	}
	// A custom key handler (instead of bindArrows) exposes the modifiers
	// needed for Shift-range selection; the key set stays the same.
	tree.SetFocusable(tr.id, true)
	tree.AddHandler(tr.id, event.KeyDown, func(e *event.Event) {
		if e.Phase == event.PhaseCapture || e.Key == event.KeyEscape {
			return
		}
		switch e.Key {
		case event.KeyArrowLeft, event.KeyArrowRight, event.KeyArrowUp, event.KeyArrowDown,
			event.KeyEnter, event.KeySpace, event.KeyHome, event.KeyEnd:
			if tr.onKey(e.Key, e.Modifiers) {
				e.StopPropagation()
			}
		case event.KeyA:
			if tr.multiSelect && (e.Modifiers.Ctrl || e.Modifiers.Super) {
				tr.SelectAll()
				e.StopPropagation()
			}
		}
	})
	tree.AddHandler(tr.id, event.MouseDown, func(e *event.Event) {
		if e.Button != event.MouseButtonLeft {
			return
		}
		if n := tr.nodeAt(e.GlobalY); n != nil {
			tr.dragKey = n.Key
		}
	})
	tree.AddHandler(tr.id, event.MouseUp, func(e *event.Event) {
		if e.Button != event.MouseButtonLeft {
			return
		}
		if tr.dragKey == "" {
			return
		}
		target := tr.nodeAt(e.GlobalY)
		if target != nil && target.Key != tr.dragKey {
			tr.reorder(tr.dragKey, target.Key)
		}
		tr.dragKey = ""
	})
	// Selection and expansion were keyboard-only. A tree the user cannot click
	// is not usable as a navigation surface; keep the same selected/cursor
	// state the arrow keys maintain so both input paths agree.
	tree.AddHandler(tr.id, event.MouseClick, func(e *event.Event) {
		if !targetPhase(e) || e.Button != event.MouseButtonLeft {
			return
		}
		n := tr.nodeAt(e.GlobalY)
		if n == nil {
			return
		}
		b := tr.Bounds()
		if e.GlobalX < b.X || e.GlobalX > b.X+b.Width {
			return
		}
		depth := nodeDepth(tr.roots, n, 0)
		if len(n.Children) > 0 && e.GlobalX < b.X+float32(depth)*tr.indent+20 {
			n.Expanded = !n.Expanded
			if n.Expanded && tr.onExpand != nil {
				tr.onExpand(n)
			}
			tr.tree.MarkDirty(tr.id)
			return
		}
		tr.pickNode(n, e.Modifiers)
	})
	return tr
}

// pickNode applies the mouse selection policy. Single-select mode is the
// original behaviour; multi-select adds Ctrl toggle and Shift range.
func (t *Tree) pickNode(n *TreeNode, mods event.Modifiers) {
	if !t.multiSelect {
		t.selectNode(n)
		return
	}
	mods.Ctrl = mods.Ctrl || mods.Super
	flat := t.flat()
	idx := -1
	for i, x := range flat {
		if x.Key == n.Key {
			idx = i
			break
		}
	}
	switch {
	case mods.Ctrl:
		next := make(map[string]bool, len(t.selectedKeys))
		for k := range t.selectedKeys {
			next[k] = true
		}
		if next[n.Key] {
			delete(next, n.Key)
		} else {
			next[n.Key] = true
		}
		t.anchorKey = n.Key
		t.applyKeys(next, n.Key)
	case mods.Shift && t.anchorKey != "":
		anchor := -1
		for i, x := range flat {
			if x.Key == t.anchorKey {
				anchor = i
				break
			}
		}
		if anchor < 0 || idx < 0 {
			t.applyKeys(map[string]bool{n.Key: true}, n.Key)
			break
		}
		lo, hi := anchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		next := make(map[string]bool)
		for i := lo; i <= hi; i++ {
			next[flat[i].Key] = true
		}
		t.applyKeys(next, flat[hi].Key)
	default:
		t.anchorKey = n.Key
		t.applyKeys(map[string]bool{n.Key: true}, n.Key)
	}
	t.cursor = idx
	t.tree.MarkDirty(t.id)
	if t.onSelect != nil {
		t.onSelect(n)
	}
}

// applyKeys writes a multi-selection to the node flags and notifies the host.
func (t *Tree) applyKeys(keys map[string]bool, primary string) {
	t.selectedKeys = make(map[string]bool, len(keys))
	for k, v := range keys {
		if v {
			t.selectedKeys[k] = true
		}
	}
	for _, n := range t.allNodes() {
		n.Selected = t.selectedKeys[n.Key]
	}
	t.selected = primary
	if primary == "" {
		t.selected = ""
		for _, n := range t.flat() {
			if t.selectedKeys[n.Key] {
				t.selected = n.Key
				break
			}
		}
	}
	t.tree.MarkDirty(t.id)
	if t.onSelectionChange != nil {
		t.onSelectionChange(t.SelectedKeys())
	}
}

func nodeDepth(nodes []*TreeNode, target *TreeNode, depth int) int {
	for _, n := range nodes {
		if n == target {
			return depth
		}
		if d := nodeDepth(n.Children, target, depth+1); d >= 0 {
			return d
		}
	}
	return -1
}

func (t *Tree) selectNode(n *TreeNode) {
	flat := t.flat()
	for i, x := range flat {
		x.Selected = false
		if x.Key == n.Key {
			t.cursor = i
		}
	}
	t.selected = n.Key
	n.Selected = true
	// Keep SelectedKeys() truthful in single-select mode too.
	t.selectedKeys = map[string]bool{n.Key: true}
	t.anchorKey = n.Key
	t.tree.MarkDirty(t.id)
	if t.onSelect != nil {
		t.onSelect(n)
	}
	if t.onSelectionChange != nil {
		t.onSelectionChange([]string{n.Key})
	}
}

func (t *Tree) nodeAt(y float32) *TreeNode {
	nodes := t.flat()
	if len(nodes) == 0 || t.itemHeight <= 0 {
		return nil
	}
	i := int((y - t.Bounds().Y) / t.itemHeight)
	if i < 0 || i >= len(nodes) {
		return nil
	}
	return nodes[i]
}

func (t *Tree) reorder(from, to string) {
	nodes := t.flat()
	var a, b *TreeNode
	for _, n := range nodes {
		if n.Key == from {
			a = n
		}
		if n.Key == to {
			b = n
		}
	}
	if a == nil || b == nil {
		return
	}
	// Reorder among roots when both are roots. Otherwise swap within the same parent slice.
	if t.swapIn(t.roots, a, b) {
		return
	}
}

func (t *Tree) swapIn(nodes []*TreeNode, a, b *TreeNode) bool {
	ia, ib := -1, -1
	for i, n := range nodes {
		if n == a {
			ia = i
		}
		if n == b {
			ib = i
		}
	}
	if ia >= 0 && ib >= 0 {
		nodes[ia], nodes[ib] = nodes[ib], nodes[ia]
		return true
	}
	for _, n := range nodes {
		if t.swapIn(n.Children, a, b) {
			return true
		}
	}
	return false
}

func (t *Tree) SelectedKey() string { return t.selected }

// allNodes walks the whole tree, including collapsed branches, so a
// selection can survive collapsing a parent without losing its keys.
func (t *Tree) allNodes() []*TreeNode {
	var out []*TreeNode
	var walk func([]*TreeNode)
	walk = func(nodes []*TreeNode) {
		for _, n := range nodes {
			out = append(out, n)
			walk(n.Children)
		}
	}
	walk(t.roots)
	return out
}

func (t *Tree) flat() []*TreeNode {
	var out []*TreeNode
	var walk func([]*TreeNode)
	walk = func(nodes []*TreeNode) {
		for _, n := range nodes {
			out = append(out, n)
			if n.Expanded {
				walk(n.Children)
			}
		}
	}
	walk(t.roots)
	return out
}

func (t *Tree) onKey(k event.Key, mods event.Modifiers) bool {
	nodes := t.flat()
	if len(nodes) == 0 {
		return true
	}
	ctrl := mods.Ctrl || mods.Super
	switch k {
	case event.KeyArrowDown, event.KeyArrowUp, event.KeyHome, event.KeyEnd:
		switch k {
		case event.KeyArrowDown:
			t.cursor++
		case event.KeyArrowUp:
			if t.cursor < 0 {
				t.cursor = 0
			} else if t.cursor > 0 {
				t.cursor--
			}
		case event.KeyHome:
			t.cursor = 0
		case event.KeyEnd:
			t.cursor = len(nodes) - 1
		}
		if t.cursor < 0 {
			t.cursor = 0
		}
		if t.cursor >= len(nodes) {
			t.cursor = len(nodes) - 1
		}
		if t.multiSelect && !ctrl {
			cur := nodes[t.cursor]
			if mods.Shift && t.anchorKey != "" {
				anchor := -1
				for i, n := range nodes {
					if n.Key == t.anchorKey {
						anchor = i
						break
					}
				}
				if anchor >= 0 {
					lo, hi := anchor, t.cursor
					if lo > hi {
						lo, hi = hi, lo
					}
					next := make(map[string]bool)
					for i := lo; i <= hi; i++ {
						next[nodes[i].Key] = true
					}
					t.applyKeys(next, cur.Key)
					break
				}
			}
			t.anchorKey = cur.Key
			t.applyKeys(map[string]bool{cur.Key: true}, cur.Key)
			if t.onSelect != nil {
				t.onSelect(cur)
			}
		}
	case event.KeyEnter:
		if t.cursor < 0 {
			t.cursor = 0
		}
		if t.cursor < len(nodes) {
			cur := nodes[t.cursor]
			if t.multiSelect && ctrl {
				next := make(map[string]bool, len(t.selectedKeys))
				for key := range t.selectedKeys {
					next[key] = true
				}
				if next[cur.Key] {
					delete(next, cur.Key)
				} else {
					next[cur.Key] = true
				}
				t.anchorKey = cur.Key
				t.applyKeys(next, cur.Key)
			} else if t.multiSelect {
				t.anchorKey = cur.Key
				t.applyKeys(map[string]bool{cur.Key: true}, cur.Key)
			} else {
				for _, n := range t.allNodes() {
					n.Selected = false
				}
				t.selected = cur.Key
				cur.Selected = true
			}
			if t.onSelect != nil {
				t.onSelect(cur)
			}
		}
	case event.KeyArrowRight:
		if t.cursor >= 0 && t.cursor < len(nodes) {
			n := nodes[t.cursor]
			if len(n.Children) == 0 && n.Lazy != nil {
				n.Lazy(n)
			}
			n.Expanded = true
			if t.onExpand != nil {
				t.onExpand(n)
			}
		}
	case event.KeyArrowLeft:
		if t.cursor >= 0 && t.cursor < len(nodes) {
			nodes[t.cursor].Expanded = false
		}
	case event.KeySpace:
		if t.cursor >= 0 && t.cursor < len(nodes) {
			nodes[t.cursor].Checked = !nodes[t.cursor].Checked
		}
	}
	t.tree.MarkDirty(t.id)
	return true
}

func (t *Tree) Roots() []*TreeNode          { return append([]*TreeNode(nil), t.roots...) }
func (t *Tree) SetIndent(i float32)         { t.indent = i }
func (t *Tree) SetItemHeight(h float32)     { t.itemHeight = h }
func (t *Tree) OnSelect(fn func(*TreeNode)) { t.onSelect = fn }
func (t *Tree) OnExpand(fn func(*TreeNode)) { t.onExpand = fn }

// SetMultiSelect enables Ctrl/Shift selection. Disabling it collapses the
// selection back to the primary key so the widget returns to its original
// single-selection contract.
func (t *Tree) SetMultiSelect(v bool) {
	if t.multiSelect == v {
		return
	}
	t.multiSelect = v
	if !v && len(t.selectedKeys) > 1 {
		t.applyKeys(map[string]bool{t.selected: true}, t.selected)
	}
}

func (t *Tree) MultiSelect() bool { return t.multiSelect }

// OnSelectionChange reports the selected keys in document order after every
// change made through the widget.
func (t *Tree) OnSelectionChange(fn func([]string)) { t.onSelectionChange = fn }

// SelectedKeys returns the selected keys in document order.
func (t *Tree) SelectedKeys() []string {
	if len(t.selectedKeys) == 0 {
		return nil
	}
	out := make([]string, 0, len(t.selectedKeys))
	for _, n := range t.allNodes() {
		if t.selectedKeys[n.Key] {
			out = append(out, n.Key)
		}
	}
	return out
}

// SetSelectedKeys replaces the selection. Unknown keys are ignored.
func (t *Tree) SetSelectedKeys(keys []string) {
	valid := make(map[string]bool, len(t.allNodes()))
	for _, n := range t.allNodes() {
		valid[n.Key] = true
	}
	next := make(map[string]bool, len(keys))
	primary := ""
	for _, k := range keys {
		if valid[k] && !next[k] {
			next[k] = true
			primary = k
		}
	}
	if primary == "" {
		t.anchorKey = ""
	} else {
		t.anchorKey = primary
	}
	t.applyKeys(next, primary)
}

// ClearSelection removes every selected node.
func (t *Tree) ClearSelection() {
	t.anchorKey = ""
	t.applyKeys(nil, "")
}

// SelectAll selects every node, including collapsed branches.
func (t *Tree) SelectAll() {
	next := make(map[string]bool)
	primary := ""
	for _, n := range t.allNodes() {
		next[n.Key] = true
		primary = n.Key
	}
	t.applyKeys(next, primary)
}

func (t *Tree) SetRoots(roots []*TreeNode) {
	// Detach the slice: drag-reorder swaps in place, and a host holding
	// the original slice must not see its own data mutated.
	t.roots = append([]*TreeNode(nil), roots...)
	for _, n := range t.allNodes() {
		n.Selected = t.selectedKeys[n.Key]
	}
	t.tree.MarkDirty(t.id)
}

func (t *Tree) AddRoot(node *TreeNode) {
	t.roots = append(t.roots, node)
	node.Selected = t.selectedKeys[node.Key]
	t.tree.MarkDirty(t.id)
}

// FindNode searches for a node by key.
func (t *Tree) FindNode(key string) *TreeNode {
	for _, root := range t.roots {
		if n := findNodeRecursive(root, key); n != nil {
			return n
		}
	}
	return nil
}

func findNodeRecursive(node *TreeNode, key string) *TreeNode {
	if node.Key == key {
		return node
	}
	for _, child := range node.Children {
		if n := findNodeRecursive(child, key); n != nil {
			return n
		}
	}
	return nil
}

// ExpandAll expands all nodes.
func (t *Tree) ExpandAll() {
	for _, root := range t.roots {
		expandAllRecursive(root)
	}
	t.tree.MarkDirty(t.id)
}

func expandAllRecursive(node *TreeNode) {
	node.Expanded = true
	for _, child := range node.Children {
		expandAllRecursive(child)
	}
}

// CollapseAll collapses all nodes.
func (t *Tree) CollapseAll() {
	for _, root := range t.roots {
		collapseAllRecursive(root)
	}
	t.tree.MarkDirty(t.id)
}

func collapseAllRecursive(node *TreeNode) {
	node.Expanded = false
	for _, child := range node.Children {
		collapseAllRecursive(child)
	}
}

func (t *Tree) Draw(buf *render.CommandBuffer) {
	bounds := t.Bounds()
	if bounds.IsEmpty() {
		return
	}
	y := bounds.Y
	for _, root := range t.roots {
		y = t.drawNode(buf, root, bounds.X, y, 0, bounds)
	}
}

func (t *Tree) drawNode(buf *render.CommandBuffer, node *TreeNode, x, y float32, depth int, bounds uimath.Rect) float32 {
	if y+t.itemHeight > bounds.Y+bounds.Height {
		return y
	}
	cfg := t.config
	indent := x + float32(depth)*t.indent

	// Selection highlight follows the theme instead of a hardcoded blue.
	if node.Selected {
		buf.DrawRect(render.RectCmd{
			Bounds:    uimath.NewRect(bounds.X, y, bounds.Width, t.itemHeight),
			FillColor: cfg.PrimaryColor.WithAlpha(0.12),
		}, 1, 1)
	}

	// Expand/collapse indicator
	if len(node.Children) > 0 {
		arrowX := indent + 4
		arrowY := y + t.itemHeight/2
		arrowSize := float32(6)
		if node.Expanded {
			// Down arrow (V shape as horizontal line)
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(arrowX, arrowY-1, arrowSize, 2),
				FillColor: cfg.TextColor,
			}, 2, 0.6)
		} else {
			// Right arrow (> shape as vertical line)
			buf.DrawRect(render.RectCmd{
				Bounds:    uimath.NewRect(arrowX+2, arrowY-arrowSize/2, 2, arrowSize),
				FillColor: cfg.TextColor,
			}, 2, 0.6)
		}
	}

	// Label
	textX := indent + 20
	if cfg.TextRenderer != nil {
		lh := cfg.TextRenderer.LineHeight(cfg.FontSize)
		cfg.TextRenderer.DrawText(buf, node.Label, textX, y+(t.itemHeight-lh)/2, cfg.FontSize, bounds.Width-(textX-bounds.X)-cfg.SpaceSM, cfg.TextColor, 1)
	}

	y += t.itemHeight

	// Children
	if node.Expanded {
		for _, child := range node.Children {
			y = t.drawNode(buf, child, x, y, depth+1, bounds)
		}
	}
	return y
}
