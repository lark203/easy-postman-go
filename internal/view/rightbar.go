package view

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// codeSnippets 是右侧「代码片段」面板的预置内容，只包含当前脚本引擎真正支持的 API。
var codeSnippets = []struct {
	Name string
	Code string
}{
	{"断言状态码 200", "pm.test('status is 200', function () {\n    pm.response.to.have.status(200);\n});"},
	{"断言响应包含文本", "pm.test('body contains', function () {\n    pm.expect(pm.response.text()).to.include('ok');\n});"},
	{"断言 JSON 字段", "var body = pm.response.json();\npm.test('code is 0', function () {\n    pm.expect(body.code).to.eql(0);\n});"},
	{"把响应字段写入变量", "pm.environment.set('token', pm.response.json().token);"},
}

// rightRail 是最右侧的功能栏：代码片段与请求概览。
func (a *App) rightRail(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(30).FillHeight().Gap(8).Padding(8, 0).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		item := func(ic *ui.SVG, label string, panel int) {
			active := a.rightPanel == panel
			b := ui.Button(c, "").Label(label).Width(24).Height(24).Padding(0, 0).Center()
			if active {
				b.Background(selectionTint(t))
			}
			b.Children(func() {
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				ui.Icon(c, ic).Size(14, 14).TextColor(color)
			})
			if b.Clicked() {
				if active {
					a.rightPanel = 0
				} else {
					a.rightPanel = panel
				}
			}
		}
		item(iconCode, "代码片段", 1)
		item(iconInfo, "请求概览", 2)
	})
}

// rightPanelView 是右侧功能栏展开后的面板。
func (a *App) rightPanelView(c *ui.Context) {
	t := c.Theme()
	title := "代码片段"
	switch a.rightPanel {
	case 2:
		title = "请求概览"
	case 3:
		title = "设置"
	case 4:
		title = "Cookie"
	}
	ui.Column(c).Width(260).FillHeight().Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Height(headerRowH).Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12).Bold()
			ui.Spacer(c)
			if iconButton(c, iconClose, "关闭面板").Clicked() {
				a.rightPanel = 0
			}
		})
		ui.Divider(c)
		switch a.rightPanel {
		case 1:
			a.snippetsPanel(c)
		case 2:
			a.infoPanel(c)
		case 3:
			a.settingsPanel(c)
		case 4:
			a.cookiePanel(c)
		}
	})
}

func (a *App) snippetsPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	ui.Scroll(c).Grow(1).Padding(8).Gap(6).Children(func() {
		if tab == nil {
			ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "点击插入到后置脚本").FontSize(10).TextColor(t.TextMuted)
		for _, sn := range codeSnippets {
			sn := sn
			row := ui.Row(c).Padding(6, 8).Radius(6).Background(t.Background).Gap(4)
			row.Children(func() {
				ui.Text(c, sn.Name).FontSize(11).SingleLine()
			})
			if row.Clicked() {
				// 先把编辑器里的内容同步回字段，再追加片段，避免覆盖用户已写的脚本。
				tab.Postscript = strings.TrimSpace(tab.postScriptText() + "\n" + sn.Code)
				tab.PostState = nil
				tab.Tab = 5
				tab.ScriptTab = 1
				a.dirty = true
			}
		}
	})
}

func (a *App) infoPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	if tab == nil {
		ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted).Padding(10)
		return
	}
	rows := [][2]string{
		{"方法", tab.Method},
		{"协议", tab.Protocol},
		{"URL", tab.URL},
		{"请求头", fmt.Sprintf("%d 条", len(tab.Headers))},
		{"查询参数", fmt.Sprintf("%d 条", len(tab.Params))},
		{"请求体", fmt.Sprintf("%d 字节", len(tab.bodyText()))},
		{"超时", tab.TimeoutSec + " 秒"},
		{"跟随重定向", boolText(tab.FollowRedirects)},
	}
	ui.Column(c).Fill().Gap(8).Padding(10).Children(func() {
		for _, r := range rows {
			r := r
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, r[0]).FontSize(10).TextColor(t.TextMuted)
				ui.Text(c, r[1]).FontSize(11).SingleLine()
			})
		}
	})
}

func boolText(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

// settingsPanel 是右侧「设置」面板：展示当前运行环境的只读信息。
func (a *App) settingsPanel(c *ui.Context) {
	t := c.Theme()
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
	ui.Column(c).Fill().Gap(10).Padding(10).Children(func() {
		for _, row := range rows {
			row := row
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, row[0]).FontSize(10).TextColor(t.TextMuted)
				ui.Text(c, row[1]).FontSize(11).SingleLine()
			})
		}
	})
}

// cookiePanel 展示最近一次响应的 Set-Cookie。
func (a *App) cookiePanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	if tab == nil || tab.Resp == nil || len(tab.Resp.Cookies) == 0 {
		ui.Column(c).Fill().Padding(10).Children(func() {
			ui.Text(c, "当前请求没有收到 Cookie").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	ui.Scroll(c).Grow(1).Padding(8).Gap(6).Children(func() {
		for _, ck := range tab.Resp.Cookies {
			ck := ck
			ui.Column(c).Gap(2).Padding(6, 8).Radius(6).Background(t.Background).Children(func() {
				ui.Text(c, ck.Name+" = "+ck.Value).FontSize(11).SingleLine()
				ui.Text(c, "domain="+ck.Domain+" path="+ck.Path).FontSize(10).TextColor(t.TextMuted).SingleLine()
			})
		}
	})
}

// countRequestsIn 统计一组节点下的请求数。
func countRequestsIn(nodes []*model.Node) int {
	total := 0
	for _, n := range nodes {
		total += countRequests(n)
	}
	return total
}
