package view

import (
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// funcPickDialog 是「多选请求」弹窗：左列为集合树，可勾选集合（加载其下所有请求）
// 或单个请求；底部「确定」把勾选项加入功能测试表格。
func (a *App) funcPickDialog(c *ui.Context) {
	if !a.funcPickOpen {
		return
	}
	t := c.Theme()
	ui.DialogBase(c, &a.funcPickOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(460).Height(520).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "多选请求").FontSize(13).Bold()
					ui.Text(c, "勾选集合将加载其下所有请求").FontSize(10).TextColor(t.TextMuted)
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭", 24, 13) {
						a.funcPickOpen = false
					}
				})

				ui.Scroll(c).Grow(1).MinHeight(0).Padding(6).Children(func() {
					if len(a.ws.Collections) == 0 {
						ui.Text(c, "工作区里还没有集合").FontSize(12).TextColor(t.TextMuted).Padding(10, 8)
					}
					var walk func(n *model.Node, depth int)
					walk = func(n *model.Node, depth int) {
						if n == nil {
							return
						}
						key := nodeKey(n)
						row := ui.Row(c).Height(26).Gap(6).AlignItems(ui.Center).
							Padding(0, 4+float32(depth)*14)
						row.Children(func() {
							if n.IsGroup() {
								// 集合用三态复选框：勾选后全部后代请求立即显示为勾选。
								state := a.funcPickGroupState(n)
								cb := ui.CheckboxState(c.Key("pick-"+key), &state, "")
								if cb.Changed() {
									a.funcPickSetGroup(n, state == ui.CheckOn)
								}
								ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
								ui.Text(c, n.Name).FontSize(12).Bold()
							} else if n.IsRequest() {
								on := a.funcPickSel[key]
								cb := ui.Checkbox(c.Key("pick-"+key), &on, "")
								if cb.Changed() {
									a.funcPickSel[key] = on
								}
								ui.Text(c, n.Data.Method).FontSize(9).Bold().TextColor(methodColor(n.Data.Method, c.Theme())).MinWidth(34)
								ui.Text(c, n.Data.Name).FontSize(12)
							}
						})
						for _, child := range n.Children {
							walk(child, depth+1)
						}
					}
					for _, n := range a.ws.Collections {
						walk(n, 0)
					}
				})

				ui.Row(c).Height(48).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
					ui.Spacer(c)
					if ui.Button(c, "取消").FontSize(11).Clicked() {
						a.funcPickOpen = false
					}
					if ui.PrimaryButton(c, "确定").FontSize(11).Clicked() {
						a.confirmFuncPick()
					}
				})
			})
	})
}
