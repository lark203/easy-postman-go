package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

func TestNewEnvironmentUsesStableID(t *testing.T) {
	app := New(tempWS(t))
	app.newEnvironment()

	id := app.ws.Environments[0].ID
	if !strings.HasPrefix(id, "env-") {
		t.Fatalf("环境 ID 前缀不对: %q", id)
	}
	// 旧实现是 env-N（按数量），删一个再建就可能撞 ID。
	if len(id) < 10 {
		t.Errorf("环境 ID 仍是数量式（不稳定）: %q", id)
	}
}

func TestRenameEnvironmentPersists(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.envName = "Dev"

	env := &app.ws.Environments[0]
	env.Name = "Prod"
	app.envRenamed(env)

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Name != "Prod" {
		t.Fatalf("环境改名未落盘: %+v", ws.Environments)
	}
	if app.envName != "Prod" {
		t.Errorf("当前环境名未同步: %q", app.envName)
	}
	if len(app.envNames) < 2 || app.envNames[1] != "Prod" {
		t.Errorf("环境下拉未同步: %v", app.envNames)
	}
}

// 环境变量与全局变量区域可拖动分割线调整高度，环境名可编辑。
func TestEnvDetailHasResizableSplit(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.page = PageEnvironments
	app.envSel = 0
	tt := ui.NewTester(app.View, 1000, 640)

	split, ok := tt.Find("环境变量分割")
	if !ok {
		t.Fatalf("找不到环境变量/全局变量分割线, texts=%q", tt.Texts())
	}
	before := app.envSplit
	// first 的高度就是 envSplit，分割条落在 Split 顶部往下 envSplit 处。
	x := split.X + split.W/2
	y := split.Y + app.envSplit
	tt.Press(x, y)
	for i := 1; i <= 4; i++ {
		tt.Move(x, y-float32(i*10))
	}
	tt.Release(x, y-40)

	if app.envSplit == before {
		t.Errorf("拖动分割线后高度未变化: %.1f", app.envSplit)
	}
}

// 环境行的右键菜单要有「重命名」与「删除」，与集合列表一致。
func TestEnvContextMenuHasRenameAndDelete(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.RightClick("环境:Dev"); err != nil {
		t.Fatalf("右键环境失败: %v", err)
	}
	if menu := tt.Menu(); !menuHas(menu, "重命名") || !menuHas(menu, "删除") {
		t.Errorf("环境右键菜单缺少重命名/删除: %v", menu)
	}
}

// 右键「重命名」进入行内编辑，提交后改名并落盘。
func TestEnvRenameViaContextMenu(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.page = PageEnvironments
	app.envSel = 0
	app.envName = "Dev"
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.RightClick("环境:Dev"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("重命名"); err != nil {
		t.Fatalf("选择重命名失败: %v", err)
	}
	if app.envRenameID != "e1" {
		t.Fatalf("未进入环境重命名态: %q", app.envRenameID)
	}
	app.envRenameText = "Prod"
	app.CommitEnvRename()

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Name != "Prod" {
		t.Fatalf("右键改名未落盘: %+v", ws.Environments)
	}
	if app.envName != "Prod" {
		t.Errorf("当前环境名未同步: %q", app.envName)
	}
}

// 右键「删除」→ 确认后移除环境、同步下拉、重置当前环境并落盘。
func TestEnvDeleteViaContextMenu(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{
		{ID: "e1", Name: "Dev", Active: true},
		{ID: "e2", Name: "Prod", Active: false},
	}
	app.page = PageEnvironments
	app.envSel = 0
	app.envName = "Dev"
	tt := ui.NewTester(app.View, 1000, 640)

	if err := tt.RightClick("环境:Dev"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("选择删除失败: %v", err)
	}
	if app.pendingEnv == nil {
		t.Fatal("删除环境应先进入确认")
	}
	app.deletePendingEnv()

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Name != "Prod" {
		t.Fatalf("删除环境未落盘: %+v", ws.Environments)
	}
	if app.envName != "无环境" {
		t.Errorf("删除当前环境后应回到「无环境」: %q", app.envName)
	}
	if len(app.envNames) != 2 || app.envNames[1] != "Prod" {
		t.Errorf("环境下拉未同步: %v", app.envNames)
	}
}

// 环境行悬停（获得焦点）时展示快捷删除按钮，点击进入删除确认 —— 与集合行一致。
func TestEnvRowQuickDeleteOnHover(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{
		{ID: "e1", Name: "Dev", Active: true},
		{ID: "e2", Name: "Prod"},
	}
	app.page = PageEnvironments
	app.envSel = -1 // 无选中行：才能验证「未悬停不显示、悬停才出现」
	tt := ui.NewTester(app.View, 1000, 640)

	if _, ok := tt.Find("删除环境"); ok {
		t.Error("未悬停时不应显示快捷删除按钮")
	}

	row, ok := tt.Find("环境:Dev")
	if !ok {
		t.Fatalf("找不到环境行, texts=%q", tt.Texts())
	}
	tt.Move(row.X+row.W/2, row.Y+row.H/2)

	if _, ok := tt.Find("删除环境"); !ok {
		t.Fatalf("悬停后未展示快捷删除按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("删除环境"); err != nil {
		t.Fatalf("点击快捷删除失败: %v", err)
	}
	if app.pendingEnv == nil || app.pendingEnv.ID != "e1" {
		t.Fatalf("快捷删除未进入确认: %+v", app.pendingEnv)
	}
}
