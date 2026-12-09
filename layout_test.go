package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

// 标题栏里的环境下拉必须能点开：整行 DragWindow 不能吞掉控件的点击。
func TestTitleBarEnvSelectClickable(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("演示环境"); err != nil {
		t.Fatalf("点击标题栏环境下拉失败: %v", err)
	}
	if !tt.HasText("无环境") {
		t.Errorf("下拉未展开，texts=%q", tt.Texts())
	}
}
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

		// 导航栏：条目必须完整落在 72 DIP 的栏内，且文字不越界。
		for _, label := range []string{"集合", "环境", "功能测试", "性能测试", "历史"} {
			r, ok := tt.Find(label)
			if !ok || r.W == 0 || r.H == 0 {
				t.Errorf("%dx%d: 导航栏缺少可见条目 %q", size[0], size[1], label)
				continue
			}
			if r.X < 0 || r.X+r.W > 72 {
				t.Errorf("%dx%d: 导航条目 %q 越界 (x=%.1f w=%.1f, 栏宽 72)", size[0], size[1], label, r.X, r.W)
			}
		}
	}
}

// 关闭按钮必须只在鼠标悬停标签时出现；未悬停时不构建。
func TestCloseButtonOnlyOnHover(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	// 折叠集合树，让同名文本只出现在标签栏，避免 Find 命中树里的那一行。
	if err := tt.Click("示例集合"); err != nil {
		t.Fatalf("折叠集合失败: %v", err)
	}
	if _, ok := tt.Find("关闭标签"); ok {
		t.Fatal("未悬停时不应出现关闭按钮")
	}

	tab, ok := tt.Find("GET 查询参数")
	if !ok {
		t.Fatalf("找不到标签标题，texts=%q", tt.Texts())
	}
	tt.Move(tab.X+tab.W/2, tab.Y+tab.H/2)

	if _, ok := tt.Find("关闭标签"); !ok {
		t.Error("悬停后应出现关闭按钮")
	}
}

// 标签右键菜单：关闭其他 / 关闭所有 必须真的生效，且不会在遍历中改切片。
func TestTabContextMenuCloseOthersAndAll(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("POST JSON"); err != nil { // 从集合树打开第二个标签
		t.Fatalf("打开第二个标签失败: %v", err)
	}
	if got := app.TabCount(); got != 2 {
		t.Fatalf("标签数 = %d, 期望 2", got)
	}
	// 折叠集合树，让同名文本只出现在标签栏。
	if err := tt.Click("示例集合"); err != nil {
		t.Fatal(err)
	}

	if err := tt.RightClick("POST JSON"); err != nil {
		t.Fatalf("右键标签失败: %v", err)
	}
	menu := tt.Menu()
	for _, want := range []string{"关闭", "关闭其他", "关闭右侧", "关闭所有"} {
		found := false
		for _, label := range menu {
			if label == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("右键菜单缺少 %q，实际 %v", want, menu)
		}
	}

	if err := tt.ChooseMenuItem("关闭其他"); err != nil {
		t.Fatalf("选择“关闭其他”失败: %v", err)
	}
	if app.TabCount() != 1 || app.Cur() == nil || app.Cur().Title != "POST JSON" {
		t.Fatalf("关闭其他后应只剩 POST JSON，实际 %d 个，当前 %+v", app.TabCount(), app.Cur())
	}

	if err := tt.RightClick("POST JSON"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭所有"); err != nil {
		t.Fatalf("选择“关闭所有”失败: %v", err)
	}
	if app.TabCount() != 0 {
		t.Errorf("关闭所有后标签数 = %d, 期望 0", app.TabCount())
	}
}

// 集合右键新建：请求必须落在该集合下，并立刻进入重命名。
func TestTreeCreateRequestInGroup(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.RightClick("基础请求"); err != nil {
		t.Fatalf("右键集合失败: %v", err)
	}
	menu := tt.Menu()
	for _, want := range []string{"新建请求", "新建集合", "重命名"} {
		found := false
		for _, label := range menu {
			if label == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("集合右键菜单缺少 %q，实际 %v", want, menu)
		}
	}

	if err := tt.ChooseMenuItem("新建请求"); err != nil {
		t.Fatalf("选择“新建请求”失败: %v", err)
	}
	if _, ok := tt.Find("重命名输入框"); !ok {
		t.Fatal("新建后应直接进入重命名态")
	}

	if err := tt.Click("重命名输入框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("按集合新增")
	if err := tt.Click("确定"); err != nil {
		t.Fatalf("点击确定失败: %v", err)
	}

	var created *model.Request
	ws.Walk(func(n *model.Node) {
		if n.IsRequest() && n.Data.Name == "按集合新增" {
			created = n.Data
		}
	})
	if created == nil {
		t.Fatalf("重命名未生效")
	}
	under := false
	ws.Walk(func(n *model.Node) {
		if n.IsGroup() && n.Name == "基础请求" {
			for _, ch := range n.Children {
				if ch.IsRequest() && ch.Data.ID == created.ID {
					under = true
				}
			}
		}
	})
	if !under {
		t.Error("新建的请求不在「基础请求」集合下")
	}
}

// 右键重命名请求：模型名与已打开标签的标题都要同步。
func TestRenameRequestUpdatesTab(t *testing.T) {
	ws, err := workspace.Open("testdata/demo-workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	// 树里的请求行先于标签栏构建，Find 会命中树行。
	if err := tt.RightClick("GET 查询参数"); err != nil {
		t.Fatalf("右键请求失败: %v", err)
	}
	if err := tt.ChooseMenuItem("重命名"); err != nil {
		t.Fatalf("选择“重命名”失败: %v", err)
	}
	if err := tt.Click("重命名输入框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("用户列表")
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}

	if got := ws.FindRequest("demo-get"); got == nil || got.Name != "用户列表" {
		t.Fatalf("模型未改名: %+v", got)
	}
	if app.Cur() == nil || app.Cur().Title != "用户列表" {
		t.Errorf("标签标题未同步: %+v", app.Cur())
	}
	if _, ok := tt.Find("用户列表"); !ok {
		t.Error("树里应显示新名字")
	}
}
