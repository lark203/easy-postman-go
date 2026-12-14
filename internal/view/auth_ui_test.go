package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 认证页按类型只显示相关字段；切换靠直接改状态 + Tester 重绘，避免依赖下拉弹层的坐标。
func TestAuthPaneTypeSwitch(t *testing.T) {
	cases := []struct {
		typ    string
		want   []string
		absent []string
	}{
		{model.AuthTypeBearer, []string{"Bearer Token 输入框"}, []string{"认证用户名输入框", "API Key 名称输入框"}},
		{model.AuthTypeBasic, []string{"认证用户名输入框", "认证密码输入框"}, []string{"Bearer Token 输入框", "API Key 名称输入框"}},
		{model.AuthTypeDigest, []string{"认证用户名输入框", "认证密码输入框"}, []string{"API Key 值输入框"}},
		{model.AuthTypeAPIKey, []string{"API Key 名称输入框", "API Key 值输入框", "API Key 放置位置下拉"}, []string{"Bearer Token 输入框", "认证密码输入框"}},
		{model.AuthTypeNone, nil, []string{"Bearer Token 输入框", "认证用户名输入框", "API Key 名称输入框"}},
		{model.AuthTypeInherit, nil, []string{"Bearer Token 输入框", "API Key 名称输入框"}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			app := appWithTab(t, &model.Request{ID: "r-auth", Name: "r", Method: "GET", URL: "https://x"})
			tab := app.Cur()
			tab.Tab = 2 // 授权
			tab.AuthType = tc.typ
			tt := ui.NewTester(app.View, 1000, 640)
			if _, ok := tt.Find("认证类型下拉"); !ok {
				t.Errorf("找不到认证类型下拉, texts=%q", tt.Texts())
			}
			if !tt.HasText(tc.typ) {
				t.Errorf("下拉未显示当前类型 %q, texts=%q", tc.typ, tt.Texts())
			}
			for _, label := range tc.want {
				if _, ok := tt.Find(label); !ok {
					t.Errorf("切换为 %q 后缺少 %q, texts=%q", tc.typ, label, tt.Texts())
				}
			}
			for _, label := range tc.absent {
				if _, ok := tt.Find(label); ok {
					t.Errorf("切换为 %q 后不应出现 %q", tc.typ, label)
				}
			}
		})
	}
}

// 六种类型常量都要出现在下拉里（写盘值 1:1），且字段内容随标签保存、未保存圆点生效。
func TestAuthFieldsSavedAndDirty(t *testing.T) {
	if len(model.AuthTypeValues) != 6 {
		t.Fatalf("认证类型应有 6 种，实际 %d", len(model.AuthTypeValues))
	}
	app := appWithTab(t, &model.Request{ID: "r-save", Name: "r", Method: "GET", URL: "https://x"})
	tab := app.Cur()
	tab.AuthType = model.AuthTypeAPIKey
	tab.AuthKeyName = "X-Api-Key"
	tab.AuthKeyValue = "{{apiKey}}"
	tab.AuthKeyPlace = model.AuthPlaceQuery
	if !tab.Dirty() {
		t.Error("改认证字段后标签应显示未保存")
	}
	m := tab.modelRequest()
	if m.AuthType != model.AuthTypeAPIKey || m.AuthKeyPlace != model.AuthPlaceQuery || m.AuthKeyValue != "{{apiKey}}" {
		t.Errorf("认证字段未进入模型: %+v", m)
	}
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}
	if tab.Dirty() {
		t.Error("保存后不应再显示未保存")
	}
}

// 构造带父级 Bearer 的树，返回 app 与请求对象。
func inheritedApp(t *testing.T, parentType, parentToken string) (*App, *model.Request) {
	t.Helper()
	ws := tempWS(t)
	req := &model.Request{ID: "r-inherit", Name: "子请求", Method: "GET", URL: "https://x", AuthType: model.AuthTypeInherit}
	ws.Collections = []*model.Node{{
		Type: "group", ID: "g-root", Name: "父集合", AuthType: parentType, AuthToken: parentToken,
		Children: []*model.Node{{Type: "request", ID: "n-req", Name: "子请求", Data: req}},
	}}
	app := New(ws)
	app.tabs = []*OpenTab{newTab(req)}
	app.active = 0
	return app, req
}

func TestInheritedAuthPreview(t *testing.T) {
	app, _ := inheritedApp(t, model.AuthTypeBearer, "parent-token")
	tab := app.Cur()
	text, warn := app.inheritedAuthLabel(tab)
	if warn || !strings.Contains(text, "Bearer Token") {
		t.Errorf("继承预览不对: %q warn=%v", text, warn)
	}

	app2, _ := inheritedApp(t, model.AuthTypeInherit, "")
	text2, warn2 := app2.inheritedAuthLabel(app2.Cur())
	if !warn2 || !strings.Contains(text2, "父级未配置认证") {
		t.Errorf("父级未配置时应提示: %q warn=%v", text2, warn2)
	}
}

// 端到端：父集合设 Bearer，子请求选 Inherit → 真实请求必须带上父 token。
func TestInheritedAuthSend(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	app, req := inheritedApp(t, model.AuthTypeBearer, "parent-token")
	req.URL = srv.URL + "/protected"
	app.Cur().URL = req.URL

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)
	if gotAuth != "Bearer parent-token" {
		t.Errorf("继承认证未生效, Authorization = %q", gotAuth)
	}
	// 编辑态必须仍是 Inherit，保存时不能把继承固化成显式值。
	if app.Cur().AuthType != model.AuthTypeInherit {
		t.Errorf("编辑态被改写为 %q, 应保持 Inherit", app.Cur().AuthType)
	}
}

// 父级未配置时按无认证发送，并给出明确提示，不阻断请求。
func TestInheritedAuthMissingParent(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-orphan", Name: "孤立请求", Method: "GET", URL: srv.URL, AuthType: model.AuthTypeInherit,
	})
	app.Cur().Tab = 2
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("按无认证发送") {
		t.Errorf("认证页应提示父级未配置, texts=%q", tt.Texts())
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)
	if gotAuth != "" {
		t.Errorf("无父级配置时不应带认证, 实际 %q", gotAuth)
	}
	log := strings.Join(app.Cur().Log, "\n")
	// 孤立请求（不在集合树里）与「父链存在但没配认证」是两种场景，提示文案已区分，
	// 这里只断言关键行为，并在下方新测试里单独覆盖另一种文案。
	if !strings.Contains(log, "按无认证发送") || !strings.Contains(log, "未找到父级集合") {
		t.Errorf("网络日志缺少无认证/孤儿提示: %v", app.Cur().Log)
	}
}

func waitSendDone(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		// 等结束标志而不是 Resp：Sending 在状态写完后才清，读到 false 说明
		// Resp / Log / Tests / 历史都已完整，避免竞态下读到半成品。
		if tab := app.Cur(); tab != nil && !tab.Sending {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待发送完成超时")
}

// 认证页控件几何：用足够高的视口，避免把 Scroll 裁剪误判成布局塌陷。
// （1000×640 时请求区只有约 165 DIP，第三行会被正常裁剪；ui.Tester 对裁剪
// 元素返回 W=0 H=0，那是滚动行为而不是控件不可见。）
func TestAuthPaneGeometry(t *testing.T) {
	const w, h = 1000, 900
	app := appWithTab(t, &model.Request{ID: "r-geo", Name: "r", Method: "GET", URL: "https://x"})
	tab := app.Cur()
	tab.Tab = 2
	tab.AuthType = model.AuthTypeAPIKey
	tt := ui.NewTester(app.View, w, h)
	for _, label := range []string{
		"认证类型下拉", "API Key 名称输入框", "API Key 值输入框",
		"API Key 放置位置行", "API Key 放置位置下拉",
	} {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("找不到 %q, texts=%q", label, tt.Texts())
			continue
		}
		if r.W < 80 || r.H < 16 || r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
			t.Errorf("%s 越界或过小: %+v", label, r)
		}
	}
}
