package ui

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/css"
	"github.com/kasuganosora/ui/layout"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/render"
	"github.com/kasuganosora/ui/theme"
	"github.com/kasuganosora/ui/widget"
)

// cssExplicitHeightKey marks an element whose height came from an author CSS
// declaration. AutoLayout reads it through Element.Property.
const cssExplicitHeightKey = "goui.css.explicit-height"

// ParseWarning describes a recoverable HTML parsing issue. An unrecognised
// tag falls back to a Div, so a typo such as <hexviwe> would otherwise render
// as an empty box with no explanation. Hosts can surface Warnings() in a
// console or status bar instead of debugging a silent layout hole.
type ParseWarning struct {
	Tag     string
	Message string
}

// Document represents a parsed HTML document with query capabilities.
type Document struct {
	Root    *widget.Div
	ids     map[string]widget.Widget
	classes map[string][]widget.Widget
	tags    map[string][]widget.Widget

	// warnings collects non-fatal parse problems for the host to inspect.
	warnings []ParseWarning

	// cleanups tracks unsubscribe functions for reactive bindings.
	cleanups []func()

	// data holds template data for interpolation.
	data map[string]interface{}

	// bindings tracks data-bound widgets for reactive updates.
	bindings []*binding

	// sheet is the parsed CSS stylesheet (retained for theme variable injection).
	sheet *css.Stylesheet
}

// binding describes a data-bound relationship between a key and a widget.
type binding struct {
	key    string
	widget widget.Widget
	kind   string // "text", "if", "model"
	tmpl   string // original template string for text bindings
	update func(interface{})
}

// QueryByID returns the widget with the given HTML id attribute, or nil.
func (d *Document) QueryByID(id string) widget.Widget {
	return d.ids[id]
}

// QueryByClass returns all widgets with the given CSS class.
func (d *Document) QueryByClass(class string) []widget.Widget {
	return d.classes[class]
}

// QueryByTag returns all widgets with the given HTML tag name.
func (d *Document) QueryByTag(tag string) []widget.Widget {
	return d.tags[tag]
}

// Warnings returns the non-fatal parse problems recorded while building this
// document. The returned slice is a copy; an empty slice means the markup
// contained no unknown tags.
func (d *Document) Warnings() []ParseWarning {
	out := make([]ParseWarning, len(d.warnings))
	copy(out, d.warnings)
	return out
}

// OnClick binds a click handler to a button identified by HTML id.
func (d *Document) OnClick(id string, fn func()) {
	if btn, ok := d.QueryByID(id).(*widget.Button); ok {
		btn.OnClick(fn)
	}
}

// OnChange binds a change handler to an input/textarea/select identified by HTML id.
// The handler receives the new string value.
func (d *Document) OnChange(id string, fn func(string)) {
	w := d.QueryByID(id)
	if w == nil {
		return
	}
	switch v := w.(type) {
	case *widget.Input:
		v.OnChange(fn)
	case *widget.TextArea:
		v.OnChange(fn)
	case *widget.Select:
		v.OnChange(fn)
	}
}

// OnToggle binds a toggle handler to a checkbox/switch identified by HTML id.
// The handler receives the new boolean value.
func (d *Document) OnToggle(id string, fn func(bool)) {
	w := d.QueryByID(id)
	if w == nil {
		return
	}
	switch v := w.(type) {
	case *widget.Checkbox:
		v.OnChange(fn)
	case *widget.Switch:
		v.OnChange(fn)
	}
}

// On registers an event handler on all elements matching the CSS selector.
// Supported selectors: "#id", ".class", "tag".
func (d *Document) On(selector string, eventType string, handler func(widget.Widget)) {
	widgets := d.QueryAll(selector)
	for _, w := range widgets {
		w := w // capture for closure
		switch eventType {
		case "click":
			if btn, ok := w.(*widget.Button); ok {
				btn.OnClick(func() { handler(w) })
			}
		case "change":
			switch v := w.(type) {
			case *widget.Input:
				v.OnChange(func(string) { handler(w) })
			case *widget.TextArea:
				v.OnChange(func(string) { handler(w) })
			case *widget.Select:
				v.OnChange(func(string) { handler(w) })
			}
		case "toggle":
			switch v := w.(type) {
			case *widget.Checkbox:
				v.OnChange(func(bool) { handler(w) })
			case *widget.Switch:
				v.OnChange(func(bool) { handler(w) })
			}
		}
	}
}

// QueryAll finds widgets matching a simple CSS selector.
// Supported: "#id", ".class", "tag".
func (d *Document) QueryAll(selector string) []widget.Widget {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil
	}
	if strings.HasPrefix(selector, "#") {
		if w := d.ids[selector[1:]]; w != nil {
			return []widget.Widget{w}
		}
		return nil
	}
	if strings.HasPrefix(selector, ".") {
		return d.classes[selector[1:]]
	}
	return d.tags[selector]
}

// Dispose cleans up all event handlers and reactive bindings.
func (d *Document) Dispose() {
	for _, fn := range d.cleanups {
		fn()
	}
	d.cleanups = nil
	d.bindings = nil
	if d.Root != nil {
		d.Root.Destroy()
		d.Root = nil
	}
}

// addCleanup registers a cleanup function.
func (d *Document) addCleanup(fn func()) {
	d.cleanups = append(d.cleanups, fn)
}

// SetData sets template data and triggers re-render of bound elements.
func (d *Document) SetData(key string, value interface{}) {
	if d.data == nil {
		d.data = make(map[string]interface{})
	}
	d.data[key] = value
	for _, b := range d.bindings {
		if b.key == key {
			b.update(value)
		}
	}
}

// GetData retrieves template data.
func (d *Document) GetData(key string) interface{} {
	if d.data == nil {
		return nil
	}
	return d.data[key]
}

// SetTheme injects theme CSS variables into the document's stylesheet.
// This allows CSS rules using var(--ui-*) to pick up the new theme values.
func (d *Document) SetTheme(t *theme.Theme) {
	if d.sheet == nil {
		d.sheet = &css.Stylesheet{Variables: make(map[string]string)}
	}
	if d.sheet.Variables == nil {
		d.sheet.Variables = make(map[string]string)
	}
	for k, v := range t.ToCSSVariables() {
		d.sheet.Variables[k] = v
	}
}

// interpolate replaces {{key}} patterns in a template with data values.
func (d *Document) interpolate(tmpl string) string {
	result := tmpl
	for {
		start := strings.Index(result, "{{")
		if start < 0 {
			break
		}
		end := strings.Index(result[start:], "}}")
		if end < 0 {
			break
		}
		end += start
		key := strings.TrimSpace(result[start+2 : end])
		var replacement string
		if d.data != nil {
			if v, ok := d.data[key]; ok {
				replacement = fmt.Sprint(v)
			}
		}
		result = result[:start] + replacement + result[end+2:]
	}
	return result
}

// isTruthy returns whether a data value is considered truthy.
func isTruthy(v interface{}) bool {
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case bool:
		return val
	case int:
		return val != 0
	case float64:
		return val != 0
	case string:
		return val != ""
	default:
		return true
	}
}

// LoadHTML parses a simple HTML string and builds a widget tree.
// Supported tags: div, span, button, input, p, h1-h6, img, br, a, select, textarea,
// header, footer, aside, main, nav, section, article, space, row, col, layout,
// checkbox, switch, radio, tag, progress, message, empty, loading, tooltip,
// divider, icon, badge, avatar, alert, statistic, rate, skeleton, watermark,
// slider, inputnumber, card, collapse, tabs, dialog, drawer, panel, splitter,
// form, list, table, menu, portal, breadcrumb, pagination, steps, timeline,
// anchor, backtop, colorpicker, datepicker, daterangepicker, cascader,
// treeselect, transfer, autocomplete, taginput, upload, notification,
// popover, popconfirm, contextmenu, calendar, swiper, subwindow, imageviewer,
// richtext, tree/treew.
// Inline styles are parsed from the style attribute.
// If the HTML contains <style> blocks, CSS rules are extracted and applied.
func LoadHTML(tree *core.Tree, cfg *widget.Config, html string) widget.Widget {
	doc := LoadHTMLDocument(tree, cfg, html, "")
	return doc.Root
}

// LoadHTMLWithCSS parses HTML with an external CSS stylesheet.
// The CSS rules are applied to elements based on selectors.
func LoadHTMLWithCSS(tree *core.Tree, cfg *widget.Config, html, cssText string) widget.Widget {
	doc := LoadHTMLDocument(tree, cfg, html, cssText)
	return doc.Root
}

// LoadHTMLDocument parses HTML with optional CSS and returns a Document for querying.
func LoadHTMLDocument(tree *core.Tree, cfg *widget.Config, html, cssText string) *Document {
	if cfg == nil {
		cfg = widget.DefaultConfig()
	}
	var sheet *css.Stylesheet
	if cssText != "" {
		sheet = css.Parse(cssText)
	}
	p := &htmlParser{
		tree:  tree,
		cfg:   cfg,
		src:   html,
		pos:   0,
		sheet: sheet,
		doc: &Document{
			ids:     make(map[string]widget.Widget),
			classes: make(map[string][]widget.Widget),
			tags:    make(map[string][]widget.Widget),
		},
	}
	p.doc.Root = p.parse()
	p.doc.sheet = p.sheet
	return p.doc
}

type htmlParser struct {
	tree  *core.Tree
	cfg   *widget.Config
	src   string
	pos   int
	sheet *css.Stylesheet
	doc   *Document
	// selfClosing is true while parsing a `<tag/>` element. It suppresses body
	// consumption (text, children, closing tag) but must never suppress widget
	// creation: a self-closing tag is an empty element, not a missing one.
	selfClosing bool

	// widgetInfo tracks element info for CSS matching after tree construction.
	widgetInfo []widgetStyleInfo
	// radioGroups maps group name to RadioGroup for radio button grouping.
	radioGroups map[string]*widget.RadioGroup
}

// widgetStyleInfo records a widget and its CSS-matching metadata.
type widgetStyleInfo struct {
	widget    widget.Widget
	tag       string
	id        string
	classes   []string
	inlineCSS string
	ancestors []css.ElementInfo
}

func (p *htmlParser) parse() *widget.Div {
	// Extract <style> blocks before parsing
	p.extractStyleBlocks()

	root := widget.NewDiv(p.tree, p.cfg)
	p.parseChildren(root, nil)

	// Apply CSS rules + inline styles to all collected widgets.
	// Always run: even without <style> rules, inline style= attributes
	// need the full CSS resolver for %, position, overflow, etc.
	p.applyCSS()

	// Re-apply data-if bindings (applyCSS may have overwritten display:none).
	if p.doc != nil {
		for _, b := range p.doc.bindings {
			if b.kind == "if" {
				var val interface{}
				if p.doc.data != nil {
					val = p.doc.data[b.key]
				}
				if !isTruthy(val) {
					s := b.widget.Style()
					s.Display = layout.DisplayNone
					b.widget.SetStyle(s)
				}
			}
		}
	}

	return root
}

// extractStyleBlocks finds and parses all <style>...</style> blocks.
func (p *htmlParser) extractStyleBlocks() {
	src := p.src
	var cssText strings.Builder
	for {
		idx := strings.Index(strings.ToLower(src), "<style")
		if idx < 0 {
			break
		}
		// Find end of opening tag
		closeTag := strings.Index(src[idx:], ">")
		if closeTag < 0 {
			break
		}
		contentStart := idx + closeTag + 1
		endTag := strings.Index(strings.ToLower(src[contentStart:]), "</style>")
		if endTag < 0 {
			break
		}
		cssText.WriteString(src[contentStart : contentStart+endTag])
		cssText.WriteByte('\n')

		// Remove the <style> block from src
		blockEnd := contentStart + endTag + len("</style>")
		src = src[:idx] + src[blockEnd:]
	}
	p.src = src

	if cssText.Len() > 0 {
		parsed := css.Parse(cssText.String())
		if p.sheet == nil {
			p.sheet = parsed
		} else {
			// Merge: append rules and variables
			for k, v := range parsed.Variables {
				p.sheet.Variables[k] = v
			}
			p.sheet.Rules = append(p.sheet.Rules, parsed.Rules...)
		}
	}
}

// containerWidget is any widget that supports AppendChild.
type containerWidget interface {
	widget.Widget
	AppendChild(child widget.Widget)
}

func (p *htmlParser) parseChildren(parent containerWidget, ancestorStack []css.ElementInfo) {
	if p.selfClosing {
		return
	}
	for p.pos < len(p.src) {
		p.skipWhitespace()
		if p.pos >= len(p.src) {
			break
		}
		if p.src[p.pos] == '<' {
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '/' {
				return // closing tag
			}
			// Skip comments
			if p.pos+3 < len(p.src) && p.src[p.pos:p.pos+4] == "<!--" {
				p.skipComment()
				continue
			}
			p.parseElement(parent, ancestorStack)
		} else {
			// Text content
			text := p.readUntil('<')
			text = strings.TrimSpace(text)
			if text != "" {
				if strings.Contains(text, "{{") {
					// Template text — create binding
					rendered := p.doc.interpolate(text)
					t := widget.NewText(p.tree, rendered, p.cfg)
					parent.AppendChild(t)
					p.addTextBinding(t, text)
				} else {
					t := widget.NewText(p.tree, text, p.cfg)
					parent.AppendChild(t)
				}
			}
		}
	}
}

func (p *htmlParser) parseElement(parent containerWidget, ancestors []css.ElementInfo) {
	p.expect('<')
	tag := p.readTagName()
	attrs := p.readAttributes()
	selfClose := false
	if p.pos < len(p.src) && p.src[p.pos] == '/' {
		selfClose = true
		p.pos++
	}
	p.expect('>')

	// Nested parseElement calls save/restore this, so a self-closing parent
	// cannot leak its "no body" state into a following sibling.
	prevSelfClosing := p.selfClosing
	p.selfClosing = selfClose
	defer func() { p.selfClosing = prevSelfClosing }()

	id := attrs["id"]
	classes := strings.Fields(attrs["class"])
	inlineStyle := attrs["style"]

	// Self-closing / void elements
	if p.parseMilestone3(tag, attrs, id, classes, inlineStyle, ancestors, parent, selfClose) {
		return
	}
	switch tag {
	case "br":
		return
	case "img":
		img := widget.NewImg(p.tree, p.cfg)
		if src, ok := attrs["src"]; ok {
			img.SetSrc(src)
		}
		if alt, ok := attrs["alt"]; ok {
			img.SetAlt(alt)
		}
		if w, ok := attrs["width"]; ok {
			if v, err := strconv.ParseFloat(w, 32); err == nil {
				s := img.Style()
				s.Width = layout.Px(float32(v))
				img.SetStyle(s)
			}
		}
		if h, ok := attrs["height"]; ok {
			if v, err := strconv.ParseFloat(h, 32); err == nil {
				s := img.Style()
				s.Height = layout.Px(float32(v))
				img.SetStyle(s)
			}
		}
		applyInlineStyle(img, inlineStyle)
		p.registerWidgetWithAttrs(img, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(img)
		return
	case "input":
		inp := widget.NewInput(p.tree, p.cfg)
		if ph, ok := attrs["placeholder"]; ok {
			inp.SetPlaceholder(ph)
		}
		if v, ok := attrs["value"]; ok {
			inp.SetValue(v)
		}
		if _, ok := attrs["disabled"]; ok {
			inp.SetDisabled(true)
		}
		p.registerWidgetWithAttrs(inp, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(inp)
		return
	case "icon":
		name := attrs["name"]
		ic := widget.NewIcon(p.tree, name, p.cfg)
		p.registerWidget(ic, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(ic)
		return
	case "colorpicker":
		w := widget.NewColorPicker(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "datepicker":
		w := widget.NewDatePicker(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "daterangepicker":
		w := widget.NewDateRangePicker(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "cascader":
		w := widget.NewCascader(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "treeselect":
		w := widget.NewTreeSelect(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "transfer":
		w := widget.NewTransfer(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "taginput":
		w := widget.NewTagInput(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "upload":
		w := widget.NewUpload(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "backtop":
		w := widget.NewBackTop(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "calendar":
		w := widget.NewCalendar(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	case "imageviewer":
		w := widget.NewImageViewer(p.tree, p.cfg)
		p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(w)
		return
	}

	// Void elements are done. Everything else — including `<button/>`,
	// `<table/>` and plain `<div/>` — is still a real widget. Only its body is
	// empty; readTextContent/parseChildren/skipClosingTag honour selfClosing.
	// The old early return here silently dropped every such widget.

	// Build ancestor info for this element (used by children)
	selfInfo := css.ElementInfo{
		Tag:     tag,
		ID:      id,
		Classes: classes,
	}

	switch tag {
	case "button":
		label := p.readTextContent(tag)
		btn := widget.NewButton(p.tree, label, p.cfg)
		if _, ok := attrs["disabled"]; ok {
			btn.SetDisabled(true)
		}
		if v, ok := attrs["variant"]; ok {
			switch v {
			case "secondary", "outline":
				btn.SetVariant(widget.ButtonOutline)
			case "dashed":
				btn.SetVariant(widget.ButtonDashed)
			case "text":
				btn.SetVariant(widget.ButtonText)
			case "link":
				btn.SetVariant(widget.ButtonLink)
			}
		}
		if v, ok := attrs["theme"]; ok {
			switch v {
			case "primary":
				btn.SetTheme(widget.ThemePrimary)
			case "danger":
				btn.SetTheme(widget.ThemeDanger)
			case "warning":
				btn.SetTheme(widget.ThemeWarning)
			case "success":
				btn.SetTheme(widget.ThemeSuccess)
			}
		}
		if _, ok := attrs["ghost"]; ok {
			btn.SetGhost(true)
		}
		if v, ok := attrs["shape"]; ok {
			switch v {
			case "square":
				btn.SetShape(widget.ShapeSquare)
			case "round":
				btn.SetShape(widget.ShapeRound)
			case "circle":
				btn.SetShape(widget.ShapeCircle)
			}
		}
		p.registerWidgetWithAttrs(btn, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(btn)

	case "p", "span":
		text := p.readTextContent(tag)
		rendered := text
		if strings.Contains(text, "{{") {
			rendered = p.doc.interpolate(text)
		}
		t := widget.NewText(p.tree, rendered, p.cfg)
		applyTextStyle(t, inlineStyle)
		p.registerWidgetWithAttrs(t, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(t)
		if strings.Contains(text, "{{") {
			p.addTextBinding(t, text)
		}

	case "a":
		text := p.readTextContent(tag)
		href := attrs["href"]
		lnk := widget.NewLink(p.tree, text, href, p.cfg)
		p.registerWidgetWithAttrs(lnk, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(lnk)

	case "h1", "h2", "h3", "h4", "h5", "h6":
		text := p.readTextContent(tag)
		rendered := text
		if strings.Contains(text, "{{") {
			rendered = p.doc.interpolate(text)
		}
		t := widget.NewText(p.tree, rendered, p.cfg)
		level := int(tag[1] - '0')
		sizes := []float32{32, 28, 24, 20, 16, 14}
		if level >= 1 && level <= 6 {
			t.SetFontSize(sizes[level-1])
		}
		p.registerWidgetWithAttrs(t, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(t)
		if strings.Contains(text, "{{") {
			p.addTextBinding(t, text)
		}

	case "select":
		p.readTextContent(tag) // consume content
		sel := widget.NewSelect(p.tree, nil, p.cfg)
		p.registerWidgetWithAttrs(sel, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(sel)

	case "textarea":
		text := p.readTextContent(tag)
		ta := widget.NewTextArea(p.tree, p.cfg)
		ta.SetValue(text)
		if ph, ok := attrs["placeholder"]; ok {
			ta.SetPlaceholder(ph)
		}
		if r, ok := attrs["rows"]; ok {
			if n, err := strconv.Atoi(r); err == nil {
				ta.SetRows(n)
			}
		}
		p.registerWidgetWithAttrs(ta, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(ta)

	case "hexview":
		// A virtualised hex viewport. `data` is a whitespace-tolerant hex dump;
		// the element's text content (or `text`) is taken as literal bytes.
		// Both forms keep the widget usable without extra Go glue code.
		var literal string
		if !selfClose {
			literal = p.readTextContent(tag)
		}
		hv := widget.NewHexView(p.tree, p.cfg)
		switch {
		case attrs["data"] != "":
			hv.SetData(parseHexBytes(attrs["data"]))
		case attrs["text"] != "":
			hv.SetData([]byte(attrs["text"]))
		case literal != "":
			hv.SetData([]byte(literal))
		}
		if v, ok := attrs["bytes-per-row"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				hv.SetBytesPerRow(n)
			}
		}
		if v, ok := attrs["editable"]; ok {
			hv.SetEditable(htmlBoolAttr(v))
		}
		if v, ok := attrs["ascii"]; ok {
			hv.SetShowASCII(htmlBoolAttr(v))
		}
		p.registerWidgetWithAttrs(hv, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(hv)

	case "plaintextview":
		// Read-only, virtualised, line-preserving text surface. Unlike
		// <textarea>, this is not an input and never reflows the payload.
		var literal string
		if !selfClose {
			literal = p.readTextContent(tag)
		}
		pv := widget.NewPlainTextView(p.tree, p.cfg)
		if v := attrs["text"]; v != "" {
			pv.SetText(v)
		} else if literal != "" {
			pv.SetText(literal)
		}
		if v, ok := attrs["line-numbers"]; ok {
			pv.SetShowLineNumbers(htmlBoolAttr(v))
		}
		if v, ok := attrs["case-sensitive"]; ok {
			pv.SetCaseSensitive(htmlBoolAttr(v))
		}
		p.registerWidgetWithAttrs(pv, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(pv)

	// --- Layout semantic tags ---
	case "layout":
		l := widget.NewLayout(p.tree, p.cfg)
		applyLayoutBgColor(l, inlineStyle)
		p.registerWidgetWithAttrs(l, tag, id, classes, inlineStyle, ancestors, attrs)
		// Layout uses Div embedding, so we cast to *Div for parseChildren
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(l, childAncestors)
		parent.AppendChild(l)
		p.skipClosingTag(tag)

	case "header":
		h := widget.NewHeader(p.tree, p.cfg)
		if v, ok := attrs["height"]; ok {
			if n, err := parsePx(v); err == nil {
				h.SetHeight(n)
			}
		}
		applyHeaderBgColor(h, inlineStyle)
		p.registerWidgetWithAttrs(h, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(h, childAncestors)
		parent.AppendChild(h)
		p.skipClosingTag(tag)

	case "footer":
		f := widget.NewFooter(p.tree, p.cfg)
		applyFooterBgColor(f, inlineStyle)
		p.registerWidgetWithAttrs(f, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(f, childAncestors)
		parent.AppendChild(f)
		p.skipClosingTag(tag)

	case "aside":
		a := widget.NewAside(p.tree, p.cfg)
		if v, ok := attrs["width"]; ok {
			if n, err := parsePx(v); err == nil {
				a.SetWidth(n)
			}
		}
		applyAsideBgColor(a, inlineStyle)
		p.registerWidgetWithAttrs(a, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(a, childAncestors)
		parent.AppendChild(a)
		p.skipClosingTag(tag)

	case "main":
		c := widget.NewContent(p.tree, p.cfg)
		applyContentBgColor(c, inlineStyle)
		p.registerWidgetWithAttrs(c, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(c, childAncestors)
		parent.AppendChild(c)
		p.skipClosingTag(tag)

	case "space":
		s := widget.NewSpace(p.tree, p.cfg)
		if v, ok := attrs["gap"]; ok {
			if n, err := parsePx(v); err == nil {
				s.SetGap(n)
			}
		}
		p.registerWidgetWithAttrs(s, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(s, childAncestors)
		parent.AppendChild(s)
		p.skipClosingTag(tag)

	case "row":
		r := widget.NewRow(p.tree, p.cfg)
		if v, ok := attrs["gutter"]; ok {
			if n, err := parsePx(v); err == nil {
				r.SetGutter(n)
			}
		}
		p.registerWidgetWithAttrs(r, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(r, childAncestors)
		parent.AppendChild(r)
		p.skipClosingTag(tag)

	case "col":
		span := 1
		if v, ok := attrs["span"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				span = n
			}
		}
		c := widget.NewCol(p.tree, span, p.cfg)
		p.registerWidgetWithAttrs(c, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(c, childAncestors)
		parent.AppendChild(c)
		p.skipClosingTag(tag)

	// --- Custom widget tags ---
	case "checkbox":
		label := p.readTextContent(tag)
		cb := widget.NewCheckbox(p.tree, label, p.cfg)
		if _, ok := attrs["checked"]; ok {
			cb.SetChecked(true)
		}
		if _, ok := attrs["disabled"]; ok {
			cb.SetDisabled(true)
		}
		p.registerWidgetWithAttrs(cb, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(cb)

	case "switch":
		p.readTextContent(tag) // consume
		sw := widget.NewSwitch(p.tree, p.cfg)
		if _, ok := attrs["checked"]; ok {
			sw.SetValue(true)
		}
		if _, ok := attrs["disabled"]; ok {
			sw.SetDisabled(true)
		}
		p.registerWidgetWithAttrs(sw, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(sw)

	case "radio":
		label := p.readTextContent(tag)
		r := widget.NewRadio(p.tree, label, p.cfg)
		if _, ok := attrs["checked"]; ok {
			r.SetChecked(true)
		}
		// Group radios by group attribute
		group := attrs["group"]
		if group == "" {
			group = "_default"
		}
		if p.radioGroups == nil {
			p.radioGroups = make(map[string]*widget.RadioGroup)
		}
		rg, ok := p.radioGroups[group]
		if !ok {
			rg = widget.NewRadioGroup()
			p.radioGroups[group] = rg
		}
		rg.Add(r)
		p.registerWidgetWithAttrs(r, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(r)

	case "tag":
		label := p.readTextContent(tag)
		tg := widget.NewTag(p.tree, label, p.cfg)
		if v, ok := attrs["type"]; ok {
			switch v {
			case "success":
				tg.SetTheme(widget.TagThemeSuccess)
			case "warning":
				tg.SetTheme(widget.TagThemeWarning)
			case "error":
				tg.SetTheme(widget.TagThemeDanger)
			case "processing":
				tg.SetTheme(widget.TagThemePrimary)
			}
		}
		p.registerWidgetWithAttrs(tg, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(tg)

	case "progress":
		p.readTextContent(tag) // consume
		pg := widget.NewProgress(p.tree, p.cfg)
		if v, ok := attrs["percent"]; ok {
			if n, err := parsePx(v); err == nil {
				pg.SetPercentage(n)
			}
		}
		p.registerWidgetWithAttrs(pg, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(pg)

	case "message":
		text := p.readTextContent(tag)
		msg := widget.NewMessage(p.tree, text, p.cfg)
		if v, ok := attrs["type"]; ok {
			switch v {
			case "success":
				msg.SetTheme(widget.MessageThemeSuccess)
			case "warning":
				msg.SetTheme(widget.MessageThemeWarning)
			case "error":
				msg.SetTheme(widget.MessageThemeError)
			}
		}
		p.registerWidgetWithAttrs(msg, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(msg)

	case "empty":
		p.readTextContent(tag) // consume
		e := widget.NewEmpty(p.tree, p.cfg)
		p.registerWidgetWithAttrs(e, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(e)

	case "loading":
		p.readTextContent(tag) // consume
		l := widget.NewLoading(p.tree, p.cfg)
		if v, ok := attrs["tip"]; ok {
			l.SetText(v)
		}
		p.registerWidgetWithAttrs(l, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(l)

	case "tooltip":
		text := p.readTextContent(tag)
		// Tooltip attaches to the previous sibling
		children := parent.Children()
		if len(children) > 0 {
			anchorID := children[len(children)-1].ElementID()
			widget.NewTooltip(p.tree, text, anchorID, p.cfg)
		}

	// --- Simple widgets (text content) ---
	case "divider":
		p.readTextContent(tag)
		dv := widget.NewDivider(p.tree, p.cfg)
		if v, ok := attrs["layout"]; ok && v == "vertical" {
			dv.SetLayout(widget.DividerVertical)
		}
		if _, ok := attrs["dashed"]; ok {
			dv.SetDashed(true)
		}
		if v, ok := attrs["content"]; ok {
			dv.SetContent(v)
		}
		p.registerWidget(dv, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(dv)

	case "badge":
		p.readTextContent(tag)
		bg := widget.NewBadge(p.tree, p.cfg)
		if v, ok := attrs["count"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				bg.SetCount(n)
			}
		}
		if _, ok := attrs["dot"]; ok {
			bg.SetDot(true)
		}
		if v, ok := attrs["max-count"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				bg.SetMaxCount(n)
			}
		}
		p.registerWidget(bg, tag, id, classes, inlineStyle, ancestors)
		children := parent.Children()
		if len(children) > 0 {
			bg.AppendChild(children[len(children)-1])
		}
		parent.AppendChild(bg)

	case "avatar":
		p.readTextContent(tag)
		av := widget.NewAvatar(p.tree, p.cfg)
		if v, ok := attrs["shape"]; ok && v == "square" {
			av.SetShape(widget.AvatarSquare)
		}
		if v, ok := attrs["size"]; ok {
			switch v {
			case "small":
				av.SetSize(widget.SizeSmall)
			case "large":
				av.SetSize(widget.SizeLarge)
			}
		}
		if v, ok := attrs["content"]; ok {
			av.SetContent(v)
		}
		if v, ok := attrs["image"]; ok {
			av.SetImagePath(v)
		}
		p.registerWidget(av, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(av)

	case "alert":
		msg := p.readTextContent(tag)
		al := widget.NewAlert(p.tree, msg, p.cfg)
		if v, ok := attrs["theme"]; ok {
			switch v {
			case "success":
				al.SetTheme(widget.AlertThemeSuccess)
			case "warning":
				al.SetTheme(widget.AlertThemeWarning)
			case "error":
				al.SetTheme(widget.AlertThemeError)
			case "info":
				al.SetTheme(widget.AlertThemeInfo)
			}
		}
		if v, ok := attrs["title"]; ok {
			al.SetTitle(v)
		}
		if _, ok := attrs["closable"]; ok {
			al.SetCloseBtn(true)
		}
		p.registerWidget(al, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(al)

	case "statistic":
		p.readTextContent(tag)
		title := attrs["title"]
		value := attrs["value"]
		st := widget.NewStatistic(p.tree, title, value, p.cfg)
		if v, ok := attrs["prefix"]; ok {
			st.SetPrefix(v)
		}
		if v, ok := attrs["suffix"]; ok {
			st.SetSuffix(v)
		}
		if v, ok := attrs["trend"]; ok {
			switch v {
			case "up":
				st.SetTrend(widget.TrendIncrease)
			case "down":
				st.SetTrend(widget.TrendDecrease)
			}
		}
		p.registerWidget(st, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(st)

	case "rate":
		p.readTextContent(tag)
		rt := widget.NewRate(p.tree, p.cfg)
		if v, ok := attrs["value"]; ok {
			if n, err := parsePx(v); err == nil {
				rt.SetValue(n)
			}
		}
		if v, ok := attrs["count"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				rt.SetCount(n)
			}
		}
		if _, ok := attrs["disabled"]; ok {
			rt.SetDisabled(true)
		}
		p.registerWidget(rt, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(rt)

	case "skeleton":
		p.readTextContent(tag)
		sk := widget.NewSkeleton(p.tree, p.cfg)
		if v, ok := attrs["rows"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				sk.SetRows(n)
			}
		}
		if _, ok := attrs["avatar"]; ok {
			sk.SetAvatar(true)
		}
		if _, ok := attrs["loading"]; ok {
			sk.SetLoading(true)
		}
		p.registerWidget(sk, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(sk)

	case "watermark":
		p.readTextContent(tag)
		wmText := attrs["text"]
		wm := widget.NewWatermark(p.tree, wmText, p.cfg)
		p.registerWidget(wm, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(wm)

	case "slider":
		p.readTextContent(tag)
		sl := widget.NewSlider(p.tree, p.cfg)
		if v, ok := attrs["min"]; ok {
			if n, err := parsePx(v); err == nil {
				sl.SetMin(n)
			}
		}
		if v, ok := attrs["max"]; ok {
			if n, err := parsePx(v); err == nil {
				sl.SetMax(n)
			}
		}
		if v, ok := attrs["value"]; ok {
			if n, err := parsePx(v); err == nil {
				sl.SetValue(n)
			}
		}
		if v, ok := attrs["step"]; ok {
			if n, err := parsePx(v); err == nil {
				sl.SetStep(n)
			}
		}
		if _, ok := attrs["disabled"]; ok {
			sl.SetDisabled(true)
		}
		p.registerWidget(sl, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(sl)

	case "inputnumber":
		p.readTextContent(tag)
		in := widget.NewInputNumber(p.tree, p.cfg)
		if v, ok := attrs["value"]; ok {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				in.SetValue(n)
			}
		}
		if v, ok := attrs["min"]; ok {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				in.SetMin(n)
			}
		}
		if v, ok := attrs["max"]; ok {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				in.SetMax(n)
			}
		}
		if v, ok := attrs["step"]; ok {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				in.SetStep(n)
			}
		}
		if _, ok := attrs["disabled"]; ok {
			in.SetDisabled(true)
		}
		if v, ok := attrs["placeholder"]; ok {
			in.SetPlaceholder(v)
		}
		p.registerWidget(in, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(in)

	case "autocomplete":
		p.readTextContent(tag)
		ac := widget.NewAutoComplete(p.tree, p.cfg)
		if v, ok := attrs["placeholder"]; ok {
			ac.SetText(v)
		}
		p.registerWidget(ac, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(ac)

	case "notification":
		p.readTextContent(tag)
		ntTitle := attrs["title"]
		ntContent := attrs["content"]
		nt := widget.NewNotification(p.tree, ntTitle, ntContent, p.cfg)
		p.registerWidget(nt, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(nt)

	case "pagination":
		p.readTextContent(tag)
		pg := widget.NewPagination(p.tree, p.cfg)
		if v, ok := attrs["total"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				pg.SetTotal(n)
			}
		}
		if v, ok := attrs["page-size"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				pg.SetPageSize(n)
			}
		}
		if v, ok := attrs["current"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				pg.SetCurrent(n)
			}
		}
		p.registerWidget(pg, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(pg)

	// --- Container widgets ---
	case "card":
		cd := widget.NewCard(p.tree, p.cfg)
		if v, ok := attrs["title"]; ok {
			cd.SetTitle(v)
		}
		if _, ok := attrs["bordered"]; ok {
			cd.SetBordered(true)
		}
		if _, ok := attrs["shadow"]; ok {
			cd.SetShadow(true)
		}
		p.registerWidget(cd, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(cd, childAncestors)
		parent.AppendChild(cd)
		p.skipClosingTag(tag)

	case "collapse":
		cl := widget.NewCollapse(p.tree, p.cfg)
		if _, ok := attrs["accordion"]; ok {
			cl.SetExpandMutex(true)
		}
		if _, ok := attrs["expand-mutex"]; ok {
			cl.SetExpandMutex(true)
		}
		if _, ok := attrs["borderless"]; ok {
			cl.SetBorderless(true)
		}
		p.registerWidget(cl, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(cl, childAncestors)
		parent.AppendChild(cl)
		p.skipClosingTag(tag)

	case "tabs":
		tb := widget.NewTabs(p.tree, nil, p.cfg)
		p.registerWidget(tb, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(tb, childAncestors)
		parent.AppendChild(tb)
		p.skipClosingTag(tag)

	case "dialog":
		dlTitle := attrs["title"]
		dl := widget.NewDialog(p.tree, dlTitle, p.cfg)
		if v, ok := attrs["width"]; ok {
			if n, err := parsePx(v); err == nil {
				dl.SetWidth(n)
			}
		}
		if _, ok := attrs["visible"]; ok {
			dl.Open()
		}
		p.registerWidget(dl, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(dl, childAncestors)
		parent.AppendChild(dl)
		p.skipClosingTag(tag)

	case "drawer":
		drTitle := attrs["title"]
		dr := widget.NewDrawer(p.tree, drTitle, p.cfg)
		if v, ok := attrs["placement"]; ok {
			switch v {
			case "left":
				dr.SetPlacement(widget.DrawerLeft)
			case "right":
				dr.SetPlacement(widget.DrawerRight)
			case "top":
				dr.SetPlacement(widget.DrawerTop)
			case "bottom":
				dr.SetPlacement(widget.DrawerBottom)
			}
		}
		if _, ok := attrs["visible"]; ok {
			dr.Open()
		}
		p.registerWidget(dr, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(dr, childAncestors)
		parent.AppendChild(dr)
		p.skipClosingTag(tag)

	case "panel":
		pnTitle := attrs["title"]
		pn := widget.NewPanel(p.tree, pnTitle, p.cfg)
		p.registerWidget(pn, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(pn, childAncestors)
		parent.AppendChild(pn)
		p.skipClosingTag(tag)

	case "splitter":
		sp := widget.NewSplitter(p.tree, p.cfg)
		p.registerWidget(sp, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(sp, childAncestors)
		parent.AppendChild(sp)
		p.skipClosingTag(tag)

	case "form":
		fm := widget.NewForm(p.tree, p.cfg)
		p.registerWidget(fm, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(fm, childAncestors)
		parent.AppendChild(fm)
		p.skipClosingTag(tag)

	case "list":
		ls := widget.NewList(p.tree, p.cfg)
		if _, ok := attrs["selectable"]; ok {
			ls.SetSelectable(true)
			ls.SetBordered(false)
			ls.SetSplit(false)
		}
		if v, ok := attrs["value"]; ok {
			ls.SetSelectedValue(v)
		}
		if v, ok := attrs["item-height"]; ok {
			if h, err := parsePx(v); err == nil && h > 0 {
				ls.SetItemHeight(h)
			}
		}
		// Parse <list-item> children inline
		items := p.parseListItems(tag)
		if len(items) > 0 {
			ls.SetItems(items)
		}
		p.registerWidgetWithAttrs(ls, tag, id, classes, inlineStyle, ancestors, attrs)
		parent.AppendChild(ls)

	case "table":
		tbl := widget.NewTable(p.tree, nil, p.cfg)
		p.registerWidget(tbl, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(tbl, childAncestors)
		parent.AppendChild(tbl)
		p.skipClosingTag(tag)

	case "menu":
		mn := widget.NewMenu(p.tree, p.cfg)
		p.registerWidget(mn, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(mn, childAncestors)
		parent.AppendChild(mn)
		p.skipClosingTag(tag)

	case "portal":
		pt := widget.NewPortal(p.tree, p.cfg)
		p.registerWidget(pt, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(pt, childAncestors)
		parent.AppendChild(pt)
		p.skipClosingTag(tag)

	case "contextmenu":
		cm := widget.NewContextMenu(p.tree, p.cfg)
		p.registerWidget(cm, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(cm, childAncestors)
		parent.AppendChild(cm)
		p.skipClosingTag(tag)

	case "swiper":
		sw := widget.NewSwiper(p.tree, p.cfg)
		p.registerWidget(sw, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(sw, childAncestors)
		parent.AppendChild(sw)
		p.skipClosingTag(tag)

	case "richtext":
		rtw := widget.NewRichText(p.tree, p.cfg)
		p.registerWidget(rtw, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(rtw, childAncestors)
		parent.AppendChild(rtw)
		p.skipClosingTag(tag)

	case "treew", "tree":
		tw := widget.NewTree(p.tree, p.cfg)
		p.registerWidget(tw, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(tw, childAncestors)
		parent.AppendChild(tw)
		p.skipClosingTag(tag)

	// --- Navigation widgets ---
	case "breadcrumb":
		bc := widget.NewBreadcrumb(p.tree, p.cfg)
		p.registerWidget(bc, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(bc, childAncestors)
		parent.AppendChild(bc)
		p.skipClosingTag(tag)

	case "steps":
		stw := widget.NewSteps(p.tree, p.cfg)
		if v, ok := attrs["current"]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				stw.SetCurrent(n)
			}
		}
		p.registerWidget(stw, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(stw, childAncestors)
		parent.AppendChild(stw)
		p.skipClosingTag(tag)

	case "timeline":
		tl := widget.NewTimeline(p.tree, p.cfg)
		p.registerWidget(tl, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(tl, childAncestors)
		parent.AppendChild(tl)
		p.skipClosingTag(tag)

	case "anchor":
		an := widget.NewAnchor(p.tree, p.cfg)
		p.registerWidget(an, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(an, childAncestors)
		parent.AppendChild(an)
		p.skipClosingTag(tag)

	case "subwindow":
		swTitle := attrs["title"]
		sww := widget.NewSubWindow(p.tree, swTitle, p.cfg)
		p.registerWidget(sww, tag, id, classes, inlineStyle, ancestors)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(sww, childAncestors)
		parent.AppendChild(sww)
		p.skipClosingTag(tag)

	// --- Popover-like widgets ---
	case "popover":
		p.readTextContent(tag)
		pv := widget.NewPopover(p.tree, p.cfg)
		if v, ok := attrs["title"]; ok {
			pv.SetTitle(v)
		}
		p.registerWidget(pv, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(pv)

	case "popconfirm":
		p.readTextContent(tag)
		pcTitle := attrs["title"]
		pc := widget.NewPopconfirm(p.tree, pcTitle, p.cfg)
		p.registerWidget(pc, tag, id, classes, inlineStyle, ancestors)
		parent.AppendChild(pc)

	default: // div, nav, section, article, and unknown tags
		if !isGenericHTMLTag(tag) && p.doc != nil {
			p.doc.warnings = append(p.doc.warnings, ParseWarning{
				Tag:     tag,
				Message: fmt.Sprintf("unknown tag <%s> fell back to <div>", tag),
			})
		}
		d := widget.NewDiv(p.tree, p.cfg)
		applyDivStyle(d, inlineStyle)
		if len(classes) > 0 {
			p.tree.SetClasses(d.ElementID(), classes)
		}
		if id != "" {
			p.tree.SetProperty(d.ElementID(), "id", id)
		}
		p.registerWidgetWithAttrs(d, tag, id, classes, inlineStyle, ancestors, attrs)
		childAncestors := append([]css.ElementInfo{selfInfo}, ancestors...)
		p.parseChildren(d, childAncestors)
		parent.AppendChild(d)
		p.skipClosingTag(tag)
	}
}

// registerWidget stores widget info for CSS application and indexes it for querying.
func (p *htmlParser) parseMilestone3(tag string, attrs map[string]string, id string, classes []string, inlineStyle string, ancestors []css.ElementInfo, parent containerWidget, selfClose bool) bool {
	var w widget.Widget
	switch tag {
	case "meter":
		m := widget.NewMeter(p.tree, p.cfg)
		if v, ok := attrs["value"]; ok {
			if n, err := strconv.ParseFloat(v, 32); err == nil {
				m.SetValue(float32(n))
			}
		}
		w = m
	case "holdtoconfirm":
		w = widget.NewHoldToConfirm(p.tree, attrs["label"], p.cfg)
	case "togglebutton":
		w = widget.NewToggleButton(p.tree, attrs["label"], p.cfg)
	case "imagecompare":
		w = widget.NewImageCompare(p.tree, p.cfg)
	case "otpinput":
		n := 4
		if v, ok := attrs["length"]; ok {
			if parsed, err := strconv.Atoi(v); err == nil {
				n = parsed
			}
		}
		w = widget.NewOtpInput(p.tree, n, p.cfg)
	case "scrollbar":
		w = widget.NewScrollbar(p.tree, p.cfg)
	case "togglegroup":
		w = widget.NewToggleGroup(p.tree, p.cfg)
	case "toolbar":
		w = widget.NewToolbar(p.tree, p.cfg)
	case "hovercard":
		w = widget.NewHoverCard(p.tree, p.cfg)
	case "combobox":
		w = widget.NewCombobox(p.tree, nil, p.cfg)
	case "suggestlist":
		w = widget.NewSuggestList(p.tree, p.cfg)
	case "command":
		w = widget.NewCommand(p.tree, p.cfg)
	case "commanddialog":
		w = widget.NewCommandDialog(p.tree, p.cfg)
	case "emojipicker":
		w = widget.NewEmojiPicker(p.tree, p.cfg)
	case "navstack":
		w = widget.NewNav(p.tree, p.cfg)
	case "formsection":
		w = widget.NewFormSection(p.tree, attrs["title"], p.cfg)
	case "formrow":
		w = widget.NewFormRow(p.tree, p.cfg)
	case "formfield":
		w = widget.NewFormField(p.tree, attrs["label"], p.cfg)
	case "plainshell":
		s := widget.NewPlainShell(p.tree, p.cfg)
		s.SetTitle(attrs["title"])
		w = s
	case "sidebar":
		w = widget.NewSidebar(p.tree, p.cfg)
	case "sidebarshell":
		w = widget.NewSidebarShell(p.tree, p.cfg)
	case "tabshell":
		w = widget.NewTabShell(p.tree, p.cfg)
	case "settings":
		w = widget.NewSettings(p.tree, p.cfg)
	case "settingsdialog":
		w = widget.NewSettingsDialog(p.tree, p.cfg)
	case "camera":
		w = widget.NewCamera(p.tree, p.cfg)
	case "plot":
		w = widget.NewPlot(p.tree, p.cfg)
	case "datatable":
		w = widget.NewDataTable(p.tree, nil, p.cfg)
	case "textview":
		tv := widget.NewTextView(p.tree, p.cfg)
		if md := attrs["markdown"]; md != "" {
			tv.SetMarkdown(md)
		}
		w = tv
	case "flow":
		w = widget.NewFlow(p.tree, p.cfg)
	case "filepicker":
		w = widget.NewFilePicker(p.tree, p.cfg)
	case "commitgraph":
		w = widget.NewCommitGraph(p.tree, p.cfg)
	case "diagram":
		w = widget.NewDiagram(p.tree, p.cfg)
	case "editor":
		w = widget.NewEditor(p.tree, p.cfg)
	case "diffview":
		w = widget.NewDiffView(p.tree, p.cfg)
	case "richeditor":
		w = widget.NewRichEditor(p.tree, p.cfg)
	case "formula":
		w = widget.NewFormula(p.tree, p.cfg)
	case "chat":
		w = widget.NewChat(p.tree, p.cfg)
	case "docklayout":
		w = widget.NewDockLayout(p.tree, p.cfg)
	case "terminal":
		w = widget.NewTerminal(p.tree, p.cfg)
	case "descriptions":
		d := widget.NewDescriptions(p.tree, p.cfg)
		d.SetTitle(attrs["title"])
		if n := htmlIntAttr(attrs, "columns", 0); n > 0 {
			d.SetColumns(n)
		}
		if v, ok := attrs["bordered"]; ok {
			d.SetBordered(htmlBoolAttr(v))
		}
		for _, item := range parseDescriptionItems(attrs["items"]) {
			d.AddItem(item)
		}
		w = d
	case "menubar":
		mb := widget.NewMenuBar(p.tree, p.cfg)
		if h := htmlFloatAttr(attrs, "height", 0); h > 0 {
			mb.SetHeight(h)
		}
		for _, label := range splitTagList(attrs["items"]) {
			mb.AddItem(widget.MenuBarItem{Label: label})
		}
		w = mb
	case "rangeinput":
		minV := htmlFloatAttr(attrs, "min", 0)
		maxV := htmlFloatAttr(attrs, "max", 100)
		if maxV <= minV {
			maxV = minV + 1
		}
		ri := widget.NewRangeInput(p.tree, minV, maxV, p.cfg)
		if _, ok := attrs["low"]; ok {
			low := htmlFloatAttr(attrs, "low", minV)
			high := htmlFloatAttr(attrs, "high", maxV)
			if high < low {
				high = low
			}
			ri.SetRange(low, high)
		}
		if step := htmlFloatAttr(attrs, "step", 0); step > 0 {
			ri.SetStep(step)
		}
		w = ri
	case "timepicker":
		tp := widget.NewTimePicker(p.tree, p.cfg)
		if v, ok := attrs["value"]; ok {
			if h, m, s, ok := parseTimeValue(v); ok {
				tp.SetTime(h, m, s)
			}
		}
		if v, ok := attrs["seconds"]; ok {
			tp.SetShowSeconds(htmlBoolAttr(v))
		}
		if v, ok := attrs["open"]; ok {
			tp.SetOpen(htmlBoolAttr(v))
		}
		w = tp
	case "virtualgrid":
		cols := htmlIntAttr(attrs, "cols", 1)
		if cols < 1 {
			cols = 1
		}
		rows := htmlIntAttr(attrs, "rows", 0)
		vg := widget.NewVirtualGrid(p.tree, cols, rows, p.cfg)
		cw := htmlFloatAttr(attrs, "cell-width", 0)
		ch := htmlFloatAttr(attrs, "cell-height", 0)
		if cw > 0 || ch > 0 {
			if cw <= 0 {
				cw = 100
			}
			if ch <= 0 {
				ch = 100
			}
			vg.SetCellSize(cw, ch)
		}
		if gap := htmlFloatAttr(attrs, "gap", -1); gap >= 0 {
			vg.SetGap(gap)
		}
		w = vg
	case "virtuallist":
		vl := widget.NewVirtualList(p.tree, p.cfg)
		vl.SetItemCount(htmlIntAttr(attrs, "count", 0))
		if h := htmlFloatAttr(attrs, "item-height", 0); h > 0 {
			vl.SetItemHeight(h)
		}
		// A virtualised surface with no renderer draws nothing at all. Give a
		// declarative tag a visible striped row so it is usable on its own;
		// hosts can replace it afterwards via SetRenderItem.
		vl.SetRenderItem(defaultVirtualListItemRenderer(p.cfg))
		w = vl
	default:
		return false
	}
	p.registerWidget(w, tag, id, classes, inlineStyle, ancestors)
	parent.AppendChild(w)
	if selfClose {
		return true
	}
	if hostsChildren(tag) {
		if box, ok := w.(containerWidget); ok {
			childAncestors := append([]css.ElementInfo{{Tag: tag, ID: id, Classes: classes}}, ancestors...)
			p.parseChildren(box, childAncestors)
			p.skipClosingTag(tag)
			return true
		}
	}
	if body := strings.TrimSpace(p.readTextContent(tag)); body != "" {
		applyTagText(w, tag, body)
	}
	return true
}

func hostsChildren(tag string) bool {
	switch tag {
	case "navstack", "formsection", "formrow", "plainshell", "sidebarshell", "tabshell", "settings", "settingsdialog", "commanddialog":
		return true
	default:
		return false
	}
}

func (p *htmlParser) registerWidget(w widget.Widget, tag, id string, classes []string, inlineStyle string, ancestors []css.ElementInfo) {
	p.registerWidgetWithAttrs(w, tag, id, classes, inlineStyle, ancestors, nil)
}

// registerWidgetWithAttrs stores widget info and processes data-binding attributes.
func (p *htmlParser) registerWidgetWithAttrs(w widget.Widget, tag, id string, classes []string, inlineStyle string, ancestors []css.ElementInfo, attrs map[string]string) {
	// Index for Document queries
	if p.doc != nil {
		if id != "" {
			p.doc.ids[id] = w
		}
		for _, cls := range classes {
			p.doc.classes[cls] = append(p.doc.classes[cls], w)
		}
		p.doc.tags[tag] = append(p.doc.tags[tag], w)
	}

	// Process data-binding attributes
	if attrs != nil {
		p.applyDataAttributes(w, attrs)
	}

	// Store the original HTML tag name so DevTools can show "SPAN", "P", "H1", etc.
	// instead of the internal element type.
	p.tree.SetProperty(w.ElementID(), "html-tag", tag)

	// Index for CSS matching (including inline style= resolution)
	info := widgetStyleInfo{
		widget:    w,
		tag:       tag,
		id:        id,
		classes:   classes,
		inlineCSS: inlineStyle,
	}
	// Copy ancestors slice
	info.ancestors = make([]css.ElementInfo, len(ancestors))
	copy(info.ancestors, ancestors)
	p.widgetInfo = append(p.widgetInfo, info)
}

// addTextBinding creates a text binding for template interpolation.
func (p *htmlParser) addTextBinding(t *widget.Text, tmpl string) {
	keys := extractTemplateKeys(tmpl)
	for _, key := range keys {
		key := key // capture
		b := &binding{
			key:    key,
			widget: t,
			kind:   "text",
			tmpl:   tmpl,
			update: func(interface{}) {
				t.SetText(p.doc.interpolate(tmpl))
			},
		}
		p.doc.bindings = append(p.doc.bindings, b)
	}
}

// applyDataAttributes handles data-if, data-model, and data-for attributes.
func (p *htmlParser) applyDataAttributes(w widget.Widget, attrs map[string]string) {
	// data-if: show/hide based on truthiness
	if key, ok := attrs["data-if"]; ok {
		if p.doc.data != nil {
			if !isTruthy(p.doc.data[key]) {
				s := w.Style()
				s.Display = layout.DisplayNone
				w.SetStyle(s)
			}
		} else {
			s := w.Style()
			s.Display = layout.DisplayNone
			w.SetStyle(s)
		}
		b := &binding{
			key:    key,
			widget: w,
			kind:   "if",
			update: func(v interface{}) {
				s := w.Style()
				if isTruthy(v) {
					s.Display = layout.DisplayBlock
				} else {
					s.Display = layout.DisplayNone
				}
				w.SetStyle(s)
			},
		}
		p.doc.bindings = append(p.doc.bindings, b)
	}

	// data-model: two-way binding for input widgets
	if key, ok := attrs["data-model"]; ok {
		if p.doc.data != nil {
			if v, exists := p.doc.data[key]; exists {
				setWidgetValue(w, fmt.Sprint(v))
			}
		}
		b := &binding{
			key:    key,
			widget: w,
			kind:   "model",
			update: func(v interface{}) {
				setWidgetValue(w, fmt.Sprint(v))
			},
		}
		p.doc.bindings = append(p.doc.bindings, b)

		// Wire up change handler for two-way binding
		doc := p.doc
		switch inp := w.(type) {
		case *widget.Input:
			inp.OnChange(func(val string) {
				if doc.data == nil {
					doc.data = make(map[string]interface{})
				}
				doc.data[key] = val
			})
		case *widget.TextArea:
			inp.OnChange(func(val string) {
				if doc.data == nil {
					doc.data = make(map[string]interface{})
				}
				doc.data[key] = val
			})
		case *widget.Select:
			inp.OnChange(func(val string) {
				if doc.data == nil {
					doc.data = make(map[string]interface{})
				}
				doc.data[key] = val
			})
		}
	}
}

// setWidgetValue sets the value of an input-like widget.
func setWidgetValue(w widget.Widget, val string) {
	switch v := w.(type) {
	case *widget.Input:
		v.SetValue(val)
	case *widget.TextArea:
		v.SetValue(val)
	case *widget.Text:
		v.SetText(val)
	}
}

// extractTemplateKeys returns all unique keys from {{key}} patterns.
func extractTemplateKeys(tmpl string) []string {
	var keys []string
	seen := make(map[string]bool)
	s := tmpl
	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "}}")
		if end < 0 {
			break
		}
		end += start
		key := strings.TrimSpace(s[start+2 : end])
		if key != "" && !seen[key] {
			keys = append(keys, key)
			seen[key] = true
		}
		s = s[end+2:]
	}
	return keys
}

// applyCSS resolves CSS rules for each recorded widget and applies the computed style.
func (p *htmlParser) applyCSS() {
	for _, info := range p.widgetInfo {
		el := &css.ElementInfo{
			Tag:     info.tag,
			ID:      info.id,
			Classes: info.classes,
		}
		inline := css.ParseInlineDeclarations(info.inlineCSS)
		computed := css.ResolveStyle(p.sheet, el, info.ancestors, inline)

		// Apply layout style as a cascade over the widget's constructor style.
		// Many widgets set intrinsic sizes, padding, overflow or flex-item
		// hints in their constructors (Select/TextArea are 32px tall, Switch
		// is 44x22, HexView/PlainTextView are scrollable viewports, ...).
		// Starting from layout.DefaultStyle() used to zero all of them, which
		// is why the old code carried a growing per-widget-type allowlist.
		// css.ApplyDeclarations keeps those intrinsic values for properties
		// the stylesheet did not declare, while CSS still wins everywhere it
		// is explicit. Container-flow properties stay CSS-owned (see
		// intrinsicLayoutBase), so an HTML <div> keeps block flow rather than
		// inheriting the programmatic Div's flex-column default.
		base := intrinsicLayoutBase(info.widget.Style())
		info.widget.SetStyle(css.ApplyDeclarations(base, computed.Raw))

		// AutoLayout estimates a section's height from widget types. Record an
		// author-declared height separately so that estimate can honour it for
		// tags without a dedicated rule, without mistaking a constructor's
		// intrinsic size hint for a CSS declaration.
		if raw, ok := computed.Raw["height"]; ok {
			if px, ok := parseCSSPx(raw); ok && px > 0 {
				p.tree.SetProperty(info.widget.ElementID(), cssExplicitHeightKey, px)
			}
		}

		// Apply visual properties to specific widget types
		applyVisualProps(info.widget, &computed)
	}
}

// applyVisualProps applies non-layout CSS properties (color, background, font-size, etc.)
func applyVisualProps(w widget.Widget, cs *css.ComputedStyle) {
	if cs.Color != "" {
		if c, ok := css.ParseColor(cs.Color); ok {
			if t, isText := w.(*widget.Text); isText {
				t.SetColor(c)
			}
		}
	}
	if cs.BackgroundColor != "" {
		if c, ok := css.ParseColor(cs.BackgroundColor); ok {
			switch d := w.(type) {
			case *widget.Div:
				d.SetBgColor(c)
			case *widget.Layout:
				d.SetBgColor(c)
			case *widget.Header:
				d.SetBgColor(c)
			case *widget.Footer:
				d.SetBgColor(c)
			case *widget.Aside:
				d.SetBgColor(c)
			case *widget.Content:
				d.SetBgColor(c)
			case *widget.Card:
				d.SetBgColor(c)
			case *widget.Panel:
				d.SetBgColor(c)
			}
		}
	}
	if cs.BackgroundImage != "" {
		if strings.HasPrefix(cs.BackgroundImage, "linear-gradient") {
			if grad, ok := css.ParseLinearGradient(cs.BackgroundImage); ok {
				if d, isDiv := w.(*widget.Div); isDiv {
					if len(grad.Stops) >= 2 {
						d.SetGradient(grad.Stops[0].Color, grad.Stops[len(grad.Stops)-1].Color, grad.Angle)
					}
				}
			}
		}
	}
	if cs.FontSize != "" {
		size := css.ParseFloat(cs.FontSize)
		if size > 0 {
			if t, isText := w.(*widget.Text); isText {
				t.SetFontSize(size)
			}
		}
	}
	if cs.BorderRadius != "" {
		r := css.ParseFloat(cs.BorderRadius)
		if d, isDiv := w.(*widget.Div); isDiv {
			d.SetBorderRadius(r)
		}
	}
	if cs.BorderColor != "" {
		if c, ok := css.ParseColor(cs.BorderColor); ok {
			if d, isDiv := w.(*widget.Div); isDiv {
				d.SetBorderColor(c)
			}
		}
	}
	if cs.BoxShadow != "" && cs.BoxShadow != "none" {
		if layers := css.ParseBoxShadow(cs.BoxShadow); len(layers) > 0 {
			if d, isDiv := w.(*widget.Div); isDiv {
				d.SetBoxShadow(layers)
			}
		}
	}
	if cs.Opacity != "" {
		op := css.ParseFloat(cs.Opacity)
		if op < 0 {
			op = 0
		}
		if op > 1 {
			op = 1
		}
		// Store clamped opacity in Raw for the rendering layer to read.
		if cs.Raw == nil {
			cs.Raw = make(map[string]string)
		}
		cs.Raw["opacity"] = fmt.Sprintf("%g", op)
	}
}

func (p *htmlParser) readTextContent(tag string) string {
	if p.selfClosing {
		return ""
	}
	start := p.pos
	closing := "</" + tag + ">"
	idx := strings.Index(p.src[p.pos:], closing)
	if idx < 0 {
		p.pos = len(p.src)
		return strings.TrimSpace(p.src[start:])
	}
	text := p.src[start : p.pos+idx]
	p.pos += idx + len(closing)
	return strings.TrimSpace(text)
}

func (p *htmlParser) readTagName() string {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != ' ' && p.src[p.pos] != '>' && p.src[p.pos] != '/' {
		p.pos++
	}
	return strings.ToLower(p.src[start:p.pos])
}

func (p *htmlParser) readAttributes() map[string]string {
	attrs := make(map[string]string)
	for {
		p.skipWhitespace()
		if p.pos >= len(p.src) || p.src[p.pos] == '>' || p.src[p.pos] == '/' {
			break
		}
		key := p.readAttrName()
		if key == "" {
			break
		}
		p.skipWhitespace()
		if p.pos < len(p.src) && p.src[p.pos] == '=' {
			p.pos++
			p.skipWhitespace()
			attrs[key] = p.readAttrValue()
		} else {
			attrs[key] = key // boolean attribute
		}
	}
	return attrs
}

func (p *htmlParser) readAttrName() string {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != '=' && p.src[p.pos] != ' ' && p.src[p.pos] != '>' && p.src[p.pos] != '/' {
		p.pos++
	}
	return strings.ToLower(p.src[start:p.pos])
}

func (p *htmlParser) readAttrValue() string {
	if p.pos >= len(p.src) {
		return ""
	}
	if p.src[p.pos] == '"' || p.src[p.pos] == '\'' {
		quote := p.src[p.pos]
		p.pos++
		start := p.pos
		for p.pos < len(p.src) && p.src[p.pos] != quote {
			p.pos++
		}
		val := p.src[start:p.pos]
		if p.pos < len(p.src) {
			p.pos++
		}
		return val
	}
	return p.readUntilAny(" >")
}

func (p *htmlParser) readUntil(ch byte) string {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != ch {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *htmlParser) readUntilAny(chars string) string {
	start := p.pos
	for p.pos < len(p.src) && !strings.ContainsRune(chars, rune(p.src[p.pos])) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *htmlParser) expect(ch byte) {
	if p.pos < len(p.src) && p.src[p.pos] == ch {
		p.pos++
	}
}

func (p *htmlParser) skipWhitespace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\n' || p.src[p.pos] == '\r' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *htmlParser) skipClosingTag(tag string) {
	if p.selfClosing {
		return
	}
	closing := "</" + tag + ">"
	if p.pos+len(closing) <= len(p.src) && strings.ToLower(p.src[p.pos:p.pos+len(closing)]) == closing {
		p.pos += len(closing)
	}
}

func (p *htmlParser) skipComment() {
	p.pos += 4 // skip <!--
	idx := strings.Index(p.src[p.pos:], "-->")
	if idx < 0 {
		p.pos = len(p.src)
	} else {
		p.pos += idx + 3
	}
}

// parseListItems parses <list-item> children within a <list> element.
// Returns the parsed items and advances past the closing </list> tag.
func (p *htmlParser) parseListItems(parentTag string) []widget.ListItem {
	var items []widget.ListItem
	for p.pos < len(p.src) {
		p.skipWhitespace()
		if p.pos >= len(p.src) {
			break
		}
		// Check for closing </list>
		closing := "</" + parentTag + ">"
		if p.pos+len(closing) <= len(p.src) && strings.ToLower(p.src[p.pos:p.pos+len(closing)]) == closing {
			p.pos += len(closing)
			break
		}
		if p.src[p.pos] != '<' {
			p.readUntil('<')
			continue
		}
		// Skip comments
		if p.pos+3 < len(p.src) && p.src[p.pos:p.pos+4] == "<!--" {
			p.skipComment()
			continue
		}
		// Read tag
		p.pos++ // skip '<'
		tagName := strings.ToLower(p.readTagName())
		attrs := p.readAttributes()
		// Skip self-closing or close '>'
		if p.pos < len(p.src) && p.src[p.pos] == '/' {
			p.pos++
		}
		if p.pos < len(p.src) && p.src[p.pos] == '>' {
			p.pos++
		}

		if tagName == "list-item" || tagName == "item" {
			text := p.readTextContent(tagName)
			item := widget.ListItem{Title: text}
			if v, ok := attrs["value"]; ok {
				item.Value = v
			} else {
				item.Value = text
			}
			if v, ok := attrs["group"]; ok {
				item.Group = v
			}
			items = append(items, item)
		} else {
			// Unknown child tag, skip it
			p.skipClosingTag(tagName)
		}
	}
	return items
}

// --- Inline CSS parsing ---

func parseInlineCSS(style string) map[string]string {
	props := make(map[string]string)
	for _, decl := range strings.Split(style, ";") {
		decl = strings.TrimSpace(decl)
		if decl == "" {
			continue
		}
		parts := strings.SplitN(decl, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			props[key] = val
		}
	}
	return props
}

func applyDivStyle(d *widget.Div, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	for key, val := range props {
		switch key {
		case "background-color", "background":
			d.SetBgColor(parseColor(val))
		case "border-radius":
			if v, err := parsePx(val); err == nil {
				d.SetBorderRadius(v)
			}
		case "border-color":
			d.SetBorderColor(parseColor(val))
		case "border-width":
			if v, err := parsePx(val); err == nil {
				d.SetBorderWidth(v)
			}
		case "display":
			s := d.Style()
			switch val {
			case "flex":
				s.Display = layout.DisplayFlex
			case "grid":
				s.Display = layout.DisplayGrid
			case "none":
				s.Display = layout.DisplayNone
			}
			d.SetStyle(s)
		case "flex-direction":
			s := d.Style()
			switch val {
			case "row":
				s.FlexDirection = layout.FlexDirectionRow
			case "column":
				s.FlexDirection = layout.FlexDirectionColumn
			}
			d.SetStyle(s)
		case "gap":
			s := d.Style()
			if v, err := parsePx(val); err == nil {
				s.Gap = v
			}
			d.SetStyle(s)
		case "width":
			s := d.Style()
			if v, err := parsePx(val); err == nil {
				s.Width = layout.Px(v)
			}
			d.SetStyle(s)
		case "height":
			s := d.Style()
			if v, err := parsePx(val); err == nil {
				s.Height = layout.Px(v)
			}
			d.SetStyle(s)
		case "padding":
			s := d.Style()
			if v, err := parsePx(val); err == nil {
				s.Padding = layout.EdgeValues{
					Top: layout.Px(v), Right: layout.Px(v),
					Bottom: layout.Px(v), Left: layout.Px(v),
				}
			}
			d.SetStyle(s)
		}
	}
}

func applyInlineStyle(w widget.Widget, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	s := w.Style()
	for key, val := range props {
		switch key {
		case "width":
			if v, err := parsePx(val); err == nil {
				s.Width = layout.Px(v)
			}
		case "height":
			if v, err := parsePx(val); err == nil {
				s.Height = layout.Px(v)
			}
		}
	}
	w.SetStyle(s)
}

func applyTextStyle(t *widget.Text, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	for key, val := range props {
		switch key {
		case "color":
			t.SetColor(parseColor(val))
		case "font-size":
			if v, err := parsePx(val); err == nil {
				t.SetFontSize(v)
			}
		}
	}
}

// Background color helpers for layout widgets (parse from inline style).
func applyLayoutBgColor(l *widget.Layout, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	if v, ok := props["background-color"]; ok {
		l.SetBgColor(parseColor(v))
	}
	if v, ok := props["background"]; ok {
		l.SetBgColor(parseColor(v))
	}
}

func applyHeaderBgColor(h *widget.Header, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	if v, ok := props["background-color"]; ok {
		h.SetBgColor(parseColor(v))
	}
	if v, ok := props["background"]; ok {
		h.SetBgColor(parseColor(v))
	}
}

func applyFooterBgColor(f *widget.Footer, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	if v, ok := props["background-color"]; ok {
		f.SetBgColor(parseColor(v))
	}
	if v, ok := props["background"]; ok {
		f.SetBgColor(parseColor(v))
	}
}

func applyAsideBgColor(a *widget.Aside, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	if v, ok := props["background-color"]; ok {
		a.SetBgColor(parseColor(v))
	}
	if v, ok := props["background"]; ok {
		a.SetBgColor(parseColor(v))
	}
}

func applyContentBgColor(c *widget.Content, style string) {
	if style == "" {
		return
	}
	props := parseInlineCSS(style)
	if v, ok := props["background-color"]; ok {
		c.SetBgColor(parseColor(v))
	}
	if v, ok := props["background"]; ok {
		c.SetBgColor(parseColor(v))
	}
}

func parseColor(val string) uimath.Color {
	if strings.HasPrefix(val, "#") {
		return uimath.ColorHex(val)
	}
	switch val {
	case "white":
		return uimath.ColorWhite
	case "black":
		return uimath.Color{R: 0, G: 0, B: 0, A: 1}
	case "red":
		return uimath.Color{R: 1, G: 0, B: 0, A: 1}
	case "green":
		return uimath.Color{R: 0, G: 0.5, B: 0, A: 1}
	case "blue":
		return uimath.Color{R: 0, G: 0, B: 1, A: 1}
	case "transparent":
		return uimath.Color{}
	}
	return uimath.Color{}
}

func parsePx(val string) (float32, error) {
	val = strings.TrimSuffix(val, "px")
	val = strings.TrimSpace(val)
	f, err := strconv.ParseFloat(val, 32)
	return float32(f), err
}

// genericHTMLTags are ordinary HTML elements that intentionally render as a
// Div. Everything else reaching the default branch is a probable typo or an
// unwired widget tag, which is worth reporting instead of silently hiding.
var genericHTMLTags = map[string]bool{
	"div": true, "section": true, "article": true, "nav": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"label": true, "fieldset": true, "legend": true, "form": true,
	"pre": true, "code": true, "kbd": true, "samp": true, "var": true,
	"strong": true, "b": true, "em": true, "i": true, "u": true, "s": true,
	"small": true, "big": true, "mark": true, "sub": true, "sup": true,
	"blockquote": true, "cite": true, "q": true, "abbr": true,
	"figure": true, "figcaption": true, "details": true, "summary": true,
	"thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true,
	"th": true, "caption": true, "colgroup": true, "center": true,
	"address": true, "time": true, "del": true, "ins": true, "hr": true,
	"picture": true, "source": true, "template": true, "slot": true,
	"output": true, "iframe": true, "custom": true, "style": true,
	// Library-specific child tag consumed by parseListItems, not parseElement.
	"list-item": true,
}

func isGenericHTMLTag(tag string) bool { return genericHTMLTags[tag] }

// --- attribute helpers for the declarative widget tags ---------------------

// parseCSSPx reads a px length from a computed declaration. A bare number is
// accepted too because inline styles in this library are forgiving.
func parseCSSPx(s string) (float32, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSuffix(s, "px")
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 32)
	if err != nil || n < 0 {
		return 0, false
	}
	return float32(n), true
}

func htmlFloatAttr(attrs map[string]string, key string, fallback float32) float32 {
	if v, ok := attrs[key]; ok {
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 32); err == nil {
			return float32(n)
		}
	}
	return fallback
}

func htmlIntAttr(attrs map[string]string, key string, fallback int) int {
	if v, ok := attrs[key]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return fallback
}

// splitTagList accepts the forgiving comma/semicolon/newline syntax used by
// declarative lists, e.g. items="File, Edit, View".
func splitTagList(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseDescriptionItems reads "Label: Value; Label2: Value2". Only the first
// colon separates the pair, so values containing URLs are preserved.
func parseDescriptionItems(s string) []widget.DescriptionItem {
	var out []widget.DescriptionItem
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == '\n'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		label, value := part, ""
		if i := strings.Index(part, ":"); i >= 0 {
			label = strings.TrimSpace(part[:i])
			value = strings.TrimSpace(part[i+1:])
		}
		out = append(out, widget.DescriptionItem{Label: label, Value: value})
	}
	return out
}

func parseTimeValue(s string) (int, int, int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, 0, false
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, 0, false
	}
	sec := 0
	if len(parts) == 3 {
		sec, err = strconv.Atoi(parts[2])
		if err != nil {
			return 0, 0, 0, false
		}
	}
	if h < 0 || h > 23 || m < 0 || m > 59 || sec < 0 || sec > 59 {
		return 0, 0, 0, false
	}
	return h, m, sec, true
}

// applyTagText lets a non-self-closing tag carry its items in the body, which
// is the HTML-native spelling of items="...". The body wins over the
// attribute so both forms are unambiguous.
func applyTagText(w widget.Widget, tag, body string) {
	switch tag {
	case "descriptions":
		d, ok := w.(*widget.Descriptions)
		if !ok {
			return
		}
		d.ClearItems()
		for _, item := range parseDescriptionItems(body) {
			d.AddItem(item)
		}
	case "menubar":
		mb, ok := w.(*widget.MenuBar)
		if !ok {
			return
		}
		mb.ClearItems()
		for _, label := range splitTagList(body) {
			mb.AddItem(widget.MenuBarItem{Label: label})
		}
	}
}

// defaultVirtualListItemRenderer keeps a declarative <virtuallist> visible
// without forcing the host to register a renderer before the first frame.
func defaultVirtualListItemRenderer(cfg *widget.Config) func(int, *render.CommandBuffer, float32, float32, float32, float32) {
	return func(index int, buf *render.CommandBuffer, x, y, w, h float32) {
		fill := cfg.BgColor
		if index%2 == 1 {
			fill = cfg.BgColor.Lerp(cfg.TextColor, 0.05)
		}
		buf.DrawRect(render.RectCmd{
			Bounds:      uimath.NewRect(x, y, w, h),
			FillColor:   fill,
			BorderColor: cfg.Hairline(),
			BorderWidth: 1,
		}, 1, 1)
	}
}

// htmlBoolAttr interprets an HTML boolean attribute. A bare attribute is
// stored by readAttributes as its own name (e.g. editable="editable"), so
// only the usual false spellings count as false; everything else is true.
func htmlBoolAttr(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "0", "no", "off", "none":
		return false
	default:
		return true
	}
}

// parseHexBytes decodes a whitespace/separator tolerant hex dump such as
// "48 65 6C", "0x48,0x65" or "48-65" into bytes. Non-hex noise is skipped
// rather than aborting the element, matching HTML's forgiving authoring model.
func parseHexBytes(s string) []byte {
	var b strings.Builder
	s = strings.ToLower(s)
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ',' || ch == '-' || ch == ':':
			i++
		case ch == '0' && i+1 < len(s) && s[i+1] == 'x':
			i += 2
		case (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f'):
			b.WriteByte(ch)
			i++
		default:
			i++
		}
	}
	raw := b.String()
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}
	out, err := hex.DecodeString(raw)
	if err != nil {
		return nil
	}
	return out
}

// intrinsicLayoutBase extracts the constructor-authored properties that are
// part of a widget's behaviour rather than of CSS flow. The remaining fields
// keep layout.DefaultStyle() values, because HTML elements must follow CSS
// defaults for display / flex-direction / justify-content / align-* even
// though a programmatically created Div defaults to a flex column.
//
// The result is only a base: css.ApplyDeclarations then overlays every
// property the stylesheet actually declared, so an explicit CSS width still
// beats a constructor width.
func intrinsicLayoutBase(existing layout.Style) layout.Style {
	base := layout.DefaultStyle()
	// DisplayNone is a widget's initial state (Dialog and other overlays set
	// it in their constructor), not a CSS flow preference. Preserve it when
	// the stylesheet is silent; an explicit `display` rule still wins below.
	if existing.Display == layout.DisplayNone {
		base.Display = layout.DisplayNone
	}
	base.Position = existing.Position
	base.Overflow = existing.Overflow
	base.BoxSizing = existing.BoxSizing
	base.Width = existing.Width
	base.Height = existing.Height
	base.MinWidth = existing.MinWidth
	base.MinHeight = existing.MinHeight
	base.MaxWidth = existing.MaxWidth
	base.MaxHeight = existing.MaxHeight
	base.Margin = existing.Margin
	base.Padding = existing.Padding
	base.Border = existing.Border
	base.Top = existing.Top
	base.Right = existing.Right
	base.Bottom = existing.Bottom
	base.Left = existing.Left
	base.Gap = existing.Gap
	base.RowGap = existing.RowGap
	base.ColumnGap = existing.ColumnGap
	base.FlexGrow = existing.FlexGrow
	base.FlexShrink = existing.FlexShrink
	base.FlexBasis = existing.FlexBasis
	base.AlignSelf = existing.AlignSelf
	base.Order = existing.Order
	base.GridTemplateColumns = existing.GridTemplateColumns
	base.GridTemplateRows = existing.GridTemplateRows
	base.GridColumnStart = existing.GridColumnStart
	base.GridColumnEnd = existing.GridColumnEnd
	base.GridRowStart = existing.GridRowStart
	base.GridRowEnd = existing.GridRowEnd
	base.FontSize = existing.FontSize
	base.WhiteSpace = existing.WhiteSpace
	base.TextOverflow = existing.TextOverflow
	return base
}
