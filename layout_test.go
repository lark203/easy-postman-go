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

// 选中集合后，标签下拉里的「新建请求」应把新请求建到该集合下。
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
	// 记录新建前的请求 ID：工作区里可能已有同名「新建请求」（用户自己建的），
	// 按名字找会抓错，必须按「新增的 ID」定位。
	before := map[string]bool{}
	ws.Walk(func(n *model.Node) {
		if n.IsRequest() {
			before[n.Data.ID] = true
		}
	})
	// 标签栏已移除独立的「+」按钮：从标签下拉面板底部的「新建请求」进入。
	if err := tt.Click("标签列表"); err != nil {
		t.Fatalf("打开标签下拉失败: %v", err)
	}
	if err := tt.Click("下拉新建请求"); err != nil {
		t.Fatalf("点击下拉新建请求失败: %v", err)
	}
	t.Logf("点击后 selectedGroup=%v tabs=%d", app.SelectedGroup().Name, app.TabCount())
	var created *model.Request
	ws.Walk(func(n *model.Node) {
		if n.IsRequest() && !before[n.Data.ID] {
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

// demoCollectionsJSON / demoEnvironmentsJSON 是演示工作区的内置副本。
// 原先放在 testdata/demo-workspace，该目录已从仓库移除；测试改为自带 fixture，
// 不再依赖仓库目录（也避免测试写脏仓库）。
const demoCollectionsJSON = `[
    {
        "type": "group",
        "id": "demo-collection",
        "name": "示例集合",
        "description": "演示工作区，格式与 EasyPostman 完全一致。",
        "children": [
            {
                "type": "group",
                "id": "demo-basic",
                "name": "基础请求",
                "children": [
                    {
                        "type": "request",
                        "data": {
                            "id": "demo-get",
                            "name": "GET 查询参数",
                            "method": "GET",
                            "url": "{{baseUrl}}/get",
                            "headersList": [
                                {"enabled": true, "key": "Accept", "value": "application/json"}
                            ],
                            "paramsList": [
                                {"enabled": true, "key": "source", "value": "easy-postman-go"}
                            ],
                            "bodyType": "none",
                            "postscript": "pm.test('status is 200', function () { pm.response.to.have.status(200); });"
                        }
                    },
                    {
                        "type": "request",
                        "data": {
                            "id": "demo-post",
                            "name": "POST JSON",
                            "method": "POST",
                            "url": "{{baseUrl}}/post",
                            "headersList": [
                                {"enabled": true, "key": "Content-Type", "value": "application/json"}
                            ],
                            "bodyType": "raw",
                            "body": "{\n    \"hello\": \"world\"\n}"
                        }
                    }
                ]
            }
        ]
    }
]`

const demoEnvironmentsJSON = `[
    {
        "id": "demo-env",
        "name": "演示环境",
        "active": true,
        "variableList": [
            {"enabled": true, "key": "baseUrl", "value": "https://httpbingo.org"},
            {"enabled": true, "key": "token", "value": ""}
        ]
    }
]`

// tempWorkspace 用内置 fixture 造一个临时工作区。
// 测试会创建/改名/删除节点，绝不能直接写在仓库里。
func tempWorkspace(t *testing.T) *workspace.Workspace {
	t.Helper()
	dst := t.TempDir()
	files := map[string]string{
		"collections.json":  demoCollectionsJSON,
		"environments.json": demoEnvironmentsJSON,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dst, name), []byte(body), 0o644); err != nil {
			t.Fatalf("写入临时工作区失败: %v", err)
		}
	}
	// 这批界面测试需要直接看到集合里的请求，相当于用户上次已经把分组展开并保存过。
	if err := os.MkdirAll(filepath.Join(dst, ".easypostman"), 0o755); err != nil {
		t.Fatalf("创建临时设置目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".easypostman", "settings.json"),
		[]byte(`{"openGroups":["demo-collection","demo-basic"]}`), 0o644); err != nil {
		t.Fatalf("写入临时展开状态失败: %v", err)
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

// 右侧功能栏：代码片段面板可展开并按片段用途插入脚本。
func TestRightRailSnippetInsert(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("代码片段"); err != nil {
		t.Fatalf("点击代码片段失败: %v", err)
	}
	if !tt.HasText("点击插入到对应脚本（前置 / 后置）") {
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

// 状态栏第一个开关隐藏导航文字：紧凑模式下条目只剩图标、宽度收窄。
func TestRailLabelsToggle(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	wide, ok := tt.Find("功能测试")
	if !ok || wide.W < 50 {
		t.Fatalf("默认应显示文字（条目较宽），实际 %+v ok=%v", wide, ok)
	}
	if err := tt.Click("隐藏导航文字"); err != nil {
		t.Fatalf("点击隐藏导航文字失败: %v", err)
	}
	narrow, ok := tt.Find("功能测试")
	if !ok {
		t.Fatal("隐藏文字后条目仍应存在")
	}
	if narrow.W > 32 {
		t.Errorf("隐藏文字后条目应收窄，实际宽度 %.1f", narrow.W)
	}
	if err := tt.Click("显示导航文字"); err != nil {
		t.Fatal(err)
	}
	again, _ := tt.Find("功能测试")
	if again.W < 50 {
		t.Errorf("恢复后条目应变宽，实际 %.1f", again.W)
	}
}

// 控制台开关与布局切换。
func TestConsoleAndLayoutToggle(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("控制台"); err != nil {
		t.Fatalf("点击控制台失败: %v", err)
	}
	if !tt.HasText("暂无输出") {
		t.Errorf("控制台未展开，texts=%q", tt.Texts())
	}
	if err := tt.Click("隐藏控制台"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("暂无输出") {
		t.Error("控制台应已关闭")
	}

	if err := tt.Click("切换请求/响应布局"); err != nil {
		t.Fatalf("点击布局切换失败: %v", err)
	}
	if !app.LayoutSide() {
		t.Error("布局应切到左右排列")
	}
	if err := tt.Click("切换请求/响应布局"); err != nil {
		t.Fatal(err)
	}
	if app.LayoutSide() {
		t.Error("再次点击应切回上下排列")
	}
}

// Cookie 弹窗：没有响应时给出空态，不崩溃；点关闭可退出。
func TestCookieDialogEmpty(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("Cookie"); err != nil {
		t.Fatalf("点击 Cookie 失败: %v", err)
	}
	for _, want := range []string{"Cookie 管理器", "暂无 Cookie"} {
		if !tt.HasText(want) {
			t.Errorf("Cookie 弹窗缺少 %q，texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭 Cookie"); err != nil {
		t.Fatalf("关闭弹窗失败: %v", err)
	}
	if tt.HasText("暂无 Cookie") {
		t.Error("关闭后弹窗应消失")
	}
}

// 设置弹窗：左侧分类 + 右侧设置项；改草稿点「保存」才生效。
func TestSettingsDialog(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if before := app.RailLabels(); !before {
		t.Fatal("默认应显示导航文字")
	}
	if err := tt.Click("打开设置"); err != nil {
		t.Fatalf("点击设置失败: %v", err)
	}
	for _, want := range []string{"设置", "通用设置", "主题", "请求/响应排列"} {
		if !tt.HasText(want) {
			t.Errorf("设置弹窗缺少 %q，texts=%q", want, tt.Texts())
		}
	}

	// 取消草稿里的「显示左侧导航文字」，保存后应生效。
	if err := tt.Click("显示左侧导航文字"); err != nil {
		t.Fatalf("点击复选框失败: %v", err)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if app.RailLabels() {
		t.Error("保存后导航文字应关闭")
	}
	if tt.HasText("请求/响应排列") {
		t.Error("保存后弹窗应关闭")
	}
}

// hasVisible 在可见文本里查找（Label/Tooltip 不算可见文本）。
func hasVisible(texts []string, want string) bool {
	for _, s := range texts {
		if s == want {
			return true
		}
	}
	return false
}

// 参数/请求头表格最后一列的删除按钮必须完整落在窗口内，不被右边界裁掉。
func TestKVTableLastColumnVisible(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("参数"); err != nil {
		t.Fatalf("切到参数页失败: %v", err)
	}
	r, ok := tt.Find("删除该行")
	if !ok {
		t.Fatalf("参数表应渲染删除按钮，texts=%q", tt.Texts())
	}
	if r.W < 16 || r.H < 16 {
		t.Errorf("删除按钮被裁切：rect=%+v", r)
	}
	if r.X+r.W > 1000 {
		t.Errorf("删除按钮超出窗口右边界：x+w=%.1f > 1000", r.X+r.W)
	}

	if err := tt.Click("请求头"); err != nil {
		t.Fatal(err)
	}
	if r, ok := tt.Find("删除该行"); !ok || r.W < 16 {
		t.Errorf("请求头表的删除按钮不可用：%+v ok=%v", r, ok)
	}
}

// 控制台必须落在内容区内（不压住左导航），状态栏最右按钮与右侧功能栏对齐。
func TestConsoleInsideContentAndStatusAlign(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("控制台"); err != nil {
		t.Fatalf("打开控制台失败: %v", err)
	}
	if _, ok := tt.Find("暂无输出"); !ok {
		t.Fatalf("控制台未渲染，texts=%q", tt.Texts())
	}
	// 左导航宽 72：控制台面板左缘必须紧贴它，分隔线才不会断。
	panel, ok := tt.Find("控制台面板")
	if !ok {
		t.Fatal("找不到控制台面板")
	}
	if panel.X < 70 || panel.X > 75 {
		t.Errorf("控制台面板左缘应贴着左导航右缘（≈72）：x=%.1f", panel.X)
	}

	// 状态栏最右按钮（Cookie）右边缘应贴近窗口右缘（对齐右侧功能栏图标）。
	// 关闭按钮与面板上边界之间要有留白，不能贴边。
	closeBtn, ok := tt.Find("隐藏控制台")
	if !ok {
		t.Fatal("控制台缺少关闭按钮")
	}
	if gap := closeBtn.Y - panel.Y; gap < 4 {
		t.Errorf("关闭按钮贴上边界：间距 %.1f DIP", gap)
	}

	cookie, ok := tt.Find("Cookie")
	if !ok {
		t.Fatal("状态栏缺少 Cookie 按钮")
	}
	if cookie.X+cookie.W > 1000 {
		t.Errorf("Cookie 按钮越界：x+w=%.1f", cookie.X+cookie.W)
	}
	if 1000-(cookie.X+cookie.W) > 8 {
		t.Errorf("状态栏右侧留白过大，未与功能栏对齐：右余量 %.1f", 1000-(cookie.X+cookie.W))
	}
}

// 控制台隐藏时，工作区必须撑到状态栏（不能留大片空白）。
func TestWorkspaceFillsToStatusBar(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	w, ok := tt.Find("请求工作区")
	if !ok {
		t.Fatalf("找不到请求工作区，texts=%q", tt.Texts())
	}
	// 状态栏高 34：工作区底边应落在 640-34=606 附近。
	split, ok := tt.Find("主分割")
	if !ok {
		t.Fatal("找不到主分割")
	}
	if split.Y+split.H < 596 {
		t.Errorf("主分割没有撑满：bottom=%.1f", split.Y+split.H)
	}

	if w.Y+w.H < 596 {
		t.Errorf("工作区没有撑满：bottom=%.1f（应接近 606）", w.Y+w.H)
	}
	if w.Y+w.H > 610 {
		t.Errorf("工作区溢出状态栏：bottom=%.1f", w.Y+w.H)
	}
}

// 文档页编辑器必须撑满请求区，而不是缩成一行。
func TestDocEditorFills(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	// 文档页默认预览模式；切到编辑模式验证编辑区仍撑满高度。
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("切到编辑模式失败: %v", err)
	}
	tt.Frame()
	ed, ok := tt.Find("文档编辑器")
	if !ok {
		t.Fatalf("找不到文档编辑区，texts=%q", tt.Texts())
	}
	if ed.H < 100 {
		t.Errorf("文档编辑器缩成一行了：height=%.1f", ed.H)
	}
}

// 顶部各类标题行（搜索框、页签、面板标题）必须在同一条水平线上。
func TestHeaderRowsShareOneBaseline(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	center := func(label string) float32 {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到 %q，texts=%q", label, tt.Texts())
		}
		return r.Y + r.H/2
	}

	search := center("搜索框")
	tab := center("标签:GET 查询参数")

	if d := search - tab; d > 1.5 || d < -1.5 {
		t.Errorf("搜索框与页签栏不在同一水平线：中心差 %.1f", d)
	}

	// 打开右侧面板，其标题也要对齐。
	if err := tt.Click("请求概览"); err != nil {
		t.Fatalf("打开请求概览失败: %v", err)
	}
	panel := center("请求概览")
	if d := panel - tab; d > 1.5 || d < -1.5 {
		t.Errorf("右侧面板标题与页签栏不在同一水平线：中心差 %.1f", d)
	}
}

// 控制台高度可拖动调整：按住上边缘向上拖动应增高，且有上下限。
func TestConsoleResizable(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("控制台"); err != nil {
		t.Fatalf("打开控制台失败: %v", err)
	}
	before := app.ConsoleHeight()

	handle, ok := tt.Find("调整控制台高度")
	if !ok {
		t.Fatalf("找不到拖拽条，texts=%q", tt.Texts())
	}
	x := handle.X + handle.W/2
	y := handle.Y + handle.H/2

	tt.Press(x, y)
	for i := 1; i <= 4; i++ {
		tt.Move(x, y-float32(i*10))
	}
	tt.Release(x, y-40)

	after := app.ConsoleHeight()
	if after <= before {
		t.Errorf("向上拖动后高度应变大：before=%.1f after=%.1f", before, after)
	}
	if after-before < 20 || after-before > 60 {
		t.Errorf("高度变化异常：%.1f（期望约 40）", after-before)
	}
}

// 地址栏：点一下进入编辑，输入后 URL 生效；编辑态下不再画变量标签。
func TestURLFieldEditToggle(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	before := app.Cur().URL
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("点击地址栏失败: %v", err)
	}
	tt.Type("/extra?x=1")
	if app.Cur().URL == before {
		t.Fatalf("编辑后 URL 未变化：%q", app.Cur().URL)
	}
	if !strings.HasSuffix(app.Cur().URL, "/extra?x=1") {
		t.Errorf("URL 追加异常：%q", app.Cur().URL)
	}
}

// 参数/请求头表格的“值”列是弹性列，输入框要铺满该列（右侧不留大片空白）。
func TestKVValueInputFillsColumn(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("参数"); err != nil {
		t.Fatalf("切到参数页失败: %v", err)
	}
	in, ok := tt.Find("单元格值")
	if !ok {
		t.Fatalf("参数表缺少值输入框，texts=%q", tt.Texts())
	}
	desc, ok := tt.Find("说明")
	if !ok {
		t.Fatal("找不到说明列")
	}
	// 留白只允许来自单元格内边距（约 2×2.5）与列间距。
	// 单元格内边距（2×2.5）+ 输入框自身内边距约 20 DIP；超过 24 说明真的没铺满。
	if gap := desc.X - (in.X + in.W); gap > 24 {
		t.Errorf("值输入框右侧留白 %.1f DIP（应 ≤24）", gap)
	}
	if in.W < 150 {
		t.Errorf("值输入框过窄：width=%.1f", in.W)
	}
}

// 设置弹窗的内容区必须从顶部开始排，不能整体垂直居中。
func TestSettingsContentTopsAlign(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.Click("打开设置"); err != nil {
		t.Fatalf("打开设置失败: %v", err)
	}
	body, ok := tt.Find("设置正文")
	if !ok {
		t.Fatalf("找不到内容区，texts=%q", tt.Texts())
	}
	title, ok := tt.Find("分区标题")
	if !ok {
		t.Fatal("找不到分区标题")
	}
	if body.H < 350 {
		t.Errorf("内容区没有铺满：height=%.1f（应约 400）", body.H)
	}
	if gap := title.Y - body.Y; gap > 40 {
		t.Errorf("分区标题距顶部 %.1f DIP，内容像是被垂直居中了（应 ≤40）", gap)
	}
}
