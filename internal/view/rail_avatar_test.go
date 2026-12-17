package view

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 左侧导航栏底部的头像：在菜单项之后，并且菜单很多/需要滚动时位置保持固定。
func TestRailAvatarFixedAtBottom(t *testing.T) {
	app := New(tempWS(t))
	tt := ui.NewTester(app.View, 1000, 640)
	avatar, ok := tt.Find("用户头像")
	if !ok || avatar.W == 0 || avatar.H == 0 {
		t.Fatalf("左侧导航栏缺少头像: ok=%v rect=%+v", ok, avatar)
	}
	history, ok := tt.Find("历史")
	if !ok {
		t.Fatal("左侧导航栏缺少历史入口")
	}
	if avatar.Y < history.Y+history.H {
		t.Errorf("头像应在导航项下方: avatar.Y=%.1f historyBottom=%.1f", avatar.Y, history.Y+history.H)
	}
	if avatar.X < 0 || avatar.X+avatar.W > 72 {
		t.Errorf("头像越出 72 DIP 导航栏: x=%.1f w=%.1f", avatar.X, avatar.W)
	}

	// 追加大量导航项使菜单区溢出滚动；头像仍应保持同一底部位置。
	origLen := len(pageNav)
	t.Cleanup(func() { pageNav = pageNav[:origLen] })
	for i := 0; i < 30; i++ {
		pageNav = append(pageNav, struct {
			Page  Page
			Label string
			Icon  *ui.SVG
		}{Page: PageCollections, Label: fmt.Sprintf("测试菜单%d", i), Icon: iconGrid})
	}
	app2 := New(tempWS(t))
	tt2 := ui.NewTester(app2.View, 1000, 640)
	avatar2, ok := tt2.Find("用户头像")
	if !ok || avatar2.W == 0 || avatar2.H == 0 {
		t.Fatalf("菜单溢出后头像不可见: ok=%v rect=%+v", ok, avatar2)
	}
	if avatar2.Y != avatar.Y || avatar2.H != avatar.H {
		t.Errorf("菜单溢出后头像位置变化: before=%+v after=%+v", avatar, avatar2)
	}
	if avatar2.Y < history.Y+history.H {
		t.Errorf("菜单溢出后头像应固定在底部: avatar.Y=%.1f historyBottom=%.1f", avatar2.Y, history.Y+history.H)
	}
}
