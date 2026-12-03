// Demo showcases the GoUI widget library in a component documentation layout.
// Click a sidebar item to view that component's demo.
// Run: go run ./cmd/demo
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	ui "github.com/kasuganosora/ui"
	"github.com/kasuganosora/ui/core"
	"github.com/kasuganosora/ui/layout"
	uimath "github.com/kasuganosora/ui/math"
	"github.com/kasuganosora/ui/widget"
)

// nav maps sidebar list item values to their content section IDs.
var nav = []struct{ value, section string }{
	{"button", "sec-button"},
	{"link", "sec-link"},
	{"input", "sec-input"},
	{"textarea", "sec-textarea"},
	{"inputnumber", "sec-inputnumber"},
	{"select", "sec-select"},
	{"checkbox", "sec-checkbox"},
	{"radio", "sec-radio"},
	{"switch", "sec-switch"},
	{"slider", "sec-slider"},
	{"rate", "sec-rate"},
	{"tag", "sec-tag"},
	{"badge", "sec-badge"},
	{"avatar", "sec-avatar"},
	{"progress", "sec-progress"},
	{"table", "sec-table"},
	{"hexview", "sec-hexview"},
	{"plaintextview", "sec-plaintextview"},
	{"declarative", "sec-declarative"},
	{"list", "sec-list"},
	{"card", "sec-card"},
	{"statistic", "sec-statistic"},
	{"collapse", "sec-collapse"},
	{"timeline", "sec-timeline"},
	{"tabs", "sec-tabs"},
	{"menu", "sec-menu"},
	{"breadcrumb", "sec-breadcrumb"},
	{"pagination", "sec-pagination"},
	{"steps", "sec-steps"},
	{"alert", "sec-alert"},
	{"message", "sec-message"},
	{"loading", "sec-loading"},
	{"empty", "sec-empty"},
	{"divider", "sec-divider"},
	{"grid", "sec-grid"},
	{"space", "sec-space"},
	{"panel", "sec-panel"},
	{"tooltip", "sec-tooltip"},
	{"texttest", "sec-texttest"},
	{"emoji", "sec-emoji"},
}

var backendValues = []string{"auto", "metal", "vulkan", "dx11", "dx9", "gl"}

// parseBackend maps a CLI value to a ui.BackendType. Unknown values are an
// error instead of silently falling back to auto, which used to hide typos.
func parseBackend(name string) (ui.BackendType, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return ui.BackendAuto, nil
	case "metal", "mtl":
		return ui.BackendMetal, nil
	case "vulkan", "vk":
		return ui.BackendVulkan, nil
	case "dx11", "d3d11", "directx":
		return ui.BackendDX11, nil
	case "dx9", "d3d9", "directx9":
		return ui.BackendDX9, nil
	case "gl", "opengl":
		return ui.BackendOpenGL, nil
	default:
		return ui.BackendAuto, fmt.Errorf("未知的渲染后端 %q（可选：%s）", name, strings.Join(backendValues, ", "))
	}
}

// sectionByValue resolves a sidebar value to its content section id.
func sectionByValue(value string) (string, bool) {
	for _, n := range nav {
		if n.value == value {
			return n.section, true
		}
	}
	return "", false
}

func sectionValues() []string {
	out := make([]string, 0, len(nav))
	for _, n := range nav {
		out = append(out, n.value)
	}
	return out
}

func main() {
	backendFlag := flag.String("backend", "auto", "渲染后端（auto, metal, vulkan, dx11, dx9, gl）")
	sectionFlag := flag.String("section", "button", "启动时展示的组件（侧栏 value，例如 button、input、emoji）")
	flag.Parse()

	backend, err := parseBackend(*backendFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		os.Exit(2)
	}
	initialSection, ok := sectionByValue(*sectionFlag)
	if !ok {
		fmt.Fprintf(os.Stderr, "错误：未知组件 %q（可选：%s）\n", *sectionFlag, strings.Join(sectionValues(), ", "))
		os.Exit(2)
	}

	fmt.Printf("GoUI 组件库 demo：后端=%s，初始组件=%s\n", *backendFlag, *sectionFlag)
	if ui.NewFontEngine() == nil {
		fmt.Fprintln(os.Stderr, "提示：未检测到 FreeType，已切换到纯 Go 字体引擎；彩色 Emoji 需要安装 FreeType 才能显示。")
	}

	app, err := ui.NewApp(ui.AppOptions{
		Title:   "GoUI — 组件库文档",
		Width:   1280,
		Height:  800,
		Backend: backend,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer app.Destroy()

	doc := app.LoadHTML(demoHTML)

	// Setup page navigation: click sidebar → show one section
	setupNavigation(doc, initialSection)

	// Setup programmatic widgets
	setupDemoWidgets(doc, app.Tree(), app.Config())

	// Setup event bindings
	setupEventBindings(doc)

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

// setupNavigation wires sidebar list to show/hide content sections.
func setupNavigation(doc *ui.Document, initialSection string) {
	// An unknown section would hide every panel and leave an empty window.
	valid := false
	initialValue := "button"
	for _, n := range nav {
		if n.section == initialSection {
			valid = true
			initialValue = n.value
			break
		}
	}
	if !valid {
		initialSection = "sec-button"
	}

	showSection := func(targetID string) {
		for _, n := range nav {
			w := doc.QueryByID(n.section)
			if w == nil {
				continue
			}
			s := w.Style()
			if n.section == targetID {
				s.Display = layout.DisplayBlock
			} else {
				s.Display = layout.DisplayNone
			}
			w.SetStyle(s)
		}
	}

	showSection(initialSection)

	// Wire up sidebar list onChange. Keep its highlight in sync with -section
	// so the visible panel and the selected item never disagree.
	if ls, ok := doc.QueryByID("sidebar-nav").(*widget.List); ok {
		ls.SetSelectedValue(initialValue)
		ls.OnChange(func(value string) {
			if sec, ok := sectionByValue(value); ok {
				showSection(sec)
			}
		})
	}
}

// buttonBindings is the single source of truth for the clickable buttons in
// the Button section. Document.OnClick silently ignores unknown ids, so the
// tests verify that every id here really exists in demoHTML.
var buttonBindings = []struct{ id, label string }{
	{"btn-default", "默认按钮"},
	{"btn-primary", "主要按钮"},
	{"btn-danger", "危险按钮"},
	{"btn-warning", "警告按钮"},
	{"btn-success", "成功按钮"},
	{"btn-outline-default", "默认描边"},
	{"btn-outline-primary", "主要描边"},
	{"btn-outline-danger", "危险描边"},
	{"btn-outline-warning", "警告描边"},
	{"btn-outline-success", "成功描边"},
	{"btn-dashed-default", "默认虚框"},
	{"btn-dashed-primary", "主要虚框"},
	{"btn-dashed-danger", "危险虚框"},
	{"btn-text-default", "默认文字"},
	{"btn-text-primary", "主要文字"},
	{"btn-text-danger", "危险文字"},
}

// setupEventBindings wires up event handlers for widgets created via HTML.
func setupEventBindings(doc *ui.Document) {
	for _, b := range buttonBindings {
		id, label := b.id, b.label
		if doc.QueryByID(id) == nil {
			fmt.Fprintf(os.Stderr, "警告：demo 缺少按钮 id=%q，事件绑定不会生效\n", id)
			continue
		}
		doc.OnClick(id, func() { fmt.Printf("[Button] %s clicked\n", label) })
	}

	// OnChange/OnToggle are also no-ops for unknown ids; warn once so a typo
	// cannot silently disable a demo control.
	for _, id := range []string{"input-basic", "textarea-basic", "cb-apple", "cb-banana", "sw-basic", "select-basic"} {
		if doc.QueryByID(id) == nil {
			fmt.Fprintf(os.Stderr, "警告：demo 缺少控件 id=%q，事件绑定不会生效\n", id)
		}
	}

	doc.OnChange("input-basic", func(v string) { fmt.Printf("[Input] = %q\n", v) })
	doc.OnChange("textarea-basic", func(v string) { fmt.Printf("[TextArea] len=%d\n", len(v)) })
	doc.OnToggle("cb-apple", func(v bool) { fmt.Printf("[Checkbox] 苹果 = %v\n", v) })
	doc.OnToggle("cb-banana", func(v bool) { fmt.Printf("[Checkbox] 香蕉 = %v\n", v) })
	doc.OnToggle("sw-basic", func(v bool) { fmt.Printf("[Switch] = %v\n", v) })

	if sel, ok := doc.QueryByID("select-basic").(*widget.Select); ok {
		sel.SetOptions([]widget.SelectOption{
			{Label: "北京", Value: "beijing"},
			{Label: "上海", Value: "shanghai"},
			{Label: "广州", Value: "guangzhou"},
			{Label: "深圳", Value: "shenzhen"},
			{Label: "杭州", Value: "hangzhou"},
		})
		sel.SetValue("beijing")
		sel.OnChange(func(v string) { fmt.Printf("[Select] = %s\n", v) })
	}
}

// setupDemoWidgets creates programmatic widgets and inserts them into placeholder containers.
func setupDemoWidgets(doc *ui.Document, tree *core.Tree, cfg *widget.Config) {
	type container interface {
		widget.Widget
		AppendChild(widget.Widget)
	}
	get := func(id string) container {
		w := doc.QueryByID(id)
		if w == nil {
			return nil
		}
		if c, ok := w.(container); ok {
			return c
		}
		return nil
	}

	// Message pills live in a horizontal Space, whose flex layout gives each
	// child a fixed 120px width. Size them from their label instead so the
	// renderer has room for the full text instead of an ellipsis.
	for _, w := range doc.QueryByTag("message") {
		m, ok := w.(*widget.Message)
		if !ok {
			continue
		}
		labelW := float32(len([]rune(m.Content()))) * cfg.FontSize
		if cfg.TextRenderer != nil {
			labelW = cfg.TextRenderer.MeasureText(m.Content(), cfg.FontSize)
		}
		st := m.Style()
		st.Width = layout.Px(labelW + cfg.SpaceMD*2 + 16 + cfg.SpaceSM + 20 + 8)
		m.SetStyle(st)
	}

	// --- Divider ---
	if c := get("demo-divider"); c != nil {
		d := widget.NewDivider(tree, cfg)
		d.SetColor(uimath.ColorHex("#e8e8e8"))
		d.SetContent("分割线文字")
		c.AppendChild(d)
	}

	// --- Slider ---
	if c := get("demo-slider"); c != nil {
		s := widget.NewSlider(tree, cfg)
		s.SetMin(0)
		s.SetMax(100)
		s.SetValue(40)
		s.SetStep(1)
		s.OnChange(func(v float32) { fmt.Printf("[Slider] = %.0f\n", v) })
		c.AppendChild(s)
	}

	// --- InputNumber ---
	if c := get("demo-inputnumber"); c != nil {
		n := widget.NewInputNumber(tree, cfg)
		n.SetValue(5)
		n.SetMin(0)
		n.SetMax(100)
		n.SetStep(1)
		n.OnChange(func(v float64) { fmt.Printf("[InputNumber] = %.0f\n", v) })
		c.AppendChild(n)
	}

	// --- Rate ---
	if c := get("demo-rate"); c != nil {
		r := widget.NewRate(tree, cfg)
		r.SetValue(3)
		r.SetCount(5)
		r.OnChange(func(v float32) { fmt.Printf("[Rate] = %.1f\n", v) })
		c.AppendChild(r)
	}

	// --- Badge ---
	if c := get("demo-badge"); c != nil {
		b1 := widget.NewBadge(tree, cfg)
		b1.SetCount(8)
		c.AppendChild(b1)
		b2 := widget.NewBadge(tree, cfg)
		b2.SetCount(99)
		b2.SetMaxCount(99)
		c.AppendChild(b2)
		b3 := widget.NewBadge(tree, cfg)
		b3.SetDot(true)
		c.AppendChild(b3)
	}

	// --- Avatar ---
	if c := get("demo-avatar"); c != nil {
		a1 := widget.NewAvatar(tree, cfg)
		a1.SetContent("U")
		a1.SetSize(widget.SizeMedium)
		a1.SetBgColor(uimath.ColorHex("#1677ff"))
		c.AppendChild(a1)
		a2 := widget.NewAvatar(tree, cfg)
		a2.SetContent("A")
		a2.SetSize(widget.SizeMedium)
		a2.SetShape(widget.AvatarSquare)
		a2.SetBgColor(uimath.ColorHex("#00a870"))
		c.AppendChild(a2)
		a3 := widget.NewAvatar(tree, cfg)
		a3.SetContent("B")
		a3.SetSize(widget.SizeSmall)
		a3.SetBgColor(uimath.ColorHex("#ed7b2f"))
		c.AppendChild(a3)
	}

	// --- Alert ---
	if c := get("demo-alert"); c != nil {
		a1 := widget.NewAlert(tree, "这是一条信息提示", cfg)
		a1.SetTheme(widget.AlertThemeInfo)
		c.AppendChild(a1)
		a2 := widget.NewAlert(tree, "操作已成功完成", cfg)
		a2.SetTheme(widget.AlertThemeSuccess)
		c.AppendChild(a2)
		a3 := widget.NewAlert(tree, "请注意检查配置", cfg)
		a3.SetTheme(widget.AlertThemeWarning)
		c.AppendChild(a3)
		a4 := widget.NewAlert(tree, "发生了一个错误", cfg)
		a4.SetTheme(widget.AlertThemeError)
		a4.SetCloseBtn(true)
		c.AppendChild(a4)
	}

	// --- Statistic ---
	if c := get("demo-statistic"); c != nil {
		s1 := widget.NewStatistic(tree, "用户总数", "28,846", cfg)
		s1.SetColor(uimath.ColorHex("#1677ff"))
		c.AppendChild(s1)
		s2 := widget.NewStatistic(tree, "成交金额", "568.08", cfg)
		s2.SetPrefix("¥")
		s2.SetSuffix("万")
		c.AppendChild(s2)
		s3 := widget.NewStatistic(tree, "满意度", "98.2", cfg)
		s3.SetSuffix("%")
		s3.SetColor(uimath.ColorHex("#00a870"))
		c.AppendChild(s3)
	}

	// --- Table ---
	if c := get("demo-table"); c != nil {
		t := widget.NewTable(tree, []widget.TableColumn{
			// Column widths must leave room for the 16px padding on each side:
			// narrower columns silently ellipsize even short CJK labels.
			{Title: "序号", Width: 76, Align: widget.TableAlignCenter},
			{Title: "名称", Width: 0},
			{Title: "状态", Width: 100, Align: widget.TableAlignCenter},
			{Title: "更新时间", Width: 150},
		}, cfg)
		t.SetRows([][]string{
			{"1", "Button 按钮组件", "稳定", "2026-03-01"},
			{"2", "Input 输入框组件", "稳定", "2026-03-02"},
			{"3", "Table 表格组件", "Beta", "2026-03-05"},
			{"4", "Tree 树形组件", "Beta", "2026-03-06"},
			{"5", "Form 表单组件", "开发中", "2026-03-08"},
		})
		t.SetStripe(true)
		t.SetBordered(true)
		c.AppendChild(t)
	}

	// --- HexView ---
	if c := get("demo-hexview"); c != nil {
		hv := widget.NewHexView(tree, cfg)
		sample := make([]byte, 0, 256)
		sample = append(sample, []byte("GoUI HexView demo: offset / hex / ASCII.\n")...)
		for i := 0; i < 256-len(sample); i++ {
			sample = append(sample, byte(i*7+3))
		}
		hv.SetData(sample)
		hv.SetEditable(true)
		hv.SetSelection(0, 3)
		hv.OnDataChange(func(b []byte) {
			fmt.Printf("[HexView] %d bytes edited\n", len(b))
		})
		c.AppendChild(hv)
	}

	// --- PlainTextView ---
	if c := get("demo-plaintextview"); c != nil {
		pv := widget.NewPlainTextView(tree, cfg)
		var sb strings.Builder
		sb.WriteString("HTTP/1.1 200 OK\nContent-Type: application/json\nX-Trace: demo-payload\n\n")
		for i := 1; i <= 80; i++ {
			fmt.Fprintf(&sb, "%03d  {\"id\":%d,\"name\":\"item-%02d\",\"active\":true}\n", i, i, i)
		}
		pv.SetText(sb.String())
		c.AppendChild(pv)
	}

	// --- Tabs ---
	if c := get("demo-tabs"); c != nil {
		mk := func(text string) *widget.Div {
			d := widget.NewDiv(tree, cfg)
			l := widget.NewText(tree, text, cfg)
			l.SetColor(uimath.ColorHex("#666666"))
			d.AppendChild(l)
			return d
		}
		tabs := widget.NewTabs(tree, []widget.TabPanel{
			{Value: "tab1", Label: "基础组件", Content: mk("选项卡一：包含 Button、Input 等基础组件。")},
			{Value: "tab2", Label: "数据展示", Content: mk("选项卡二：数据展示组件，如 Table、List。")},
			{Value: "tab3", Label: "反馈", Content: mk("选项卡三：反馈组件，如 Alert、Message。")},
		}, cfg)
		tabs.OnChange(func(k string) { fmt.Printf("[Tabs] = %s\n", k) })
		c.AppendChild(tabs)
	}

	// --- Steps ---
	if c := get("demo-steps"); c != nil {
		s := widget.NewSteps(tree, cfg)
		s.AddStep(widget.StepItem{Title: "提交需求", Content: "填写需求信息"})
		s.AddStep(widget.StepItem{Title: "审核中", Content: "等待管理员审核"})
		s.AddStep(widget.StepItem{Title: "开发中", Content: "功能开发阶段"})
		s.AddStep(widget.StepItem{Title: "已完成", Content: "项目上线"})
		s.SetCurrent(1)
		c.AppendChild(s)
	}

	// --- Breadcrumb ---
	if c := get("demo-breadcrumb"); c != nil {
		bc := widget.NewBreadcrumb(tree, cfg)
		bc.SetOptions([]widget.BreadcrumbItem{
			{Content: "首页", Href: "/"},
			{Content: "组件库", Href: "/components"},
			{Content: "数据展示", Href: "/components/data"},
			{Content: "Table 表格"},
		})
		bc.OnClick(func(i int, href string) { fmt.Printf("[Breadcrumb] %d → %s\n", i, href) })
		c.AppendChild(bc)
	}

	// --- Pagination ---
	if c := get("demo-pagination"); c != nil {
		p := widget.NewPagination(tree, cfg)
		p.SetTotal(200)
		p.SetPageSize(10)
		p.SetCurrent(3)
		p.OnChange(func(info widget.PaginationPageInfo) { fmt.Printf("[Pagination] page = %d\n", info.Current) })
		c.AppendChild(p)
	}

	// --- Collapse ---
	if c := get("demo-collapse"); c != nil {
		mk := func(text string) *widget.Div {
			d := widget.NewDiv(tree, cfg)
			l := widget.NewText(tree, text, cfg)
			l.SetColor(uimath.ColorHex("#666666"))
			d.AppendChild(l)
			return d
		}
		col := widget.NewCollapse(tree, cfg)
		col.SetPanels([]widget.CollapsePanel{
			{Header: "面板一：基本信息", Value: "p1", Content: mk("折叠面板第一项的内容，可以放置任意组件。")},
			{Header: "面板二：详细描述", Value: "p2", Content: mk("折叠面板第二项的内容，默认关闭。")},
			{Header: "面板三：更多设置", Value: "p3", Content: mk("折叠面板第三项的内容。")},
		})
		col.SetBorderless(false)
		col.Toggle("p1")
		c.AppendChild(col)
	}

	// --- Timeline ---
	if c := get("demo-timeline"); c != nil {
		tl := widget.NewTimeline(tree, cfg)
		tl.AddItem(widget.TimelineItem{Label: "2026-03-08", Content: "项目初始化", DotColor: "primary"})
		tl.AddItem(widget.TimelineItem{Label: "2026-03-05", Content: "基础组件完成", DotColor: "primary"})
		tl.AddItem(widget.TimelineItem{Label: "2026-03-03", Content: "发现性能问题", DotColor: "warning"})
		tl.AddItem(widget.TimelineItem{Label: "2026-03-01", Content: "立项启动", DotColor: "default"})
		c.AppendChild(tl)
	}

	// --- List ---
	if c := get("demo-list"); c != nil {
		l := widget.NewList(tree, cfg)
		l.SetItems([]widget.ListItem{
			{Title: "列表主内容", Description: "列表内容列表内容", Actions: []string{"操作1", "操作2", "操作3"}},
			{Title: "列表主内容", Description: "列表内容列表内容", Actions: []string{"操作1", "操作2", "操作3"}},
			{Title: "列表主内容", Description: "列表内容列表内容", Actions: []string{"操作1", "操作2", "操作3"}},
		})
		l.SetBordered(true)
		l.OnSelect(func(i int) { fmt.Printf("[List] selected = %d\n", i) })
		c.AppendChild(l)
	}

	// --- Card ---
	if c := get("demo-card"); c != nil {
		card := widget.NewCard(tree, cfg)
		card.SetTitle("卡片标题")
		card.SetBordered(true)
		card.SetShadow(true)
		t := widget.NewText(tree, "卡片组件用于展示一组相关的信息，支持标题、内容和底部操作区。", cfg)
		t.SetColor(uimath.ColorHex("#666666"))
		card.AppendChild(t)
		c.AppendChild(card)
	}

	// --- Panel ---
	if c := get("demo-panel"); c != nil {
		p := widget.NewPanel(tree, "面板标题", cfg)
		p.SetBordered(true)
		p.SetBgColor(uimath.ColorHex("#fafafa"))
		t := widget.NewText(tree, "面板是一个带标题的容器组件，用于对页面内容进行分组。", cfg)
		t.SetColor(uimath.ColorHex("#666666"))
		p.AppendChild(t)
		c.AppendChild(p)
	}

	// --- Menu ---
	if c := get("demo-menu"); c != nil {
		m := widget.NewMenu(tree, cfg)
		m.SetItems([]widget.MenuItem{
			{Value: "home", Content: "首页"},
			{Value: "components", Content: "组件库", Children: []widget.MenuItem{
				{Value: "basic", Content: "基础组件"},
				{Value: "form", Content: "表单组件"},
				{Value: "data", Content: "数据展示"},
			}},
			{Value: "docs", Content: "文档中心"},
			{Value: "about", Content: "关于", Disabled: true},
		})
		m.SetValue("basic")
		m.OnChange(func(k string) { fmt.Printf("[Menu] = %s\n", k) })
		c.AppendChild(m)
	}
}

const demoHTML = `
<style>
	:root {
		--bg-sidebar: #f5f5f5;
		--bg-content: #ffffff;
		--bg-card: #ffffff;
		--bg-header: #ffffff;
		--text-title: rgba(0,0,0,0.9);
		--text-body: rgba(0,0,0,0.7);
		--border: #dcdcdc;
	}

	layout { background-color: var(--bg-content); }
	header { background-color: var(--bg-header); border-color: var(--border); border-width: 0 0 1 0; }
	aside { background-color: var(--bg-sidebar); border-color: var(--border); border-width: 0 1 0 0; }
	main { background-color: var(--bg-content); padding: 24px; }

	.section-title { font-size: 22px; color: var(--text-title); }
	.section-desc { font-size: 13px; color: var(--text-body); }

	.demo-card {
		background-color: var(--bg-card);
		border-radius: 6px;
		box-shadow: 0px 2px 8px rgba(0,0,0,0.08);
		padding: 20px;
	}
	.demo-label { font-size: 12px; color: var(--text-body); }

	.grid-col-1 { background-color: #f2f3ff; border-radius: 4px; padding: 8px; }
	.grid-col-2 { background-color: #d9e1ff; border-radius: 4px; padding: 8px; }
	.grid-col-3 { background-color: #b5c7ff; border-radius: 4px; padding: 8px; }
	.grid-col-4 { background-color: #8eabff; border-radius: 4px; padding: 8px; }
	.grid-text { color: #003cab; font-size: 13px; }

	.logo { color: rgba(0,0,0,0.9); font-size: 18px; }
</style>

<layout>
	<header height="48">
		<span class="logo">GoUI 组件库</span>
	</header>

	<div style="display: flex; flex-direction: row; flex-grow: 1">
		<aside width="180" style="padding: 0px">
			<list id="sidebar-nav" selectable value="button" item-height="36" style="padding: 8px 0">
				<list-item value="button" group="基础">Button 按钮</list-item>
				<list-item value="link" group="基础">Link 链接</list-item>

				<list-item value="input" group="输入">Input 输入框</list-item>
				<list-item value="textarea" group="输入">TextArea 文本域</list-item>
				<list-item value="inputnumber" group="输入">InputNumber 数字</list-item>
				<list-item value="select" group="输入">Select 选择器</list-item>
				<list-item value="checkbox" group="输入">Checkbox 多选</list-item>
				<list-item value="radio" group="输入">Radio 单选</list-item>
				<list-item value="switch" group="输入">Switch 开关</list-item>
				<list-item value="slider" group="输入">Slider 滑块</list-item>
				<list-item value="rate" group="输入">Rate 评分</list-item>

				<list-item value="tag" group="数据展示">Tag 标签</list-item>
				<list-item value="badge" group="数据展示">Badge 徽标</list-item>
				<list-item value="avatar" group="数据展示">Avatar 头像</list-item>
				<list-item value="progress" group="数据展示">Progress 进度</list-item>
				<list-item value="table" group="数据展示">Table 表格</list-item>
				<list-item value="hexview" group="数据展示">HexView 十六进制</list-item>
				<list-item value="plaintextview" group="数据展示">PlainTextView 长文本</list-item>
				<list-item value="declarative" group="数据展示">声明式标签</list-item>
				<list-item value="list" group="数据展示">List 列表</list-item>
				<list-item value="card" group="数据展示">Card 卡片</list-item>
				<list-item value="statistic" group="数据展示">Statistic 统计</list-item>
				<list-item value="collapse" group="数据展示">Collapse 折叠</list-item>
				<list-item value="timeline" group="数据展示">Timeline 时间线</list-item>

				<list-item value="tabs" group="导航">Tabs 选项卡</list-item>
				<list-item value="menu" group="导航">Menu 菜单</list-item>
				<list-item value="breadcrumb" group="导航">Breadcrumb 面包屑</list-item>
				<list-item value="pagination" group="导航">Pagination 分页</list-item>
				<list-item value="steps" group="导航">Steps 步骤条</list-item>

				<list-item value="alert" group="反馈">Alert 警告</list-item>
				<list-item value="message" group="反馈">Message 消息</list-item>
				<list-item value="loading" group="反馈">Loading 加载</list-item>
				<list-item value="empty" group="反馈">Empty 空状态</list-item>

				<list-item value="divider" group="布局">Divider 分割线</list-item>
				<list-item value="grid" group="布局">Grid 栅格</list-item>
				<list-item value="space" group="布局">Space 间距</list-item>
				<list-item value="panel" group="布局">Panel 面板</list-item>
				<list-item value="tooltip" group="布局">Tooltip 提示</list-item>

				<list-item value="texttest" group="测试">Text 渲染测试</list-item>
				<list-item value="emoji" group="测试">Emoji 表情</list-item>
			</list>
		</aside>

		<main id="content">
			<!-- ===== Button ===== -->
			<div id="sec-button">
				<h2 class="section-title">Button 按钮</h2>
				<span class="section-desc">按钮用于开启一个闭环的操作任务，如"删除"对象、"购买"商品等。</span>
				<div class="demo-card">
					<span class="demo-label">填充按钮</span>
					<space gap="12">
						<button id="btn-default" theme="default">默认按钮</button>
						<button id="btn-primary" theme="primary">主要按钮</button>
						<button id="btn-danger" theme="danger">危险按钮</button>
						<button id="btn-warning" theme="warning">警告按钮</button>
						<button id="btn-success" theme="success">成功按钮</button>
					</space>
					<span class="demo-label">描边按钮</span>
					<space gap="12">
						<button id="btn-outline-default" variant="outline">默认描边</button>
						<button id="btn-outline-primary" variant="outline" theme="primary">主要描边</button>
						<button id="btn-outline-danger" variant="outline" theme="danger">危险描边</button>
						<button id="btn-outline-warning" variant="outline" theme="warning">警告描边</button>
						<button id="btn-outline-success" variant="outline" theme="success">成功描边</button>
					</space>
					<span class="demo-label">虚框按钮</span>
					<space gap="12">
						<button id="btn-dashed-default" variant="dashed">默认虚框</button>
						<button id="btn-dashed-primary" variant="dashed" theme="primary">主要虚框</button>
						<button id="btn-dashed-danger" variant="dashed" theme="danger">危险虚框</button>
					</space>
					<span class="demo-label">文字按钮</span>
					<space gap="12">
						<button id="btn-text-default" variant="text">默认文字</button>
						<button id="btn-text-primary" variant="text" theme="primary">主要文字</button>
						<button id="btn-text-danger" variant="text" theme="danger">危险文字</button>
					</space>
					<span class="demo-label">按钮状态</span>
					<space gap="12">
						<button disabled>禁用填充</button>
						<button variant="outline" disabled>禁用描边</button>
					</space>
				</div>
			</div>

			<!-- ===== Link ===== -->
			<div id="sec-link">
				<h2 class="section-title">Link 链接</h2>
				<span class="section-desc">文字超链接，适用于页面跳转、锚点定位等场景。</span>
				<div class="demo-card">
					<space gap="16">
						<a href="https://github.com">默认链接</a>
						<a href="#">另一个链接</a>
					</space>
				</div>
			</div>

			<!-- ===== Input ===== -->
			<div id="sec-input">
				<h2 class="section-title">Input 输入框</h2>
				<span class="section-desc">用于承载用户信息录入的文本输入框。</span>
				<div class="demo-card">
					<span class="demo-label">基础输入框</span>
					<input id="input-basic" placeholder="请输入内容..."/>
					<span class="demo-label">带默认值</span>
					<input value="默认值内容"/>
					<span class="demo-label">禁用状态</span>
					<input value="不可编辑" disabled/>
				</div>
			</div>

			<!-- ===== TextArea ===== -->
			<div id="sec-textarea">
				<h2 class="section-title">TextArea 多行文本框</h2>
				<span class="section-desc">多行纯文本编辑框，适用于评论、备注等场景。</span>
				<div class="demo-card">
					<textarea id="textarea-basic" placeholder="请输入详细描述..." rows="4"></textarea>
				</div>
			</div>

			<!-- ===== InputNumber ===== -->
			<div id="sec-inputnumber">
				<h2 class="section-title">InputNumber 数字输入框</h2>
				<span class="section-desc">通过点击或键盘输入内容，仅允许输入数字格式的输入框。</span>
				<div class="demo-card"><div id="demo-inputnumber"></div></div>
			</div>

			<!-- ===== Select ===== -->
			<div id="sec-select">
				<h2 class="section-title">Select 选择器</h2>
				<span class="section-desc">用于收集用户提供的信息，需从预设的一组选项中选择。</span>
				<div class="demo-card">
					<span class="demo-label">基础选择器</span>
					<select id="select-basic"></select>
				</div>
			</div>

			<!-- ===== Checkbox ===== -->
			<div id="sec-checkbox">
				<h2 class="section-title">Checkbox 多选框</h2>
				<span class="section-desc">多选框代表从一组选项中选中若干选项。</span>
				<div class="demo-card">
					<space gap="16">
						<checkbox id="cb-apple" checked>苹果</checkbox>
						<checkbox id="cb-banana">香蕉</checkbox>
						<checkbox>橙子</checkbox>
						<checkbox disabled>禁用</checkbox>
					</space>
				</div>
			</div>

			<!-- ===== Radio ===== -->
			<div id="sec-radio">
				<h2 class="section-title">Radio 单选框</h2>
				<span class="section-desc">单选框代表从一组互斥的选项中仅选择一个选项。</span>
				<div class="demo-card">
					<space gap="16">
						<radio group="city" checked>北京</radio>
						<radio group="city">上海</radio>
						<radio group="city">广州</radio>
						<radio group="city" disabled>深圳（禁用）</radio>
					</space>
				</div>
			</div>

			<!-- ===== Switch ===== -->
			<div id="sec-switch">
				<h2 class="section-title">Switch 开关</h2>
				<span class="section-desc">用于两个互斥选项之间的切换。</span>
				<div class="demo-card">
					<space gap="16">
						<switch id="sw-basic" checked></switch>
						<switch></switch>
						<switch disabled></switch>
					</space>
				</div>
			</div>

			<!-- ===== Slider ===== -->
			<div id="sec-slider">
				<h2 class="section-title">Slider 滑块</h2>
				<span class="section-desc">通过滑动滑块在一个范围内获取特定值。</span>
				<div class="demo-card"><div id="demo-slider"></div></div>
			</div>

			<!-- ===== Rate ===== -->
			<div id="sec-rate">
				<h2 class="section-title">Rate 评分</h2>
				<span class="section-desc">用于对事物进行评级操作。</span>
				<div class="demo-card"><div id="demo-rate"></div></div>
			</div>

			<!-- ===== Tag ===== -->
			<div id="sec-tag">
				<h2 class="section-title">Tag 标签</h2>
				<span class="section-desc">标签常用于标记、分类和选择。</span>
				<div class="demo-card">
					<space gap="8">
						<tag>默认标签</tag>
						<tag type="success">成功</tag>
						<tag type="warning">警告</tag>
						<tag type="error">错误</tag>
						<tag type="processing">处理中</tag>
					</space>
				</div>
			</div>

			<!-- ===== Badge ===== -->
			<div id="sec-badge">
				<h2 class="section-title">Badge 徽标</h2>
				<span class="section-desc">出现在图标或文字右上角的徽标数字，用于信息提示。</span>
				<div class="demo-card"><space gap="24" id="demo-badge"></space></div>
			</div>

			<!-- ===== Avatar ===== -->
			<div id="sec-avatar">
				<h2 class="section-title">Avatar 头像</h2>
				<span class="section-desc">用于头像展示。</span>
				<div class="demo-card"><space gap="16" id="demo-avatar"></space></div>
			</div>

			<!-- ===== Progress ===== -->
			<div id="sec-progress">
				<h2 class="section-title">Progress 进度条</h2>
				<span class="section-desc">展示操作的当前进度。</span>
				<div class="demo-card">
					<span class="demo-label">65%</span>
					<progress percent="65"></progress>
					<span class="demo-label">30%</span>
					<progress percent="30"></progress>
					<span class="demo-label">100%</span>
					<progress percent="100"></progress>
				</div>
			</div>

			<!-- ===== Table ===== -->
			<div id="sec-table">
				<h2 class="section-title">Table 表格</h2>
				<span class="section-desc">展示行列数据。</span>
				<div class="demo-card"><div id="demo-table"></div></div>
			</div>

			<!-- ===== HexView ===== -->
			<div id="sec-hexview">
				<h2 class="section-title">HexView 十六进制视图</h2>
				<span class="section-desc">偏移 / 十六进制 / ASCII 三栏，支持点击选字节、键盘改写、撤销与剪贴板。</span>
				<div class="demo-card">
					<span class="demo-label">可编辑：点击字节后输入 0-9 / A-F，Ctrl+Z 撤销，Ctrl+C / Ctrl+V 复制粘贴</span>
					<div id="demo-hexview"></div>
				</div>
			</div>

			<!-- ===== PlainTextView ===== -->
			<div id="sec-plaintextview">
				<h2 class="section-title">PlainTextView 长文本视图</h2>
				<span class="section-desc">只读、逐行原样展示、带行号，只绘制可见行，支持滚轮与横向滚动。</span>
				<div class="demo-card"><div id="demo-plaintextview"></div></div>
			</div>

			<!-- ===== Declarative widget tags ===== -->
			<div id="sec-declarative">
				<h2 class="section-title">声明式标签</h2>
				<span class="section-desc">六个控件直接由 HTML 声明，无需在 Go 代码里逐个 New；同时演示属性写法与标签体写法。</span>
				<div class="demo-card">
					<span class="demo-label">Descriptions（标签体覆盖 items 属性）</span>
					<descriptions id="dec-desc" title="会话信息" columns="2" items="Old: value"
						style="height:120px">Host: example.com; Status: 200 OK; Method: GET</descriptions>
					<span class="demo-label">MenuBar</span>
					<menubar id="dec-mb" items="File, Edit, View, Help" style="height:32px"/>
					<span class="demo-label">RangeInput</span>
					<rangeinput id="dec-ri" min="0" max="100" low="20" high="75" step="5" style="height:40px"/>
					<span class="demo-label">TimePicker</span>
					<timepicker id="dec-tp" value="09:41:30" seconds style="height:40px"/>
					<span class="demo-label">VirtualGrid（默认占位格）</span>
					<virtualgrid id="dec-vg" cols="4" rows="20" cell-width="90" cell-height="36" gap="6" style="height:120px"/>
					<span class="demo-label">VirtualList（默认条纹行渲染器）</span>
					<virtuallist id="dec-vl" count="60" item-height="28" style="height:120px"/>
				</div>
			</div>

			<!-- ===== List ===== -->
			<div id="sec-list">
				<h2 class="section-title">List 列表</h2>
				<span class="section-desc">以列表的形式展示同类别的内容。</span>
				<div class="demo-card"><div id="demo-list"></div></div>
			</div>

			<!-- ===== Card ===== -->
			<div id="sec-card">
				<h2 class="section-title">Card 卡片</h2>
				<span class="section-desc">最基础的卡片容器，可承载文字、图片等内容。</span>
				<div class="demo-card"><div id="demo-card"></div></div>
			</div>

			<!-- ===== Statistic ===== -->
			<div id="sec-statistic">
				<h2 class="section-title">Statistic 统计数值</h2>
				<span class="section-desc">突出展示某个或某组数字、带描述的统计类数据。</span>
				<div class="demo-card"><space gap="48" id="demo-statistic"></space></div>
			</div>

			<!-- ===== Collapse ===== -->
			<div id="sec-collapse">
				<h2 class="section-title">Collapse 折叠面板</h2>
				<span class="section-desc">可以折叠或展开的内容区域。</span>
				<div class="demo-card"><div id="demo-collapse"></div></div>
			</div>

			<!-- ===== Timeline ===== -->
			<div id="sec-timeline">
				<h2 class="section-title">Timeline 时间线</h2>
				<span class="section-desc">按照时间顺序展示事件信息。</span>
				<div class="demo-card"><div id="demo-timeline"></div></div>
			</div>

			<!-- ===== Tabs ===== -->
			<div id="sec-tabs">
				<h2 class="section-title">Tabs 选项卡</h2>
				<span class="section-desc">选项卡切换组件，用于在同一位置展示不同内容。</span>
				<div class="demo-card"><div id="demo-tabs"></div></div>
			</div>

			<!-- ===== Menu ===== -->
			<div id="sec-menu">
				<h2 class="section-title">Menu 导航菜单</h2>
				<span class="section-desc">用于页面或功能间的导航切换。</span>
				<div class="demo-card"><div id="demo-menu"></div></div>
			</div>

			<!-- ===== Breadcrumb ===== -->
			<div id="sec-breadcrumb">
				<h2 class="section-title">Breadcrumb 面包屑</h2>
				<span class="section-desc">面包屑导航用于告诉用户当前页面在系统层级结构中的位置。</span>
				<div class="demo-card"><div id="demo-breadcrumb"></div></div>
			</div>

			<!-- ===== Pagination ===== -->
			<div id="sec-pagination">
				<h2 class="section-title">Pagination 分页</h2>
				<span class="section-desc">用于数据量较大时，采用分页的方式快速访问数据。</span>
				<div class="demo-card"><div id="demo-pagination"></div></div>
			</div>

			<!-- ===== Steps ===== -->
			<div id="sec-steps">
				<h2 class="section-title">Steps 步骤条</h2>
				<span class="section-desc">引导用户按照流程完成任务的导航条。</span>
				<div class="demo-card"><div id="demo-steps"></div></div>
			</div>

			<!-- ===== Alert ===== -->
			<div id="sec-alert">
				<h2 class="section-title">Alert 警告提示</h2>
				<span class="section-desc">警告提示，展示需要关注的信息。</span>
				<div class="demo-card"><div id="demo-alert"></div></div>
			</div>

			<!-- ===== Message ===== -->
			<div id="sec-message">
				<h2 class="section-title">Message 全局提示</h2>
				<span class="section-desc">轻量级的全局反馈，常用于操作结果提示。</span>
				<div class="demo-card">
					<space gap="12">
						<message>普通消息</message>
						<message type="success">操作成功</message>
						<message type="warning">请注意</message>
						<message type="error">发生了一个错误</message>
					</space>
				</div>
			</div>

			<!-- ===== Loading ===== -->
			<div id="sec-loading">
				<h2 class="section-title">Loading 加载</h2>
				<span class="section-desc">用于表示数据加载等待状态。</span>
				<div class="demo-card"><loading tip="正在加载数据..."></loading></div>
			</div>

			<!-- ===== Empty ===== -->
			<div id="sec-empty">
				<h2 class="section-title">Empty 空状态</h2>
				<span class="section-desc">空状态时的展示占位图。</span>
				<div class="demo-card"><empty></empty></div>
			</div>

			<!-- ===== Divider ===== -->
			<div id="sec-divider">
				<h2 class="section-title">Divider 分割线</h2>
				<span class="section-desc">分隔内容区域，对页面内容进行分类。</span>
				<div class="demo-card"><div id="demo-divider"></div></div>
			</div>

			<!-- ===== Grid ===== -->
			<div id="sec-grid">
				<h2 class="section-title">Grid 栅格</h2>
				<span class="section-desc">二十四列栅格系统，用于快速搭建页面布局。</span>
				<div class="demo-card">
					<span class="demo-label">四等分</span>
					<row gutter="16">
						<col span="6"><div class="grid-col-1"><span class="grid-text">col-6</span></div></col>
						<col span="6"><div class="grid-col-2"><span class="grid-text">col-6</span></div></col>
						<col span="6"><div class="grid-col-3"><span class="grid-text">col-6</span></div></col>
						<col span="6"><div class="grid-col-4"><span class="grid-text">col-6</span></div></col>
					</row>
					<span class="demo-label">不等分</span>
					<row gutter="16">
						<col span="8"><div class="grid-col-1"><span class="grid-text">col-8</span></div></col>
						<col span="16"><div class="grid-col-2"><span class="grid-text">col-16</span></div></col>
					</row>
					<span class="demo-label">三栏布局</span>
					<row gutter="16">
						<col span="4"><div class="grid-col-1"><span class="grid-text">col-4</span></div></col>
						<col span="16"><div class="grid-col-2"><span class="grid-text">col-16</span></div></col>
						<col span="4"><div class="grid-col-3"><span class="grid-text">col-4</span></div></col>
					</row>
				</div>
			</div>

			<!-- ===== Space ===== -->
			<div id="sec-space">
				<h2 class="section-title">Space 间距</h2>
				<span class="section-desc">设置组件之间的间距。</span>
				<div class="demo-card">
					<span class="demo-label">gap=8</span>
					<space gap="8">
						<button>按钮一</button>
						<button variant="secondary">按钮二</button>
						<button variant="text">按钮三</button>
					</space>
					<span class="demo-label">gap=24</span>
					<space gap="24">
						<button>按钮一</button>
						<button variant="secondary">按钮二</button>
						<button variant="text">按钮三</button>
					</space>
				</div>
			</div>

			<!-- ===== Panel ===== -->
			<div id="sec-panel">
				<h2 class="section-title">Panel 面板</h2>
				<span class="section-desc">面板是一种容器组件，可以用于放置内容。</span>
				<div class="demo-card"><div id="demo-panel"></div></div>
			</div>

			<!-- ===== Tooltip ===== -->
			<div id="sec-tooltip">
				<h2 class="section-title">Tooltip 文字提示</h2>
				<span class="section-desc">鼠标悬停时显示提示信息。</span>
				<div class="demo-card">
					<button variant="secondary">悬停查看提示</button>
					<tooltip>这是一个工具提示 Tooltip!</tooltip>
				</div>
			</div>

			<!-- ===== Text Rendering Test ===== -->
			<div id="sec-texttest">
				<h2 class="section-title">Text 渲染测试</h2>
				<span class="section-desc">用于对比 DX11 和 Vulkan 后端的文字渲染质量。</span>
				<div class="demo-card">
					<span style="font-size: 72px; color: rgba(0,0,0,0.9)">中国智造Abc</span>
					<span style="font-size: 48px; color: rgba(0,0,0,0.9)">中国智造Abc</span>
					<span style="font-size: 36px; color: rgba(0,0,0,0.9)">中国智造Abc</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">中国智造Abc</span>
					<span style="font-size: 16px; color: rgba(0,0,0,0.9)">中国智造Abc 按钮用于开启一个闭环的操作任务</span>
					<span style="font-size: 14px; color: rgba(0,0,0,0.6)">中国智造Abc 按钮用于开启一个闭环的操作任务</span>
					<span style="font-size: 72px; color: #1677ff">中国智造Abc</span>
					<span style="font-size: 72px; color: #e34d59">中国智造Abc</span>
				</div>
			</div>

			<!-- ===== Emoji ===== -->
			<div id="sec-emoji">
				<h2 class="section-title">Emoji 表情渲染</h2>
				<span class="section-desc">验证彩色 Emoji 渲染能力，包括表情、手势、动物、食物、旗帜等类别。</span>
				<div class="demo-card">
					<span class="demo-label">表情 Smileys</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">😀 😃 😄 😁 😆 🥹 😅 😂 🤣 🥲 😊 😇 🙂 🙃 😉 😌</span>

					<span class="demo-label">手势 Gestures</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">👍 👎 👋 🤝 👏 🙏 ✌️ 🤞 🫶 👊 ✊ 🤚 🖐️ ✋ 🤙</span>

					<span class="demo-label">动物 Animals</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">🐶 🐱 🐭 🐹 🐰 🦊 🐻 🐼 🐨 🐯 🦁 🐮 🐷 🐸 🐵</span>

					<span class="demo-label">食物 Food</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">🍎 🍊 🍋 🍇 🍉 🍓 🫐 🍑 🍒 🍌 🥝 🍕 🍔 🌮 🍜</span>

					<span class="demo-label">旅行 Travel</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">🚗 🚕 🚌 🚎 🏎️ 🚑 🚒 🚐 🛻 🚚 ✈️ 🚀 🛸 🚁 ⛵</span>

					<span class="demo-label">物品 Objects</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">⌚ 📱 💻 ⌨️ 🖥️ 🖨️ 🎮 🕹️ 📷 📹 🔑 💡 🔔 📦 💎</span>

					<span class="demo-label">符号 Symbols</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">❤️ 🧡 💛 💚 💙 💜 🖤 🤍 🤎 💔 ❣️ 💕 💞 💓 💗</span>

					<span class="demo-label">旗帜与符号 Flags &amp; Misc</span>
					<span style="font-size: 24px; color: rgba(0,0,0,0.9)">🏁 🚩 🎌 🏴 🏳️ ⚽ ⭐ 🌟 💫 ☀️ 🌈 ⚡ 🔥 💧 🌊</span>
				</div>

				<div class="demo-card">
					<span class="demo-label">中英文混排 Mixed Text</span>
					<span style="font-size: 16px; color: rgba(0,0,0,0.9)">Hello 你好 🌍 World 世界 🎉 欢迎使用 GoUI！</span>
					<span style="font-size: 16px; color: rgba(0,0,0,0.9)">这是一段包含 emoji 的正常文本 🔥，看看排版效果怎么样 👀</span>
					<span style="font-size: 16px; color: rgba(0,0,0,0.9)">连续 emoji：🔥🔥🔥💯💯💯✨✨✨🎊🎊🎊</span>

					<span class="demo-label">不同字号 Font Sizes</span>
					<span style="font-size: 12px; color: rgba(0,0,0,0.6)">12px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 14px; color: rgba(0,0,0,0.6)">14px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 16px; color: rgba(0,0,0,0.9)">16px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 20px; color: rgba(0,0,0,0.9)">20px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 28px; color: rgba(0,0,0,0.9)">28px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 36px; color: rgba(0,0,0,0.9)">36px: 你好 🌍 Hello 🎉 World</span>
					<span style="font-size: 48px; color: rgba(0,0,0,0.9)">48px: 🎮 🎲 🎯 🏆 🥇</span>
				</div>
			</div>

		</main>
	</div>
</layout>
`
