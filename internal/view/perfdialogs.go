package view

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// perfPickDialog 是「添加请求到用户组」的集合多选弹窗。
func (a *App) perfPickDialog(c *ui.Context) {
	if !a.perfPickOpen {
		return
	}
	t := c.Theme()
	target := "性能测试"
	if g := a.perfGroupByID(a.perfPickGroupID); g != nil && strings.TrimSpace(g.Name) != "" {
		target = "「" + g.Name + "」"
	}
	ui.DialogBase(c, &a.perfPickOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(480).Height(540).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "添加请求到"+target).FontSize(13).Bold()
					ui.Text(c, "勾选集合会添加其下所有请求的副本").FontSize(10).TextColor(t.TextMuted)
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭添加请求", 24, 13) {
						a.perfPickOpen = false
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
								state := a.perfPickGroupState(n)
								cb := ui.CheckboxState(c.Key("perf-pick-"+key), &state, "")
								if cb.Changed() {
									a.perfPickSetGroup(n, state == ui.CheckOn)
								}
								ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
								ui.Text(c, n.Name).FontSize(12).Bold()
							} else if n.IsRequest() {
								on := a.perfPickSel[key]
								cb := ui.Checkbox(c.Key("perf-pick-"+key), &on, "")
								if cb.Changed() {
									a.perfPickSel[key] = on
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
						a.perfPickOpen = false
					}
					if ui.PrimaryButton(c, "确定").FontSize(11).Clicked() {
						a.confirmPerfPick()
					}
				})
			})
	})
}

// perfAssertDialog 是压测请求的断言脚本编辑弹窗。
func (a *App) perfAssertDialog(c *ui.Context) {
	if !a.perfAssertOpen {
		return
	}
	t := c.Theme()
	title := "添加断言"
	if _, r := a.perfRequestByID(a.perfAssertReqID); r != nil && strings.TrimSpace(r.Assertion) != "" {
		title = "编辑断言"
	}
	ui.DialogBase(c, &a.perfAssertOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(640).Height(480).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, title).FontSize(13).Bold()
					ui.Text(c, "请求成功后执行，可用 pm.test / pm.response / pm.expect").FontSize(10).TextColor(t.TextMuted)
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭断言编辑", 24, 13) {
						a.perfAssertOpen = false
					}
				})
				ui.Column(c).Grow(1).MinHeight(0).Padding(12).Gap(8).Children(func() {
					ui.Text(c, "断言脚本（Goja 支持的 Postman Tests 子集）").FontSize(11).TextColor(t.TextMuted)
					ui.TextArea(c, &a.perfAssertText).Label("断言脚本").FontSize(12).Font("monospace").
						Grow(1).MinHeight(0).FillWidth()
				})
				ui.Row(c).Height(48).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
					ui.Spacer(c)
					if ui.Button(c, "取消").FontSize(11).Clicked() {
						a.perfAssertOpen = false
					}
					if ui.PrimaryButton(c, "保存断言").FontSize(11).Clicked() {
						a.savePerfAssertion()
					}
				})
			})
	})
}
