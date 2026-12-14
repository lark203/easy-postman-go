package view

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/globals"
	"easy-postman-go/internal/model"
)

func collectionsBytes(t *testing.T, app *App) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(app.ws.Dir, "collections.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEnvVarEditPersists(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "Dev", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "a", Value: "1"}},
	}}
	app.ws.Environments[0].Variables[0].Value = "2"
	app.persistEnvVars()

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Variables[0].Value != "2" {
		t.Fatalf("环境变量未落盘: %+v", ws.Environments)
	}
}

func TestEnvVarAddRowPersists(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.ws.Environments[0].Variables = append(app.ws.Environments[0].Variables,
		model.KV{Enabled: true, Key: "k", Value: "v"})
	app.persistEnvVars()

	ws := reopenWS(t, app)
	if len(ws.Environments[0].Variables) != 1 || ws.Environments[0].Variables[0].Key != "k" {
		t.Fatalf("新增变量行未落盘: %+v", ws.Environments[0].Variables)
	}
}

func TestGlobalVarEditPersists(t *testing.T) {
	app := New(tempWS(t))
	app.gvars = []model.KV{{Enabled: true, Key: "g", Value: "x"}}
	app.persistEnvVars()

	gs, err := globals.Open(app.ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if gs.Map()["g"] != "x" {
		t.Fatalf("全局变量未落盘: %v", gs.Map())
	}
}

// 编辑变量只写 environments / globals，不应重写 collections.json。
func TestEnvVarEditDoesNotRewriteCollections(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合"}}
	if err := app.ws.Save(); err != nil {
		t.Fatal(err)
	}
	before := collectionsBytes(t, app)

	app.ws.Environments = []model.Environment{{ID: "e1", Name: "Dev", Active: true}}
	app.ws.Environments[0].Variables = []model.KV{{Enabled: true, Key: "a", Value: "2"}}
	app.persistEnvVars()

	if after := collectionsBytes(t, app); string(after) != string(before) {
		t.Error("编辑环境变量不应重写 collections.json")
	}
}

// 界面链路：在变量表格里输入后应自动落盘。
func TestEnvVarEditThroughUI(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "Dev", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "a", Value: "1"}},
	}}
	app.page = PageEnvironments
	app.envSel = 0

	tt := ui.NewTester(app.View, 1000, 640)
	// 「单元格值」是行标签，直接点它命中的不是输入框；按坐标点该行中心（即输入框）。
	r, ok := tt.Find("单元格值")
	if !ok {
		t.Fatalf("找不到变量值单元格, texts=%q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Type("9")

	ws := reopenWS(t, app)
	if len(ws.Environments) != 1 || ws.Environments[0].Variables[0].Value != "19" {
		t.Fatalf("界面编辑未落盘: %+v", ws.Environments)
	}
}
