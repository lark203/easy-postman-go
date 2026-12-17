package view

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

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
	// 关闭主窗口时的行为（中文选项标签）。
	closeBehavior string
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
			closeBehavior:      closeBehaviorLabel(a.closeBehavior),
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
		panel.Width(820).Height(580).Background(dialogSurface(t)).Radius(10).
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
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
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
					ui.Text(c, g.title).FontSize(10).Bold().TextColor(t.TextMuted).Padding(8, 8)
					for _, item := range g.items {
						item := item
						if a.settingsQuery != "" && !strings.Contains(item, a.settingsQuery) {
							continue
						}
						selected := a.settingsSection == item
						row := ui.Row(c).Height(34).Padding(0, 10).Radius(6).
							AlignItems(ui.Center).Label("设置项:" + item)
						if selected {
							// 选中项：强调色底 + 左侧强调条 + 强调色粗体文字，暗色下也足够醒目。
							row.Background(selectionTint(t)).BorderWidth(0, 0, 0, 2).BorderColor(t.Accent)
						}
						row.Children(func() {
							text := ui.Text(c, item).FontSize(12)
							if selected {
								text.Bold().TextColor(t.Accent)
							}
						})
						if row.Hovered() && !selected {
							row.Background(t.SurfaceHover)
						}
						if row.Clicked() {
							a.settingsSection = item
							a.shortcutCapture = ""
						}
					}
				}
			})
		})
	})
}

// settingsBody 是右侧内容区，按左侧选中的分类渲染具体页面。
func (a *App) settingsBody(c *ui.Context) {
	// Scroll 负责滚动；Justify(Start) 抵消它默认把短内容垂直居中的行为，标题才会贴顶。
	ui.Scroll(c).Grow(1).MinHeight(0).FillHeight().Justify(ui.Start).Padding(12, 16).
		Label("设置正文").Children(func() {
		ui.Column(c).Justify(ui.Start).AlignItems(ui.Stretch).Gap(10).
			Label("设置内容").Children(func() {
			switch a.settingsSection {
			case "请求设置":
				a.settingsRequestPage(c)
			case "快捷键":
				a.shortcutSettingsSection(c)
			case "工作区":
				a.settingsWorkspacePage(c)
			case "历史记录":
				a.settingsHistoryPage(c)
			case "版本信息":
				a.settingsVersionPage(c)
			default:
				a.settingsGeneralPage(c)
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
	a.closeBehavior = closeBehaviorFromLabel(a.draft.closeBehavior)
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
