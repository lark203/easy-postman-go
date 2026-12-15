package view

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// historyCapOptions 是设置弹窗里「历史记录上限」的固定选项。
var historyCapOptions = []string{"100", "500", "1000", "不限"}

// visibleHistory 返回当前筛选条件下的记录。历史页与测试共用同一份逻辑，
// 避免「界面看着筛了、实际算的是另一套」。
func (a *App) visibleHistory() []history.Entry {
	if a.hstore == nil {
		return nil
	}
	return a.hstore.List(history.ToFilter(a.historyQuery, a.historyMethod, a.historyStatus))
}

// replayHistory 用一条历史打开新标签：优先把记录的完整请求（请求体/表单/参数/头/认证/
// 脚本/协议/请求体类型与语言）全部回填；旧记录没有完整请求时回退到 Method/URL/头/体摘要。
// 重放是临时标签（replay-* ID），不写进集合树；点「保存」时会自动建档到当前集合。
func (a *App) replayHistory(e history.Entry) {
	name := e.URL
	if len(name) > 48 {
		name = name[:48] + "…"
	}
	var r *model.Request
	if e.Request != nil {
		cp := *e.Request
		cp.ID = fmt.Sprintf("replay-%d", time.Now().UnixNano())
		cp.Name = "重放 " + e.Method + " " + name
		r = &cp
	} else {
		r = &model.Request{
			ID:       fmt.Sprintf("replay-%d", time.Now().UnixNano()),
			Name:     "重放 " + e.Method + " " + name,
			Method:   e.Method,
			URL:      e.URL,
			BodyType: "none",
		}
		for _, h := range e.ReqHeaders {
			r.Headers = append(r.Headers, model.KV{Enabled: true, Key: h.Key, Value: h.Value})
		}
		if e.ReqBody != "" {
			r.BodyType, r.Body = "raw", e.ReqBody
		}
	}
	a.tabs = append(a.tabs, newTab(r))
	a.active = len(a.tabs) - 1
	// 历史里保存了响应（状态 / 响应头 / 响应体 / 耗时）：重放时一并回填，
	// 直接能看到上次的响应，而不只是请求。旧记录没有 Response 时保持「尚未发送」。
	if e.Response != nil {
		rec := e.Response
		hdr := make(http.Header, len(rec.Headers))
		for k, vs := range rec.Headers {
			for _, v := range vs {
				hdr.Add(k, v)
			}
		}
		ct := rec.ContentType
		if ct == "" {
			ct = hdr.Get("Content-Type")
		}
		tab := a.Cur()
		tab.Resp = &httpx.Result{
			Status:   rec.Status,
			Headers:  hdr,
			Body:     []byte(rec.Body),
			Duration: time.Duration(e.DurationMs) * time.Millisecond,
		}
		tab.RespLang = respLangForContentType(ct)
		tab.invalidateResponseEditor()
	}
	a.page = PageCollections
}

// respLangForContentType 按响应 Content-Type 推断展示语言（JSON / HTML / XML / Text）。
func respLangForContentType(ct string) string {
	l := strings.ToLower(ct)
	switch {
	case strings.Contains(l, "json"):
		return "JSON"
	case strings.Contains(l, "html"):
		return "HTML"
	case strings.Contains(l, "xml"):
		return "XML"
	default:
		return "Text"
	}
}

// askHistoryConfirm 打开删除 / 清空的二次确认。
func (a *App) askHistoryConfirm(kind, msg string) {
	a.historyConfirm = kind
	a.historyConfirmMsg = msg
	a.historyConfirmOpen = true
}

// historyConfirmDialog 渲染二次确认；Esc 或「取消」都不执行动作。
func (a *App) historyConfirmDialog(c *ui.Context) {
	if a.historyConfirm == "" {
		return
	}
	switch ui.AlertDialog(c, &a.historyConfirmOpen, "请确认", a.historyConfirmMsg, "取消", "确定") {
	case 1:
		a.runHistoryConfirm()
	case ui.AlertDismissed:
		a.historyConfirm = ""
	}
	if !a.historyConfirmOpen {
		a.historyConfirm = ""
		a.historyConfirmMsg = ""
	}
}

// runHistoryConfirm 执行挂起的确认动作（界面与测试都可调用）。
func (a *App) runHistoryConfirm() {
	kind := a.historyConfirm
	a.historyConfirm = ""
	switch {
	case kind == "clear":
		a.clearHistory()
	case strings.HasPrefix(kind, "delete:"):
		id := strings.TrimPrefix(kind, "delete:")
		if a.hstore != nil {
			if _, err := a.hstore.Delete(id); err != nil {
				a.aboutMsg = "删除历史失败：" + err.Error()
			}
			a.history = a.hstore.All()
		}
	}
}

func capLabel(n int) string {
	if n <= 0 {
		return "不限"
	}
	return strconv.Itoa(n)
}

func capFromLabel(s string) int {
	switch s {
	case "不限":
		return 0
	case "100":
		return 100
	case "500":
		return 500
	case "1000":
		return 1000
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return history.DefaultCap
	}
	return n
}

// applyHistoryCap 把设置草稿里的上限写进 store：立即裁剪并落盘，
// 下一次 Append 也按新上限生效；重启后由 history.json 的 cap 字段恢复。
func (a *App) applyHistoryCap() {
	if a.hstore == nil {
		return
	}
	n := capFromLabel(a.draft.historyCap)
	if a.hstore.Cap() == n {
		return
	}
	if err := a.hstore.SetCap(n); err != nil {
		a.aboutMsg = "设置历史上限失败：" + err.Error()
		return
	}
	a.history = a.hstore.All()
	a.aboutMsg = "历史上限已设为 " + a.draft.historyCap
}
