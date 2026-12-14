package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const dedupCollectionJSON = `[{"type":"group","id":"g-dup","name":"去重集合","children":[
	{"type":"request","data":{"id":"r-dup","name":"GET","method":"GET","url":"https://x/a"}}]}]`

// 同一份集合连续导入两次：第二次必须整体跳过。
func TestImportSameCollectionTwiceSkips(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)

	app.importText = dedupCollectionJSON
	app.doImport()
	if app.importErr != "" {
		t.Fatalf("首次导入失败: %s", app.importErr)
	}
	if len(ws.Collections) != 1 {
		t.Fatalf("首次导入后集合数 = %d", len(ws.Collections))
	}

	app.importText = dedupCollectionJSON
	app.doImport()
	if len(ws.Collections) != 1 {
		t.Fatalf("重复导入产生了副本: %d 个集合", len(ws.Collections))
	}
	if !strings.Contains(app.importMsg, "跳过") {
		t.Errorf("应提示跳过: %q", app.importMsg)
	}
}

// Postman 集合每次导入都会生成新 ID，必须靠内容指纹判重。
func TestImportSamePostmanTwiceSkipsByFingerprint(t *testing.T) {
	const pm = `{"info":{"name":"PM 去重"},"item":[
		{"name":"req","request":{"method":"GET","url":"https://pm.test/a"}}]}`

	ws := tempWS(t)
	app := New(ws)
	app.importText = pm
	app.doImport()
	if app.importErr != "" {
		t.Fatalf("首次导入失败: %s", app.importErr)
	}

	app.importText = pm
	app.doImport()
	if len(ws.Collections) != 1 {
		t.Fatalf("Postman 重复导入未被指纹识别: %d 个集合", len(ws.Collections))
	}
	if !strings.Contains(app.importMsg, "跳过") {
		t.Errorf("应提示跳过: %q", app.importMsg)
	}
}

// 环境：同名同内容跳过；同名但内容不同也跳过并提示冲突。
func TestImportEnvironmentDedup(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	const env = `[{"id":"e-dup","name":"Dev","variableList":[{"enabled":true,"key":"a","value":"1"}]}]`

	app.importText = env
	app.doImport()
	if len(ws.Environments) != 1 {
		t.Fatalf("首次环境数 = %d", len(ws.Environments))
	}

	app.importText = env
	app.doImport()
	if len(ws.Environments) != 1 {
		t.Fatalf("重复环境未被跳过: %d", len(ws.Environments))
	}

	app.importText = `[{"id":"e-other","name":"Dev","variableList":[{"enabled":true,"key":"a","value":"2"}]}]`
	app.doImport()
	if len(ws.Environments) != 1 {
		t.Fatalf("同名不同内容环境不应追加: %d", len(ws.Environments))
	}
	if !strings.Contains(app.importMsg, "内容不同") {
		t.Errorf("应提示同名但内容不同: %q", app.importMsg)
	}
}

// 勾选「允许重复导入」时保留建副本能力，且副本 ID 不撞车。
func TestImportAllowsDuplicatesWhenEnabled(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	app.allowDupImport = true

	app.importText = dedupCollectionJSON
	app.doImport()
	app.importText = dedupCollectionJSON
	app.doImport()

	if len(ws.Collections) != 2 {
		t.Fatalf("允许重复时应产生 2 个集合，实际 %d", len(ws.Collections))
	}
	if ws.Collections[0].ID == ws.Collections[1].ID {
		t.Error("副本 ID 不应相同")
	}
}

// 导入弹窗必须有「允许重复导入」复选框，且默认不勾选。
func TestImportDialogHasAllowDuplicateCheckbox(t *testing.T) {
	app := newExportApp(t)
	app.importOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("允许重复导入（创建副本）"); !ok {
		t.Errorf("找不到允许重复导入复选框, texts=%q", tt.Texts())
	}
	if app.allowDupImport {
		t.Error("允许重复导入默认应关闭")
	}
}

// 同一集合第二次带了不同的响应快照：仍应判为重复（指纹排除 response）。
func TestImportSameCollectionWithNewResponseSkips(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	app.importText = dedupCollectionJSON
	app.doImport()

	withResp := `[{"type":"group","id":"g-dup","name":"去重集合","children":[
		{"type":"request","data":{"id":"r-dup","name":"GET","method":"GET","url":"https://x/a",
		 "response":[{"status":200,"body":"x"}]}}]}]`
	app.importText = withResp
	app.doImport()
	if len(ws.Collections) != 1 {
		t.Fatalf("响应快照不同不应造成重复导入: %d", len(ws.Collections))
	}
}
