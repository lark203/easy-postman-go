package view

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
)

// waitUntil 轮询等待条件成立（异步发送在 goroutine 里完成，不能靠固定 sleep 猜时机）。
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待%s超时", what)
}

// waitLogContains 等待网络日志出现指定文本。读日志时持 headlessMu，避免与后台 uiUpdate 竞争。
func waitLogContains(t *testing.T, app *App, want string) {
	t.Helper()
	waitUntil(t, "网络日志包含 "+want, func() bool {
		app.headlessMu.Lock()
		defer app.headlessMu.Unlock()
		tab := app.Cur()
		return tab != nil && strings.Contains(strings.Join(tab.Log, "\n"), want)
	})
}

// 发送中工具栏按钮由「发送」切为「取消」，点击后请求被中断，收尾状态与历史完整。
func TestSendButtonBecomesCancelAndCancelsHTTP(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r-cancel", Name: "取消验证", Method: "GET", URL: srv.URL + "/slow"})
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v, texts=%q", err, tt.Texts())
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("请求未发出")
	}

	if _, ok := tt.Find("取消"); !ok {
		t.Fatalf("发送中按钮应变为「取消」，texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v, texts=%q", err, tt.Texts())
	}
	waitSendDone(t, app)

	tab := app.Cur()
	if tab.Sending {
		t.Error("取消后 Sending 应复位")
	}
	if !tab.Canceled {
		t.Error("取消后应标记 Canceled")
	}
	if tab.Resp != nil {
		t.Errorf("取消的请求不应显示响应: %+v", tab.Resp)
	}
	if tab.RespErr != "" {
		t.Errorf("取消不是失败，RespErr 应为空: %q", tab.RespErr)
	}
	if log := strings.Join(tab.Log, "\n"); !strings.Contains(log, "已取消") {
		t.Errorf("网络日志应记录取消: %q", tab.Log)
	}
	if app.hstore == nil {
		t.Fatal("缺少历史存储")
	}
	entries := app.hstore.All()
	if len(entries) != 1 || entries[0].Status != 0 || entries[0].Error != "已取消" {
		t.Errorf("历史应记录一条取消：%+v", entries)
	}

	// 请求结束后按钮恢复为「发送」。
	tt.Frame()
	if _, ok := tt.Find("发送"); !ok {
		t.Errorf("请求结束后应恢复「发送」按钮，texts=%q", tt.Texts())
	}
	if tt.HasText("已取消") == false {
		t.Errorf("响应区应显示「已取消」，texts=%q", tt.Texts())
	}
}

// 原有发送信号仍生效：发送中再次调用 send 不会重复发起请求。
func TestSendGuardPreventsDuplicateRequest(t *testing.T) {
	var hits int32
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hits, 1) == 1 {
			close(started)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r-dup", Name: "防重复", Method: "GET", URL: srv.URL})
	tab := app.Cur()
	app.headlessMu.Lock()
	app.send(tab)
	app.headlessMu.Unlock()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("请求未发出")
	}

	app.headlessMu.Lock()
	app.send(tab)
	app.headlessMu.Unlock()
	time.Sleep(30 * time.Millisecond)
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("发送中再次 send 不应重复请求，实际请求 %d 次", got)
	}

	app.headlessMu.Lock()
	app.cancelSend(tab)
	app.headlessMu.Unlock()
	waitSendDone(t, app)
	if !tab.Canceled {
		t.Error("取消后应标记 Canceled")
	}
}

// SSE 流式请求取消后保留已收到的事件，并记录为已取消。
func TestCancelSSEKeepsPartialEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "event: message\ndata: hello\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-sse", Name: "SSE取消", Method: "GET", URL: srv.URL, Protocol: "SSE",
	})
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v, texts=%q", err, tt.Texts())
	}
	waitLogContains(t, app, "sse[message]: hello")
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v, texts=%q", err, tt.Texts())
	}
	waitSendDone(t, app)

	tab := app.Cur()
	if !tab.Canceled || tab.Sending {
		t.Errorf("SSE 取消状态不对: Canceled=%v Sending=%v", tab.Canceled, tab.Sending)
	}
	if tab.Resp == nil || !strings.Contains(string(tab.Resp.Body), "hello") {
		t.Errorf("取消后应保留已收到的事件: %+v", tab.Resp)
	}
	if tab.RespErr != "" {
		t.Errorf("SSE 取消 RespErr 应为空: %q", tab.RespErr)
	}
	if log := strings.Join(tab.Log, "\n"); !strings.Contains(log, "已取消 SSE 流") {
		t.Errorf("网络日志应记录 SSE 取消: %q", tab.Log)
	}
}

// WebSocket 会话取消时关闭连接并唤醒阻塞读取。
func TestCancelWebSocket(t *testing.T) {
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-ws", Name: "WS取消", Method: "GET", URL: srv.URL, Protocol: "WebSocket",
	})
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v, texts=%q", err, tt.Texts())
	}
	waitLogContains(t, app, "WebSocket 已连接")
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v, texts=%q", err, tt.Texts())
	}
	waitSendDone(t, app)

	tab := app.Cur()
	if !tab.Canceled || tab.Sending {
		t.Errorf("WebSocket 取消状态不对: Canceled=%v Sending=%v", tab.Canceled, tab.Sending)
	}
	if tab.RespErr != "" {
		t.Errorf("WebSocket 取消 RespErr 应为空: %q", tab.RespErr)
	}
	if log := strings.Join(tab.Log, "\n"); !strings.Contains(log, "已取消 WebSocket") {
		t.Errorf("网络日志应记录 WebSocket 取消: %q", tab.Log)
	}
}
