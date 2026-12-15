package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
)

// fillRealHistory 往真实历史 Store 灌数据。历史页读的是 a.hstore（不是 a.history），
// 用错字段会得出「历史页一切正常」的误导性结论。
func fillRealHistory(t *testing.T, app *App, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if err := app.hstore.Append(history.Entry{
			ID:     fmt.Sprintf("h%d", i),
			Time:   time.Now(),
			Method: "GET",
			URL:    fmt.Sprintf("http://api.test/%d", i),
			Status: 200,
		}); err != nil {
			t.Fatalf("灌入历史失败: %v", err)
		}
	}
}

func consoleHeight(tt *ui.Tester) (float32, bool) {
	r, ok := tt.Find("控制台面板")
	return r.H, ok
}

// 1) 所有页面数据再多，控制台高度都应稳定在约 170（集合页是正确参照）。
// mygo 里页面容器缺 MinHeight(0) 时最小高度=内容高度，会把固定高度的控制台挤出可视区。
func TestConsoleStableAcrossPages(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*App)
	}{
		{"集合页(参照)", func(a *App) { a.page = PageCollections }},
		{"环境页-100变量", func(a *App) {
			a.page = PageEnvironments
			a.envSel = 0
			if len(a.ws.Environments) == 0 {
				a.ws.Environments = append(a.ws.Environments, model.Environment{Name: "E", Active: true})
			}
			for i := 0; i < 100; i++ {
				a.ws.Environments[0].Variables = append(a.ws.Environments[0].Variables,
					model.KV{Enabled: true, Key: fmt.Sprintf("k%d", i), Value: "v"})
			}
		}},
		{"历史页-200行", func(a *App) {
			a.page = PageHistory
			fillRealHistory(t, a, 200)
		}},
		{"功能配置-50行", func(a *App) {
			a.page = PageFunctional
			a.funcTab = 0
			for i := 0; i < 50; i++ {
				a.funcRows = append(a.funcRows, funcRow{ID: fmt.Sprintf("r%d", i), Selected: true})
			}
		}},
		{"功能结果-60请求", func(a *App) {
			a.page = PageFunctional
			a.funcTab = 1
			fillResultHistory(a, 60)
		}},
		{"性能测试页", func(a *App) { a.page = PagePerformance }},
		{"工作区页", func(a *App) { a.page = PageWorkspaces }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := funcTestWS(t)
			app.consoleOpen = true
			app.consoleH = 170
			tc.setup(app)
			tt := ui.NewTester(app.View, 1200, 800)
			h, ok := consoleHeight(tt)
			if !ok {
				t.Fatalf("找不到控制台面板")
			}
			if h < 150 {
				t.Errorf("控制台被内容挤压: H=%.1f, 期望约 170", h)
			}
		})
	}
}

// fillResultHistory 造一份单轮、n 个请求的执行历史。
func fillResultHistory(a *App, n int) {
	now := time.Now()
	h := &funcRunHistory{Start: now.Add(-time.Second), End: now}
	it := funcIteration{Index: 0, Start: now, End: now}
	for i := 0; i < n; i++ {
		it.Results = append(it.Results, funcRequestResult{
			ID: fmt.Sprintf("q%d", i), Name: fmt.Sprintf("请求%d", i),
			Status: 200, Assertion: funcAssertPass, Cost: time.Millisecond,
		})
	}
	h.Iterations = append(h.Iterations, it)
	a.funcHistory = h
	a.funcResultSel = "root"
}

// 2) 表格高度必须被父容器约束（内容远超视口时仍只占视口高度），
// 这是 mygo 滚轮生效的必要条件（contentH > h）。
func TestHistoryTableHeightBounded(t *testing.T) {
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	app.page = PageHistory
	fillRealHistory(t, app, 200) // 200 行内容约 6000px
	tt := ui.NewTester(app.View, 1200, 800)
	r, ok := tt.Find("历史记录表")
	if !ok {
		t.Fatalf("历史表格缺少可定位标签")
	}
	if r.H > 650 {
		t.Errorf("历史表格高度未被约束: H=%.1f, 200 行应内部滚动而非撑满", r.H)
	}
}

func TestFuncConfigTableHeightBounded(t *testing.T) {
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	app.page = PageFunctional
	app.funcTab = 0
	for i := 0; i < 80; i++ {
		app.funcRows = append(app.funcRows, funcRow{ID: fmt.Sprintf("r%d", i), Selected: true})
	}
	tt := ui.NewTester(app.View, 1200, 800)
	r, ok := tt.Find("请求配置表")
	if !ok {
		t.Fatalf("请求配置表缺少可定位标签")
	}
	if r.H > 650 {
		t.Errorf("配置表高度未被约束: H=%.1f", r.H)
	}
}

func TestFuncResultTableHeightBounded(t *testing.T) {
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	app.page = PageFunctional
	app.funcTab = 1
	fillResultHistory(app, 80)
	tt := ui.NewTester(app.View, 1200, 800)
	r, ok := tt.Find("执行概览表")
	if !ok {
		t.Fatalf("执行概览表缺少可定位标签")
	}
	if r.H > 650 {
		t.Errorf("概览表高度未被约束: H=%.1f", r.H)
	}
}

// 3) 表格应铺满容器宽度（FillWidth），否则各列挤在左侧留大片空白。
func TestTablesFillWidth(t *testing.T) {
	for _, tc := range []struct {
		name, label string
		minW        float32
		setup       func(*testing.T, *App)
	}{
		{"历史表", "历史记录表", 900, func(t *testing.T, a *App) {
			a.page = PageHistory
			fillRealHistory(t, a, 10)
		}},
		{"配置表", "请求配置表", 900, func(_ *testing.T, a *App) {
			a.page = PageFunctional
			a.funcTab = 0
			a.funcRows = append(a.funcRows, funcRow{ID: "r1", Selected: true})
		}},
		// 概览表在 300px 左栏右侧的分栏内，父容器本身较窄；阈值按该分栏给。
		{"概览表", "执行概览表", 700, func(_ *testing.T, a *App) {
			a.page = PageFunctional
			a.funcTab = 1
			fillResultHistory(a, 3)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := funcTestWS(t)
			tc.setup(t, app)
			tt := ui.NewTester(app.View, 1200, 800)
			r, ok := tt.Find(tc.label)
			if !ok {
				t.Fatalf("找不到表格 %s", tc.label)
			}
			// 各列定宽之和远小于阈值，只有 FillWidth 生效才会铺满。
			if r.W < tc.minW {
				t.Errorf("表格未铺满宽度: W=%.1f, 期望 >=%.0f", r.W, tc.minW)
			}
		})
	}
}

// 4) 执行历史与内容区之间的分隔线应与拖动线合二为一：
// 不再有额外画的死线，两栏间距收拢到 1px（Split 自带的那条可拖线）。
func TestFuncDividerMergedWithDragHandle(t *testing.T) {
	app := layoutHistoryApp(t, 1)
	tt := ui.NewTester(app.View, 1200, 800)
	if _, ok := tt.Find("执行历史分隔线"); ok {
		t.Errorf("不应再单独画一条死线，分隔与拖动应合并为 Split 自带的那条线")
	}
	left, okL := tt.Find("执行历史面板")
	right, okR := tt.Find("执行结果内容区")
	if !okL || !okR {
		t.Fatalf("找不到左右两栏: left=%v right=%v", okL, okR)
	}
	gap := right.X - (left.X + left.W)
	if gap > 4 {
		t.Errorf("两栏间距过大(%.1f)，拖动线与分隔线应贴合", gap)
	}
}
