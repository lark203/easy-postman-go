package view

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
	"easy-postman-go/internal/model"
)

// View 是 mygo 的视图函数：每帧根据 App 状态重建整个窗口。
func (a *App) View(c *ui.Context) {
	if a.win == nil {
		a.headlessMu.Lock()
		defer a.headlessMu.Unlock()
	}
	a.handleShortcuts(c)
	a.applyUIFont(c)
	baseBG := c.Theme().Background
	a.applyBackgroundTheme(c)
	root := ui.Column(c).Fill().Background(baseBG)
	root.Children(func() {
		if a.backgroundImage != nil {
			ui.Image(c, a.backgroundImage).Absolute().Fill().Fit(ui.Cover).
				Opacity(a.backgroundOpacity).ZIndex(-1).Label("背景图片").
				HitTest(func(float32, float32, ui.Rect) bool { return false })
		}
		a.titleBar(c)
		ui.Row(c).Grow(1).Children(func() {
			a.rail(c)
			// MinWidth(0) 是横向 flex 的必需项：右侧面板展开后，中间内容必须能让出
			// 260px，否则该列会按内容最小宽度撑住（表格列宽、工具栏定宽控件都会参与
			// 最小宽度计算），把右侧面板和最右功能栏一起顶出窗口。MinHeight(0) 同理，
			// 保证内容不会把底部控制台挤走。
			ui.Column(c).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Clip().Label("主内容区").Children(func() {
				a.content(c)
				if a.consoleOpen {
					a.consoleView(c)
				}
			})
			if a.rightPanel != 0 {
				a.rightPanelView(c)
			}
			if !a.rightHidden {
				a.rightRail(c)
			}
		})
		a.statusBar(c)
		a.importDialog(c)
		a.exportDialog(c)
		a.gitWorkspaceDialog(c)
		a.settingsDialog(c)
		a.cookiesDialog(c)
		a.updateConfirmDialog(c)
		a.closeConfirmDialog(c)
		a.avatarDialog(c)
		a.funcPickDialog(c)
		a.perfPickDialog(c)
		a.perfAssertDialog(c)
		a.confirmDialog(c)
		a.historyConfirmDialog(c)
		a.cookieConfirmDialog(c)
	})
	// 拖拽类布局尺寸（控制台高度 / 环境分栏 / 集合栏宽 / 左右布局比例）由控件直接改，
	// 这里逐帧对比已落盘值，有变化就防抖写盘。
	a.syncLayoutSizes()
	// 标签页快照（含未保存草稿）：每 300ms 检查一次，有变化才写 tabs.json。
	a.syncTabsPersist()
	// 压测场景（用户组 / 请求副本 / 负载配置）修改后防抖自动保存。
	a.syncPerfPersist()
}

// rail：左侧图标导航栏。
//
// railLabels 为 true 时显示文字（栏宽 72、条目 60×58）；为 false 时只留图标，
// 栏宽收到 38、条目 30×32，腾出空间给内容区。
func (a *App) rail(c *ui.Context) {
	t := c.Theme()
	width := a.railW
	itemW, itemH, iconSize, gap, pad := float32(60), float32(58), float32(21), float32(10), float32(14)
	if !a.railLabels {
		width, itemW, itemH, iconSize, gap, pad = 38, 30, 32, 18, 6, 6
	}
	avatarD := float32(36)
	if !a.railLabels {
		avatarD = 28
	}

	// 固定宽度、不参与压缩：窗口变窄时让中间内容区让空间，导航栏保持完整。
	ui.Column(c).Width(width).FillHeight().Shrink(0).
		Background(t.Surface).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		// 菜单区独立滚动；头像放在 Scroll 之外，菜单再多也固定在栏底。
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(gap).
				Padding(pad, 0).Children(func() {
				for _, item := range pageNav {
					item := item
					active := a.page == item.Page

					b := ui.Button(c, "").Label(item.Label).Tooltip(item.Label).
						Width(itemW).Height(itemH).Radius(10).Padding(0, 0)
					if active {
						b.Background(selectionTint(t))
					}
					b.Children(func() {
						iconColor := t.TextMuted
						if active {
							iconColor = t.Accent
						}
						if !a.railLabels {
							ui.Column(c).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, item.Icon).Size(iconSize, iconSize).TextColor(iconColor)
							})
							return
						}
						ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Icon(c, item.Icon).Size(iconSize, iconSize).TextColor(iconColor)
							ui.Text(c, item.Label).FontSize(10).TextColor(iconColor).
								Width(52).TextAlign(ui.Center).SingleLine()
						})
					})
					if b.Clicked() {
						a.page = item.Page
					}
				}
			})
		})
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(0, 0, pad, 0).Children(func() {
			avatar := ui.Button(c, "").Label("用户头像").Tooltip("头像与背景").
				Width(avatarD).Height(avatarD).Radius(avatarD/2).Padding(0, 0).
				Center().
				Background(selectionTint(t)).BorderWidth(1).BorderColor(t.Border).
				Children(func() {
					if a.avatarImage != nil {
						ui.Image(c, a.avatarImage).Size(avatarD, avatarD).
							Radius(avatarD / 2).Fit(ui.Cover)
					} else {
						ui.Icon(c, iconUser).Size(avatarD*0.55, avatarD*0.55).TextColor(t.Accent)
					}
				})
			if avatar.Clicked() {
				a.avatarDialogOpen = true
				a.appearanceMsg = ""
				a.appearanceErr = false
			}
		})
	})
}

// titleBar：自定义标题栏。左侧应用名，右侧工作区与环境（保存状态改由标签圆点表示）。
func (a *App) titleBar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	// 标题栏固定 34：原生标题栏高度（40+）在隐藏式标题栏下显得偏高。
	const h float32 = 34
	ui.Row(c).Height(h).Padding(0, bar.Right+12, 0, bar.Left+12).
		Gap(10).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		DragWindow().Children(func() {
		if appLogo != nil {
			ui.Image(c, appLogo).Size(16, 16).Radius(4)
		}
		ui.Text(c, "EasyPostman").FontSize(12).Bold().TextColor(t.TextMuted)
		ui.Spacer(c)
		a.gitTitleActions(c)

		// 标题栏里的下拉不加边框：与标题栏同底，靠悬停与箭头表达可点。
		// 展示工作区名称（不是目录名）；多工作区时下拉可直接切换。
		wsChoice := a.currentWorkspaceName()
		if ui.Select(c, &wsChoice, a.workspaceSwitchOptions()).
			Label("工作区切换").Width(150).
			BorderWidth(0).Background(ui.RGBA(0, 0, 0, 0)).Changed() {
			a.switchWorkspaceByName(wsChoice)
		}
		if ui.Select(c, &a.envName, a.envNames).Width(130).
			BorderWidth(0).Background(ui.RGBA(0, 0, 0, 0)).Changed() {
			a.applyEnvironment()
		}
	})
}

// currentWorkspaceName 返回标题栏展示的工作区名称：多工作区取注册表名称，
// 单工作区模式用本地工作区名称（不展示目录名）。
func (a *App) currentWorkspaceName() string {
	if a.wsreg != nil {
		return a.wsreg.Current().Name
	}
	if a.wsName != "" {
		return a.wsName
	}
	return "本地工作区"
}

// workspaceSwitchOptions 返回标题栏工作区下拉的候选项（去重，当前工作区在前）。
func (a *App) workspaceSwitchOptions() []string {
	cur := a.currentWorkspaceName()
	out := []string{cur}
	seen := map[string]bool{cur: true}
	if a.wsreg != nil {
		for _, w := range a.wsreg.List() {
			if !seen[w.Name] {
				seen[w.Name] = true
				out = append(out, w.Name)
			}
		}
	}
	return out
}

// statusBar：左侧两个开关（导航文字 / 控制台），右侧版本号与主题、设置、布局、Cookie。
func (a *App) statusBar(c *ui.Context) {
	t := c.Theme()

	labelToggle := "隐藏导航文字"
	if !a.railLabels {
		labelToggle = "显示导航文字"
	}
	// 图标表示「点下去会变成什么」：当前暗色显示太阳（切到浅色），反之显示月亮。
	themeIcon, themeLabel := iconSun, "切换到浅色主题"
	if !a.darkMode {
		themeIcon, themeLabel = iconMoon, "切换到深色主题"
	}

	// 间距与右侧功能栏一致（24 图标 + 8 间距）；右内边距 3 让最右按钮与功能栏图标右缘对齐。
	ui.Row(c).Height(34).Padding(0, 0).PaddingLeft(6).PaddingRight(3).
		Gap(8).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		if sizedIconButton(c, iconPanel, labelToggle, 24, 14).Clicked() {
			a.railLabels = !a.railLabels
			a.saveSettings()
		}
		if sizedIconButton(c, iconTerminal, "控制台", 24, 14).Clicked() {
			a.consoleOpen = !a.consoleOpen
			a.saveSettings()
		}
		if a.aboutMsg != "" {
			ui.Text(c, a.aboutMsg).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		ui.Spacer(c)

		ui.Text(c, "v"+appmeta.BuildVersion()).FontSize(11).TextColor(t.TextMuted)
		if up := a.pendingUpdate(); up != nil {
			label := "新版本下载"
			if a.updateInstalling {
				label = fmt.Sprintf("更新中 %.0f%%", a.updateProgress*100)
			}
			tip := "发现新版本 v" + up.Version + "，点击查看并确认更新"
			btn := ui.Row(c).Label(label).Tooltip(tip).Height(24).Padding(0, 8).Gap(4).
				Radius(4).AlignItems(ui.Center)
			if btn.Hovered() {
				btn.Background(selectionTint(t))
			}
			btn.Children(func() {
				ui.Icon(c, iconDownload).Size(13, 13).TextColor(t.Accent)
				ui.Text(c, label).FontSize(11).TextColor(t.Accent).SingleLine()
			})
			if btn.Clicked() {
				a.updateConfirmOpen = true
			}
		}
		if sizedIconButton(c, themeIcon, themeLabel, 24, 14).Clicked() {
			a.toggleTheme()
		}
		if sizedIconButton(c, iconGear, "打开设置", 24, 14).Clicked() {
			a.settingsOpen = true
		}
		if sizedIconButton(c, iconLayout, "切换请求/响应布局", 24, 14).Clicked() {
			a.layoutSide = !a.layoutSide
			a.saveSettings()
		}
		if sizedIconButton(c, iconCookie, "Cookie", 24, 14).Clicked() {
			a.cookiesOpen = true
		}
	})
}

// togglePanel 打开/关闭右侧面板。
func (a *App) togglePanel(panel int) {
	if a.rightPanel == panel {
		a.rightPanel = 0
		return
	}
	a.rightPanel = panel
	a.rightHidden = false
}

// consoleView 是底部控制台：可拖上边缘调整高度，悬停时拖拽条高亮。
func (a *App) consoleView(c *ui.Context) {
	t := c.Theme()

	// 控制台是紧贴在内容区下方的直角平面面板：用 Surface 底色和内容区分开，
	// 不加圆角、阴影或额外留白，避免控制台上方出现一条空白带。
	ui.Column(c).Height(a.consoleH).Background(t.Surface).Label("控制台面板").
		BorderWidth(1).BorderColor(t.Border).Children(func() {
		// 顶部是一枚短横线抓手：悬停时整条加亮并让短横线变成强调色。
		handle := ui.Row(c).Height(8).FillWidth().Justify(ui.Center).AlignItems(ui.Center).
			Cursor(ui.CursorResizeNS).Label("调整控制台高度")
		var grip ui.Element
		handle.Children(func() {
			grip = ui.Row(c).Width(36).Height(3).Radius(2).Background(t.Border)
		})
		if handle.Hovered() {
			handle.Background(selectionTint(t))
			grip.Background(t.Accent)
		}
		if _, dy, ok := handle.Dragged(); ok {
			a.consoleH -= dy
			if a.consoleH < 90 {
				a.consoleH = 90
			}
			if a.consoleH > 420 {
				a.consoleH = 420
			}
		}

		// 标题行：左侧强调色竖条 + 终端图标 + 标题，和内容面板的标题语言一致。
		ui.Row(c).Height(30).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Children(func() {
				ui.Row(c).Width(3).Height(12).Radius(2).Background(t.Accent)
				ui.Icon(c, iconTerminal).Size(14, 14).TextColor(t.TextMuted)
				ui.Text(c, "控制台").FontSize(11).Bold().TextColor(t.Text)
				ui.Text(c, "当前请求日志").FontSize(10).TextColor(t.TextMuted)
				ui.Spacer(c)
				if plainIconButton(c, iconClose, "隐藏控制台", 22, 12) {
					a.consoleOpen = false
					a.saveSettings()
				}
			})
		ui.Divider(c)
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(2, 10, 8, 12).Children(func() {
			tab := a.Cur()
			if tab == nil || len(tab.Log) == 0 {
				ui.Text(c, "暂无输出").FontSize(11).TextColor(t.TextMuted)
				ui.Text(c, "发送请求后，脚本日志与断言信息会显示在这里。").FontSize(10).TextColor(t.TextMuted)
				return
			}
			for _, line := range tab.Log {
				ui.Text(c, line).Font("monospace").FontSize(11).SingleLine()
			}
		})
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
	case PageToolkit:
		a.toolkitPage(c)
	case PageWorkspaces:
		a.workspacesPage(c)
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
	// active 标记属于环境文件，切换后立即落盘，重启才能停在同一个环境。
	a.persistEnvVars()
}

// confirmDialog 是删除前的确认框；Esc 或「取消」都不执行删除。
func (a *App) confirmDialog(c *ui.Context) {
	// 工作区删除：删除会连同目录与其中数据一起移除，需二次确认。
	if a.pendingWS != nil {
		w := a.pendingWS
		title := fmt.Sprintf("删除工作区「%s」？", w.Name)
		msg := "将删除该工作区目录及其中全部集合、环境、历史等数据，无法撤销。"
		switch ui.AlertDialog(c, &a.confirmOpen, title, msg, "取消", "删除") {
		case 1:
			a.deletePendingWS()
		case ui.AlertDismissed:
			a.pendingWS = nil
		}
		if !a.confirmOpen {
			a.pendingWS = nil
		}
		return
	}
	// 环境删除：与集合同一套确认框，只是待删对象不同。
	if a.pendingEnv != nil {
		env := a.pendingEnv
		title := fmt.Sprintf("删除环境「%s」？", env.Name)
		msg := "环境变量会一并移除，删除后无法撤销。"
		switch ui.AlertDialog(c, &a.confirmOpen, title, msg, "取消", "删除") {
		case 1:
			a.deletePendingEnv()
		case ui.AlertDismissed:
			a.pendingEnv = nil
		}
		if !a.confirmOpen {
			a.pendingEnv = nil
		}
		return
	}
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
