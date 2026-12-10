package view

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 造一个含两个环境 + 三层变量来源的工作区。
func variableApp(t *testing.T) *App {
	t.Helper()
	ws := tempWS(t)
	ws.Environments = []model.Environment{
		{ID: "e-dev", Name: "Dev", Active: true, Variables: []model.KV{
			{Enabled: true, Key: "shared", Value: "env"},
			{Enabled: true, Key: "onlyEnv", Value: "E"},
		}},
		{ID: "e-prod", Name: "Prod", Active: false, Variables: []model.KV{
			{Enabled: true, Key: "shared", Value: "prod"},
		}},
	}
	app := New(ws)
	app.gvars = []model.KV{
		{Enabled: true, Key: "shared", Value: "global"},
		{Enabled: true, Key: "g", Value: "G"},
		{Enabled: false, Key: "off", Value: "ignored"},
	}
	return app
}

func TestGlobalVariablesPriority(t *testing.T) {
	app := variableApp(t)
	scope := app.activeVariables()
	if scope["shared"] != "env" {
		t.Errorf("环境应覆盖全局: shared=%q", scope["shared"])
	}
	if scope["g"] != "G" || scope["onlyEnv"] != "E" {
		t.Errorf("全局/环境变量缺失: %v", scope)
	}
	if _, ok := scope["off"]; ok {
		t.Error("禁用的全局变量不应参与替换")
	}

	// 切换环境不影响全局变量。
	app.envName = "Prod"
	app.applyEnvironment()
	scope2 := app.activeVariables()
	if scope2["g"] != "G" {
		t.Errorf("切环境后全局变量丢失: %v", scope2)
	}
	if scope2["shared"] != "prod" {
		t.Errorf("切环境后应取 Prod 的值: %v", scope2)
	}
}

func TestCollectionVariableWins(t *testing.T) {
	ws := tempWS(t)
	req := &model.Request{ID: "r-var", Name: "r", Method: "GET", URL: "https://x"}
	ws.Collections = []*model.Node{{
		Type: "group", ID: "g-root", Name: "集合",
		Variables: []model.KV{{Enabled: true, Key: "shared", Value: "collection"}},
		Children:  []*model.Node{{Type: "request", ID: "n-req", Name: "r", Data: req}},
	}}
	app := New(ws)
	app.tabs = []*OpenTab{newTab(req)}
	app.active = 0
	app.envName = "Dev"
	app.gvars = []model.KV{{Enabled: true, Key: "shared", Value: "global"}}

	if got := app.activeVariables()["shared"]; got != "collection" {
		t.Errorf("集合变量应覆盖全局/环境, 实际 %q", got)
	}
	source, value, ok := app.varSource("shared")
	if !ok || source != "集合变量" || value != "collection" {
		t.Errorf("来源解析不对: %q %q %v", source, value, ok)
	}
}

func TestVarHoverSources(t *testing.T) {
	app := variableApp(t)
	cases := []struct {
		text string
		want string
	}{
		{"{{g}}", "全局变量 g = G"},
		{"{{onlyEnv}}", "环境变量 onlyEnv = E"},
		{"{{shared}}", "环境变量 shared = env"},
		{"{{$uuid}}", "动态变量 $uuid（每次发送时生成）"},
		{"{{nope}}", "未定义"},
	}
	for _, c := range cases {
		tip := app.varHover(c.text)
		if !strings.Contains(tip, c.want) {
			t.Errorf("varHover(%q) = %q, 期望含 %q", c.text, tip, c.want)
		}
	}
	if tip := app.varHover("/no-vars"); tip != "" {
		t.Errorf("无变量不应有提示: %q", tip)
	}
}

// 环境页必须能看到「全局变量」分段，且添加/保存/重启后保持。
func TestGlobalVariablesSection(t *testing.T) {
	app := variableApp(t)
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1000, 800)
	if !tt.HasText("全局变量") || !tt.HasText("环境变量") {
		t.Errorf("环境页缺少变量分段, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("全局变量添加一行"); !ok {
		t.Errorf("找不到全局变量添加按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("全局变量添加一行"); err != nil {
		t.Fatalf("点击添加失败: %v", err)
	}
	if len(app.gvars) != 4 {
		t.Errorf("点击添加后行数 = %d, 期望 4", len(app.gvars))
	}

	app.gvars[3] = model.KV{Enabled: true, Key: "added", Value: "A"}
	if got := app.activeVariables()["added"]; got != "A" {
		t.Errorf("未保存的全局变量也应参与替换: %q", got)
	}
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}

	ws2, err := workspace.Open(app.ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app2 := New(ws2)
	if len(app2.gvars) != 4 || app2.gvars[3].Key != "added" {
		t.Errorf("重启后全局变量未恢复: %+v", app2.gvars)
	}
}

// 端到端：请求里的 {{g}}（全局）与 {{$timestamp}}（动态）都要被解析。
func TestGlobalAndDynamicVarsInRequest(t *testing.T) {
	var got struct {
		G  string
		TS string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.G = r.URL.Query().Get("g")
		got.TS = r.URL.Query().Get("ts")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r-vars", Name: "r", Method: "GET",
		URL: srv.URL + "/t?g={{g}}&ts={{$timestamp}}",
	})
	app.gvars = []model.KV{{Enabled: true, Key: "g", Value: "G-value"}}

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)
	if got.G != "G-value" {
		t.Errorf("全局变量未解析: g=%q", got.G)
	}
	if !regexp.MustCompile(`^\d{10}$`).MatchString(got.TS) {
		t.Errorf("动态变量未解析: ts=%q", got.TS)
	}
}
