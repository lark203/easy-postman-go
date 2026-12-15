package view

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
)

// waitHistoryCount 等待异步发送回写完成；发送在 goroutine 里，不能用固定 sleep 猜时机。
func waitHistoryCount(t *testing.T, app *App, want int) {
	t.Helper()
	waitSendDone(t, app)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if app.HistoryCount() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待历史条数 %d 超时，当前 %d", want, app.HistoryCount())
}

func appWithTab(t *testing.T, r *model.Request) *App {
	t.Helper()
	app := New(tempWS(t))
	app.tabs = []*OpenTab{newTab(r)}
	app.active = 0
	return app
}

// 通过界面上的「发送」按钮触发一次真实请求，历史必须 +1 且持久化。
func TestSendButtonWritesHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-hist", Name: "历史验证", Method: "GET", URL: srv.URL + "/ping",
		Headers: []model.KV{{Enabled: true, Key: "X-Test", Value: "abc"}},
	})

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击「发送」失败: %v, texts=%q", err, tt.Texts())
	}
	waitHistoryCount(t, app, 1)

	e := app.hstore.All()[0]
	if e.Status != 200 || e.Method != "GET" || e.URL != srv.URL+"/ping" {
		t.Errorf("记录内容不对: %+v", e)
	}
	if e.RespContentType != "application/json" {
		t.Errorf("响应类型未记录: %q", e.RespContentType)
	}
	if len(e.ReqHeaders) != 1 || e.ReqHeaders[0].Key != "X-Test" || e.ReqHeaders[0].Value != "abc" {
		t.Errorf("请求头摘要未记录: %+v", e.ReqHeaders)
	}
	if e.Error != "" || e.Time.IsZero() || e.ID == "" {
		t.Errorf("成功记录不应带错误摘要，且必须有时间与 ID: %+v", e)
	}

	// 进程重启后仍在（重新 Open 同一工作区目录）。
	re, err := history.Open(app.ws.Dir, history.DefaultCap)
	if err != nil {
		t.Fatal(err)
	}
	if re.Len() != 1 {
		t.Errorf("重启后历史条数 = %d", re.Len())
	}
}

// 发送失败也要留痕：status=0 + 错误摘要，而不是静默跳过。
func TestFailedSendWritesHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	dead := srv.URL + "/dead"
	srv.Close() // 关闭后该地址必定连接失败

	app := appWithTab(t, &model.Request{ID: "r-fail", Name: "失败请求", Method: "GET", URL: dead})
	app.send(app.Cur())
	waitHistoryCount(t, app, 1)

	e := app.hstore.All()[0]
	if e.Status != 0 {
		t.Errorf("失败记录 status = %d，期望 0", e.Status)
	}
	if e.Error == "" {
		t.Error("失败记录缺少错误摘要")
	}
	if e.URL != dead {
		t.Errorf("失败记录 URL = %q", e.URL)
	}
}

// SSE 收流结束也要记一条（清单要求「SSE 完成首包」有记录）。
func TestSSEWritesHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: hello\n\n"))
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r-sse", Name: "SSE 请求", Method: "GET", URL: srv.URL})
	app.Cur().Protocol = "SSE"
	app.send(app.Cur())
	waitHistoryCount(t, app, 1)

	e := app.hstore.All()[0]
	if e.Status != 200 || e.Error != "" {
		t.Errorf("SSE 记录不对: %+v", e)
	}
	if e.RespContentType != "text/event-stream" || e.Size == 0 {
		t.Errorf("SSE 未记录内容类型或大小: %q / %d", e.RespContentType, e.Size)
	}
}

// 历史页刷新后立即能看到刚写入的记录（视图快照与 store 同步）。
func TestHistoryPageShowsRecord(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	app.recordHistory(time.Now(), app.Cur().modelRequest(), "", nil, 200, 12*time.Millisecond, 42, "", "application/json")
	app.page = PageHistory

	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("请求历史") {
		t.Fatalf("历史页未渲染, texts=%q", tt.Texts())
	}
	if !tt.HasText("https://x.test/a") {
		t.Errorf("历史页未显示 URL, texts=%q", tt.Texts())
	}
	if !tt.HasText("200") {
		t.Errorf("历史页未显示状态码, texts=%q", tt.Texts())
	}
}
