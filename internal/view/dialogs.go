package view

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
	"easy-postman-go/internal/history"
)

// settingsDraft 是「设置」弹窗里的草稿：改它不立即生效，点「应用 / 保存」才写回 App。
type settingsDraft struct {
	dark       bool
	railLabels bool
	layoutSide bool
	historyCap string
	// 字体草稿：uiFont「系统默认」或字体名；editorFont「自动选择…」或字体名；editorSize 10..24 字符串。
	uiFont     string
	editorFont string
	editorSize string
	// 启动时是否恢复上次打开的标签（默认开）。
	restoreTabs bool
	// 全局请求设置草稿（标签未单独配置时使用）。
	reqFollowRedirects bool
	reqVerifyTLS       bool
	reqTimeoutSec      string
	reqProxy           string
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
		uiFont := a.uiFont
		if uiFont == "" {
			uiFont = "系统默认"
		}
		editorFont := a.editorFont
		if editorFont == "" {
			editorFont = "自动选择（JetBrains Mono）"
		}
		editorSize := a.editorSize
		if editorSize <= 0 {
			editorSize = 13
		}
		reqTimeout := a.reqTimeoutSec
		if reqTimeout <= 0 {
			reqTimeout = 30
		}
		a.draft = settingsDraft{
			dark: a.darkMode, railLabels: a.railLabels, layoutSide: a.layoutSide,
			historyCap: capOpt, uiFont: uiFont, editorFont: editorFont,
			editorSize: strconv.Itoa(int(editorSize)), restoreTabs: a.restoreTabs,
			reqFollowRedirects: a.reqFollowRedirects, reqVerifyTLS: a.reqVerifyTLS,
			reqTimeoutSec: strconv.Itoa(reqTimeout), reqProxy: a.reqProxy,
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
		// 原「导航与布局」分区与通用设置内容重复，已合并进通用设置。
		{"外观", []string{"通用设置"}},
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
							a.shortcutCapture = ""
							if item == "版本信息" {
								a.checkForUpdates(false)
							}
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
			case "请求设置":
				ui.Text(c, "请求设置").FontSize(13).Bold()
				ui.Text(c, "全局生效：单个请求标签没有单独设置（默认跟随全局）时使用这里的配置。").
					FontSize(11).TextColor(t.TextMuted)
				ui.Column(c).Gap(12).Children(func() {
					ui.Checkbox(c, &a.draft.reqFollowRedirects, "跟随重定向")
					ui.Checkbox(c, &a.draft.reqVerifyTLS, "校验 TLS 证书")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "超时（秒）").FontSize(12).Width(160)
						ui.TextInput(c.Key("set-req-timeout"), &a.draft.reqTimeoutSec).
							Width(120).FontSize(12).Label("全局请求超时")
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "代理").FontSize(12).Width(160)
						ui.TextInput(c.Key("set-req-proxy"), &a.draft.reqProxy).
							FontSize(12).Grow(1).Placeholder("http://127.0.0.1:7890")
					})
					ui.Text(c, "在请求标签的「设置」页签里，取消勾选「使用全局请求设置」后可为单个请求单独覆盖；超过 600 秒按 600 秒处理。").
						FontSize(10).TextColor(t.TextMuted)
				})
			case "快捷键":
				a.shortcutSettingsSection(c)
			case "工作区":
				ui.Text(c, "工作区").FontSize(13).Bold()
				ui.Column(c).Gap(8).Children(func() {
					ui.Text(c, "路径").FontSize(10).TextColor(t.TextMuted)
					ui.Text(c, a.ws.Dir).FontSize(12).SingleLine()
					ui.Text(c, fmt.Sprintf("%d 个集合 · %d 个请求 · %d 个环境",
						len(a.ws.Collections), countRequestsIn(a.ws.Collections), len(a.ws.Environments))).
						FontSize(11).TextColor(t.TextMuted)
					ui.Divider(c)
					ui.Text(c, "导入 / 导出").FontSize(10).TextColor(t.TextMuted)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Button(c, "导入集合 / 环境…").FontSize(12).Clicked() {
							a.openImportDialog()
						}
						if ui.Button(c, "导出…").FontSize(12).Clicked() {
							a.openExportDialog()
						}
					})
					ui.Text(c, "导入支持 EasyPostman / Postman 集合与环境、HAR、cURL，可直接选文件；导出可选任意保存位置。").
						FontSize(10).TextColor(t.TextMuted)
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
						kv := kv
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, kv[0]).FontSize(10).TextColor(t.TextMuted)
							ui.Text(c, kv[1]).FontSize(12).Selectable().SingleLine()
						})
					}
					ui.Divider(c)
					a.updateSection(c)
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
					a.fontSettings(c)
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
					ui.Checkbox(c, &a.draft.restoreTabs, "启动时恢复上次打开的标签")
					ui.Text(c, "这些设置立即作用于界面并自动保存（.easypostman/settings.json），重启后保留。").
						FontSize(10).TextColor(t.TextMuted)
				})
			}
		})
	})
}

// fontSettings 渲染界面字体 / 编辑器字体 / 编辑器字号与预览（对齐 Java 原版的分组）。
// 界面字号（全局字号缩放）本期未做：200 处 FontSize 硬编码且行高固定，需单独做字号 × 行高联动。
func (a *App) fontSettings(c *ui.Context) {
	t := c.Theme()
	uiFamilies := append([]string{"系统默认"}, fontFamilyNames(false)...)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "界面字体").FontSize(12).Width(160)
		ui.Select(c.Key("set-ui-font"), &a.draft.uiFont, uiFamilies).Width(240)
	})
	preview := ui.Text(c, "字体预览: ABCabc123 汉字 : => ｜").FontSize(12)
	if f := a.draft.uiFont; f != "" && f != "系统默认" {
		preview.Font(f)
	}
	ui.Text(c, "系统默认字体沿用平台字体回退，最适合中文和 emoji。").FontSize(10).TextColor(t.TextMuted)
	ui.Divider(c)

	ui.Text(c, "编辑器字体").FontSize(12).Bold()
	editorFamilies := append([]string{"自动选择（JetBrains Mono）"}, fontFamilyNames(true)...)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "编辑器主体字体").FontSize(12).Width(160)
		ui.Select(c.Key("set-editor-font"), &a.draft.editorFont, editorFamilies).Width(240)
	})
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "编辑器字号").FontSize(12).Width(160)
		ui.Select(c.Key("set-editor-size"), &a.draft.editorSize,
			[]string{"10", "11", "12", "13", "14", "15", "16", "18", "20", "22", "24"}).Width(240)
	})
	ep := ui.Text(c, "编辑器预览: ABCabc123 {} [] 汉字 -> pm.test").
		FontSize(parseEditorSize(a.draft.editorSize))
	if f := a.draft.editorFont; f != "" && !strings.HasPrefix(f, "自动选择") {
		ep.Font(f)
	}
	ui.Text(c, "缺字回退由系统字体自动处理；改动后下次打开编辑器生效。").FontSize(10).TextColor(t.TextMuted)
}

// safeFontFamilies 列出系统字体族；无窗口（测试）或受限环境下 mygo 可能 panic，回退空列表。
func safeFontFamilies() (out []ui.FontFamily) {
	defer func() { _ = recover() }()
	return ui.FontFamilies()
}

// fontFamilyNames 返回可选字体名；onlyMono=true 只取等宽字体（供编辑器用）。
func fontFamilyNames(onlyMono bool) []string {
	var out []string
	for _, f := range safeFontFamilies() {
		if f.Name == "" || (onlyMono && !f.Monospaced) {
			continue
		}
		out = append(out, f.Name)
	}
	return out
}

// parseEditorSize 解析编辑器字号，夹紧到 10..24（非法值回退 13）。
func parseEditorSize(s string) float32 {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 13
	}
	if n < 10 {
		n = 10
	}
	if n > 24 {
		n = 24
	}
	return float32(n)
}

// applySettingsDraft 把草稿写回界面状态。
func (a *App) applySettingsDraft() {
	a.railLabels = a.draft.railLabels
	a.layoutSide = a.draft.layoutSide
	a.applyHistoryCap()
	if a.draft.dark != a.darkMode {
		a.toggleTheme()
	}
	// 字体：空串表示系统默认 / 自动选择。
	a.uiFont = ""
	if f := a.draft.uiFont; f != "" && f != "系统默认" {
		a.uiFont = f
	}
	a.editorFont = ""
	if f := a.draft.editorFont; f != "" && !strings.HasPrefix(f, "自动选择") {
		a.editorFont = f
	}
	a.editorSize = parseEditorSize(a.draft.editorSize)
	a.restoreTabs = a.draft.restoreTabs
	a.reqFollowRedirects = a.draft.reqFollowRedirects
	a.reqVerifyTLS = a.draft.reqVerifyTLS
	a.reqTimeoutSec = clampInt(parseTimeoutSec(a.draft.reqTimeoutSec, 30), 1, 600)
	a.reqProxy = strings.TrimSpace(a.draft.reqProxy)
	a.invalidateEditorStates()
	a.saveSettings()
}

// cookiesDialog 挂到主视图；具体实现（可编辑管理器）见 cookiedlg.go。
func (a *App) cookiesDialog(c *ui.Context) {
	if !a.cookiesOpen {
		return
	}
	a.cookieManagerDialog(c)
}

// currentCookies 从持久化 CookieJar 读出全部未过期 Cookie（含会话 Cookie）。
func (a *App) currentCookies() []CookieView {
	if a.cookieStore == nil {
		return nil
	}
	all := a.cookieStore.All()
	out := make([]CookieView, 0, len(all))
	for _, ck := range all {
		out = append(out, CookieView{
			Name: ck.Name, Value: ck.Value, Domain: ck.Domain, Path: ck.Path,
			Expires: ck.Expires, Secure: ck.Secure, Session: ck.Session, HostOnly: ck.HostOnly,
		})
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

// CookieView 是弹窗展示用的 Cookie 视图，附带定位与编辑所需的完整信息。
type CookieView struct {
	Name, Value, Domain, Path string
	Expires                   time.Time
	Secure, Session, HostOnly bool
}
