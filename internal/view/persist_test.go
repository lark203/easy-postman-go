package view

import (
	"testing"

	"easy-postman-go/internal/workspace"
)

// reopenWS 重新打开工作区目录，模拟「关掉应用再启动」。
func reopenWS(t *testing.T, app *App) *workspace.Workspace {
	t.Helper()
	ws, err := workspace.Open(app.ws.Dir)
	if err != nil {
		t.Fatalf("重新打开工作区失败: %v", err)
	}
	return ws
}

func TestNewGroupPersists(t *testing.T) {
	app := New(tempWS(t))
	app.newGroup()

	ws := reopenWS(t, app)
	if len(ws.Collections) != 1 || ws.Collections[0].Name != "新建集合" {
		t.Fatalf("新增集合未落盘: %+v", ws.Collections)
	}
}

func TestNewRequestPersists(t *testing.T) {
	app := New(tempWS(t))
	g := app.newGroup()
	app.newRequestIn(g, false)

	ws := reopenWS(t, app)
	if len(ws.Collections) != 1 || len(ws.Collections[0].Children) != 1 {
		t.Fatalf("新增请求未落盘: %+v", ws.Collections)
	}
	if got := ws.Collections[0].Children[0].Data.Name; got != "新建请求" {
		t.Errorf("请求名 = %q, 期望「新建请求」", got)
	}
}

func TestRenamePersists(t *testing.T) {
	app := New(tempWS(t))
	g := app.newGroup()
	app.StartRename(g, "改过的集合")
	app.renameText = "改过的集合"
	app.CommitRename()

	g2 := app.newGroup()
	app.newRequestIn(g2, false)
	node := g2.Children[0]
	app.StartRename(node, "改过的请求")
	app.renameText = "改过的请求"
	app.CommitRename()

	ws := reopenWS(t, app)
	if len(ws.Collections) != 2 {
		t.Fatalf("集合数 = %d, 期望 2", len(ws.Collections))
	}
	if ws.Collections[0].Name != "改过的集合" {
		t.Errorf("集合改名未落盘: %q", ws.Collections[0].Name)
	}
	if got := ws.Collections[1].Children[0].Data.Name; got != "改过的请求" {
		t.Errorf("请求改名未落盘: %q", got)
	}
}

func TestDeletePersists(t *testing.T) {
	app := New(tempWS(t))
	g := app.newGroup()
	app.newRequestIn(g, false)
	// 先确保「删除前」的数据已经在盘上，否则新增没落盘会让删除测试假通过。
	app.persistStructure()
	app.RequestDelete(g)
	app.deletePending()

	ws := reopenWS(t, app)
	if len(ws.Collections) != 0 {
		t.Fatalf("删除集合未落盘: %+v", ws.Collections)
	}
}

func TestNewEnvironmentPersists(t *testing.T) {
	app := New(tempWS(t))
	app.newEnvironment()

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Name != "新环境" {
		t.Fatalf("新增环境未落盘: %+v", ws.Environments)
	}
}
