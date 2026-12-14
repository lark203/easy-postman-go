package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 环境页：加号在列表标题行最右，且不再有单独的「保存」按钮。
func TestEnvListHasPlusAndNoSaveButton(t *testing.T) {
	app := New(tempWS(t))
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1000, 640)

	plus, ok := tt.Find("新建环境")
	if !ok {
		t.Fatalf("缺少「新建环境」按钮, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("保存"); ok {
		t.Error("环境页不应再有单独的保存按钮（变量与新建都已即时落盘）")
	}
	// 列表宽 200：加号应贴在右侧，而不是和标题挤在左边。
	if plus.X < 120 {
		t.Errorf("新建按钮应在标题行最右: rect=%+v", plus)
	}
}

// 点加号新建环境后立即落盘。
func TestNewEnvironmentFromPlusPersists(t *testing.T) {
	app := New(tempWS(t))
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("新建环境"); err != nil {
		t.Fatalf("点击新建环境失败: %v", err)
	}

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Name != "新环境" {
		t.Fatalf("新建环境未落盘: %+v", ws.Environments)
	}
}

// 切换当前环境（active 标记）也要落盘，否则重启回到旧环境。
func TestSetActiveEnvironmentPersists(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{
		{ID: "e1", Name: "Dev", Active: true},
		{ID: "e2", Name: "Prod", Active: false},
	}
	app.envName = "Prod"
	app.applyEnvironment()

	ws := reopenWS(t, app)
	if len(ws.Environments) != 2 {
		t.Fatalf("环境没有落盘: %+v", ws.Environments)
	}
	if !ws.Environments[1].Active || ws.Environments[0].Active {
		t.Fatalf("切换当前环境未落盘: %+v", ws.Environments)
	}
}
