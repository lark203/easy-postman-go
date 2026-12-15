package view

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
	"easy-postman-go/internal/workspaces"
)

// workspaceApp 建一个带注册表的 App：默认工作区 + 第二工作区，各自有集合/环境数据。
func workspaceApp(t *testing.T) (*App, *workspaces.Registry, workspaces.Workspace, workspaces.Workspace) {
	t.Helper()
	root := t.TempDir()
	reg, err := workspaces.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	def, err := reg.EnsureDefault()
	if err != nil {
		t.Fatal(err)
	}

	// 默认工作区：集合「默认集合」+ 环境「默认环境」
	defWs, err := workspace.Open(def.Path)
	if err != nil {
		t.Fatal(err)
	}
	defWs.Collections = []*model.Node{{Type: "group", ID: "d1", Name: "默认集合", Children: []*model.Node{
		{Type: "request", Data: &model.Request{ID: "r-def", Name: "默认请求", Method: "GET", URL: "https://x.test/def"}},
	}}}
	defWs.Environments = []model.Environment{{ID: "e1", Name: "默认环境", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "x", Value: "1"}}}}
	if err := defWs.Save(); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetCurrent(def.ID); err != nil {
		t.Fatal(err)
	}

	// 第二工作区：集合「第二集合」+ 环境「第二环境」
	w2, err := reg.Create("第二工作区")
	if err != nil {
		t.Fatal(err)
	}
	w2ws, err := workspace.Open(w2.Path)
	if err != nil {
		t.Fatal(err)
	}
	w2ws.Collections = []*model.Node{{Type: "group", ID: "g2", Name: "第二集合", Children: []*model.Node{
		{Type: "request", Data: &model.Request{ID: "r-w2", Name: "第二请求", Method: "POST", URL: "https://x.test/w2"}},
	}}}
	w2ws.Environments = []model.Environment{{ID: "e2", Name: "第二环境", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "y", Value: "2"}}}}
	if err := w2ws.Save(); err != nil {
		t.Fatal(err)
	}

	wsDef, err := workspace.Open(def.Path)
	if err != nil {
		t.Fatal(err)
	}
	app := New(wsDef)
	app.SetWorkspaceRegistry(reg)
	app.page = PageWorkspaces
	return app, reg, def, w2
}

func TestWorkspacePageListsAndCreates(t *testing.T) {
	app, reg, _, _ := workspaceApp(t)
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("工作区:默认工作区"); !ok {
		t.Fatalf("列表缺少默认工作区, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("工作区:第二工作区"); !ok {
		t.Fatalf("列表缺少第二工作区")
	}
	if _, ok := tt.Find("搜索框"); ok {
		t.Error("工作区页按需求不加搜索框")
	}
	if err := tt.Click("新建工作区"); err != nil {
		t.Fatalf("点新建工作区失败: %v", err)
	}
	if len(reg.List()) != 3 {
		t.Fatalf("新建后应有 3 个工作区: %d", len(reg.List()))
	}
	tt2 := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt2.Find("工作区:新工作区"); !ok {
		t.Errorf("新建的工作区未出现在列表, texts=%q", tt2.Texts())
	}
}

// 切换工作区：集合、环境、变量与打开的标签全部联动到新工作区。
func TestWorkspaceSwitchReloadsCollectionsEnvVars(t *testing.T) {
	app, reg, def, w2 := workspaceApp(t)
	if got := app.Cur(); got == nil || got.Req.ID != "r-def" {
		t.Fatalf("前置：默认工作区应打开 r-def")
	}
	app.switchWorkspace(w2)

	if app.ws.Dir != w2.Path {
		t.Errorf("切换后 ws.Dir 错误: %q", app.ws.Dir)
	}
	if reg.Current().ID != w2.ID {
		t.Errorf("注册表 current 未更新: %q", reg.Current().ID)
	}
	if app.ws.FindRequest("r-def") != nil {
		t.Error("切换后仍能看到旧工作区的集合")
	}
	if app.ws.FindRequest("r-w2") == nil {
		t.Error("切换后未加载新工作区集合")
	}
	if app.Cur() == nil || app.Cur().Req.ID != "r-w2" {
		t.Errorf("切换后标签应来自新工作区: %+v", app.Cur())
	}
	if app.envName != "第二环境" {
		t.Errorf("切换后环境未联动: %q", app.envName)
	}
	foundEnv := false
	for _, n := range app.envNames {
		if n == "第二环境" {
			foundEnv = true
		}
	}
	if !foundEnv {
		t.Errorf("环境下拉未联动: %v", app.envNames)
	}
	if vars := app.activeVariables(); vars["y"] != "2" || vars["x"] != "" {
		t.Errorf("切换后变量未联动: %v", vars)
	}

	// 切回默认
	app.switchWorkspace(def)
	if app.ws.FindRequest("r-def") == nil || app.envName != "默认环境" {
		t.Errorf("切回默认工作区后状态不对: env=%q", app.envName)
	}
}

func TestWorkspaceRenameAndDelete(t *testing.T) {
	app, reg, _, w2 := workspaceApp(t)
	// 默认工作区不可重命名 / 不可删除
	app.StartWSRename(workspaces.Workspace{ID: workspaces.DefaultID})
	if app.wsRenameID != "" {
		t.Error("默认工作区不应进入重命名")
	}
	app.RequestDeleteWS(workspaces.Workspace{ID: workspaces.DefaultID})
	if app.pendingWS != nil {
		t.Error("默认工作区不应进入删除确认")
	}

	// 重命名第二工作区
	app.StartWSRename(w2)
	app.wsRenameText = "改名后的工作区"
	app.CommitWSRename()
	if got, _ := reg.Get(w2.ID); got.Name != "改名后的工作区" {
		t.Errorf("重命名未持久化: %+v", got)
	}

	// 删除第二工作区（非当前）：列表减少、目录删除
	app.RequestDeleteWS(w2)
	if app.pendingWS == nil {
		t.Fatal("未进入删除确认")
	}
	app.deletePendingWS()
	if len(reg.List()) != 1 {
		t.Errorf("删除后应剩 1 个: %d", len(reg.List()))
	}
	if _, err := os.Stat(w2.Path); !os.IsNotExist(err) {
		t.Errorf("工作区目录未删除")
	}
}

// 删除当前工作区：自动切回默认工作区并加载其数据。
func TestDeleteCurrentWorkspaceSwitchesToDefault(t *testing.T) {
	app, reg, def, w2 := workspaceApp(t)
	app.switchWorkspace(w2)
	app.RequestDeleteWS(w2)
	app.deletePendingWS()
	if reg.Current().ID != def.ID {
		t.Errorf("删除当前工作区后应回到默认: %q", reg.Current().ID)
	}
	if app.ws.Dir != def.Path {
		t.Errorf("app.ws 未切换到默认: %q", app.ws.Dir)
	}
	if app.ws.FindRequest("r-def") == nil {
		t.Error("切回默认后未加载默认集合")
	}
}
