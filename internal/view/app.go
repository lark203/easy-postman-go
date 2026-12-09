// Package view 是 mygo 原生界面层：只负责「把状态画出来」和「把输入改回状态」。
//
// 布局对齐 Java 版主窗口：左侧集合树，右侧请求编辑器（Headers/Body 分页）
// + 下方响应面板，中间用可拖拽分隔条。
package view

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// App 是窗口的全部状态。视图每帧根据它重建界面。
type App struct {
	ws  *workspace.Workspace
	win *mygo.Window

	open     map[string]bool // 树的展开状态
	selected string          // 选中的请求 ID

	method      string
	url         string
	headersText string
	bodyText    string
	tab         int // 0=Headers 1=Body

	respMeta string
	respBody string
	sending  bool

	sidebarWidth  float32
	editorPercent float32
}

// New 创建工作区对应的界面状态。
func New(ws *workspace.Workspace) *App {
	a := &App{
		ws:            ws,
		open:          make(map[string]bool),
		method:        "GET",
		sidebarWidth:  280,
		editorPercent: 55,
	}
	if first := ws.FirstRequest(); first != nil {
		a.load(first)
	}
	// 默认展开所有分组：首次打开就能看到请求，而不是一层层点开。
	ws.Walk(func(n *model.Node) {
		if n.IsGroup() && n.ID != "" {
			a.open[n.ID] = true
		}
	})
	return a
}

// Attach 绑定窗口，供异步任务回写状态。
func (a *App) Attach(win *mygo.Window) { a.win = win }

// URL 返回编辑器当前的 URL（供测试与无界面模式使用）。
func (a *App) URL() string { return a.url }

// Method 返回编辑器当前的方法。
func (a *App) Method() string { return a.method }

// View 是 mygo 的视图函数。
func (a *App) View(c *ui.Context) {
	ui.Split(c, &a.sidebarWidth, func() { a.sidebar(c) }, func() { a.main(c) }).Fill()
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		ui.Text(c, "工作区").FontSize(11).Bold().TextColor(t.TextMuted).Padding(12, 8)
		ui.Scroll(c).Grow(1).Padding(6).Children(func() {
			ui.Tree(c, func() { a.nodes(c, a.ws.Collections) })
		})
	})
}

func (a *App) nodes(c *ui.Context, nodes []*model.Node) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.IsRequest() {
			if ui.TreeItem(c, n.Data.Name, nil, nil).Selected(a.selected == n.Data.ID).Clicked() {
				a.load(n.Data)
			}
			continue
		}
		open := a.open[n.ID]
		ui.TreeItem(c, n.Name, &open, func() { a.nodes(c, n.Children) })
		a.open[n.ID] = open
	}
}

func (a *App) main(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Gap(8).Padding(12).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &a.method, methods).Width(108)
			ui.TextInput(c, &a.url).Placeholder("https://api.example.com/users").Grow(1)
			if ui.PrimaryButton(c, "发送").Clicked() {
				a.send()
			}
		})
		ui.SplitVerticalPercent(c, &a.editorPercent,
			func() { a.requestPane(c) },
			func() { a.responsePane(c) },
		).Grow(1)
	})
}

func (a *App) requestPane(c *ui.Context) {
	ui.Column(c).Fill().Gap(8).Padding(12).Children(func() {
		ui.Tabs(c, &a.tab, "Headers", "Body")
		switch a.tab {
		case 0:
			ui.TextArea(c, &a.headersText).Grow(1).Placeholder("Key: Value，每行一条")
		default:
			ui.TextArea(c, &a.bodyText).Grow(1).Placeholder("{\n    \"key\": \"value\"\n}")
		}
	})
}

func (a *App) responsePane(c *ui.Context) {
	t := c.Theme()
	meta := a.respMeta
	if meta == "" {
		meta = "尚未发送请求"
	}
	ui.Column(c).Fill().Gap(6).Padding(12).Children(func() {
		ui.Text(c, meta).FontSize(12).TextColor(t.TextMuted)
		ui.ScrollBoth(c).Grow(1).Children(func() {
			ui.Text(c, a.respBody).Font("monospace").FontSize(12).Selectable()
		})
	})
}

// load 把选中的请求填进编辑器。
func (a *App) load(r *model.Request) {
	a.selected = r.ID
	a.method = strings.ToUpper(r.Method)
	if a.method == "" {
		a.method = "GET"
	}
	a.url = r.URL
	a.headersText = joinHeaders(r.Headers)
	a.bodyText = r.Body
	a.tab = 0
	a.respMeta = ""
	a.respBody = ""
}

// toRequest 把编辑器里的内容收集成一次请求。
func (a *App) toRequest() *model.Request {
	return &model.Request{
		ID:       a.selected,
		Method:   a.method,
		URL:      a.url,
		Headers:  parseHeaders(a.headersText),
		BodyType: bodyType(a.bodyText),
		Body:     a.bodyText,
	}
}

func (a *App) send() {
	if a.sending || a.win == nil {
		return
	}
	req := a.toRequest()
	scope := a.ws.ActiveVariables()
	win := a.win

	a.sending = true
	a.respMeta = "请求中…"
	a.respBody = ""

	go func() {
		res, err := httpx.Send(context.Background(), req, scope, httpx.Options{Timeout: 30 * time.Second})
		win.Update(func() {
			a.sending = false
			if err != nil {
				a.respMeta = "请求失败：" + err.Error()
				return
			}
			a.respMeta = fmt.Sprintf("%d %s · %s · %d B",
				res.Status, http.StatusText(res.Status),
				res.Duration.Round(time.Millisecond), len(res.Body))
			a.respBody = prettyJSON(res.Body)
		})
	}()
}

func joinHeaders(list []model.KV) string {
	var b strings.Builder
	for _, h := range list {
		if !h.Enabled || h.Key == "" {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", h.Key, h.Value)
	}
	return strings.TrimRight(b.String(), "\n")
}

func parseHeaders(text string) []model.KV {
	var out []model.KV
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out = append(out, model.KV{Enabled: true, Key: strings.TrimSpace(key), Value: strings.TrimSpace(value)})
	}
	return out
}

func bodyType(body string) string {
	if strings.TrimSpace(body) == "" {
		return "none"
	}
	return "raw"
}

func prettyJSON(raw []byte) string {
	if !json.Valid(raw) {
		return string(raw)
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "    "); err != nil {
		return string(raw)
	}
	return buf.String()
}
