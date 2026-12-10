package view

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	req := tab.modelRequest()
	if tab.BodyType == "raw" && strings.TrimSpace(req.Body) != "" && !hasHeader(req.Headers, "Content-Type") {
		req.Headers = append(req.Headers, model.KV{
			Enabled: true, Key: "Content-Type", Value: contentTypeFor(tab.BodyLang),
		})
	}
	req.FormData = append([]model.KV(nil), tab.FormData...)
	req.Urlencoded = append([]model.KV(nil), tab.Urlencoded...)

	opts := a.optionsFor(tab)
	win := a.win
	started := time.Now()

	go func() {
		res, err := httpx.Send(context.Background(), req, vars, opts)
		win.Update(func() {
			tab.Sending = false
			if err != nil {
				tab.RespErr = err.Error()
				tab.Log = append(tab.Log, fmt.Sprintf("失败 %s %s · %s", req.Method, req.URL, err.Error()))
				return
			}
			tab.Resp = res
			tab.invalidateResponseEditor()
			tab.Log = append(tab.Log, fmt.Sprintf("%s %s → %d · %s", req.Method, req.URL, res.Status, res.Duration.Round(time.Millisecond)))
			a.runPostScript(tab, vars, res)
			a.pushHistory(started, req, res.Status, res.Duration, len(res.Body))
		})
	}()
}

// sendSSE：SSE 流式请求，事件逐条写入网络日志。
func (a *App) sendSSE(tab *OpenTab, vars map[string]string) {
	req := tab.modelRequest()
	opts := a.optionsFor(tab)
	win := a.win

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		started := time.Now()
		var sb strings.Builder
		err := httpx.StreamSSE(ctx, req, vars, opts, func(ev httpx.SSEEvent) {
			win.Update(func() {
				label := ev.Event
				if label == "" {
					label = "message"
				}
				tab.Log = append(tab.Log, fmt.Sprintf("sse[%s]: %s", label, ev.Data))
				sb.WriteString(ev.Data)
				sb.WriteString("\n")
			})
		})
		win.Update(func() {
			tab.Sending = false
			if err != nil && !strings.Contains(err.Error(), "context deadline exceeded") && err != context.Canceled {
				tab.RespErr = err.Error()
			}
			if sb.Len() > 0 {
				tab.Resp = &httpx.Result{Status: 200, Body: []byte(sb.String()), Duration: time.Since(started)}
				tab.invalidateResponseEditor()
			}
			a.pushHistory(started, req, 200, time.Since(started), sb.Len())
		})
	}()
}

// sendWS：WebSocket 会话，收到的消息写入网络日志。
func (a *App) sendWS(tab *OpenTab, vars map[string]string) {
	req := tab.modelRequest()
	opts := a.optionsFor(tab)
	win := a.win

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		started := time.Now()

		conn, err := httpx.DialWS(ctx, req, vars, opts)
		if err != nil {
			win.Update(func() {
				tab.Sending = false
				tab.RespErr = err.Error()
				tab.Log = append(tab.Log, "WebSocket 连接失败："+err.Error())
			})
			return
		}
		defer conn.Close()

		win.Update(func() {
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
				win.Update(func() {
					tab.Sending = false
					tab.Log = append(tab.Log, "WebSocket 已断开："+err.Error())
					a.pushHistory(started, req, 101, time.Since(started), 0)
				})
				return
			}
			win.Update(func() { tab.Log = append(tab.Log, "← "+msg) })
		}
	}()
}

func (a *App) pushHistory(started time.Time, req *model.Request, status int, d time.Duration, size int) {
	a.history = append([]HistoryEntry{{
		Time: started, Method: req.Method, URL: req.URL,
		Status: status, Duration: d, Size: size,
	}}, a.history...)
	if len(a.history) > 200 {
		a.history = a.history[:200]
	}
}
