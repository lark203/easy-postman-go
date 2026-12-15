package view

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspaces"
)

// 1. 上次关闭了所有标签（快照为空）时，重启后不展示任何标签。
func TestTabsRestoreEmptySnapshotShowsNoTabs(t *testing.T) {
	app, r1, _ := tabsRestoreApp(t)
	app.OpenRequest(r1)
	app.closeAllTabs()
	app.flushTabs()

	app2 := New(app.ws)
	if len(app2.tabs) != 0 {
		t.Fatalf("空快照恢复后不应自动打开标签: %d", len(app2.tabs))
	}
	tt := ui.NewTester(app2.View, 1000, 640)
	if _, ok := tt.Find("标签滚动区"); ok {
		t.Errorf("无标签时不应渲染标签栏, texts=%q", tt.Texts())
	}
}

// 2. 导航栏「工作区」排在「环境」下面。
func TestPageNavWorkspaceAfterEnvironments(t *testing.T) {
	envIdx, wsIdx := -1, -1
	for i, item := range pageNav {
		switch item.Page {
		case PageEnvironments:
			envIdx = i
		case PageWorkspaces:
			wsIdx = i
		}
	}
	if envIdx < 0 || wsIdx != envIdx+1 {
		t.Errorf("工作区应紧跟环境之后: env=%d ws=%d", envIdx, wsIdx)
	}
}

// 3. 重放把历史里的响应状态 / 响应头 / 响应体 / 语言一并回填。
func TestReplayRestoresResponse(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	res := &httpx.Result{
		Status:   201,
		Headers:  http.Header{"Content-Type": {"application/json"}, "X-Resp": {"1"}},
		Body:     []byte(`{"ok":true}`),
		Duration: 25 * time.Millisecond,
	}
	app.recordHistory(time.Now(), &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"},
		"https://x.test/a", res, res.Status, res.Duration, len(res.Body), "", res.Headers.Get("Content-Type"))
	app.replayHistory(app.history[0])

	tab := app.Cur()
	if tab == nil || tab.Resp == nil {
		t.Fatal("重放未回填响应")
	}
	if tab.Resp.Status != 201 {
		t.Errorf("响应状态未回填: %d", tab.Resp.Status)
	}
	if tab.Resp.Headers.Get("X-Resp") != "1" {
		t.Errorf("响应头未回填: %+v", tab.Resp.Headers)
	}
	if string(tab.Resp.Body) != `{"ok":true}` {
		t.Errorf("响应体未回填: %q", string(tab.Resp.Body))
	}
	if !strings.EqualFold(tab.RespLang, "JSON") {
		t.Errorf("响应语言未按 Content-Type 识别: %q", tab.RespLang)
	}
	if tab.Resp.Duration != 25*time.Millisecond {
		t.Errorf("响应耗时不匹配: %v", tab.Resp.Duration)
	}
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("201") {
		t.Errorf("重放后响应状态未显示, texts=%q", tt.Texts())
	}
}

// 4a. 点击其他集合里的请求时，选中集合应跟着切到该集合。
func TestClickRequestSelectsItsCollection(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{
		{Type: "group", ID: "g1", Name: "集合一", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r1", Name: "一号请求", Method: "GET", URL: "https://x.test/1"}},
		}},
		{Type: "group", ID: "g2", Name: "集合二", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r2", Name: "二号请求", Method: "GET", URL: "https://x.test/2"}},
		}},
	}
	app.page = PageCollections
	// 模拟默认选中第一个集合（与 loadWorkspace 一致）；a.open 需展开分组才能看到请求行。
	app.selectedGroup = app.ws.Collections[0]
	app.open["g1"] = true
	app.open["g2"] = true
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("二号请求"); !ok {
		t.Fatalf("找不到二号请求, texts=%q", tt.Texts())
	}
	if err := tt.Click("二号请求"); err != nil {
		t.Fatal(err)
	}
	if app.SelectedGroup() == nil || app.SelectedGroup().ID != "g2" {
		t.Errorf("点击二号请求后选中集合未切换到集合二: %v", app.SelectedGroup())
	}
}

// 4b. 重启恢复后，选中集合跟随当前激活标签所在的集合，而不是永远停在第一个集合。
func TestRestoreSelectsActiveRequestsCollection(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{
		{Type: "group", ID: "g1", Name: "集合一", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/1"}},
		}},
		{Type: "group", ID: "g2", Name: "集合二", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r2", Name: "r2", Method: "GET", URL: "https://x.test/2"}},
		}},
	}
	r2 := app.ws.Collections[1].Children[0].Data
	app.OpenRequest(r2)
	app.flushTabs()

	app2 := New(app.ws)
	if app2.SelectedGroup() == nil || app2.SelectedGroup().ID != "g2" {
		t.Errorf("恢复后选中集合未跟随激活标签: %v", app2.SelectedGroup())
	}
}

// 5. 标题栏展示工作区名称（不是目录名），支持快速切换；切换后未设置主题默认亮色。
func TestTitleBarWorkspaceNameSwitchAndTheme(t *testing.T) {
	app, reg, def, w2 := workspaceApp(t)
	app.page = PageCollections
	app.darkMode = true
	app.themeSaved = true
	tt := ui.NewTester(app.View, 1000, 640)

	if !tt.HasText("默认工作区") {
		t.Errorf("标题栏未展示工作区名称, texts=%q", tt.Texts())
	}
	for _, s := range tt.Texts() {
		if s == "default" {
			t.Errorf("标题栏仍展示目录名称: %q", s)
		}
	}
	if _, ok := tt.Find("工作区切换"); !ok {
		t.Fatalf("标题栏缺少工作区切换控件, texts=%q", tt.Texts())
	}
	if err := tt.Click("工作区切换"); err != nil {
		t.Fatalf("点开工作区下拉失败: %v", err)
	}
	if err := tt.Click("第二工作区"); err != nil {
		t.Fatalf("选择第二工作区失败: %v", err)
	}
	if reg.Current().ID != w2.ID || app.ws.Dir != w2.Path {
		t.Errorf("标题栏切换工作区未生效: current=%q dir=%q", reg.Current().ID, app.ws.Dir)
	}
	if app.DarkTheme() || app.HasSavedTheme() {
		t.Errorf("新工作区未设置主题时应默认亮色: dark=%v saved=%v", app.DarkTheme(), app.HasSavedTheme())
	}
	// 再切回默认工作区（当前页应保持，不被强制跳到工作区页）。
	if app.page != PageCollections {
		t.Errorf("标题栏切换后不应跳页: %v", app.page)
	}
	app.switchWorkspace(def)
	if app.ws.Dir != def.Path {
		t.Errorf("切回默认工作区失败: %q", app.ws.Dir)
	}
	_ = workspaces.IsDefault(def)
}

// 6. 设置中「通用设置」与「导航与布局」合并：不再有重复分区与重复项。
func TestSettingsMergeGeneralAndLayout(t *testing.T) {
	app := newExportApp(t)
	app.settingsOpen = true
	app.settingsSection = "通用设置"
	tt := ui.NewTester(app.View, 1000, 640)

	if _, ok := tt.Find("设置项:导航与布局"); ok {
		t.Errorf("导航与布局分区应已合并, texts=%q", tt.Texts())
	}
	counts := map[string]int{}
	for _, s := range tt.Texts() {
		counts[s]++
	}
	for _, want := range []string{"显示左侧导航文字", "请求/响应排列", "主题", "启动时恢复上次打开的标签"} {
		if counts[want] != 1 {
			t.Errorf("设置项 %q 应只出现一次，实际 %d 次", want, counts[want])
		}
	}
}
