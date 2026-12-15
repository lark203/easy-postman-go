package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 恢复出来的标签（Req 原本指向 tabs.json 的副本）保存后必须写回集合树并落盘，
// 再次重启不能再显示未保存圆点。
func TestSavedRestoredTabPersistsCleanAfterRestart(t *testing.T) {
	ws := tempWS(t)
	r1 := &model.Request{ID: "r1", Name: "验证json", Method: "POST", URL: "https://x.test/json",
		BodyType: "raw", BodyLang: "JSON", Body: `{"v":1}`}
	ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{
		{Type: "request", Data: r1},
	}}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}

	// 第一次打开后编辑成草稿并写入 tabs.json（集合树仍是 v1）。
	app := New(ws)
	app.OpenRequest(ws.FindRequest("r1"))
	app.Cur().Body = `{"v":2}`
	app.flushTabs()

	// 重启：标签从 tabs.json 恢复为草稿 v2，应与树内 v1 比较为未保存。
	ws2, err := workspace.Open(ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app2 := New(ws2)
	tab2 := app2.Cur()
	if tab2 == nil || tab2.Body != `{"v":2}` {
		t.Fatalf("标签草稿未恢复: %+v", tab2)
	}
	if !tab2.Dirty() {
		t.Fatal("前置：草稿应与树内版本不同、显示未保存")
	}

	// 点保存（只保存当前标签）：必须写回集合树并落盘。
	if err := app2.SaveCurrentTab(); err != nil {
		t.Fatal(err)
	}
	if tab2.Dirty() {
		t.Error("保存后当前标签不应再显示未保存")
	}
	wsDisk, err := workspace.Open(ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := wsDisk.FindRequest("r1")
	if saved == nil || saved.Body != `{"v":2}` {
		t.Fatalf("保存未写回集合树/未落盘: %+v", saved)
	}

	// 再次重启：内容一致，不应再出现未保存圆点。
	app3 := New(wsDisk)
	tab3 := app3.Cur()
	if tab3 == nil {
		t.Fatal("二次重启后标签丢失")
	}
	if tab3.Dirty() {
		t.Errorf("二次重启后不应再显示未保存: tab=%q saved=%q", tab3.Body, tab3.savedJSON)
	}
}

// 响应区的长错误信息必须限制最大宽度，不能挤占左侧响应页签空间。
func TestResponseErrorMessageMaxWidth(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.RespErr = "dial tcp [::1]:8080: connectex: No connection could be made because the target machine actively refused it. " + strings.Repeat("extra ", 20)
	tt := ui.NewTester(app.View, 1000, 640)

	msg := "失败：" + tab.RespErr
	errRect, ok := tt.Find(msg)
	if !ok {
		t.Fatalf("找不到错误信息文本, texts=%q", tt.Texts())
	}
	if errRect.W > 300 {
		t.Errorf("错误信息未限制最大宽度: W=%.1f", errRect.W)
	}
	// 左侧页签（含最右的「时间线」）必须完整保留，不被错误信息挤掉。
	tl, ok := tt.Find("时间线")
	if !ok || tl.W <= 0 {
		t.Errorf("最右侧响应页签被错误信息挤掉: rect=%+v ok=%v", tl, ok)
	}
	if ok && tl.X+tl.W > errRect.X+0.5 {
		t.Errorf("页签与错误信息重叠: tabRight=%.1f errX=%.1f", tl.X+tl.W, errRect.X)
	}
}
