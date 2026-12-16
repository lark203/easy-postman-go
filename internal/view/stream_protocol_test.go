package view

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 协议选择必须随保存 / 标签快照一起持久化，否则 SSE / WebSocket 请求重启后会退回 HTTP。
func TestProtocolPersistsOnSaveAndTabSnapshot(t *testing.T) {
	for _, proto := range []string{"SSE", "WebSocket"} {
		t.Run(proto, func(t *testing.T) {
			ws := tempWS(t)
			ws.Collections = []*model.Node{{
				Type: "group", ID: "g-proto", Name: "协议测试",
				Children: []*model.Node{{
					Type: "request", Data: &model.Request{
						ID: "r-proto-" + proto, Name: "协议请求",
						Method: "GET", URL: "https://example.com", Protocol: proto,
					},
				}},
			}}
			app := New(ws)
			tree := ws.FindRequest("r-proto-" + proto)
			app.tabs = []*OpenTab{newTab(tree)}
			app.active = 0
			if app.Cur().Protocol != proto {
				t.Fatalf("标签协议 = %q, 期望 %q", app.Cur().Protocol, proto)
			}
			if err := app.SaveCurrentTab(); err != nil {
				t.Fatalf("保存失败: %v", err)
			}
			if tree.Protocol != proto {
				t.Errorf("保存后集合树协议 = %q, 期望 %q", tree.Protocol, proto)
			}
			reopened, err := workspace.Open(ws.Dir)
			if err != nil {
				t.Fatal(err)
			}
			got := reopened.FindRequest("r-proto-" + proto)
			if got == nil || got.Protocol != proto {
				t.Errorf("重新打开后协议 = %+v, 期望 %q", got, proto)
			}
			snap := app.snapshotTabs()
			if len(snap.Tabs) != 1 || snap.Tabs[0].Req == nil || snap.Tabs[0].Req.Protocol != proto {
				t.Errorf("标签快照丢失协议: %+v", snap.Tabs)
			}
			if restored := newTab(snap.Tabs[0].Req); restored.Protocol != proto {
				t.Errorf("从快照恢复协议 = %q, 期望 %q", restored.Protocol, proto)
			}
		})
	}
}

// SSE 正常收流：每条事件的 data 都写入网络日志，结束后生成响应体。
func TestSSEStreamReceivesEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: tick\ndata: {\"seq\":1}\n\n")
		if fl != nil {
			fl.Flush()
		}
		_, _ = fmt.Fprint(w, "id: 2\nevent: tick\ndata: {\"seq\":2}\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-sse-ok", Name: "SSE 收流", Method: "GET", URL: srv.URL, Protocol: "SSE",
	})
	app.headlessMu.Lock()
	app.send(app.Cur())
	app.headlessMu.Unlock()
	waitSendDone(t, app)

	tab := app.Cur()
	if tab.RespErr != "" {
		t.Fatalf("SSE 不应失败: %s", tab.RespErr)
	}
	if tab.Resp == nil || tab.Resp.Status != 200 {
		t.Fatalf("SSE 结束后应生成 200 响应: %+v", tab.Resp)
	}
	body := string(tab.Resp.Body)
	if !strings.Contains(body, `{"seq":1}`) || !strings.Contains(body, `{"seq":2}`) {
		t.Errorf("SSE 响应体缺少事件数据: %q", body)
	}
	log := strings.Join(tab.Log, "\n")
	if !strings.Contains(log, `sse[tick]: {"seq":1}`) || !strings.Contains(log, `sse[tick]: {"seq":2}`) {
		t.Errorf("SSE 网络日志缺少事件: %q", tab.Log)
	}
}

// SSE 流未结束时响应体也必须实时出现已收到的事件，而不是等服务端关闭连接后才显示。
func TestSSEStreamsLiveWhileSending(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: tick\ndata: {\"seq\":1}\n\n")
		if fl != nil {
			fl.Flush()
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-sse-live", Name: "SSE 实时", Method: "GET", URL: srv.URL, Protocol: "SSE",
	})
	app.headlessMu.Lock()
	app.send(app.Cur())
	app.headlessMu.Unlock()

	waitUntil(t, "SSE 实时响应", func() bool {
		app.headlessMu.Lock()
		defer app.headlessMu.Unlock()
		tab := app.Cur()
		return tab.Sending && tab.Resp != nil && strings.Contains(string(tab.Resp.Body), `"seq":1`)
	})
	unblock()
	waitSendDone(t, app)
}

// WebSocket 正常会话：连接后发送请求体、接收服务端欢迎消息与回显。
func TestWebSocketEchoRoundTrip(t *testing.T) {
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("welcome"))
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.WriteMessage(mt, data)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-ws-echo", Name: "WS 回声", Method: "GET", URL: srv.URL + "/ws/echo",
		Protocol: "WebSocket", BodyType: "raw", Body: `{"hello":"ws"}`, BodyLang: "JSON",
	})
	app.headlessMu.Lock()
	app.send(app.Cur())
	app.headlessMu.Unlock()
	waitLogContains(t, app, "← welcome")
	waitLogContains(t, app, `→ {"hello":"ws"}`)
	waitLogContains(t, app, `← {"hello":"ws"}`)

	// 连接仍然打开时，响应体应已实时展示会话记录。
	app.headlessMu.Lock()
	tab := app.Cur()
	liveBody, liveSending := "", tab.Sending
	if tab.Resp != nil {
		liveBody = string(tab.Resp.Body)
	}
	app.headlessMu.Unlock()
	if !liveSending {
		t.Error("连接未断开前 Sending 应保持 true")
	}
	for _, want := range []string{"WebSocket 已连接", `→ {"hello":"ws"}`, `← {"hello":"ws"}`} {
		if !strings.Contains(liveBody, want) {
			t.Errorf("实时响应体缺少 %q: %q", want, liveBody)
		}
	}

	app.headlessMu.Lock()
	app.cancelSend(app.Cur())
	app.headlessMu.Unlock()
	waitSendDone(t, app)
	tab = app.Cur()
	if !tab.Canceled || tab.Sending {
		t.Errorf("取消后状态不对: Canceled=%v Sending=%v", tab.Canceled, tab.Sending)
	}
	if tab.RespErr != "" {
		t.Errorf("取消不是失败，RespErr 应为空: %q", tab.RespErr)
	}
	if tab.Resp == nil || !strings.Contains(string(tab.Resp.Body), "已取消 WebSocket") {
		t.Errorf("取消后响应体应保留会话记录并标记取消: %+v", tab.Resp)
	}
}

// 针对正在运行的 Gin 演示服务做联调；默认跳过，设置 EASYPOSTMAN_STREAM_BASE_URL 后启用。
func TestStreamProtocolsAgainstLocalService(t *testing.T) {
	base := strings.TrimSpace(os.Getenv("EASYPOSTMAN_STREAM_BASE_URL"))
	if base == "" {
		t.Skip("未设置 EASYPOSTMAN_STREAM_BASE_URL，跳过 SSE / WebSocket 联调")
	}
	base = strings.TrimRight(base, "/")

	t.Run("SSE", func(t *testing.T) {
		app := appWithTab(t, &model.Request{
			ID: "it-sse", Name: "SSE 联调", Method: "GET", URL: base + "/sse/events",
			Protocol: "SSE",
			Params: []model.KV{
				{Enabled: true, Key: "count", Value: "3"},
				{Enabled: true, Key: "interval_ms", Value: "10"},
			},
		})
		app.headlessMu.Lock()
		app.send(app.Cur())
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		tab := app.Cur()
		if tab.RespErr != "" {
			t.Fatalf("SSE 联调失败: %s", tab.RespErr)
		}
		if tab.Resp == nil || !strings.Contains(string(tab.Resp.Body), `"seq":3`) {
			t.Errorf("SSE 联调响应缺少第 3 条事件: %+v", tab.Resp)
		}
		if log := strings.Join(tab.Log, "\n"); !strings.Contains(log, "sse[tick]") {
			t.Errorf("SSE 联调日志缺少事件: %q", tab.Log)
		}
	})

	t.Run("WebSocket", func(t *testing.T) {
		app := appWithTab(t, &model.Request{
			ID: "it-ws", Name: "WS 联调", Method: "GET", URL: base + "/ws/echo",
			Protocol: "WebSocket", BodyType: "raw", Body: `{"type":"ping"}`, BodyLang: "JSON",
		})
		app.headlessMu.Lock()
		app.send(app.Cur())
		app.headlessMu.Unlock()
		waitLogContains(t, app, `"type":"welcome"`)
		waitLogContains(t, app, `← {"type":"ping"}`)
		app.headlessMu.Lock()
		app.cancelSend(app.Cur())
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		tab := app.Cur()
		if !tab.Canceled || tab.RespErr != "" {
			t.Errorf("WebSocket 联调状态不对: Canceled=%v RespErr=%q", tab.Canceled, tab.RespErr)
		}
	})
}

// 针对正在运行的 Gin 演示服务验证 SSE / WebSocket 交互输入；默认跳过。
func TestStreamInteractionAgainstLocalService(t *testing.T) {
	base := strings.TrimSpace(os.Getenv("EASYPOSTMAN_STREAM_BASE_URL"))
	if base == "" {
		t.Skip("未设置 EASYPOSTMAN_STREAM_BASE_URL，跳过流式交互联调")
	}
	base = strings.TrimRight(base, "/")

	t.Run("WebSocket 交互输入", func(t *testing.T) {
		app := appWithTab(t, &model.Request{
			ID: "it-ws-io", Name: "WS 交互联调", Method: "GET", URL: base + "/ws/echo",
			Protocol: "WebSocket", BodyType: "none",
		})
		app.headlessMu.Lock()
		app.send(app.Cur())
		app.headlessMu.Unlock()
		waitLogContains(t, app, `"type":"welcome"`)
		app.headlessMu.Lock()
		tab := app.Cur()
		tab.streamInput = "interactive ws from EasyPostman"
		app.sendStreamMessage(tab)
		app.headlessMu.Unlock()
		waitLogContains(t, app, "← interactive ws from EasyPostman")
		app.headlessMu.Lock()
		app.cancelSend(tab)
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		if !tab.Canceled {
			t.Error("取消后应标记 Canceled")
		}
	})

	t.Run("SSE 交互输入", func(t *testing.T) {
		app := appWithTab(t, &model.Request{
			ID: "it-sse-io", Name: "SSE 交互联调", Method: "GET", URL: base + "/sse/events",
			Protocol: "SSE", BodyType: "none",
			Params: []model.KV{
				{Enabled: true, Key: "count", Value: "0"},
				{Enabled: true, Key: "interval_ms", Value: "1000"},
			},
		})
		app.headlessMu.Lock()
		app.send(app.Cur())
		app.headlessMu.Unlock()
		waitLogContains(t, app, "sse[tick]")
		app.headlessMu.Lock()
		tab := app.Cur()
		tab.streamInput = "interactive sse from EasyPostman"
		app.sendStreamMessage(tab)
		app.headlessMu.Unlock()
		waitLogContains(t, app, "sse[client]")
		waitLogContains(t, app, "interactive sse from EasyPostman")
		waitUntil(t, "SSE POST 发送完成", func() bool {
			app.headlessMu.Lock()
			defer app.headlessMu.Unlock()
			return tab.streamInputMsg == "已发送"
		})
		app.headlessMu.Lock()
		app.cancelSend(tab)
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		if !tab.Canceled {
			t.Error("取消后应标记 Canceled")
		}
	})
}

// 直接读取 EasyPostman 工作区里新增的 SSE / WebSocket 请求并发送，验证请求配置本身可用。
// 默认跳过；设置 EASYPOSTMAN_STREAM_WORKSPACE 指向工作区目录后启用（会把工作区复制到临时目录，不改原文件）。
func TestWorkspaceStreamRequestsAgainstService(t *testing.T) {
	wsDir := strings.TrimSpace(os.Getenv("EASYPOSTMAN_STREAM_WORKSPACE"))
	if wsDir == "" {
		t.Skip("未设置 EASYPOSTMAN_STREAM_WORKSPACE，跳过工作区 SSE / WebSocket 请求联调")
	}
	tmp := t.TempDir()
	for _, name := range []string{"collections.json", "environments.json"} {
		data, err := os.ReadFile(filepath.Join(wsDir, name))
		if err != nil {
			t.Fatalf("读取工作区 %s 失败: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	app := New(ws)
	send := func(t *testing.T, id string) *OpenTab {
		t.Helper()
		req := ws.FindRequest(id)
		if req == nil {
			t.Fatalf("工作区缺少请求 %s", id)
		}
		app.OpenRequest(req)
		tab := app.Cur()
		if tab.Protocol != req.Protocol {
			t.Fatalf("请求 %s 协议 = %q, 期望 %q", id, tab.Protocol, req.Protocol)
		}
		app.headlessMu.Lock()
		app.send(tab)
		app.headlessMu.Unlock()
		return tab
	}

	t.Run("SSE 事件流（5 条）", func(t *testing.T) {
		tab := send(t, "demo-sse-events")
		waitSendDone(t, app)
		if tab.RespErr != "" {
			t.Fatalf("SSE 失败: %s", tab.RespErr)
		}
		if tab.Resp == nil || !strings.Contains(string(tab.Resp.Body), `"seq":5`) {
			t.Errorf("SSE 响应缺少第 5 条事件: %+v", tab.Resp)
		}
		if log := strings.Join(tab.Log, "\n"); !strings.Contains(log, "sse[tick]") {
			t.Errorf("SSE 日志缺少 tick 事件: %q", tab.Log)
		}
	})

	t.Run("SSE 持续流（手动取消）", func(t *testing.T) {
		tab := send(t, "demo-sse-infinite")
		waitLogContains(t, app, "sse[tick]")
		app.headlessMu.Lock()
		app.cancelSend(tab)
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		if !tab.Canceled || tab.RespErr != "" {
			t.Errorf("SSE 取消状态不对: Canceled=%v RespErr=%q", tab.Canceled, tab.RespErr)
		}
	})

	t.Run("WebSocket 连接（接收欢迎消息）", func(t *testing.T) {
		tab := send(t, "demo-ws-connect")
		waitLogContains(t, app, `"type":"welcome"`)
		app.headlessMu.Lock()
		app.cancelSend(tab)
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		if !tab.Canceled || tab.RespErr != "" {
			t.Errorf("WebSocket 取消状态不对: Canceled=%v RespErr=%q", tab.Canceled, tab.RespErr)
		}
	})

	t.Run("WebSocket 发送消息（回声）", func(t *testing.T) {
		tab := send(t, "demo-ws-echo")
		waitLogContains(t, app, `→ {"type":"message","text":"hello EasyPostman"}`)
		waitLogContains(t, app, `← {"type":"message","text":"hello EasyPostman"}`)
		app.headlessMu.Lock()
		app.cancelSend(tab)
		app.headlessMu.Unlock()
		waitSendDone(t, app)
		if !tab.Canceled || tab.RespErr != "" {
			t.Errorf("WebSocket 取消状态不对: Canceled=%v RespErr=%q", tab.Canceled, tab.RespErr)
		}
	})
}
