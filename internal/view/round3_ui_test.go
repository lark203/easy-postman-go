package view

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/cookies"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// 1. 标签栏不再有独立的「新建请求」按钮；下拉面板底部仍有新建入口。
func TestTabBarHasNoStandaloneNewRequestButton(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r-tab", Name: "请求", Method: "GET", URL: "https://x.test"})
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("新建请求"); ok {
		t.Error("标签栏不应再显示独立的「新建请求」按钮")
	}
	if err := tt.Click("标签列表"); err != nil {
		t.Fatalf("点击标签列表失败: %v", err)
	}
	if _, ok := tt.Find("下拉新建请求"); !ok {
		t.Fatalf("下拉面板底部仍应有新建请求入口, texts=%q", tt.Texts())
	}
}

// 2. 响应测试表格：异常信息列吃满剩余宽度，长文本自动换行；响应头长值同样换行。
func TestLongCellTextWrapsInResponseTables(t *testing.T) {
	longMsg := strings.Repeat("这是一个很长的异常信息用于测试自动换行-", 12)
	app := appWithTab(t, &model.Request{ID: "r-tbl", Name: "表格", Method: "GET", URL: "https://x.test"})
	tab := app.Cur()
	tab.Tests = []TestResult{{Name: "断言名称", Passed: false, Message: longMsg}}
	tab.RespTab = 2
	tt := ui.NewTester(app.View, 1200, 800)
	r, ok := tt.Find(longMsg)
	if !ok {
		t.Fatalf("找不到异常信息文本, texts=%q", tt.Texts())
	}
	if r.W <= 300 {
		t.Errorf("异常信息列宽度不足: %.1f", r.W)
	}
	if r.H <= 30 {
		t.Errorf("异常信息未自动换行: 高度 %.1f", r.H)
	}

	// 响应头长值：允许换行并展示完整内容。
	longVal := strings.Repeat("header-value-", 20)
	tab.Resp = &httpx.Result{Status: 200, Headers: http.Header{"X-Long": []string{longVal}}}
	tab.RespTab = 1
	tt2 := ui.NewTester(app.View, 1200, 800)
	vr, ok := tt2.Find(longVal)
	if !ok {
		t.Fatalf("找不到响应头值, texts=%q", tt2.Texts())
	}
	if vr.H <= 30 {
		t.Errorf("响应头长值未自动换行: 高度 %.1f", vr.H)
	}
}

// 3. 请求概览展示请求头、请求体、Token、Cookie 实际内容。
func TestOverviewPanelShowsHeadersBodyAuthAndCookies(t *testing.T) {
	req := &model.Request{
		ID: "r-ov", Name: "概览", Method: "POST", URL: "https://api.test/users",
		Headers:  []model.KV{{Enabled: true, Key: "X-Trace", Value: "trace-123"}},
		BodyType: "raw", BodyLang: "JSON", Body: `{"hello":"world"}`,
		AuthType: model.AuthTypeBearer, AuthToken: "secret-token-xyz",
	}
	app := appWithTab(t, req)
	if err := app.cookieStore.Add(cookies.Entry{Name: "sid", Value: "cookie-99", Domain: "api.test", Path: "/"}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.View, 1200, 900)
	if err := tt.Click("请求概览"); err != nil {
		t.Fatalf("打开请求概览失败: %v", err)
	}
	tt.Frame()
	all := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"X-Trace", "trace-123", `{"hello":"world"}`, "secret-token-xyz", "sid=cookie-99"} {
		if !strings.Contains(all, want) {
			t.Errorf("请求概览缺少 %q, texts=%q", want, all)
		}
	}
}

// 4. 新增「请求变量」面板：展示引用变量的来源与值、局部/环境/全局变量与 Cookie。
func TestVariablesPanelShowsSourcesAndCookies(t *testing.T) {
	req := &model.Request{
		ID: "r-vars", Name: "变量", Method: "GET", URL: "{{baseUrl}}/users/{{localVar}}",
		Headers:  []model.KV{{Enabled: true, Key: "Authorization", Value: "Bearer {{envToken}}"}},
		BodyType: "raw", BodyLang: "JSON", Body: `{"g":"{{globalVar}}","m":"{{nope}}"}`,
		AuthType: model.AuthTypeNone,
	}
	app := appWithTab(t, req)
	app.ws.Collections = []*model.Node{{
		Type: "group", ID: "g-root", Name: "集合",
		Variables: []model.KV{{Enabled: true, Key: "localVar", Value: "local-1"}},
		Children:  []*model.Node{{Type: "request", ID: "n-vars", Data: req}},
	}}
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "Dev", Active: true,
		Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "https://api.test"},
			{Enabled: true, Key: "envToken", Value: "env-token-1"},
		},
	}}
	app.envName = "Dev"
	app.gvars = []model.KV{{Enabled: true, Key: "globalVar", Value: "global-1"}}
	if err := app.cookieStore.Add(cookies.Entry{Name: "sid", Value: "c-1", Domain: "api.test", Path: "/"}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.View, 1200, 900)
	if err := tt.Click("请求变量"); err != nil {
		t.Fatalf("点击请求变量入口失败: %v", err)
	}
	tt.Frame()
	all := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{
		"请求变量", "baseUrl", "https://api.test", "localVar", "local-1",
		"envToken", "env-token-1", "globalVar", "global-1", "nope", "未定义",
		"环境变量", "全局变量", "集合变量", "sid=c-1",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("请求变量面板缺少 %q, texts=%q", want, all)
		}
	}
}

// 5. Cookie 管理器：过期时间与 HTTPS 两列、精确到秒、编辑保留时分秒、过期时间校验。
func TestCookieManagerExpiryColumnsAndPrecision(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r-ck", Name: "ck", Method: "GET", URL: "https://example.com/api"})
	exp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.Local)
	if err := app.cookieStore.Add(cookies.Entry{
		Name: "persist", Value: "v1", Domain: "example.com", Path: "/", Expires: exp, Secure: true,
	}); err != nil {
		t.Fatal(err)
	}
	app.cookiesOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"过期时间", "HTTPS"} {
		if !tt.HasText(want) {
			t.Errorf("Cookie 管理器缺少列 %q, texts=%q", want, tt.Texts())
		}
	}
	if !tt.HasText("2030-01-02 03:04:05") {
		t.Errorf("Cookie 过期时间未展示到秒, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("Cookie过期:persist"); !ok {
		t.Errorf("找不到过期时间单元格, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("Cookie安全:persist"); !ok {
		t.Errorf("找不到 HTTPS 单元格, texts=%q", tt.Texts())
	}

	// 编辑带出精确到秒的时间；保存后秒级时间保留。
	app.cookieSel = "persist|example.com|/"
	app.editSelectedCookie()
	if app.cookieForm.Expires != "2030-01-02 03:04:05" {
		t.Fatalf("编辑带回的过期时间精度丢失: %q", app.cookieForm.Expires)
	}
	app.cookieForm.Expires = "2031-02-03 04:05:06"
	app.saveCookieForm()
	if app.cookieMsg != "已保存 Cookie" {
		t.Fatalf("保存失败: %s", app.cookieMsg)
	}
	found := false
	for _, v := range app.currentCookies() {
		if v.Name == "persist" {
			found = true
			if got := v.Expires.Format("2006-01-02 15:04:05"); got != "2031-02-03 04:05:06" {
				t.Errorf("保存后过期时间不精确: %s", got)
			}
			if !v.Secure {
				t.Error("HTTPS 勾选状态丢失")
			}
		}
	}
	if !found {
		t.Fatal("保存后找不到 Cookie")
	}

	// 过去时间应被校验拒绝，且不覆盖原 Cookie。
	app.cookieSel = "persist|example.com|/"
	app.editSelectedCookie()
	app.cookieForm.Expires = "2020-01-01 00:00:00"
	app.saveCookieForm()
	if !strings.Contains(app.cookieMsg, "晚于当前时间") {
		t.Errorf("过去时间未被拒绝: %q", app.cookieMsg)
	}
	for _, v := range app.currentCookies() {
		if v.Name == "persist" && !strings.HasPrefix(v.Expires.Format("2006-01-02 15:04:05"), "2031-02-03") {
			t.Errorf("校验失败时不应覆盖原 Cookie: %s", v.Expires)
		}
	}
}
