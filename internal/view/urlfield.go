package view

import (
	"github.com/egoist/mygo/ui"
)

// urlField 是地址栏：默认把 {{变量}} 画成蓝色标签（悬停显示取值），点击进入编辑。
//
// 这样既有原版那种「变量块」的观感（TextInput 的 TextRanges 只能改颜色、加不了底），
// 又保留了编辑能力：点一下换成带高亮的输入框，失焦后自动回到标签态。
func (a *App) urlField(c *ui.Context, tab *OpenTab) {
	t := c.Theme()

	if tab.editingURL {
		in := ui.TextInput(c, &tab.URL).Label("请求地址").FontSize(12).Grow(1).
			Placeholder("输入请求地址").AutoFocus()
		if tip := a.varHover(tab.URL); tip != "" {
			in.Tooltip(tip)
		}
		in.TextRanges(varRanges(tab.URL, varColor(a.darkMode))...)
		if in.Focused() {
			tab.urlFocus = true
		}
		if tab.urlFocus && !in.FocusWithin() {
			tab.editingURL = false
			tab.urlFocus = false
		}
		return
	}

	box := ui.Row(c).Grow(1).Height(30).Padding(0, 8).Radius(6).
		Background(t.Background).BorderWidth(1).BorderColor(t.Border).
		AlignItems(ui.Center).Label("请求地址")
	box.Children(func() {
		ui.ScrollHorizontal(c).Grow(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				runes := []rune(tab.URL)
				last := 0
				for _, sp := range varSpans(tab.URL) {
					if sp.Start > last {
						ui.Text(c, string(runes[last:sp.Start])).FontSize(12).SingleLine()
					}
					a.varChip(c, sp.Name, string(runes[sp.Start:sp.End]))
					last = sp.End
				}
				if last < len(runes) {
					ui.Text(c, string(runes[last:])).FontSize(12).SingleLine()
				}
				if tab.URL == "" {
					ui.Text(c, "输入请求地址").FontSize(12).TextColor(t.TextMuted)
				}
			})
		})
	})
	if box.Clicked() {
		tab.editingURL = true
		tab.urlFocus = false
	}
}

// varChip 是变量标签：蓝底、蓝色加粗文字，悬停显示「环境变量 名 = 值」。
func (a *App) varChip(c *ui.Context, name, literal string) {
	col := varColor(a.darkMode)
	chip := ui.Row(c).Padding(2, 5).Radius(4).AlignItems(ui.Center).
		Background(ui.RGBA(col.R, col.G, col.B, 0.18)).
		Tooltip(a.varHover("{{" + name + "}}"))
	chip.Children(func() {
		ui.Text(c, literal).FontSize(12).TextColor(col).Bold()
	})
}
