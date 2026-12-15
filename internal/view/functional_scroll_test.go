package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// funcScrollApp 造 80 个不同请求并全部加载到功能测试配置表。
// 行 key 必须唯一，否则 Table 的重复 key 诊断会 panic。
func funcScrollApp(t *testing.T, n int) *App {
	t.Helper()
	app := funcTestWS(t)
	children := make([]*model.Node, 0, n)
	for i := 0; i < n; i++ {
		children = append(children, &model.Node{Type: "request", Data: &model.Request{
			ID: fmt.Sprintf("m%d", i), Name: fmt.Sprintf("请求%02d", i),
			Method: "GET", URL: fmt.Sprintf("https://api.test/%d", i),
		}})
	}
	app.ws.Collections = append(app.ws.Collections,
		&model.Node{Type: "group", ID: "many", Name: "批量请求", Children: children})
	for i := 0; i < n; i++ {
		app.funcRows = append(app.funcRows, funcRow{ID: fmt.Sprintf("m%d", i), Selected: true})
	}
	app.page = PageFunctional
	app.funcTab = 0
	app.consoleOpen = true
	app.consoleH = 170
	return app
}

// 请求配置表必须能用滚轮纵向滚动。回归：Table 的 ListState 每帧新建会被当成新表，
// 滚动位置每帧归零，表格看起来「滚不动」。
func TestFuncConfigTableScrollsWithWheel(t *testing.T) {
	app := funcScrollApp(t, 80)
	tt := ui.NewTester(app.View, 1000, 640)
	table, ok := tt.Find("请求配置表")
	if !ok {
		t.Fatalf("找不到请求配置表")
	}
	if !tt.HasText("请求00") {
		t.Fatalf("滚动前首行应在视口内")
	}
	cx, cy := table.X+table.W/2, table.Y+table.H/2+20
	tt.Move(cx, cy)
	tt.Wheel(cx, cy, 0, 200)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("请求00") {
		t.Errorf("滚轮后首行仍在视口内，请求配置表没有滚动")
	}
}

// 执行概览表同样必须能纵向滚动（滚轮/触控板）。滚到底后应看到最后一轮，首轮行离开视口。
func TestFuncResultOverviewTableScrolls(t *testing.T) {
	app := layoutHistoryApp(t, 80)
	tt := ui.NewTester(app.View, 1000, 640)
	table, ok := tt.Find("执行概览表")
	if !ok {
		t.Fatalf("找不到执行概览表")
	}
	if !tt.HasText("#1") {
		t.Fatalf("滚动前应看到第一轮行")
	}
	cx, cy := table.X+table.W/2, table.Y+table.H/2+20
	tt.Move(cx, cy)
	tt.Scroll(cx, cy, 0, 100000)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("#1") {
		t.Errorf("滚动到底后第一轮行仍在视口内，执行概览表没有滚动")
	}
	if !tt.HasText("#3") {
		t.Errorf("滚动到底后应看到最后一轮行")
	}
}
