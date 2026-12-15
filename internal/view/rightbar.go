package view

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/vars"
)

// codeSnippets 是右侧「代码片段」面板的预置内容，只包含当前脚本引擎真正支持的 API。
var codeSnippets = []struct {
	Name string
	Code string
}{
	{"断言状态码 200", "pm.test('status is 200', function () {\n    pm.response.to.have.status(200);\n});"},
	{"断言响应包含文本", "pm.test('body contains', function () {\n    pm.expect(pm.response.text()).to.include('ok');\n});"},
	{"断言 JSON 字段", "var body = pm.response.json();\npm.test('code is 0', function () {\n    pm.expect(body.code).to.eql(0);\n});"},
	{"把响应字段写入变量", "pm.environment.set('token', pm.response.json().token);"},
}

// rightRail 是最右侧的功能栏：代码片段、请求概览与请求变量。
func (a *App) rightRail(c *ui.Context) {
	t := c.Theme()
	// 固定宽度、不参与压缩：右侧面板展开时仍保持完整可见，不被中间内容挤到窗口外。
	ui.Column(c).Width(30).FillHeight().Shrink(0).Label("右侧功能栏").Gap(8).Padding(8, 0).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		item := func(ic *ui.SVG, label string, panel int) {
			active := a.rightPanel == panel
			b := ui.Button(c, "").Label(label).Width(24).Height(24).Padding(0, 0).Center()
			if active {
				b.Background(selectionTint(t))
			}
			b.Children(func() {
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				ui.Icon(c, ic).Size(14, 14).TextColor(color)
			})
			if b.Clicked() {
				if active {
					a.rightPanel = 0
				} else {
					a.rightPanel = panel
				}
			}
		}
		item(iconCode, "代码片段", 1)
		item(iconInfo, "请求概览", 2)
		item(iconVariable, "请求变量", 3)
	})
}

// rightPanelView 是右侧功能栏展开后的面板。
func (a *App) rightPanelView(c *ui.Context) {
	t := c.Theme()
	title := "代码片段"
	switch a.rightPanel {
	case 2:
		title = "请求概览"
	case 3:
		title = "请求变量"
	}
	// 固定宽度、不参与压缩：面板内容不完整时也不牺牲面板自身宽度；空间由中间内容区让出。
	ui.Column(c).Width(260).FillHeight().Shrink(0).Label("右侧功能面板").Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		// 底边线画在行内（BorderWidth），与标签栏的底边落在同一像素行；
		// 用独立 Divider 会落在下一行，交界处出现 1px 台阶。
		ui.Row(c).Height(headerRowH).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, title).FontSize(12).Bold()
			ui.Spacer(c)
			// 与设置/Cookie/导出等工作区弹窗一致：无边框图标按钮，悬停才出现浅底。
			if plainIconButton(c, iconClose, "关闭面板", 24, 13) {
				a.rightPanel = 0
			}
		})
		switch a.rightPanel {
		case 1:
			a.snippetsPanel(c)
		case 2:
			a.infoPanel(c)
		case 3:
			a.variablesPanel(c)
		}
	})
}

func (a *App) snippetsPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	ui.Scroll(c).Grow(1).Justify(ui.Start).Padding(8).Gap(6).Children(func() {
		if tab == nil {
			ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "点击插入到后置脚本").FontSize(10).TextColor(t.TextMuted)
		for _, sn := range codeSnippets {
			sn := sn
			row := ui.Row(c).Padding(6, 8).Radius(6).Background(t.Background).Gap(4)
			row.Children(func() {
				ui.Text(c, sn.Name).FontSize(11).SingleLine()
			})
			if row.Clicked() {
				// 先把编辑器里的内容同步回字段，再追加片段，避免覆盖用户已写的脚本。
				tab.Postscript = strings.TrimSpace(tab.postScriptText() + "\n" + sn.Code)
				tab.PostState = nil
				tab.Tab = 5
				tab.ScriptTab = 1
				a.dirty = true
			}
		}
	})
}

// panelHeading 是右侧面板里的小节标题。
func panelHeading(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).Bold().TextColor(c.Theme().TextMuted)
}

// panelLine 是面板里的一行文本：自动换行，悬停提示全文。
func panelLine(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).Tooltip(text)
}

// panelMuted 是面板里的次要说明文本。
func panelMuted(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).TextColor(c.Theme().TextMuted)
}

// panelKV 是一行「键：值」，值可能很长，自动换行并带悬停全文。
func panelKV(c *ui.Context, key, value string) {
	panelLine(c, key+": "+value)
}

// infoPanel 是请求概览：基本信息 + 实际请求头/查询参数/请求体/认证与 Token/Cookie。
func (a *App) infoPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	if tab == nil {
		ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted).Padding(10)
		return
	}
	req := a.inheritedRequest(tab.modelRequest())
	if req == nil {
		req = tab.modelRequest()
	}
	scope := a.activeVariables()
	resolve := func(s string) string { return vars.Resolve(s, scope) }
	follow, verify, timeoutSec, proxy := a.effectiveRequestSettings(tab)

	ui.Scroll(c).Grow(1).Justify(ui.Start).Padding(10).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			// 基本信息
			base := [][2]string{
				{"方法", tab.Method},
				{"协议", tab.Protocol},
				{"URL", a.displayURL(tab)},
				{"Cookie Jar", boolText(tab.CookieJar)},
				{"超时", fmt.Sprintf("%d 秒", timeoutSec)},
				{"跟随重定向", boolText(follow)},
				{"校验 TLS", boolText(verify)},
				{"代理", proxyText(proxy)},
			}
			ui.Column(c).Gap(4).Children(func() {
				for _, r := range base {
					r := r
					ui.Column(c).Gap(1).Children(func() {
						ui.Text(c, r[0]).FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, r[1]).FontSize(11).Tooltip(r[1])
					})
				}
			})

			// 查询参数
			var params []model.KV
			for _, kv := range req.Params {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					params = append(params, kv)
				}
			}
			panelHeading(c, fmt.Sprintf("查询参数（%d）", len(params)))
			if len(params) == 0 {
				panelMuted(c, "无")
			}
			for _, kv := range params {
				panelKV(c, resolve(kv.Key), resolve(kv.Value))
			}

			// 请求头（含集合级继承后的实际请求头）
			var headers []model.KV
			for _, kv := range req.Headers {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					headers = append(headers, kv)
				}
			}
			panelHeading(c, fmt.Sprintf("请求头（%d）", len(headers)))
			if len(headers) == 0 {
				panelMuted(c, "无")
			}
			for _, kv := range headers {
				panelKV(c, resolve(kv.Key), resolve(kv.Value))
			}

			// 请求体
			bodyTitle, bodyText := requestBodyPreview(req, resolve)
			panelHeading(c, "请求体")
			panelMuted(c, bodyTitle)
			if strings.TrimSpace(bodyText) == "" {
				panelMuted(c, "无")
			} else {
				ui.Column(c).Height(120).FillWidth().Background(t.Background).
					BorderWidth(1).BorderColor(t.Border).Radius(4).Children(func() {
					ui.Scroll(c).Grow(1).Justify(ui.Start).Padding(6).Children(func() {
						ui.Text(c, bodyText).FontSize(10).Font("monospace").Tooltip(bodyText)
					})
				})
			}

			// 认证 / Token
			panelHeading(c, "认证 / Token")
			panelAuthInfo(c, req, resolve)

			// Cookie（本次 URL 实际会携带的）
			a.panelCookieSection(c, tab)
		})
	})
}

// panelAuthInfo 展示实际生效的认证类型与凭据（变量已替换）。
func panelAuthInfo(c *ui.Context, req *model.Request, resolve func(string) string) {
	typ := strings.TrimSpace(req.AuthType)
	if typ == "" {
		typ = model.AuthTypeNone
	}
	switch strings.ToLower(typ) {
	case "bearer token", "bearer":
		panelKV(c, "类型", "Bearer Token")
		panelKV(c, "Token", resolve(req.AuthToken))
	case "basic auth", "basic":
		panelKV(c, "类型", "Basic Auth")
		panelKV(c, "用户名", resolve(req.AuthUser))
		panelKV(c, "密码", resolve(req.AuthPass))
	case "digest auth", "digest":
		panelKV(c, "类型", "Digest Auth")
		panelKV(c, "用户名", resolve(req.AuthUser))
		panelKV(c, "密码", resolve(req.AuthPass))
	case "api key":
		panelKV(c, "类型", "API Key")
		panelKV(c, "放置位置", model.NormalizePlacement(req.AuthKeyPlace))
		panelKV(c, "名称", resolve(req.AuthKeyName))
		panelKV(c, "值", resolve(req.AuthKeyValue))
	case "no auth":
		panelKV(c, "类型", "No Auth（不附加认证信息）")
	default:
		panelKV(c, "类型", typ)
	}
}

// requestBodyPreview 返回请求体摘要与用于预览的文本（变量已替换）。
func requestBodyPreview(req *model.Request, resolve func(string) string) (title, text string) {
	switch strings.ToLower(strings.TrimSpace(req.BodyType)) {
	case "", "none":
		return "类型：none", ""
	case "raw":
		body := resolve(req.Body)
		lang := strings.ToUpper(strings.TrimSpace(req.BodyLang))
		if lang == "" {
			lang = "JSON"
		}
		return fmt.Sprintf("类型：raw / %s · %d 字节", lang, len(body)), body
	case "form-data":
		var lines []string
		for _, kv := range req.FormData {
			if !kv.Enabled || strings.TrimSpace(kv.Key) == "" {
				continue
			}
			val := resolve(kv.Value)
			if strings.EqualFold(strings.TrimSpace(kv.Type), "File") {
				val = "@" + val
			}
			lines = append(lines, resolve(kv.Key)+" = "+val)
		}
		return fmt.Sprintf("类型：form-data · %d 个字段", len(lines)), strings.Join(lines, "\n")
	case "x-www-form-urlencoded":
		var lines []string
		for _, kv := range req.Urlencoded {
			if !kv.Enabled || strings.TrimSpace(kv.Key) == "" {
				continue
			}
			lines = append(lines, resolve(kv.Key)+" = "+resolve(kv.Value))
		}
		return fmt.Sprintf("类型：x-www-form-urlencoded · %d 个字段", len(lines)), strings.Join(lines, "\n")
	case "binary":
		p := resolve(req.Body)
		return "类型：binary（文件原始字节）", p
	default:
		body := resolve(req.Body)
		return "类型：" + req.BodyType, body
	}
}

// matchedRequestCookies 返回本次请求 URL 会由 Cookie Jar 自动携带的 Cookie（name=value）。
func (a *App) matchedRequestCookies(tab *OpenTab) []string {
	if tab == nil || a.cookieStore == nil {
		return nil
	}
	u, err := url.Parse(a.displayURL(tab))
	if err != nil || u.Hostname() == "" {
		return nil
	}
	list := a.cookieStore.Cookies(u)
	out := make([]string, 0, len(list))
	for _, ck := range list {
		out = append(out, ck.Name+"="+ck.Value)
	}
	return out
}

// panelCookieSection 展示本次请求会携带的 Cookie（或 Cookie Jar 关闭提示）。
func (a *App) panelCookieSection(c *ui.Context, tab *OpenTab) {
	panelHeading(c, "Cookie")
	if !tab.CookieJar {
		panelMuted(c, "Cookie Jar 已关闭（不自动携带）")
		return
	}
	lines := a.matchedRequestCookies(tab)
	if len(lines) == 0 {
		panelMuted(c, "无匹配本次 URL 的 Cookie")
		return
	}
	panelMuted(c, fmt.Sprintf("Cookie Jar 开启 · 匹配 %d 条", len(lines)))
	for _, line := range lines {
		panelLine(c, line)
	}
}

// variablesPanel 是「请求变量」面板：本次请求引用的变量及来源、局部/环境/全局变量和 Cookie。
func (a *App) variablesPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	if tab == nil {
		ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted).Padding(10)
		return
	}
	ui.Scroll(c).Grow(1).Justify(ui.Start).Padding(10).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			// 1) 本次请求实际引用到的 {{变量}}
			names := requestVarNames(tab)
			panelHeading(c, fmt.Sprintf("引用的变量（%d）", len(names)))
			if len(names) == 0 {
				panelMuted(c, "本请求没有使用 {{变量}}")
			}
			for _, name := range names {
				if vars.IsDynamic(name) {
					panelLine(c, name+" · 动态变量（发送时生成）")
					continue
				}
				source, value, ok := a.varSource(name)
				if !ok {
					ui.Text(c, name+" · 未定义").FontSize(10).TextColor(ui.Hex("#c98a12"))
					continue
				}
				line := fmt.Sprintf("%s = %s  [%s]", name, value, source)
				ui.Text(c, line).FontSize(10).Tooltip(line)
			}

			// 2) 局部变量（集合祖先链）
			var local map[string]string
			if tab.Req != nil {
				local = a.ws.CollectionVariables(tab.Req.ID)
			}
			panelVarsSection(c, "局部变量（集合变量）", local)

			// 3) 环境变量（当前激活环境）
			var envVars map[string]string
			if a.envName != "无环境" {
				envVars = a.ws.ActiveVariables()
			}
			panelVarsSection(c, "环境变量（"+a.envName+"）", envVars)

			// 4) 全局变量
			globals := make(map[string]string)
			for _, kv := range a.gvars {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					globals[kv.Key] = kv.Value
				}
			}
			panelVarsSection(c, "全局变量", globals)

			// 5) 本次请求会携带的 Cookie
			a.panelCookieSection(c, tab)
		})
	})
}

// panelVarsSection 列出某个来源的全部变量（按键排序）。
func panelVarsSection(c *ui.Context, title string, rows map[string]string) {
	panelHeading(c, fmt.Sprintf("%s（%d）", title, len(rows)))
	if len(rows) == 0 {
		panelMuted(c, "无")
		return
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		line := k + " = " + rows[k]
		ui.Text(c, line).FontSize(10).Tooltip(line)
	}
}

// requestVarNames 按请求字段顺序收集本次请求引用的 {{变量}} 名称（去重）。
func requestVarNames(tab *OpenTab) []string {
	texts := []string{
		tab.URL, tab.AuthToken, tab.AuthUser, tab.AuthPass,
		tab.AuthKeyName, tab.AuthKeyValue,
		tab.preScriptText(), tab.postScriptText(), tab.bodyText(),
	}
	appendRows := func(rows []model.KV) {
		for _, kv := range rows {
			if !kv.Enabled {
				continue
			}
			texts = append(texts, kv.Key, kv.Value)
		}
	}
	appendRows(tab.Params)
	appendRows(tab.Headers)
	appendRows(tab.FormData)
	appendRows(tab.Urlencoded)

	seen := make(map[string]bool)
	var out []string
	for _, s := range texts {
		for _, sp := range varSpans(s) {
			if sp.Name == "" || seen[sp.Name] {
				continue
			}
			seen[sp.Name] = true
			out = append(out, sp.Name)
		}
	}
	return out
}

func boolText(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

// countRequestsIn 统计一组节点下的请求数。
func countRequestsIn(nodes []*model.Node) int {
	total := 0
	for _, n := range nodes {
		total += countRequests(n)
	}
	return total
}
