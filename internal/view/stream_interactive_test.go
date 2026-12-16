package view

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
)

// WebSocket 连接期间在响应区输入消息并点发送：同一连接上持续收发，而不是重新发起请求。
func TestWebSocketInteractiveSendViaUI(t *testing.T) {
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("welcome"))
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_ = conn.WriteMessage(mt, data)
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-ws-input", Name: "WS 交互", Method: "GET", URL: srv.URL,
		Protocol: "WebSocket", BodyType: "none",
	})
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v, texts=%q", err, tt.Texts())
	}
	waitLogContains(t, app, "WebSocket 已连接")
	waitLogContains(t, app, "← welcome")
	tt.Frame()

	if _, ok := tt.Find("流式消息输入框"); !ok {
		t.Fatalf("连接期间应显示消息输入框, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("发送消息"); !ok {
		t.Fatalf("连接期间应显示发送消息按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("流式消息输入框"); err != nil {
		t.Fatalf("聚焦消息输入框失败: %v", err)
	}
	tt.Type("hello from input")
	if !tt.HasText("待发送") {
		t.Errorf("输入消息后应显示「待发送」，texts=%q", tt.Texts())
	}
	if err := tt.Click("发送消息"); err != nil {
		t.Fatalf("点击发送消息失败: %v, texts=%q", err, tt.Texts())
	}
	waitLogContains(t, app, "→ hello from input")
	waitLogContains(t, app, "← hello from input")

	app.headlessMu.Lock()
	tab := app.Cur()
	body, sending := "", tab.Sending
	input, status := tab.streamInput, tab.streamInputMsg
	if tab.Resp != nil {
		body = string(tab.Resp.Body)
	}
	app.headlessMu.Unlock()
	if !sending {
		t.Error("交互发送不应结束 WebSocket 连接")
	}
	if !strings.Contains(body, "→ hello from input") || !strings.Contains(body, "← hello from input") {
		t.Errorf("响应体缺少交互收发记录: %q", body)
	}
	if input != "" {
		t.Errorf("发送成功后输入框应清空，实际 %q", input)
	}
	if status != "已发送" {
		t.Errorf("发送成功后状态 = %q，期望「已发送」", status)
	}
	tt.Frame()
	if !tt.HasText("已发送") {
		t.Errorf("发送成功后界面应显示「已发送」，texts=%q", tt.Texts())
	}
	// 输入框为空时不能发送：直接调用发送逻辑也不应产生新的发送日志。
	logsBefore := len(tab.Log)
	app.headlessMu.Lock()
	app.sendStreamMessage(tab)
	app.headlessMu.Unlock()
	if len(tab.Log) != logsBefore {
		t.Errorf("空输入不应发送消息，新增日志: %v", tab.Log[logsBefore:])
	}

	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v, texts=%q", err, tt.Texts())
	}
	waitSendDone(t, app)
	if !app.Cur().Canceled {
		t.Error("取消后应标记 Canceled")
	}
}

// SSE 交互：流保持打开时，通过独立 HTTP POST 向同一地址发送消息，服务端广播后从事件流接收。
func TestSSEInteractiveSendViaPOST(t *testing.T) {
	messages := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			messages <- strings.TrimSpace(string(body))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		if fl != nil {
			fl.Flush()
		}
		for {
			select {
			case msg := <-messages:
				_, _ = fmt.Fprintf(w, "event: client\ndata: %s\n\n", msg)
				if fl != nil {
					fl.Flush()
				}
			case <-r.Context().Done():
				return
			}
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-sse-input", Name: "SSE 交互", Method: "GET", URL: srv.URL,
		Protocol: "SSE", BodyType: "none",
	})
	app.headlessMu.Lock()
	app.send(app.Cur())
	app.headlessMu.Unlock()
	app.headlessMu.Lock()
	tab := app.Cur()
	tab.streamInput = "hello from sse input"
	app.sendStreamMessage(tab)
	app.headlessMu.Unlock()

	waitLogContains(t, app, "sse[client]: hello from sse input")
	waitLogContains(t, app, "POST "+srv.URL+" → 200")
	app.headlessMu.Lock()
	status := tab.streamInputMsg
	input := tab.streamInput
	app.cancelSend(tab)
	app.headlessMu.Unlock()
	waitSendDone(t, app)
	if status != "已发送" {
		t.Errorf("发送状态 = %q，期望「已发送」", status)
	}
	if input != "" {
		t.Errorf("发送成功后输入框应清空，实际 %q", input)
	}
	if !tab.Canceled {
		t.Error("取消后应标记 Canceled")
	}
}
