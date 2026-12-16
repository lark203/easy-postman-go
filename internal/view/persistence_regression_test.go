package view

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/settings"
)

// 请求体格式化、Cookie Jar 与请求级自定义选项都必须随「保存」落盘，
// 关闭标签后重新打开不能回到旧值。
func TestRequestChangesPersistAfterTabClosed(t *testing.T) {
	ws := tempWS(t)
	unformatted := `{"a":1,"b":[2,3]}`
	req := &model.Request{
		ID: "r-persist", Name: "持久化请求", Method: "POST", URL: "https://x.test",
		BodyType: "raw", BodyLang: "JSON", Body: unformatted,
	}
	ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合",
		Children: []*model.Node{{Type: "request", Data: req}}}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}

	app := New(ws)
	app.OpenRequest(ws.FindRequest("r-persist"))
	tab := app.Cur()
	tab.Tab = 4 // 请求体页签
	tt := ui.NewTester(app.View, 1000, 900)
	if err := tt.Click("格式化"); err != nil {
		t.Fatalf("点击「格式化」失败: %v", err)
	}
	wantBody := prettyJSONString(unformatted)
	if tab.Body != wantBody {
		t.Fatalf("格式化后请求体 = %q，期望 %q", tab.Body, wantBody)
	}

	tab.CookieJar = false
	tab.reqCustom = true
	tab.FollowRedirects = false
	tab.VerifyTLS = false
	tab.TimeoutSec = "17"
	tab.Proxy = "http://127.0.0.1:9000"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if tab.Dirty() {
		t.Fatal("点击保存后标签仍有未保存标记")
	}
	app.CloseTab(0)

	disk := reopenWS(t, app)
	saved := disk.FindRequest("r-persist")
	if saved == nil || saved.RequestOptions == nil {
		t.Fatalf("请求选项未写入集合: %+v", saved)
	}
	if saved.RequestOptions.FollowRedirects || saved.RequestOptions.VerifyTLS ||
		saved.RequestOptions.TimeoutSec != 17 || saved.RequestOptions.Proxy != "http://127.0.0.1:9000" {
		t.Fatalf("请求选项落盘不对: %+v", saved.RequestOptions)
	}
	if saved.Body != wantBody {
		t.Fatalf("格式化后的请求体未落盘: %q", saved.Body)
	}

	app2 := New(disk)
	app2.OpenRequest(disk.FindRequest("r-persist"))
	got := app2.Cur()
	if got.Body != wantBody || got.CookieJar {
		t.Fatalf("重开后请求体 / Cookie Jar 丢失: body=%q cookieJar=%v", got.Body, got.CookieJar)
	}
	if !got.reqCustom || got.FollowRedirects || got.VerifyTLS ||
		got.TimeoutSec != "17" || got.Proxy != "http://127.0.0.1:9000" {
		t.Fatalf("重开后请求选项丢失: custom=%v follow=%v verify=%v timeout=%q proxy=%q",
			got.reqCustom, got.FollowRedirects, got.VerifyTLS, got.TimeoutSec, got.Proxy)
	}
}

// 重新勾选「使用全局请求设置」并保存后，请求级的 requestOptions 应被清除。
func TestReturnToGlobalRequestSettingsClearsOverrides(t *testing.T) {
	ws := tempWS(t)
	req := &model.Request{
		ID: "r-global", Name: "恢复全局", Method: "GET", URL: "https://x.test",
		RequestOptions: &model.RequestOptions{
			FollowRedirects: false, VerifyTLS: false, TimeoutSec: 7, Proxy: "http://127.0.0.1:1",
		},
	}
	ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合",
		Children: []*model.Node{{Type: "request", Data: req}}}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}
	app := New(ws)
	app.OpenRequest(ws.FindRequest("r-global"))
	tab := app.Cur()
	if !tab.reqCustom || tab.FollowRedirects {
		t.Fatalf("读取请求选项失败: custom=%v follow=%v", tab.reqCustom, tab.FollowRedirects)
	}
	tab.reqCustom = false
	if err := app.SaveCurrentTab(); err != nil {
		t.Fatal(err)
	}
	disk := reopenWS(t, app)
	if got := disk.FindRequest("r-global"); got == nil || got.RequestOptions != nil {
		t.Fatalf("恢复全局后 requestOptions 未清除: %+v", got)
	}
	app2 := New(disk)
	app2.OpenRequest(disk.FindRequest("r-global"))
	if app2.Cur().reqCustom {
		t.Error("重开后仍处于单独配置状态")
	}
}

// 集合分组的展开状态要跨重启保留；首次见到的同步 / 导入分组默认收起。
func TestGroupOpenStatePersistsAndNewGroupsCollapsed(t *testing.T) {
	ws := tempWS(t)
	ws.Collections = []*model.Node{
		{Type: "group", ID: "g1", Name: "G1", Children: []*model.Node{
			{Type: "request", Data: &model.Request{ID: "r1", Name: "R1", Method: "GET", URL: "https://x.test"}},
		}},
		{Type: "group", ID: "g2", Name: "G2"},
	}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}
	app := New(ws)
	if app.open["g1"] || app.open["g2"] {
		t.Fatal("首次打开时分组应处于收起状态")
	}

	// 点击分组名称会展开该分组，并立即保存展开状态。
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("G1"); err != nil {
		t.Fatalf("点击分组失败: %v", err)
	}
	if !app.open["g1"] {
		t.Fatal("点击分组后未展开")
	}
	app2 := New(reopenWS(t, app))
	if !app2.open["g1"] || app2.open["g2"] {
		t.Fatalf("重启后展开状态不对: g1=%v g2=%v", app2.open["g1"], app2.open["g2"])
	}

	// 模拟同步 / 导入进来一个新分组：没有保存过展开记录，首次收起。
	app2.ws.Collections = append(app2.ws.Collections, &model.Node{Type: "group", ID: "g3", Name: "G3"})
	if err := app2.ws.Save(); err != nil {
		t.Fatal(err)
	}
	app3 := New(reopenWS(t, app2))
	if app3.open["g3"] {
		t.Fatal("同步 / 导入新增的分组首次应处于收起状态")
	}

	app3.open["g1"] = false
	app3.saveSettings()
	app4 := New(reopenWS(t, app3))
	if app4.open["g1"] {
		t.Fatal("收起状态未跨重启保留")
	}
}

// 关闭标签时立即刷新 tabs.json，避免应用紧接着退出时把已关闭标签的旧快照恢复出来。
func TestCloseTabFlushesTabsSnapshot(t *testing.T) {
	app, r1, r2 := tabsRestoreApp(t)
	app.OpenRequest(r1)
	app.OpenRequest(r2)
	app.flushTabs()
	app.CloseTab(0)

	buf, err := os.ReadFile(app.tabsPath)
	if err != nil {
		t.Fatal(err)
	}
	var f tabsFile
	if err := json.Unmarshal(buf, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Tabs) != 1 || f.Tabs[0].Req == nil || f.Tabs[0].Req.ID != r2.ID {
		t.Fatalf("关闭标签后 tabs.json 残留旧标签: %+v", f.Tabs)
	}
}

// 窗口关闭时统一 flush 打开的标签、展开分组等运行态，不依赖下一次 300ms 自动保存节拍。
func TestPersistRuntimeStateFlushesTabsAndGroupState(t *testing.T) {
	app, r1, _ := tabsRestoreApp(t)
	app.OpenRequest(r1)
	tab := app.Cur()
	tab.BodyType, tab.BodyLang, tab.Body = "raw", "JSON", `{"draft":1}`
	app.open["g1"] = true
	app.PersistRuntimeState()

	buf, err := os.ReadFile(app.tabsPath)
	if err != nil {
		t.Fatal(err)
	}
	var f tabsFile
	if err := json.Unmarshal(buf, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Tabs) != 1 || f.Tabs[0].Req == nil || f.Tabs[0].Req.Body != `{"draft":1}` {
		t.Fatalf("关闭刷新未写入标签草稿: %+v", f.Tabs)
	}
	st, err := settings.Open(app.ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(st.Get().OpenGroups, ","); got != "g1" {
		t.Fatalf("关闭刷新未写入展开分组: %q", got)
	}
}

// 密钥 / IV 输入框里的变量也要计入右侧「请求变量」面板。
func TestRequestVarNamesIncludesCryptoKeyIV(t *testing.T) {
	tab := &OpenTab{Crypto: model.CryptoConfig{
		Key: "base64:{{aesKey}}", IV: "{{aesIv}}",
	}}
	names := requestVarNames(tab)
	joined := strings.Join(names, ",")
	for _, want := range []string{"aesKey", "aesIv"} {
		if !strings.Contains(joined, want) {
			t.Errorf("请求变量未统计 %q: %v", want, names)
		}
	}
}
