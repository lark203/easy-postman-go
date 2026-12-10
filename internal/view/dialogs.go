package view

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// settingsDialog 是「设置」弹窗：替代原先占用右侧面板的做法。
func (a *App) settingsDialog(c *ui.Context) {
	t := c.Theme()
	if !a.settingsOpen {
		return
	}
	theme := "深色"
	if !a.darkMode {
		theme = "浅色"
	}
	layout := "上下布局"
	if a.layoutSide {
		layout = "左右布局"
	}
	rows := [][2]string{
		{"工作区", a.ws.Dir},
		{"当前环境", a.envName},
		{"主题", theme},
		{"布局", layout},
		{"版本", "0.1.0-go"},
		{"请求总数", fmt.Sprintf("%d", countRequestsIn(a.ws.Collections))},
	}

	ui.Modal(c, &a.settingsOpen, func() {
		ui.Column(c).Width(380).Gap(12).Padding(18).
			Background(t.Surface).Radius(10).Children(func() {
			ui.Text(c, "设置").FontSize(14).Bold()
			ui.Divider(c)
			ui.Column(c).Gap(10).Children(func() {
				for _, row := range rows {
					row := row
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, row[0]).FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, row[1]).FontSize(12).SingleLine()
					})
				}
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.PrimaryButton(c, "关闭").Clicked() {
					a.settingsOpen = false
				}
			})
		})
	})
}

// cookiesDialog 是「Cookie」弹窗：列出最近一次响应的 Set-Cookie。
func (a *App) cookiesDialog(c *ui.Context) {
	t := c.Theme()
	if !a.cookiesOpen {
		return
	}
	tab := a.Cur()
	cookies := []CookieView(nil)
	if tab != nil && tab.Resp != nil {
		for _, ck := range tab.Resp.Cookies {
			cookies = append(cookies, CookieView{Name: ck.Name, Value: ck.Value, Domain: ck.Domain, Path: ck.Path})
		}
	}

	ui.Modal(c, &a.cookiesOpen, func() {
		ui.Column(c).Width(460).Gap(12).Padding(18).
			Background(t.Surface).Radius(10).Children(func() {
			ui.Text(c, "Cookie").FontSize(14).Bold()
			ui.Divider(c)
			if len(cookies) == 0 {
				ui.Text(c, "当前请求没有收到 Cookie").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Column(c).Gap(8).Children(func() {
					for _, ck := range cookies {
						ck := ck
						ui.Column(c).Gap(2).Padding(8, 10).Radius(6).
							Background(t.Background).Children(func() {
							ui.Text(c, ck.Name+" = "+ck.Value).FontSize(12).SingleLine()
							ui.Text(c, "domain="+ck.Domain+"  path="+ck.Path).FontSize(10).
								TextColor(t.TextMuted).SingleLine()
						})
					}
				})
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.PrimaryButton(c, "关闭").Clicked() {
					a.cookiesOpen = false
				}
			})
		})
	})
}

// CookieView 是弹窗展示用的 Cookie 视图。
type CookieView struct {
	Name, Value, Domain, Path string
}
