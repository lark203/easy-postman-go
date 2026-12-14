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

	if _, ok := tt.Find("环境名称"); !ok {
		t.Errorf("缺少环境名称输入框, texts=%q", tt.Texts())
	}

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
