package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

func tabsRestoreApp(t *testing.T) (*App, *model.Request, *model.Request) {
	t.Helper()
	app := New(tempWS(t))
	r1 := &model.Request{ID: "r1", Name: "一", Method: "GET", URL: "https://x.test/1", BodyType: "none"}
	r2 := &model.Request{ID: "r2", Name: "二", Method: "POST", URL: "https://x.test/2", BodyType: "raw", BodyLang: "JSON", Body: `{"a":1}`}
	app.ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{
		{Type: "request", Data: r1}, {Type: "request", Data: r2},
	}}}
	return app, r1, r2
}

// 重启后恢复上次打开的标签：顺序/激活/子页签/未保存草稿都回来，且草稿保留未保存标记。
func TestTabsRestoreAfterRestart(t *testing.T) {
	app, r1, r2 := tabsRestoreApp(t)
	app.OpenRequest(r1)
	app.OpenRequest(r2)
	tab := app.Cur()
	tab.Tab = 4
	tab.ScriptTab = 1
	tab.RespTab = 2
	tab.Body = `{"draft":true}` // 未保存草稿（树里是 {"a":1}）
	app.flushTabs()

	app2 := New(app.ws)
	if len(app2.tabs) != 2 {
		t.Fatalf("重启后标签未恢复: %d", len(app2.tabs))
	}
	if app2.active != 1 {
		t.Errorf("重启后激活标签不对: %d", app2.active)
	}
	got := app2.Cur()
	if got.Req.ID != "r2" {
		t.Errorf("恢复的标签不是上次激活的请求: %q", got.Req.ID)
	}
	if got.Tab != 4 || got.ScriptTab != 1 || got.RespTab != 2 {
		t.Errorf("页签状态未恢复: tab=%d script=%d resp=%d", got.Tab, got.ScriptTab, got.RespTab)
	}
	if got.Body != `{"draft":true}` {
		t.Errorf("未保存草稿未恢复: %q", got.Body)
	}
	if !got.Dirty() {
		t.Error("恢复的草稿应保留未保存标记")
	}
	if app2.tabs[0].Dirty() {
		t.Error("未改动标签不应被标脏")
	}
}

// 关闭恢复选项后，重启回到「打开第一个请求」。
func TestTabsRestoreDisabledFallsBackToFirstRequest(t *testing.T) {
	app, r1, r2 := tabsRestoreApp(t)
	app.OpenRequest(r1)
	app.OpenRequest(r2)
	app.flushTabs()
	app.restoreTabs = false
	app.saveSettings()

	app2 := New(app.ws)
	if len(app2.tabs) != 1 || app2.Cur().Req.ID != "r1" {
		t.Fatalf("关闭恢复后应只打开首个请求: tabs=%d", len(app2.tabs))
	}
}

// 恢复标签默认开启，并随设置持久化。
func TestRestoreTabsDefaultOnAndPersists(t *testing.T) {
	app := New(tempWS(t))
	if !app.restoreTabs {
		t.Fatal("恢复标签应默认开启")
	}
	app.restoreTabs = false
	app.saveSettings()

	app2 := New(app.ws)
	if app2.restoreTabs {
		t.Error("restoreTabs=false 未持久化")
	}
}

func TestSettingsDialogHasRestoreTabsOption(t *testing.T) {
	app := New(tempWS(t))
	app.settingsOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("启动时恢复上次打开的标签") {
		t.Errorf("设置里缺少恢复标签选项, texts=%q", tt.Texts())
	}
}
