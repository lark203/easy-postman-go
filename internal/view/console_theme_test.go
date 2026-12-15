package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 控制台做成浮层卡片：使用 Surface 底色、顶部留白与阴影，和主内容区拉开差异。
func TestConsolePanelUsesSurfaceAndFloats(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	app.consoleOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	panel, ok := tt.Find("控制台面板")
	if !ok {
		t.Fatalf("找不到控制台面板, texts=%q", tt.Texts())
	}
	img := tt.Image()
	x := int(panel.X + panel.W - 24)
	y := int(panel.Y + panel.H - 24)
	r, g, b, _ := img.At(x, y).RGBA()
	if r>>8 != 0xf4 || g>>8 != 0xf4 || b>>8 != 0xf5 {
		t.Errorf("控制台面板底色应为浅灰(Surface #f4f4f5): rgb=(%d,%d,%d) 采样点=(%d,%d) panel=%+v",
			r>>8, g>>8, b>>8, x, y, panel)
	}
}
