package view

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

var (
	httpMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	reqTabs     = []string{"文档", "参数", "授权", "请求头", "请求体", "脚本", "设置"}
	bodyKinds   = []string{"none", "raw", "form-data", "x-www-form-urlencoded", "binary"}
	bodyLangs   = []string{"JSON", "Text", "XML", "HTML"}
)

// requestPane：方法 / URL / 发送 / 保存 + 七个页签。
func (a *App) requestPane(c *ui.Context) {
	tab := a.Cur()
	if tab == nil {
		return
	}
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Gap(8).Padding(10, 10).AlignItems(ui.Center).Children(func() {
			if ui.Select(c, &tab.Method, httpMethods).Width(88).Changed() {
				a.dirty = true
			}
			a.urlField(c, tab)
			if tab.Sending {
				// 发送中同一按钮变为「取消」：点它中断当前请求，不再重复触发。
				if textIconButton(c, iconStop, "取消", false).Clicked() {
					a.cancelSend(tab)
					c.Invalidate()
				}
			} else if textIconButton(c, iconSend, "发送", true).Clicked() {
				a.send(tab)
				c.Invalidate()
			}
			if iconButton(c, iconSave, "保存").Clicked() {
				_ = a.SaveCurrentTab()
			}
		})
		ui.ScrollHorizontal(c).Padding(0, 10).Height(30).Children(func() {
			tabStripDots(c, &tab.Tab, reqTabDots(tab), reqTabs...)
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).Padding(10).Children(func() {
			a.requestTabBody(c, tab)
		})
	})
}

// reqTabDots 标出有数据的请求页签：请求头（任意行有非空键/值）、请求体（按 bodyType 判断）。
// 索引与 reqTabs 对应：3=请求头、4=请求体。
func reqTabDots(tab *OpenTab) []bool {
	dots := make([]bool, len(reqTabs))
	dots[3] = hasAnyRow(tab.Headers)
	dots[4] = bodyHasData(tab)
	return dots
}

// hasAnyRow 判断键值表里是否有内容（键或值非空，不要求启用）。
func hasAnyRow(rows []model.KV) bool {
	for _, kv := range rows {
		if strings.TrimSpace(kv.Key) != "" || strings.TrimSpace(kv.Value) != "" {
			return true
		}
	}
	return false
}

// bodyHasData 按请求体类型判断是否有数据：form-data / urlencoded 看对应表格，其余看 Body 文本。
func bodyHasData(tab *OpenTab) bool {
	switch strings.ToLower(tab.BodyType) {
	case "form-data":
		return hasAnyRow(tab.FormData)
	case "x-www-form-urlencoded":
		return hasAnyRow(tab.Urlencoded)
	default:
		return strings.TrimSpace(tab.Body) != ""
	}
}

func (a *App) requestTabBody(c *ui.Context, tab *OpenTab) {
	switch tab.Tab {
	case 0:
		a.docPane(c, tab)
	case 1:
		a.paramsPane(c, tab)
	case 2:
		a.authPane(c, tab)
	case 3:
		a.headersPane(c, tab)
	case 4:
		a.bodyPane(c, tab)
	case 5:
		a.scriptPane(c, tab)
	default:
		a.settingsPane(c, tab)
	}
}

// docPane：接口文档（请求的 description 字段，Markdown）。
// 默认仅预览，也可切分屏（编辑 + 渲染预览）或仅编辑；内容仍保存到 description，
// 与原版/导出/导入完全兼容。
func (a *App) docPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(6).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "接口文档")
			ui.Spacer(c)
			ui.Segmented(c, &a.docMode, "分屏", "编辑", "预览")
		})
		switch a.docMode {
		case 1:
			a.docEditor(c, tab)
		case 2:
			a.docPreview(c, tab)
		default:
			ui.SplitPercent(c, &a.docPct,
				func() { a.docEditor(c, tab) },
				func() { a.docPreview(c, tab) },
			).Grow(1)
		}
	})
}

// docEditor 是 Markdown 源码编辑区（带 Markdown 语法高亮）。
func (a *App) docEditor(c *ui.Context, tab *OpenTab) {
	a.codeView(c, &tab.DocState, tab.Doc, "a.md", false, true).
		Grow(1).FillWidth().Label("文档编辑器")
}

// docPreview 把当前文档内容按 Markdown 渲染展示，随编辑实时更新。
func (a *App) docPreview(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	src := tab.docText()
	if strings.TrimSpace(src) == "" {
		ui.Column(c).Fill().Center().Background(t.Background).
			BorderWidth(1).BorderColor(t.Border).Radius(6).Label("文档预览").Children(func() {
			ui.Text(c, "暂无接口文档，可切换到「编辑」用 Markdown 编写描述").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Background(t.Background).
		BorderWidth(1).BorderColor(t.Border).Radius(6).Padding(6, 10).
		Label("文档预览").Children(func() {
		ui.Column(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			markdown.View(c, src, &a.mdOpts).Grow(1)
		})
	})
}

func (a *App) paramsPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(6).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "查询参数")
			ui.Spacer(c)
			if ui.Button(c, "添加一行").FontSize(11).Clicked() {
				tab.Params = append(tab.Params, model.KV{Enabled: true})
				a.dirty = true
			}
		})
		if del := a.kvTable(c, &tab.Params, 240, "查询参数表"); del >= 0 {
			tab.Params = append(tab.Params[:del], tab.Params[del+1:]...)
			a.dirty = true
		}
	})
}

func (a *App) headersPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(6).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "请求头")
			ui.Spacer(c)
			if ui.Button(c, "添加一行").FontSize(11).Clicked() {
				tab.Headers = append(tab.Headers, model.KV{Enabled: true})
				a.dirty = true
			}
		})
		if del := a.kvTable(c, &tab.Headers, 240, "请求头表"); del >= 0 {
			tab.Headers = append(tab.Headers[:del], tab.Headers[del+1:]...)
			a.dirty = true
		}
	})
}

func (a *App) authPane(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	// 内容短时 Scroll 默认垂直居中，这里贴顶（与设置弹窗一致）。
	ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Children(func() {
		// 交叉轴必须 Stretch：否则子 Row 宽度按内容自适应，百分比 FillWidth 会算成 0，
		// 下拉会被压成不可见（ui.Tester 实测 W=0 H=0）。
		ui.Column(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				sectionTitle(c, "认证类型")
				// 选项直接用 Java 版常量：界面选什么就往 collections.json 写什么，
				// 避免「无」这类本地化文案写出原版识别不了的 authType。
				if ui.Select(c, &tab.AuthType, model.AuthTypeValues).
					Label("认证类型下拉").Width(240).Changed() {
					a.dirty = true
				}
			})

			switch strings.TrimSpace(tab.AuthType) {
			case model.AuthTypeBearer:
				a.authInput(c, "Token", "Bearer Token 输入框", &tab.AuthToken, "{{token}}", false)
				a.authHint(c, "发送时自动生成 Authorization: Bearer <token>")

			case model.AuthTypeBasic, model.AuthTypeDigest:
				ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						a.authInput(c, "用户名", "认证用户名输入框", &tab.AuthUser, "", false)
					})
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						a.authInput(c, "密码", "认证密码输入框", &tab.AuthPass, "", true)
					})
				})
				if tab.AuthType == model.AuthTypeDigest {
					a.authHint(c, "Digest：收到 401 挑战后自动计算 response 并重发（MD5 / SHA-256）")
				} else {
					a.authHint(c, "Basic：发送时自动生成 Authorization: Basic base64(user:pass)")
				}

			case model.AuthTypeAPIKey:
				a.authInput(c, "Key 名称", "API Key 名称输入框", &tab.AuthKeyName, "X-Api-Key", false)
				a.authInput(c, "Key 值", "API Key 值输入框", &tab.AuthKeyValue, "{{apiKey}}", false)
				// 用 Column 而不是 Row：认证页的 Scroll 里 Row 的宽度按内容自适应，
				// 里面再放 Grow/百分比宽度都会被算成 0（ui.Tester 实测 W=0 H=0）。
				ui.Column(c).Gap(4).Label("API Key 放置位置行").Children(func() {
					ui.Text(c, "放置位置").FontSize(11).TextColor(t.TextMuted)
					if ui.Select(c, &tab.AuthKeyPlace, model.AuthPlaceValues).
						Label("API Key 放置位置下拉").Width(220).Changed() {
						a.dirty = true
					}
				})
				a.authHint(c, "Header：作为请求头发送；Query Params：追加到 URL 查询参数")

			case model.AuthTypeInherit:
				text, warn := a.inheritedAuthLabel(tab)
				a.authNotice(c, text, warn)

			default: // No Auth / 空
				a.authHint(c, "该请求不额外添加认证信息")
			}
		})
	})
}

// authInput 是带 {{变量}} 高亮与悬停取值提示的认证字段输入框，复用地址栏的变量样式。
func (a *App) authInput(c *ui.Context, label, aid string, v *string, placeholder string, password bool) {
	t := c.Theme()
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		var in ui.Element
		if password {
			in = ui.TextInput(c, v).Label(aid).FontSize(12).Placeholder(placeholder).Password()
		} else {
			in = ui.TextInput(c, v).Label(aid).FontSize(12).Placeholder(placeholder)
		}
		if tip := a.varHover(*v); tip != "" {
			in.Tooltip(tip)
		}
		in.TextRanges(varRanges(*v, varColor(a.darkMode))...)
	})
}

// varTextInput 是通用带 {{变量}} 高亮与悬停取值提示的单行输入框。
func (a *App) varTextInput(c *ui.Context, key, label string, v *string, placeholder string) ui.Element {
	in := ui.TextInput(c.Key(key), v).Label(label).FontSize(12).Grow(1).Placeholder(placeholder)
	if tip := a.varHover(*v); tip != "" {
		in.Tooltip(tip)
	}
	in.TextRanges(varRanges(*v, varColor(a.darkMode))...)
	return in
}

func (a *App) authHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).TextColor(c.Theme().TextMuted)
}

func (a *App) authNotice(c *ui.Context, text string, warn bool) {
	col := c.Theme().TextMuted
	if warn {
		col = ui.Hex("#c98a12") // 与 statusColor 的 3xx 警示色一致
	}
	ui.Text(c, text).FontSize(12).TextColor(col)
}

// inheritedAuthLabel 给出「Inherit auth from parent」实际会继承到什么，
// 让用户在发送前就能看到结果，而不是发出去才发现没带 token。
func (a *App) inheritedAuthLabel(tab *OpenTab) (string, bool) {
	if tab == nil || tab.Req == nil || tab.Req.ID == "" {
		return "该请求尚未保存进集合，无法解析父级认证", true
	}
	cfg, found := a.ws.ResolveInheritedAuth(tab.Req.ID)
	if !found {
		return "未找到父级集合（可能是历史重放的临时请求），将按无认证发送", true
	}
	if cfg == nil {
		return "父级未配置认证，将按无认证发送", true
	}
	if cfg.Type == model.AuthTypeNone {
		return "将继承父级：No Auth（不附加认证信息）", false
	}
	return "将继承父级：" + cfg.Type, false
}

func (a *App) bodyPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "类型")
			if ui.Select(c, &tab.BodyType, bodyKinds).Width(220).Changed() {
				tab.BodyState = nil
				a.syncContentTypeHeader(tab)
				a.dirty = true
			}
			if tab.BodyType == "raw" {
				if ui.Select(c, &tab.BodyLang, bodyLangs).Width(120).Changed() {
					tab.BodyState = nil
					a.syncContentTypeHeader(tab)
					a.dirty = true
				}
			}
			ui.Spacer(c)
			if ui.Button(c, "格式化").FontSize(11).Clicked() {
				tab.Body = prettyJSONString(tab.bodyText())
				tab.BodyState = nil
				a.dirty = true
			}
		})
		switch tab.BodyType {
		case "form-data":
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				sectionTitle(c, "表单字段")
				ui.Spacer(c)
				if ui.Button(c, "添加一行").FontSize(11).Clicked() {
					tab.FormData = append(tab.FormData, model.KV{Enabled: true, Type: "Text"})
					a.dirty = true
				}
			})
			if del := a.formDataTable(c, &tab.FormData, 210); del >= 0 {
				tab.FormData = append(tab.FormData[:del], tab.FormData[del+1:]...)
				a.dirty = true
			}
		case "x-www-form-urlencoded":
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				sectionTitle(c, "表单字段")
				ui.Spacer(c)
				if ui.Button(c, "添加一行").FontSize(11).Clicked() {
					tab.Urlencoded = append(tab.Urlencoded, model.KV{Enabled: true})
					a.dirty = true
				}
			})
			if del := a.kvTable(c, &tab.Urlencoded, 210, "URL编码表"); del >= 0 {
				tab.Urlencoded = append(tab.Urlencoded[:del], tab.Urlencoded[del+1:]...)
				a.dirty = true
			}
		case "raw":
			if tab.BodyState == nil {
				tab.Body = tab.bodyText()
			}
			a.codeView(c, &tab.BodyState, tab.Body, languageFile(strings.ToLower(tab.BodyLang)), false, false)
		case "binary":
			a.binaryBodyPane(c, tab)
		default:
			ui.Text(c, "该请求没有请求体").FontSize(12).TextColor(c.Theme().TextMuted)
		}
	})
}

// syncContentTypeHeader 在界面切换请求体类型 / 原始语言 / 选择二进制文件时，
// 自动更新请求头里的 Content-Type（与原版一致，避免切换类型后残留旧类型头）。
func (a *App) syncContentTypeHeader(tab *OpenTab) {
	switch strings.ToLower(strings.TrimSpace(tab.BodyType)) {
	case "none":
		removeHeader(&tab.Headers, "Content-Type")
	case "raw":
		setOrUpdateHeader(&tab.Headers, "Content-Type", contentTypeFor(tab.BodyLang))
	case "form-data":
		setOrUpdateHeader(&tab.Headers, "Content-Type", "multipart/form-data")
	case "x-www-form-urlencoded":
		setOrUpdateHeader(&tab.Headers, "Content-Type", "application/x-www-form-urlencoded")
	case "binary":
		setOrUpdateHeader(&tab.Headers, "Content-Type", httpx.ContentTypeForFile(strings.TrimSpace(tab.Body)))
	}
}

func setOrUpdateHeader(rows *[]model.KV, key, value string) {
	for i := range *rows {
		if strings.EqualFold(strings.TrimSpace((*rows)[i].Key), key) {
			(*rows)[i].Value = value
			(*rows)[i].Enabled = true
			return
		}
	}
	*rows = append(*rows, model.KV{Enabled: true, Key: key, Value: value})
}

func removeHeader(rows *[]model.KV, key string) {
	out := (*rows)[:0]
	for _, r := range *rows {
		if strings.EqualFold(strings.TrimSpace(r.Key), key) {
			continue
		}
		out = append(out, r)
	}
	*rows = out
}

// binaryBodyPane：二进制请求体，Body 存文件路径（与原版一致），发送时读取文件原始字节。
func (a *App) binaryBodyPane(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "二进制文件")
			ui.Spacer(c)
			if ui.Button(c, "选择文件…").Label("选择请求体文件").FontSize(11).Clicked() {
				if p, err := pickBodyFile("选择请求体文件"); err != nil {
					a.aboutMsg = "选择文件失败：" + err.Error()
				} else if p != "" {
					tab.Body = p
					a.syncContentTypeHeader(tab)
					a.dirty = true
				}
			}
		})
		ui.TextInput(c, &tab.Body).FontSize(12).Fill().Placeholder("文件路径，支持 {{变量}}")
		if p := strings.TrimSpace(tab.Body); p != "" {
			if info, err := os.Stat(p); err == nil {
				ui.Text(c, fmt.Sprintf("%s · %s", filepath.Base(p), humanSize(int(info.Size())))).
					FontSize(11).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "文件不存在："+p).FontSize(11).TextColor(ui.Hex("#d0453b"))
			}
		}
		ui.Text(c, "发送时按文件原始字节上传，Content-Type 默认按扩展名识别（可在请求头里覆盖）。").
			FontSize(10).TextColor(t.TextMuted)
	})
}

func (a *App) scriptPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		tabStrip(c, &tab.ScriptTab, "前置脚本", "后置脚本")
		if tab.ScriptTab == 0 {
			a.codeView(c, &tab.PreState, tab.Prescript, "a.js", false, false)
			return
		}
		a.codeView(c, &tab.PostState, tab.Postscript, "a.js", false, false)
	})
}

func (a *App) settingsPane(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
			sectionTitle(c, "请求设置")
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "协议").FontSize(12).Width(90)
				if ui.Select(c, &tab.Protocol, []string{"HTTP", "SSE", "WebSocket"}).Width(160).Changed() {
					a.dirty = true
				}
			})
			useGlobal := !tab.reqCustom
			if ui.Checkbox(c, &useGlobal, "使用全局请求设置").Changed() {
				tab.reqCustom = !useGlobal
				if tab.reqCustom {
					// 从当前生效的全局值起步，避免用旧默认值覆盖。
					tab.FollowRedirects = a.reqFollowRedirects
					tab.VerifyTLS = a.reqVerifyTLS
					sec := a.reqTimeoutSec
					if sec <= 0 {
						sec = 30
					}
					tab.TimeoutSec = strconv.Itoa(sec)
					tab.Proxy = a.reqProxy
				}
				a.dirty = true
			}
			follow, verify, timeoutSec, proxy := a.effectiveRequestSettings(tab)
			if !tab.reqCustom {
				ui.Text(c, fmt.Sprintf("当前跟随全局：跟随重定向 %s · 校验 TLS %s · 超时 %d 秒 · 代理 %s",
					boolText(follow), boolText(verify), timeoutSec, proxyText(proxy))).
					FontSize(10).TextColor(t.TextMuted)
			}
			// 跟随全局时展示生效值（只读），单独配置时直接绑定标签字段。
			f, v := follow, verify
			ts, px := strconv.Itoa(timeoutSec), proxy
			fPtr, vPtr, tsPtr, pxPtr := &f, &v, &ts, &px
			if tab.reqCustom {
				fPtr, vPtr, tsPtr, pxPtr = &tab.FollowRedirects, &tab.VerifyTLS, &tab.TimeoutSec, &tab.Proxy
			}
			disabled := !tab.reqCustom
			if ui.Checkbox(c, fPtr, "跟随重定向").Disabled(disabled).Changed() {
				a.dirty = true
			}
			if ui.Checkbox(c, vPtr, "校验 TLS 证书").Disabled(disabled).Changed() {
				a.dirty = true
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "超时（秒）").FontSize(12).Width(90)
				ui.TextInput(c, tsPtr).Width(90).FontSize(12).Disabled(disabled)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "代理").FontSize(12).Width(90)
				ui.TextInput(c, pxPtr).FontSize(12).Grow(1).
					Placeholder("http://127.0.0.1:7890").Disabled(disabled)
			})
			ui.Text(c, "代理支持 http://、https://、socks5://、socks5h://；留空表示直连。").
				FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, "以上跟随重定向 / TLS / 超时 / 代理设置会随请求保存到工作区；取消勾选「使用全局请求设置」后可单独覆盖。").
				FontSize(11).TextColor(t.TextMuted)
			if ui.Checkbox(c, &tab.CookieJar, "启用 Cookie Jar").Changed() {
				a.dirty = true
			}
			ui.Text(c, "开启后：响应 Set-Cookie 自动写入 Cookie 管理器，同域名请求自动携带；关闭后不读取也不回写，仍可手写 Cookie 请求头。").
				FontSize(10).TextColor(t.TextMuted)

			sectionTitle(c, "请求 / 响应加解密")
			ui.Text(c, "用于 HTTP 请求体加密与响应体解密；密钥 / IV 支持 {{变量}}，也可用 base64: / hex: 前缀指定原始字节。").
				FontSize(10).TextColor(t.TextMuted)
			ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
				if ui.Checkbox(c, &tab.Crypto.EncryptRequest, "加密请求体").Changed() {
					tab.Crypto = cryptoValue(&tab.Crypto)
					a.dirty = true
				}
				if ui.Checkbox(c, &tab.Crypto.DecryptResponse, "解密响应体").Changed() {
					tab.Crypto = cryptoValue(&tab.Crypto)
					a.dirty = true
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "算法").FontSize(12).Width(90)
				if ui.Select(c, &tab.Crypto.Mode, []string{
					model.CryptoModeAESCBC, model.CryptoModeAESECB, model.CryptoModeAESGCM,
				}).Width(160).Changed() {
					a.dirty = true
				}
				ui.Text(c, "密文编码").FontSize(12).Width(80)
				if ui.Select(c, &tab.Crypto.Encoding, []string{
					model.CryptoEncodingBase64, model.CryptoEncodingHex,
				}).Width(120).Changed() {
					a.dirty = true
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "密钥").FontSize(12).Width(90)
				a.varTextInput(c, "crypto-key", "加解密密钥", &tab.Crypto.Key,
					"{{aesKey}} 或 base64:... / hex:...")
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "IV / Nonce").FontSize(12).Width(90)
				a.varTextInput(c, "crypto-iv", "加解密 IV", &tab.Crypto.IV,
					"{{aesIv}}；AES-GCM 为 12 字节 Nonce")
			})
			ui.Text(c, "AES 密钥为 16 / 24 / 32 字节；AES-CBC / AES-ECB 使用 PKCS#7 填充，AES-GCM 的 IV 为 12 字节 Nonce。只有密钥 / IV 中的 {{变量}} 会按当前环境解析；配置会随请求保存，建议使用环境变量避免明文密钥入库。").
				FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, "自动加解密只作用于 HTTP 请求体与响应体；SSE / WebSocket 仍发送原始报文。").
				FontSize(10).TextColor(t.TextMuted)
		})
	})
}

// parseTimeoutSec 解析超时秒数；非法或非正数时回退 fallback（默认 30）。
func parseTimeoutSec(s string, fallback int) int {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n); err == nil && n > 0 {
		return n
	}
	if fallback <= 0 {
		fallback = 30
	}
	return fallback
}

// timeoutSecValue 解析请求级自定义超时；空值 / 非法值返回 0，表示回退全局。
func timeoutSecValue(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// effectiveRequestSettings 返回标签实际生效的请求设置：
// 标签未单独配置（reqCustom=false）时使用设置中的全局请求设置。
func (a *App) effectiveRequestSettings(tab *OpenTab) (followRedirect, verifyTLS bool, timeoutSec int, proxy string) {
	if tab != nil && tab.reqCustom {
		return tab.FollowRedirects, tab.VerifyTLS, parseTimeoutSec(tab.TimeoutSec, 30), strings.TrimSpace(tab.Proxy)
	}
	sec := a.reqTimeoutSec
	if sec <= 0 {
		sec = 30
	}
	return a.reqFollowRedirects, a.reqVerifyTLS, sec, strings.TrimSpace(a.reqProxy)
}

func proxyText(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "无"
	}
	return p
}

// optionsFor 把标签（或全局）请求设置翻成执行选项。
func (a *App) optionsFor(tab *OpenTab) httpx.Options {
	follow, verify, sec, proxy := a.effectiveRequestSettings(tab)
	opt := httpx.Options{
		Timeout:         time.Duration(sec) * time.Second,
		Insecure:        !verify,
		FollowRedirects: follow,
		Proxy:           proxy,
	}
	// 用持久化 Jar 替换默认的内存会话：Set-Cookie 自动写盘，下次请求自动带上。
	// 单个请求可在「设置」页签关闭 Cookie Jar（cookieJarEnabled=false）。
	// 注意不要把 typed nil 赋给接口（会成为非 nil 接口，调用时 panic）。
	if a.cookieStore != nil && (tab == nil || tab.CookieJar) {
		opt.Jar = a.cookieStore
	}
	return opt
}

// send 分发到 HTTP / SSE / WebSocket，前置脚本先跑。
func (a *App) send(tab *OpenTab) {
	// 无窗口时允许发送（httptest / CI 走完整链路，回写由 uiUpdate 兜底）。
	if tab == nil || tab.Sending {
		return
	}
	// 继承副本只生成一次：前后置脚本、三种协议、历史记录共用同一份，
	// 避免重复解析导致日志重复或脚本内容不一致。
	req := a.requestForSend(tab)
	vars := a.runPreScript(tab, req.Prescript, a.activeVariables())
	ctx, cancel := context.WithCancel(context.Background())
	tab.Sending = true
	tab.sendSeq++
	tab.Canceled = false
	tab.wsConn = nil
	tab.streamInputMsg = ""
	tab.sendCancel = cancel
	tab.sendCtx = ctx
	tab.sendDone = make(chan struct{})
	tab.RespErr = ""
	tab.Resp = nil
	tab.RespLang = "JSON"

	switch tab.Protocol {
	case "SSE":
		a.sendSSE(ctx, tab, req, vars)
	case "WebSocket":
		a.sendWS(ctx, tab, req, vars)
	default:
		a.sendHTTP(ctx, tab, req, vars)
	}
}

// cancelSend 请求取消当前标签正在进行的请求。状态复位不在这里做：
// 后台 goroutine 收到取消后在 uiUpdate 里写日志、历史并调用 finishSend，
// 保证界面看到 Sending=false 时收尾已经完整。
func (a *App) cancelSend(tab *OpenTab) {
	if tab == nil || !tab.Sending || tab.Canceled {
		return
	}
	tab.Canceled = true
	if tab.sendCancel != nil {
		tab.sendCancel()
	}
}

func hasHeader(list []model.KV, key string) bool {
	for _, h := range list {
		if h.Enabled && strings.EqualFold(h.Key, key) {
			return true
		}
	}
	return false
}

func contentTypeFor(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "xml":
		return "application/xml"
	case "html":
		return "text/html"
	case "text":
		return "text/plain"
	default:
		return "application/json"
	}
}
