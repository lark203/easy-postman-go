package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 环境变量与全局变量表应吃满分栏剩余高度，行数少时不应在固定 220 高度就出现滚动。
func TestEnvVarTablesFillSplitPanes(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "Dev", Active: true,
		Variables: []model.KV{
			{Enabled: true, Key: "a", Value: "1"},
			{Enabled: true, Key: "b", Value: "2"},
		},
	}}
	app.gvars = []model.KV{{Enabled: true, Key: "g", Value: "9"}}
	app.envSel = 0
	app.envSplit = 420
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1200, 1000)

	split, ok := tt.Find("环境变量分割")
	if !ok {
		t.Fatalf("找不到环境变量/全局变量分割线, texts=%q", tt.Texts())
	}
	envTbl, ok := tt.Find("环境变量表")
	if !ok {
		t.Fatalf("找不到环境变量表, texts=%q", tt.Texts())
	}
	globTbl, ok := tt.Find("全局变量表")
	if !ok {
		t.Fatalf("找不到全局变量表, texts=%q", tt.Texts())
	}
	if envTbl.H <= 300 {
		t.Errorf("环境变量表未吃满分栏高度: H=%.1f (固定 220 或更小)", envTbl.H)
	}
	if globTbl.H <= 300 {
		t.Errorf("全局变量表未吃满分栏高度: H=%.1f (固定 220 或更小)", globTbl.H)
	}
	if envTbl.Y+envTbl.H > split.Y+split.H+1 {
		t.Errorf("环境变量表超出分栏: tableBottom=%.1f splitBottom=%.1f", envTbl.Y+envTbl.H, split.Y+split.H)
	}
	if globTbl.Y+globTbl.H > split.Y+split.H+1 {
		t.Errorf("全局变量表超出分栏: tableBottom=%.1f splitBottom=%.1f", globTbl.Y+globTbl.H, split.Y+split.H)
	}
}
