package view

import (
	"strings"
	"testing"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 导入变量文件：全局变量按 key 合并（新增 + 更新），并落盘；重复导入相同内容给出跳过提示。
func TestImportGlobalsThroughUI(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	app.gvars = []model.KV{
		{Enabled: true, Key: "shared", Value: "old"},
		{Enabled: true, Key: "keep", Value: "K"},
	}
	file := `{"id":"g-import","name":"Globals","values":[
		{"key":"shared","value":"new","enabled":true,"type":"default"},
		{"key":"added","value":"A","enabled":false,"type":"secret"}
	],"_postman_variable_scope":"globals"}`
	app.importText = file
	app.doImport()
	if app.importErr != "" {
		t.Fatalf("导入变量失败: %s", app.importErr)
	}
	if !strings.Contains(app.importMsg, "全局变量新增 1") || !strings.Contains(app.importMsg, "全局变量更新 1") {
		t.Errorf("导入提示缺少变量统计: %q", app.importMsg)
	}
	got := map[string]model.KV{}
	for _, g := range app.gvars {
		got[g.Key] = g
	}
	if len(app.gvars) != 3 || got["shared"].Value != "new" || got["keep"].Value != "K" ||
		got["added"].Value != "A" || got["added"].Enabled {
		t.Errorf("全局变量合并结果不对: %+v", app.gvars)
	}

	// 重新打开工作区后全局变量仍在。
	reopened, err := workspace.Open(ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app2 := New(reopened)
	if len(app2.gvars) != 3 {
		t.Errorf("重启后全局变量丢失: %+v", app2.gvars)
	}

	// 再导入相同内容：不重复追加，提示跳过。
	app.importText = file
	app.doImport()
	if app.importErr != "" {
		t.Fatalf("重复导入不应报错: %s", app.importErr)
	}
	if len(app.gvars) != 3 || !strings.Contains(app.importMsg, "已跳过重复") {
		t.Errorf("重复导入处理不对: gvars=%d msg=%q", len(app.gvars), app.importMsg)
	}
}
