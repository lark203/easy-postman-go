package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

// 视图在无窗口环境下渲染，点击与输入都按真实用户路径走。
func TestViewRendersAndSelectsRequest(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatalf("打开测试工作区失败: %v", err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1280, 800)

	if !tt.HasText("示例集合") {
		t.Fatalf("侧边栏未渲染集合名，texts=%q", tt.Texts())
	}
	if err := tt.Click("POST JSON"); err != nil {
		t.Fatalf("点击请求节点失败: %v", err)
	}
	if app.URL() != "{{baseUrl}}/post" {
		t.Errorf("点击后 URL = %q, 期望 {{baseUrl}}/post", app.URL())
	}
	if app.Method() != "POST" {
		t.Errorf("点击后方法 = %q, 期望 POST", app.Method())
	}
}
