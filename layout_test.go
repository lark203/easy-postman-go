package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

// 标题栏里的环境下拉必须能点开：整行 DragWindow 不能吞掉控件的点击。
func TestTitleBarEnvSelectClickable(t *testing.T) {
	ws := tempWorkspace(t)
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
	ws := tempWorkspace(t)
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
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if _, ok := tt.Find("关闭标签"); ok {
		t.Fatal("未悬停时不应出现关闭按钮")
	}

	tab, ok := tt.Find("标签:GET 查询参数")
	if !ok {
		t.Fatalf("找不到标签，texts=%q", tt.Texts())
	}
	tt.Move(tab.X+tab.W/2, tab.Y+tab.H/2)

	if _, ok := tt.Find("关闭标签"); !ok {
		t.Error("悬停后应出现关闭按钮")
	}
}

// 标签右键菜单：关闭其他 / 关闭所有 必须真的生效，且不会在遍历中改切片。
func TestTabContextMenuCloseOthersAndAll(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("POST JSON"); err != nil { // 从集合树打开第二个标签
		t.Fatalf("打开第二个标签失败: %v", err)
	}
	if got := app.TabCount(); got != 2 {
		t.Fatalf("标签数 = %d, 期望 2", got)
	}
	if err := tt.RightClick("标签:POST JSON"); err != nil {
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

	if err := tt.RightClick("标签:POST JSON"); err != nil {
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
	ws := tempWorkspace(t)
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
	tt.Key(0, ui.KeyEnter)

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
	ws := tempWorkspace(t)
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
	tt.Key(0, ui.KeyEnter)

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

// 选中集合后，标签栏的“+”应把新请求建到该集合下。
func TestNewRequestUsesSelectedGroup(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("基础请求"); err != nil {
		t.Fatalf("选中集合失败: %v", err)
	}
	if app.SelectedGroup() == nil {
		t.Fatalf("点击集合后未选中，texts=%q", tt.Texts())
	}
	if err := tt.Click("新建请求"); err != nil {
		t.Fatalf("点击新建请求失败: %v", err)
	}
	// 标签栏新建不进入重命名：直接以默认名字落库。
	var created *model.Request
	ws.Walk(func(n *model.Node) {
		if n.IsRequest() && n.Data.Name == "新建请求" {
			created = n.Data
		}
	})
	if created == nil {
		t.Fatalf("没有创建请求")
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
		parents := []string{}
		ws.Walk(func(n *model.Node) {
			if n.IsGroup() {
				for _, ch := range n.Children {
					if ch.IsRequest() && ch.Data.ID == created.ID {
						parents = append(parents, n.Name)
					}
				}
			}
		})
		t.Errorf("新请求没有落在选中的集合下；实际父集合=%v，当前选中=%v", parents, app.SelectedGroup())
	}
}

// 删除请求必须经过确认；确认后模型与标签同时消失。
func TestDeleteRequestNeedsConfirm(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.RightClick("POST JSON"); err != nil {
		t.Fatalf("右键请求失败: %v", err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("选择删除失败: %v", err)
	}
	// 确认框出现后，先取消，模型应保持不变。
	if !tt.HasText("删除请求「POST JSON」？") {
		t.Fatalf("未出现删除确认，texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if ws.FindRequest("demo-post") == nil {
		t.Fatal("取消后请求不应被删除")
	}

	// 再次删除并确认。
	if err := tt.RightClick("POST JSON"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("点击确认删除失败: %v", err)
	}
	if ws.FindRequest("demo-post") != nil {
		t.Error("确认后请求应被删除")
	}
}

// tempWorkspace 把 testdata 的工作区复制到临时目录再打开。
// 测试会创建/改名/删除节点，绝不能直接写在仓库的 fixture 上。
func tempWorkspace(t *testing.T) *workspace.Workspace {
	t.Helper()
	dst := t.TempDir()
	for _, name := range []string{"collections.json", "environments.json"} {
		src := filepath.Join("testdata", "demo-workspace", name)
		buf, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", src, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), buf, 0o644); err != nil {
			t.Fatalf("写入临时工作区失败: %v", err)
		}
	}
	ws, err := workspace.Open(dst)
	if err != nil {
		t.Fatalf("打开临时工作区失败: %v", err)
	}
	return ws
}

// 未保存改动应落在标签的小圆点（Dirty），保存后清除。
func TestTabDirtyDotLifecycle(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if app.Cur() == nil {
		t.Fatal("启动后应有打开的标签")
	}
	if app.Cur().Dirty() {
		t.Fatal("初始状态不应是未保存")
	}

	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("点击 URL 输入框失败: %v", err)
	}
	tt.Type("/extra")
	if !app.Cur().Dirty() {
		t.Error("改动后标签应标记为未保存")
	}
	if _, ok := tt.Find("未保存"); !ok {
		t.Error("改动后标签上应出现未保存小圆点")
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if app.Cur().Dirty() {
		t.Error("保存后标签不应再标记未保存")
	}
	// 圆点容器仍在（占位），但不应再画点：这里只断言状态已清除。
}

// 右侧功能栏：代码片段面板可展开并把片段插入后置脚本。
func TestRightRailSnippetInsert(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("代码片段"); err != nil {
		t.Fatalf("点击代码片段失败: %v", err)
	}
	if !tt.HasText("点击插入到后置脚本") {
		t.Fatalf("片段面板未展开，texts=%q", tt.Texts())
	}
	if err := tt.Click("断言状态码 200"); err != nil {
		t.Fatalf("点击片段失败: %v", err)
	}
	cur := app.Cur()
	if cur == nil || !strings.Contains(cur.PostScript(), "pm.test") {
		t.Fatalf("片段未插入后置脚本: %+v", cur)
	}
	if cur.Tab != 5 || cur.ScriptTab != 1 {
		t.Errorf("插入后应切到后置脚本页，实际 Tab=%d ScriptTab=%d", cur.Tab, cur.ScriptTab)
	}
}

// 状态栏的集合栏开关应真的收起/展开左侧树。
func TestSidebarToggle(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("切换集合栏"); err != nil {
		t.Fatalf("点击切换集合栏失败: %v", err)
	}
	if tt.HasText("示例集合") {
		t.Error("收起后集合树不应再渲染")
	}
	if err := tt.Click("切换集合栏"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("示例集合") {
		t.Error("再次点击应恢复集合树")
	}
}
