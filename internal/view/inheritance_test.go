package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// logOrder 断言各片段在网络日志里按给定顺序出现。
func logOrder(t *testing.T, log string, parts ...string) {
	t.Helper()
	prev := -1
	for _, p := range parts {
		i := strings.Index(log, p)
		if i < 0 {
			t.Fatalf("日志缺少片段 %q，实际：\n%s", p, log)
		}
		if i <= prev {
			t.Fatalf("片段顺序不对（%q 应在前一个之后），实际：\n%s", p, log)
		}
		prev = i
	}
}

// 父集合公共请求头必须随请求发出，且请求级同名（大小写不同）覆盖父级值。
func TestInheritedHeadersSend(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	app, req := inheritedApp(t, model.AuthTypeInherit, "")
	root := app.ws.Collections[0]
	root.Headers = []model.KV{
		{Enabled: true, Key: "X-Root", Value: "root"},
		{Enabled: true, Key: "X-Shared", Value: "from-group"},
	}
	req.URL = srv.URL + "/headers"
	app.Cur().URL = req.URL
	app.Cur().Headers = []model.KV{
		{Enabled: true, Key: "x-shared", Value: "from-request"},
		{Enabled: true, Key: "X-Req", Value: "req"},
	}

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)

	if got.Get("X-Root") != "root" || got.Get("X-Req") != "req" {
		t.Errorf("继承头 / 请求头未生效: %v", got)
	}
	if got.Get("X-Shared") != "from-request" {
		t.Errorf("请求级同名应覆盖 group 公共头: %q", got.Get("X-Shared"))
	}
	// 编辑态不能被注入父链内容（保存时不固化）。
	if len(app.Cur().Headers) != 2 || app.Cur().Headers[0].Key != "x-shared" {
		t.Errorf("编辑态 headers 被改写: %+v", app.Cur().Headers)
	}
}

// 前置脚本「外层→内层→请求级」、后置脚本「请求级→内层→外层」，
// 且前置脚本设置的变量能影响真实发出的 URL。
func TestInheritedScriptsSend(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	app, req := inheritedApp(t, model.AuthTypeInherit, "")
	root := app.ws.Collections[0]
	root.Prescript = `console.log('ROOT_PRE'); pm.variables.set('injected','yes');`
	root.Postscript = `console.log('ROOT_POST'); pm.test('root assert', function () { pm.expect(pm.response.code).to.equal(200); });`
	app.Cur().Prescript = `console.log('REQ_PRE');`
	app.Cur().Postscript = `console.log('REQ_POST'); pm.test('req assert', function () { pm.expect(pm.response.code).to.equal(200); });`
	req.URL = srv.URL + "/{{injected}}"
	app.Cur().URL = req.URL

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)

	if gotPath != "/yes" {
		t.Errorf("合并后的前置脚本未生效（变量 injected 应被设置），path=%q", gotPath)
	}
	log := strings.Join(app.Cur().Log, "\n")
	logOrder(t, log, "ROOT_PRE", "REQ_PRE")
	logOrder(t, log, "REQ_POST", "ROOT_POST")
	if len(app.Cur().Tests) != 2 {
		t.Fatalf("应收集 2 条断言，实际 %d: %+v", len(app.Cur().Tests), app.Cur().Tests)
	}
	if app.Cur().Tests[0].Name != "req assert" || app.Cur().Tests[1].Name != "root assert" {
		t.Errorf("后置脚本断言顺序应为请求级→父级: %+v", app.Cur().Tests)
	}
	for _, tr := range app.Cur().Tests {
		if !tr.Passed {
			t.Errorf("断言 %q 未通过: %s", tr.Name, tr.Message)
		}
	}
	// 编辑态脚本不被固化成合并后的内容。
	if strings.Contains(app.Cur().Prescript, "ROOT_PRE") || strings.Contains(app.Cur().Postscript, "ROOT_POST") {
		t.Error("编辑态脚本被注入了父级内容")
	}
}

// 父链存在但整条链都是 Inherit：按无认证发送，且提示「父级未配置认证」。
func TestInheritedAuthUnconfiguredChain(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	app, req := inheritedApp(t, model.AuthTypeInherit, "")
	req.URL = srv.URL + "/noauth"
	app.Cur().URL = req.URL
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)
	if gotAuth != "" {
		t.Errorf("父链未配置认证时不应带 Authorization: %q", gotAuth)
	}
	if !strings.Contains(strings.Join(app.Cur().Log, "\n"), "父级未配置认证") {
		t.Errorf("缺少父级未配置提示: %v", app.Cur().Log)
	}
}
