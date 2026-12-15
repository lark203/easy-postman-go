package view

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/functional"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

// funcTestWS 造一个含两个集合、三个请求的工作区，供功能测试选择用例使用。
func funcTestWS(t *testing.T) *App {
	t.Helper()
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{
		{Type: "group", ID: "g1", Name: "集合一", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r1", Name: "登录", Method: "POST", URL: "https://api.test/login"}},
			{Type: "request", Data: &model.Request{ID: "r2", Name: "列表", Method: "GET", URL: "https://api.test/list"}},
		}},
		{Type: "group", ID: "g2", Name: "集合二", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r3", Name: "登出", Method: "POST", URL: "https://api.test/logout"}},
		}},
	}
	app.ws.Save()
	app.OpenRequest(app.ws.Collections[0].Children[0].Data)
	return app
}

// 勾选整个集合应加载其下所有请求；勾选单个请求只加载它。
func TestFuncPickGroupLoadsAllRequests(t *testing.T) {
	app := funcTestWS(t)
	g := app.ws.Collections[0]
	app.funcPickSel[nodeKey(g)] = true
	app.confirmFuncPick()

	if len(app.funcRows) != 2 {
		t.Fatalf("勾选集合应加载 2 个请求, 得到 %d: %+v", len(app.funcRows), app.funcRows)
	}
	if app.funcRows[0].ID != "r1" || app.funcRows[1].ID != "r2" {
		t.Errorf("加载顺序 = %v %v", app.funcRows[0].ID, app.funcRows[1].ID)
	}
	for _, r := range app.funcRows {
		if !r.Selected {
			t.Errorf("加载的请求应默认勾选: %+v", r)
		}
	}
}

func TestFuncPickSingleRequest(t *testing.T) {
	app := funcTestWS(t)
	target := app.ws.Collections[1].Children[0]
	app.funcPickSel[nodeKey(target)] = true
	app.confirmFuncPick()

	if len(app.funcRows) != 1 || app.funcRows[0].ID != "r3" {
		t.Fatalf("勾选单个请求应只加载 r3: %+v", app.funcRows)
	}
}

// 重复加载同一请求不应产生重复行。
func TestFuncPickDeduplicates(t *testing.T) {
	app := funcTestWS(t)
	r := app.ws.Collections[0].Children[0]
	app.funcPickSel[nodeKey(r)] = true
	app.confirmFuncPick()
	app.funcPickSel[nodeKey(r)] = true
	app.confirmFuncPick()

	if len(app.funcRows) != 1 {
		t.Fatalf("重复加载应去重, 得到 %d 行", len(app.funcRows))
	}
}

// 删除行后配置应同步写盘，重开应用仍是删除后的结果。
func TestFuncRemoveRowPersists(t *testing.T) {
	app := funcTestWS(t)
	g := app.ws.Collections[0]
	app.funcPickSel[nodeKey(g)] = true
	app.confirmFuncPick()
	app.removeFuncRow(0)

	ws := reopenWS(t, app)
	app2 := New(ws)
	if len(app2.funcRows) != 1 || app2.funcRows[0].ID != "r2" {
		t.Fatalf("删除后重启应只剩 r2: %+v", app2.funcRows)
	}
}

// 表格展示变量替换后的 URL，与历史/日志口径一致。
func TestFuncTableShowsResolvedURL(t *testing.T) {
	app := funcTestWS(t)
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "E", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "host", Value: "https://api.test"}},
	}}
	app.envName = "E"
	// 用真实集合请求：把 r2 的 URL 改成模板，走完整的「加载 → 展示」路径。
	r := app.ws.Collections[0].Children[1].Data
	r.URL = "{{host}}/users"
	app.funcPickSel[nodeKey(app.ws.Collections[0].Children[1])] = true
	app.confirmFuncPick()
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("https://api.test/users") {
		t.Errorf("功能测试表格应显示替换后 URL, texts=%q", tt.Texts())
	}
	if tt.HasText("{{host}}/users") {
		t.Errorf("功能测试表格不应显示未替换的模板, texts=%q", tt.Texts())
	}
}

// 空列表时给出引导文案，而不是空白页。
func TestFuncEmptyHint(t *testing.T) {
	app := funcTestWS(t)
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("还没有加载请求") {
		t.Errorf("空列表应显示引导文案, texts=%q", tt.Texts())
	}
}

// 结果行展示状态码与耗时；时间精度到毫秒。
func TestFuncResultRowShowsStatusAndDuration(t *testing.T) {
	app := funcTestWS(t)
	app.funcRows = []funcRow{{
		ID: "r1", Selected: true,
		Status: 200, Duration: 12 * time.Millisecond,
	}}
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("12ms") {
		t.Errorf("应显示耗时 12ms, texts=%q", tt.Texts())
	}
}

// 配置文件只保存 ID 与勾选，不保存请求副本（集合改动后能同步）。
func TestFuncConfigStoresIDsOnly(t *testing.T) {
	app := funcTestWS(t)
	g := app.ws.Collections[0]
	app.funcPickSel[nodeKey(g)] = true
	app.confirmFuncPick()

	raw, err := os.ReadFile(storefile.Path(app.ws.Dir, functional.FileName))
	if err != nil {
		t.Fatalf("配置文件应存在: %v", err)
	}
	content := string(raw)
	for _, want := range []string{"r1", "r2", "selected"} {
		if !contains(content, want) {
			t.Errorf("配置应包含 %q: %s", want, content)
		}
	}
	if contains(content, "https://api.test") || contains(content, "登录") {
		t.Errorf("配置不应保存请求副本: %s", content)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}())
}

// 弹窗展示集合树：既能看到集合，也能看到集合下的请求，供勾选加载。
func TestFuncPickDialogShowsTree(t *testing.T) {
	app := funcTestWS(t)
	app.funcPickOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"多选请求", "集合一", "集合二", "登录", "列表", "登出"} {
		if !tt.HasText(want) {
			t.Errorf("弹窗应展示 %q, texts=%q", want, tt.Texts())
		}
	}
}

// 运行结束后耗时定格在最后值（与 Java 版一致），清空后才归零。
func TestFuncElapsedFreezesAfterRun(t *testing.T) {
	app := funcTestWS(t)
	if got := app.funcElapsed(); got != 0 {
		t.Fatalf("未运行时耗时应为 0, 得到 %v", got)
	}
	app.funcStart = time.Now().Add(-1500 * time.Millisecond)
	app.funcLastElapsed = 1500 * time.Millisecond
	app.funcRunning = false
	if got := app.funcElapsed(); got != 1500*time.Millisecond {
		t.Errorf("结束后耗时应定格在 1500ms, 得到 %v", got)
	}
	app.clearFuncRows()
	if got := app.funcElapsed(); got != 0 {
		t.Errorf("清空后耗时应归零, 得到 %v", got)
	}
}

// 运行前进度为 0/N，分母来自勾选行数，不随后续取消勾选而变。
func TestFuncProgressUsesRunSnapshot(t *testing.T) {
	app := funcTestWS(t)
	g := app.ws.Collections[0]
	app.funcPickSel[nodeKey(g)] = true
	app.confirmFuncPick()
	if got := app.funcProgress(); got != "0/0" {
		t.Errorf("运行前进度 = %q, 期望 0/0", got)
	}
	app.funcTotal = 2
	app.funcResults = []HistoryEntry{{}, {}}
	if got := app.funcProgress(); got != "2/2" {
		t.Errorf("运行后进度 = %q, 期望 2/2", got)
	}
	// 运行后取消勾选不应改变分母。
	app.funcRows[0].Selected = false
	if got := app.funcProgress(); got != "2/2" {
		t.Errorf("取消勾选后进度 = %q, 期望仍是 2/2", got)
	}
}

func TestFuncRefreshDropsDeletedRequests(t *testing.T) {
	app := funcTestWS(t)
	app.funcRows = []funcRow{
		{ID: "r1", Selected: true},
		{ID: "gone", Selected: true},
	}
	app.refreshFunctional()
	if len(app.funcRows) != 1 || app.funcRows[0].ID != "r1" {
		t.Fatalf("刷新应剔除已删除请求, 得到 %+v", app.funcRows)
	}
}
