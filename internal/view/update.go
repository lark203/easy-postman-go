package view

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
)

// updateCheckTimeout 单次更新检查的等待上限（断网时不至于一直转圈）。
const updateCheckTimeout = 15 * time.Second

// updateAutoInterval 自动检查更新的最小间隔：启动时触发，24 小时内最多一次；
// 检查时间持久化在 settings.json，重启不会重新计时。手动「检查更新」不受此限制。
const updateAutoInterval = 24 * time.Hour

// 写成变量便于测试注入：测试里替换为固定成功/失败/禁用结果，不访问网络。
var (
	updaterEnabled = func() bool { return mygo.Updater.Enabled() }
	updaterCheck   = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
)

// AutoCheckUpdates 启动时调用：按 24 小时间隔自动检查一次更新（未到间隔直接跳过）。
func (a *App) AutoCheckUpdates() { a.checkForUpdates(false) }

// checkForUpdates 在后台检查更新：force=false 受 24 小时间隔节流（启动与进入版本信息页时自动触发），
// force=true 由「检查更新」按钮触发。数据源、下载、验签与就地替换由 mygo 内置 Updater 负责。
func (a *App) checkForUpdates(force bool) {
	if a.updateChecking || a.updateInstalling {
		return
	}
	if !force && !a.lastUpdateCheck.IsZero() && time.Since(a.lastUpdateCheck) < updateAutoInterval {
		return
	}
	if force && a.updateIgnored != "" {
		// 手动重新检查视为重新关注该版本，清掉忽略标记。
		a.updateIgnored = ""
		a.saveSettings()
	}
	a.updateChecking = true
	a.updateDisabled = false
	a.updateChecked = false
	a.availableUpdate = nil
	a.updateErr = ""

	go func() {
		if !updaterEnabled() {
			a.uiUpdate(func() {
				a.lastUpdateCheck = time.Now()
				a.updateDisabled = true
				a.updateChecking = false
			})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		up, err := updaterCheck(ctx)
		a.uiUpdate(func() {
			a.lastUpdateCheck = time.Now()
			a.persistUpdateCheckTime()
			a.updateChecking = false
			if err != nil {
				a.updateErr = err.Error()
				return
			}
			a.updateChecked = true
			a.availableUpdate = up
		})
	}()
}

// persistUpdateCheckTime 把自动检查时间单独落盘（跨重启节流），不影响主题等其它偏好。
func (a *App) persistUpdateCheckTime() {
	if a.settingsStore == nil || a.lastUpdateCheck.IsZero() {
		return
	}
	if err := a.settingsStore.MarkUpdateChecked(a.lastUpdateCheck); err != nil {
		a.aboutMsg = "更新检查时间保存失败：" + err.Error()
	}
}

// installUpdate 下载并安装检查到的新版本（校验 ed25519 签名、就地替换），完成后重启应用。
func (a *App) installUpdate() {
	if a.availableUpdate == nil || a.updateInstalling {
		return
	}
	a.updateInstalling = true
	a.updateProgress = 0
	a.updateErr = ""
	up := a.availableUpdate
	go func() {
		err := up.Install(context.Background(), func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			p := float64(downloaded) / float64(total)
			a.uiUpdate(func() { a.updateProgress = p })
		})
		a.uiUpdate(func() {
			a.updateInstalling = false
			if err != nil {
				a.updateErr = err.Error()
				return
			}
			if a.win != nil {
				mygo.App.Relaunch()
				return
			}
			a.aboutMsg = "更新已安装，重启后生效"
		})
	}()
}

// ignoreUpdate 忽略当前发现的新版本（记入 settings.json，手动「检查更新」可重新显示）。
func (a *App) ignoreUpdate() {
	if a.availableUpdate == nil {
		return
	}
	a.updateIgnored = a.availableUpdate.Version
	a.saveSettings()
}

// updateSection 渲染 设置 → 版本信息 里的「软件更新」区域。
func (a *App) updateSection(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "软件更新").FontSize(12).Bold()
		ui.Spacer(c)
		if ui.Button(c, "检查更新").FontSize(11).
			Disabled(a.updateChecking || a.updateInstalling).Clicked() {
			a.checkForUpdates(true)
		}
	})
	switch {
	case a.updateInstalling:
		ui.Column(c).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "正在下载并更新…").FontSize(11).TextColor(t.TextMuted).Grow(1)
				if a.updateProgress > 0 {
					ui.Text(c, fmt.Sprintf("%.0f%%", a.updateProgress*100)).FontSize(11).TextColor(t.TextMuted)
				}
			})
			ui.Progress(c, a.updateProgress).Grow(1)
		})
	case a.updateChecking:
		ui.Text(c, "正在检查更新…").FontSize(11).TextColor(t.TextMuted)
	case a.availableUpdate != nil:
		up := a.availableUpdate
		if up.Version == a.updateIgnored {
			ui.Text(c, "发现新版本 "+up.Version+"（已忽略，点击「检查更新」可重新查看）").
				FontSize(11).TextColor(t.TextMuted)
			break
		}
		ui.Column(c).Gap(8).Padding(10, 12).Radius(8).Background(selectionTint(t)).
			BorderWidth(1).BorderColor(t.Accent).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "发现新版本 "+up.Version).FontSize(12).Bold().TextColor(t.Accent).Grow(1)
				if !up.Date.IsZero() {
					ui.Text(c, "发布时间："+up.Date.Local().Format("2006-01-02 15:04")).
						FontSize(10).TextColor(t.TextMuted)
				}
			})
			if notes := strings.TrimSpace(up.Notes); notes != "" {
				ui.Scroll(c).Height(110).Children(func() {
					ui.Text(c, notes).FontSize(11).TextColor(t.TextMuted)
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "当前版本 "+appmeta.BuildVersion()).FontSize(10).TextColor(t.TextMuted).Grow(1)
				if ui.Button(c, "忽略此版本").FontSize(11).Clicked() {
					a.ignoreUpdate()
				}
				if ui.PrimaryButton(c, "立即更新").FontSize(11).Clicked() {
					a.installUpdate()
				}
			})
		})
	case a.updateDisabled:
		ui.Text(c, "当前构建未启用自动更新（本地开发构建 / 未经 go tool mygo build 产出的正式安装包才支持自动更新）。").
			FontSize(11).TextColor(t.TextMuted)
	case a.updateErr != "":
		ui.Text(c, "检查失败："+a.updateErr).FontSize(11).TextColor(ui.Hex("#d0453b"))
	case a.updateChecked:
		ui.Text(c, "已是最新版本（"+appmeta.BuildVersion()+"）").FontSize(11).TextColor(t.TextMuted)
	default:
		ui.Text(c, "尚未检查。启动时会自动检查（每 24 小时最多一次），也可点击「检查更新」。").
			FontSize(11).TextColor(t.TextMuted)
	}
}
