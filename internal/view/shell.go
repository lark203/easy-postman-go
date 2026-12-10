package view

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// View 是 mygo 的视图函数：每帧根据 App 状态重建整个窗口。
func (a *App) View(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.titleBar(c)
		ui.Row(c).Grow(1).Children(func() {
			a.rail(c)
			a.content(c)
			if a.rightPanel != 0 {
				a.rightPanelView(c)
			}
			if !a.rightHidden {
				a.rightRail(c)
			}
		})
		a.statusBar(c)
		a.confirmDialog(c)
	})
}

// rail：左侧图标导航栏。
// rail：左侧图标导航栏。
//
// 尺寸约束：容器宽度必须大于条目宽度（64 > 56），否则条目会被挤压、
// 文字被截断；条目之间留 8 DIP，上下留 10 DIP，保证「呼吸感」。
func (a *App) rail(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(a.railW).FillHeight().AlignItems(ui.Center).
		Gap(10).Padding(14, 0).
		Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		for _, item := range pageNav {
			item := item
			active := a.page == item.Page

			b := ui.Button(c, "").Label(item.Label).Width(60).Height(58).Radius(10).Padding(0, 0)
			if active {
				b.Background(t.SurfacePressed)
			}
			b.Children(func() {
				iconColor := t.TextMuted
				labelColor := t.TextMuted
				if active {
					iconColor = t.Accent
					labelColor = t.Accent
				}
				ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, item.Icon).Size(21, 21).TextColor(iconColor)
					ui.Text(c, item.Label).FontSize(10).TextColor(labelColor).
						Width(52).TextAlign(ui.Center).SingleLine()
				})
			})
			if b.Clicked() {
				a.page = item.Page
			}
		}
	})
}

// titleBar：自定义标题栏。左侧应用名，右侧保存状态 / 工作区 / 环境。
//
// 窗口按钮（最小化/最大化/关闭）由系统绘制在右上角，c.TitleBar().Right
// 是它们占的宽度，必须留出来，否则控件会被盖住。整行 DragWindow，拖动即移窗。
func (a *App) titleBar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	wsName := a.wsName
	if wsName == "" {
		wsName = filepath.Base(a.ws.Dir)
	}
	h := bar.Height
	if h < 40 {
		h = 40
	}
	ui.Row(c).Height(h).Padding(0, bar.Right+12, 0, bar.Left+12).
		Gap(10).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		DragWindow().Children(func() {
		ui.Text(c, "EasyPostman").FontSize(12).Bold().TextColor(t.TextMuted)
		ui.Spacer(c)

		// 标题栏里的下拉不加边框：与标题栏同底，靠悬停与箭头表达可点。
		ui.Select(c, &wsName, []string{wsName}).Width(150).
			BorderWidth(0).Background(ui.RGBA(0, 0, 0, 0))
		if ui.Select(c, &a.envName, a.envNames).Width(130).
			BorderWidth(0).Background(ui.RGBA(0, 0, 0, 0)).Changed() {
			a.applyEnvironment()
		}
	})
}

// statusBar：底部只留控制台提示与版本，全局状态已上移到标题栏。
func (a *App) statusBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(26).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		if iconButton(c, iconPanel, "切换集合栏").Clicked() {
			a.sideHidden = !a.sideHidden
		}
		if iconButton(c, iconPanel, "切换功能栏").Clicked() {
			a.rightHidden = !a.rightHidden
		}
		ui.Text(c, "控制台").FontSize(11).TextColor(t.TextMuted)
		if a.aboutMsg != "" {
			ui.Text(c, a.aboutMsg).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		ui.Spacer(c)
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

// confirmDialog 是删除前的确认框；Esc 或「取消」都不执行删除。
func (a *App) confirmDialog(c *ui.Context) {
	if a.pendingDelete == nil {
		return
	}
	n := a.pendingDelete
	var title, msg string
	if n.IsRequest() {
		title = fmt.Sprintf("删除请求「%s」？", n.Data.Name)
		msg = "删除后无法撤销。"
	} else {
		title = fmt.Sprintf("删除集合「%s」？", n.Name)
		msg = fmt.Sprintf("将一并删除其中 %d 个请求，无法撤销。", countRequests(n))
	}
	switch ui.AlertDialog(c, &a.confirmOpen, title, msg, "取消", "删除") {
	case 1:
		a.deletePending()
	case ui.AlertDismissed:
		a.pendingDelete = nil
	}
	if !a.confirmOpen {
		a.pendingDelete = nil
	}
}

// countRequests 统计一个节点下（含自身）的请求数。
func countRequests(n *model.Node) int {
	if n.IsRequest() {
		return 1
	}
	total := 0
	for _, ch := range n.Children {
		total += countRequests(ch)
	}
	return total
}
