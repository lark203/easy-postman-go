package view

import (
	"context"
	"fmt"
	"strings"
	"time"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/script"
)

// runPreScript 执行前置脚本，返回可用的变量表。
func (a *App) runPreScript(tab *OpenTab, vars map[string]string) map[string]string {
	src := tab.preScriptText()
	if strings.TrimSpace(src) == "" {
		return vars
	}
	ctx := &script.Context{Vars: vars}
	if _, err := (script.Goja{}).Run(script.PhasePreRequest, src, ctx); err != nil {
		tab.Log = append(tab.Log, "前置脚本错误："+err.Error())
	}
	for _, line := range ctx.Logs {
		tab.Log = append(tab.Log, "console: "+line)
	}
	return ctx.Vars
}

// runPostScript 执行后置脚本，把 pm.test 的结果写回标签。
func (a *App) runPostScript(tab *OpenTab, vars map[string]string, res *httpx.Result) {
	src := tab.postScriptText()
	if strings.TrimSpace(src) == "" {
		return
	}
	ctx := &script.Context{
		Vars: vars,
		Response: &script.Response{
			Status:  res.Status,
			Headers: res.Headers,
			Body:    string(res.Body),
		},
	}
	assertions, err := (script.Goja{}).Run(script.PhaseTests, src, ctx)
	if err != nil {
		tab.Log = append(tab.Log, "后置脚本错误："+err.Error())
	}
	tab.Tests = nil
	for _, as := range assertions {
		tab.Tests = append(tab.Tests, TestResult{Name: as.Name, Passed: as.Passed, Message: as.Message})
	}
	for _, line := range ctx.Logs {
		tab.Log = append(tab.Log, "console: "+line)
	}
}

// sendHTTP：普通 HTTP 请求。
func (a *App) sendHTTP(tab *OpenTab, vars map[string]string) {
	req := a.requestForSend(tab)
	if tab.BodyType == "raw" && strings.TrimSpace(req.Body) != "" && !hasHeader(req.Headers, "Content-Type") {
		req.Headers = append(req.Headers, model.KV{
			Enabled: true, Key: "Content-Type", Value: contentTypeFor(tab.BodyLang),
		})
	}
	req.FormData = append([]model.KV(nil), tab.FormData...)
	req.Urlencoded = append([]model.KV(nil), tab.Urlencoded...)

	opts := a.optionsFor(tab)
	started := time.Now()

	go func() {
		res, err := httpx.Send(context.Background(), req, vars, opts)
		a.uiUpdate(func() {
			tab.Sending = false
			if err != nil {
				tab.RespErr = err.Error()
				tab.Log = append(tab.Log, fmt.Sprintf("失败 %s %s · %s", req.Method, req.URL, err.Error()))
				// 失败也要留痕：status=0 + 错误摘要，否则历史会「报喜不报忧」。
				a.recordHistory(started, req, 0, time.Since(started), 0, err.Error(), "")
				return
			}
			tab.Resp = res
			tab.invalidateResponseEditor()
			tab.Log = append(tab.Log, fmt.Sprintf("%s %s → %d · %s", req.Method, req.URL, res.Status, res.Duration.Round(time.Millisecond)))
			a.runPostScript(tab, vars, res)
			a.recordHistory(started, req, res.Status, res.Duration, len(res.Body), "", res.Headers.Get("Content-Type"))
		})
	}()
}

// sendSSE：SSE 流式请求，事件逐条写入网络日志。
func (a *App) sendSSE(tab *OpenTab, vars map[string]string) {
	req := a.requestForSend(tab)
	opts := a.optionsFor(tab)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		started := time.Now()
		var sb strings.Builder
		err := httpx.StreamSSE(ctx, req, vars, opts, func(ev httpx.SSEEvent) {
			a.uiUpdate(func() {
				label := ev.Event
				if label == "" {
					label = "message"
				}
				tab.Log = append(tab.Log, fmt.Sprintf("sse[%s]: %s", label, ev.Data))
				sb.WriteString(ev.Data)
				sb.WriteString("\n")
			})
		})
		a.uiUpdate(func() {
			tab.Sending = false
			if err != nil && !strings.Contains(err.Error(), "context deadline exceeded") && err != context.Canceled {
				tab.RespErr = err.Error()
				a.recordHistory(started, req, 0, time.Since(started), sb.Len(), err.Error(), "text/event-stream")
				return
			}
			if sb.Len() > 0 {
				tab.Resp = &httpx.Result{Status: 200, Body: []byte(sb.String()), Duration: time.Since(started)}
				tab.invalidateResponseEditor()
			}
			// SSE 正常结束（含首包）记一条 200；超时视为正常收流结束，不记为失败。
			a.recordHistory(started, req, 200, time.Since(started), sb.Len(), "", "text/event-stream")
		})
	}()
}

// sendWS：WebSocket 会话，收到的消息写入网络日志。
func (a *App) sendWS(tab *OpenTab, vars map[string]string) {
	req := a.requestForSend(tab)
	opts := a.optionsFor(tab)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		started := time.Now()

		conn, err := httpx.DialWS(ctx, req, vars, opts)
		if err != nil {
			a.uiUpdate(func() {
				tab.Sending = false
				tab.RespErr = err.Error()
				tab.Log = append(tab.Log, "WebSocket 连接失败："+err.Error())
				a.recordHistory(started, req, 0, time.Since(started), 0, err.Error(), "")
			})
			return
		}
		defer conn.Close()

		a.uiUpdate(func() {
			tab.Log = append(tab.Log, "WebSocket 已连接")
			if strings.TrimSpace(tab.bodyText()) != "" {
				if err := conn.Send(tab.bodyText()); err != nil {
					tab.Log = append(tab.Log, "发送失败："+err.Error())
				} else {
					tab.Log = append(tab.Log, "→ "+tab.bodyText())
				}
			}
		})

		for {
			msg, err := conn.Read(ctx)
			if err != nil {
				a.uiUpdate(func() {
					tab.Sending = false
					tab.Log = append(tab.Log, "WebSocket 已断开："+err.Error())
					a.recordHistory(started, req, 101, time.Since(started), 0, "", "")
				})
				return
			}
			a.uiUpdate(func() { tab.Log = append(tab.Log, "← "+msg) })
		}
	}()
}

// requestForSend 返回发送用的请求副本：解析 Inherit 认证，不改动编辑态。
//
// 继承值只在发送副本上生效，用户保存标签时写回的仍是 "Inherit auth from parent"；
// 否则一旦保存就会把继承固化成显式认证，父集合改 token 后子请求不再跟随。
func (a *App) requestForSend(tab *OpenTab) *model.Request {
	req := tab.modelRequest()
	if !strings.EqualFold(strings.TrimSpace(req.AuthType), model.AuthTypeInherit) {
		return req
	}
	cfg, found := a.ws.ResolveInheritedAuth(req.ID)
	if !found || cfg == nil {
		// 对齐 Java 版：找不到父级配置时保持「不注入认证」，但给一条明确提示，
		// 不阻断发送（Java 版同样不会因继承缺失而让请求失败）。
		req.AuthType = model.AuthTypeNone
		tab.Log = append(tab.Log, "父级未配置认证，已按无认证发送")
		return req
	}
	cfg.ApplyTo(req)
	return req
}

// uiUpdate 把回写统一走窗口的 UI 线程；无窗口（httptest / CI）时直接执行，
// 这样发送链路在测试里也能跑完整，而不是被 win==nil 静默跳过。
func (a *App) uiUpdate(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// recordHistory 写一条历史并刷新视图快照。只存请求头摘要，body 默认不存，
// 避免大请求体把 history.json 撑大（与 P0 清单的风险处置一致）。
func (a *App) recordHistory(started time.Time, req *model.Request, status int, d time.Duration, size int, errMsg, contentType string) {
	if a.hstore == nil {
		return
	}
	e := history.Entry{
		Time: started, Method: req.Method, URL: req.URL,
		Status: status, DurationMs: d.Milliseconds(), Size: int64(size),
		RespContentType: contentType, Error: errMsg,
	}
	for _, h := range req.Headers {
		if h.Enabled && h.Key != "" {
			e.ReqHeaders = append(e.ReqHeaders, history.KV{Key: h.Key, Value: h.Value})
		}
	}
	if err := a.hstore.Append(e); err != nil {
		a.aboutMsg = "历史写入失败：" + err.Error()
	}
	a.history = a.hstore.All()
}

// clearHistory 清空持久化历史与视图快照。
func (a *App) clearHistory() {
	if a.hstore != nil {
		if err := a.hstore.Clear(); err != nil {
			a.aboutMsg = "清空历史失败：" + err.Error()
			return
		}
	}
	a.history = nil
}

// HistoryCount 返回持久化历史条数（供测试与状态展示使用）。
func (a *App) HistoryCount() int {
	if a.hstore == nil {
		return 0
	}
	return a.hstore.Len()
}
