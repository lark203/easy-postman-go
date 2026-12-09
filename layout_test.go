package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

// 布局回归：在目标窗口尺寸下，右侧的按钮与页签必须完整落在窗口内。
// 用无窗口渲染器测量真实几何，避免只靠肉眼看截图。
func TestLayoutFitsWindow(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)

	for _, size := range [][2]int{{1000, 640}, {1180, 760}} {
		tt := ui.NewTester(app.View, size[0], size[1])
		for _, label := range []string{"发送", "保存", "设置", "时间线"} {
			r, ok := tt.Find(label)
			if !ok || r.W == 0 || r.H == 0 {
				t.Errorf("%dx%d: 找不到可见元素 %q", size[0], size[1], label)
				continue
			}
			if r.X+r.W > float32(size[0]) {
				t.Errorf("%dx%d: %q 右边缘 %.1f 超出窗口 %d", size[0], size[1], label, r.X+r.W, size[0])
			}
		}
	}
}
