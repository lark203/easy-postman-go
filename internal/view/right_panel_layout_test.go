package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// panelLayoutApp 构造与用户截图一致的场景：form-data 请求体表格、带变量的环境、
// 一批历史记录与功能测试行。这些内容都会参与最小宽度计算，最容易把右侧面板顶出窗口。
func panelLayoutApp(t *testing.T) *App {
	t.Helper()
	app := funcTestWS(t)
	app.consoleOpen = true
	app.consoleH = 170
	tab := app.Cur()
	tab.Tab = 4
	tab.BodyType = "form-data"
	tab.FormData = []model.KV{
		{Enabled: true, Key: "name", Value: "wangss"},
		{Enabled: true, Key: "age", Value: "17"},
	}
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "演示环境", Active: true,
		Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "http://localhost:8080"},
			{Enabled: true, Key: "token", Value: "abc"},
		},
	}}
	app.envName = "演示环境"
	app.envSel = 0
	fillRealHistory(t, app, 80)
	app.funcRows = []funcRow{
		{ID: "r1", Selected: true},
		{ID: "r2", Selected: true},
	}
	app.funcHistory = &funcRunHistory{Start: time.Now().Add(-time.Second), End: time.Now()}
	app.funcHistory.Iterations = []funcIteration{{
		Index: 0, Start: time.Now(), End: time.Now(),
		Results: []funcRequestResult{
			{ID: "r1", Name: "登录", Method: "POST", Status: 200, Assertion: funcAssertPass},
			{ID: "r2", Name: "列表", Method: "GET", Status: 200, Assertion: funcAssertPass},
		},
	}}
	app.funcResultSel = "root"
	return app
}

// rightPanelBounds 校验：右侧面板完整落在窗口内，最右功能栏不被面板覆盖，主内容区止于面板左缘。
func rightPanelBounds(t *testing.T, tt *ui.Tester, width float32) {
	t.Helper()
	panel, okP := tt.Find("右侧功能面板")
	rail, okR := tt.Find("右侧功能栏")
	main, okM := tt.Find("主内容区")
	closeBtn, okC := tt.Find("关闭面板")
	if !okP || !okR || !okM || !okC {
		t.Fatalf("缺少元素：面板=%v 功能栏=%v 主内容区=%v 关闭按钮=%v，texts=%q",
			okP, okR, okM, okC, tt.Texts())
	}
	if panel.W < 259 {
		t.Errorf("右侧面板被压缩：W=%.1f，期望 260", panel.W)
	}
	if rail.W < 29 {
		t.Errorf("右侧功能栏被压缩：W=%.1f，期望 30", rail.W)
	}
	if panel.X+panel.W > rail.X+0.5 {
		t.Errorf("右侧面板压住功能栏：面板右缘=%.1f，功能栏左缘=%.1f", panel.X+panel.W, rail.X)
	}
	if rail.X+rail.W > width+0.5 {
		t.Errorf("右侧功能栏被推出窗口：右缘=%.1f，窗口宽=%.1f", rail.X+rail.W, width)
	}
	if main.X+main.W > panel.X+0.5 {
		t.Errorf("主内容区压住右侧面板：内容右缘=%.1f，面板左缘=%.1f", main.X+main.W, panel.X)
	}
	if closeBtn.X < panel.X-0.5 || closeBtn.X+closeBtn.W > panel.X+panel.W+0.5 {
		t.Errorf("面板关闭按钮不在面板内：按钮=(%.1f,%.1f)，面板=(%.1f,%.1f)",
			closeBtn.X, closeBtn.X+closeBtn.W, panel.X, panel.X+panel.W)
	}
}

// 打开任意右侧面板后，窗口在最小宽度下（含实际 984 内容宽）仍要完整显示面板与最右功能栏。
// 回归的是根因：中间内容列缺少 MinWidth(0)，其最小内容宽度（form-data 表格列宽、
// 历史工具栏等）会把面板和功能栏一起顶出窗口。
func TestRightPanelAlwaysFitsWindow(t *testing.T) {
	pages := []struct {
		name string
		page Page
	}{
		{"集合", PageCollections},
		{"环境", PageEnvironments},
		{"功能测试", PageFunctional},
		{"历史", PageHistory},
		{"工具集", PageToolkit},
	}
	for _, width := range []int{984, 1000} {
		for _, page := range pages {
			for _, panel := range []int{1, 2, 3} {
				name := page.name + "/面板" + string(rune('0'+panel))
				if width != 1000 {
					name += "/984"
				}
				t.Run(name, func(t *testing.T) {
					app := panelLayoutApp(t)
					app.page = page.page
					app.rightPanel = panel
					tt := ui.NewTester(app.View, width, 640)
					rightPanelBounds(t, tt, float32(width))
				})
			}
		}
	}
}

// 执行历史与内容区的分割线向右拖到上限时，右侧面板与最右功能栏必须留在窗口内，
// 内容区只能收缩 + 裁剪，不能被推出界面。这是 shell 中间列 MinWidth(0) 的共性修复。
func TestExecHistorySplitDragKeepsPanelVisible(t *testing.T) {
	app := layoutHistoryApp(t, 200)
	app.rightPanel = 3
	app.consoleOpen = false
	tt := ui.NewTester(app.View, 984, 640)

	left, okL := tt.Find("执行历史面板")
	_, okR := tt.Find("执行结果内容区")
	if !okL || !okR {
		t.Fatalf("找不到执行历史/内容区：left=%v right=%v", okL, okR)
	}
	x, y := left.X+left.W, left.Y+left.H/2
	tt.Move(x, y)
	tt.Press(x, y)
	tt.Move(x+160, y)
	tt.Frame()
	tt.Release(x+160, y)
	tt.Frame()

	left2, _ := tt.Find("执行历史面板")
	right2, _ := tt.Find("执行结果内容区")
	if left2.W <= left.W+10 {
		t.Errorf("分割线没有向右移动：左栏 %.1f → %.1f", left.W, left2.W)
	}
	if left2.W > 460.5 {
		t.Errorf("左栏超过 SplitLimits 上限：W=%.1f", left2.W)
	}
	panel, ok := tt.Find("右侧功能面板")
	if !ok {
		t.Fatalf("拖动后找不到右侧功能面板")
	}
	if right2.X+right2.W > panel.X+0.5 {
		t.Errorf("执行结果内容区被推出主内容区：右缘=%.1f，面板左缘=%.1f", right2.X+right2.W, panel.X)
	}
	rightPanelBounds(t, tt, 984)
}
