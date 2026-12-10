package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/cookies"
	"easy-postman-go/internal/model"
)

func waitCookieCount(t *testing.T, app *App, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if app.cookieStore.Len() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待 Cookie 条数 %d 超时，当前 %d", want, app.cookieStore.Len())
}

// 新增 → 编辑 → 删除 → 清空（二次确认）全链路都落到持久化 store。
func TestCookieManagerAddEditDeleteClear(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r0", Name: "r0", Method: "GET", URL: "https://example.com/api"})
	app.cookiesOpen = true

	app.startNewCookie()
	if app.cookieEditKey != "new" || app.cookieForm.Domain != "example.com" {
		t.Fatalf("新增未预填域名: key=%q form=%+v", app.cookieEditKey, app.cookieForm)
	}
	app.cookieForm.Name, app.cookieForm.Value = "token", "v1"
	app.saveCookieForm()
	if app.cookieStore.Len() != 1 {
		t.Fatalf("新增后条数 = %d", app.cookieStore.Len())
	}
	v := app.currentCookies()[0]
	if v.Name != "token" || v.Value != "v1" || v.Domain != "example.com" || v.Path != "/" {
		t.Fatalf("新增内容不对: %+v", v)
	}

	// 编辑：选中后带出原值，改值后覆盖而非新增。
	app.cookieSel = v.key()
	app.editSelectedCookie()
	if app.cookieEditKey != v.key() || app.cookieForm.Value != "v1" {
		t.Fatalf("编辑未带出原值: key=%q form=%+v", app.cookieEditKey, app.cookieForm)
	}
	app.cookieForm.Value = "v2"
	app.saveCookieForm()
	if app.cookieStore.Len() != 1 || app.currentCookies()[0].Value != "v2" {
		t.Errorf("编辑未覆盖: %+v", app.currentCookies())
	}

	// 删除单条立即生效。
	app.cookieSel = app.currentCookies()[0].key()
	app.deleteSelectedCookie()
	if app.cookieStore.Len() != 0 {
		t.Errorf("删除后仍有 %d 条", app.cookieStore.Len())
	}

	// 清空需要二次确认：取消不生效、确定才清空。
	_ = app.cookieStore.Add(cookies.Entry{Name: "a", Value: "1", Domain: "example.com", Path: "/"})
	_ = app.cookieStore.Add(cookies.Entry{Name: "b", Value: "2", Domain: "example.com", Path: "/"})
	app.cookieConfirmClear = true
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("确定清空全部 Cookie？") {
		t.Fatalf("清空确认框未渲染, texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if app.cookieStore.Len() != 2 {
		t.Errorf("取消后条数 = %d，期望 2", app.cookieStore.Len())
	}

	app.cookieConfirmClear = true
	tt2 := ui.NewTester(app.View, 1000, 640)
	if err := tt2.Click("确定"); err != nil {
		t.Fatalf("点击确定失败: %v", err)
	}
	if app.cookieStore.Len() != 0 {
		t.Errorf("确认后条数 = %d，期望 0", app.cookieStore.Len())
	}
}

// 弹窗的工具栏、搜索、表单控件都要真的渲染且不越界。
func TestCookieManagerRenders(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r0", Name: "r0", Method: "GET", URL: "https://example.com/api"})
	app.cookiesOpen = true
	_ = app.cookieStore.Add(cookies.Entry{Name: "shown", Value: "yes", Domain: "example.com", Path: "/"})

	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("Cookie 管理器") || !tt.HasText("shown") {
		t.Fatalf("弹窗或列表未渲染, texts=%q", tt.Texts())
	}
	for _, label := range []string{"搜索 Cookie", "新增 Cookie", "编辑 Cookie", "删除 Cookie", "刷新"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("工具栏缺少 %q", label)
		}
	}
	if err := tt.Click("新增 Cookie"); err != nil {
		t.Fatalf("点击新增失败: %v", err)
	}
	if app.cookieEditKey != "new" {
		t.Error("点击新增未打开表单")
	}
	tt2 := ui.NewTester(app.View, 1000, 640)
	r, ok := tt2.Find("Cookie 名称")
	if !ok {
		t.Errorf("表单缺少名称输入框, texts=%q", tt2.Texts())
	} else if r.W < 80 || r.H < 16 || r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 640 {
		t.Errorf("表单输入框越界或过小: %+v", r)
	}

	// 搜索过滤后空态文案正确。
	app.cookiesQuery = "zzz-not-exist"
	tt3 := ui.NewTester(app.View, 1000, 640)
	if !tt3.HasText("暂无 Cookie") || tt3.HasText("shown") {
		t.Errorf("搜索未过滤列表, texts=%q", tt3.Texts())
	}
}

// T3.3：真实发送触发 Set-Cookie 写回，管理器立即可见，第二次请求自动带上。
func TestCookieWriteBackThroughSend(t *testing.T) {
	var mu sync.Mutex
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc-123", Path: "/", MaxAge: 3600})
			_, _ = w.Write([]byte("ok"))
		case "/check":
			mu.Lock()
			seen = r.Header.Get("Cookie")
			mu.Unlock()
			_, _ = w.Write([]byte("ok"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: srv.URL + "/set"})
	app.send(app.Cur())
	// 先等第一次发送完整回写（history 在 uiUpdate 末尾，此时 Sending 已复位），
	// 否则第二次 send 会被「正在发送中」挡掉。
	waitHistoryCount(t, app, 1)
	waitCookieCount(t, app, 1)

	views := app.currentCookies()
	if len(views) != 1 || views[0].Name != "sid" || views[0].Value != "abc-123" {
		t.Fatalf("响应写回后管理器不可见: %+v", views)
	}
	if views[0].Session {
		t.Error("带 Max-Age 的 Cookie 不应是会话 Cookie")
	}

	app.Cur().URL = srv.URL + "/check"
	app.send(app.Cur())
	// 等待第二次请求完成（历史会再 +1）。
	waitHistoryCount(t, app, 2)
	mu.Lock()
	got := seen
	mu.Unlock()
	if !strings.Contains(got, "sid=abc-123") {
		t.Errorf("第二次请求未自动带上 Cookie: %q", got)
	}

	// 重启应用后 Cookie 仍在（持久化生效）。
	re := New(app.ws)
	if len(re.currentCookies()) != 1 || re.currentCookies()[0].Name != "sid" {
		t.Errorf("重启后 Cookie 丢失: %+v", re.currentCookies())
	}
}
