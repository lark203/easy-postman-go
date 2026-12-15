package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 造一份含两轮迭代、每轮多个请求的执行历史，供表格布局测试使用。
func layoutHistoryApp(t *testing.T, reqsPerIter int) *App {
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	now := time.Now()
	h := &funcRunHistory{Start: now.Add(-time.Second), End: now}
	for i := 0; i < 3; i++ {
		it := funcIteration{Index: i, Start: now, End: now}
		for j := 0; j < reqsPerIter; j++ {
			it.Results = append(it.Results, funcRequestResult{
				ID: fmt.Sprintf("r%d", j), Name: fmt.Sprintf("请求%d", j),
				Status: 200, Assertion: funcAssertPass, Cost: time.Millisecond,
			})
		}
		h.Iterations = append(h.Iterations, it)
	}
	app.funcHistory = h
	app.funcTab = 1
	app.funcResultSel = "root"
	app.page = PageFunctional
	return app
}

// 1) 功能测试页数据再多，控制台高度也应稳定（不被撑高到只剩 34）。
func TestFuncConsoleStableWithManyRows(t *testing.T) {
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	app.page = PageFunctional
	app.funcTab = 0
	for i := 0; i < 40; i++ {
		app.funcRows = append(app.funcRows, funcRow{ID: fmt.Sprintf("r%d", i), Selected: true})
	}
	tt := ui.NewTester(app.View, 1200, 800)
	panel, ok := tt.Find("控制台面板")
	if !ok {
		t.Fatalf("找不到控制台面板")
	}
	if panel.H < 150 {
		t.Errorf("功能页数据多时控制台被挤压: H=%.1f, 期望约 170", panel.H)
	}
}

// 2) 执行结果概览的迭代列应显示请求实际所属轮次，不全是 #1。
func TestFuncResultIterColumnVaries(t *testing.T) {
	app := layoutHistoryApp(t, 2)
	tt := ui.NewTester(app.View, 1200, 800)
	texts := tt.Texts()
	has2, has3 := false, false
	for _, s := range texts {
		if s == "#2" {
			has2 = true
		}
		if s == "#3" {
			has3 = true
		}
	}
	if !has2 || !has3 {
		t.Errorf("概览表迭代列应显示不同轮次(#1/#2/#3), texts=%q", texts)
	}
}

// 3) 执行历史与内容区由 Split 自带的 1px 线分隔，且该线就是可拖动的 handle。
// 不再额外画死线，避免「一条死线 + 一条拖动线」割裂。
func TestFuncHistoryHasDivider(t *testing.T) {
	app := layoutHistoryApp(t, 1)
	tt := ui.NewTester(app.View, 1200, 800)
	if _, ok := tt.Find("执行历史分隔线"); ok {
		t.Errorf("分隔线应与拖动线合并，不应再单独画一条死线")
	}
	if _, ok := tt.Find("执行结果内容区"); !ok {
		t.Errorf("右侧内容区应存在且与左栏由 Split 分隔, texts=%q", tt.Texts())
	}
}

// 4) 列宽应可持久化：App 持有稳定的 TableLayout 状态字段。
func TestFuncColumnLayoutStateExists(t *testing.T) {
	app := funcTestWS(t)
	if app.funcCols.Widths == nil {
		app.funcCols.Widths = map[string]float32{}
	}
	app.funcCols.Widths["name"] = 260
	if app.funcCols.Widths["name"] != 260 {
		t.Fatalf("功能配置列宽状态应可保存")
	}
	if app.funcResultCols.Widths == nil {
		app.funcResultCols.Widths = map[string]float32{}
	}
	app.funcResultCols.Widths["name"] = 300
	if app.funcResultCols.Widths["name"] != 300 {
		t.Fatalf("结果概览列宽状态应可保存")
	}
}
