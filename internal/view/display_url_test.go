package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

func envURLApp(t *testing.T) *App {
	t.Helper()
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "E", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "base", Value: "https://api.test"}},
	}}
	app.envName = "E"
	app.ws.Collections = []*model.Node{{
		Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{{
			Type: "request",
			Data: &model.Request{ID: "r1", Name: "用户", Method: "GET", URL: "{{base}}/users"},
		}},
	}}
	app.OpenRequest(app.ws.Collections[0].Children[0].Data)
	return app
}

// 请求概览显示的是变量替换后的 URL，不是 {{base}} 模板。
func TestInfoPanelURLResolved(t *testing.T) {
	app := envURLApp(t)
	app.rightPanel = 2
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("https://api.test/users") {
		t.Errorf("请求概览 URL 应为替换后地址, texts=%q", tt.Texts())
	}
}

func TestPerformanceTargetURLResolved(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	// 性能测试页把请求保存为副本；把当前请求复制进用户组并选中它。
	g := &app.perfPlan.Groups[0]
	if len(g.Requests) == 0 {
		app.addPerfCurrentToGroup(g.ID)
	}
	app.perfSel = "req:" + g.Requests[0].ID
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("压测目标：GET https://api.test/users") {
		t.Errorf("压测目标应为替换后地址, texts=%q", tt.Texts())
	}
}

func TestFunctionalCurrentURLResolved(t *testing.T) {
	app := envURLApp(t)
	// 功能测试页现在展示「加载的请求」表格，URL 同样应是替换后的实际地址。
	app.funcPickSel[nodeKey(app.ws.Collections[0].Children[0])] = true
	app.confirmFuncPick()
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("https://api.test/users") {
		t.Errorf("功能测试页请求 URL 应为替换后地址, texts=%q", tt.Texts())
	}
}

// 历史时间带年份，跨年记录可区分。
func TestHistoryShowsYear(t *testing.T) {
	app := envURLApp(t)
	app.recordHistory(time.Date(2025, 3, 4, 5, 6, 7, 0, time.Local), app.Cur().modelRequest(),
		"https://api.test/users", nil, 200, 10*time.Millisecond, 12, "", "")
	app.page = PageHistory
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("2025-03-04 05:06:07") {
		t.Errorf("历史时间应带年份, texts=%q", tt.Texts())
	}
}

// Cookie 域推断应解析替换后的 URL，变量模板解析不出 host。
func TestSuggestCookieDomainResolvesVariables(t *testing.T) {
	app := envURLApp(t)
	if got := app.suggestCookieDomain(); got != "api.test" {
		t.Errorf("Cookie 域推断应用替换后的 URL，实际 %q", got)
	}
}
