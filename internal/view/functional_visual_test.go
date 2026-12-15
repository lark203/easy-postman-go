package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 造一份含一条通过、一条失败迭代的执行历史，供结果页视觉测试使用。
func visualHistoryApp(t *testing.T) *App {
	t.Helper()
	app := funcTestWS(t)
	now := time.Now()
	app.funcHistory = &funcRunHistory{
		Start: now.Add(-50 * time.Millisecond), End: now,
		Iterations: []funcIteration{
			{
				Index: 0, Start: now.Add(-50 * time.Millisecond), End: now,
				Results: []funcRequestResult{{
					ID: "r1", Name: "登录", Method: "POST", URL: "http://api.test/login",
					Status: 200, Cost: 12 * time.Millisecond, Assertion: funcAssertPass,
					ReqHeaders: map[string]string{"Content-Type": "application/json"},
					ReqBody:    `{"user":"admin"}`,
					RespBody:   `{"token":"abc"}`,
				}},
			},
			{
				Index: 1, Start: now.Add(-20 * time.Millisecond), End: now,
				Results: []funcRequestResult{{
					ID: "r2", Name: "列表", Method: "GET", URL: "http://api.test/list",
					Status: 500, Cost: 8 * time.Millisecond, Assertion: funcAssertFail,
				}},
			},
		},
	}
	app.funcResults = []HistoryEntry{{Time: now, Method: "POST", URL: "http://api.test/login", Status: 200}}
	app.funcTab = 1
	app.page = PageFunctional
	return app
}

// 1) 执行历史面板应有足够宽度（不再是最窄 170/300 上限）。
func TestFuncHistoryPanelWideEnough(t *testing.T) {
	app := visualHistoryApp(t)
	tt := ui.NewTester(app.View, 1200, 720)
	panel, ok := tt.Find("执行历史面板")
	if !ok {
		t.Fatalf("找不到执行历史面板, texts=%q", tt.Texts())
	}
	if panel.W < 240 {
		t.Errorf("执行历史面板太窄: W=%.1f, 期望至少 240", panel.W)
	}
}

// 2) 选中的执行历史节点应有高亮标记（自绘行的 Label 供测试与可读性）。
func TestFuncHistorySelectionHighlighted(t *testing.T) {
	app := visualHistoryApp(t)
	app.funcResultSel = "req:0:0"
	tt := ui.NewTester(app.View, 1200, 720)
	if _, ok := tt.Find("结果行选中:req:0:0"); !ok {
		t.Errorf("选中的请求节点应有高亮标记, texts=%q", tt.Texts())
	}
}

// 3) 请求节点前用彩色状态徽标：请求成功（含没有断言的 2xx）=绿色 ✓，失败=红色 ✕。
func TestFuncHistoryStatusBadges(t *testing.T) {
	app := visualHistoryApp(t)
	app.funcTreeOpen = map[string]bool{"root": true, "iter:0": true, "iter:1": true}
	tt := ui.NewTester(app.View, 1200, 720)
	if !tt.HasText("✓") {
		t.Errorf("通过的请求应显示对号徽标, texts=%q", tt.Texts())
	}
	if !tt.HasText("✕") {
		t.Errorf("失败的请求应显示错误徽标, texts=%q", tt.Texts())
	}
}

// 没有断言脚本但 HTTP 请求成功的节点，也应显示绿色对号，而不是灰色空心圆。
func TestFuncHistoryNoAssertionSuccessShowsCheck(t *testing.T) {
	app := funcTestWS(t)
	now := time.Now()
	app.funcHistory = &funcRunHistory{
		Start: now.Add(-20 * time.Millisecond), End: now,
		Iterations: []funcIteration{{
			Index: 0, Start: now.Add(-20 * time.Millisecond), End: now,
			Results: []funcRequestResult{{
				ID: "r1", Name: "无断言成功", Method: "GET", URL: "http://api.test/ok",
				Status: 200, Assertion: funcAssertNone,
			}},
		}},
	}
	app.funcTab = 1
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1200, 720)
	if !tt.HasText("✓") {
		t.Errorf("没有断言但请求成功应显示对号徽标, texts=%q", tt.Texts())
	}
}

// 执行结果概览表的「结果」列也要使用与左侧列表一致的成功/失败图标，
// 不能成功请求还是空心圆。
func TestFuncOverviewResultColumnUsesSuccessCheck(t *testing.T) {
	app := funcTestWS(t)
	now := time.Now()
	app.funcHistory = &funcRunHistory{
		Start: now.Add(-20 * time.Millisecond), End: now,
		Iterations: []funcIteration{{
			Index: 0, Start: now.Add(-20 * time.Millisecond), End: now,
			Results: []funcRequestResult{{
				ID: "r1", Name: "无断言成功", Method: "GET", URL: "http://api.test/ok",
				Status: 200, Assertion: funcAssertNone,
			}},
		}},
	}
	app.funcTab = 1
	app.funcResultSel = "root"
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1200, 720)
	checks := 0
	for _, s := range tt.Texts() {
		if s == "✓" {
			checks++
		}
	}
	if checks < 2 {
		t.Errorf("左侧列表和结果表应各显示一个对号，实际 %d 个, texts=%q", checks, tt.Texts())
	}
}

// 5) 三层节点都要有图标：根=概览、迭代=时钟、请求=状态徽标。
func TestFuncHistoryAllLevelsHaveIcons(t *testing.T) {
	app := visualHistoryApp(t)
	app.funcTreeOpen = map[string]bool{"root": true, "iter:0": true, "iter:1": true}
	tt := ui.NewTester(app.View, 1200, 720)
	for _, key := range []string{"root", "iter:0", "req:0:0"} {
		if _, ok := tt.Find("历史节点图标:" + key); !ok {
			t.Errorf("节点 %s 应有图标, texts=%q", key, tt.Texts())
		}
	}
}

// 6) 图标列应逐级缩进、层级对齐（修复请求节点比迭代节点还靠左的错位）。
func TestFuncHistoryIndentationAligned(t *testing.T) {
	app := visualHistoryApp(t)
	app.funcTreeOpen = map[string]bool{"root": true, "iter:0": true, "iter:1": true}
	tt := ui.NewTester(app.View, 1200, 720)
	root, ok1 := tt.Find("历史节点图标:root")
	iter, ok2 := tt.Find("历史节点图标:iter:0")
	req, ok3 := tt.Find("历史节点图标:req:0:0")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("三层图标都应可见, root=%v iter=%v req=%v, texts=%q", ok1, ok2, ok3, tt.Texts())
	}
	if !(root.X < iter.X && iter.X < req.X) {
		t.Errorf("图标应逐级缩进: root=%.1f iter=%.1f req=%.1f", root.X, iter.X, req.X)
	}
	d1, d2 := iter.X-root.X, req.X-iter.X
	if d1 < 6 || d1 > 30 || d2 < 6 || d2 > 30 {
		t.Errorf("每层缩进步长应约 16px: d1=%.1f d2=%.1f", d1, d2)
	}
}

// 4) 请求/响应详情分区应带颜色标题（用 Label 标识分区，避免依赖像素取色）。
func TestFuncDetailSectionsColored(t *testing.T) {
	app := visualHistoryApp(t)
	app.funcResultSel = "req:0:0"
	app.funcDetailTab = 0
	tt := ui.NewTester(app.View, 1200, 720)
	for _, label := range []string{"详情分区:URL", "详情分区:Sent Headers", "详情分区:Sent Body"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("请求详情应有彩色分区 %q, texts=%q", label, tt.Texts())
		}
	}
	app.funcDetailTab = 1
	tt = ui.NewTester(app.View, 1200, 720)
	for _, label := range []string{"详情分区:Status", "详情分区:Headers", "详情分区:Body"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("响应详情应有彩色分区 %q, texts=%q", label, tt.Texts())
		}
	}
}
