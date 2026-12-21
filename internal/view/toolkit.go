package view

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 工具集是左侧一级菜单里的本地实用工具页。
//
// 页面只使用内存状态：输入、结果、密钥和密码都不写入工作区、设置、历史或日志。
// 所有计算在 internal/toolkit 中完成，这里只负责布局与交互。

type toolkitTool struct {
	ID          string
	Name        string
	Group       string
	Description string
	Keywords    []string
}

var toolkitGroups = []string{"JSON", "编码转换", "哈希与认证", "加解密", "令牌", "时间", "密码与随机", "正则"}

var toolkitTools = []toolkitTool{
	{ID: "json", Name: "JSON 格式化", Group: "JSON", Description: "格式化、压缩与校验 JSON；保留原始数字与键顺序。", Keywords: []string{"json", "格式化", "压缩", "校验", "美化"}},
	{ID: "base64", Name: "Base64 编解码", Group: "编码转换", Description: "文本与 Base64 互转，支持标准与 URL-safe 变体。", Keywords: []string{"base64", "b64", "编码", "解码"}},
	{ID: "url", Name: "URL 编解码", Group: "编码转换", Description: "URL 百分号编码与解码，支持组件和表单规则。", Keywords: []string{"url", "encode", "decode", "转义", "编码"}},
	{ID: "html", Name: "HTML 实体", Group: "编码转换", Description: "HTML 实体与普通字符互转。", Keywords: []string{"html", "entity", "实体", "转义"}},
	{ID: "unicode", Name: "Unicode 转义", Group: "编码转换", Description: "非 ASCII 字符与 \\uXXXX 互转，支持代理对。", Keywords: []string{"unicode", "转义", "\\u", "中文"}},
	{ID: "hash", Name: "哈希计算", Group: "哈希与认证", Description: "计算文本或文件的 MD5 / SHA-1 / SHA-256 / SHA-512 摘要。", Keywords: []string{"hash", "md5", "sha1", "sha256", "sha512", "摘要", "校验"}},
	{ID: "hmac", Name: "HMAC 计算", Group: "哈希与认证", Description: "使用密钥计算消息认证码（HMAC）。", Keywords: []string{"hmac", "签名", "认证", "sha256"}},
	{ID: "aes", Name: "AES 加解密", Group: "加解密", Description: "使用 AES-CBC / ECB / GCM 加解密文本。", Keywords: []string{"aes", "加密", "解密", "cbc", "ecb", "gcm"}},
	{ID: "jwt", Name: "JWT 解析", Group: "令牌", Description: "解析 JWT 的 Header 和 Payload；不校验签名。", Keywords: []string{"jwt", "token", "令牌", "base64url"}},
	{ID: "timestamp", Name: "时间戳转换", Group: "时间", Description: "Unix 时间戳与日期时间互转。", Keywords: []string{"time", "timestamp", "时间", "日期", "unix"}},
	{ID: "password", Name: "随机密码", Group: "密码与随机", Description: "使用密码学安全随机数生成密码。", Keywords: []string{"password", "密码", "随机", "生成"}},
	{ID: "uuid", Name: "UUID v4", Group: "密码与随机", Description: "使用密码学安全随机数生成 UUID v4。", Keywords: []string{"uuid", "guid", "随机", "标识"}},
	{ID: "regex", Name: "正则测试", Group: "正则", Description: "匹配、查看捕获组并替换文本；支持环视与反向引用。", Keywords: []string{"regex", "regexp", "正则", "匹配", "替换"}},
}

func toolkitToolByID(id string) toolkitTool {
	for _, t := range toolkitTools {
		if t.ID == id {
			return t
		}
	}
	return toolkitTools[0]
}

func toolkitHasTool(id string) bool {
	for _, t := range toolkitTools {
		if t.ID == id {
			return true
		}
	}
	return false
}

func toolkitMatches(tool toolkitTool, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(tool.Name), q) ||
		strings.Contains(strings.ToLower(tool.Group), q) ||
		strings.Contains(strings.ToLower(tool.ID), q) {
		return true
	}
	for _, kw := range tool.Keywords {
		if strings.Contains(strings.ToLower(kw), q) {
			return true
		}
	}
	return false
}

// toolkitVisibleTools 返回按分类顺序排列的搜索结果，供侧栏和测试使用。
func toolkitVisibleTools(query string) []toolkitTool {
	var out []toolkitTool
	for _, group := range toolkitGroups {
		for _, tool := range toolkitTools {
			if tool.Group == group && toolkitMatches(tool, query) {
				out = append(out, tool)
			}
		}
	}
	return out
}

type toolIO struct {
	Input  string
	Output string
	Err    string
	Note   string
}

func (s *toolIO) succeed(output string) {
	s.Output, s.Err, s.Note = output, "", ""
}

func (s *toolIO) fail(err error) {
	s.Output, s.Err, s.Note = "", err.Error(), ""
}

func (s *toolIO) failText(msg string) {
	s.Output, s.Err, s.Note = "", msg, ""
}

func (s *toolIO) clear() {
	s.Input, s.Output, s.Err, s.Note = "", "", "", ""
}

func (s *toolIO) copyOutput(c *ui.Context) {
	if s.Output == "" {
		s.Err, s.Note = "没有可复制的结果", ""
		return
	}
	c.WriteClipboard(s.Output)
	s.Err, s.Note = "", "已复制到剪贴板"
}

type toolJSONState struct {
	toolIO
	Indent string
}

type toolBase64State struct {
	toolIO
	Variant string
}

type toolURLState struct {
	toolIO
	Rule string
}

type toolHTMLState struct {
	toolIO
}

type toolUnicodeState struct {
	toolIO
}

type toolHashState struct {
	toolIO
	Mode     int // 0 文本 / 1 文件
	FilePath string
}

type toolHMACState struct {
	toolIO
	Key       string
	Algorithm string
	Encoding  string
}

type toolAESState struct {
	toolIO
	Mode     string
	Encoding string
	Key      string
	IV       string
}

type toolJWTState struct {
	toolIO
}

type toolTimeState struct {
	toolIO
	Mode int // 0 时间戳 → 时间 / 1 时间 → 时间戳
	Unit string
	Zone string
}

type toolPasswordState struct {
	Output           string
	Err              string
	Note             string
	Length           float64
	Upper            bool
	Lower            bool
	Digits           bool
	Symbols          bool
	ExcludeAmbiguous bool
}

type toolUUIDState struct {
	Output    string
	Err       string
	Note      string
	Generated bool
}

type toolRegexState struct {
	toolIO
	Pattern     string
	Replacement string
	Mode        int // 0 匹配 / 1 替换
	IgnoreCase  bool
	Multiline   bool
	Singleline  bool
	All         bool
	Summary     string
}

type toolkitState struct {
	Sel   string
	Query string
	ListW float32
	// SplitPct 是工具输入 / 输出上下分栏中上栏占的百分比；40-60 之间更好用。
	SplitPct float32
	// outLabel/outText 记录当前输出框上次渲染的内容；内容变化时把只读输出
	// 滚动到顶部，避免自动显示到结果末尾。不参与持久化。
	outLabel string
	outText  string

	JSON     toolJSONState
	Base64   toolBase64State
	URL      toolURLState
	HTML     toolHTMLState
	Unicode  toolUnicodeState
	Hash     toolHashState
	HMAC     toolHMACState
	AES      toolAESState
	JWT      toolJWTState
	Time     toolTimeState
	Password toolPasswordState
	UUID     toolUUIDState
	Regex    toolRegexState
}

func newToolkitState() toolkitState {
	return toolkitState{
		Sel:      "json",
		ListW:    200,
		SplitPct: 45,
		JSON:     toolJSONState{Indent: "2 个空格"},
		Base64:   toolBase64State{Variant: "标准 Base64"},
		URL:      toolURLState{Rule: "组件（空格 → %20）"},
		HMAC:     toolHMACState{Algorithm: "SHA-256", Encoding: "Hex"},
		AES:      toolAESState{Mode: "AES-CBC", Encoding: "Base64"},
		Time:     toolTimeState{Unit: "自动识别", Zone: "本地时区"},
		Password: toolPasswordState{
			Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true, ExcludeAmbiguous: true,
		},
		Regex: toolRegexState{All: true},
	}
}

// ensureToolkitDefaults 给通过非 New 路径构造的 App（以及未来新增字段）补默认值。
func (a *App) ensureToolkitDefaults() {
	if !toolkitHasTool(a.tools.Sel) {
		a.tools.Sel = "json"
	}
	if a.tools.ListW == 0 {
		a.tools.ListW = 200
	}
	if a.tools.SplitPct == 0 {
		a.tools.SplitPct = 45
	}
	if a.tools.JSON.Indent == "" {
		a.tools.JSON.Indent = "2 个空格"
	}
	if a.tools.Base64.Variant == "" {
		a.tools.Base64.Variant = "标准 Base64"
	}
	if a.tools.URL.Rule == "" {
		a.tools.URL.Rule = "组件（空格 → %20）"
	}
	if a.tools.HMAC.Algorithm == "" {
		a.tools.HMAC.Algorithm = "SHA-256"
	}
	if a.tools.HMAC.Encoding == "" {
		a.tools.HMAC.Encoding = "Hex"
	}
	if a.tools.AES.Mode == "" {
		a.tools.AES.Mode = "AES-CBC"
	}
	if a.tools.AES.Encoding == "" {
		a.tools.AES.Encoding = "Base64"
	}
	if a.tools.Time.Unit == "" {
		a.tools.Time.Unit = "自动识别"
	}
	if a.tools.Time.Zone == "" {
		a.tools.Time.Zone = "本地时区"
	}
	if a.tools.Password.Length == 0 {
		a.tools.Password = toolPasswordState{
			Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true, ExcludeAmbiguous: true,
		}
	}
}

// openToolFile 用系统文件对话框选择哈希目标文件；写成变量便于测试替换。
var openToolFile = func(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "所有文件", Extensions: []string{"*"}}},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func (a *App) toolkitPage(c *ui.Context) {
	a.ensureToolkitDefaults()
	t := c.Theme()
	ui.Row(c).Fill().MinHeight(0).MinWidth(0).Background(t.Background).Children(func() {
		ui.Split(c, &a.tools.ListW, func() {
			a.toolkitSidebar(c)
		}, func() {
			a.toolkitWorkspace(c)
		}).SplitLimits(ui.SplitLimits{FirstMin: 160, FirstMax: 280}).
			Fill().MinHeight(0).Label("工具集分栏")
	})
}

func (a *App) toolkitSidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillHeight().MinHeight(0).Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(14, 12, 10, 12).Gap(10).Children(func() {
			ui.Text(c, "工具集").FontSize(14).Bold()
			ui.SearchField(c, &a.tools.Query).Label("工具搜索").
				Placeholder("搜索工具…").FillWidth()
		})
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(6, 10).Gap(2).Children(func() {
				visible := 0
				for _, group := range toolkitGroups {
					groupCount := 0
					for _, tool := range toolkitTools {
						if tool.Group == group && toolkitMatches(tool, a.tools.Query) {
							groupCount++
						}
					}
					if groupCount == 0 {
						continue
					}
					visible += groupCount
					ui.Text(c, group).FontSize(10).Bold().TextColor(t.TextMuted).
						Padding(10, 4, 3, 4).Label("工具分组:" + group)
					for _, tool := range toolkitTools {
						if tool.Group != group || !toolkitMatches(tool, a.tools.Query) {
							continue
						}
						tool := tool
						active := a.tools.Sel == tool.ID
						row := ui.Row(c).Height(31).Padding(0, 10).Radius(7).Gap(8).
							AlignItems(ui.Center).Label("工具项:" + tool.Name)
						if active {
							row.Background(selectionTint(t))
						} else if row.Hovered() {
							row.Background(t.SurfaceHover)
						}
						row.Children(func() {
							ui.Text(c, tool.Name).FontSize(12).
								TextColor(t.Text).SingleLine()
						})
						if row.Clicked() {
							a.tools.Sel = tool.ID
						}
					}
				}
				if visible == 0 {
					ui.Text(c, "没有匹配的工具").FontSize(11).TextColor(t.TextMuted).Padding(10)
				}
			})
		})
		ui.Divider(c)
		ui.Column(c).Padding(10, 12).Gap(3).Children(func() {
			ui.Text(c, "仅在本机处理").FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, "输入与结果不保存、不上传").FontSize(10).TextColor(t.TextMuted).SingleLine()
		})
	})
}

func (a *App) toolkitWorkspace(c *ui.Context) {
	t := c.Theme()
	tool := toolkitToolByID(a.tools.Sel)
	ui.Column(c).Grow(1).FillHeight().MinHeight(0).MinWidth(0).Children(func() {
		ui.Column(c).FillWidth().Padding(14, 18, 10, 18).Gap(3).Children(func() {
			ui.Text(c, tool.Name).FontSize(16).Bold().Label("工具标题")
			ui.Text(c, tool.Description).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).MinHeight(0).MinWidth(0).Padding(14, 18).Gap(12).Children(func() {
			a.toolkitToolView(c, tool.ID)
		})
	})
}

func (a *App) toolkitToolView(c *ui.Context, id string) {
	switch id {
	case "json":
		a.toolkitJSONView(c)
	case "base64":
		a.toolkitBase64View(c)
	case "url":
		a.toolkitURLView(c)
	case "html":
		a.toolkitHTMLView(c)
	case "unicode":
		a.toolkitUnicodeView(c)
	case "hash":
		a.toolkitHashView(c)
	case "hmac":
		a.toolkitHMACView(c)
	case "aes":
		a.toolkitAESView(c)
	case "jwt":
		a.toolkitJWTView(c)
	case "timestamp":
		a.toolkitTimeView(c)
	case "password":
		a.toolkitPasswordView(c)
	case "uuid":
		a.toolkitUUIDView(c)
	case "regex":
		a.toolkitRegexView(c)
	}
}

func toolkitToolbar(c *ui.Context, body func()) {
	ui.Row(c).FillWidth().Wrap().GapX(12).GapY(10).
		AlignItems(ui.Center).AlignContent(ui.Start).Children(body)
}

// toolkitLabeled 把「标签 + 控件」绑成一个整体，换行时不会把标签和控件拆开。
func toolkitLabeled(c *ui.Context, label string, control func()) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		control()
	})
}

// toolkitTabStrip 是工具集专用的页签条：比通用页签更高、更疏朗。
func toolkitTabStrip(c *ui.Context, selected *int, labels ...string) {
	t := c.Theme()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := *selected == i
			item := ui.Row(c).Height(36).Padding(0, 14).AlignItems(ui.Center)
			if active {
				item.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
			}
			item.Children(func() {
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				text := ui.Text(c, label).FontSize(12).TextColor(color).SingleLine()
				if active {
					text.Bold()
				}
			})
			if item.Clicked() {
				*selected = i
			}
		}
	})
}

func toolkitStatus(c *ui.Context, errText, note string) {
	t := c.Theme()
	if errText != "" {
		ui.Text(c, "错误："+errText).FontSize(11).TextColor(t.Danger).
			SingleLine().Tooltip(errText).Label("工具错误")
	}
	if note != "" {
		ui.Text(c, note).FontSize(11).TextColor(t.Accent).SingleLine()
	}
}

func toolkitHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).TextColor(c.Theme().TextMuted).
		SingleLine().Tooltip(text)
}

// toolkitTextPanel 是「标题 + 只读/可编辑文本编辑器」的通用面板。
// 外层使用 Grow(1) 以同时适配 SplitVertical 分栏和单结果区。
func (a *App) toolkitTextPanel(c *ui.Context, label, title, placeholder string, value *string,
	readOnly bool, copyLabel string, onCopy func()) ui.Element {
	t := c.Theme()
	panel := ui.Column(c).FillWidth().Grow(1).MinHeight(0).MinWidth(0).Gap(8).Label("工具面板:" + label)
	panel.Children(func() {
		ui.Row(c).Height(26).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, title).FontSize(11).Bold().TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			if onCopy != nil {
				if sizedIconButton(c, iconCopy, copyLabel, 24, 14).Clicked() {
					onCopy()
				}
			}
		})
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).Background(t.Background).
			BorderWidth(1).BorderColor(t.Border).Radius(6).Padding(6, 8).Children(func() {
			area := ui.TextAreaBase(c, value).Label(label).Font("monospace").FontSize(12).
				Fill().ReadOnly(readOnly)
			if placeholder != "" && !readOnly {
				area.Placeholder(placeholder)
			}
			if readOnly && (a.tools.outLabel != label || a.tools.outText != *value) {
				a.tools.outLabel, a.tools.outText = label, *value
				area.SetTextSelection(0, 0)
			}
		})
	})
	return panel
}

func (a *App) toolkitSplit(c *ui.Context, first, second func()) {
	ui.SplitVerticalPercent(c, &a.tools.SplitPct, first, second).
		SplitLimits(ui.SplitLimits{FirstMin: 70, SecondMin: 70}).
		Grow(1).MinHeight(0).MinWidth(0).Label("工具输入输出分割")
}

// toolkitFileRow 用于哈希工具的文件选择行。
func (a *App) toolkitFileRow(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "文件").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		ui.TextInput(c, &a.tools.Hash.FilePath).Label("哈希文件路径").
			Font("monospace").FontSize(11).Grow(1).MinWidth(0).Placeholder("选择或输入文件路径")
		if ui.Button(c, "选择文件…").FontSize(11).Label("选择哈希文件").Clicked() {
			path, err := openToolFile("选择要计算哈希的文件")
			if err != nil {
				a.tools.Hash.Err, a.tools.Hash.Note = "选择文件失败："+err.Error(), ""
			} else if path != "" {
				a.tools.Hash.FilePath = path
				a.tools.Hash.Err, a.tools.Hash.Note = "", "已选择文件，点击「计算哈希」"
			}
		}
	})
}

func (a *App) toolkitCopy(c *ui.Context, s *toolIO) {
	s.copyOutput(c)
}
