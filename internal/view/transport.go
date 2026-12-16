package view

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/script"
)

// runPreScript 执行合并后的前置脚本（含集合级继承），返回可用的变量表。
//
// source 来自发送副本 req.Prescript：已按 Java 版顺序拼好「外层→内层→请求级」，
// 且请求级部分来自编辑器缓冲（未保存内容同样生效）。
func (a *App) runPreScript(tab *OpenTab, source string, vars map[string]string) map[string]string {
	if strings.TrimSpace(source) == "" {
		return vars
	}
	ctx := &script.Context{Vars: vars}
	if _, err := (script.Goja{}).Run(script.PhasePreRequest, source, ctx); err != nil {
		a.log(tab, "前置脚本错误："+err.Error())
	}
	for _, line := range ctx.Logs {
		a.log(tab, "console: "+line)
	}
	return ctx.Vars
}

// runPostScript 执行合并后的后置脚本（请求级→内层→外层），把 pm.test 结果写回标签。
func (a *App) runPostScript(tab *OpenTab, source string, vars map[string]string, res *httpx.Result) {
	if strings.TrimSpace(source) == "" {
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
	assertions, err := (script.Goja{}).Run(script.PhaseTests, source, ctx)
	if err != nil {
		a.log(tab, "后置脚本错误："+err.Error())
	}
	tab.Tests = nil
	for _, as := range assertions {
		tab.Tests = append(tab.Tests, TestResult{Name: as.Name, Passed: as.Passed, Message: as.Message})
	}
	for _, line := range ctx.Logs {
		a.log(tab, "console: "+line)
	}
}

// sendHTTP：普通 HTTP 请求。req 是 send() 里生成好的继承副本。
// logTime 是网络日志每行开头的时间戳（本地时间 HH:MM:SS）。
func logTime() string { return time.Now().Format("15:04:05") }

// log 往标签的网络日志追加一行，自动带时间戳。
func (a *App) log(tab *OpenTab, msg string) {
	tab.Log = append(tab.Log, logTime()+" "+msg)
}

// resolvedURL 返回变量替换 + 查询参数合并后的地址；解析失败回退模板，至少不丢信息。
// 变量值会变化，日志/历史必须记录「当时实际发出的地址」，而不是 {{baseUrl}} 模板。
func resolvedURL(req *model.Request, vars map[string]string) string {
	target, err := httpx.ResolveURL(req, vars)
	if err != nil || target == "" {
		return req.URL
	}
	return target
}

// displayURL 返回信息展示用的实际地址：按当前变量作用域（全局 < 环境 < 集合）替换 {{变量}}
// 并合并查询参数。请求地址输入框与保存仍用模板 tab.URL，只有展示用替换后的值。
func (a *App) displayURL(tab *OpenTab) string {
	if tab == nil {
		return ""
	}
	return resolvedURL(tab.modelRequest(), a.activeVariables())
}

func (a *App) sendHTTP(sendCtx context.Context, tab *OpenTab, req *model.Request, vars map[string]string) {
	encryptBody := req.Crypto != nil && req.Crypto.EncryptRequest
	if tab.BodyType == "raw" && strings.TrimSpace(req.Body) != "" && !hasHeader(req.Headers, "Content-Type") && !encryptBody {
		req.Headers = append(req.Headers, model.KV{
			Enabled: true, Key: "Content-Type", Value: contentTypeFor(tab.BodyLang),
		})
	}
	req.FormData = append([]model.KV(nil), tab.FormData...)
	req.Urlencoded = append([]model.KV(nil), tab.Urlencoded...)

	opts := a.optionsFor(tab)
	started := time.Now()
	target := resolvedURL(req, vars)
	if req.Crypto != nil {
		mode := req.Crypto.NormalizeCrypto().Mode
		if req.Crypto.EncryptRequest {
			a.log(tab, "请求体将在发送前使用 "+mode+" 加密")
		}
		if req.Crypto.DecryptResponse {
			a.log(tab, "响应体将使用 "+mode+" 解密")
		}
	}

	go func() {
		res, err := httpx.Send(sendCtx, req, vars, opts)
		a.uiUpdate(func() {
			if err != nil {
				if tab.Canceled || errors.Is(err, context.Canceled) {
					tab.Canceled = true
					tab.RespErr = ""
					a.log(tab, fmt.Sprintf("已取消 %s %s", req.Method, target))
					// 取消同样留痕：status=0 + 明确原因，便于区分超时/网络失败。
					a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, "已取消", "")
					tab.finishSend()
					return
				}
				tab.RespErr = err.Error()
				a.log(tab, fmt.Sprintf("失败 %s %s · %s", req.Method, target, err.Error()))
				// 失败也要留痕：status=0 + 错误摘要，否则历史会「报喜不报忧」。
				a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, err.Error(), "")
				// 结束标志放在状态写完之后：测试与界面看到 Sending=false 时，
				// Resp / Log / Tests / 历史必然已经完整（否则会读到半成品）。
				tab.finishSend()
				return
			}
			if tab.Canceled {
				// 响应刚好到达、用户也点了取消：以用户取消为准。
				a.log(tab, fmt.Sprintf("已取消 %s %s", req.Method, target))
				a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, "已取消", "")
				tab.finishSend()
				return
			}
			tab.Resp = res
			tab.RespLang = detectResponseLanguage(res.Headers.Get("Content-Type"), res.Body)
			tab.invalidateResponseEditor()
			a.log(tab, fmt.Sprintf("%s %s → %d · %s", req.Method, target, res.Status, res.Duration.Round(time.Millisecond)))
			a.runPostScript(tab, req.Postscript, vars, res)
			a.recordHistory(started, req, target, res, res.Status, res.Duration, len(res.Body), "", res.Headers.Get("Content-Type"))
			tab.finishSend()
		})
	}()
}

// updateSSEStreamResponse 把已收到的事件实时写入响应体，让用户在流结束前就能看到消息。
func updateSSEStreamResponse(tab *OpenTab, started time.Time, body string) {
	if tab.Resp == nil {
		tab.Resp = &httpx.Result{Status: 200}
		tab.RespLang = "Text"
	}
	tab.Resp.Body = []byte(body)
	tab.Resp.Duration = time.Since(started)
	tab.invalidateResponseEditor()
}

// appendWSLine 把一行 WebSocket 会话记录追加到响应体，实时展示连接与收发消息。
func appendWSLine(tab *OpenTab, started time.Time, line string) {
	if tab.Resp == nil {
		tab.Resp = &httpx.Result{Status: 101}
		tab.RespLang = "Text"
	}
	tab.Resp.Body = append(tab.Resp.Body, []byte(line+"\n")...)
	tab.Resp.Duration = time.Since(started)
	tab.invalidateResponseEditor()
}

// sendSSE：SSE 流式请求，事件逐条写入网络日志与实时响应体。
func (a *App) sendSSE(sendCtx context.Context, tab *OpenTab, req *model.Request, vars map[string]string) {
	opts := a.optionsFor(tab)
	target := resolvedURL(req, vars)
	started := time.Now()
	tab.streamStarted = started

	go func() {
		var sb strings.Builder
		err := httpx.StreamSSE(sendCtx, req, vars, opts, func(ev httpx.SSEEvent) {
			a.uiUpdate(func() {
				label := ev.Event
				if label == "" {
					label = "message"
				}
				a.log(tab, fmt.Sprintf("sse[%s]: %s", label, ev.Data))
				sb.WriteString(ev.Data)
				sb.WriteString("\n")
				updateSSEStreamResponse(tab, started, sb.String())
			})
		})
		a.uiUpdate(func() {
			if tab.Canceled {
				// 保留已收到的部分事件供查看，但状态明确标记为已取消。
				if sb.Len() > 0 {
					tab.Resp = &httpx.Result{Status: 200, Body: []byte(sb.String()), Duration: time.Since(started)}
					tab.RespLang = detectResponseLanguage("text/event-stream", tab.Resp.Body)
					tab.invalidateResponseEditor()
				}
				tab.RespErr = ""
				a.log(tab, "已取消 SSE 流")
				appendSSECancelLine(tab, started)
				a.recordHistory(started, req, target, tab.Resp, 0, time.Since(started), sb.Len(), "已取消", "text/event-stream")
				tab.finishSend()
				return
			}
			if err != nil && !strings.Contains(err.Error(), "context deadline exceeded") && !errors.Is(err, context.Canceled) {
				tab.RespErr = err.Error()
				a.recordHistory(started, req, target, nil, 0, time.Since(started), sb.Len(), err.Error(), "text/event-stream")
				tab.finishSend()
				return
			}
			if sb.Len() > 0 {
				tab.Resp = &httpx.Result{Status: 200, Body: []byte(sb.String()), Duration: time.Since(started)}
				tab.RespLang = detectResponseLanguage("text/event-stream", tab.Resp.Body)
				tab.invalidateResponseEditor()
			}
			// SSE 正常结束（含首包）记一条 200；超时视为正常收流结束，不记为失败。
			a.recordHistory(started, req, target, tab.Resp, 200, time.Since(started), sb.Len(), "", "text/event-stream")
			tab.finishSend()
		})
	}()
}

// appendSSECancelLine 在已收到事件时保留响应体，只补一行取消提示便于确认流已停止。
func appendSSECancelLine(tab *OpenTab, started time.Time) {
	if tab.Resp == nil {
		return
	}
	tab.Resp.Body = append(tab.Resp.Body, []byte("已取消 SSE 流\n")...)
	tab.Resp.Duration = time.Since(started)
	tab.invalidateResponseEditor()
}

// sendWS：WebSocket 会话，连接与收发消息实时写入网络日志与响应体。
func (a *App) sendWS(sendCtx context.Context, tab *OpenTab, req *model.Request, vars map[string]string) {
	opts := a.optionsFor(tab)
	target := resolvedURL(req, vars)
	started := time.Now()
	tab.streamStarted = started

	go func() {
		conn, err := httpx.DialWS(sendCtx, req, vars, opts)
		if err != nil {
			a.uiUpdate(func() {
				if tab.Canceled || errors.Is(err, context.Canceled) {
					tab.Canceled = true
					tab.RespErr = ""
					a.log(tab, "已取消 WebSocket")
					a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, "已取消", "")
					tab.finishSend()
					return
				}
				tab.RespErr = err.Error()
				a.log(tab, "WebSocket 连接失败："+err.Error())
				a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, err.Error(), "")
				tab.finishSend()
			})
			return
		}
		defer conn.Close()
		// 取消时关闭连接，唤醒阻塞在 Read 上的 goroutine（ctx 无 deadline 时
		// WSConn.Read 不会主动返回）。
		stopClose := make(chan struct{})
		go func() {
			select {
			case <-sendCtx.Done():
				_ = conn.Close()
			case <-stopClose:
			}
		}()
		defer close(stopClose)

		a.uiUpdate(func() {
			if tab.Canceled {
				return
			}
			tab.wsConn = conn
			a.log(tab, "WebSocket 已连接")
			appendWSLine(tab, started, "WebSocket 已连接")
			if strings.TrimSpace(tab.bodyText()) != "" {
				if err := conn.Send(tab.bodyText()); err != nil {
					a.log(tab, "发送失败："+err.Error())
					appendWSLine(tab, started, "发送失败："+err.Error())
				} else {
					a.log(tab, "→ "+tab.bodyText())
					appendWSLine(tab, started, "→ "+tab.bodyText())
				}
			}
		})

		for {
			msg, err := conn.Read(sendCtx)
			if err != nil {
				a.uiUpdate(func() {
					if tab.Canceled || errors.Is(err, context.Canceled) {
						tab.Canceled = true
						tab.RespErr = ""
						a.log(tab, "已取消 WebSocket")
						appendWSLine(tab, started, "已取消 WebSocket")
						a.recordHistory(started, req, target, nil, 0, time.Since(started), 0, "已取消", "")
						tab.finishSend()
						return
					}
					a.log(tab, "WebSocket 已断开："+err.Error())
					appendWSLine(tab, started, "WebSocket 已断开："+err.Error())
					a.recordHistory(started, req, target, nil, 101, time.Since(started), 0, "", "")
					tab.finishSend()
				})
				return
			}
			a.uiUpdate(func() {
				a.log(tab, "← "+msg)
				appendWSLine(tab, started, "← "+msg)
			})
		}
	}()
}

// requestForSend 返回发送用的请求副本：一次性应用集合级继承
// （auth / 公共请求头 / 前后置脚本），不改动编辑态。
//
// 对齐 Java 版 CollectionInheritance.apply：继承值只在副本上生效，用户保存标签时
// 写回的仍是 "Inherit auth from parent"、请求自身的 headers 与脚本，
// 否则一旦保存就会把父级内容固化进请求，父集合改配置后子请求不再跟随。
func (a *App) requestForSend(tab *OpenTab) *model.Request {
	base := tab.modelRequest()
	req, info := a.ws.ApplyInheritance(base.ID, base)
	if strings.EqualFold(strings.TrimSpace(base.AuthType), model.AuthTypeInherit) && !info.AuthConfigured {
		if !info.ChainFound {
			a.log(tab, "未找到父级集合（可能是历史重放的临时请求），已按无认证发送")
		} else {
			a.log(tab, "父级未配置认证，已按无认证发送")
		}
	}
	return req
}

// inheritedRequest 返回应用了集合级继承的请求副本，供「复制为 cURL / 导出当前请求」
// 等非发送场景复用，保证导出的命令与实际发出的请求一致。
// 与 requestForSend 的区别：不写 tab.Log（导出不该产生网络日志）。
func (a *App) inheritedRequest(r *model.Request) *model.Request {
	if r == nil {
		return nil
	}
	req, _ := a.ws.ApplyInheritance(r.ID, r)
	return req
}

// uiUpdate 把回写统一走窗口的 UI 线程；无窗口（httptest / CI）时在 headlessMu
// 保护下执行，与 View 渲染串行，避免测试中的后台 goroutine 和渲染线程并发读写状态。
func (a *App) uiUpdate(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	a.headlessMu.Lock()
	defer a.headlessMu.Unlock()
	fn()
}

// recordHistory 写一条历史并刷新视图快照。
//
// 记录完整请求（发送时的最终请求，含 BodyType/BodyLang/请求体/表单/参数/头/认证/脚本；
// 请求体超过 history.MaxBodyBytes 会截断并置 ReqTruncated）与完整响应
// （状态 / 头 / 体 / Content-Type；响响应体同样按上限截断），供重放完整回填。
func (a *App) recordHistory(started time.Time, req *model.Request, target string, res *httpx.Result, status int, d time.Duration, size int, errMsg, contentType string) {
	if a.hstore == nil {
		return
	}
	if req == nil {
		req = &model.Request{}
	}
	if target == "" {
		target = req.URL
	}
	e := history.Entry{
		Time: started, Method: req.Method, URL: target,
		Status: status, DurationMs: d.Milliseconds(), Size: int64(size),
		RespContentType: contentType, Error: errMsg,
	}
	for _, h := range req.Headers {
		if h.Enabled && h.Key != "" {
			e.ReqHeaders = append(e.ReqHeaders, history.KV{Key: h.Key, Value: h.Value})
		}
	}
	// 完整请求：浅拷贝一份再截断 body，不改发送中的对象。
	rq := *req
	body, truncated := history.CapBody(rq.Body)
	rq.Body = body
	e.ReqTruncated = truncated
	e.Request = &rq
	e.ReqBody = body

	if res != nil {
		rec := &history.RespRecord{
			Status: res.Status, ContentType: res.Headers.Get("Content-Type"),
		}
		if res.Headers != nil {
			rec.Headers = map[string][]string(res.Headers)
		}
		respBody, resTrunc := history.CapBody(string(res.Body))
		rec.Body = respBody
		rec.Truncated = resTrunc
		e.Response = rec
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
