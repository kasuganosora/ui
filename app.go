package ui

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/devtools"
	"github.com/kasuganosora/ui/event"
	"github.com/kasuganosora/ui/font"
	"github.com/kasuganosora/ui/font/atlas"
	"github.com/kasuganosora/ui/font/textrender"
	"github.com/kasuganosora/ui/font/ttf"
	"github.com/kasuganosora/ui/icon/material"
	"github.com/kasuganosora/ui/layout"
	uimath "github.com/kasuganosora/ui/math"
	uinet "github.com/kasuganosora/ui/net"
	"github.com/kasuganosora/ui/platform"
	"github.com/kasuganosora/ui/render"
	"github.com/kasuganosora/ui/theme"
	"github.com/kasuganosora/ui/widget"
)

// resizeCallback is an optional interface for platform windows that support
// registering an explicit resize notification callback (e.g. win32 WM_SIZE).
type resizeCallback interface {
	OnResize(fn func())
}

// sizeMoveInProgress is an optional interface for platform windows that can
// report whether a modal resize drag is in progress (e.g. win32 WM_ENTERSIZEMOVE).
// Rendering should be skipped while this returns true to avoid redundant frames.
type sizeMoveInProgress interface {
	InSizeMove() bool
}

// BackendType selects the rendering backend.
type BackendType int

const (
	BackendAuto   BackendType = iota // Auto-select best available backend
	BackendVulkan                    // Force Vulkan
	BackendDX11                      // Force DirectX 11 (Windows only)
	BackendDX9                       // Force DirectX 9 (Windows only)
	BackendOpenGL                    // Force OpenGL 3.3
	BackendMetal                     // Force Metal (macOS only)
)

// AppOptions configures an App instance.
type AppOptions struct {
	Title   string      // Window title
	Width   int         // Window width (logical pixels)
	Height  int         // Window height (logical pixels)
	Font    string      // Path to font file (e.g. "C:\\Windows\\Fonts\\msyh.ttc")
	Backend BackendType // Rendering backend (default: auto)

	// FontSDF asks font engines for signed-distance-field glyphs and lets the
	// atlas decode them to coverage. Off by default (grayscale coverage atlas).
	FontSDF bool

	// Transparent enables per-pixel alpha transparency (shaped window).
	// The window will be borderless with no decorations. Pixels with alpha=0
	// are fully transparent to the desktop. Used for desktop pets, overlays, etc.
	Transparent bool

	// TopMost keeps the window always on top of other windows.
	TopMost bool

	// FrameCapture enables the per-frame GPU->CPU readback needed by
	// ReadPixels/Screenshot. It is off by default: a normal application never
	// reads back its framebuffer, and doing it on every frame costs two
	// full-frame allocations plus a synchronous GPU wait. Set it only for
	// screenshot-based tests or an in-app screenshot feature.
	FrameCapture bool

	// OnLayout is an optional custom layout callback.
	// If nil, the App uses a basic auto-layout.
	OnLayout func(tree *core.Tree, root widget.Widget, w, h float32)

	// DevTools attaches a Chrome DevTools Protocol server to this App.
	// Create with devtools.NewServer and start with go srv.Start().
	DevTools *devtools.Server
}

// App encapsulates the full UI application lifecycle:
// platform, renderer, font system, widget tree, event routing, and main loop.
type App struct {
	opts AppOptions

	// Subsystems
	plat     platform.Platform
	win      platform.Window
	backend  render.Backend
	tree     *core.Tree
	dispatch *core.Dispatcher
	cfg      *widget.Config
	buf      *render.CommandBuffer

	// Font
	fontEngine      font.Engine
	fontMgr         font.Manager
	fontID          font.ID
	captionFontID   font.ID // medium-weight face for §15 captions (optional)
	fallbackFontIDs []font.ID
	glyphAtlas      *atlas.Atlas
	textRenderer    *textrender.Renderer

	// Auxiliary OS windows for floating widgets (tooltips). Each window owns
	// its own backend and glyph atlas; see overlay_host.go.
	overlaysMu sync.Mutex
	overlays   map[widget.Widget]*overlayWindow

	// Document
	doc  *Document
	root widget.Widget

	// Event state
	mouseDownTarget core.ElementID
	lastHoverTarget core.ElementID
	input           core.HostInput
	lastCursor      platform.CursorShape
	lastMouseX      float32
	lastMouseY      float32

	// Scrollable content (auto-detected from <main> tag)
	content *widget.Content

	// Scrollable sidebar (auto-detected from aside)
	sidebarDiv  *widget.Div
	sidebarList *widget.List

	// DevTools server (optional; nil if not configured)
	devtools *devtools.Server
}

// NewApp creates and initializes a new App.
// Call Destroy() when done, or use defer.
func NewApp(opts AppOptions) (*App, error) {
	if opts.Width == 0 {
		opts.Width = 960
	}
	if opts.Height == 0 {
		opts.Height = 640
	}
	if opts.Title == "" {
		opts.Title = "GoUI"
	}

	a := &App{
		opts:       opts,
		lastCursor: platform.CursorArrow,
	}

	// --- Platform ---
	a.plat = newPlatform()
	if err := a.plat.Init(); err != nil {
		return nil, fmt.Errorf("platform init: %w", err)
	}

	var err error
	a.win, err = a.plat.CreateWindow(platform.WindowOptions{
		Title:       opts.Title,
		Width:       opts.Width,
		Height:      opts.Height,
		Resizable:   !opts.Transparent,
		Visible:     true,
		Decorated:   !opts.Transparent,
		Transparent: opts.Transparent,
		TopMost:     opts.TopMost,
	})
	if err != nil {
		a.plat.Terminate()
		return nil, fmt.Errorf("create window: %w", err)
	}

	// --- Renderer ---
	a.backend, err = platformCreateBackend(opts.Backend, a.win)
	if err != nil {
		a.win.Destroy()
		a.plat.Terminate()
		return nil, err
	}
	// ReadPixels is only used by off-screen screenshot tests. Without this,
	// every presented frame copies the whole drawable back to the CPU, which
	// costs two full-frame allocations and a synchronous GPU wait per frame.
	if toggle, ok := a.backend.(render.FrameCaptureToggle); ok {
		toggle.SetFrameCapture(opts.FrameCapture)
	}

	// --- Font System ---
	// Prefer the native engine (FreeType). When it is unavailable, fall back to
	// pure Go outline rasterization so text still renders as real glyphs; the
	// placeholder engine is only a last resort.
	if fe := platformNewFontEngine(); fe != nil {
		a.fontEngine = fe
	} else if fe := FallbackFontEngine(); fe != nil {
		a.fontEngine = fe
	} else {
		a.fontEngine = newMockEngine()
	}

	mgr := font.NewManager(a.fontEngine)
	a.fontMgr = mgr
	fontPath := opts.Font
	if fontPath == "" {
		fontPath = platformDefaultFont()
	}
	a.fontID, _ = mgr.RegisterFile("Default", font.WeightRegular, font.StyleNormal, fontPath)
	if a.fontID == font.InvalidFontID {
		a.fontID, _ = mgr.Register("Default", font.WeightRegular, font.StyleNormal, nil)
	}

	// Register symbol/fallback fonts for glyphs not in the primary font.
	for _, fallbackPath := range platformFallbackFonts() {
		if fbID, err := mgr.RegisterFile("Symbol", font.WeightRegular, font.StyleNormal, fallbackPath); err == nil && fbID != font.InvalidFontID {
			a.fallbackFontIDs = append(a.fallbackFontIDs, fbID)
		}
	}

	dpi := a.backend.DPIScale()
	a.fontEngine.SetDPIScale(dpi)

	a.glyphAtlas = atlas.New(atlas.Options{
		Width: 1024, Height: 1024, Backend: a.backend, SDF: opts.FontSDF,
	})
	if err := a.glyphAtlas.EnsureTexture(); err != nil {
		return nil, fmt.Errorf("ensure glyph atlas texture: %w", err)
	}

	a.textRenderer = textrender.New(textrender.Options{
		Manager:   mgr,
		Atlas:     a.glyphAtlas,
		SDF:       opts.FontSDF,
		DPIScale:  dpi,
		KeepAlive: a.plat.ProcessMessages,
		Backend:   a.backend,
	})
	if err := a.textRenderer.FormatError(); err != nil {
		return nil, err
	}

	// --- Widget Tree ---
	a.tree = core.NewTree()
	a.dispatch = core.NewDispatcher(a.tree)
	a.input = core.HostInput{Tree: a.tree}
	a.cfg = widget.DefaultConfig()
	// §14: adopt the OS accessibility settings on startup. Explicit GOUI_*
	// variables can override them, and SetAccessibility() still wins at
	// runtime. Widgets share this Config pointer, so no tree rebuild is needed.
	a.cfg.ApplyAccessibility(resolveAccessibility(a.plat))
	// §7: the GUI host plays anchored enter/exit transitions. Config values
	// built directly (headless/software renderers, visual regression) keep
	// deterministic static frames.
	a.cfg.AnimateOverlays = true
	a.cfg.TextRenderer = &textDrawerAdapter{
		renderer:        a.textRenderer,
		fontID:          a.fontID,
		fallbackFontIDs: a.fallbackFontIDs,
		engine:          a.fontEngine,
	}
	// §15: register a medium-weight face for 12px captions when the font
	// engine can select one. Failure is a visual downgrade, not a fatal error.
	a.captionFontID = ConfigureCaptionFont(mgr, fontPath, a.cfg.TextRenderer)
	a.cfg.Window = a.win
	a.cfg.Platform = a.plat
	a.cfg.Backend = a.backend
	a.cfg.IconRegistry = material.NewRegistry(a.backend)
	// Create default network client for remote image loading.
	a.cfg.NetClient = uinet.New(uinet.Options{})
	// Floating widgets (tooltips) render into their own OS windows.
	a.cfg.OverlayHost = a
	a.overlays = make(map[widget.Widget]*overlayWindow)
	a.buf = render.NewCommandBuffer()

	// Wire DevTools server if provided.
	if opts.DevTools != nil {
		a.devtools = opts.DevTools
		a.devtools.Attach(func() { a.tree.MarkDirty(a.tree.Root()) })
	}

	return a, nil
}

// LoadHTML parses HTML+CSS and builds the widget tree.
// Returns the Document for event binding via QueryByID, OnClick, etc.
func (a *App) LoadHTML(html string) *Document {
	a.doc = LoadHTMLDocument(a.tree, a.cfg, html, "")

	// Extract root widget
	if len(a.doc.Root.Children()) > 0 {
		a.root = a.doc.Root.Children()[0]
	} else {
		a.root = a.doc.Root
	}

	// Attach to tree
	a.tree.AppendChild(a.tree.Root(), a.root.ElementID())

	// Auto-detect scrollable content (<main> tag)
	if mains := a.doc.QueryByTag("main"); len(mains) > 0 {
		if c, ok := mains[0].(*widget.Content); ok {
			a.content = c
		}
	}

	// Auto-detect sidebar scrollable element (div or list child of aside)
	if asides := a.doc.QueryByTag("aside"); len(asides) > 0 {
		for _, child := range asides[0].Children() {
			if d, ok := child.(*widget.Div); ok {
				a.sidebarDiv = d
				d.SetScrollable(true) // enable clipping + scroll
				break
			}
			if l, ok := child.(*widget.List); ok {
				a.sidebarList = l
				break
			}
		}
	}

	return a.doc
}

// SetOnLayout sets a custom layout callback, replacing the default AutoLayout.
func (a *App) SetOnLayout(fn func(tree *core.Tree, root widget.Widget, w, h float32)) {
	a.opts.OnLayout = fn
}

// Tree returns the underlying element tree.
func (a *App) Tree() *core.Tree { return a.tree }

// Config returns the widget configuration.
func (a *App) Config() *widget.Config { return a.cfg }

// SetAccessibility applies the three independent §14 signals to the shared
// widget.Config. Every widget holds the same pointer, so materials, outlines
// and looping motion all update on the next frame without rebuilding the tree.
func (a *App) SetAccessibility(p widget.AccessibilityPreferences) {
	a.cfg.ApplyAccessibility(p)
	a.tree.MarkDirty(a.tree.Root())
}

// Accessibility returns the currently applied preferences.
func (a *App) Accessibility() widget.AccessibilityPreferences {
	return a.cfg.Accessibility()
}

// SetReducedMotion is a single-signal convenience wrapper. It preserves the
// other two preferences instead of resetting them.
func (a *App) SetReducedMotion(reduced bool) {
	p := a.cfg.Accessibility()
	p.ReducedMotion = reduced
	a.SetAccessibility(p)
}

// ReducedMotion reports whether decorative looping motion is currently frozen.
func (a *App) ReducedMotion() bool { return a.cfg.ReducedMotion }

// SetTextScale applies the Dynamic Type multiplier (§15). Type sizes, line
// height and spacing tokens all scale together, then the whole tree is marked
// dirty so layout grows with the text on the next frame.
func (a *App) SetTextScale(scale float32) {
	if a.cfg == nil || scale <= 0 || scale == a.cfg.TextScale {
		return
	}
	a.cfg.SetTextScale(scale)
	a.tree.MarkDirty(a.tree.Root())
}

// TextScale returns the current Dynamic Type multiplier.
func (a *App) TextScale() float32 {
	if a.cfg == nil {
		return 1
	}
	return a.cfg.TextScale
}

// SetOverlayMotion toggles the anchored floating-panel transitions (§7).
// The GUI host enables them by default; this lets an embedding host opt out.
func (a *App) SetOverlayMotion(enabled bool) {
	if a.cfg == nil {
		return
	}
	a.cfg.AnimateOverlays = enabled
	a.tree.MarkDirty(a.tree.Root())
}

// Window returns the platform window.
func (a *App) Window() platform.Window { return a.win }

// SetTheme applies a theme to the application, updating widget.Config values
// and injecting CSS variables into the current document's stylesheet.
func (a *App) SetTheme(t *theme.Theme) {
	// Update widget.Config from theme
	cv := t.ToConfig()
	a.cfg.PrimaryColor = cv.PrimaryColor
	a.cfg.TextColor = cv.TextColor
	a.cfg.BgColor = cv.BgColor
	a.cfg.BorderColor = cv.BorderColor
	a.cfg.DisabledColor = cv.DisabledColor
	a.cfg.HoverColor = cv.HoverColor
	a.cfg.ActiveColor = cv.ActiveColor
	a.cfg.FocusBorderColor = cv.FocusBorderColor
	a.cfg.ErrorColor = cv.ErrorColor
	a.cfg.TextSecondaryColor = cv.TextSecondaryColor
	a.cfg.MaskColor = cv.MaskColor
	a.cfg.ShadowColor = cv.ShadowColor
	a.cfg.ShadowY = cv.ShadowY
	a.cfg.FontSize = cv.FontSize
	a.cfg.FontSizeSm = cv.FontSizeSm
	a.cfg.FontSizeLg = cv.FontSizeLg
	a.cfg.SpaceXS = cv.SpaceXS
	a.cfg.SpaceSM = cv.SpaceSM
	a.cfg.SpaceMD = cv.SpaceMD
	a.cfg.SpaceLG = cv.SpaceLG
	a.cfg.SpaceXL = cv.SpaceXL
	a.cfg.BorderRadius = cv.BorderRadius
	a.cfg.BorderWidth = cv.BorderWidth
	a.cfg.ButtonHeight = cv.ButtonHeight
	a.cfg.InputHeight = cv.InputHeight

	// Inject CSS variables into document
	if a.doc != nil {
		a.doc.SetTheme(t)
	}

	// Mark tree dirty so everything redraws
	a.tree.MarkDirty(a.tree.Root())
}

// SetProxy configures the HTTP proxy for remote image loading.
// Call before loading any images. Example: app.SetProxy("http://127.0.0.1:7890")
func (a *App) SetProxy(proxyURL string) {
	a.cfg.NetClient = uinet.New(uinet.Options{Proxy: proxyURL})
}

// Run starts the main loop. Blocks until the window is closed.
func (a *App) Run() error {
	var lastW, lastH int
	frameCount := 0
	fpsStart := time.Now()
	renderFrame := func() {
		fw, fh := a.win.FramebufferSize()
		if fw != lastW || fh != lastH {
			a.backend.Resize(fw, fh)
			lastW, lastH = fw, fh
		}

		// Skip rendering while a modal resize drag is in progress (win32-specific).
		if sm, ok := a.win.(sizeMoveInProgress); ok && sm.InSizeMove() {
			return
		}

		// Always re-run layout (handles Display toggling, scroll changes, etc.)
		lw, lh := a.win.Size()
		a.tree.SetLayout(a.tree.Root(), core.LayoutResult{
			Bounds: uimath.NewRect(0, 0, float32(lw), float32(lh)),
		})
		if a.opts.OnLayout != nil {
			a.opts.OnLayout(a.tree, a.root, float32(lw), float32(lh))
		} else {
			AutoLayout(a.tree, a.root, float32(lw), float32(lh))
		}

		// Notify DevTools of updated layout (rebuilds tree snapshot for inspection).
		if a.devtools != nil {
			a.devtools.AfterLayout(a.tree, a.root, float32(lw), float32(lh))
		}

		a.backend.BeginFrame()
		a.textRenderer.BeginFrame()
		a.buf.Reset()
		a.root.Draw(a.buf)
		// §1: the held-down control is highlighted on this very frame,
		// before the click is synthesized on release.
		widget.DrawPressFeedback(a.buf, a.tree, a.cfg)

		// Draw DevTools element highlight on top of everything else.
		if a.devtools != nil {
			a.devtools.DrawOverlay(a.buf)
			a.devtools.DrawOverlayLabel(a.buf, a.textRenderer, a.fontID)
		}

		_ = a.textRenderer.Upload()
		a.backend.Submit(a.buf)
		a.backend.EndFrame()

		// Auxiliary OS windows have their own backends and must be submitted
		// separately; they do not share the main window's command buffer.
		a.renderOverlays()
	}

	// Register resize callback if the platform window supports it (win32-specific).
	if rc, ok := a.win.(resizeCallback); ok {
		rc.OnResize(renderFrame)
	}

	needsRedraw := true
	// Opt-in event tracing for on-device diagnosis of input stalls. Off by
	// default so the FPS line stays clean.
	traceEvents := os.Getenv("UI_EVENT_TRACE") != ""

	// Cocoa autoreleased objects (drawables, strings, descriptors) belong to
	// the innermost pool. Drain one per iteration instead of letting them all
	// accumulate in the platform's process-wide bootstrap pool.
	var pushPool func() func()
	if scope, ok := a.plat.(platform.AutoreleasePoolScope); ok {
		pushPool = scope.PushAutoreleasePool
	}

	for !a.win.ShouldClose() {
		drainPool := func() {}
		if pushPool != nil {
			drainPool = pushPool()
		}
		events := a.plat.PollEvents()
		if len(events) > 0 {
			needsRedraw = true
			if traceEvents {
				fmt.Printf("\n[ui:event] %d events, first=%+v\n", len(events), events[0])
			}
		}
		for i := range events {
			a.handleEvent(&events[i])
		}

		if a.tree.NeedsRender() {
			needsRedraw = true
		}

		if needsRedraw {
			renderFrame()
			// If Draw() marked anything dirty (e.g. animations), schedule next frame
			needsRedraw = a.tree.NeedsRender()
			a.tree.ClearAllDirty()
		}

		frameCount++
		if elapsed := time.Since(fpsStart); elapsed >= time.Second {
			fmt.Printf("\rFPS: %d  ", frameCount)
			frameCount = 0
			fpsStart = time.Now()
		}

		// Smart sleep: 1ms when active (animations/events), 16ms when idle.
		// Reduces idle CPU from ~10% to <1%.
		if needsRedraw {
			time.Sleep(time.Millisecond)
		} else {
			time.Sleep(16 * time.Millisecond)
		}
		drainPool()
	}

	fmt.Println()
	return nil
}

// Destroy releases all resources.
func (a *App) Destroy() {
	// Auxiliary windows own separate GPU resources; release them before the
	// platform tears down its window list.
	a.destroyOverlays()
	if a.textRenderer != nil {
		a.textRenderer.Destroy()
	}
	if a.backend != nil {
		a.backend.Destroy()
	}
	if a.win != nil {
		a.win.Destroy()
	}
	if a.plat != nil {
		a.plat.Terminate()
	}
}

// handleEvent routes a platform event to the widget tree.
func (a *App) handleEvent(evt *event.Event) {
	switch evt.Type {
	case event.WindowResize:
		// Handled in renderFrame
	case event.WindowClose:
		a.win.SetShouldClose(true)
	case event.MouseWheel:
		// WM_MOUSEWHEEL doesn't include cursor position — use last known
		mx, my := a.lastMouseX, a.lastMouseY
		// Wheel-enabled widgets register their own handler on their element.
		// Give the widget under the pointer first chance: the legacy sidebar /
		// content scrollers below would otherwise consume every wheel tick in
		// HTML documents that have a <main>, so HexView / PlainTextView /
		// VirtualGrid would never scroll in a real App.
		if a.wheelTargetOwnsHandler(a.tree.HitTest(mx, my)) {
			evt.GlobalX, evt.GlobalY = mx, my
			a.handleMouse(evt)
			break
		}
		handled := false
		// Check if mouse is over sidebar
		if a.sidebarDiv != nil {
			sb := a.sidebarDiv.Bounds()
			if mx >= sb.X && mx < sb.X+sb.Width &&
				my >= sb.Y && my < sb.Y+sb.Height {
				a.sidebarDiv.HandleWheel(evt.WheelDY)
				handled = true
			}
		}
		if !handled && a.sidebarList != nil {
			sb := a.sidebarList.Bounds()
			if mx >= sb.X && mx < sb.X+sb.Width &&
				my >= sb.Y && my < sb.Y+sb.Height {
				a.sidebarList.HandleWheel(evt.WheelDY)
				handled = true
			}
		}
		// Otherwise scroll content
		if !handled && a.content != nil {
			a.content.HandleWheel(evt.WheelDY)
			handled = true
		}
		// Dispatch to widget tree so any widget can handle wheel events
		if !handled {
			evt.GlobalX = mx
			evt.GlobalY = my
			a.handleMouse(evt)
		}
	case event.MouseMove, event.MouseDown, event.MouseUp, event.MouseClick:
		a.handleMouse(evt)
	case event.KeyDown, event.KeyUp, event.KeyPress,
		event.IMECompositionStart, event.IMECompositionUpdate, event.IMECompositionEnd:
		a.input.Handle(evt)
	case event.TouchCancel, event.WindowBlur:
		// HostInput releases pointer capture here; without this case a lost
		// window would keep a stale press highlight forever.
		a.input.Handle(evt)
	}
}

// wheelTargetOwnsHandler reports whether the hit element or an ancestor has
// a MouseWheel handler. Walking the parent chain matters because the pointer
// usually lands on a child element while the handler lives on the scrollable
// ancestor. Without this check the App cannot tell a widget that wants wheel
// events from a plain HTML surface that relies on Content's built-in scroll.
func (a *App) wheelTargetOwnsHandler(id core.ElementID) bool {
	for id != core.InvalidElementID {
		e := a.tree.Get(id)
		if e == nil {
			return false
		}
		if e.HasHandler(event.MouseWheel) {
			return true
		}
		id = e.ParentID()
	}
	return false
}

func (a *App) handleMouse(evt *event.Event) {
	// Track mouse position for wheel events
	a.lastMouseX = evt.GlobalX
	a.lastMouseY = evt.GlobalY

	// Scrollbar drag
	if a.content != nil {
		if a.content.IsScrollBarDragging() {
			if evt.Type == event.MouseMove {
				a.content.HandleScrollBarMove(evt.GlobalY)
				lw, lh := a.win.Size()
				if a.opts.OnLayout != nil {
					a.opts.OnLayout(a.tree, a.root, float32(lw), float32(lh))
				} else {
					AutoLayout(a.tree, a.root, float32(lw), float32(lh))
				}
				return
			}
			if evt.Type == event.MouseUp {
				a.content.HandleScrollBarUp()
				return
			}
		}
		if evt.Type == event.MouseDown && a.content.HandleScrollBarDown(evt.GlobalY) {
			bounds := a.content.Bounds()
			scrollBarX := bounds.X + bounds.Width - 10
			if evt.GlobalX >= scrollBarX {
				return
			}
			a.content.HandleScrollBarUp()
		}
	}

	target := a.tree.HitTest(evt.GlobalX, evt.GlobalY)

	if evt.Type == event.MouseMove {
		wantCursor := platform.CursorArrow
		for id := target; id != core.InvalidElementID; {
			if e := a.tree.Get(id); e != nil {
				if e.Type() == core.TypeInput {
					wantCursor = platform.CursorIBeam
					break
				}
				if e.Type() == core.TypeButton || e.HasHandler(event.MouseClick) {
					wantCursor = platform.CursorHand
					break
				}
				id = e.ParentID()
			} else {
				break
			}
		}
		if wantCursor != a.lastCursor {
			a.win.SetCursor(wantCursor)
			a.lastCursor = wantCursor
		}
	}

	a.input.Handle(evt)
}

// AutoLayout performs a basic layout for HTML-based UIs.
// Detects common patterns: Header at top, Footer at bottom, Aside+Content body.
func AutoLayout(tree *core.Tree, root widget.Widget, w, h float32) {
	tree.SetLayout(root.ElementID(), core.LayoutResult{
		Bounds: uimath.NewRect(0, 0, w, h),
	})

	children := root.Children()
	if len(children) == 0 {
		return
	}

	y := float32(0)

	// Detect header
	headerIdx := -1
	headerH := float32(48)
	if isType[*widget.Header](children[0]) {
		headerIdx = 0
		tree.SetLayout(children[0].ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(0, 0, w, headerH),
		})
		layoutHorizontalCenter(tree, children[0], 0, 0, w, headerH, 24)
		y = headerH
	}

	// Detect footer
	footerIdx := -1
	footerH := float32(48)
	if isType[*widget.Footer](children[len(children)-1]) {
		footerIdx = len(children) - 1
		footerH = 48
	}

	bodyH := h - y
	if footerIdx >= 0 {
		bodyH -= footerH
	}

	// Process body children (everything between header and footer)
	for i, child := range children {
		if i == headerIdx || i == footerIdx {
			continue
		}
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(0, y, w, bodyH),
		})
		layoutBody(tree, child, 0, y, w, bodyH)
	}

	// Footer
	if footerIdx >= 0 {
		footer := children[footerIdx]
		fy := y + bodyH
		tree.SetLayout(footer.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(0, fy, w, footerH),
		})
		layoutHorizontalCenter(tree, footer, 0, fy, w, footerH, 0)
	}
}

// layoutBody lays out a body element, detecting Aside+Content patterns.
func layoutBody(tree *core.Tree, body widget.Widget, x, y, w, h float32) {
	bodyChildren := body.Children()
	if len(bodyChildren) == 0 {
		return
	}

	// Find aside and content among children
	asideIdx := -1
	contentIdx := -1
	for i, c := range bodyChildren {
		if isType[*widget.Aside](c) {
			asideIdx = i
		} else if isType[*widget.Content](c) {
			contentIdx = i
		}
	}

	if asideIdx >= 0 && contentIdx >= 0 {
		asideW := float32(180)
		contentX := x + asideW
		contentW := w - asideW

		// Aside
		tree.SetLayout(bodyChildren[asideIdx].ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, y, asideW, h),
		})
		layoutSidebar(tree, bodyChildren[asideIdx], x, y, asideW, h)

		// Content
		tree.SetLayout(bodyChildren[contentIdx].ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(contentX, y, contentW, h),
		})
		layoutContentArea(tree, bodyChildren[contentIdx], contentX, y, contentW, h)
		return
	}

	// Single content child
	if len(bodyChildren) == 1 {
		tree.SetLayout(bodyChildren[0].ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, y, w, h),
		})
		if isType[*widget.Content](bodyChildren[0]) {
			layoutContentArea(tree, bodyChildren[0], x, y, w, h)
		} else {
			layoutBody(tree, bodyChildren[0], x, y, w, h)
		}
		return
	}

	// Fallback: vertical stack
	layoutVerticalStack(tree, body, x, y, w, h, 8)
}

// layoutSidebar lays out sidebar children vertically, supporting scrollable wrapper divs and lists.
func layoutSidebar(tree *core.Tree, aside widget.Widget, x, y, w, h float32) {
	children := aside.Children()
	if len(children) == 0 {
		return
	}

	// If there's a single List widget, give it the full aside bounds (it handles its own scrolling)
	if len(children) == 1 {
		if _, ok := children[0].(*widget.List); ok {
			tree.SetLayout(children[0].ElementID(), core.LayoutResult{
				Bounds: uimath.NewRect(x, y, w, h),
			})
			return
		}
	}

	// If there's a single wrapper div (e.g. sidebar-scroll), use it as scroll container
	var scrollDiv *widget.Div
	if len(children) == 1 {
		tree.SetLayout(children[0].ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, y, w, h),
		})
		if d, ok := children[0].(*widget.Div); ok {
			scrollDiv = d
		}
		children = children[0].Children()
	}

	// Calculate total content height
	itemH := float32(32)
	gap := float32(2)
	totalH := float32(8) // top padding
	for range children {
		totalH += itemH + gap
	}
	totalH += 8 // bottom padding

	// The widget owns its legal range (reconciled in SetContentHeight).
	// Reading the visible offset here preserves an in-flight rubber-band
	// overscroll instead of clamping it away every frame.
	scrollY := float32(0)
	if scrollDiv != nil {
		scrollDiv.SetContentHeight(totalH)
		scrollY = scrollDiv.ScrollY()
	}

	cy := y + 8 - scrollY
	for _, child := range children {
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x+8, cy, w-16, itemH),
		})
		cy += itemH + gap
	}
}

func layoutContentArea(tree *core.Tree, content widget.Widget, x, y, w, h float32) {
	pad := float32(24)
	cx := x + pad
	cw := w - pad*2
	gap := float32(16)

	// Collect visible children, zero-out hidden ones
	var visible []widget.Widget
	for _, child := range content.Children() {
		if child.Style().Display == layout.DisplayNone {
			// Clear bounds so hidden sections don't render
			tree.SetLayout(child.ElementID(), core.LayoutResult{})
			continue
		}
		visible = append(visible, child)
	}

	// Calculate total content height
	totalH := pad
	for _, child := range visible {
		totalH += sectionHeight(tree, child) + gap
	}
	totalH += pad

	if c, ok := content.(*widget.Content); ok {
		c.SetContentHeight(totalH)
	}

	scrollY := float32(0)
	if c, ok := content.(*widget.Content); ok {
		scrollY = c.ScrollY()
	}

	cy := y + pad - scrollY
	for _, child := range visible {
		sh := sectionHeight(tree, child)
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(cx, cy, cw, sh),
		})
		layoutSection(tree, child, cx, cy, cw, sh)
		cy += sh + gap
	}
}

// sectionHeight estimates the height of a section div (h2 + desc + demo-card with children).
func sectionHeight(tree *core.Tree, section widget.Widget) float32 {
	children := section.Children()
	if len(children) == 0 {
		return 36
	}
	h := float32(0)
	for _, child := range children {
		h += itemHeight(tree, child) + 8
	}
	return h
}

// itemHeight estimates height for individual items within a section.
func itemHeight(tree *core.Tree, child widget.Widget) float32 {
	// An author-declared CSS height wins over the type heuristic. Without
	// this, every tag lacking a dedicated case below falls back to 36px and
	// e.g. <descriptions style="height:96px"/> renders only its title.
	if el := tree.Get(child.ElementID()); el != nil {
		if v, ok := el.Property(cssExplicitHeightKey); ok {
			if h, ok := v.(float32); ok && h > 0 {
				return h
			}
		}
	}
	switch v := child.(type) {
	case *widget.TextArea:
		return 100
	case *widget.Empty:
		return 80
	case *widget.Progress:
		return 12
	case *widget.Row:
		return 44 // grid row is a single horizontal line
	case *widget.Space:
		return 36 // space is a single horizontal line
	case *widget.Panel:
		// Panel has a 40px title header + content below
		h := float32(40 + 12) // header + padding
		for _, c := range v.Children() {
			h += itemHeight(tree, c) + 8
		}
		return h
	case *widget.Menu:
		return v.TotalHeight()
	case *widget.Timeline:
		return v.TotalHeight()
	case *widget.Steps:
		return 80 // dot + title + description
	case *widget.Table:
		return v.TotalHeight()
	case *widget.List:
		return v.TotalHeight()
	case *widget.HexView, *widget.PlainTextView:
		// Virtualised surfaces are viewports: sizing them by TotalHeight would
		// push every following section off screen for a large payload. The
		// widget scrolls its own content inside PreferredHeight.
		if s, ok := v.(interface{ PreferredHeight() float32 }); ok {
			return s.PreferredHeight()
		}
		return 200
	case *widget.Collapse:
		// Each panel header is 40px + expanded content (60 + 8*2 spacing)
		h := float32(0)
		for _, p := range v.Panels() {
			h += 40
			if v.IsActive(p.Value) {
				h += 60 + 16 // contentH + SpaceSM*2
			}
		}
		if h == 0 {
			h = 40
		}
		return h
	case *widget.Card:
		pad := float32(24)
		headerH := float32(0)
		if v.Title() != "" {
			headerH = 48
		}
		h := headerH + pad*2 // header + top/bottom padding
		for _, c := range v.Children() {
			h += itemHeight(tree, c) + 8
		}
		if h < 100 {
			h = 100
		}
		return h
	case *widget.InputNumber:
		return 32
	case *widget.Text:
		fs := v.FontSize()
		if fs <= 0 {
			fs = 14
		}
		return fs * 1.4 // line-height ~1.4x font size
	}
	// Check if this is a container (demo-card) with children
	children := child.Children()
	if len(children) > 0 {
		h := float32(16) // padding
		for _, c := range children {
			h += itemHeight(tree, c) + 8
		}
		return h + 16
	}
	return 36
}

// layoutSection lays out children of a section (h2, span, demo-card, etc.) vertically.
func layoutSection(tree *core.Tree, section widget.Widget, x, y, w, h float32) {
	children := section.Children()
	if len(children) == 0 {
		return
	}
	cy := y
	for _, child := range children {
		ih := itemHeight(tree, child)
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, cy, w, ih),
		})
		// Recursively lay out children of containers (demo-card divs)
		if len(child.Children()) > 0 {
			layoutSectionContent(tree, child, x+12, cy+8, w-24, ih-16)
		}
		cy += ih + 8
	}
}

// layoutSectionContent lays out items within a demo card.
func layoutSectionContent(tree *core.Tree, parent widget.Widget, x, y, w, h float32) {
	children := parent.Children()
	if len(children) == 0 {
		return
	}
	cy := y
	for _, child := range children {
		ih := itemHeight(tree, child)
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, cy, w, ih),
		})
		// Handle horizontal layout widgets
		if _, ok := child.(*widget.Space); ok {
			layoutSpaceHorizontal(tree, child, x, cy, w, ih)
		} else if _, ok := child.(*widget.Row); ok {
			layoutRowCols(tree, child, x, cy, w, ih)
		} else if _, ok := child.(*widget.Panel); ok {
			// Panel has 40px title header; lay out children below it
			layoutSectionContent(tree, child, x+12, cy+40+4, w-24, ih-40-8)
		} else if card, ok := child.(*widget.Card); ok {
			// Card has header; lay out children below it
			pad := float32(24)
			headerH := float32(0)
			if card.Title() != "" {
				headerH = 48
			}
			layoutSectionContent(tree, child, x+pad, cy+headerH+pad, w-pad*2, ih-headerH-pad*2)
		} else if len(child.Children()) > 0 {
			layoutSectionContent(tree, child, x+4, cy+4, w-8, ih-8)
		}
		cy += ih + 8
	}
}

// layoutSpaceHorizontal lays out Space children horizontally.
func layoutSpaceHorizontal(tree *core.Tree, space widget.Widget, x, y, w, h float32) {
	children := space.Children()
	if len(children) == 0 {
		return
	}
	gap := float32(12)
	n := float32(len(children))
	totalGap := gap * (n - 1)
	itemW := (w - totalGap) / n
	if itemW > 120 {
		itemW = 120
	}
	cx := x
	for _, child := range children {
		childW := itemW
		// Some children size themselves from their content (e.g. Message pills
		// reserve room for their label). Honour an explicit width instead of
		// forcing every item into the shared 120px cap.
		if v, ok := child.Style().Width.Resolve(w); ok && v > 0 {
			childW = v
		}
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(cx, y, childW, h),
		})
		fillDescendants(tree, child, cx+2, y+2, childW-4, h-4)
		cx += childW + gap
	}
}

// layoutRowCols lays out Row children (Cols) horizontally by span/24 ratio.
func layoutRowCols(tree *core.Tree, row widget.Widget, x, y, w, h float32) {
	children := row.Children()
	if len(children) == 0 {
		return
	}
	r, _ := row.(*widget.Row)
	gutter := float32(0)
	if r != nil {
		gutter = r.Gutter()
	}
	totalGutter := gutter * float32(len(children)-1)
	availW := w - totalGutter

	cx := x
	for _, child := range children {
		span := 24 // default full width
		if col, ok := child.(*widget.Col); ok {
			span = col.Span()
		}
		colW := availW * float32(span) / 24.0
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(cx, y, colW, h),
		})
		fillDescendants(tree, child, cx+2, y+2, colW-4, h-4)
		cx += colW + gutter
	}
}

func layoutVerticalStack(tree *core.Tree, parent widget.Widget, x, y, w, h, gap float32) {
	children := parent.Children()
	if len(children) == 0 {
		return
	}
	itemH := float32(40)
	cy := y + 8
	for _, child := range children {
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x+4, cy, w-8, itemH),
		})
		cy += itemH + gap
	}
}

func layoutHorizontalCenter(tree *core.Tree, parent widget.Widget, x, y, w, h, gap float32) {
	children := parent.Children()
	if len(children) == 0 {
		return
	}
	n := float32(len(children))
	totalGap := gap * (n - 1)
	itemW := (w - totalGap) / n
	cx := x
	for _, child := range children {
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(cx, y, itemW, h),
		})
		fillDescendants(tree, child, cx+4, y+4, itemW-8, h-8)
		cx += itemW + gap
	}
}

func fillDescendants(tree *core.Tree, parent widget.Widget, x, y, w, h float32) {
	for _, child := range parent.Children() {
		tree.SetLayout(child.ElementID(), core.LayoutResult{
			Bounds: uimath.NewRect(x, y, w, h),
		})
		fillDescendants(tree, child, x+2, y+2, w-4, h-4)
	}
}

func isType[T any](w widget.Widget) bool {
	_, ok := w.(T)
	return ok
}

// NewTextDrawer creates a widget.TextDrawer from a textrender.Renderer.
// Useful for tests that set up their own font pipeline.
// Pass optional fallbackFontIDs to support glyphs missing from the primary font.
func NewTextDrawer(renderer *textrender.Renderer, fontID font.ID, engine font.Engine, fallbackFontIDs ...font.ID) widget.TextDrawer {
	return &textDrawerAdapter{renderer: renderer, fontID: fontID, fallbackFontIDs: fallbackFontIDs, engine: engine}
}

// textDrawerAdapter bridges textrender.Renderer to widget.TextDrawer.
type textDrawerAdapter struct {
	renderer        *textrender.Renderer
	fontID          font.ID
	captionFontID   font.ID
	fallbackFontIDs []font.ID
	engine          font.Engine
}

func (a *textDrawerAdapter) DrawText(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32) {
	a.DrawTextZ(buf, text, x, y, fontSize, maxWidth, color, opacity, 0)
}

// DrawTextZ is DrawText with an explicit z-order so glyphs stay above the
// fills they label.
func (a *textDrawerAdapter) DrawTextZ(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32) {
	a.DrawTextTracked(buf, text, x, y, fontSize, maxWidth, color, opacity, z, 0)
}

// DrawTextTracked applies size-specific letter spacing (§15). Text scaling
// stays 1:1 with the font; only the advance between glyphs is adjusted.
func (a *textDrawerAdapter) DrawTextTracked(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32, tracking float32) {
	a.renderer.DrawText(buf, text, textrender.DrawOptions{
		ShapeOpts: font.ShapeOptions{
			FontID:          a.fontID,
			FallbackFontIDs: a.fallbackFontIDs,
			FontSize:        fontSize,
			MaxWidth:        maxWidth,
			Truncate:        font.TruncateChar,
			MaxLines:        1,
		},
		OriginX:  x,
		OriginY:  y,
		Color:    color,
		Opacity:  opacity,
		ZOrder:   z,
		Tracking: tracking,
	})
}

// SetCaptionFont wires a medium-weight face into the optional
// widget.CaptionTextDrawer implementation. InvalidFontID restores the
// regular face.
func (a *textDrawerAdapter) SetCaptionFont(id font.ID) { a.captionFontID = id }

// DrawCaptionText implements widget.CaptionTextDrawer (§15). Small CJK labels
// need a heavier outline to reach full pixel coverage; keep the same size,
// tracking and fallback chain as regular text so only the weight changes.
func (a *textDrawerAdapter) DrawCaptionText(buf *render.CommandBuffer, text string, x, y, fontSize, maxWidth float32, color uimath.Color, opacity float32, z int32, tracking float32) {
	id := a.captionFontID
	if id == font.InvalidFontID {
		id = a.fontID
	}
	a.renderer.DrawText(buf, text, textrender.DrawOptions{
		ShapeOpts: font.ShapeOptions{
			FontID:          id,
			FallbackFontIDs: a.fallbackFontIDs,
			FontSize:        fontSize,
			MaxWidth:        maxWidth,
			Truncate:        font.TruncateChar,
			MaxLines:        1,
		},
		OriginX:  x,
		OriginY:  y,
		Color:    color,
		Opacity:  opacity,
		ZOrder:   z,
		Tracking: tracking,
	})
}

func (a *textDrawerAdapter) LineHeight(fontSize float32) float32 {
	m := a.engine.FontMetrics(a.fontID, fontSize)
	return m.Ascent + m.Descent
}

// MeasureText returns raw font metrics. Widgets that draw through emitText
// (which applies tracking) must budget with widget.MeasuredWidth instead.
func (a *textDrawerAdapter) MeasureText(text string, fontSize float32) float32 {
	m := a.renderer.Measure(text, font.ShapeOptions{
		FontID:          a.fontID,
		FallbackFontIDs: a.fallbackFontIDs,
		FontSize:        fontSize,
	})
	return m.Width
}

// NewMockEngine creates a fallback font engine for testing when FreeType is unavailable.
func NewMockEngine() font.Engine { return newMockEngine() }

// --- Exported platform factory functions ---
// These allow tests and tools to auto-select the correct platform/backend
// without hard-coding platform-specific imports.

// NewPlatform creates the platform implementation for the current OS.
func NewPlatform() platform.Platform { return newPlatform() }

// CreateBackend creates a render.Backend for the given BackendType.
// Use BackendAuto to auto-select the best available backend.
func CreateBackend(bt BackendType, win platform.Window) (render.Backend, error) {
	return platformCreateBackend(bt, win)
}

// NewFontEngine creates a font engine for the current platform.
// Returns nil if the platform font engine (e.g. FreeType) is unavailable.
func NewFontEngine() font.Engine { return platformNewFontEngine() }

// FallbackFontEngine creates the pure Go outline engine preloaded with the
// platform default font. It returns nil when no usable system font exists.
func FallbackFontEngine() font.Engine {
	fe, err := ttf.NewFromFile(platformDefaultFont())
	if err != nil {
		return nil
	}
	return fe
}

// DefaultFont returns the path to the default system font for the current OS.
func DefaultFont() string { return platformDefaultFont() }

// FallbackFonts returns additional fallback font paths for symbol glyphs.
func FallbackFonts() []string { return platformFallbackFonts() }

// mockEngine is a fallback font engine when FreeType is unavailable.
type mockEngine struct {
	glyphs map[rune]font.GlyphID
	nextG  font.GlyphID
}

func newMockEngine() *mockEngine {
	e := &mockEngine{glyphs: make(map[rune]font.GlyphID), nextG: 1}
	for r := rune(32); r < 127; r++ {
		e.glyphs[r] = e.nextG
		e.nextG++
	}
	for r := rune(0x4E00); r <= rune(0x9FFF); r++ {
		e.glyphs[r] = e.nextG
		e.nextG++
	}
	for r := rune(0x3000); r <= rune(0x303F); r++ {
		e.glyphs[r] = e.nextG
		e.nextG++
	}
	for r := rune(0xFF00); r <= rune(0xFFEF); r++ {
		e.glyphs[r] = e.nextG
		e.nextG++
	}
	e.glyphs['…'] = e.nextG
	e.nextG++
	return e
}

func (e *mockEngine) LoadFont([]byte) (font.ID, error)     { return 1, nil }
func (e *mockEngine) LoadFontFile(string) (font.ID, error) { return 1, nil }
func (e *mockEngine) UnloadFont(font.ID)                   {}
func (e *mockEngine) SetDPIScale(float32)                  {}
func (e *mockEngine) Destroy()                             {}
func (e *mockEngine) Kerning(font.ID, font.GlyphID, font.GlyphID, float32) float32 {
	return 0
}
func (e *mockEngine) FontMetrics(_ font.ID, size float32) font.Metrics {
	return font.Metrics{Ascent: size * 0.8, Descent: size * 0.2, LineHeight: size * 1.2, UnitsPerEm: 1000}
}
func (e *mockEngine) GlyphIndex(_ font.ID, r rune) font.GlyphID { return e.glyphs[r] }
func (e *mockEngine) GlyphMetrics(_ font.ID, _ font.GlyphID, size float32) font.GlyphMetrics {
	adv := size * 0.6
	return font.GlyphMetrics{Width: adv, Height: size, BearingX: 0, BearingY: size * 0.8, Advance: adv}
}
func (e *mockEngine) RasterizeGlyph(_ font.ID, _ font.GlyphID, size float32, sdf bool) (font.GlyphBitmap, error) {
	w, h := int(size*0.6), int(size)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	data := make([]byte, w*h)
	for i := range data {
		data[i] = 255
	}
	return font.GlyphBitmap{Width: w, Height: h, Data: data, SDF: sdf}, nil
}
func (e *mockEngine) HasGlyph(_ font.ID, r rune) bool {
	_, ok := e.glyphs[r]
	return ok
}
func (e *mockEngine) HasColorGlyphs(font.ID) bool { return false }
