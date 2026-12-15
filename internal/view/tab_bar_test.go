package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 长方法名（OPTIONS / DELETE）不能被固定 34 的宽度截断。
func TestMethodBadgeShowsFullMethodName(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "选项请求", Method: "OPTIONS", URL: "https://x.test/a"})
	tt := ui.NewTester(app.View, 1000, 640)
	m, ok := tt.Find("OPTIONS")
	if !ok {
		t.Fatalf("找不到方法文本, texts=%q", tt.Texts())
	}
	if m.W < 36 {
		t.Errorf("方法名被截断: 宽度 %.1f（旧实现固定 34）", m.W)
	}
}

// 标签栏右侧下拉：列出全部标签可切换，底部有「新建请求」。
func TestTabBarDropdownSelectAndNew(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{{
		Type: "group", ID: "g1", Name: "集合",
		Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r1", Name: "第一个请求", Method: "GET", URL: "https://x.test/1"}},
			{Type: "request", Data: &model.Request{ID: "r2", Name: "第二个请求", Method: "POST", URL: "https://x.test/2"}},
		},
	}}
	app.OpenRequest(app.ws.Collections[0].Children[0].Data)
	app.OpenRequest(app.ws.Collections[0].Children[1].Data)
	tt := ui.NewTester(app.View, 1000, 640)

	if app.active != 1 {
		t.Fatalf("前置：active=%d", app.active)
	}
	if err := tt.Click("标签列表"); err != nil {
		t.Fatalf("点标签列表失败: %v", err)
	}
	row, ok := tt.Find("下拉标签:第一个请求")
	if !ok {
		t.Fatalf("下拉未列出标签, texts=%q", tt.Texts())
	}
	tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	if app.active != 0 {
		t.Errorf("点下拉标签未切换, active=%d", app.active)
	}

	if err := tt.Click("标签列表"); err != nil {
		t.Fatalf("再次点标签列表失败: %v", err)
	}
	nb, ok := tt.Find("下拉新建请求")
	if !ok {
		t.Fatalf("下拉缺少新建请求, texts=%q", tt.Texts())
	}
	tt.ClickAt(nb.X+nb.W/2, nb.Y+nb.H/2)
	if app.TabCount() != 3 {
		t.Errorf("下拉新建未生效, tabs=%d", app.TabCount())
	}
}
