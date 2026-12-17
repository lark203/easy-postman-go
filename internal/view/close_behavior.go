package view

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 关闭主窗口时的行为（保存在 settings.json 的 closeBehavior 字段）。
const (
	CloseBehaviorAsk  = "ask"
	CloseBehaviorTray = "tray"
	CloseBehaviorQuit = "quit"
)

// HandleWindowClose 的返回值，供 main 的窗口 OnClose 决定是否阻止关闭。
const (
	CloseActionQuit = "quit"
	CloseActionTray = "tray"
	CloseActionAsk  = "ask"
)

var closeBehaviorLabels = []string{"询问一次（记住选择）", "最小化到托盘", "直接关闭"}

func normalizeCloseBehavior(v string) string {
	switch strings.TrimSpace(v) {
	case CloseBehaviorTray:
		return CloseBehaviorTray
	case CloseBehaviorQuit:
		return CloseBehaviorQuit
	default:
		return CloseBehaviorAsk
	}
}

func closeBehaviorLabel(v string) string {
	switch normalizeCloseBehavior(v) {
	case CloseBehaviorTray:
		return "最小化到托盘"
	case CloseBehaviorQuit:
		return "直接关闭"
	default:
		return "询问一次（记住选择）"
	}
}

func closeBehaviorFromLabel(label string) string {
	switch strings.TrimSpace(label) {
	case "最小化到托盘":
		return CloseBehaviorTray
	case "直接关闭":
		return CloseBehaviorQuit
	case "询问一次（记住选择）", "每次询问":
		return CloseBehaviorAsk
	default:
		return CloseBehaviorAsk
	}
}

// 以下是可替换的副作用函数，测试里注入计数桩，避免真的隐藏窗口或退出进程。
var (
	hideMainWindow = func(w *mygo.Window) {
		if w != nil {
			w.Hide()
		}
	}
	quitApplication = func() { mygo.App.Quit() }
)

// SetTrayAvailable 由 main 在托盘创建成功后调用。
func (a *App) SetTrayAvailable(v bool) { a.trayAvailable = v }

// MarkAppQuitting / ClearAppQuitting 由 main 的退出监听器调用。
func (a *App) MarkAppQuitting()  { a.appQuitting = true }
func (a *App) ClearAppQuitting() { a.appQuitting = false }

// CloseBehavior 返回当前关闭行为。
func (a *App) CloseBehavior() string { return normalizeCloseBehavior(a.closeBehavior) }

// HandleWindowClose 在主窗口收到关闭请求时调用（主线程）：
//   - 先保存运行时状态；
//   - 真正退出（托盘退出 / 系统关机 / 选择直接退出）时返回 CloseActionQuit，允许窗口关闭；
//   - 最小化到托盘返回 CloseActionTray，由 main 阻止关闭并隐藏窗口；
//   - 询问一次返回 CloseActionAsk，由 main 阻止关闭并打开确认弹窗；用户选择后记住该选择。
//
// 托盘不可用时只能直接退出，避免窗口隐藏后无法唤回。
func (a *App) HandleWindowClose() string {
	a.PersistRuntimeState()
	if a.appQuitting || !a.trayAvailable {
		return CloseActionQuit
	}
	switch a.CloseBehavior() {
	case CloseBehaviorTray:
		return CloseActionTray
	case CloseBehaviorAsk:
		a.closeConfirmOpen = true
		if a.win != nil {
			a.win.Invalidate()
		}
		return CloseActionAsk
	default:
		return CloseActionQuit
	}
}

// confirmCloseToTray 由关闭确认弹窗的「最小化到托盘」触发。
func (a *App) confirmCloseToTray() {
	a.closeConfirmOpen = false
	// 首次选择后记住本次关闭方式，之后的关闭不再询问；可在设置中重新修改。
	a.closeBehavior = CloseBehaviorTray
	a.saveSettings()
	a.PersistRuntimeState()
	hideMainWindow(a.win)
}

// confirmCloseQuit 由关闭确认弹窗的「直接退出」触发。
// App.Quit 会先触发 OnBeforeQuit 标记 appQuitting，再关闭窗口。
func (a *App) confirmCloseQuit() {
	a.closeConfirmOpen = false
	a.closeBehavior = CloseBehaviorQuit
	a.saveSettings()
	quitApplication()
}

// closeConfirmDialog 是关闭主窗口时「直接退出 / 最小化到托盘」的确认弹窗。
func (a *App) closeConfirmDialog(c *ui.Context) {
	if !a.closeConfirmOpen {
		return
	}
	t := c.Theme()
	ui.DialogBase(c, &a.closeConfirmOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(460).Height(220).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "关闭 EasyPostman").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭关闭确认", 24, 13) {
						a.closeConfirmOpen = false
					}
				})
				ui.Column(c).Grow(1).Padding(14, 16).Gap(10).Children(func() {
					ui.Text(c, "要直接退出程序，还是最小化到系统托盘继续在后台运行？").
						FontSize(12)
					ui.Text(c, "选择后会记住本次关闭方式，之后不再询问；可在 设置 → 通用设置 → 布局与启动 中修改。").
						FontSize(10).TextColor(t.TextMuted)
				})
				ui.Row(c).Height(56).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						if ui.Button(c, "取消").FontSize(12).Clicked() {
							a.closeConfirmOpen = false
						}
						trayBtn := ui.Button(c, "最小化到托盘").FontSize(12)
						if !a.trayAvailable {
							trayBtn.Disabled(true).Tooltip("系统托盘不可用")
						}
						if trayBtn.Clicked() {
							a.confirmCloseToTray()
						}
						if ui.PrimaryButton(c, "直接退出").FontSize(12).Clicked() {
							a.confirmCloseQuit()
						}
					})
			})
	})
}
