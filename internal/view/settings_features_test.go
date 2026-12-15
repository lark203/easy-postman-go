package view

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 全局请求设置：持久化、标签默认继承、标签单独覆盖后使用自身值。
func TestGlobalRequestSettingsAndTabInherit(t *testing.T) {
	app := New(tempWS(t))
	app.reqFollowRedirects = false
	app.reqVerifyTLS = false
	app.reqTimeoutSec = 12
	app.reqProxy = "http://127.0.0.1:9000"
	app.saveSettings()

	app2 := New(app.ws)
	if app2.reqFollowRedirects || app2.reqVerifyTLS || app2.reqTimeoutSec != 12 || app2.reqProxy != "http://127.0.0.1:9000" {
		t.Fatalf("全局请求设置未持久化: %+v", []any{app2.reqFollowRedirects, app2.reqVerifyTLS, app2.reqTimeoutSec, app2.reqProxy})
	}

	// 默认标签跟随全局。
	tab := newTab(&model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test"})
	opt := app2.optionsFor(tab)
	if opt.FollowRedirects || !opt.Insecure || opt.Timeout != 12*time.Second || opt.Proxy != "http://127.0.0.1:9000" {
		t.Errorf("标签未继承全局请求设置: %+v", opt)
	}

	// 标签单独覆盖后使用自身设置。
	tab.reqCustom = true
	tab.FollowRedirects = true
	tab.VerifyTLS = true
	tab.TimeoutSec = "7"
	tab.Proxy = "http://tab:1"
	opt2 := app2.optionsFor(tab)
	if !opt2.FollowRedirects || opt2.Insecure || opt2.Timeout != 7*time.Second || opt2.Proxy != "http://tab:1" {
		t.Errorf("标签自定义设置未生效: %+v", opt2)
	}

	// 单独覆盖随标签快照持久化（tabs.json）。
	app2.tabs = []*OpenTab{tab}
	app2.active = 0
	app2.flushTabs()
	buf, err := os.ReadFile(app2.tabsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buf), "reqCustom") || !strings.Contains(string(buf), `"timeoutSec":"7"`) {
		t.Errorf("标签请求设置未写入快照: %s", string(buf))
	}
}

// 设置弹窗「请求设置」：展示全局项，草稿应用后生效并持久化。
func TestSettingsRequestSectionUIAndApply(t *testing.T) {
	app := New(tempWS(t))
	app.settingsOpen = true
	app.settingsSection = "请求设置"
	tt := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"请求设置", "跟随重定向", "校验 TLS 证书", "超时（秒）", "代理"} {
		if !tt.HasText(want) {
			t.Errorf("请求设置页缺少 %q, texts=%q", want, tt.Texts())
		}
	}
	app.draft.reqFollowRedirects = false
	app.draft.reqVerifyTLS = false
	app.draft.reqTimeoutSec = "45"
	app.draft.reqProxy = "http://127.0.0.1:7890"
	app.applySettingsDraft()

	app2 := New(app.ws)
	if app2.reqFollowRedirects || app2.reqVerifyTLS || app2.reqTimeoutSec != 45 || app2.reqProxy != "http://127.0.0.1:7890" {
		t.Errorf("请求设置应用/持久化失败: %+v", []any{app2.reqFollowRedirects, app2.reqVerifyTLS, app2.reqTimeoutSec, app2.reqProxy})
	}
}

// 标签「设置」页签：默认勾选「使用全局请求设置」，展示全局生效值；取消勾选后复制全局值供单独编辑。
func TestTabSettingsInheritGlobalUI(t *testing.T) {
	app := New(tempWS(t))
	app.reqFollowRedirects = false
	app.reqVerifyTLS = true
	app.reqTimeoutSec = 45
	app.reqProxy = "http://global:8080"
	tab := newTab(&model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test"})
	app.tabs = []*OpenTab{tab}
	app.active = 0
	tab.Tab = 6 // 设置页签
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("使用全局请求设置") {
		t.Fatalf("标签设置页缺少使用全局请求设置, texts=%q", tt.Texts())
	}
	foundHint := false
	for _, s := range tt.Texts() {
		if strings.Contains(s, "当前跟随全局") && strings.Contains(s, "45 秒") && strings.Contains(s, "http://global:8080") {
			foundHint = true
		}
	}
	if !foundHint {
		t.Errorf("未展示全局生效值提示, texts=%q", tt.Texts())
	}
	// 取消勾选「使用全局请求设置」→ 进入单独配置，并从全局值起步。
	if err := tt.Click("使用全局请求设置"); err != nil {
		t.Fatal(err)
	}
	if !tab.reqCustom {
		t.Fatal("取消勾选后应切换为单独配置")
	}
	if tab.FollowRedirects || !tab.VerifyTLS || tab.TimeoutSec != "45" || tab.Proxy != "http://global:8080" {
		t.Errorf("单独配置未从全局值初始化: %+v", tab)
	}
}

// 保存快捷键：Ctrl+S 只保存当前标签，Ctrl+Shift+S 保存所有标签。
func TestSaveShortcutsCurrentAndAll(t *testing.T) {
	ws := tempWS(t)
	r1 := &model.Request{ID: "r1", Name: "一", Method: "POST", URL: "https://x.test/1", BodyType: "raw", BodyLang: "JSON", Body: `{"v":1}`}
	r2 := &model.Request{ID: "r2", Name: "二", Method: "POST", URL: "https://x.test/2", BodyType: "raw", BodyLang: "JSON", Body: `{"v":2}`}
	ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{
		{Type: "request", Data: r1}, {Type: "request", Data: r2},
	}}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}
	app := New(ws)
	app.OpenRequest(ws.FindRequest("r1"))
	app.OpenRequest(ws.FindRequest("r2"))
	tab1, tab2 := app.tabs[0], app.tabs[1]
	tab1.Body = `{"v":10}`
	tab2.Body = `{"v":20}`

	tt := ui.NewTester(app.View, 1000, 640)
	tt.Image() // 登记快捷键
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Image()
	if tab2.Dirty() || !tab1.Dirty() {
		t.Errorf("Ctrl+S 应只保存当前标签: tab2Dirty=%v tab1Dirty=%v", tab2.Dirty(), tab1.Dirty())
	}
	disk, err := workspace.Open(ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := disk.FindRequest("r2"); got == nil || got.Body != `{"v":20}` {
		t.Errorf("当前标签未落盘: %+v", got)
	}
	if got := disk.FindRequest("r1"); got == nil || got.Body != `{"v":1}` {
		t.Errorf("非当前标签不应被保存: %+v", got)
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyS)
	tt.Image()
	if tab1.Dirty() || tab2.Dirty() {
		t.Error("Ctrl+Shift+S 应保存所有标签")
	}
	disk2, _ := workspace.Open(ws.Dir)
	if got := disk2.FindRequest("r1"); got == nil || got.Body != `{"v":10}` {
		t.Errorf("Ctrl+Shift+S 未保存其他标签: %+v", got)
	}
}

// 快捷键可修改、冲突拒绝、Esc 拒绝、恢复默认，且持久化；录制态下新键位生效、旧键失效。
func TestShortcutCustomizePersistAndRecord(t *testing.T) {
	app := New(tempWS(t))
	if app.shortcutLabel("tab.save") == "未设置" {
		t.Fatal("默认应有保存快捷键")
	}
	if err := app.setShortcut("tab.save", ui.Cmd|ui.Alt, ui.KeyS); err != nil {
		t.Fatalf("改绑失败: %v", err)
	}
	if got := app.shortcutOverrides["tab.save"]; got != "cmd+alt+s" {
		t.Fatalf("覆盖未写入: %q", got)
	}
	// 冲突：cmd+shift+s 已是保存所有标签。
	if err := app.setShortcut("tab.save", ui.Cmd|ui.Shift, ui.KeyS); err == nil {
		t.Error("冲突组合应被拒绝")
	}
	if err := app.setShortcut("tab.save", 0, ui.KeyEscape); err == nil {
		t.Error("Esc 不应允许绑定")
	}

	// 持久化：重开仍为新键位。
	app2 := New(app.ws)
	if app2.shortcutOverrides["tab.save"] != "cmd+alt+s" {
		t.Errorf("快捷键未持久化: %+v", app2.shortcutOverrides)
	}
	if app2.shortcutLabel("tab.save") != "Ctrl+Alt+S" {
		t.Errorf("键位展示不对: %q", app2.shortcutLabel("tab.save"))
	}

	// 功能验证：旧键 Ctrl+S 失效，新键 Ctrl+Alt+S 触发保存。
	ws := app2.ws
	ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{
		{Type: "request", Data: &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test", BodyType: "raw", BodyLang: "JSON", Body: `{"v":1}`}},
	}}}
	app2.OpenRequest(ws.FindRequest("r1"))
	tab := app2.Cur()
	tab.Body = `{"v":2}`
	tt := ui.NewTester(app2.View, 1000, 640)
	tt.Image()
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Image()
	if !tab.Dirty() {
		t.Error("已改绑后旧键 Ctrl+S 不应生效")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyS)
	tt.Image()
	if tab.Dirty() {
		t.Error("新键 Ctrl+Alt+S 应保存当前标签")
	}

	// 恢复默认。
	app2.resetShortcuts()
	if len(app2.shortcutOverrides) != 0 {
		t.Errorf("恢复默认应清空覆盖: %+v", app2.shortcutOverrides)
	}
	if app2.shortcutLabel("tab.save") != "Ctrl+S" {
		t.Errorf("恢复默认后键位不对: %q", app2.shortcutLabel("tab.save"))
	}

	// 设置页快捷键区 + 录制态改绑。
	app3 := New(tempWS(t))
	app3.settingsOpen = true
	app3.settingsSection = "快捷键"
	tt3 := ui.NewTester(app3.View, 1000, 640)
	for _, want := range []string{"保存当前标签", "保存所有标签", "Ctrl+S", "Ctrl+Shift+S", "恢复默认"} {
		if !tt3.HasText(want) {
			t.Errorf("快捷键设置页缺少 %q, texts=%q", want, tt3.Texts())
		}
	}
	app3.shortcutCapture = "tab.save"
	tt4 := ui.NewTester(app3.View, 1000, 640)
	tt4.Image()
	tt4.Key(ui.Cmd|ui.Alt, ui.KeyK)
	tt4.Image()
	if got := app3.shortcutOverrides["tab.save"]; got != "cmd+alt+k" {
		t.Errorf("录制改绑未保存: %q", got)
	}
	if app3.shortcutCapture != "" {
		t.Error("录制成功后应退出录制态")
	}
}

// 版本信息页展示作者/邮箱/项目/赞助，并驱动更新检查各状态。
func TestVersionInfoAndUpdateStates(t *testing.T) {
	origEnabled, origCheck := updaterEnabled, updaterCheck
	t.Cleanup(func() { updaterEnabled, updaterCheck = origEnabled, origCheck })

	app := New(tempWS(t))
	app.settingsOpen = true
	app.settingsSection = "版本信息"
	tt := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"作者", "wangss", "1063889643@qq.com", "github.com/lark203/easy-postman-go", "赞助支持", "检查更新", appmeta.Version} {
		if !tt.HasText(want) {
			t.Errorf("版本信息页缺少 %q, texts=%q", want, tt.Texts())
		}
	}

	// 1) 开发构建：未启用自动更新。
	updaterEnabled = func() bool { return false }
	app.checkForUpdates(true)
	waitUpdateIdle(t, app)
	if !app.updateDisabled || app.availableUpdate != nil {
		t.Fatalf("禁用状态不对: disabled=%v up=%v", app.updateDisabled, app.availableUpdate)
	}
	tt2 := ui.NewTester(app.View, 1000, 640)
	if !tt2.HasText("当前构建未启用自动更新") && !strings.Contains(strings.Join(tt2.Texts(), " "), "未启用自动更新") {
		t.Errorf("未展示开发构建提示, texts=%q", tt2.Texts())
	}

	// 2) 发现新版本：展示版本/说明/更新时间/立即更新/忽略。
	updaterEnabled = func() bool { return true }
	updaterCheck = func(ctx context.Context) (*mygo.Update, error) {
		return &mygo.Update{
			Version: "0.2.0", Notes: "- 修复若干问题\n- 新增功能",
			Date: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
		}, nil
	}
	app.checkForUpdates(true)
	waitUpdateIdle(t, app)
	if app.availableUpdate == nil || app.availableUpdate.Version != "0.2.0" {
		t.Fatalf("未记录可用更新: %+v err=%q", app.availableUpdate, app.updateErr)
	}
	tt3 := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"发现新版本 0.2.0", "立即更新", "忽略此版本"} {
		if !tt3.HasText(want) {
			t.Errorf("可用更新态缺少 %q, texts=%q", want, tt3.Texts())
		}
	}
	if !strings.Contains(strings.Join(tt3.Texts(), " "), "修复若干问题") {
		t.Errorf("发布说明未展示, texts=%q", tt3.Texts())
	}
	// 忽略版本持久化。
	app.ignoreUpdate()
	if app.updateIgnored != "0.2.0" {
		t.Errorf("忽略版本未记录: %q", app.updateIgnored)
	}
	if app2 := New(app.ws); app2.updateIgnored != "0.2.0" {
		t.Errorf("忽略版本未持久化: %q", app2.updateIgnored)
	}

	// 3) 手动重查时忽略标记清除并重新展示；已最新。
	updaterCheck = func(ctx context.Context) (*mygo.Update, error) { return nil, nil }
	app.checkForUpdates(true)
	waitUpdateIdle(t, app)
	if !app.updateChecked || app.availableUpdate != nil || app.updateIgnored != "" {
		t.Errorf("已最新状态不对: checked=%v up=%v ignored=%q", app.updateChecked, app.availableUpdate, app.updateIgnored)
	}
	tt4 := ui.NewTester(app.View, 1000, 640)
	if !strings.Contains(strings.Join(tt4.Texts(), " "), "已是最新版本") {
		t.Errorf("未展示已是最新版本, texts=%q", tt4.Texts())
	}

	// 4) 检查失败展示错误。
	updaterCheck = func(ctx context.Context) (*mygo.Update, error) { return nil, errors.New("网络不可用") }
	app.checkForUpdates(true)
	waitUpdateIdle(t, app)
	tt5 := ui.NewTester(app.View, 1000, 640)
	if !strings.Contains(strings.Join(tt5.Texts(), " "), "检查失败：网络不可用") {
		t.Errorf("未展示检查失败原因, texts=%q", tt5.Texts())
	}
}

func waitUpdateIdle(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for app.updateChecking || app.updateInstalling {
		if time.Now().After(deadline) {
			t.Fatal("更新检查超时未返回")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// 自动更新检查的间隔与持久化：启动自动检查，24 小时内不重复（重启也不重复），
// 手动「检查更新」不受间隔限制。
func TestAutoUpdateCheckIntervalAndPersistence(t *testing.T) {
	origEnabled, origCheck := updaterEnabled, updaterCheck
	t.Cleanup(func() { updaterEnabled, updaterCheck = origEnabled, origCheck })

	calls := 0
	updaterEnabled = func() bool { return true }
	updaterCheck = func(ctx context.Context) (*mygo.Update, error) {
		calls++
		return nil, nil
	}

	app := New(tempWS(t))
	app.AutoCheckUpdates()
	waitUpdateIdle(t, app)
	if calls != 1 {
		t.Fatalf("启动自动检查应请求一次，实际 %d", calls)
	}
	if app.lastUpdateCheck.IsZero() {
		t.Fatal("未记录检查时间")
	}

	// 24 小时内再次自动检查（进入版本信息页）不重复请求。
	app.checkForUpdates(false)
	waitUpdateIdle(t, app)
	if calls != 1 {
		t.Errorf("间隔内不应重复检查，calls=%d", calls)
	}

	// 重启后检查时间应持久化，仍受 24 小时间隔约束。
	app2 := New(app.ws)
	if app2.lastUpdateCheck.IsZero() {
		t.Fatal("检查时间未持久化到 settings.json")
	}
	app2.checkForUpdates(false)
	waitUpdateIdle(t, app2)
	if calls != 1 {
		t.Errorf("重启后间隔内不应重复检查，calls=%d", calls)
	}

	// 超过 24 小时后自动检查恢复。
	app2.lastUpdateCheck = time.Now().Add(-25 * time.Hour)
	app2.checkForUpdates(false)
	waitUpdateIdle(t, app2)
	if calls != 2 {
		t.Errorf("超过间隔应自动检查，calls=%d", calls)
	}

	// 手动检查不受间隔限制。
	app2.checkForUpdates(true)
	waitUpdateIdle(t, app2)
	if calls != 3 {
		t.Errorf("手动检查应无视间隔，calls=%d", calls)
	}
}
