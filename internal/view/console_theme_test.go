package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 控制台面板底色与响应体一致，使用主题 Background（浅色为纯白），而不是 Surface。
func TestConsolePanelUsesBackgroundColor(t *testing.T) {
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
	if r>>8 != 0xff || g>>8 != 0xff || b>>8 != 0xff {
		t.Errorf("控制台面板底色应为纯白(Background): rgb=(%d,%d,%d) 采样点=(%d,%d) panel=%+v",
			r>>8, g>>8, b>>8, x, y, panel)
	}
}
