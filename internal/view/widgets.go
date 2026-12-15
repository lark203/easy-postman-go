package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"easy-postman-go/internal/model"
)

// iconButton 是一个只有图标的方按钮；label 供无障碍与测试定位。
func iconButton(c *ui.Context, ic *ui.SVG, label string) ui.Element {
	return sizedIconButton(c, ic, label, 28, 16)
}

// sizedIconButton 指定外框与图标的尺寸，用于状态栏这类紧凑区域。
func sizedIconButton(c *ui.Context, ic *ui.SVG, label string, box, glyph float32) ui.Element {
	return ui.Button(c, "").Label(label).Tooltip(label).Width(box).Height(box).
		Padding(0, 0).Center().Children(func() {
		ui.Icon(c, ic).Size(glyph, glyph)
	})
}

// textIconButton 是「图标 + 文字」的按钮，用于发送/保存这类主操作。
// 用空标题 + Children 自绘，避免按钮文字与子元素重复渲染。
func textIconButton(c *ui.Context, ic *ui.SVG, label string, primary bool) ui.Element {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton(c, "")
	} else {
		b = ui.Button(c, "")
	}
	b.Label(label)
	b.Children(func() {
		ui.Icon(c, ic).Size(14, 14)
		ui.Text(c, label).FontSize(12)
	})
	return b
}

// methodBadge 是集合树里的方法标记，固定宽度让名称左对齐。
func methodBadge(c *ui.Context, m string) {
	methodBadgeColor(c, m, methodColor(m, c.Theme()))
}

// methodBadgeColor 与 methodBadge 相同，但可指定文字颜色（下拉面板悬停时用反色）。
func methodBadgeColor(c *ui.Context, m string, col ui.Color) {
	// MinWidth 而非固定 Width：OPTIONS/DELETE 这类长方法名不能被 34 裁掉。
	ui.Text(c, strings.ToUpper(m)).FontSize(9).Bold().
		TextColor(col).MinWidth(34).SingleLine()
}

// sectionTitle 是「查询参数」这类小节标题。
func sectionTitle(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).Bold().TextColor(c.Theme().TextMuted)
}

// kvTable 渲染「键 / 值 / 说明」三列表格，返回被请求删除的行号（-1 表示没有）。
//
// 删除必须延后到表格构建完成之后：构建过程中改切片会让后续行越界。
// onChange 为可选回调：任一单元格编辑后触发，供环境/全局变量即时落盘。
func (a *App) kvTable(c *ui.Context, rows *[]model.KV, height float32, label string, onChange ...func()) int {
	pending := -1
	changed := func() {
		for _, fn := range onChange {
			if fn != nil {
				fn()
			}
		}
	}
	cols := []ui.TableColumn{
		{Title: " ", Width: 30},
		{Title: "键", Width: 200},
		{Title: "值", MinWidth: 200},
		{Title: "说明", Width: 180},
		{Title: "", Width: 40},
	}
	tbl := ui.Table(c, nil, cols, len(*rows), func(row, col int) {
		kv := &(*rows)[row]
		// 每个单元格给唯一 Key：同一父节点下重复的空 Key 会共享状态并 panic。
		key := fmt.Sprintf("kv-%d-%d", row, col)
		switch col {
		case 0:
			if ui.Checkbox(c.Key(key+"-cb"), &kv.Enabled, "").Changed() {
				changed()
			}
		case 1:
			ui.Row(c.Key(key + "-kbox")).FillWidth().Children(func() {
				if ui.TextInput(c.Key(key+"-k"), &kv.Key).FontSize(12).Fill().Changed() {
					changed()
				}
			})
		case 2:
			ui.Row(c.Key(key + "-vbox")).FillWidth().Label("单元格值").Children(func() {
				v := ui.TextInput(c.Key(key+"-v"), &kv.Value).FontSize(12).Fill()
				if v.Changed() {
					changed()
				}
				v.TextRanges(varRanges(kv.Value, varColor(a.darkMode))...)
			})
		case 3:
			ui.Row(c.Key(key + "-dbox")).FillWidth().Children(func() {
				d := ui.TextInput(c.Key(key+"-d"), &kv.Description).FontSize(12).
					TextColor(c.Theme().TextMuted).Fill()
				if d.Changed() {
					changed()
				}
				d.TextRanges(varRanges(kv.Description, varColor(a.darkMode))...)
			})
		case 4:
			ui.Row(c.Key(key + "-del")).Center().Children(func() {
				if iconButton(c, iconTrash, "删除该行").Clicked() {
					pending = row
				}
			})
		}
	}).FillWidth()
	if label != "" {
		tbl.Label(label)
	}
	if height > 0 {
		tbl.Height(height)
	} else {
		// height<=0 表示吃满父容器剩余高度：外层标题固定，只有行超出时才出现表格内滚动。
		tbl.Grow(1).MinHeight(0)
	}
	return pending
}

// openBodyFile 用系统文件对话框选请求体文件（form-data 文件行 / binary 请求体共用）。
// 写成变量便于测试替换，不弹真实对话框。
var openBodyFile = func(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "所有文件", Extensions: []string{"*"}}},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // 用户取消
	}
	return paths[0], nil
}

// pickBodyFile 调起文件选择（测试通过替换 openBodyFile 注入固定路径）。
func pickBodyFile(title string) (string, error) { return openBodyFile(title) }

// formDataTable 是 form-data 专用表格：在 kvTable 基础上多一列「类型（Text/File）」，
// File 行在值输入框右侧提供「选择…」按钮直接选本地文件。
func (a *App) formDataTable(c *ui.Context, rows *[]model.KV, height float32) int {
	pending := -1
	cols := []ui.TableColumn{
		{Title: " ", Width: 30},
		{Title: "键", Width: 140},
		{Title: "类型", Width: 110},
		{Title: "值", MinWidth: 120},
		{Title: "说明", Width: 120},
		{Title: "", Width: 44},
	}
	ui.Table(c, nil, cols, len(*rows), func(row, col int) {
		kv := &(*rows)[row]
		key := fmt.Sprintf("fd-%d-%d", row, col)
		switch col {
		case 0:
			ui.Checkbox(c.Key(key+"-cb"), &kv.Enabled, "")
		case 1:
			ui.Row(c.Key(key + "-kbox")).FillWidth().Children(func() {
				ui.TextInput(c.Key(key+"-k"), &kv.Key).FontSize(12).Fill()
			})
		case 2:
			typ := "Text"
			if strings.EqualFold(strings.TrimSpace(kv.Type), "File") {
				typ = "File"
			}
			ui.Row(c.Key(key + "-tbox")).FillWidth().Children(func() {
				// Select 默认最小宽度是 140 DIP（t.Space(35)），必须显式覆盖 MinWidth，
				// 否则 Width 被 min-width 压住，控件比单元格宽、右箭头会被裁掉。
				if ui.Select(c.Key(key+"-type"), &typ, []string{"Text", "File"}).
					Width(92).MinWidth(92).Label(fmt.Sprintf("表单类型:%d", row)).Changed() {
					kv.Type = typ
				}
			})
		case 3:
			file := strings.EqualFold(strings.TrimSpace(kv.Type), "File")
			ui.Row(c.Key(key + "-vbox")).FillWidth().Gap(4).AlignItems(ui.Center).
				Label(fmt.Sprintf("表单值:%d", row)).Children(func() {
				v := ui.TextInput(c.Key(key+"-v"), &kv.Value).FontSize(12).Fill()
				if file {
					v.Placeholder("文件路径")
				}
				v.TextRanges(varRanges(kv.Value, varColor(a.darkMode))...)
				if file {
					if ui.Button(c, "选择…").FontSize(10).
						Label(fmt.Sprintf("选择表单文件:%d", row)).Clicked() {
						if p, err := pickBodyFile("选择表单文件"); err != nil {
							a.aboutMsg = "选择文件失败：" + err.Error()
						} else if p != "" {
							kv.Value = p
						}
					}
				}
			})
		case 4:
			ui.Row(c.Key(key + "-dbox")).FillWidth().Children(func() {
				d := ui.TextInput(c.Key(key+"-d"), &kv.Description).FontSize(12).
					TextColor(c.Theme().TextMuted).Fill()
				d.TextRanges(varRanges(kv.Description, varColor(a.darkMode))...)
			})
		case 5:
			ui.Row(c.Key(key + "-del")).Center().Children(func() {
				if iconButton(c, iconTrash, "删除该行").Clicked() {
					pending = row
				}
			})
		}
	}).Height(height).FillWidth().Label("表单字段表")
	return pending
}

// headerRowH 是顶部各类「标题行」的统一高度：标题、搜索、页签、面板头都在同一水平线上。
const headerRowH float32 = 40

// codeView 用 mygo 的代码编辑器显示文本：行号、语法高亮、只读可选。
//
// st 为 nil 时按当前文本重建；内容变化（如新响应到达）时调用方把它置 nil。
func (a *App) codeView(c *ui.Context, st **editor.State, text, lang string, readOnly, wrap bool) ui.Element {
	if *st == nil {
		buf := editor.NewBuffer(text)
		if lang != "" {
			buf.SetLanguage(editor.LanguageFor(lang))
		}
		// 编辑器字体 / 字号来自设置；零值（空 family / 0 size）表示 mygo 默认（系统等宽 13）。
		font := ui.Font{Family: a.editorFont}
		if a.editorSize > 0 {
			font.Size = a.editorSize
		}
		*st = &editor.State{Buffer: buf, ReadOnly: readOnly, SoftWrap: wrap, Font: font}
	}
	// 编辑器本身没有边框：套一层带 1px 边框的容器，否则空文档看起来就是一片空白。
	// FillHeight 不能省：Grow 在纵向容器里只影响主轴分配，编辑器自身会收缩到一行高。
	t := c.Theme()
	box := ui.Row(c).Grow(1).FillWidth().FillHeight().Background(t.Background).
		BorderWidth(1).BorderColor(t.Border).Radius(6)
	box.Children(func() {
		editor.View(c, *st).Fill()
	})
	return box
}

// languageFile 把内容类型映射成编辑器认得的文件名。
func languageFile(lang string) string {
	switch lang {
	case "json":
		return "a.json"
	case "xml":
		return "a.xml"
	case "html":
		return "a.html"
	case "javascript", "script":
		return "a.js"
	default:
		return "a.txt"
	}
}

// bodyKindLabel 把 bodyType 翻成界面上的文案。
func bodyKindLabel(kind string) string {
	switch kind {
	case "raw":
		return "raw"
	case "form-data":
		return "form-data"
	case "x-www-form-urlencoded":
		return "x-www-form-urlencoded"
	default:
		return "none"
	}
}

// humanSize 把字节数写成 B / KB / MB。
func humanSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// prettyJSONString 格式化 JSON；不是 JSON 就原样返回。
func prettyJSONString(s string) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(s), "", "    "); err != nil {
		return s
	}
	return buf.String()
}

// plainIconButton 是无边框的图标按钮：只在悬停时出现浅底，关闭类操作用它更轻。
func plainIconButton(c *ui.Context, ic *ui.SVG, label string, box, glyph float32) bool {
	t := c.Theme()
	// 用 Row 而不是 Button：Button 自带边框与底色，会多出一个方框。
	b := ui.Row(c).Label(label).Tooltip(label).Width(box).Height(box).Center().Radius(4)
	if b.Hovered() {
		b.Background(selectionTint(t))
	}
	b.Children(func() {
		ui.Icon(c, ic).Size(glyph, glyph).TextColor(t.TextMuted)
	})
	return b.Clicked()
}

// tabStrip 是自绘页签：选中项用强调色文字 + 底部 2 DIP 下划线，未选中仅次要色。
//
// 不用 ui.Tabs 是因为它只改变文字颜色，选中态不够明显，也没有下划线选项。
func tabStrip(c *ui.Context, selected *int, labels ...string) {
	tabStripDots(c, selected, nil, labels...)
}

// tabStripDots 与 tabStrip 相同，不过 dots[i]=true 的页签在文字右侧显示小绿点，
// 用来标识该页签下有数据（请求头 / 请求体）。
func tabStripDots(c *ui.Context, selected *int, dots []bool, labels ...string) {
	t := c.Theme()
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := *selected == i
			hasData := i < len(dots) && dots[i]

			item := ui.Row(c).Height(30).Padding(0, 10).AlignItems(ui.Center)
			if active {
				item.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
			}
			item.Children(func() {
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				text := ui.Text(c, label).FontSize(12).TextColor(color).SingleLine()
				if active {
					text.Bold()
				}
				if hasData {
					ui.Row(c).Width(6).Height(6).Radius(3).MarginStart(4).
						Background(ui.RGBA(0x22, 0xc5, 0x5e, 0xff)).Label("绿点:" + label)
				}
			})
			if item.Clicked() {
				*selected = i
			}
		}
	})
}

// closeHit 是标签上的关闭按钮：无边框、无底色，只有图标本身。
func closeHit(c *ui.Context) bool {
	t := c.Theme()
	hit := ui.Row(c).Label("关闭标签").Width(16).Height(16).Center().Radius(3)
	hit.Children(func() {
		ui.Icon(c, iconClose).Size(11, 11).TextColor(t.TextMuted)
	})
	return hit.Clicked()
}

// tinyIconButton 是树行右侧的快捷按钮：20×20，仅图标，无边框。
func tinyIconButton(c *ui.Context, ic *ui.SVG, label string) ui.Element {
	return ui.Button(c, "").Label(label).Tooltip(label).Width(20).Height(20).
		Padding(0, 0).Center().Children(func() {
		ui.Icon(c, ic).Size(12, 12).TextColor(c.Theme().TextMuted)
	})
}

// varSpan 是文本里一段 {{名称}}：rune 区间与名称。
type varSpan struct {
	Start, End int
	Name       string
}

// varSpans 扫出所有 {{名称}}：名称非空，未闭合的忽略。
func varSpans(s string) []varSpan {
	runes := []rune(s)
	var out []varSpan
	for i := 0; i+1 < len(runes); i++ {
		if runes[i] != '{' || runes[i+1] != '{' {
			continue
		}
		end := -1
		for j := i + 3; j+1 < len(runes); j++ {
			if runes[j] == '}' && runes[j+1] == '}' {
				end = j + 2
				break
			}
		}
		if end > 0 {
			out = append(out, varSpan{Start: i, End: end, Name: string(runes[i+2 : end-2])})
			i = end - 1
		}
	}
	return out
}

// varRanges 把 {{名称}} 转成输入框的着色区间（强调色 + 加粗）。
func varRanges(s string, color ui.Color) []ui.TextRange {
	spans := varSpans(s)
	out := make([]ui.TextRange, 0, len(spans))
	for _, sp := range spans {
		out = append(out, ui.TextRange{Start: sp.Start, End: sp.End, Color: color, Weight: 700})
	}
	return out
}

// varColor 是变量高亮色：比普通强调色更亮/更暗一档，贴近原版的蓝色标记。
func varColor(dark bool) ui.Color {
	if dark {
		return ui.Hex("#79c0ff")
	}
	return ui.Hex("#0550ae")
}
