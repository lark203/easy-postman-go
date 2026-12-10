package view

import (
	"os"
	"path/filepath"
	"testing"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// tempWS 造一个最小工作区（collections.json + environments.json）。
func tempWS(t *testing.T) *workspace.Workspace {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "collections.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "environments.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

// 导入 EasyPostman 集合：追加到工作区并写盘。
func TestImportEasyCollection(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)

	app.importText = `[{"type":"group","id":"g-1","name":"导入的集合","children":[
		{"type":"request","data":{"id":"r-1","name":"GET 示例","method":"GET","url":"https://example.com/a"}}]}]`
	app.doImport()

	if app.importErr != "" {
		t.Fatalf("导入失败: %s", app.importErr)
	}
	if len(ws.Collections) != 1 || ws.Collections[0].Name != "导入的集合" {
		t.Fatalf("工作区集合数 = %d，首个 = %v", len(ws.Collections), ws.Collections)
	}
	if len(ws.Collections[0].Children) != 1 {
		t.Errorf("子节点数 = %d，期望 1", len(ws.Collections[0].Children))
	}

	// 已写盘：重新打开仍在
	reopened, err := workspace.Open(ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Collections) != 1 {
		t.Errorf("重新打开后集合数 = %d", len(reopened.Collections))
	}
}

// 导入 Postman 集合：识别并转换。
func TestImportPostmanCollection(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)

	app.importText = `{"info":{"name":"PM 集合"},"item":[
		{"name":"请求一","request":{"method":"POST","url":"https://example.com/p",
		 "body":{"mode":"raw","raw":"{\"a\":1}"},
		 "auth":{"type":"bearer","bearer":[{"key":"token","value":"{{t}}"}]}}}]}`
	app.doImport()

	if app.importErr != "" {
		t.Fatalf("导入失败: %s", app.importErr)
	}
	if len(ws.Collections) != 1 {
		t.Fatalf("集合数 = %d", len(ws.Collections))
	}
	req := ws.Collections[0].Children[0].Data
	if req.Method != "POST" || req.BodyType != "raw" || req.AuthType != "Bearer Token" {
		t.Errorf("请求转换不对: %+v", req)
	}
}

// 导入环境：追加且不抢占当前激活环境。
func TestImportEnvironment(t *testing.T) {
	ws := tempWS(t)
	ws.Environments = append(ws.Environments, model.Environment{ID: "local", Name: "本地", Active: true})
	app := New(ws)

	app.importText = `[{"id":"e-1","name":"导入环境","variableList":[
		{"enabled":true,"key":"baseUrl","value":"https://x"}],"active":true}]`
	app.doImport()

	if app.importErr != "" {
		t.Fatalf("导入失败: %s", app.importErr)
	}
	if len(ws.Environments) != 2 {
		t.Fatalf("环境数 = %d", len(ws.Environments))
	}
	if ws.Environments[1].Active {
		t.Error("导入的环境不应自动激活")
	}
}

// 粘贴一整条 curl 命令也能导入（Parse 自动识别非 JSON 文本）。
func TestImportCurlCommand(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	app.importText = `curl -X POST -H 'Content-Type: application/json' -d '{"a":1}' 'https://example.com/p'`
	app.doImport()

	if app.importErr != "" {
		t.Fatalf("导入失败: %s", app.importErr)
	}
	if len(ws.Collections) != 1 || ws.Collections[0].Name != "cURL 导入" {
		t.Fatalf("cURL 未包装成集合: %+v", ws.Collections)
	}
	child := ws.Collections[0].Children
	if len(child) != 1 || !child[0].IsRequest() {
		t.Fatalf("cURL 请求节点不对: %+v", child)
	}
	if child[0].Data.Method != "POST" || child[0].Data.BodyType != "raw" ||
		child[0].Data.Body != `{"a":1}` {
		t.Errorf("cURL 请求字段不对: %+v", child[0].Data)
	}
}

// 无法识别的内容要给出明确错误，且不改动工作区。
func TestImportRejectsUnknown(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	app.importText = `{"foo":1}`
	app.doImport()

	if app.importErr == "" {
		t.Fatal("应报错")
	}
	if len(ws.Collections) != 0 {
		t.Error("失败时不应写入工作区")
	}
}
