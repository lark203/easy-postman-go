package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/cookies"
	"easy-postman-go/internal/model"
)

// 单请求 Cookie Jar 开关：默认开启（自动回写 + 自动携带），关闭后既不回写也不携带；
// 开关写回 cookieJarEnabled，重开标签/保存后保持。
func TestCookieJarPerRequestToggle(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "leo_jar", Value: "1", Path: "/", MaxAge: 3600})
			_, _ = w.Write([]byte("ok"))
		case "/echo":
			mu.Lock()
			seen = append(seen, r.Header.Get("Cookie"))
			mu.Unlock()
			_, _ = w.Write([]byte("ok"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r-jar", Name: "r", Method: "GET", URL: srv.URL + "/set", BodyType: "none"})
	tab := app.Cur()
	if !tab.CookieJar {
		t.Fatal("Cookie Jar 默认应开启")
	}
	app.send(tab)
	waitHistoryCount(t, app, 1)
	waitCookieCount(t, app, 1) // Set-Cookie 自动回写

	// 关闭：回显接口收不到手动存在的 Cookie。
	if err := app.cookieStore.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := app.cookieStore.Add(cookies.Entry{Name: "manual", Value: "1", Domain: "127.0.0.1", Path: "/"}); err != nil {
		t.Fatal(err)
	}
	tab.CookieJar = false
	tab.URL = srv.URL + "/echo"
	app.send(tab)
	waitHistoryCount(t, app, 2)
	mu.Lock()
	got := seen[len(seen)-1]
	mu.Unlock()
	if got != "" {
		t.Errorf("关闭 Cookie Jar 后不应自动携带 Cookie: %q", got)
	}

	// 关闭时也不回写响应 Cookie。
	_ = app.cookieStore.Clear()
	tab.URL = srv.URL + "/set"
	app.send(tab)
	waitHistoryCount(t, app, 3)
	if app.cookieStore.Len() != 0 {
		t.Errorf("关闭 Cookie Jar 后不应回写 Cookie: %d 条", app.cookieStore.Len())
	}

	// 模型写回与重新打开标签恢复关闭状态。
	m := tab.modelRequest()
	if m.CookieJarEnabled == nil || *m.CookieJarEnabled {
		t.Fatalf("cookieJarEnabled 未写回 false: %+v", m.CookieJarEnabled)
	}
	if t2 := newTab(m); t2.CookieJar {
		t.Error("重开标签未恢复关闭状态")
	}

	// 重新开启：自动回写并携带。
	tab.CookieJar = true
	tab.URL = srv.URL + "/set"
	app.send(tab)
	waitHistoryCount(t, app, 4)
	waitCookieCount(t, app, 1)

	tab.URL = srv.URL + "/echo"
	app.send(tab)
	waitHistoryCount(t, app, 5)
	mu.Lock()
	got = seen[len(seen)-1]
	mu.Unlock()
	if !strings.Contains(got, "leo_jar=1") {
		t.Errorf("重新开启后未自动携带 Cookie: %q", got)
	}
	if m2 := tab.modelRequest(); m2.CookieJarEnabled == nil || !*m2.CookieJarEnabled {
		t.Error("开启状态未写回 cookieJarEnabled=true")
	}
}

// 请求「设置」页签提供「启用 Cookie Jar」开关，点击后状态切换并标记未保存。
func TestSettingsPaneHasCookieJarToggle(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r-ui", Name: "r", Method: "GET", URL: "https://x.test"})
	tab := app.Cur()
	tab.Tab = 6
	tt := ui.NewTester(app.View, 1200, 1000)
	if !tt.HasText("启用 Cookie Jar") {
		t.Fatalf("设置页签缺少 Cookie Jar 开关, texts=%q", tt.Texts())
	}
	if err := tt.Click("启用 Cookie Jar"); err != nil {
		t.Fatalf("点击 Cookie Jar 开关失败: %v", err)
	}
	tt.Frame()
	if tab.CookieJar {
		t.Error("点击后 Cookie Jar 应关闭")
	}
	if !tab.Dirty() {
		t.Error("切换 Cookie Jar 后应标记未保存")
	}
}
