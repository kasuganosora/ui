package widget

import (
	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/event"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
)

// ContextMenuItem represents a single menu item.
type ContextMenuItem struct {
	Label    string
	Icon     string
	Disabled bool
	Divider  bool
	OnClick  func()
}

// ContextMenu is a right-click context menu.
type ContextMenu struct {
	motion OverlayMotion
	Base
	items     []ContextMenuItem
	visible   bool
	x, y      float32
	width     float32
	highlight int
	itemH     float32 // 0 = menuItemH; dense hosts can use a 20–24pt rhythm
}

func NewContextMenu(tree *core.Tree, cfg *Config) *ContextMenu {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	cm := &ContextMenu{
		Base:  NewBase(tree, core.TypeCustom, cfg),
		width: 180,
	}
	// The menu paints at cm.x/cm.y rather than at its own layout bounds, so
	// without these handlers it was keyboard-only: right-clicking a row opened
	// a menu that could not actually be clicked. Keep the element bounds in
	// sync with the painted surface and route pointer events to itemAt().
	tree.AddHandler(cm.id, event.MouseMove, func(e *event.Event) {
		if !cm.visible {
			return
		}
		i := cm.itemAt(e.GlobalX, e.GlobalY)
		if i != cm.highlight {
			cm.highlight = i
			cm.tree.MarkDirty(cm.id)
		}
	})
	tree.AddHandler(cm.id, event.MouseClick, func(e *event.Event) {
		if !cm.visible || e.Button != event.MouseButtonLeft {
			return
		}
		if i := cm.itemAt(e.GlobalX, e.GlobalY); i >= 0 {
			cm.activate(i)
			e.StopPropagation()
		}
	})
	// Dismiss on a press outside the painted menu. This lives on the root in
	// the capture phase so it runs before whatever widget was hit; without it
	// a menu opened by right-click stays on screen forever unless an item is
	// activated or Escape is pressed. A right-click elsewhere also passes
	// through here first, then re-opens the menu at the new position.
	tree.AddHandler(tree.Root(), event.MouseDown, func(e *event.Event) {
		if !cm.visible {
			return
		}
		r := cm.MenuRect()
		if e.GlobalX >= r.X && e.GlobalX <= r.X+r.Width &&
			e.GlobalY >= r.Y && e.GlobalY <= r.Y+r.Height {
			return
		}
		cm.Hide()
	})
	bindArrows(tree, cm.id, func(k event.Key) bool {
		if !cm.visible {
			return false
		}
		switch k {
		case event.KeyArrowDown:
			cm.highlight = cm.nextItem(1)
		case event.KeyArrowUp:
			cm.highlight = cm.nextItem(-1)
		case event.KeyEnter, event.KeySpace:
			cm.activate(cm.highlight)
		case event.KeyEscape:
			cm.Hide()
		}
		return true
	})
	return cm
}

func (cm *ContextMenu) nextItem(dir int) int {
	if len(cm.items) == 0 {
		return 0
	}
	i := cm.highlight
	if i < 0 {
		i = 0
	}
	for step := 0; step < len(cm.items); step++ {
		i = (i + dir + len(cm.items)) % len(cm.items)
		if cm.items[i].Divider || cm.items[i].Disabled {
			continue
		}
		return i
	}
	return cm.highlight
}

func (cm *ContextMenu) activate(i int) {
	if i < 0 || i >= len(cm.items) {
		return
	}
	item := cm.items[i]
	if item.Divider || item.Disabled || item.OnClick == nil {
		return
	}
	item.OnClick()
	cm.Hide()
}

func (cm *ContextMenu) IsVisible() bool { return cm.visible }

// SetWidth changes the menu width. When the menu is open the hit rectangle is
// updated immediately so clicks at the new edge still land on an item.
func (cm *ContextMenu) SetWidth(w float32) {
	cm.width = w
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

// MenuRect is the painted menu rectangle, useful for hosts that need to keep
// the popup inside the window.
func (cm *ContextMenu) MenuRect() uimath.Rect {
	return uimath.NewRect(cm.x, cm.y, cm.width, cm.menuHeight())
}

const (
	menuItemH float32 = 32
	menuDivH  float32 = 9
)

// SetItemHeight makes a long menu fit a real window without dropping
// entries. Layout, hit testing and painting all read itemHeight(), so a
// dense menu stays clickable.
func (cm *ContextMenu) SetItemHeight(h float32) {
	if h < 20 {
		h = menuItemH
	}
	cm.itemH = h
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) ItemHeight() float32 { return cm.itemHeight() }

func (cm *ContextMenu) itemHeight() float32 {
	if cm.itemH > 0 {
		return cm.itemH
	}
	return menuItemH
}

func (cm *ContextMenu) menuHeight() float32 {
	total := cm.config.SpaceXS * 2
	for _, item := range cm.items {
		if item.Divider {
			total += menuDivH
		} else {
			total += cm.itemHeight()
		}
	}
	return total
}

func (cm *ContextMenu) syncBounds() {
	if cm.visible {
		cm.tree.SetLayout(cm.id, core.LayoutResult{Bounds: cm.MenuRect()})
		cm.tree.SetVisible(cm.id, true)
		cm.tree.SetOverlay(cm.id, true)
	} else {
		cm.tree.SetLayout(cm.id, core.LayoutResult{Bounds: uimath.Rect{}})
		cm.tree.SetVisible(cm.id, false)
		cm.tree.SetOverlay(cm.id, false)
	}
}

// itemAt resolves a pointer position to an enabled menu item, or -1.
func (cm *ContextMenu) itemAt(gx, gy float32) int {
	if !cm.visible || gx < cm.x || gx > cm.x+cm.width {
		return -1
	}
	y := cm.y + cm.config.SpaceXS
	for i, item := range cm.items {
		h := cm.itemHeight()
		if item.Divider {
			h = menuDivH
		}
		if gy >= y && gy < y+h {
			if item.Divider || item.Disabled {
				return -1
			}
			return i
		}
		y += h
	}
	return -1
}

func (cm *ContextMenu) AddItem(item ContextMenuItem) {
	cm.items = append(cm.items, item)
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) AddDivider() {
	cm.items = append(cm.items, ContextMenuItem{Divider: true})
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) ClearItems() {
	cm.items = cm.items[:0]
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) Items() []ContextMenuItem { return cm.items }

func (cm *ContextMenu) Show(x, y float32) {
	cm.x = x
	cm.y = y
	cm.visible = true
	// Keep the first enabled item highlighted so Enter works immediately on
	// open (the keyboard contract predates mouse support).
	cm.highlight = -1
	for i, item := range cm.items {
		if !item.Divider && !item.Disabled {
			cm.highlight = i
			break
		}
	}
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) Hide() {
	// Idempotent on purpose: a menu that was never shown still needs its
	// bounds/visibility cleared, or it intercepts clicks underneath.
	cm.visible = false
	cm.syncBounds()
	cm.tree.MarkDirty(cm.id)
}

func (cm *ContextMenu) Draw(buf *render.CommandBuffer) {
	defer cm.motion.DrawScope(buf, cm.config, cm.tree, cm.id, cm.visible, AnchorVector(PlacementBottom))()
	defer withLayer(buf, cm.tree, cm.id)()
	if !cm.visible && !cm.motion.Closing() {
		return
	}
	if len(cm.items) == 0 {
		return
	}
	cfg := cm.config
	itemH, divH := cm.itemHeight(), menuDivH
	totalH := cm.menuHeight()

	// Real blurred shadow instead of an offset rectangle (§12 materials).
	buf.DrawOverlayShadow(cfg.FloatingShadow(uimath.NewRect(cm.x, cm.y, cm.width, totalH), false), 60, 1)

	// Background
	buf.DrawOverlay(render.RectCmd{
		Bounds:      uimath.NewRect(cm.x, cm.y, cm.width, totalH),
		FillColor:   cfg.BgColor,
		BorderColor: cfg.PanelBorderColor(),
		BorderWidth: cfg.PanelBorderWidth(),
		Corners:     uimath.CornersAll(cfg.BorderRadius),
	}, 61, 1)

	// Items
	cy := cm.y + cfg.SpaceXS
	for i, item := range cm.items {
		if item.Divider {
			buf.DrawOverlay(render.RectCmd{
				Bounds:    uimath.NewRect(cm.x+cfg.SpaceSM, cy+4, cm.width-cfg.SpaceSM*2, 1),
				FillColor: cfg.BorderColor,
			}, 62, 1)
			cy += divH
			continue
		}
		if i == cm.highlight && !item.Disabled {
			buf.DrawOverlay(render.RectCmd{
				Bounds:    uimath.NewRect(cm.x+cfg.SpaceXS, cy, cm.width-cfg.SpaceXS*2, itemH),
				FillColor: cfg.HoverColor.WithAlpha(0.12),
				Corners:   uimath.CornersAll(cfg.BorderRadius),
			}, 62, 1)
		}
		color := cfg.TextColor
		if item.Disabled {
			color = cfg.DisabledColor
		}
		if cfg.TextRenderer != nil {
			lh := cfg.TextRenderer.LineHeight(cfg.FontSize)
			emitOverlayText(cfg, buf, item.Label, cm.x+cfg.SpaceMD, cy+(itemH-lh)/2, cfg.FontSize, cm.width-cfg.SpaceMD*2, color, 1, menuTextZ)
		}
		cy += itemH
	}
}
