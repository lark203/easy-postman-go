package view

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// View 是 mygo 的视图函数：每帧根据 App 状态重建整个窗口。
func (a *App) View(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.topBar(c)
		ui.Row(c).Grow(1).Children(func() {
			a.rail(c)
			a.content(c)
		})
		a.statusBar(c)
	})
}

// topBar：新建 / 搜索 / 工作区 / 环境 / 未保存标记。
func (a *App) topBar(c *ui.Context) {
	t := c.Theme()
	wsName := a.wsName
	if wsName == "" {
		wsName = filepath.Base(a.ws.Dir)
	}
	ui.Row(c).Height(42).Padding(12, 10).Gap(8).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		if iconButton(c, iconPlus, "新建请求").Clicked() {
			a.newRequest()
		}
		ui.SearchField(c, &a.query).Width(180).Placeholder("搜索")
		ui.Spacer(c)

		if a.dirty {
			ui.Text(c, "未保存").FontSize(11).TextColor(ui.Hex("#c98a12"))
		} else {
			ui.Icon(c, iconCheck).Size(14, 14).TextColor(ui.Hex("#1f9d55"))
		}
		ui.Select(c, &wsName, []string{wsName}).Width(130)
		if ui.Select(c, &a.envName, a.envNames).Width(120).Changed() {
			a.applyEnvironment()
		}
	})
}

// rail：左侧图标导航栏。
func (a *App) rail(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(a.railW).FillHeight().Gap(2).Padding(4, 0).
		Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		for _, item := range pageNav {
			item := item
			b := ui.Button(c, "").Label(item.Label).Width(50).Height(50)
			if a.page == item.Page {
				b.Background(t.SurfacePressed)
			}
			b.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Icon(c, item.Icon).Size(17, 17)
					ui.Text(c, item.Label).FontSize(9).SingleLine()
				})
			})
			if b.Clicked() {
				a.page = item.Page
			}
		}
	})
}

// statusBar：底部状态栏。
func (a *App) statusBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(24).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, "控制台").FontSize(11).TextColor(t.TextMuted)
		ui.Spacer(c)
		if a.aboutMsg != "" {
			ui.Text(c, a.aboutMsg).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		ui.Text(c, "v0.1.0-go").FontSize(11).TextColor(t.TextMuted)
	})
}

// content 按导航切换页面。
func (a *App) content(c *ui.Context) {
	switch a.page {
	case PageEnvironments:
		a.environmentsPage(c)
	case PageFunctional:
		a.functionalPage(c)
	case PagePerformance:
		a.performancePage(c)
	case PageHistory:
		a.historyPage(c)
	default:
		a.collectionsPage(c)
	}
}

// applyEnvironment 切换当前环境：写回 active 标记并刷新变量表。
func (a *App) applyEnvironment() {
	for i := range a.ws.Environments {
		a.ws.Environments[i].Active = a.ws.Environments[i].Name == a.envName
	}
	a.dirty = true
}
