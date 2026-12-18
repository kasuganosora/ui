package render

import (
	"errors"
	"sort"

	uimath "github.com/kasuganosora/ui/math"
)

// CommandType identifies the type of render command.
type CommandType uint8

const (
	CmdRect      CommandType = iota + 1 // Filled/stroked rectangle
	CmdText                             // Text run
	CmdImage                            // Textured rectangle
	CmdClip                             // Set scissor rect
	CmdShadow                           // Box shadow (SDF-blurred rounded rect)
	CmdPath                             // Custom path (see render.Path and DrawPath)
	CmdShader                           // Per-pixel program. Software evaluates it; GPU backends skip it.
	CmdTriangles                        // Solid-colour triangle list (logical coordinates)
	CmdBlur                             // Blur the already-painted backdrop inside Bounds
)

// Command is a single render command. Value object.
type Command struct {
	Type    CommandType
	ZOrder  int32
	Opacity float32 // 0..1

	// Used by CmdRect
	Rect *RectCmd
	// Used by CmdText
	Text *TextCmd
	// Used by CmdImage
	Image *ImageCmd
	// Used by CmdClip
	Clip *ClipCmd
	// Used by CmdShadow
	Shadow *ShadowCmd
	// Used by CmdShader
	Shader *ShaderCmd
	// Used by CmdTriangles
	Triangles *TrianglesCmd
	// Used by CmdBlur
	Blur *BlurCmd
}

// BlurCmd blurs everything already painted behind Bounds and darkens it with
// Tint (usually a translucent black scrim). This is a real backdrop blur: the
// current framebuffer is sampled, not a flat colour over the content. All
// values are in logical coordinates; Corners clips the region to a rounded
// rect, and zero radii keep the full rectangle (a window-wide modal scrim).
// Radius is the blur strength, not a corner radius.
type BlurCmd struct {
	Bounds  uimath.Rect
	Radius  float32
	Tint    uimath.Color
	Corners uimath.Corners
}

// TriangleVertex is a solid-colour vertex in logical (layout) coordinates.
// Backends transform it to their own vertex layout; no UV or texture is used.
type TriangleVertex struct {
	X, Y       float32
	R, G, B, A float32
}

// TrianglesCmd is a triangle list: every three vertices form one triangle.
// It carries real geometry (bubble tails, stroked polylines, vector icons)
// instead of the axis-aligned rectangles that CmdRect can express.
type TrianglesCmd struct {
	Vertices []TriangleVertex
}

// RectCmd describes a rectangle draw.
type RectCmd struct {
	Bounds      uimath.Rect
	Corners     uimath.Corners // Corner radii
	FillColor   uimath.Color
	BorderColor uimath.Color
	BorderWidth float32
	// Gradient (optional)
	GradientStart uimath.Color
	GradientEnd   uimath.Color
	GradientAngle float32 // In radians; 0 = no gradient
}

// TextCmd describes a text draw.
type TextCmd struct {
	X, Y     float32
	Glyphs   []GlyphInstance
	Color    uimath.Color
	FontSize float32
	Atlas    TextureHandle // Glyph atlas texture
}

// GlyphInstance describes a single glyph to render from an atlas.
type GlyphInstance struct {
	// Position in screen space (top-left of glyph)
	X, Y float32
	// Size in screen space
	Width, Height float32
	// UV coordinates in the atlas texture
	U0, V0, U1, V1 float32
}

// ImageCmd describes an image draw.
type ImageCmd struct {
	Texture TextureHandle
	SrcRect uimath.Rect // Region in texture (UV space or pixels)
	DstRect uimath.Rect // Destination on screen
	Tint    uimath.Color
	Corners uimath.Corners // Corner radii for rounded image
}

// ShadowCmd describes a CSS box-shadow layer.
// The shadow is rendered as a SDF-blurred rounded rect behind the element.
type ShadowCmd struct {
	Bounds       uimath.Rect    // element's own bounds (logical px)
	Corners      uimath.Corners // element's corner radii (logical px)
	OffsetX      float32        // shadow X offset (logical px)
	OffsetY      float32        // shadow Y offset (logical px)
	BlurRadius   float32        // blur radius (logical px); 0 = hard edge
	SpreadRadius float32        // positive = expand, negative = shrink shadow shape
	Color        uimath.Color   // shadow color (including alpha)
	Inset        bool           // true = inset shadow (rendered inside the element)
}

// ClipCmd sets the scissor rectangle.
type ClipCmd struct {
	Bounds uimath.Rect
}

// ShaderProgram evaluates one sample. uv is 0..1 across the command bounds.
// The software backend calls it once per covered pixel. GPU backends do not.
type ShaderProgram interface {
	Eval(uv uimath.Vec2, uniforms map[string]float32) (uimath.Color, error)
}

// ShaderCmd is a shaded rectangle. Uniforms are copied when the command is recorded.
type ShaderCmd struct {
	Bounds   uimath.Rect
	Program  ShaderProgram
	Uniforms map[string]float32
}

// CommandBuffer collects render commands for a frame.
// Uses arena-style allocation for command structs — zero GC pressure per frame.
type CommandBuffer struct {
	commands  []Command
	overlays  []Command // rendered after all commands, without clip
	clipStack []uimath.Rect

	// Arena pools: grow as needed, reset index to 0 each frame (no allocs after warm-up).
	rectArena     []RectCmd
	rectIdx       int
	textArena     []TextCmd
	textIdx       int
	imageArena    []ImageCmd
	imageIdx      int
	clipArena     []ClipCmd
	clipIdx       int
	shadowArena   []ShadowCmd
	shadowIdx     int
	shaderArena   []ShaderCmd
	shaderIdx     int
	triangleArena []TrianglesCmd
	triangleIdx   int
	blurArena     []BlurCmd
	blurIdx       int
	layerBase     int32
}

// NewCommandBuffer creates an empty command buffer.
func NewCommandBuffer() *CommandBuffer {
	return &CommandBuffer{
		commands:    make([]Command, 0, 256),
		overlays:    make([]Command, 0, 16),
		rectArena:   make([]RectCmd, 0, 128),
		textArena:   make([]TextCmd, 0, 64),
		imageArena:  make([]ImageCmd, 0, 32),
		clipArena:   make([]ClipCmd, 0, 32),
		shadowArena: make([]ShadowCmd, 0, 16),
	}
}

// Reset clears the buffer for reuse. Arena memory is retained for next frame.
func (cb *CommandBuffer) Reset() {
	cb.commands = cb.commands[:0]
	cb.overlays = cb.overlays[:0]
	cb.clipStack = cb.clipStack[:0]
	cb.rectIdx = 0
	cb.textIdx = 0
	cb.imageIdx = 0
	cb.clipIdx = 0
	cb.shadowIdx = 0
	cb.shaderIdx = 0
	cb.triangleIdx = 0
	cb.blurIdx = 0
	cb.layerBase = 0
}

// SetLayerBase offsets later commands into the overlay list. A non-zero base
// is one modal layer: every command drawn while it is set shares that layer,
// and a larger base paints above an earlier one. Draw order inside one base
// stays stable.
func (cb *CommandBuffer) SetLayerBase(z int32) { cb.layerBase = z }

// LayerBase returns the active layer offset.
func (cb *CommandBuffer) LayerBase() int32 { return cb.layerBase }

func (cb *CommandBuffer) place(cmd Command) {
	if cb.layerBase != 0 {
		cmd.ZOrder += cb.layerBase
		cb.overlays = append(cb.overlays, cmd)
		return
	}
	cb.commands = append(cb.commands, cmd)
}

// acquireRect returns a pointer to a RectCmd in the arena.
func (cb *CommandBuffer) acquireRect() *RectCmd {
	if cb.rectIdx >= len(cb.rectArena) {
		cb.rectArena = append(cb.rectArena, RectCmd{})
	}
	p := &cb.rectArena[cb.rectIdx]
	cb.rectIdx++
	return p
}

func (cb *CommandBuffer) acquireText() *TextCmd {
	if cb.textIdx >= len(cb.textArena) {
		cb.textArena = append(cb.textArena, TextCmd{})
	}
	p := &cb.textArena[cb.textIdx]
	cb.textIdx++
	return p
}

func (cb *CommandBuffer) acquireImage() *ImageCmd {
	if cb.imageIdx >= len(cb.imageArena) {
		cb.imageArena = append(cb.imageArena, ImageCmd{})
	}
	p := &cb.imageArena[cb.imageIdx]
	cb.imageIdx++
	return p
}

func (cb *CommandBuffer) acquireClip() *ClipCmd {
	if cb.clipIdx >= len(cb.clipArena) {
		cb.clipArena = append(cb.clipArena, ClipCmd{})
	}
	p := &cb.clipArena[cb.clipIdx]
	cb.clipIdx++
	return p
}

func (cb *CommandBuffer) acquireShader() *ShaderCmd {
	if cb.shaderIdx >= len(cb.shaderArena) {
		cb.shaderArena = append(cb.shaderArena, ShaderCmd{})
	}
	p := &cb.shaderArena[cb.shaderIdx]
	cb.shaderIdx++
	return p
}

// acquireTriangles returns an arena slot with room for n vertices. The
// backing slice is retained across frames so a dense vector frame does not
// allocate on every draw.
func (cb *CommandBuffer) acquireTriangles(n int) *TrianglesCmd {
	if cb.triangleIdx >= len(cb.triangleArena) {
		cb.triangleArena = append(cb.triangleArena, TrianglesCmd{})
	}
	p := &cb.triangleArena[cb.triangleIdx]
	cb.triangleIdx++
	if cap(p.Vertices) < n {
		p.Vertices = make([]TriangleVertex, n)
	} else {
		p.Vertices = p.Vertices[:n]
	}
	return p
}

func (cb *CommandBuffer) acquireBlur() *BlurCmd {
	if cb.blurIdx >= len(cb.blurArena) {
		cb.blurArena = append(cb.blurArena, BlurCmd{})
	}
	p := &cb.blurArena[cb.blurIdx]
	cb.blurIdx++
	return p
}

func (cb *CommandBuffer) acquireShadow() *ShadowCmd {
	if cb.shadowIdx >= len(cb.shadowArena) {
		cb.shadowArena = append(cb.shadowArena, ShadowCmd{})
	}
	p := &cb.shadowArena[cb.shadowIdx]
	cb.shadowIdx++
	return p
}

// DrawRect adds a rectangle draw command.
func (cb *CommandBuffer) DrawRect(cmd RectCmd, zOrder int32, opacity float32) {
	rc := cb.acquireRect()
	*rc = cmd
	cb.place(Command{
		Type:    CmdRect,
		ZOrder:  zOrder,
		Opacity: opacity,
		Rect:    rc,
	})
}

// DrawText adds a text draw command.
func (cb *CommandBuffer) DrawText(cmd TextCmd, zOrder int32, opacity float32) {
	tc := cb.acquireText()
	*tc = cmd
	cb.place(Command{
		Type:    CmdText,
		ZOrder:  zOrder,
		Opacity: opacity,
		Text:    tc,
	})
}

// DrawImage adds an image draw command.
func (cb *CommandBuffer) DrawImage(cmd ImageCmd, zOrder int32, opacity float32) {
	ic := cb.acquireImage()
	*ic = cmd
	cb.place(Command{
		Type:    CmdImage,
		ZOrder:  zOrder,
		Opacity: opacity,
		Image:   ic,
	})
}

// DrawTriangles records a solid-colour triangle list in logical coordinates.
// The slice is copied into the command arena, so the caller may reuse it.
func (cb *CommandBuffer) DrawTriangles(vertices []TriangleVertex, zOrder int32, opacity float32) {
	if len(vertices) < 3 {
		return
	}
	n := len(vertices) - len(vertices)%3
	tc := cb.acquireTriangles(n)
	copy(tc.Vertices, vertices[:n])
	cb.place(Command{
		Type:      CmdTriangles,
		ZOrder:    zOrder,
		Opacity:   opacity,
		Triangles: tc,
	})
}

// DrawBlur blurs the backdrop inside cmd.Bounds and tints it. Emit it after
// the content it should blur and before the modal UI that sits on top.
func (cb *CommandBuffer) DrawBlur(cmd BlurCmd, zOrder int32, opacity float32) {
	// Normalise the radii once, in logical pixels, so every backend sees the
	// same clamped values. Metal's drawBlur already clamped in physical px;
	// doing it here makes the Vulkan / GL / DX fallback scrims match exactly,
	// and a radius larger than the shape cannot invert roundedRectSDF.
	cmd.Corners = cmd.ClampedCorners()
	bc := cb.acquireBlur()
	*bc = cmd
	cb.place(Command{
		Type:    CmdBlur,
		ZOrder:  zOrder,
		Opacity: opacity,
		Blur:    bc,
	})
}

// ClampedCorners caps each corner at half the smaller bound, matching the
// clamp Metal's real blur pass applies before scaling by DPI. Backends that
// build a scrim rect from a BlurCmd (Vulkan/GL/DX fallback) call this too, so
// a BlurCmd that bypassed DrawBlur cannot feed oversized radii into the SDF.
func (cmd BlurCmd) ClampedCorners() uimath.Corners {
	c := cmd.Corners
	maxR := cmd.Bounds.Width
	if cmd.Bounds.Height < maxR {
		maxR = cmd.Bounds.Height
	}
	maxR /= 2
	if maxR < 0 {
		maxR = 0
	}
	clamp := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > maxR {
			return maxR
		}
		return v
	}
	c.TopLeft = clamp(c.TopLeft)
	c.TopRight = clamp(c.TopRight)
	c.BottomRight = clamp(c.BottomRight)
	c.BottomLeft = clamp(c.BottomLeft)
	return c
}

// DrawShader records a per-pixel shader. The software backend evaluates Program
// for each pixel inside the clipped bounds. The call does not evaluate it.
func (cb *CommandBuffer) DrawShader(cmd ShaderCmd, zOrder int32, opacity float32) {
	sc := cb.acquireShader()
	*sc = cmd
	if len(cmd.Uniforms) > 0 {
		copied := make(map[string]float32, len(cmd.Uniforms))
		for k, v := range cmd.Uniforms {
			copied[k] = v
		}
		sc.Uniforms = copied
	}
	cb.place(Command{
		Type:    CmdShader,
		ZOrder:  zOrder,
		Opacity: opacity,
		Shader:  sc,
	})
}

// DrawShadow adds a box-shadow draw command. The shadow is rendered behind
// the element using SDF distance-field blur. Call before DrawRect for the
// same element so the shadow appears beneath it.
func (cb *CommandBuffer) DrawShadow(cmd ShadowCmd, zOrder int32, opacity float32) {
	sc := cb.acquireShadow()
	*sc = cmd
	cb.place(Command{
		Type:    CmdShadow,
		ZOrder:  zOrder,
		Opacity: opacity,
		Shadow:  sc,
	})
}

// DrawOverlayShadow adds a shadow command to the overlay layer. Backends
// submit Commands() and Overlays() as two independently z-sorted batches, so
// a shadow behind a panel painted with DrawOverlay must live in the same
// batch; otherwise the panel is drawn over it regardless of z-order.
func (cb *CommandBuffer) DrawOverlayShadow(cmd ShadowCmd, zOrder int32, opacity float32) {
	sc := cb.acquireShadow()
	*sc = cmd
	cb.overlays = append(cb.overlays, Command{
		Type:    CmdShadow,
		ZOrder:  zOrder + cb.layerBase,
		Opacity: opacity,
		Shadow:  sc,
	})
}

// CurrentClip returns the current active clip rectangle.
// Returns a very large rect if no clip is active (everything visible).
func (cb *CommandBuffer) CurrentClip() uimath.Rect {
	if len(cb.clipStack) > 0 {
		return cb.clipStack[len(cb.clipStack)-1]
	}
	return uimath.NewRect(0, 0, 1e6, 1e6)
}

// PushClip pushes a scissor rectangle, intersecting with any active clip.
func (cb *CommandBuffer) PushClip(bounds uimath.Rect) {
	if len(cb.clipStack) > 0 {
		bounds = cb.clipStack[len(cb.clipStack)-1].Intersection(bounds)
	}
	cb.clipStack = append(cb.clipStack, bounds)
	cc := cb.acquireClip()
	cc.Bounds = bounds
	cb.place(Command{
		Type: CmdClip,
		Clip: cc,
	})
}

// PushClipZ is PushClip with an explicit z-order so a backend that sorts by z
// keeps the clip wrapped around the draws it belongs to.
func (cb *CommandBuffer) PushClipZ(bounds uimath.Rect, z int32) {
	if len(cb.clipStack) > 0 {
		bounds = cb.clipStack[len(cb.clipStack)-1].Intersection(bounds)
	}
	cb.clipStack = append(cb.clipStack, bounds)
	cc := cb.acquireClip()
	cc.Bounds = bounds
	cb.place(Command{Type: CmdClip, ZOrder: z, Clip: cc})
}

// PopClip restores the scissor to the previous clip rect (or full viewport if none).
func (cb *CommandBuffer) PopClip() {
	if len(cb.clipStack) > 0 {
		cb.clipStack = cb.clipStack[:len(cb.clipStack)-1]
	}
	cc := cb.acquireClip()
	if len(cb.clipStack) > 0 {
		cc.Bounds = cb.clipStack[len(cb.clipStack)-1]
	} else {
		cc.Bounds = uimath.NewRect(0, 0, 1e6, 1e6)
	}
	cb.place(Command{
		Type: CmdClip,
		Clip: cc,
	})
}

// PopClipZ is PopClip with an explicit z-order. It must be greater than the
// z-order of the draws issued since the matching PushClipZ.
func (cb *CommandBuffer) PopClipZ(z int32) {
	if len(cb.clipStack) > 0 {
		cb.clipStack = cb.clipStack[:len(cb.clipStack)-1]
	}
	cc := cb.acquireClip()
	if len(cb.clipStack) > 0 {
		cc.Bounds = cb.clipStack[len(cb.clipStack)-1]
	} else {
		cc.Bounds = uimath.NewRect(0, 0, 1e6, 1e6)
	}
	cb.place(Command{Type: CmdClip, ZOrder: z, Clip: cc})
}

// DrawOverlay adds a rect command to the overlay layer.
// Overlays are rendered after all normal commands with no clip applied.
func (cb *CommandBuffer) DrawOverlay(cmd RectCmd, zOrder int32, opacity float32) {
	rc := cb.acquireRect()
	*rc = cmd
	cb.overlays = append(cb.overlays, Command{
		Type:    CmdRect,
		ZOrder:  zOrder + cb.layerBase,
		Opacity: opacity,
		Rect:    rc,
	})
}

// DrawOverlayTextCmd adds a text command to the overlay layer.
func (cb *CommandBuffer) DrawOverlayTextCmd(cmd TextCmd, zOrder int32, opacity float32) {
	tc := cb.acquireText()
	*tc = cmd
	cb.overlays = append(cb.overlays, Command{
		Type:    CmdText,
		ZOrder:  zOrder + cb.layerBase,
		Opacity: opacity,
		Text:    tc,
	})
}

// FrameScope marks a position in the command stream. A composite widget can
// snapshot it at the start of Draw and then transform exactly the commands it
// emitted, including commands produced by its children.
type FrameScope struct {
	commands int
	overlays int
}

// MarkScope snapshots the current command/overlay lengths.
func (cb *CommandBuffer) MarkScope() FrameScope {
	return FrameScope{commands: len(cb.commands), overlays: len(cb.overlays)}
}

// TransformScope translates and fades every command emitted since s. Apple §7
// asks a floating panel to enter and leave along the same anchored path;
// applying one transform to the whole subtree (panel, shadow, glyphs, clips
// and child widgets) keeps that path identical for all of them. With an
// identity transform it is a no-op, so widgets outside a transition are
// unaffected.
func (cb *CommandBuffer) TransformScope(s FrameScope, dx, dy, alpha float32) {
	if dx == 0 && dy == 0 && alpha == 1 {
		return
	}
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	for i := s.commands; i < len(cb.commands); i++ {
		transformCommand(&cb.commands[i], dx, dy, alpha)
	}
	for i := s.overlays; i < len(cb.overlays); i++ {
		transformCommand(&cb.overlays[i], dx, dy, alpha)
	}
}

func transformCommand(cmd *Command, dx, dy, alpha float32) {
	cmd.Opacity *= alpha
	switch cmd.Type {
	case CmdRect:
		if cmd.Rect != nil {
			cmd.Rect.Bounds.X += dx
			cmd.Rect.Bounds.Y += dy
		}
	case CmdShadow:
		if cmd.Shadow != nil {
			cmd.Shadow.Bounds.X += dx
			cmd.Shadow.Bounds.Y += dy
		}
	case CmdImage:
		if cmd.Image != nil {
			cmd.Image.DstRect.X += dx
			cmd.Image.DstRect.Y += dy
		}
	case CmdClip:
		if cmd.Clip != nil {
			cmd.Clip.Bounds.X += dx
			cmd.Clip.Bounds.Y += dy
		}
	case CmdShader:
		if cmd.Shader != nil {
			cmd.Shader.Bounds.X += dx
			cmd.Shader.Bounds.Y += dy
		}
	case CmdBlur:
		if cmd.Blur != nil {
			cmd.Blur.Bounds.X += dx
			cmd.Blur.Bounds.Y += dy
		}
	case CmdTriangles:
		if cmd.Triangles != nil {
			// Vertices live in the arena and are owned by this command, so
			// unlike Glyphs they can be translated in place.
			for i := range cmd.Triangles.Vertices {
				cmd.Triangles.Vertices[i].X += dx
				cmd.Triangles.Vertices[i].Y += dy
			}
		}
	case CmdText:
		if cmd.Text != nil {
			cmd.Text.X += dx
			cmd.Text.Y += dy
			if len(cmd.Text.Glyphs) > 0 {
				// Glyph slices come from the text renderer and may be shared;
				// copy before translating so a transition cannot corrupt them.
				glyphs := make([]GlyphInstance, len(cmd.Text.Glyphs))
				copy(glyphs, cmd.Text.Glyphs)
				for i := range glyphs {
					glyphs[i].X += dx
					glyphs[i].Y += dy
				}
				cmd.Text.Glyphs = glyphs
			}
		}
	}
}

// MoveToOverlay moves commands added after position 'from' (by count of
// commands + overlays) from the main command list into the overlay list,
// overriding their z-order.
func (cb *CommandBuffer) MoveToOverlay(fromLen int, zOrder int32) {
	// fromLen is the value of Len() before the commands were added.
	// Since overlays count is unchanged, the new commands are in cb.commands.
	mainBefore := fromLen - len(cb.overlays)
	if mainBefore < 0 {
		mainBefore = 0
	}
	if mainBefore >= len(cb.commands) {
		return
	}
	for _, c := range cb.commands[mainBefore:] {
		c.ZOrder = zOrder
		cb.overlays = append(cb.overlays, c)
	}
	cb.commands = cb.commands[:mainBefore]
}

// Commands returns the collected commands (read-only view).
func (cb *CommandBuffer) Commands() []Command {
	return cb.commands
}

// Overlays returns the overlay commands (read-only view).
func (cb *CommandBuffer) Overlays() []Command {
	return cb.overlays
}

// StableZOrder returns a copy of cmds sorted by ascending ZOrder.
// Equal orders keep their original sequence. It ignores clip commands, so
// paint submission uses OrderedForPaint instead.
func StableZOrder(cmds []Command) []Command {
	out := append([]Command(nil), cmds...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ZOrder < out[j].ZOrder
	})
	return out
}

// OrderedForPaint records the absolute scissor active when each draw was
// emitted, drops clip commands as ordering barriers, and stable-sorts the
// draws by ZOrder. Layer rank is already part of ZOrder, so a higher layer
// paints later no matter which Draw ran first. Equal z-orders keep emission
// order. Clip commands are then rebuilt wherever the baked scissor changes.
// Nested clips stay with the draws issued inside them because PushClip stores
// the intersected rectangle. Every backend Submit must paint this sequence
// and set the scissor to the clip bounds directly.
func OrderedForPaint(cmds []Command) []Command {
	full := uimath.NewRect(0, 0, 1e6, 1e6)
	type stamped struct {
		cmd  Command
		clip uimath.Rect
	}
	cur := full
	drawn := make([]stamped, 0, len(cmds))
	for _, cmd := range cmds {
		if cmd.Type == CmdClip {
			if cmd.Clip != nil {
				cur = cmd.Clip.Bounds
			}
			continue
		}
		drawn = append(drawn, stamped{cmd: cmd, clip: cur})
	}
	sort.SliceStable(drawn, func(i, j int) bool {
		return drawn[i].cmd.ZOrder < drawn[j].cmd.ZOrder
	})
	out := make([]Command, 0, len(drawn)*2)
	var active uimath.Rect
	have := false
	for _, item := range drawn {
		if !have || item.clip != active {
			bounds := item.clip
			out = append(out, Command{Type: CmdClip, Clip: &ClipCmd{Bounds: bounds}})
			active = bounds
			have = true
		}
		out = append(out, item.cmd)
	}
	return out
}

// ErrShaderGPUUnsupported is returned by GPU backends that receive a shader
// command. They skip the command. Software is the backend that evaluates it.
var ErrShaderGPUUnsupported = errors.New("render: shader command is evaluated by the software backend only")

// ShaderFallback is the explicit GPU-backend path for a shader command.
// Calling it records that the command was seen and not executed.
func ShaderFallback() error { return ErrShaderGPUUnsupported }

// ErrBlurGPUUnsupported is returned by backends that cannot sample their own
// framebuffer. They must still draw the tint so the modal stays legible.
var ErrBlurGPUUnsupported = errors.New("render: backdrop blur unsupported by this backend")

// BlurFallback records that a blur command was seen but only the scrim half
// could be rendered. Backends call it instead of silently ignoring CmdBlur.
func BlurFallback() error { return ErrBlurGPUUnsupported }

// Len returns the number of commands.
func (cb *CommandBuffer) Len() int {
	return len(cb.commands) + len(cb.overlays)
}
