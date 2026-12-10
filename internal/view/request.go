package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

var (
	httpMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	reqTabs     = []string{"文档", "参数", "授权", "请求头", "请求体", "脚本", "设置"}
	bodyKinds   = []string{"none", "raw", "form-data", "x-www-form-urlencoded"}
	bodyLangs   = []string{"JSON", "Text", "XML", "HTML"}
	authTypes   = []string{"无", "Bearer Token", "Basic Auth", "Inherit auth from parent"}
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
			if textIconButton(c, iconSend, "发送", true).Clicked() {
				a.send(tab)
			}
			if iconButton(c, iconSave, "保存").Clicked() {
				_ = a.Save()
			}
		})
		ui.ScrollHorizontal(c).Padding(0, 10).Height(30).Children(func() {
			tabStrip(c, &tab.Tab, reqTabs...)
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).Padding(10).Children(func() {
			a.requestTabBody(c, tab)
		})
	})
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

func (a *App) docPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(6).AlignItems(ui.Stretch).Children(func() {
		sectionTitle(c, "描述")
		// 用代码编辑器而不是 TextArea：高度变小时能自己滚动，并带 Markdown 高亮。
		codeView(c, &tab.DocState, tab.Doc, "a.md", false, true).
			Grow(1).FillWidth().Label("文档编辑器")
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
		if del := a.kvTable(c, &tab.Params, 240); del >= 0 {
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
		if del := a.kvTable(c, &tab.Headers, 240); del >= 0 {
			tab.Headers = append(tab.Headers[:del], tab.Headers[del+1:]...)
			a.dirty = true
		}
	})
}

func (a *App) authPane(c *ui.Context, tab *OpenTab) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				sectionTitle(c, "认证类型")
				if ui.Select(c, &tab.AuthType, authTypes).Width(220).Changed() {
					a.dirty = true
				}
			})
			switch tab.AuthType {
			case "Bearer Token":
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "Token").FontSize(11).TextColor(c.Theme().TextMuted)
					ui.TextInput(c, &tab.AuthToken).FontSize(12).Placeholder("{{token}}")
				})
			case "Basic Auth":
				ui.Row(c).Gap(8).Children(func() {
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						ui.Text(c, "用户名").FontSize(11).TextColor(c.Theme().TextMuted)
						ui.TextInput(c, &tab.AuthUser).FontSize(12)
					})
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						ui.Text(c, "密码").FontSize(11).TextColor(c.Theme().TextMuted)
						ui.TextInput(c, &tab.AuthPass).FontSize(12).Password()
					})
				})
			default:
				ui.Text(c, "该请求不额外添加认证信息").FontSize(12).TextColor(c.Theme().TextMuted)
			}
		})
	})
}

func (a *App) bodyPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "类型")
			if ui.Select(c, &tab.BodyType, bodyKinds).Width(220).Changed() {
				tab.BodyState = nil
				a.dirty = true
			}
			if tab.BodyType == "raw" {
				if ui.Select(c, &tab.BodyLang, bodyLangs).Width(120).Changed() {
					tab.BodyState = nil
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
			if del := a.kvTable(c, &tab.FormData, 240); del >= 0 {
				tab.FormData = append(tab.FormData[:del], tab.FormData[del+1:]...)
				a.dirty = true
			}
		case "x-www-form-urlencoded":
			if del := a.kvTable(c, &tab.Urlencoded, 240); del >= 0 {
				tab.Urlencoded = append(tab.Urlencoded[:del], tab.Urlencoded[del+1:]...)
				a.dirty = true
			}
		case "raw":
			if tab.BodyState == nil {
				tab.Body = tab.bodyText()
			}
			codeView(c, &tab.BodyState, tab.Body, languageFile(strings.ToLower(tab.BodyLang)), false, false)
		default:
			ui.Text(c, "该请求没有请求体").FontSize(12).TextColor(c.Theme().TextMuted)
		}
	})
}

func (a *App) scriptPane(c *ui.Context, tab *OpenTab) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		tabStrip(c, &tab.ScriptTab, "前置脚本", "后置脚本")
		if tab.ScriptTab == 0 {
			codeView(c, &tab.PreState, tab.Prescript, "a.js", false, false)
			return
		}
		codeView(c, &tab.PostState, tab.Postscript, "a.js", false, false)
	})
}

func (a *App) settingsPane(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			sectionTitle(c, "请求设置")
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "协议").FontSize(12).Width(90)
				if ui.Select(c, &tab.Protocol, []string{"HTTP", "SSE", "WebSocket"}).Width(160).Changed() {
					a.dirty = true
				}
			})
			ui.Checkbox(c, &tab.FollowRedirects, "跟随重定向")
			ui.Checkbox(c, &tab.VerifyTLS, "校验 TLS 证书")
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "超时（秒）").FontSize(12).Width(90)
				ui.TextInput(c, &tab.TimeoutSec).Width(90).FontSize(12)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "代理").FontSize(12).Width(90)
				ui.TextInput(c, &tab.Proxy).FontSize(12).Grow(1).Placeholder("http://127.0.0.1:7890")
			})
			ui.Text(c, "这些设置只影响本次请求，不写入工作区").FontSize(11).TextColor(t.TextMuted)
		})
	})
}

// optionsFor 把标签里的请求设置翻成执行选项。
func (a *App) optionsFor(tab *OpenTab) httpx.Options {
	sec := 30
	if v, err := fmt.Sscanf(tab.TimeoutSec, "%d", &sec); err != nil || v != 1 {
		sec = 30
	}
	opt := httpx.Options{
		Timeout:         time.Duration(sec) * time.Second,
		Insecure:        !tab.VerifyTLS,
		FollowRedirects: tab.FollowRedirects,
		Proxy:           strings.TrimSpace(tab.Proxy),
	}
	// 用持久化 Jar 替换默认的内存会话：Set-Cookie 自动写盘，下次请求自动带上。
	// 注意不要把 typed nil 赋给接口（会成为非 nil 接口，调用时 panic）。
	if a.cookieStore != nil {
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
	vars := a.runPreScript(tab, a.activeVariables())
	tab.Sending = true
	tab.RespErr = ""
	tab.Resp = nil

	switch tab.Protocol {
	case "SSE":
		a.sendSSE(tab, vars)
	case "WebSocket":
		a.sendWS(tab, vars)
	default:
		a.sendHTTP(tab, vars)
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
	switch lang {
	case "XML":
		return "application/xml"
	case "HTML":
		return "text/html"
	case "Text":
		return "text/plain"
	default:
		return "application/json"
	}
}
