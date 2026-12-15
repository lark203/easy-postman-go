package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 右侧代码片段 / 请求概览面板的关闭按钮统一为无边框图标按钮：
// 尺寸与弹窗关闭按钮一致（24×13），没有按钮边框，点击可关闭面板。
func TestRightPanelCloseButtonBorderlessAndCloses(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tt := ui.NewTester(app.View, 1000, 640)

	for _, open := range []struct {
		label string
		panel int
	}{
		{"代码片段", 1},
		{"请求概览", 2},
		{"请求变量", 3},
	} {
		if err := tt.Click(open.label); err != nil {
			t.Fatalf("点击 %s 失败: %v", open.label, err)
		}
		tt.Frame()
		if app.rightPanel != open.panel {
			t.Fatalf("%s 面板未展开: rightPanel=%d", open.label, app.rightPanel)
		}
		btn, ok := tt.Find("关闭面板")
		if !ok {
			t.Fatalf("%s 面板缺少关闭按钮", open.label)
		}
		if btn.W > 24.5 || btn.H > 24.5 {
			t.Errorf("%s 关闭按钮尺寸应与其他一致(24): got %.1fx%.1f", open.label, btn.W, btn.H)
		}
		// 无边框断言：关闭按钮左边缘中点的像素应与标题栏背景一致。
		img := tt.Image()
		refR, refG, refB, _ := img.At(int(btn.X-8), int(btn.Y+btn.H/2)).RGBA()
		edgeR, edgeG, edgeB, _ := img.At(int(btn.X), int(btn.Y+btn.H/2)).RGBA()
		if refR != edgeR || refG != edgeG || refB != edgeB {
			t.Errorf("%s 关闭按钮仍带边框: bg=(%d,%d,%d) edge=(%d,%d,%d)",
				open.label, refR>>8, refG>>8, refB>>8, edgeR>>8, edgeG>>8, edgeB>>8)
		}
		if err := tt.Click("关闭面板"); err != nil {
			t.Fatalf("点击关闭面板失败: %v", err)
		}
		tt.Frame()
		if app.rightPanel != 0 {
			t.Errorf("%s 面板关闭后 rightPanel=%d", open.label, app.rightPanel)
		}
	}
}
