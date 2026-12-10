package view

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
)

// settingsDraft 是「设置」弹窗里的草稿：改它不立即生效，点「应用 / 保存」才写回 App。
type settingsDraft struct {
	dark       bool
	railLabels bool
	layoutSide bool
	historyCap string
}

// settingsDialog 参照原版：左侧分类导航 + 右侧分组设置 + 底部「取消 / 应用 / 保存」。
func (a *App) settingsDialog(c *ui.Context) {
	t := c.Theme()
	if !a.settingsOpen {
		return
	}
	if !a.settingsDraftInited {
		capOpt := capLabel(history.DefaultCap)
		if a.hstore != nil {
			capOpt = capLabel(a.hstore.Cap())
		}
		a.draft = settingsDraft{
			dark: a.darkMode, railLabels: a.railLabels, layoutSide: a.layoutSide,
			historyCap: capOpt,
		}
		a.settingsDraftInited = true
	}
	if a.settingsSection == "" {
		a.settingsSection = "通用设置"
	}

	// 用 DialogBase 直接拿面板：Modal 默认带 20 DIP 内边距，会在暗色底上留一圈"黑框"，
	// 也没法给面板单独描边提升与主窗口的区分度。
	ui.DialogBase(c, &a.settingsOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(760).Height(520).Background(t.Surface).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				// 标题栏
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "设置").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭设置", 24, 13) {
						a.settingsOpen = false
						a.settingsDraftInited = false
					}
				})

				ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
					a.settingsNav(c)
					ui.Column(c).Width(1).FillHeight().Background(t.Border)
					a.settingsBody(c)
				})

				// 底部按钮
				ui.Row(c).Height(56).Padding(0, 16).Gap(10).AlignItems(ui.Center).
					Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						if ui.Button(c, "取消").FontSize(12).Clicked() {
							a.settingsOpen = false
							a.settingsDraftInited = false
						}
						if ui.Button(c, "应用").FontSize(12).Clicked() {
							a.applySettingsDraft()
						}
						if ui.PrimaryButton(c, "保存").FontSize(12).Clicked() {
							a.applySettingsDraft()
							a.settingsOpen = false
							a.settingsDraftInited = false
						}
					})
			})
	})
}

// settingsNav 是左侧分类导航：搜索框 + 分组标题 + 条目。
func (a *App) settingsNav(c *ui.Context) {
	t := c.Theme()
	groups := []struct {
		title string
		items []string
	}{
		{"外观", []string{"通用设置", "导航与布局"}},
		{"请求", []string{"请求设置", "快捷键"}},
		{"数据", []string{"工作区", "历史记录"}},
		{"关于", []string{"版本信息"}},
	}

	ui.Column(c).Width(230).FillHeight().Gap(10).Padding(10, 12).
		Background(t.Background).Children(func() {
		ui.SearchField(c, &a.settingsQuery).Label("搜索设置").Placeholder("搜索设置")
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, g := range groups {
					g := g
					shown := 0
					for _, item := range g.items {
						if a.settingsQuery == "" || strings.Contains(item, a.settingsQuery) {
							shown++
						}
					}
					if shown == 0 {
						continue
					}
					ui.Text(c, g.title).FontSize(10).TextColor(t.TextMuted).Padding(6, 8)
					for _, item := range g.items {
						item := item
						if a.settingsQuery != "" && !strings.Contains(item, a.settingsQuery) {
							continue
						}
						row := ui.Row(c).Height(32).Padding(0, 10).Radius(6).
							AlignItems(ui.Center).Label("设置项:" + item)
						if a.settingsSection == item {
							row.Background(selectionTint(t))
						}
						row.Children(func() {
							ui.Text(c, item).FontSize(12)
						})
						if row.Hovered() && a.settingsSection != item {
							row.Background(t.SurfaceHover)
						}
						if row.Clicked() {
							a.settingsSection = item
						}
					}
				}
			})
		})
	})
}

// settingsBody 是右侧内容区，按左侧选中的分类渲染。
func (a *App) settingsBody(c *ui.Context) {
	t := c.Theme()
	// Scroll 负责滚动；Justify(Start) 抵消它默认把短内容垂直居中的行为，标题才会贴顶。
	ui.Scroll(c).Grow(1).FillHeight().Justify(ui.Start).Padding(18, 20).
		Label("设置正文").Children(func() {
		ui.Column(c).Justify(ui.Start).AlignItems(ui.Stretch).Gap(18).
			Label("设置内容").Children(func() {
			switch a.settingsSection {
			case "导航与布局":
				ui.Text(c, "导航与布局").FontSize(13).Bold()
				ui.Column(c).Gap(12).Children(func() {
					ui.Checkbox(c, &a.draft.railLabels, "显示左侧导航文字")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "请求/响应排列").FontSize(12).Width(160)
						layout := "上下"
						if a.draft.layoutSide {
							layout = "左右"
						}
						if ui.Select(c.Key("set-layout"), &layout, []string{"上下", "左右"}).Width(240).Changed() {
							a.draft.layoutSide = layout == "左右"
						}
					})
				})
			case "请求设置":
				ui.Text(c, "请求设置").FontSize(13).Bold()
				ui.Text(c, "跟随重定向、校验 TLS、超时与代理都在「请求设置」页签里按请求配置。").
					FontSize(11).TextColor(t.TextMuted)
			case "快捷键":
				ui.Text(c, "快捷键").FontSize(13).Bold()
				ui.Column(c).Gap(8).Children(func() {
					for _, kv := range [][2]string{
						{"重命名", "回车或点击别处提交"},
						{"关闭标签", "鼠标中键 / 标签上的 ×"},
						{"调整控制台高度", "拖动控制台上边缘"},
					} {
						kv := kv
						ui.Row(c).Gap(12).Children(func() {
							ui.Text(c, kv[0]).FontSize(11).Width(140).TextColor(t.TextMuted)
							ui.Text(c, kv[1]).FontSize(11)
						})
					}
				})
			case "工作区":
				ui.Text(c, "工作区").FontSize(13).Bold()
				ui.Column(c).Gap(8).Children(func() {
					ui.Text(c, "路径").FontSize(10).TextColor(t.TextMuted)
					ui.Text(c, a.ws.Dir).FontSize(12).SingleLine()
					ui.Text(c, fmt.Sprintf("%d 个集合 · %d 个请求 · %d 个环境",
						len(a.ws.Collections), countRequestsIn(a.ws.Collections), len(a.ws.Environments))).
						FontSize(11).TextColor(t.TextMuted)
				})
			case "历史记录":
				ui.Text(c, "历史记录").FontSize(13).Bold()
				ui.Text(c, "每次发送请求都会记入历史，可在左侧「历史」里查看与重放。").
					FontSize(11).TextColor(t.TextMuted)
				ui.Column(c).Gap(8).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "历史记录上限").FontSize(12).Width(160)
						if ui.Select(c.Key("set-history-cap"), &a.draft.historyCap, historyCapOptions).
							Label("历史上限").Width(240).Changed() {
							// 立即生效：下一次 Append 就按新上限裁剪。
							a.applyHistoryCap()
						}
					})
					ui.Text(c, "超出上限时按时间裁剪最旧记录；修改后立即生效，并随 history.json 保存。").
						FontSize(10).TextColor(t.TextMuted)
					if a.hstore != nil {
						ui.Text(c, fmt.Sprintf("%s · 当前 %d 条",
							a.hstore.Path(), a.hstore.Len())).
							FontSize(10).TextColor(t.TextMuted).SingleLine()
					}
				})
			case "版本信息":
				ui.Text(c, "版本信息").FontSize(13).Bold()
				ui.Column(c).Gap(10).Children(func() {
					for _, kv := range [][2]string{
						{"版本", "0.1.0-go"},
						{"运行时", "Go + mygo 原生界面"},
						{"工作区格式", "与原版 EasyPostman 1:1 兼容"},
					} {
						kv := kv
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, kv[0]).FontSize(10).TextColor(t.TextMuted)
							ui.Text(c, kv[1]).FontSize(12).SingleLine()
						})
					}
				})
			default:
				ui.Text(c, "通用设置").FontSize(13).Bold().Label("分区标题")
				ui.Column(c).Gap(12).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "主题").FontSize(12).Width(160)
						theme := "浅色"
						if a.draft.dark {
							theme = "深色"
						}
						if ui.Select(c.Key("set-theme"), &theme, []string{"浅色", "深色"}).Width(240).Changed() {
							a.draft.dark = theme == "深色"
						}
					})
					ui.Checkbox(c, &a.draft.railLabels, "显示左侧导航文字")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "请求/响应排列").FontSize(12).Width(160)
						layout := "上下"
						if a.draft.layoutSide {
							layout = "左右"
						}
						if ui.Select(c.Key("set-layout"), &layout, []string{"上下", "左右"}).Width(240).Changed() {
							a.draft.layoutSide = layout == "左右"
						}
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "默认环境").FontSize(12).Width(160)
						if ui.Select(c.Key("set-env"), &a.envName, a.envNames).Width(240).Changed() {
							a.applyEnvironment()
						}
					})
					ui.Checkbox(c, &a.consoleOpen, "启动后显示控制台")
					ui.Text(c, "这些设置立即作用于界面；关闭应用后不会保留（未接入持久化文件）。").
						FontSize(10).TextColor(t.TextMuted)
				})
			}
		})
	})
}

// applySettingsDraft 把草稿写回界面状态。
func (a *App) applySettingsDraft() {
	a.railLabels = a.draft.railLabels
	a.layoutSide = a.draft.layoutSide
	a.applyHistoryCap()
	if a.draft.dark != a.darkMode {
		a.toggleTheme()
	}
}

// cookiesDialog 参照原版：搜索 + 工具栏 + 居中空态 / Cookie 列表。
func (a *App) cookiesDialog(c *ui.Context) {
	t := c.Theme()
	if !a.cookiesOpen {
		return
	}
	cookies := a.currentCookies()
	matched := make([]CookieView, 0, len(cookies))
	for _, ck := range cookies {
		q := a.cookiesQuery
		if q == "" || strings.Contains(ck.Name, q) || strings.Contains(ck.Value, q) || strings.Contains(ck.Domain, q) {
			matched = append(matched, ck)
		}
	}

	ui.DialogBase(c, &a.cookiesOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(720).Height(440).Background(t.Surface).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "Cookie 管理器").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭 Cookie", 24, 13) {
						a.cookiesOpen = false
					}
				})

				ui.Row(c).Height(44).Padding(0, 14).Gap(10).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.SearchField(c, &a.cookiesQuery).Label("搜索 Cookie").
						Placeholder("搜索 Cookie（名称/值/域名）").Width(320)
					ui.Spacer(c)
					if plainIconButton(c, iconRefresh, "刷新", 26, 15) {
						a.cookiesRefresh++
					}
					if plainIconButton(c, iconCopy, "复制全部", 26, 15) {
						c.WriteClipboard(a.cookiesAsHeader(cookies))
					}
					if plainIconButton(c, iconTrash, "清空筛选", 26, 15) {
						a.cookiesQuery = ""
					}
				})

				if len(matched) == 0 {
					ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Icon(c, iconCookie).Size(64, 64).TextColor(t.TextMuted)
						ui.Text(c, "暂无 Cookie").FontSize(13).Bold().TextColor(t.TextMuted)
						ui.Text(c, "发送请求后，服务器返回的 Cookie 将自动显示在这里").
							FontSize(11).TextColor(t.TextMuted)
					})
					return
				}

				ui.Scroll(c).Grow(1).Padding(10, 16).Children(func() {
					ui.Column(c).Gap(6).Children(func() {
						for _, ck := range matched {
							ck := ck
							ui.Row(c).Height(34).Padding(0, 10).Radius(6).Gap(12).
								AlignItems(ui.Center).Background(t.Surface).Children(func() {
								ui.Text(c, ck.Name).FontSize(12).Width(160).SingleLine()
								ui.Text(c, ck.Value).FontSize(12).Grow(1).SingleLine()
								ui.Text(c, ck.Domain).FontSize(11).TextColor(t.TextMuted).Width(180).SingleLine()
							})
						}
					})
				})
			})
	})
}

// currentCookies 取出最近一次响应的 Cookie。
func (a *App) currentCookies() []CookieView {
	tab := a.Cur()
	if tab == nil || tab.Resp == nil {
		return nil
	}
	out := make([]CookieView, 0, len(tab.Resp.Cookies))
	for _, ck := range tab.Resp.Cookies {
		out = append(out, CookieView{Name: ck.Name, Value: ck.Value, Domain: ck.Domain, Path: ck.Path})
	}
	return out
}

// cookiesAsHeader 把 Cookie 拼成请求头形式，便于复制。
func (a *App) cookiesAsHeader(cookies []CookieView) string {
	parts := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	return strings.Join(parts, "; ")
}

// CookieView 是弹窗展示用的 Cookie 视图。
type CookieView struct {
	Name, Value, Domain, Path string
}
