package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 控制台做成直角平面面板：使用 Surface 底色、顶部留白，不加圆角与阴影。
func TestConsolePanelUsesSurfaceWithoutShadowOrRadius(t *testing.T) {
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
	// 面板保持直角：左上角内侧 2 DIP 处也应是 Surface，而不是圆角外的底色/阴影。
	cr, cg, cb, _ := img.At(int(panel.X+2), int(panel.Y+2)).RGBA()
	if cr>>8 != 0xf4 || cg>>8 != 0xf4 || cb>>8 != 0xf5 {
		t.Errorf("控制台面板不应使用圆角: 左上角 rgb=(%d,%d,%d) panel=%+v",
			cr>>8, cg>>8, cb>>8, panel)
	}
	// 面板上方留白处应保持主内容底色，不应出现阴影压暗。
	sr, sg, sb, _ := img.At(int(panel.X+10), int(panel.Y-2)).RGBA()
	if sr>>8 < 0xfc || sg>>8 < 0xfc || sb>>8 < 0xfc {
		t.Errorf("控制台面板不应有阴影: 上方 rgb=(%d,%d,%d) panel=%+v",
			sr>>8, sg>>8, sb>>8, panel)
	}
}
