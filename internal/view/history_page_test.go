package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
)

// seedHistory 直接往 store 写数据（不走网络），供历史页的筛选/重放/删除测试使用。
func seedHistory(t *testing.T, app *App, entries []history.Entry) {
	t.Helper()
	base := time.Now().Add(-time.Hour).UTC()
	for i, e := range entries {
		e.Time = base.Add(time.Duration(i) * time.Minute)
		if err := app.hstore.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	app.history = app.hstore.All()
}

func filterFixture(t *testing.T) *App {
	t.Helper()
	app := appWithTab(t, &model.Request{ID: "r0", Name: "r0", Method: "GET", URL: "https://origin.test/"})
	seedHistory(t, app, []history.Entry{
		{Method: "GET", URL: "https://api.test/users", Status: 200},
		{Method: "POST", URL: "https://api.test/users", Status: 404},
		{Method: "GET", URL: "https://api.test/orders", Status: 500},
		{Method: "DELETE", URL: "https://api.test/users/1", Status: 0, Error: "refused"},
		{Method: "PUT", URL: "https://cdn.test/assets", Status: 302},
	})
	return app
}

// 搜索 / 方法 / 状态段三个条件组合生效，界面计数同步变化。
func TestHistoryFilterCombinationsInUI(t *testing.T) {
	app := filterFixture(t)
	app.page = PageHistory

	tests := []struct {
		name, query, method, status string
		want                        int
	}{
		{"默认", "", "全部方法", "全部状态", 5},
		{"URL 子串", "users", "全部方法", "全部状态", 3},
		{"方法", "", "GET", "全部状态", 2},
		{"2xx", "", "全部方法", "2xx", 1},
		{"失败", "", "全部方法", "失败", 1},
		{"三条件组合", "users", "GET", "2xx", 1},
		{"组合无结果", "users", "POST", "5xx", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app.historyQuery, app.historyMethod, app.historyStatus = tc.query, tc.method, tc.status
			if got := len(app.visibleHistory()); got != tc.want {
				t.Errorf("命中 %d 条，期望 %d", got, tc.want)
			}
			tt := ui.NewTester(app.View, 1000, 640)
			wantLabel := fmt.Sprintf("%d / 5 条", tc.want)
			if !tt.HasText(wantLabel) {
				t.Errorf("界面计数未同步为 %q, texts=%q", wantLabel, tt.Texts())
			}
			if tc.want == 0 && !tt.HasText("没有符合筛选条件的记录") {
				t.Errorf("空结果文案缺失, texts=%q", tt.Texts())
			}
		})
	}

	// 三个筛选控件必须真的渲染出来。
	app.historyQuery, app.historyMethod, app.historyStatus = "", "全部方法", "全部状态"
	tt := ui.NewTester(app.View, 1000, 640)
	for _, label := range []string{"历史搜索", "历史方法筛选", "历史状态筛选"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("找不到筛选控件 %q", label)
			continue
		}
		if r.W < 80 || r.H < 16 || r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 640 {
			t.Errorf("筛选控件 %q 越界或过小: %+v", label, r)
		}
	}
}

// 点击表格里的「重放」应打开新标签，并回填 method / url / headers。
func TestHistoryReplayOpensNewTab(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r0", Name: "原始", Method: "GET", URL: "https://origin.test/"})
	seedHistory(t, app, []history.Entry{{
		Method: "POST", URL: "https://replay.test/path?a=1", Status: 201,
		ReqHeaders: []history.KV{{Key: "X-Token", Value: "t-1"}},
	}})
	app.page = PageHistory

	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("重放") {
		t.Fatalf("表格缺少重放入口, texts=%q", tt.Texts())
	}
	if err := tt.Click("重放"); err != nil {
		t.Fatalf("点击重放失败: %v", err)
	}
	if app.TabCount() != 2 {
		t.Fatalf("重放后标签数 = %d，期望 2", app.TabCount())
	}
	if app.URL() != "https://replay.test/path?a=1" || app.Method() != "POST" {
		t.Errorf("重放未回填 URL/方法: %s %s", app.Method(), app.URL())
	}
	hs := app.Cur().Headers
	if len(hs) != 1 || hs[0].Key != "X-Token" || hs[0].Value != "t-1" {
		t.Errorf("重放未回填请求头: %+v", hs)
	}
	if app.page != PageCollections {
		t.Error("重放后未切回集合页")
	}
}

// 删除与清空必须经过二次确认：取消不生效，确定才生效。
func TestHistoryDeleteAndClearNeedConfirm(t *testing.T) {
	app := filterFixture(t)
	app.page = PageHistory
	id := app.hstore.All()[0].ID

	// 取消：条数不变。
	app.askHistoryConfirm("delete:"+id, "确定删除这条历史记录？")
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("确定删除这条历史记录？") {
		t.Fatalf("确认框未渲染, texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if app.HistoryCount() != 5 {
		t.Errorf("取消后条数 = %d，期望 5", app.HistoryCount())
	}

	// 确定：删掉一条。
	app.askHistoryConfirm("delete:"+id, "确定删除这条历史记录？")
	tt2 := ui.NewTester(app.View, 1000, 640)
	if err := tt2.Click("确定"); err != nil {
		t.Fatalf("点击确定失败: %v", err)
	}
	if app.HistoryCount() != 4 {
		t.Errorf("确认删除后条数 = %d，期望 4", app.HistoryCount())
	}

	// 清空确认。
	app.askHistoryConfirm("clear", "确定清空全部历史记录？")
	tt3 := ui.NewTester(app.View, 1000, 640)
	if !tt3.HasText("确定清空全部历史记录？") {
		t.Fatalf("清空确认框未渲染, texts=%q", tt3.Texts())
	}
	if err := tt3.Click("确定"); err != nil {
		t.Fatalf("点击确定失败: %v", err)
	}
	if app.HistoryCount() != 0 {
		t.Errorf("确认清空后条数 = %d，期望 0", app.HistoryCount())
	}
}

func TestCapLabelRoundTrip(t *testing.T) {
	for _, s := range []string{"100", "500", "1000", "不限"} {
		if got := capLabel(capFromLabel(s)); got != s {
			t.Errorf("%q → %d → %q", s, capFromLabel(s), got)
		}
	}
	if got := capFromLabel("乱写"); got != history.DefaultCap {
		t.Errorf("非法值应回退默认，实际 %d", got)
	}
}

// 设置上限为 100 后插入 150 条，只剩 100；下一次 Append 也按新上限裁剪，且重启后仍生效。
func TestHistoryCapSettingTakesEffect(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r0", Name: "r0", Method: "GET", URL: "https://x.test/"})
	app.draft.historyCap = "100"
	app.applyHistoryCap()
	if app.hstore.Cap() != 100 {
		t.Fatalf("上限 = %d，期望 100", app.hstore.Cap())
	}

	base := time.Now().Add(-time.Hour).UTC()
	for i := 0; i < 150; i++ {
		if err := app.hstore.Append(history.Entry{
			Time: base.Add(time.Duration(i) * time.Second), Method: "GET",
			URL: fmt.Sprintf("https://cap.test/%03d", i), Status: 200,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if app.HistoryCount() != 100 {
		t.Errorf("插入 150 条后 = %d，期望 100", app.HistoryCount())
	}
	if err := app.hstore.Append(history.Entry{
		Time: base.Add(200 * time.Second), Method: "GET", URL: "https://cap.test/new", Status: 201,
	}); err != nil {
		t.Fatal(err)
	}
	if app.HistoryCount() != 100 || app.hstore.All()[0].URL != "https://cap.test/new" {
		t.Errorf("下一次 Append 未按新上限裁剪: len=%d first=%q",
			app.HistoryCount(), app.hstore.All()[0].URL)
	}

	re, err := history.Open(app.ws.Dir, history.DefaultCap)
	if err != nil {
		t.Fatal(err)
	}
	if re.Cap() != 100 || re.Len() != 100 {
		t.Errorf("重启后上限/条数 = %d/%d，期望 100/100", re.Cap(), re.Len())
	}

	// 「不限」同样立即生效。
	app.draft.historyCap = "不限"
	app.applyHistoryCap()
	if app.hstore.Cap() != 0 {
		t.Errorf("不限时上限 = %d，期望 0", app.hstore.Cap())
	}
}

// 设置弹窗「历史记录」分区必须渲染出上限控件。
func TestHistoryCapSettingRenders(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r0", Name: "r0", Method: "GET", URL: "https://x.test/"})
	app.settingsOpen = true
	app.settingsSection = "历史记录"

	tt := ui.NewTester(app.View, 1000, 640)
	r, ok := tt.Find("历史上限")
	if !ok {
		t.Errorf("找不到历史上限控件, texts=%q", tt.Texts())
	} else if r.W < 120 || r.H < 16 || r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 640 {
		t.Errorf("历史上限控件越界或过小: %+v", r)
	}
	if !tt.HasText("历史记录上限") {
		t.Errorf("缺少标题, texts=%q", tt.Texts())
	}
}
