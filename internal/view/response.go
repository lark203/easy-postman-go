package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// detectResponseLanguage 根据响应 Content-Type 与内容自动判断展示语言：
// 明确声明 JSON / HTML / XML 时直接采用；其余（含 text/plain 或缺失类型）
// 再嗅探内容——合法 JSON 对象/数组/字符串按 JSON，HTML/XML 标签按对应类型，否则 Text。
func detectResponseLanguage(contentType string, body []byte) string {
	l := strings.ToLower(contentType)
	switch {
	case strings.Contains(l, "json"):
		return "JSON"
	case strings.Contains(l, "html"):
		return "HTML"
	case strings.Contains(l, "xml"):
		return "XML"
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 {
		if (trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == '"') && json.Valid(trimmed) {
			return "JSON"
		}
		head := trimmed
		if len(head) > 512 {
			head = head[:512]
		}
		lower := strings.ToLower(string(head))
		if strings.HasPrefix(lower, "<!doctype html") || strings.Contains(lower, "<html") {
			return "HTML"
		}
		if strings.HasPrefix(lower, "<") {
			return "XML"
		}
	}
	return "Text"
}

// responseBodyText 返回响应体的显示文本：JSON 语言且内容是合法 JSON 时缩进美化，
// 否则原样。复制按钮仍使用原始 tab.Resp.Body，不改变响应内容。
func (a *App) responseBodyText(tab *OpenTab) string {
	raw := string(tab.Resp.Body)
	if !strings.EqualFold(tab.RespLang, "JSON") {
		return raw
	}
	return prettyJSON(raw)
}

// prettyJSON 在内容是合法 JSON 时按 2 空格缩进；非法或为空时原样返回。
func prettyJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return raw
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(trimmed), "", "  "); err != nil {
		return raw
	}
	return buf.String()
}

// responsePane：响应体 / 响应头 / 测试结果 / 网络日志 / 时间线。
func (a *App) responsePane(c *ui.Context) {
	tab := a.Cur()
	if tab == nil {
		return
	}
	t := c.Theme()
	headers := 0
	if tab.Resp != nil {
		headers = len(tab.Resp.Headers)
	}
	names := []string{
		"响应体",
		fmt.Sprintf("响应头(%d)", headers),
		fmt.Sprintf("测试(%d)", len(tab.Tests)),
		"网络日志",
		"时间线",
	}
	ui.Column(c).Fill().Background(t.Background).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(2, 10).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.ScrollHorizontal(c).Grow(1).Height(30).Children(func() {
				tabStrip(c, &tab.RespTab, names...)
			})
			a.responseMeta(c, tab)
		})
		ui.Divider(c)
		if tab.Sending && (tab.Protocol == "SSE" || tab.Protocol == "WebSocket") {
			a.streamInteractionBar(c, tab)
			ui.Divider(c)
		}
		ui.Column(c).Grow(1).Padding(8, 10).Children(func() {
			a.responseTabBody(c, tab)
		})
	})
}

func (a *App) responseMeta(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	if tab.Sending {
		status := "发送中…"
		switch {
		case tab.Canceled:
			status = "正在取消…"
		case tab.Protocol == "WebSocket" && tab.Resp != nil:
			status = "已连接 · 接收中…"
		case tab.Protocol == "SSE":
			status = "接收中…"
		}
		ui.Text(c, status).FontSize(11).TextColor(t.TextMuted)
		return
	}
	if tab.Canceled {
		ui.Text(c, "已取消").FontSize(11).TextColor(t.TextMuted)
		return
	}
	if tab.RespErr != "" {
		msg := "失败：" + tab.RespErr
		// 错误信息可能很长：限制最大宽度并单行省略，悬停看全文；避免挤占左侧响应页签空间。
		ui.Text(c, msg).FontSize(11).TextColor(ui.Hex("#d0453b")).
			SingleLine().MaxWidth(260).Tooltip(msg)
		return
	}
	if tab.Resp == nil {
		ui.Text(c, "尚未发送").FontSize(11).TextColor(t.TextMuted)
		return
	}
	ui.Text(c, fmt.Sprint(tab.Resp.Status)).FontSize(11).Bold().TextColor(statusColor(tab.Resp.Status, t))
	ui.Text(c, tab.Resp.Duration.Round(time.Millisecond).String()).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, humanSize(len(tab.Resp.Body))).FontSize(11).TextColor(t.TextMuted)
}

func (a *App) responseTabBody(c *ui.Context, tab *OpenTab) {
	switch tab.RespTab {
	case 1:
		a.responseHeaders(c, tab)
	case 2:
		a.responseTests(c, tab)
	case 3:
		a.responseLog(c, tab)
	case 4:
		a.responseTimeline(c, tab)
	default:
		a.responseBody(c, tab)
	}
}

func (a *App) responseBody(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	if tab.Resp == nil {
		ui.Text(c, "发送请求后在这里查看响应体").FontSize(12).TextColor(t.TextMuted)
		return
	}
	langs := []string{"JSON", "Text", "HTML", "XML"}
	ui.Column(c).Fill().Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if ui.Select(c, &tab.RespLang, langs).Width(110).Changed() {
				tab.invalidateResponseEditor()
			}
			ui.Spacer(c)
			if iconButton(c, iconCopy, "复制响应").Clicked() {
				c.WriteClipboard(string(tab.Resp.Body))
			}
			if iconButton(c, iconWrap, "自动换行").Clicked() {
				tab.WrapBody = !tab.WrapBody
				tab.invalidateResponseEditor()
			}
		})
		a.codeView(c, &tab.RespState, a.responseBodyText(tab), languageFile(strings.ToLower(tab.RespLang)), true, tab.WrapBody)
	})
}

func (a *App) responseHeaders(c *ui.Context, tab *OpenTab) {
	if tab.Resp == nil {
		ui.Text(c, "尚无响应头").FontSize(12).TextColor(c.Theme().TextMuted)
		return
	}
	keys := make([]string, 0, len(tab.Resp.Headers))
	for k := range tab.Resp.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	cols := []ui.TableColumn{{Title: "名称", Width: 200}, {Title: "值"}}
	ui.Table(c, nil, cols, len(keys), func(row, col int) {
		k := keys[row]
		switch col {
		case 0:
			ui.Text(c, k).FontSize(12).SingleLine().Tooltip(k)
		default:
			val := strings.Join(tab.Resp.Headers[k], ", ")
			// 长响应头（Set-Cookie / Location 等）自动换行，悬停看完整值。
			ui.Text(c, val).FontSize(12).Tooltip(val)
		}
	}).Grow(1)
}

func (a *App) responseTests(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	if len(tab.Tests) == 0 {
		ui.Text(c, "没有断言结果（在后置脚本里写 pm.test 触发）").FontSize(12).TextColor(t.TextMuted)
		return
	}
	// 名称列限宽，异常信息吃满剩余宽度并自动换行；两列都带悬停全文提示。
	cols := []ui.TableColumn{{Title: "名称", Width: 200}, {Title: "结果", Width: 72}, {Title: "异常信息"}}
	ui.Table(c, nil, cols, len(tab.Tests), func(row, col int) {
		tr := tab.Tests[row]
		switch col {
		case 0:
			ui.Text(c, tr.Name).FontSize(12).SingleLine().Tooltip(tr.Name)
		case 1:
			if tr.Passed {
				ui.Text(c, "通过").FontSize(12).Bold().TextColor(ui.Hex("#1f9d55"))
			} else {
				ui.Text(c, "失败").FontSize(12).Bold().TextColor(ui.Hex("#d0453b"))
			}
		default:
			ui.Text(c, tr.Message).FontSize(12).TextColor(t.TextMuted).Tooltip(tr.Message)
		}
	}).Grow(1)
}

func (a *App) responseLog(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	if len(tab.Log) == 0 {
		ui.Text(c, "暂无网络日志").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		for _, line := range tab.Log {
			ui.Text(c, line).Font("monospace").FontSize(11).SingleLine().Padding(2, 0).Tooltip(line)
		}
	})
}

func (a *App) responseTimeline(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	if tab.Resp == nil {
		ui.Text(c, "尚未发送").FontSize(12).TextColor(t.TextMuted)
		return
	}
	tm := tab.Resp.Timing
	rows := []struct {
		Label string
		Value time.Duration
	}{
		{"DNS 解析", tm.DNS},
		{"TCP 连接", tm.Connect},
		{"TLS 握手", tm.TLS},
		{"等待首包", tm.TTFB},
		{"总耗时", tab.Resp.Duration},
	}
	total := tab.Resp.Duration
	if total <= 0 {
		total = 1
	}
	ui.Column(c).Fill().Gap(6).Children(func() {
		for _, r := range rows {
			r := r
			ui.Row(c).Height(22).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, r.Label).FontSize(11).TextColor(t.TextMuted).Width(80)
				ui.Text(c, r.Value.Round(time.Microsecond).String()).FontSize(11).Width(90)
				ui.Row(c).Height(6).Radius(3).Width(float32(240) * float32(r.Value) / float32(total)).
					Background(t.Accent)
			})
		}
	})
}
