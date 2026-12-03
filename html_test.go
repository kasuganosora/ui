package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/layout"
	"github.com/kasuganosora/ui/render"
	"github.com/kasuganosora/ui/widget"
)

func TestLoadHTMLEmpty(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, "")
	if root == nil {
		t.Fatal("expected root widget")
	}
}

func TestLoadHTMLNilConfig(t *testing.T) {
	tree := core.NewTree()
	root := LoadHTML(tree, nil, "<p>test</p>")
	if root == nil {
		t.Fatal("expected root widget with nil config")
	}
}

func TestLoadHTMLText(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, "<p>Hello World</p>")
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLBareText(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, "Hello plain text")
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 text child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDiv(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div><p>A</p><p>B</p></div>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child (div), got %d", len(root.Children()))
	}
	div := root.Children()[0]
	if len(div.Children()) != 2 {
		t.Errorf("expected 2 children in div, got %d", len(div.Children()))
	}
}

func TestLoadHTMLButton(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<button>Click</button>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLButtonDisabled(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<button disabled>No</button>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLInput(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<input placeholder="name" value="test"/>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLInputDisabled(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<input disabled/>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLHeadings(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<h1>Title</h1><h3>Subtitle</h3><h6>Small</h6>`)
	if len(root.Children()) != 3 {
		t.Errorf("expected 3 children, got %d", len(root.Children()))
	}
}

func TestLoadHTMLSpan(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<span style="color: red; font-size: 20px">styled</span>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLBr(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<br/>`)
	// br tags don't produce widgets
	_ = root
}

func TestLoadHTMLImg(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<img src="test.png" style="width: 100px; height: 50px"/>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child (img), got %d", len(root.Children()))
	}
}

func TestLoadHTMLInlineStyle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div style="background-color: #ff0000; padding: 16px"><p>styled</p></div>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivStyleVariants(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div style="border-radius: 8px; border-color: #333; border-width: 2px; display: flex; flex-direction: row; gap: 4px; width: 100px; height: 50px; padding: 8px">test</div>`
	root := LoadHTML(tree, cfg, html)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivDisplayGrid(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div style="display: grid">grid</div>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivDisplayNone(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div style="display: none">hidden</div>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivFlexColumn(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div style="display: flex; flex-direction: column">col</div>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivClass(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div class="foo bar">classed</div>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLNested(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `
	<div style="display: flex; flex-direction: column; gap: 8px">
		<h2>Form</h2>
		<input placeholder="Name"/>
		<button>Submit</button>
	</div>`
	root := LoadHTML(tree, cfg, html)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLSelfClosingDiv(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div/>`)
	// Self-closing div should not panic
	_ = root
}

func TestLoadHTMLUnknownTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<custom>content</custom>`)
	// Unknown tags treated as divs
	if len(root.Children()) == 0 {
		t.Error("expected at least 1 child for unknown tag")
	}
}

func TestParseInlineCSS(t *testing.T) {
	props := parseInlineCSS("color: red; font-size: 16px; background: #fff")
	if props["color"] != "red" {
		t.Errorf("expected color=red, got %q", props["color"])
	}
	if props["font-size"] != "16px" {
		t.Errorf("expected font-size=16px, got %q", props["font-size"])
	}
	if props["background"] != "#fff" {
		t.Errorf("expected background=#fff, got %q", props["background"])
	}
}

func TestParseInlineCSSEmpty(t *testing.T) {
	props := parseInlineCSS("")
	if len(props) != 0 {
		t.Errorf("expected 0 props, got %d", len(props))
	}
}

func TestParsePx(t *testing.T) {
	tests := []struct {
		in   string
		want float32
	}{
		{"16px", 16},
		{"24", 24},
		{"0px", 0},
	}
	for _, tt := range tests {
		got, err := parsePx(tt.in)
		if err != nil {
			t.Errorf("parsePx(%q) error: %v", tt.in, err)
		}
		if got != tt.want {
			t.Errorf("parsePx(%q) = %g, want %g", tt.in, got, tt.want)
		}
	}
}

func TestParseColorNamed(t *testing.T) {
	tests := []struct {
		name string
		want bool // just check A > 0 for known colors
	}{
		{"white", true},
		{"black", true},
		{"red", true},
		{"green", true},
		{"blue", true},
		{"transparent", false},
		{"unknown", false},
	}
	for _, tt := range tests {
		c := parseColor(tt.name)
		if tt.want && c.A == 0 {
			t.Errorf("parseColor(%q): expected non-transparent", tt.name)
		}
		if !tt.want && c.A != 0 {
			t.Errorf("parseColor(%q): expected transparent or zero-alpha", tt.name)
		}
	}
}

func TestParseColorHex(t *testing.T) {
	c := parseColor("#ff0000")
	if c.R < 0.9 || c.A < 0.9 {
		t.Errorf("expected red from hex, got %+v", c)
	}
}

func TestApplyTextStyleColor(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<span style="color: blue; font-size: 24px">blue text</span>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestReadAttrValueUnquoted(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<input value=hello/>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestReadAttrValueSingleQuote(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<input value='world'/>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLDivBackgroundShorthand(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<div style="background: red">bg</div>`)
	if len(root.Children()) != 1 {
		t.Errorf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLMissingClosingTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// Missing closing tag should not panic
	root := LoadHTML(tree, cfg, `<p>unclosed`)
	_ = root
}

func TestLoadHTMLH2H4H5(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<h2>Two</h2><h4>Four</h4><h5>Five</h5>`)
	if len(root.Children()) != 3 {
		t.Errorf("expected 3 children, got %d", len(root.Children()))
	}
}

// --- HTML+CSS integration tests ---

func TestLoadHTMLStyleBlock(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `
	<style>
		.container { display: flex; gap: 12px; }
	</style>
	<div class="container">
		<p>Hello</p>
	</div>`
	root := LoadHTML(tree, cfg, html)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLWithCSS(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div class="panel"><p>Content</p></div>`
	cssText := `.panel { display: flex; padding: 16px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLWithCSSVariables(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div class="box">Text</div>`
	cssText := `
		:root { --bg: #ff0000; }
		.box { background-color: var(--bg); }
	`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLAnchorTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<a href="https://example.com">Link</a>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child (link), got %d", len(root.Children()))
	}
}

func TestLoadHTMLSelectTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<select>options</select>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child (select), got %d", len(root.Children()))
	}
}

func TestLoadHTMLTextareaTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<textarea>initial text</textarea>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child (textarea), got %d", len(root.Children()))
	}
}

func TestLoadHTMLIDAttribute(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div id="main">content</div>`
	cssText := `#main { padding: 20px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLMultipleStyleBlocks(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `
	<style>.a { color: red; }</style>
	<style>.b { color: blue; }</style>
	<div class="a">A</div>
	<div class="b">B</div>`
	root := LoadHTML(tree, cfg, html)
	if len(root.Children()) != 2 {
		t.Fatalf("expected 2 children, got %d", len(root.Children()))
	}
}

// === Additional coverage tests ===

func TestLoadHTMLWithCSSNilConfig(t *testing.T) {
	tree := core.NewTree()
	root := LoadHTMLWithCSS(tree, nil, `<p>test</p>`, `p { color: red; }`)
	if root == nil {
		t.Fatal("expected root")
	}
}

func TestApplyVisualPropsColor(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<span>hello</span>`
	cssText := `span { color: #ff0000; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
	txt, ok := root.Children()[0].(*widget.Text)
	if !ok {
		t.Fatal("expected Text widget")
	}
	c := txt.Color()
	if c.R < 0.9 {
		t.Errorf("expected red text color, got R=%f", c.R)
	}
}

func TestApplyVisualPropsBackgroundColor(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div class="bg">content</div>`
	cssText := `.bg { background-color: #00ff00; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyVisualPropsFontSize(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<span>big</span>`
	cssText := `span { font-size: 24px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
	txt, ok := root.Children()[0].(*widget.Text)
	if !ok {
		t.Fatal("expected Text widget")
	}
	if txt.FontSize() != 24 {
		t.Errorf("expected font-size 24, got %f", txt.FontSize())
	}
}

func TestApplyVisualPropsBorderRadius(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div class="r">content</div>`
	cssText := `.r { border-radius: 8px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyVisualPropsBorderColor(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div class="bc">content</div>`
	cssText := `.bc { border-color: #333333; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestExtractStyleBlockUnterminatedStyle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// <style> without </style>
	root := LoadHTML(tree, cfg, `<style>.a { color: red; }<div>hi</div>`)
	_ = root // no panic
}

func TestExtractStyleBlockNoCloseAngle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// <style without closing >
	root := LoadHTML(tree, cfg, `<style .a { color: red; }</style>`)
	_ = root // no panic
}

func TestExtractStyleBlockMergeWithExternalCSS(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<style>.a { color: red; }</style><div class="a b">text</div>`
	cssText := `.b { font-size: 20px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestParseInlineCSSMalformed(t *testing.T) {
	// Declaration without colon
	props := parseInlineCSS("nocolon; color: red")
	if props["color"] != "red" {
		t.Errorf("expected color=red after malformed entry")
	}
	if _, ok := props["nocolon"]; ok {
		t.Errorf("should not have nocolon key")
	}
}

func TestApplyInlineStyleNonEmpty(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// Image with width/height via applyInlineStyle
	root := LoadHTML(tree, cfg, `<img src="x" style="width: 200px; height: 100px"/>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestReadAttrValueEOF(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// Attribute value at EOF
	root := LoadHTML(tree, cfg, `<input value=`)
	_ = root // no panic
}

func TestParseColorAllBranches(t *testing.T) {
	// Hex
	c := parseColor("#abcdef")
	if c.A < 0.9 {
		t.Errorf("hex color should have full alpha")
	}
	// Named colors
	for _, name := range []string{"white", "black", "red", "green", "blue", "transparent"} {
		_ = parseColor(name)
	}
	// Unknown
	c = parseColor("notacolor")
	if c.A != 0 {
		t.Errorf("unknown color should be zero")
	}
}

func TestLoadHTMLStyleBlockWithAttrs(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// <style type="text/css">
	html := `<style type="text/css">.x { color: red; }</style><span class="x">hi</span>`
	root := LoadHTML(tree, cfg, html)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestLoadHTMLNoRules(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// CSS with no matching rules — applyCSS runs but finds no matches
	html := `<div class="nomatch">text</div>`
	cssText := `.other { color: red; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyVisualPropsInvalidColor(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// CSS color that doesn't parse
	html := `<span>text</span>`
	cssText := `span { color: notacolor; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyVisualPropsFontSizeZero(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// font-size: 0 should not apply (size <= 0)
	html := `<span>text</span>`
	cssText := `span { font-size: 0; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyVisualPropsOnButton(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// Visual props applied to non-div/non-text widget — should be no-op but not crash
	html := `<button>btn</button>`
	cssText := `button { color: red; background-color: blue; border-radius: 4px; border-color: green; font-size: 16px; }`
	root := LoadHTMLWithCSS(tree, cfg, html, cssText)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestApplyInlineStyleUnknownProp(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	// Unknown inline style prop — no crash
	root := LoadHTML(tree, cfg, `<img src="x" style="margin: 10px"/>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestParseChildrenEmptyInput(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, "   ")
	if len(root.Children()) != 0 {
		t.Errorf("expected 0 children for whitespace input, got %d", len(root.Children()))
	}
}

// === Document and new tag tests ===

func TestLoadHTMLDocument(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<div id="main" class="box"><p>hi</p></div>`, "")
	if doc.Root == nil {
		t.Fatal("expected root")
	}
	w := doc.QueryByID("main")
	if w == nil {
		t.Fatal("expected widget with id=main")
	}
	ws := doc.QueryByClass("box")
	if len(ws) != 1 {
		t.Errorf("expected 1 widget with class=box, got %d", len(ws))
	}
	divs := doc.QueryByTag("div")
	if len(divs) != 1 {
		t.Errorf("expected 1 div tag, got %d", len(divs))
	}
}

func TestLoadHTMLDocumentNilConfig(t *testing.T) {
	tree := core.NewTree()
	doc := LoadHTMLDocument(tree, nil, `<p>test</p>`, "")
	if doc.Root == nil {
		t.Fatal("expected root")
	}
}

func TestHTMLHeader(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<header height="56"><span>Title</span></header>`, "")
	headers := doc.QueryByTag("header")
	if len(headers) != 1 {
		t.Fatalf("expected 1 header, got %d", len(headers))
	}
	h, ok := headers[0].(*widget.Header)
	if !ok {
		t.Fatal("expected *widget.Header")
	}
	if len(h.Children()) != 1 {
		t.Errorf("expected 1 child in header, got %d", len(h.Children()))
	}
}

func TestHTMLFooter(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<footer><span>Footer</span></footer>`, "")
	if len(doc.QueryByTag("footer")) != 1 {
		t.Fatal("expected 1 footer")
	}
}

func TestHTMLAside(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<aside width="200"><button>Menu</button></aside>`, "")
	asides := doc.QueryByTag("aside")
	if len(asides) != 1 {
		t.Fatal("expected 1 aside")
	}
}

func TestHTMLMain(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<main id="content"><span>Content</span></main>`, "")
	c := doc.QueryByID("content")
	if c == nil {
		t.Fatal("expected content widget")
	}
	if _, ok := c.(*widget.Content); !ok {
		t.Fatal("expected *widget.Content")
	}
}

func TestHTMLLayout(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<layout><header height="40"><span>H</span></header></layout>`, "")
	layouts := doc.QueryByTag("layout")
	if len(layouts) != 1 {
		t.Fatal("expected 1 layout")
	}
}

func TestHTMLSpace(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<space gap="12"><button>A</button><button>B</button></space>`, "")
	spaces := doc.QueryByTag("space")
	if len(spaces) != 1 {
		t.Fatal("expected 1 space")
	}
}

func TestHTMLRowCol(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<row gutter="16"><col span="12"><span>Left</span></col><col span="12"><span>Right</span></col></row>`, "")
	rows := doc.QueryByTag("row")
	if len(rows) != 1 {
		t.Fatal("expected 1 row")
	}
	cols := doc.QueryByTag("col")
	if len(cols) != 2 {
		t.Fatalf("expected 2 cols, got %d", len(cols))
	}
}

func TestHTMLCheckbox(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<checkbox id="cb" checked>Option</checkbox>`, "")
	w := doc.QueryByID("cb")
	if w == nil {
		t.Fatal("expected checkbox")
	}
	cb, ok := w.(*widget.Checkbox)
	if !ok {
		t.Fatal("expected *widget.Checkbox")
	}
	if !cb.IsChecked() {
		t.Error("expected checked=true")
	}
}

func TestHTMLSwitch(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<switch checked></switch>`, "")
	sws := doc.QueryByTag("switch")
	if len(sws) != 1 {
		t.Fatal("expected 1 switch")
	}
}

func TestHTMLRadio(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<radio group="g" checked>A</radio><radio group="g">B</radio>`, "")
	radios := doc.QueryByTag("radio")
	if len(radios) != 2 {
		t.Fatalf("expected 2 radios, got %d", len(radios))
	}
}

func TestHTMLTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<tag type="success">OK</tag><tag type="warning">Warn</tag><tag type="error">Err</tag><tag type="processing">...</tag><tag>Default</tag>`, "")
	tags := doc.QueryByTag("tag")
	if len(tags) != 5 {
		t.Fatalf("expected 5 tags, got %d", len(tags))
	}
}

func TestHTMLProgress(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<progress percent="75"></progress>`, "")
	progs := doc.QueryByTag("progress")
	if len(progs) != 1 {
		t.Fatal("expected 1 progress")
	}
}

func TestHTMLMessage(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<message type="success">Done</message><message type="warning">Warn</message><message type="error">Err</message><message>Info</message>`, "")
	msgs := doc.QueryByTag("message")
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(msgs))
	}
}

func TestHTMLEmpty(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<empty></empty>`, "")
	if len(doc.QueryByTag("empty")) != 1 {
		t.Fatal("expected 1 empty")
	}
}

func TestHTMLLoading(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<loading tip="Loading..."></loading>`, "")
	if len(doc.QueryByTag("loading")) != 1 {
		t.Fatal("expected 1 loading")
	}
}

func TestHTMLTooltip(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<button>Hover</button><tooltip>Tip text</tooltip>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child (button), got %d", len(root.Children()))
	}
}

func TestHTMLComment(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	root := LoadHTML(tree, cfg, `<!-- comment --><p>text</p>`)
	if len(root.Children()) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children()))
	}
}

func TestHTMLButtonVariants(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<button id="b1" variant="secondary">S</button>
		<button id="b2" variant="text">T</button>
		<button id="b3" variant="link">L</button>
	`, "")
	if b, ok := doc.QueryByID("b1").(*widget.Button); ok {
		if b.Variant() != widget.ButtonSecondary {
			t.Errorf("expected secondary variant")
		}
	}
	if b, ok := doc.QueryByID("b2").(*widget.Button); ok {
		if b.Variant() != widget.ButtonText {
			t.Errorf("expected text variant")
		}
	}
	if b, ok := doc.QueryByID("b3").(*widget.Button); ok {
		if b.Variant() != widget.ButtonLink {
			t.Errorf("expected link variant")
		}
	}
}

func TestHTMLTextareaAttrs(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<textarea id="ta" placeholder="Enter..." rows="5">initial</textarea>`, "")
	w := doc.QueryByID("ta")
	if w == nil {
		t.Fatal("expected textarea")
	}
}

func TestHTMLCSSOnNewTags(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<layout>
			<header height="50"><span class="title">Test</span></header>
			<main><span>Body</span></main>
			<footer><span>Foot</span></footer>
		</layout>
	`, `
		header { background-color: #001529; }
		.title { color: white; font-size: 20px; }
		footer { background-color: #333; }
	`)
	if doc.Root == nil {
		t.Fatal("expected root")
	}
	titles := doc.QueryByClass("title")
	if len(titles) != 1 {
		t.Fatalf("expected 1 title, got %d", len(titles))
	}
}

func TestDocumentQueryByIDNotFound(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>test</p>`, "")
	if doc.QueryByID("nonexistent") != nil {
		t.Error("expected nil for nonexistent ID")
	}
}

func TestDocumentQueryByClassEmpty(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>test</p>`, "")
	if len(doc.QueryByClass("nonexistent")) != 0 {
		t.Error("expected empty for nonexistent class")
	}
}

func TestHTMLCheckboxDisabled(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<checkbox disabled>Dis</checkbox>`, "")
	cbs := doc.QueryByTag("checkbox")
	if len(cbs) != 1 {
		t.Fatal("expected 1 checkbox")
	}
}

func TestHTMLSwitchDisabled(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<switch disabled></switch>`, "")
	sws := doc.QueryByTag("switch")
	if len(sws) != 1 {
		t.Fatal("expected 1 switch")
	}
}

// === Feature: Event Delegation (doc.On / doc.QueryAll) ===

func TestDocumentQueryAll(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<button id="b1" class="btn">A</button>
		<button id="b2" class="btn">B</button>
		<p>text</p>
	`, "")

	// By ID
	ws := doc.QueryAll("#b1")
	if len(ws) != 1 {
		t.Fatalf("QueryAll(#b1): expected 1, got %d", len(ws))
	}

	// By class
	ws = doc.QueryAll(".btn")
	if len(ws) != 2 {
		t.Fatalf("QueryAll(.btn): expected 2, got %d", len(ws))
	}

	// By tag
	ws = doc.QueryAll("button")
	if len(ws) != 2 {
		t.Fatalf("QueryAll(button): expected 2, got %d", len(ws))
	}

	// Not found
	ws = doc.QueryAll("#nonexistent")
	if len(ws) != 0 {
		t.Fatalf("QueryAll(#nonexistent): expected 0, got %d", len(ws))
	}

	// Empty selector
	ws = doc.QueryAll("")
	if len(ws) != 0 {
		t.Fatalf("QueryAll(empty): expected 0, got %d", len(ws))
	}

	// By class not found
	ws = doc.QueryAll(".nope")
	if len(ws) != 0 {
		t.Fatalf("QueryAll(.nope): expected 0, got %d", len(ws))
	}
}

func TestDocumentOnClick(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<button id="b1" class="btn">A</button>
		<button id="b2" class="btn">B</button>
	`, "")

	clicked := 0
	doc.On(".btn", "click", func(w widget.Widget) {
		clicked++
	})

	// Verify handlers were registered (buttons have OnClick)
	// We can't easily simulate clicks here, but we can verify no panic
	_ = clicked
}

func TestDocumentOnChange(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<input id="inp" class="field"/>
		<textarea id="ta" class="field">text</textarea>
		<select id="sel" class="field">opts</select>
	`, "")

	doc.On(".field", "change", func(w widget.Widget) {})
	// No panic = success
}

func TestDocumentOnToggle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `
		<checkbox id="cb" class="toggle">Check</checkbox>
		<switch id="sw" class="toggle"></switch>
	`, "")

	doc.On(".toggle", "toggle", func(w widget.Widget) {})
	// No panic = success
}

// === Feature: Dispose ===

func TestDocumentDispose(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<div id="main"><p>Hello</p></div>`, "")

	if doc.Root == nil {
		t.Fatal("expected root before dispose")
	}

	cleanupCalled := false
	doc.addCleanup(func() { cleanupCalled = true })

	doc.Dispose()

	if !cleanupCalled {
		t.Error("expected cleanup to be called")
	}
	if doc.Root != nil {
		t.Error("expected root to be nil after dispose")
	}
	if len(doc.cleanups) != 0 {
		t.Error("expected cleanups to be cleared")
	}
	if len(doc.bindings) != 0 {
		t.Error("expected bindings to be cleared")
	}
}

func TestDocumentDisposeMultipleCleanups(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>test</p>`, "")

	count := 0
	doc.addCleanup(func() { count++ })
	doc.addCleanup(func() { count++ })
	doc.addCleanup(func() { count++ })

	doc.Dispose()
	if count != 3 {
		t.Errorf("expected 3 cleanups called, got %d", count)
	}
}

// === Feature: Data Binding & Templates ===

func TestDocumentSetGetData(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>test</p>`, "")

	// Get before set
	if doc.GetData("key") != nil {
		t.Error("expected nil for unset key")
	}

	doc.SetData("name", "Alice")
	if doc.GetData("name") != "Alice" {
		t.Errorf("expected Alice, got %v", doc.GetData("name"))
	}

	doc.SetData("count", 42)
	if doc.GetData("count") != 42 {
		t.Errorf("expected 42, got %v", doc.GetData("count"))
	}
}

func TestDocumentTemplateInterpolation(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>Hello {{name}}</p>`, "")

	// Before data set, template key resolves to empty
	p := doc.QueryByTag("p")
	if len(p) != 1 {
		t.Fatalf("expected 1 p, got %d", len(p))
	}
	txt, ok := p[0].(*widget.Text)
	if !ok {
		t.Fatal("expected *widget.Text")
	}
	if txt.Text() != "Hello " {
		t.Errorf("expected 'Hello ', got %q", txt.Text())
	}

	// After SetData, binding should update text
	doc.SetData("name", "World")
	if txt.Text() != "Hello World" {
		t.Errorf("expected 'Hello World', got %q", txt.Text())
	}
}

func TestDocumentTemplateMultipleKeys(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<span>{{first}} {{last}}</span>`, "")

	doc.SetData("first", "Jane")
	doc.SetData("last", "Doe")

	spans := doc.QueryByTag("span")
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	txt := spans[0].(*widget.Text)
	if txt.Text() != "Jane Doe" {
		t.Errorf("expected 'Jane Doe', got %q", txt.Text())
	}
}

func TestDocumentTemplateBareText(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<div>Count: {{count}}</div>`, "")

	doc.SetData("count", 5)

	// The bare text inside div should be interpolated
	div := doc.Root.Children()[0]
	if len(div.Children()) != 1 {
		t.Fatalf("expected 1 child in div, got %d", len(div.Children()))
	}
	txt := div.Children()[0].(*widget.Text)
	if txt.Text() != "Count: 5" {
		t.Errorf("expected 'Count: 5', got %q", txt.Text())
	}
}

func TestDocumentTemplateHeading(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<h1>Welcome {{user}}</h1>`, "")

	doc.SetData("user", "Admin")

	h := doc.QueryByTag("h1")
	if len(h) != 1 {
		t.Fatalf("expected 1 h1, got %d", len(h))
	}
	txt := h[0].(*widget.Text)
	if txt.Text() != "Welcome Admin" {
		t.Errorf("expected 'Welcome Admin', got %q", txt.Text())
	}
}

func TestDocumentDataIf(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<div id="msg" data-if="visible"><p>Hello</p></div>`, "")

	// Initially hidden (no data set)
	w := doc.QueryByID("msg")
	if w == nil {
		t.Fatal("expected widget")
	}
	if w.Style().Display != layout.DisplayNone {
		t.Error("expected display:none when data-if key is not set")
	}

	// Set to true
	doc.SetData("visible", true)
	if w.Style().Display == layout.DisplayNone {
		t.Error("expected visible after SetData(visible, true)")
	}

	// Set to false
	doc.SetData("visible", false)
	if w.Style().Display != layout.DisplayNone {
		t.Error("expected hidden after SetData(visible, false)")
	}
}

func TestDocumentDataModel(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<input id="name" data-model="username"/>`, "")

	// SetData should push value to input
	doc.SetData("username", "alice")
	w := doc.QueryByID("name")
	inp, ok := w.(*widget.Input)
	if !ok {
		t.Fatal("expected *widget.Input")
	}
	if inp.Value() != "alice" {
		t.Errorf("expected 'alice', got %q", inp.Value())
	}
}

func TestDocumentDataModelTextArea(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<textarea id="bio" data-model="bio">init</textarea>`, "")

	doc.SetData("bio", "Hello World")
	w := doc.QueryByID("bio")
	ta, ok := w.(*widget.TextArea)
	if !ok {
		t.Fatal("expected *widget.TextArea")
	}
	if ta.Value() != "Hello World" {
		t.Errorf("expected 'Hello World', got %q", ta.Value())
	}
}

func TestExtractTemplateKeys(t *testing.T) {
	keys := extractTemplateKeys("Hello {{name}}, you have {{count}} items")
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
	if keys[0] != "name" || keys[1] != "count" {
		t.Errorf("expected [name, count], got %v", keys)
	}

	// Duplicate keys
	keys = extractTemplateKeys("{{x}} and {{x}}")
	if len(keys) != 1 {
		t.Errorf("expected 1 unique key, got %d", len(keys))
	}

	// No keys
	keys = extractTemplateKeys("no templates here")
	if len(keys) != 0 {
		t.Errorf("expected 0 keys, got %d", len(keys))
	}

	// Unclosed template
	keys = extractTemplateKeys("{{unclosed")
	if len(keys) != 0 {
		t.Errorf("expected 0 keys for unclosed, got %d", len(keys))
	}
}

func TestIsTruthy(t *testing.T) {
	tests := []struct {
		val  interface{}
		want bool
	}{
		{nil, false},
		{true, true},
		{false, false},
		{0, false},
		{1, true},
		{0.0, false},
		{1.5, true},
		{"", false},
		{"hello", true},
		{[]int{1}, true},
	}
	for _, tt := range tests {
		got := isTruthy(tt.val)
		if got != tt.want {
			t.Errorf("isTruthy(%v) = %v, want %v", tt.val, got, tt.want)
		}
	}
}

func TestHTMLMilestone3Meter(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<meter value="0.4"></meter><togglebutton label="粗体"></togglebutton>`, "")
	if len(doc.QueryByTag("meter")) != 1 || len(doc.QueryByTag("togglebutton")) != 1 {
		t.Fatalf("tags meter %d toggle %d children %d", len(doc.QueryByTag("meter")), len(doc.QueryByTag("togglebutton")), len(doc.Root.Children()))
	}
	meters := doc.QueryByTag("meter")
	m := meters[0].(*widget.Meter)
	if m.Value() != 0.4 {
		t.Fatalf("meter value %v", m.Value())
	}
}

func TestDocumentInterpolateNoData(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<p>test</p>`, "")

	result := doc.interpolate("Hello {{missing}}")
	if result != "Hello " {
		t.Errorf("expected 'Hello ', got %q", result)
	}
}

func TestDocumentGetDataNilMap(t *testing.T) {
	doc := &Document{}
	if doc.GetData("key") != nil {
		t.Error("expected nil from nil data map")
	}
}

// TestAutoLayoutSpaceHonorsExplicitChildWidth guards the horizontal Space
// layout: a child that sized itself from its content must not be forced into
// the shared 120px cap, otherwise its label is ellipsized.
func TestAutoLayoutSpaceHonorsExplicitChildWidth(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	space := widget.NewSpace(tree, cfg)

	explicit := widget.NewMessage(tree, "发生了一个错误", cfg)
	st := explicit.Style()
	st.Width = layout.Px(220)
	explicit.SetStyle(st)
	space.AppendChild(explicit)

	implicit := widget.NewMessage(tree, "请注意", cfg)
	space.AppendChild(implicit)

	layoutSpaceHorizontal(tree, space, 0, 0, 800, 40)

	if got := explicit.Bounds().Width; got != 220 {
		t.Errorf("explicit child width ignored: got %.1f, want 220", got)
	}
	if got := implicit.Bounds().Width; got > 120 {
		t.Errorf("implicit child should keep the shared cap: got %.1f", got)
	}
}

// --- Declarative <hexview> / <plaintextview> tags -------------------------

func TestLoadHTMLHexViewTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<hexview id="hv" class="dump" data="48 65 6C 6C 6F" bytes-per-row="8" editable ascii="false"></hexview>`, "")
	hv, ok := doc.QueryByID("hv").(*widget.HexView)
	if !ok {
		t.Fatalf("QueryByID(hv) = %T, want *widget.HexView (unknown tags degrade to Div)", doc.QueryByID("hv"))
	}
	if got := string(hv.Data()); got != "Hello" {
		t.Errorf("data = %q, want %q", got, "Hello")
	}
	if got := hv.BytesPerRow(); got != 8 {
		t.Errorf("bytes-per-row = %d, want 8", got)
	}
	if !hv.Editable() {
		t.Error("bare editable attribute should enable byte editing")
	}
	if hv.ShowASCII() {
		t.Error("ascii=false should hide the ASCII column")
	}
	if n := len(doc.QueryByTag("hexview")); n != 1 {
		t.Errorf("QueryByTag(hexview) = %d, want 1", n)
	}
	if n := len(doc.QueryByClass("dump")); n != 1 {
		t.Errorf("QueryByClass(dump) = %d, want 1", n)
	}
}

func TestLoadHTMLHexViewLiteralAndHexForms(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<hexview id="literal">Hello</hexview><hexview id="prefixed" data="0x48,0x69-20"/>`+
			`<hexview id="fixed" data="41 42" editable="false" bytes-per-row="32"/>`, "")

	lit := doc.QueryByID("literal").(*widget.HexView)
	if got := string(lit.Data()); got != "Hello" {
		t.Errorf("literal data = %q, want Hello", got)
	}
	pre := doc.QueryByID("prefixed").(*widget.HexView)
	if got := string(pre.Data()); got != "Hi " {
		t.Errorf("prefixed/separated data = %q, want %q", got, "Hi ")
	}
	fixed := doc.QueryByID("fixed").(*widget.HexView)
	if fixed.Editable() {
		t.Error("editable=false must keep the widget read-only")
	}
	if got := fixed.BytesPerRow(); got != 32 {
		t.Errorf("bytes-per-row = %d, want 32", got)
	}
}

func TestLoadHTMLPlainTextViewTag(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		"<plaintextview id=\"pv\" line-numbers=\"false\" case-sensitive=\"true\">first\nsecond</plaintextview>"+
			`<plaintextview id="selfclose" text="only text"/>`, "")

	pv, ok := doc.QueryByID("pv").(*widget.PlainTextView)
	if !ok {
		t.Fatalf("QueryByID(pv) = %T, want *widget.PlainTextView", doc.QueryByID("pv"))
	}
	if got := pv.Lines(); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("lines = %#v, want [first second]", got)
	}
	if pv.ShowLineNumbers() {
		t.Error("line-numbers=false should hide the gutter")
	}
	if !pv.CaseSensitive() {
		t.Error("case-sensitive=true should disable case folding in Find")
	}
	sc, ok := doc.QueryByID("selfclose").(*widget.PlainTextView)
	if !ok {
		t.Fatalf("self-closing tag degraded to %T", doc.QueryByID("selfclose"))
	}
	if got := sc.Text(); got != "only text" {
		t.Errorf("text attribute = %q, want %q", got, "only text")
	}
}

// applyCSS runs on every parsed element. Without a viewport-specific guard it
// replaces the constructor style with layout.DefaultStyle() and silently drops
// PreferredHeight / overflow:scroll, which breaks both AutoLayout and CSSLayout.
func TestViewportTagsKeepCSSLayoutHints(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<style>.dump { color: #333; }</style>`+
		`<hexview id="hv" class="dump"/><plaintextview id="pv" class="dump"/>`+
		`<hexview id="styled" style="height:240px; overflow:hidden"/>`, "")

	hv := doc.QueryByID("hv").(*widget.HexView)
	if got, want := hv.Style().Height, layout.Px(hv.PreferredHeight()); got != want {
		t.Errorf("hexview height = %+v, want intrinsic %+v", got, want)
	}
	if got := hv.Style().Overflow; got != layout.OverflowScroll {
		t.Errorf("hexview overflow = %v, want scroll", got)
	}
	if got := hv.Style().WhiteSpace; got != layout.WhiteSpacePre {
		t.Errorf("hexview white-space = %v, want pre", got)
	}

	pv := doc.QueryByID("pv").(*widget.PlainTextView)
	if got, want := pv.Style().Height, layout.Px(pv.PreferredHeight()); got != want {
		t.Errorf("plaintextview height = %+v, want intrinsic %+v", got, want)
	}
	if got := pv.Style().Overflow; got != layout.OverflowScroll {
		t.Errorf("plaintextview overflow = %v, want scroll", got)
	}

	styled := doc.QueryByID("styled").(*widget.HexView)
	if got := styled.Style().Height.Amount; got != 240 {
		t.Errorf("explicit CSS height ignored: got %v, want 240", got)
	}
	if got := styled.Style().Overflow; got != layout.OverflowHidden {
		t.Errorf("explicit CSS overflow ignored: got %v, want hidden", got)
	}
}

func TestCSSLayoutViewportDoesNotGrowWithPayload(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<div style="display:flex; flex-direction:column; width:600px; height:900px">`+
			`<hexview id="hv"/><plaintextview id="pv"/></div>`, "")

	hv := doc.QueryByID("hv").(*widget.HexView)
	pv := doc.QueryByID("pv").(*widget.PlainTextView)
	// A large capture must not stretch the viewport: both widgets scroll their
	// own content inside the intrinsic height hint.
	hv.SetData(make([]byte, 4096))
	lines := make([]string, 500)
	for i := range lines {
		lines[i] = "line"
	}
	pv.SetText(strings.Join(lines, "\n"))

	CSSLayout(tree, doc.Root, 600, 900, cfg)

	if got, want := hv.Bounds().Height, hv.PreferredHeight(); diff(got, want) > 1 {
		t.Errorf("hexview computed height %.1f, want intrinsic %.1f", got, want)
	}
	if got, want := pv.Bounds().Height, pv.PreferredHeight(); diff(got, want) > 1 {
		t.Errorf("plaintextview computed height %.1f, want intrinsic %.1f", got, want)
	}
	if hv.Bounds().Width <= 0 || pv.Bounds().Width <= 0 {
		t.Errorf("viewports collapsed: hex %+v text %+v", hv.Bounds(), pv.Bounds())
	}
	if pv.Bounds().Y < hv.Bounds().Y+hv.Bounds().Height-1 {
		t.Errorf("viewports are not stacked: hex %+v text %+v", hv.Bounds(), pv.Bounds())
	}
}

func TestAutoLayoutViewportUsesIntrinsicHeight(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<div id="card"><hexview id="hv"/><plaintextview id="pv"/></div>`, "")
	card := doc.QueryByID("card").(*widget.Div)
	hv := doc.QueryByID("hv").(*widget.HexView)
	pv := doc.QueryByID("pv").(*widget.PlainTextView)
	hv.SetData(make([]byte, 4096))
	lines := make([]string, 500)
	for i := range lines {
		lines[i] = "line"
	}
	pv.SetText(strings.Join(lines, "\n"))

	// layoutSection is the AutoLayout path for a demo card / inspector card.
	layoutSection(tree, card, 0, 0, 600, 900)
	if got, want := hv.Bounds().Height, hv.PreferredHeight(); diff(got, want) > 1 {
		t.Errorf("hexview AutoLayout height %.1f, want intrinsic %.1f", got, want)
	}
	if got, want := pv.Bounds().Height, pv.PreferredHeight(); diff(got, want) > 1 {
		t.Errorf("plaintextview AutoLayout height %.1f, want intrinsic %.1f", got, want)
	}
}

// AutoLayout's height estimate used to ignore CSS for every widget without a
// dedicated case, so a declarative <descriptions style="height:96px"/> showed
// only its title. An author-declared height must win, while constructor
// intrinsic hints (HexView) and the 36px fallback stay unchanged.
func TestAutoLayoutRespectsExplicitCSSHeight(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<style>#fromclass { height: 80px; }</style>`+
			`<div id="card">`+
			`<virtualgrid id="sized" style="height:120px"/>`+
			`<virtualgrid id="fromclass"/>`+
			`<virtuallist id="plain" count="60" item-height="28"/>`+
			`<hexview id="hv" data="00 11"/>`+
			`</div>`, "")
	card := doc.QueryByID("card").(*widget.Div)
	layoutSection(tree, card, 0, 0, 600, 900)

	sized := doc.QueryByID("sized").(*widget.VirtualGrid)
	fromClass := doc.QueryByID("fromclass").(*widget.VirtualGrid)
	plain := doc.QueryByID("plain").(*widget.VirtualList)
	hv := doc.QueryByID("hv").(*widget.HexView)
	if got := sized.Bounds().Height; got != 120 {
		t.Errorf("inline CSS height = %.1f, want 120", got)
	}
	if got := fromClass.Bounds().Height; got != 80 {
		t.Errorf("stylesheet height = %.1f, want 80", got)
	}
	if got := plain.Bounds().Height; got != 36 {
		t.Errorf("widget without a CSS height = %.1f, want the 36px fallback", got)
	}
	if got, want := hv.Bounds().Height, hv.PreferredHeight(); diff(got, want) > 1 {
		t.Errorf("hexview intrinsic height %.1f, want %.1f", got, want)
	}
	if fromClass.Bounds().Y < sized.Bounds().Y+120 {
		t.Error("layout did not advance past the explicit 120px element")
	}
	if got := sectionHeight(tree, card); got < 120+80+36 {
		t.Errorf("section height %.1f does not account for explicit heights", got)
	}
}

func TestParseCSSPx(t *testing.T) {
	cases := []struct {
		in   string
		want float32
		ok   bool
	}{
		{"120px", 120, true},
		{" 96 ", 96, true},
		{"50%", 0, false},
		{"auto", 0, false},
		{"-4px", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseCSSPx(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseCSSPx(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func diff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}

// --- self-closing tags and parse diagnostics ------------------------------

// A `<tag/>` element is an empty element, not a missing one. Historically the
// parser returned before the main switch for every self-closing tag except
// hexview/plaintextview, so `<button/>`, `<table/>` and even `<div/>`
// silently vanished from the document.
func TestLoadHTMLSelfClosingTagsCreateWidgets(t *testing.T) {
	cases := []struct {
		tag  string
		want string
	}{
		{"input", "*widget.Input"},
		{"button", "*widget.Button"},
		{"textarea", "*widget.TextArea"},
		{"select", "*widget.Select"},
		{"table", "*widget.Table"},
		{"tabs", "*widget.Tabs"},
		{"splitter", "*widget.Splitter"},
		{"plot", "*widget.Plot"},
		{"hexview", "*widget.HexView"},
		{"plaintextview", "*widget.PlainTextView"},
		{"div", "*widget.Div"},
		{"section", "*widget.Div"},
	}
	for _, tc := range cases {
		t.Run(tc.tag, func(t *testing.T) {
			tree := core.NewTree()
			cfg := widget.DefaultConfig()
			doc := LoadHTMLDocument(tree, cfg, `<`+tc.tag+` id="probe"/>`, "")
			w := doc.QueryByID("probe")
			if w == nil {
				t.Fatalf("<%s/> was dropped from the document", tc.tag)
			}
			if got := fmt.Sprintf("%T", w); got != tc.want {
				t.Errorf("<%s/> produced %s, want %s", tc.tag, got, tc.want)
			}
			if len(doc.Root.Children()) != 1 {
				t.Errorf("<%s/> produced %d root children, want 1", tc.tag, len(doc.Root.Children()))
			}
			if warns := doc.Warnings(); len(warns) != 0 {
				t.Errorf("known tag <%s/> produced warnings: %v", tc.tag, warns)
			}
		})
	}
}

// selfClosing is parser state, so it must not leak into the following sibling
// or swallow its body.
func TestLoadHTMLSelfClosingDoesNotConsumeSiblingBody(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<button id="sc"/><div id="empty"/><div id="holder"><p id="body">Hello</p></div><button id="last">Go</button>`, "")
	for _, id := range []string{"sc", "empty", "holder", "body", "last"} {
		if doc.QueryByID(id) == nil {
			t.Errorf("#%s is missing after a self-closing sibling", id)
		}
	}
	if len(doc.Root.Children()) != 4 {
		t.Errorf("root has %d children, want 4", len(doc.Root.Children()))
	}
	holder := doc.QueryByID("holder")
	if holder == nil || len(holder.Children()) != 1 {
		t.Error("the container after a self-closing tag lost its child")
	}
	if body, ok := doc.QueryByID("body").(*widget.Text); !ok {
		t.Error("sibling <p> must still produce a Text widget")
	} else if got := body.Text(); got != "Hello" {
		t.Errorf("sibling text = %q, want Hello", got)
	}
}

// A self-closing element whose case normally reads a text body must not run
// readTextContent: without that guard the parser scans for a `</button>` that
// never comes and swallows every following element into the button label.
func TestLoadHTMLSelfClosingTextTagDoesNotSwallowSibling(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<button id="sc"/><p id="keep">Hello</p>`, "")
	if doc.QueryByID("sc") == nil {
		t.Fatal("<button/> was dropped")
	}
	keep := doc.QueryByID("keep")
	if keep == nil {
		t.Fatal("<button/> swallowed the following <p>")
	}
	if got := keep.(*widget.Text).Text(); got != "Hello" {
		t.Errorf("sibling text = %q, want Hello", got)
	}
	if len(doc.Root.Children()) != 2 {
		t.Errorf("root has %d children, want 2", len(doc.Root.Children()))
	}
}

func TestLoadHTMLSelfClosingViewportAttributes(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<hexview id="hv" data="48 65 6C 6C 6F" bytes-per-row="8" editable/>`+
			`<plaintextview id="pv" text="hello"/>`, "")
	hvWidget, pvWidget := doc.QueryByID("hv"), doc.QueryByID("pv")
	if hvWidget == nil || pvWidget == nil {
		t.Fatalf("self-closing viewport tags were dropped: hv=%v pv=%v", hvWidget, pvWidget)
	}
	hv := hvWidget.(*widget.HexView)
	if got := string(hv.Data()); got != "Hello" {
		t.Errorf("hexview data = %q, want Hello", got)
	}
	if hv.BytesPerRow() != 8 || !hv.Editable() {
		t.Errorf("hexview attributes lost: bpr=%d editable=%v", hv.BytesPerRow(), hv.Editable())
	}
	pv := pvWidget.(*widget.PlainTextView)
	if got := pv.Text(); got != "hello" {
		t.Errorf("plaintextview text = %q, want hello", got)
	}
}

func TestLoadHTMLUnknownTagWarnings(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<hexviwe id="typo"/><foobar/><div id="ok"></div>`, "")
	warns := doc.Warnings()
	if len(warns) != 2 {
		t.Fatalf("warnings = %v, want 2 (one per unknown tag)", warns)
	}
	if warns[0].Tag != "hexviwe" || warns[1].Tag != "foobar" {
		t.Errorf("warning tags = %q, %q", warns[0].Tag, warns[1].Tag)
	}
	if !strings.Contains(warns[0].Message, "hexviwe") {
		t.Errorf("warning message lacks the offending tag: %q", warns[0].Message)
	}
	// Unknown tags still render, so a typo degrades into a visible empty box
	// instead of an unexplained layout hole.
	if doc.QueryByID("typo") == nil {
		t.Error("unknown tag should fall back to a Div, not disappear")
	}
	if doc.QueryByID("ok") == nil {
		t.Error("known sibling should still be parsed")
	}
	warns[0].Tag = "mutated"
	if doc.Warnings()[0].Tag != "hexviwe" {
		t.Error("Warnings() must return a copy")
	}
}

// --- constructor style survives HTML/CSS ----------------------------------

// applyCSS used to replace a widget's layout.Style wholesale with
// layout.DefaultStyle(), zeroing every intrinsic size, padding and viewport
// hint unless the widget happened to be on a hard-coded allowlist.
func TestLoadHTMLPreservesIntrinsicWidgetStyle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<select id="sel"/><switch id="sw"/><avatar id="av"/><progress id="pg"/>`+
			`<card id="card"/><hexview id="hv"/><plaintextview id="pv"/>`, "")

	checks := []struct {
		id    string
		field string
		got   layout.Value
		want  layout.Value
	}{
		{"sel", "height", doc.QueryByID("sel").Style().Height, layout.Px(32)},
		{"sel", "padding-left", doc.QueryByID("sel").Style().Padding.Left, layout.Px(8)},
		{"sw", "width", doc.QueryByID("sw").Style().Width, layout.Px(44)},
		{"sw", "height", doc.QueryByID("sw").Style().Height, layout.Px(22)},
		{"av", "width", doc.QueryByID("av").Style().Width, layout.Px(48)},
		{"av", "height", doc.QueryByID("av").Style().Height, layout.Px(48)},
		{"pg", "height", doc.QueryByID("pg").Style().Height, layout.Px(8)},
		{"card", "padding-top", doc.QueryByID("card").Style().Padding.Top, layout.Px(24)},
		{"card", "padding-left", doc.QueryByID("card").Style().Padding.Left, layout.Px(24)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("#%s %s = %+v, want %+v", c.id, c.field, c.got, c.want)
		}
	}
	for _, id := range []string{"hv", "pv"} {
		s := doc.QueryByID(id).Style()
		if s.Overflow != layout.OverflowScroll {
			t.Errorf("#%s overflow = %v, want scroll viewport", id, s.Overflow)
		}
		if s.WhiteSpace != layout.WhiteSpacePre {
			t.Errorf("#%s white-space = %v, want pre", id, s.WhiteSpace)
		}
		if s.Height.Amount <= 0 {
			t.Errorf("#%s lost its intrinsic viewport height", id)
		}
	}
}

// CSS remains authoritative: an explicit declaration overrides the
// constructor value, and a longhand override must not zero the other edges.
func TestLoadHTMLCSSOverridesIntrinsicStyle(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<switch id="sw" style="width:100px;height:50px"/>`+
			`<card id="card" style="padding-top:4px"/>`, "")
	sw := doc.QueryByID("sw").Style()
	if sw.Width != layout.Px(100) || sw.Height != layout.Px(50) {
		t.Errorf("CSS dimensions were ignored: %+v / %+v", sw.Width, sw.Height)
	}
	padding := doc.QueryByID("card").Style().Padding
	if padding.Top != layout.Px(4) {
		t.Errorf("CSS padding-top = %+v, want 4px", padding.Top)
	}
	if padding.Left != layout.Px(24) || padding.Bottom != layout.Px(24) || padding.Right != layout.Px(24) {
		t.Errorf("a single padding longhand wiped the other intrinsic edges: %+v", padding)
	}
}

// Container flow is CSS-owned. A programmatic Div is a flex column, but an
// HTML <div> must keep CSS's block-flow default. DisplayNone is different:
// it is an overlay's initial hidden state and must survive.
func TestLoadHTMLFlowPropertiesStayCSSOwned(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<div id="d"/><dialog id="dlg"/>`, "")
	if got := doc.QueryByID("d").Style().Display; got != layout.DisplayBlock {
		t.Errorf("<div> display = %v, want CSS block default", got)
	}
	if got := doc.QueryByID("d").Style().FlexDirection; got != layout.FlexDirectionRow {
		t.Errorf("<div> flex-direction = %v, want CSS row default", got)
	}
	if got := doc.QueryByID("dlg").Style().Display; got != layout.DisplayNone {
		t.Errorf("<dialog> lost its hidden initial state: display = %v", got)
	}
}

func TestLoadHTMLGenericContainersDoNotWarn(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, `<style>#x{width:10px}</style>`+
		`<div><section><nav><ul><li>item</li></ul></nav>`+
		`<article><label>Name</label><pre>code</pre><strong>bold</strong></article>`+
		`<table><thead><tr><th>h</th></tr></thead><tbody><tr><td>d</td></tr></tbody></table>`+
		`</section></div>`, "")
	if warns := doc.Warnings(); len(warns) != 0 {
		t.Errorf("ordinary HTML produced false warnings: %v", warns)
	}
}

// --- declarative tags for the remaining widget constructors ---------------

const declarativeTagHTML = `<descriptions id="desc" title="Details" columns="2" bordered="false" ` +
	`items="Host: example.com; Status: 200 OK"/>` +
	`<menubar id="mb" items="File, Edit, View" height="28"/>` +
	`<rangeinput id="ri" min="10" max="90" low="20" high="70" step="5"/>` +
	`<timepicker id="tp" value="12:34:56" seconds/>` +
	`<virtualgrid id="vg" cols="3" rows="12" cell-width="60" cell-height="30" gap="4"/>` +
	`<virtuallist id="vl" count="40" item-height="24"/>`

func TestLoadHTMLDeclarativeWidgetTags(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg, declarativeTagHTML, "")
	if warns := doc.Warnings(); len(warns) != 0 {
		t.Fatalf("known declarative tags produced warnings: %v", warns)
	}
	if got := len(doc.Root.Children()); got != 6 {
		t.Fatalf("root has %d children, want 6 (a self-closing tag must not swallow its siblings)", got)
	}

	desc, ok := doc.QueryByID("desc").(*widget.Descriptions)
	if !ok {
		t.Fatalf("#desc is %T, want *widget.Descriptions", doc.QueryByID("desc"))
	}
	if desc.Title() != "Details" || desc.Columns() != 2 || desc.Bordered() {
		t.Errorf("descriptions attributes lost: title=%q columns=%d bordered=%v", desc.Title(), desc.Columns(), desc.Bordered())
	}
	if items := desc.Items(); len(items) != 2 || items[0].Label != "Host" || items[0].Value != "example.com" || items[1].Value != "200 OK" {
		t.Errorf("descriptions items = %+v", items)
	}

	mb, ok := doc.QueryByID("mb").(*widget.MenuBar)
	if !ok {
		t.Fatalf("#mb is %T, want *widget.MenuBar", doc.QueryByID("mb"))
	}
	if mb.Height() != 28 {
		t.Errorf("menubar height = %v, want 28", mb.Height())
	}
	if items := mb.Items(); len(items) != 3 || items[0].Label != "File" || items[2].Label != "View" {
		t.Errorf("menubar items = %+v", items)
	}

	ri, ok := doc.QueryByID("ri").(*widget.RangeInput)
	if !ok {
		t.Fatalf("#ri is %T, want *widget.RangeInput", doc.QueryByID("ri"))
	}
	if ri.Low() != 20 || ri.High() != 70 {
		t.Errorf("rangeinput value = [%v, %v], want [20, 70]", ri.Low(), ri.High())
	}

	tp, ok := doc.QueryByID("tp").(*widget.TimePicker)
	if !ok {
		t.Fatalf("#tp is %T, want *widget.TimePicker", doc.QueryByID("tp"))
	}
	if tp.Hour() != 12 || tp.Minute() != 34 || tp.Second() != 56 {
		t.Errorf("timepicker value = %d:%d:%d, want 12:34:56", tp.Hour(), tp.Minute(), tp.Second())
	}

	vg, ok := doc.QueryByID("vg").(*widget.VirtualGrid)
	if !ok {
		t.Fatalf("#vg is %T, want *widget.VirtualGrid", doc.QueryByID("vg"))
	}
	if vg.Cols() != 3 || vg.RowCount() != 12 {
		t.Errorf("virtualgrid dimensions = %dx%d, want 3x12", vg.Cols(), vg.RowCount())
	}
	// TotalHeight is rows * (cellHeight + gap), so it proves both attributes.
	if got := vg.TotalHeight(); got != 12*(30+4) {
		t.Errorf("virtualgrid total height = %v, want %v", got, 12*(30+4))
	}

	vl, ok := doc.QueryByID("vl").(*widget.VirtualList)
	if !ok {
		t.Fatalf("#vl is %T, want *widget.VirtualList", doc.QueryByID("vl"))
	}
	if got := vl.ContentHeight(); got != 40*24 {
		t.Errorf("virtuallist content height = %v, want %v", got, 40*24)
	}
}

// A non-self-closing tag can spell its items as body text, and that body must
// win over the items attribute without eating the following sibling.
func TestLoadHTMLDeclarativeTagBodyOverridesItems(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<descriptions id="desc" items="Old: value">Name: sample; Role: tester</descriptions>`+
			`<menubar id="mb" items="Old">File, View</menubar>`+
			`<p id="after">tail</p>`, "")
	if warns := doc.Warnings(); len(warns) != 0 {
		t.Errorf("body-form tags produced warnings: %v", warns)
	}
	desc := doc.QueryByID("desc").(*widget.Descriptions)
	if items := desc.Items(); len(items) != 2 || items[0].Label != "Name" || items[1].Value != "tester" {
		t.Errorf("body items did not override the attribute: %+v", items)
	}
	mb := doc.QueryByID("mb").(*widget.MenuBar)
	if items := mb.Items(); len(items) != 2 || items[0].Label != "File" || items[1].Label != "View" {
		t.Errorf("body menu items = %+v", items)
	}
	after := doc.QueryByID("after")
	if after == nil {
		t.Fatal("the tag body swallowed the following <p>")
	}
	if text, ok := after.(*widget.Text); !ok || text.Text() != "tail" {
		t.Errorf("following sibling = %T %v, want Text(tail)", after, after)
	}
	if got := len(doc.Root.Children()); got != 3 {
		t.Errorf("root has %d children, want 3", got)
	}
}

// VirtualList returns early when no renderer is installed, so a declarative
// tag needs a default one or it renders as an invisible box on its first frame.
func TestLoadHTMLVirtualListTagRendersRows(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	doc := LoadHTMLDocument(tree, cfg,
		`<div style="display:flex; flex-direction:column; width:300px; height:200px">`+
			`<virtuallist id="vl" count="40" item-height="24" style="height:200px"/></div>`, "")
	vl := doc.QueryByID("vl").(*widget.VirtualList)
	CSSLayout(tree, doc.Root, 300, 200, cfg)
	if vl.Bounds().IsEmpty() {
		t.Fatal("virtuallist collapsed in CSS layout")
	}
	buf := render.NewCommandBuffer()
	vl.Draw(buf)
	if buf.Len() == 0 {
		t.Fatal("declarative virtuallist painted nothing: default renderer is missing")
	}
}

// All six tags must survive a real CSS layout pass with usable geometry.
func TestLoadHTMLDeclarativeTagsUnderCSSLayout(t *testing.T) {
	tree := core.NewTree()
	cfg := widget.DefaultConfig()
	html := `<div style="display:flex; flex-direction:column; width:400px; height:900px">` +
		`<descriptions id="desc" style="height:120px"/>` +
		`<menubar id="mb" style="height:32px"/>` +
		`<rangeinput id="ri" style="height:40px"/>` +
		`<timepicker id="tp" style="height:40px"/>` +
		`<virtualgrid id="vg" style="height:200px"/>` +
		`<virtuallist id="vl" style="height:200px"/></div>`
	doc := LoadHTMLDocument(tree, cfg, html, "")
	CSSLayout(tree, doc.Root, 400, 900, cfg)
	prevBottom := float32(-1)
	for _, id := range []string{"desc", "mb", "ri", "tp", "vg", "vl"} {
		w := doc.QueryByID(id)
		if w == nil {
			t.Fatalf("#%s missing", id)
		}
		b := tree.Get(w.ElementID()).Layout().Bounds
		if b.Width <= 0 || b.Height <= 0 {
			t.Errorf("#%s collapsed in CSS layout: %+v", id, b)
		}
		if b.Y < prevBottom-1 {
			t.Errorf("#%s overlaps the previous tag: y=%.1f, previous bottom=%.1f", id, b.Y, prevBottom)
		}
		prevBottom = b.Y + b.Height
	}
}
