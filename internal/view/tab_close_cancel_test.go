package view

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
)

func waitTabSendDone(t *testing.T, tab *OpenTab) {
	t.Helper()
	if tab == nil || tab.sendDone == nil {
		t.Fatal("等待请求结束失败：请求尚未开始")
	}
	select {
	case <-tab.sendDone:
	case <-time.After(3 * time.Second):
		t.Fatal("等待请求结束超时")
	}
}

// 关闭正在发送的 HTTP 标签必须取消请求，服务端应很快观察到连接取消。
func TestCloseTabCancelsHTTPRequest(t *testing.T) {
	started := make(chan struct{})
	serverDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(serverDone)
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-close-http", Name: "关闭标签取消", Method: "GET", URL: srv.URL,
	})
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
	app.CloseTab(0)
	app.headlessMu.Unlock()
	waitTabSendDone(t, tab)
	select {
	case <-serverDone:
	case <-time.After(3 * time.Second):
		t.Fatal("关闭标签后服务端请求未被取消")
	}
	if !tab.Canceled || tab.Sending {
		t.Errorf("关闭标签后请求状态不对: Canceled=%v Sending=%v", tab.Canceled, tab.Sending)
	}
	if app.TabCount() != 0 {
		t.Errorf("标签数 = %d，期望 0", app.TabCount())
	}
}

// 关闭正在接收消息的 WebSocket 标签必须关闭连接并结束后台读取。
func TestCloseTabCancelsWebSocket(t *testing.T) {
	upgrader := websocket.Upgrader{}
	connClosed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("welcome"))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				close(connClosed)
				return
			}
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-close-ws", Name: "关闭标签取消 WS", Method: "GET", URL: srv.URL,
		Protocol: "WebSocket", BodyType: "none",
	})
	tab := app.Cur()
	app.headlessMu.Lock()
	app.send(tab)
	app.headlessMu.Unlock()
	waitLogContains(t, app, "WebSocket 已连接")

	app.headlessMu.Lock()
	app.CloseTab(0)
	app.headlessMu.Unlock()
	waitTabSendDone(t, tab)
	select {
	case <-connClosed:
	case <-time.After(3 * time.Second):
		t.Fatal("关闭标签后 WebSocket 连接未断开")
	}
	if !tab.Canceled || tab.Sending {
		t.Errorf("关闭标签后 WebSocket 状态不对: Canceled=%v Sending=%v", tab.Canceled, tab.Sending)
	}
}

// 关闭全部标签 / 关闭右侧 / 关闭其他 等批量入口也要取消正在发送的请求。
func TestCloseAllTabsCancelsRunningRequests(t *testing.T) {
	started1, started2 := make(chan struct{}), make(chan struct{})
	done1, done2 := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/one":
			close(started1)
			<-r.Context().Done()
			close(done1)
		case "/two":
			close(started2)
			<-r.Context().Done()
			close(done2)
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-batch-1", Name: "批量一", Method: "GET", URL: srv.URL + "/one",
	})
	app.tabs = append(app.tabs, newTab(&model.Request{
		ID: "r-batch-2", Name: "批量二", Method: "GET", URL: srv.URL + "/two",
	}))
	t1, t2 := app.tabs[0], app.tabs[1]
	app.headlessMu.Lock()
	app.send(t1)
	app.send(t2)
	app.headlessMu.Unlock()
	for _, ch := range []chan struct{}{started1, started2} {
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("请求未发出")
		}
	}

	app.headlessMu.Lock()
	app.closeAllTabs()
	app.headlessMu.Unlock()
	waitTabSendDone(t, t1)
	waitTabSendDone(t, t2)
	for _, ch := range []chan struct{}{done1, done2} {
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("关闭全部标签后仍有请求未取消")
		}
	}
}

// SSE 交互输入发起的独立 HTTP POST 也必须随标签关闭一起取消。
func TestCloseTabCancelsSSEInteractivePost(t *testing.T) {
	streamReady := make(chan struct{})
	postStarted := make(chan struct{})
	postDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = io.ReadAll(r.Body)
			close(postStarted)
			<-r.Context().Done()
			close(postDone)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		if fl != nil {
			fl.Flush()
		}
		close(streamReady)
		<-r.Context().Done()
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-close-sse-post", Name: "关闭标签取消 SSE POST", Method: "GET", URL: srv.URL,
		Protocol: "SSE", BodyType: "none",
	})
	tab := app.Cur()
	app.headlessMu.Lock()
	app.send(tab)
	app.headlessMu.Unlock()
	select {
	case <-streamReady:
	case <-time.After(3 * time.Second):
		t.Fatal("SSE 流未建立")
	}

	app.headlessMu.Lock()
	tab.streamInput = "blocking sse post"
	app.sendStreamMessage(tab)
	app.headlessMu.Unlock()
	select {
	case <-postStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("SSE 交互 POST 未发出")
	}

	app.headlessMu.Lock()
	app.CloseTab(0)
	app.headlessMu.Unlock()
	waitTabSendDone(t, tab)
	select {
	case <-postDone:
	case <-time.After(3 * time.Second):
		t.Fatal("关闭标签后 SSE 交互 POST 未被取消")
	}
}
