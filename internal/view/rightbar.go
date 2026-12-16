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
	Kind string
	Pre  bool
}{
	{"断言状态码 200", "pm.test('status is 200', function () {\n    pm.response.to.have.status(200);\n});", "断言", false},
	{"断言响应包含文本", "pm.test('body contains', function () {\n    pm.expect(pm.response.text()).to.include('ok');\n});", "断言", false},
	{"断言 JSON 字段", "var body = pm.response.json();\npm.test('code is 0', function () {\n    pm.expect(body.code).to.eql(0);\n});", "断言", false},
	{"把响应字段写入变量", "pm.environment.set('token', pm.response.json().token);", "变量", false},
	{"AES-CBC 加密变量（前置）", "var plain = pm.environment.get('plainText');\nvar encrypted = pm.crypto.aesCbcEncrypt(plain, pm.environment.get('aesKey'), pm.environment.get('aesIv'), 'base64');\npm.environment.set('encryptedText', encrypted);", "加密", true},
	{"AES-CBC 解密响应字段（后置）", "var body = pm.response.json();\nvar plain = pm.crypto.aesCbcDecrypt(body.data, pm.environment.get('aesKey'), pm.environment.get('aesIv'), 'base64');\npm.environment.set('decryptedData', plain);", "解密", false},
	{"AES-ECB 加密变量（前置）", "var plain = pm.environment.get('plainText');\nvar encrypted = pm.crypto.aesEcbEncrypt(plain, pm.environment.get('aesKey'), 'base64');\npm.environment.set('encryptedText', encrypted);", "加密", true},
	{"AES-ECB 解密响应字段（后置）", "var body = pm.response.json();\nvar plain = pm.crypto.aesEcbDecrypt(body.data, pm.environment.get('aesKey'), 'base64');\npm.environment.set('decryptedData', plain);", "解密", false},
	{"AES-GCM 加密变量（前置）", "var plain = pm.environment.get('plainText');\nvar encrypted = pm.crypto.aesGcmEncrypt(plain, pm.environment.get('aesKey'), pm.environment.get('aesNonce'), 'base64');\npm.environment.set('encryptedText', encrypted);", "加密", true},
	{"AES-GCM 解密响应字段（后置）", "var body = pm.response.json();\nvar plain = pm.crypto.aesGcmDecrypt(body.data, pm.environment.get('aesKey'), pm.environment.get('aesNonce'), 'base64');\npm.environment.set('decryptedData', plain);", "解密", false},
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
	icon := iconCode
	switch a.rightPanel {
	case 2:
		title = "请求概览"
		icon = iconInfo
	case 3:
		title = "请求变量"
		icon = iconVariable
	}
	// 固定宽度、不参与压缩：面板内容不完整时也不牺牲面板自身宽度；空间由中间内容区让出。
	ui.Column(c).Width(260).FillHeight().Shrink(0).Label("右侧功能面板").Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		// 底边线画在行内（BorderWidth），与标签栏的底边落在同一像素行；
		// 用独立 Divider 会落在下一行，交界处出现 1px 台阶。
		ui.Row(c).Height(headerRowH).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			// 三个面板用各自的图标 + 标题区分，标题字号比正文大一档。
			ui.Icon(c, icon).Size(14, 14).TextColor(t.Accent)
			ui.Text(c, title).FontSize(13).Bold().TextColor(t.Text)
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
	ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(10).Gap(8).Children(func() {
		if tab == nil {
			ui.Text(c, "先打开一个请求").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "点击插入到对应脚本（前置 / 后置）").FontSize(11).TextColor(t.TextMuted)
		renderGroup := func(title string, pre bool) {
			count := 0
			for _, sn := range codeSnippets {
				if sn.Pre == pre {
					count++
				}
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%s（%d）", title, count)).FontSize(11).Bold().TextColor(t.TextMuted)
				ui.Spacer(c)
			})
			for _, sn := range codeSnippets {
				if sn.Pre != pre {
					continue
				}
				sn := sn
				accent := t.Success
				switch sn.Kind {
				case "变量":
					accent = t.Accent
				case "加密":
					accent = t.Warning
				case "解密":
					accent = t.Success
				}
				row := ui.Row(c).FillWidth().Padding(8, 10).Radius(6).Background(t.Background).
					BorderWidth(1).BorderColor(t.Border).Gap(8).AlignItems(ui.Center)
				hovered := row.Hovered()
				if hovered {
					row.Background(selectionTint(t)).BorderColor(t.Accent)
				}
				row.Children(func() {
					ui.Row(c).Width(3).Height(30).Radius(2).Background(accent)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, sn.Name).FontSize(12).TextColor(t.Text).SingleLine().Grow(1)
							ui.RichText(c, panelChipSpan(sn.Kind, accent)).FontSize(10)
						})
						ui.Text(c, snippetPreview(sn.Code)).FontSize(11).Font("monospace").
							TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(sn.Code)
					})
				})
				if row.Clicked() {
					// 先把编辑器里的内容同步回字段，再追加片段，避免覆盖用户已写的脚本。
					if sn.Pre {
						tab.Prescript = strings.TrimSpace(tab.preScriptText() + "\n" + sn.Code)
						tab.PreState = nil
						tab.ScriptTab = 0
					} else {
						tab.Postscript = strings.TrimSpace(tab.postScriptText() + "\n" + sn.Code)
						tab.PostState = nil
						tab.ScriptTab = 1
					}
					tab.Tab = 5
					a.dirty = true
				}
			}
		}
		renderGroup("前置脚本", true)
		renderGroup("后置脚本", false)
	})
}

// panelTint 按主题在浅色 / 深色两套色值间选择，保证右侧面板的强调色在两种主题下都清晰。
func panelTint(t *ui.Theme, light, dark string) ui.Color {
	if t.Dark {
		return ui.Hex(dark)
	}
	return ui.Hex(light)
}

func panelPurple(t *ui.Theme) ui.Color { return panelTint(t, "#6d28d9", "#c4b5fd") }
func panelTeal(t *ui.Theme) ui.Color   { return panelTint(t, "#0f766e", "#5eead4") }

// panelBoolColor 让「是 / 否」这类开关值也有直观的视觉区分。
func panelBoolColor(v bool, t *ui.Theme) ui.Color {
	if v {
		return t.Success
	}
	return t.TextMuted
}

// panelSourceColor 让变量来源有一致的颜色：集合绿、环境蓝、全局紫、动态橙。
func panelSourceColor(t *ui.Theme, source string) ui.Color {
	switch source {
	case "集合变量":
		return t.Success
	case "环境变量":
		return t.Accent
	case "全局变量":
		return panelPurple(t)
	case "动态变量":
		return t.Warning
	default:
		return t.TextMuted
	}
}

// panelChipSpan 是面板里的小标签（断言 / 变量 / 来源），用低透明度底色和加粗文字区分类型。
func panelChipSpan(text string, color ui.Color) ui.Span {
	return ui.Span{
		Text: text, Size: 10, Weight: 600, Color: color,
		Background: ui.RGBA(color.R, color.G, color.B, 0.14), Radius: 4, PaddingX: 4, PaddingY: 1,
	}
}

// panelSection 是右侧面板的数据分区：圆角卡片 + 左侧色条 + 小节标题。
// 不同数据区用不同强调色，避免所有内容都呈现为同一片黑色小字。
func panelSection(c *ui.Context, title string, accent ui.Color, build func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(6).Padding(8, 10).Background(t.Background).
		BorderWidth(1).BorderColor(t.Border).Radius(6).Label("面板分区:" + title).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Width(3).Height(12).Radius(2).Background(accent)
			ui.Text(c, title).FontSize(12).Bold().TextColor(t.Text)
		})
		build()
	})
}

// panelField 是「标签 / 值」两列：标签小一号且弱化，值按数据含义着色并加粗一档。
func panelField(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(72).Shrink(0)
		ui.Text(c, value).FontSize(12).TextColor(color).FontWeight(500).Grow(1).Tooltip(value)
	})
}

// panelLine 是面板里的一行正文：字号 12，悬停提示全文。
func panelLine(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).TextColor(c.Theme().Text).FontWeight(500).Tooltip(text)
}

// panelMuted 是面板里的次要说明文本。
func panelMuted(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).TextColor(c.Theme().TextMuted)
}

// panelKVLine 是「键 = 值」一行：键用分区强调色加粗，值保持正文色，可自动换行。
func panelKVLine(c *ui.Context, key, value string, keyColor ui.Color) {
	t := c.Theme()
	ui.RichText(c,
		ui.Span{Text: key, Color: keyColor, Weight: 600},
		ui.Span{Text: " = ", Color: t.TextMuted},
		ui.Span{Text: value, Color: t.Text},
	).FontSize(12).FontWeight(500).Tooltip(key + " = " + value)
}

// snippetPreview 取片段第一行作为代码预览，避免只看到名称和一块同样的白底。
func snippetPreview(code string) string {
	for _, line := range strings.Split(code, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			return s
		}
	}
	return ""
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

	ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(10).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			// 基本信息：标签弱化、值按含义着色（方法 / URL / 开关）。
			panelSection(c, "基本信息", t.Accent, func() {
				panelField(c, "方法", tab.Method, methodColor(tab.Method, t))
				panelField(c, "协议", tab.Protocol, t.Text)
				panelField(c, "URL", a.displayURL(tab), t.Accent)
				panelField(c, "Cookie Jar", boolText(tab.CookieJar), panelBoolColor(tab.CookieJar, t))
				panelField(c, "超时", fmt.Sprintf("%d 秒", timeoutSec), t.Text)
				panelField(c, "跟随重定向", boolText(follow), panelBoolColor(follow, t))
				panelField(c, "校验 TLS", boolText(verify), panelBoolColor(verify, t))
				proxyColor := t.Text
				if text := proxyText(proxy); text == "无" {
					proxyColor = t.TextMuted
				}
				panelField(c, "代理", proxyText(proxy), proxyColor)
			})

			// 查询参数
			var params []model.KV
			for _, kv := range req.Params {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					params = append(params, kv)
				}
			}
			panelSection(c, fmt.Sprintf("查询参数（%d）", len(params)), panelTeal(t), func() {
				if len(params) == 0 {
					panelMuted(c, "无")
					return
				}
				for _, kv := range params {
					panelKVLine(c, resolve(kv.Key), resolve(kv.Value), panelTeal(t))
				}
			})

			// 请求头（含集合级继承后的实际请求头）
			var headers []model.KV
			for _, kv := range req.Headers {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					headers = append(headers, kv)
				}
			}
			panelSection(c, fmt.Sprintf("请求头（%d）", len(headers)), panelPurple(t), func() {
				if len(headers) == 0 {
					panelMuted(c, "无")
					return
				}
				for _, kv := range headers {
					panelKVLine(c, resolve(kv.Key), resolve(kv.Value), panelPurple(t))
				}
			})

			// 请求体
			bodyTitle, bodyText := requestBodyPreview(req, resolve)
			panelSection(c, "请求体", t.Success, func() {
				panelMuted(c, bodyTitle)
				if strings.TrimSpace(bodyText) == "" {
					panelMuted(c, "无")
					return
				}
				ui.Column(c).Height(120).FillWidth().Background(t.Surface).
					BorderWidth(1).BorderColor(t.Border).Radius(4).Children(func() {
					ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(6).Children(func() {
						ui.Text(c, bodyText).FontSize(11).Font("monospace").TextColor(t.Text).Tooltip(bodyText)
					})
				})
			})

			a.panelCryptoSection(c, req, resolve)
			a.panelScriptSection(c, req)

			// 认证 / Token
			panelSection(c, "认证 / Token", t.Warning, func() {
				panelAuthInfo(c, req, resolve)
			})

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
		panelField(c, "类型", "Bearer Token", c.Theme().Warning)
		panelField(c, "Token", resolve(req.AuthToken), c.Theme().Text)
	case "basic auth", "basic":
		panelField(c, "类型", "Basic Auth", c.Theme().Warning)
		panelField(c, "用户名", resolve(req.AuthUser), c.Theme().Text)
		panelField(c, "密码", resolve(req.AuthPass), c.Theme().Text)
	case "digest auth", "digest":
		panelField(c, "类型", "Digest Auth", c.Theme().Warning)
		panelField(c, "用户名", resolve(req.AuthUser), c.Theme().Text)
		panelField(c, "密码", resolve(req.AuthPass), c.Theme().Text)
	case "api key":
		panelField(c, "类型", "API Key", c.Theme().Warning)
		panelField(c, "放置位置", model.NormalizePlacement(req.AuthKeyPlace), c.Theme().Text)
		panelField(c, "名称", resolve(req.AuthKeyName), c.Theme().Text)
		panelField(c, "值", resolve(req.AuthKeyValue), c.Theme().Text)
	case "no auth":
		panelField(c, "类型", "No Auth（不附加认证信息）", c.Theme().TextMuted)
	default:
		panelField(c, "类型", typ, c.Theme().Text)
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

// panelCryptoSection 在请求概览里展示已保存的请求 / 响应加解密配置。
func (a *App) panelCryptoSection(c *ui.Context, req *model.Request, resolve func(string) string) {
	t := c.Theme()
	panelSection(c, "请求 / 响应加解密", panelPurple(t), func() {
		if req == nil || req.Crypto == nil {
			panelMuted(c, "未启用")
			return
		}
		cfg := req.Crypto.NormalizeCrypto()
		panelField(c, "加密请求体", boolText(cfg.EncryptRequest), panelBoolColor(cfg.EncryptRequest, t))
		panelField(c, "解密响应体", boolText(cfg.DecryptResponse), panelBoolColor(cfg.DecryptResponse, t))
		panelField(c, "算法", cfg.Mode, t.Text)
		panelField(c, "密文编码", cfg.Encoding, t.Text)

		key := strings.TrimSpace(cfg.Key)
		if key == "" {
			panelField(c, "密钥", "未配置", t.TextMuted)
		} else {
			panelField(c, "密钥", resolve(key), t.Text)
		}
		iv := strings.TrimSpace(cfg.IV)
		if iv == "" {
			panelField(c, "IV / Nonce", "无", t.TextMuted)
		} else {
			panelField(c, "IV / Nonce", resolve(iv), t.Text)
		}
	})
}

// panelScriptSection 展示合并集合继承后的前置 / 后置脚本，空脚本显示「无」。
func (a *App) panelScriptSection(c *ui.Context, req *model.Request) {
	t := c.Theme()
	panelSection(c, "脚本", t.Accent, func() {
		if req == nil {
			panelMuted(c, "无")
			return
		}
		panelScriptPreview(c, "前置脚本", req.Prescript)
		panelScriptPreview(c, "后置脚本", req.Postscript)
	})
}

func panelScriptPreview(c *ui.Context, label, source string) {
	t := c.Theme()
	source = strings.TrimSpace(source)
	if source == "" {
		panelField(c, label, "无", t.TextMuted)
		return
	}
	panelField(c, label, fmt.Sprintf("已配置（%d 字符）", len([]rune(source))), t.Text)
	ui.Column(c).Height(90).FillWidth().Background(t.Surface).
		BorderWidth(1).BorderColor(t.Border).Radius(4).Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(6).Children(func() {
			ui.Text(c, source).FontSize(11).Font("monospace").TextColor(t.Text).Tooltip(source)
		})
	})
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
	t := c.Theme()
	panelSection(c, "Cookie", panelTeal(t), func() {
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
			parts := strings.SplitN(line, "=", 2)
			if len(parts) != 2 {
				panelLine(c, line)
				continue
			}
			ui.RichText(c,
				ui.Span{Text: parts[0], Color: panelTeal(t), Weight: 600},
				ui.Span{Text: "=", Color: t.TextMuted},
				ui.Span{Text: parts[1], Color: t.Text},
			).FontSize(12).FontWeight(500).Tooltip(line)
		}
	})
}

// variablesPanel 是「请求变量」面板：本次请求引用的变量及来源、局部/环境/全局变量和 Cookie。
func (a *App) variablesPanel(c *ui.Context) {
	t := c.Theme()
	tab := a.Cur()
	if tab == nil {
		ui.Text(c, "先打开一个请求").FontSize(11).TextColor(t.TextMuted).Padding(10)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(10).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			// 1) 本次请求实际引用到的 {{变量}}
			names := requestVarNames(tab)
			panelSection(c, fmt.Sprintf("引用的变量（%d）", len(names)), t.Warning, func() {
				if len(names) == 0 {
					panelMuted(c, "本请求没有使用 {{变量}}")
					return
				}
				for _, name := range names {
					if vars.IsDynamic(name) {
						ui.RichText(c,
							ui.Span{Text: name, Color: t.Warning, Weight: 600},
							ui.Span{Text: " · ", Color: t.TextMuted},
							panelChipSpan("动态变量", t.Warning),
							ui.Span{Text: " 发送时生成", Color: t.TextMuted},
						).FontSize(12).FontWeight(500).Tooltip(name + " · 动态变量（发送时生成）")
						continue
					}
					source, value, ok := a.varSource(name)
					if !ok {
						ui.RichText(c,
							ui.Span{Text: name, Color: t.Danger, Weight: 600},
							ui.Span{Text: " · ", Color: t.TextMuted},
							ui.Span{Text: "未定义", Color: t.Danger, Weight: 600},
						).FontSize(12).FontWeight(500).Tooltip(name + " · 未定义")
						continue
					}
					col := panelSourceColor(t, source)
					ui.RichText(c,
						ui.Span{Text: name, Color: col, Weight: 600},
						ui.Span{Text: " = ", Color: t.TextMuted},
						ui.Span{Text: value, Color: t.Text},
						ui.Span{Text: " "},
						panelChipSpan(source, col),
					).FontSize(12).FontWeight(500).Tooltip(fmt.Sprintf("%s = %s  [%s]", name, value, source))
				}
			})

			// 2) 局部变量（集合祖先链）
			var local map[string]string
			if tab.Req != nil {
				local = a.ws.CollectionVariables(tab.Req.ID)
			}
			panelVarsSection(c, "局部变量（集合变量）", local, t.Success)

			// 3) 环境变量（当前激活环境）
			var envVars map[string]string
			if a.envName != "无环境" {
				envVars = a.ws.ActiveVariables()
			}
			panelVarsSection(c, "环境变量（"+a.envName+"）", envVars, t.Accent)

			// 4) 全局变量
			globals := make(map[string]string)
			for _, kv := range a.gvars {
				if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
					globals[kv.Key] = kv.Value
				}
			}
			panelVarsSection(c, "全局变量", globals, panelPurple(t))

			// 5) 本次请求会携带的 Cookie
			a.panelCookieSection(c, tab)
		})
	})
}

// panelVarsSection 列出某个来源的全部变量（按键排序）。
func panelVarsSection(c *ui.Context, title string, rows map[string]string, accent ui.Color) {
	panelSection(c, fmt.Sprintf("%s（%d）", title, len(rows)), accent, func() {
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
			panelKVLine(c, k, rows[k], accent)
		}
	})
}

// requestVarNames 按请求字段顺序收集本次请求引用的 {{变量}} 名称（去重）。
func requestVarNames(tab *OpenTab) []string {
	texts := []string{
		tab.URL, tab.AuthToken, tab.AuthUser, tab.AuthPass,
		tab.AuthKeyName, tab.AuthKeyValue,
		tab.Crypto.Key, tab.Crypto.IV,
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
