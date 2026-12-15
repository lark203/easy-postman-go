package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

func TestFontSettingsPersist(t *testing.T) {
	app := New(tempWS(t))
	app.uiFont = "Microsoft YaHei"
	app.editorFont = "Consolas"
	app.editorSize = 16
	app.saveSettings()

	app2 := New(app.ws)
	if app2.uiFont != "Microsoft YaHei" {
		t.Errorf("界面字体未持久化: %q", app2.uiFont)
	}
	if app2.editorFont != "Consolas" {
		t.Errorf("编辑器字体未持久化: %q", app2.editorFont)
	}
	if app2.editorSize != 16 {
		t.Errorf("编辑器字号未持久化: %.0f", app2.editorSize)
	}
}

// 编辑器字体 / 字号要真正进入 editor.State.Font。
func TestEditorFontAppliedToState(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	app.editorFont = "Consolas"
	app.editorSize = 16
	tab := app.Cur()
	tab.Resp = &httpx.Result{Status: 200, Body: []byte("ok")}
	tab.invalidateResponseEditor()

	tt := ui.NewTester(app.View, 1000, 640)
	_ = tt
	if tab.RespState == nil {
		t.Fatal("响应编辑器未初始化")
	}
	if tab.RespState.Font.Family != "Consolas" || tab.RespState.Font.Size != 16 {
		t.Errorf("编辑器字体未应用: %+v", tab.RespState.Font)
	}
}

func TestSettingsDialogHasFontOptions(t *testing.T) {
	app := New(tempWS(t))
	app.settingsOpen = true
	tt := ui.NewTester(app.View, 1000, 640)
	for _, s := range []string{"界面字体", "编辑器主体字体", "编辑器字号"} {
		if !tt.HasText(s) {
			t.Errorf("设置里缺少 %q", s)
		}
	}
}

func TestApplySettingsDraftUpdatesFonts(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	app.draft = settingsDraft{
		uiFont: "Consolas", editorFont: "Consolas", editorSize: "16", historyCap: "500",
	}
	app.applySettingsDraft()
	if app.uiFont != "Consolas" || app.editorFont != "Consolas" || app.editorSize != 16 {
		t.Errorf("字体草稿未应用: ui=%q editor=%q size=%.0f", app.uiFont, app.editorFont, app.editorSize)
	}
}
