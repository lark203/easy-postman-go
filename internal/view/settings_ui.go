package view

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
)

// 设置弹窗的右侧内容统一由「页头 + 分组卡片 + 设置行」组成。
// 这些 helper 集中管理间距、卡片底色与文字层级，避免各设置页各写一套。

// settingsPageHeader 渲染设置页统一的页头：标题 + 一句说明。
// 「分区标题」这个 label 供布局测试定位页头，勿随意改名。
func settingsPageHeader(c *ui.Context, title, desc string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Text(c, title).FontSize(15).Bold().Label("分区标题")
		if desc != "" {
			ui.Text(c, desc).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

// settingsCard 渲染统一的分组卡片：可选标题/说明 + 内容区。
// title 为空时只提供卡片容器，由内容自带标题（例如软件更新区域）。
func settingsCard(c *ui.Context, title, desc string, body func()) {
	t := c.Theme()
	label := "设置分组"
	if title != "" {
		label += ":" + title
	}
	card := ui.Column(c).FillWidth().Gap(8).Padding(8, 12).Radius(8).
		Background(t.Background).BorderWidth(1).BorderColor(t.Border).Label(label)
	card.Children(func() {
		if title != "" || desc != "" {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if title != "" {
					ui.Text(c, title).FontSize(12).Bold()
				}
				if desc != "" {
					ui.Text(c, desc).FontSize(10).TextColor(t.TextMuted)
				}
			})
		}
		ui.Column(c).FillWidth().Gap(6).Children(body)
	})
}

// settingsFieldRow 渲染「标签 + 控件」设置行，标签列宽统一。
func settingsFieldRow(c *ui.Context, label string, control func()) {
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).Width(160).Shrink(0)
		control()
	})
}

// settingsInfoRow 渲染「标签 + 值」信息行；长文本单行省略并可悬停查看完整值。
func settingsInfoRow(c *ui.Context, label, value string, selectable bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted).Width(96).Shrink(0)
		v := ui.Text(c, value).FontSize(12).Grow(1).SingleLine().Tooltip(value)
		if selectable {
			v.Selectable()
		}
	})
}

// settingsHint 是卡片内的补充说明文字。
func settingsHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).TextColor(c.Theme().TextMuted)
}

// settingsStat 是工作区概览里的小统计块（数值 + 名称）。
func settingsStat(c *ui.Context, value, label string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Gap(1).Padding(8, 10).Radius(6).
		Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Children(func() {
		ui.Text(c, value).FontSize(16).Bold()
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted)
	})
}

// settingsGeneralPage 渲染「通用设置」：外观、布局与启动两个卡片。
// 草稿字段与 fontSettings 的行为保持不变；默认环境与控制台开关仍直接绑定现有字段。
func (a *App) settingsGeneralPage(c *ui.Context) {
	settingsPageHeader(c, "通用设置", "集中管理界面外观、布局与启动时的行为。")
	settingsCard(c, "外观", "主题与字体；编辑器字体和字号改动后下次打开编辑器生效。", func() {
		settingsFieldRow(c, "主题", func() {
			theme := "浅色"
			if a.draft.dark {
				theme = "深色"
			}
			if ui.Select(c.Key("set-theme"), &theme, []string{"浅色", "深色"}).Width(240).Changed() {
				a.draft.dark = theme == "深色"
			}
		})
		a.fontSettings(c)
	})
	settingsCard(c, "布局与启动", "导航、请求/响应排列与启动项。", func() {
		ui.Checkbox(c, &a.draft.railLabels, "显示左侧导航文字")
		settingsFieldRow(c, "请求/响应排列", func() {
			layout := "上下"
			if a.draft.layoutSide {
				layout = "左右"
			}
			if ui.Select(c.Key("set-layout"), &layout, []string{"上下", "左右"}).Width(240).Changed() {
				a.draft.layoutSide = layout == "左右"
			}
		})
		settingsFieldRow(c, "默认环境", func() {
			if ui.Select(c.Key("set-env"), &a.envName, a.envNames).Width(240).Changed() {
				a.applyEnvironment()
			}
		})
		ui.Checkbox(c, &a.consoleOpen, "启动后显示控制台")
		ui.Checkbox(c, &a.draft.restoreTabs, "启动时恢复上次打开的标签")
		settingsFieldRow(c, "关闭主窗口时", func() {
			ui.Select(c.Key("set-close-behavior"), &a.draft.closeBehavior, closeBehaviorLabels).Width(240)
		})
	})
	settingsHint(c, "外观 / 布局 / 请求设置等点击「应用」或「保存」后生效并写入 .easypostman/settings.json；拖拽布局、快捷键等会即时保存，重启后保留。")
}

// settingsRequestPage 渲染「请求设置」：请求行为与超时/代理两个分组。
func (a *App) settingsRequestPage(c *ui.Context) {
	settingsPageHeader(c, "请求设置", "全局生效：单个请求标签没有单独设置（默认跟随全局）时使用这里的配置。")
	settingsCard(c, "请求行为", "控制是否跟随重定向以及是否校验 TLS 证书。", func() {
		ui.Checkbox(c, &a.draft.reqFollowRedirects, "跟随重定向")
		ui.Checkbox(c, &a.draft.reqVerifyTLS, "校验 TLS 证书")
	})
	settingsCard(c, "超时与代理", "设置全局超时时间与代理服务器；超时上限 600 秒。", func() {
		settingsFieldRow(c, "超时（秒）", func() {
			ui.TextInput(c.Key("set-req-timeout"), &a.draft.reqTimeoutSec).
				Width(120).FontSize(12).Label("全局请求超时")
		})
		settingsFieldRow(c, "代理", func() {
			ui.TextInput(c.Key("set-req-proxy"), &a.draft.reqProxy).
				FontSize(12).Grow(1).Placeholder("http://127.0.0.1:7890")
		})
		settingsHint(c, "代理支持 http://、https://、socks5://、socks5h://；留空表示直连。在请求标签的「设置」页签里，取消勾选「使用全局请求设置」后可为单个请求单独覆盖；超过 600 秒按 600 秒处理。")
	})
}

// settingsWorkspacePage 渲染「工作区」：当前工作区信息与导入导出两个分组。
func (a *App) settingsWorkspacePage(c *ui.Context) {
	settingsPageHeader(c, "工作区", "当前工作区的位置、内容概览与导入导出。")
	settingsCard(c, "当前工作区", "当前打开的工作区目录与内容统计。", func() {
		settingsInfoRow(c, "路径", a.ws.Dir, true)
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			settingsStat(c, fmt.Sprintf("%d", len(a.ws.Collections)), "集合")
			settingsStat(c, fmt.Sprintf("%d", countRequestsIn(a.ws.Collections)), "请求")
			settingsStat(c, fmt.Sprintf("%d", len(a.ws.Environments)), "环境")
		})
	})
	settingsCard(c, "导入 / 导出", "把集合、环境、变量或请求数据导入当前工作区，或导出为文件。", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "导入集合 / 环境 / 变量…").FontSize(12).Clicked() {
				a.openImportDialog()
			}
			if ui.Button(c, "导出…").FontSize(12).Clicked() {
				a.openExportDialog()
			}
		})
		settingsHint(c, "导入支持 EasyPostman / Postman 集合、环境、变量与 HAR、cURL，可直接选文件；导出支持集合、环境变量、全局变量与 cURL，可选任意保存位置。")
	})
}

// settingsHistoryPage 渲染「历史记录」：上限控件 + 存储信息。
func (a *App) settingsHistoryPage(c *ui.Context) {
	settingsPageHeader(c, "历史记录", "每次发送请求都会记入历史，可在左侧「历史」里查看与重放。")
	settingsCard(c, "记录上限", "控制本地保留的历史记录条数；超出上限时按时间裁剪最旧记录。", func() {
		settingsFieldRow(c, "历史记录上限", func() {
			if ui.Select(c.Key("set-history-cap"), &a.draft.historyCap, historyCapOptions).
				Label("历史上限").Width(240).Changed() {
				// 立即生效：下一次 Append 就按新上限裁剪。
				a.applyHistoryCap()
			}
		})
		settingsHint(c, "修改后立即生效，并随 history.json 保存。")
		if a.hstore != nil {
			settingsInfoRow(c, "存储文件", a.hstore.Path(), false)
			settingsInfoRow(c, "当前条数", fmt.Sprintf("%d 条", a.hstore.Len()), false)
		}
	})
}

// settingsVersionPage 渲染「版本信息」：应用信息卡片 + 软件更新区域。
func (a *App) settingsVersionPage(c *ui.Context) {
	settingsPageHeader(c, "版本信息", "查看应用版本、作者与项目信息，并检查软件更新。")
	settingsCard(c, "应用信息", "版本、作者、项目地址与开源信息。", func() {
		rows := [][2]string{
			{"版本", appmeta.BuildVersion()},
			{"作者", appmeta.Author},
			{"邮箱", appmeta.Email},
			{"项目地址", appmeta.GitHub},
			{"原版项目", appmeta.OriginalProject},
			{"赞助支持", appmeta.Sponsor},
			{"开源协议", appmeta.License},
			{"运行时", "Go + mygo 原生界面"},
			{"工作区格式", "与原版 EasyPostman 1:1 兼容"},
		}
		for _, kv := range rows {
			settingsInfoRow(c, kv[0], kv[1], true)
		}
	})
	// 更新区域自带「软件更新」标题与「检查更新」按钮，这里只提供统一卡片容器。
	settingsCard(c, "", "", func() {
		a.updateSection(c)
	})
}
