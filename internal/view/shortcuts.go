package view

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/shortcut"
)

// 本文件是全局快捷键：mygo 的 c.Shortcut 是「登记 + 本帧匹配」模型，
// 入口只有 View 开头一处。键位可在 设置 → 快捷键 里改（settings.json 的 shortcuts 字段）。

// rebuildShortcuts 根据设置覆盖项重建运行时绑定表；非法配置跳过，默认键仍生效。
func (a *App) rebuildShortcuts() {
	resolved := shortcut.Resolve(a.shortcutOverrides)
	m := make(map[string]shortcut.Binding, len(resolved))
	for id, s := range resolved {
		b, err := shortcut.Parse(s)
		if err != nil || b.Zero() {
			continue
		}
		m[id] = b
	}
	a.shortcuts = m
}

// shortcutLabel 返回某动作当前生效键位的展示文本（禁用时为「未设置」）。
func (a *App) shortcutLabel(id string) string {
	if b, ok := a.shortcuts[id]; ok {
		return shortcut.Label(b.String)
	}
	return "未设置"
}

// setShortcut 把某动作改绑到「按键 + 修饰」；冲突或非法时返回错误并保留原绑定。
func (a *App) setShortcut(actionID string, mods ui.Modifiers, key ui.Key) error {
	if key == ui.KeyEscape {
		return fmt.Errorf("Esc 保留给关闭弹窗，不能绑定")
	}
	b, ok := shortcut.FromInput(mods, key)
	if !ok {
		return fmt.Errorf("这个按键不能用作快捷键")
	}
	for id, other := range a.shortcuts {
		if id == actionID {
			continue
		}
		if other.Mods == b.Mods && other.Key == b.Key {
			name := "其它动作"
			if act, ok := shortcut.ByID(id); ok {
				name = act.Label
			}
			return fmt.Errorf("该组合已被「%s」占用", name)
		}
	}
	if a.shortcutOverrides == nil {
		a.shortcutOverrides = map[string]string{}
	}
	a.shortcutOverrides[actionID] = b.String
	a.rebuildShortcuts()
	a.saveSettings()
	return nil
}

// resetShortcuts 清空用户覆盖，恢复默认键位并持久化。
func (a *App) resetShortcuts() {
	a.shortcutOverrides = nil
	a.rebuildShortcuts()
	a.shortcutCapture = ""
	a.shortcutMsg = "快捷键已恢复默认"
	a.saveSettings()
}

// handleShortcuts 每帧在 View 开头登记并匹配全局快捷键。
func (a *App) handleShortcuts(c *ui.Context) {
	if !a.settingsOpen && a.shortcutCapture != "" {
		a.shortcutCapture = ""
	}
	// 录制新键位时不登记任何全局快捷键，把按键让给设置页的捕获控件。
	if a.shortcutCapture != "" {
		return
	}
	for _, act := range shortcut.Actions {
		b, ok := a.shortcuts[act.ID]
		if !ok {
			continue
		}
		if c.Shortcut(b.Mods, b.Key) {
			a.runShortcut(act.ID)
			c.Invalidate()
			return
		}
	}
}

// runShortcut 执行一个动作。
func (a *App) runShortcut(id string) {
	switch id {
	case "tab.save":
		_ = a.SaveCurrentTab()
	case "tab.save-all":
		_ = a.Save()
	case "tab.close":
		if len(a.tabs) > 0 {
			a.CloseTab(a.active)
		}
	case "request.new":
		a.newRequestForSelection()
	case "request.send":
		if tab := a.Cur(); tab != nil {
			if tab.Sending {
				a.cancelSend(tab)
			} else {
				a.send(tab)
			}
		}
	case "view.layout":
		a.layoutSide = !a.layoutSide
		a.saveSettings()
	case "view.console":
		a.consoleOpen = !a.consoleOpen
		a.saveSettings()
	case "nav.history":
		a.page = PageHistory
	case "nav.settings":
		a.settingsOpen = true
		a.settingsDraftInited = false
	}
}

// shortcutSettingsSection 渲染 设置 → 快捷键：动作清单 + 当前键位 + 修改/录制/恢复默认。
func (a *App) shortcutSettingsSection(c *ui.Context) {
	t := c.Theme()
	settingsPageHeader(c, "快捷键", "全局快捷键在任何页面都生效（文本框获得焦点时除外）。点「修改」后按下新的组合键，Esc 取消。")
	settingsCard(c, "动作绑定", "", func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for _, act := range shortcut.Actions {
				act := act
				recording := a.shortcutCapture == act.ID
				row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Height(34).
					Padding(0, 8).Radius(6).Label("快捷键项:" + act.Label)
				if recording {
					row.Background(selectionTint(t))
				}
				if row.Hovered() && !recording {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Text(c, act.Label).FontSize(12).Grow(1).SingleLine()
					if recording {
						a.shortcutCaptureRow(c)
						return
					}
					// 键位做成小键帽样式，与动作名拉开层级。
					ui.Row(c).Width(96).Height(24).Center().Radius(5).
						Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Children(func() {
						ui.Text(c, a.shortcutLabel(act.ID)).FontSize(11).
							TextColor(t.TextMuted).SingleLine()
					})
					if ui.Button(c, "修改").FontSize(11).Clicked() {
						a.shortcutCapture = act.ID
						a.shortcutMsg = ""
					}
				})
			}
		})
		ui.Divider(c)
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			if ui.Button(c, "恢复默认").FontSize(11).Clicked() {
				a.resetShortcuts()
			}
			ui.Spacer(c)
			if a.shortcutCapture != "" {
				if ui.Button(c, "取消录制").FontSize(11).Clicked() {
					a.shortcutCapture = ""
					a.shortcutMsg = ""
				}
			}
		})
		if a.shortcutMsg != "" {
			ui.Text(c, a.shortcutMsg).FontSize(10).TextColor(t.TextMuted)
		}
	})
}

// shortcutCaptureRow 是录制态控件：获得焦点后吃掉按键事件。
func (a *App) shortcutCaptureRow(c *ui.Context) {
	ui.PrimaryButton(c, "请按下新的组合键…（Esc 取消）").FontSize(11).Shrink(0).
		AutoFocus().
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputKeyDown || ev.Repeat {
				return false
			}
			if ev.Key == ui.KeyEscape {
				a.shortcutCapture = ""
				a.shortcutMsg = "已取消录制"
				return true
			}
			if err := a.setShortcut(a.shortcutCapture, ev.Mods, ev.Key); err != nil {
				a.shortcutMsg = err.Error()
				return true // 留在录制态，让用户直接重按
			}
			a.shortcutCapture = ""
			a.shortcutMsg = "快捷键已更新"
			return true
		})
}
