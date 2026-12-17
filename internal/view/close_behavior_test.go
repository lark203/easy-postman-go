package view

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestCloseBehaviorPersists(t *testing.T) {
	app := New(tempWS(t))
	if app.CloseBehavior() != CloseBehaviorAsk {
		t.Fatalf("默认关闭行为 = %q，期望每次询问", app.CloseBehavior())
	}
	app.closeBehavior = CloseBehaviorTray
	app.saveSettings()
	app2 := New(app.ws)
	if app2.CloseBehavior() != CloseBehaviorTray {
		t.Errorf("关闭行为未持久化: %q", app2.CloseBehavior())
	}
}

func TestHandleWindowCloseActions(t *testing.T) {
	app := New(tempWS(t))
	app.SetTrayAvailable(true)

	app.closeBehavior = CloseBehaviorTray
	if got := app.HandleWindowClose(); got != CloseActionTray {
		t.Errorf("最小化到托盘动作 = %q", got)
	}

	app.closeBehavior = CloseBehaviorAsk
	if got := app.HandleWindowClose(); got != CloseActionAsk || !app.closeConfirmOpen {
		t.Errorf("每次询问动作 = %q, dialog=%v", got, app.closeConfirmOpen)
	}

	app.closeConfirmOpen = false
	app.closeBehavior = CloseBehaviorQuit
	if got := app.HandleWindowClose(); got != CloseActionQuit {
		t.Errorf("直接关闭动作 = %q", got)
	}

	// 真正退出 / 系统结束时即使设置为托盘也必须放行窗口关闭。
	app.closeBehavior = CloseBehaviorTray
	app.MarkAppQuitting()
	if got := app.HandleWindowClose(); got != CloseActionQuit {
		t.Errorf("应用退出时动作 = %q，期望直接放行", got)
	}
	app.ClearAppQuitting()

	// 托盘不可用时不能隐藏窗口，否则无法唤回。
	app.SetTrayAvailable(false)
	app.closeBehavior = CloseBehaviorAsk
	if got := app.HandleWindowClose(); got != CloseActionQuit {
		t.Errorf("托盘不可用时动作 = %q", got)
	}
}

func TestCloseConfirmDialogActions(t *testing.T) {
	origHide, origQuit := hideMainWindow, quitApplication
	t.Cleanup(func() { hideMainWindow, quitApplication = origHide, origQuit })
	var hideCalled, quitCalled bool
	hideMainWindow = func(*mygo.Window) { hideCalled = true }
	quitApplication = func() { quitCalled = true }

	app := New(tempWS(t))
	app.SetTrayAvailable(true)
	app.closeBehavior = CloseBehaviorAsk
	tt := ui.NewTester(app.View, 1000, 640)

	open := func() {
		t.Helper()
		app.closeConfirmOpen = true
		tt.Frame()
		for _, want := range []string{"关闭 EasyPostman", "直接退出", "最小化到托盘", "取消"} {
			if !tt.HasText(want) {
				t.Fatalf("关闭确认框缺少 %q, texts=%q", want, tt.Texts())
			}
		}
	}

	open()
	if err := tt.Click("最小化到托盘"); err != nil {
		t.Fatalf("点击最小化到托盘失败: %v", err)
	}
	if !hideCalled || app.closeConfirmOpen {
		t.Errorf("最小化到托盘未生效: hide=%v open=%v", hideCalled, app.closeConfirmOpen)
	}
	if app.CloseBehavior() != CloseBehaviorTray {
		t.Errorf("首次选择后应记住最小化到托盘: %q", app.CloseBehavior())
	}
	if app2 := New(app.ws); app2.CloseBehavior() != CloseBehaviorTray {
		t.Errorf("首次选择未持久化: %q", app2.CloseBehavior())
	}
	// 后续关闭直接按已记住的选择处理，不再弹出询问框。
	if got := app.HandleWindowClose(); got != CloseActionTray || app.closeConfirmOpen {
		t.Errorf("后续关闭动作 = %q dialog=%v", got, app.closeConfirmOpen)
	}

	hideCalled = false
	app.closeBehavior = CloseBehaviorAsk
	open()
	if err := tt.Click("直接退出"); err != nil {
		t.Fatalf("点击直接退出失败: %v", err)
	}
	if !quitCalled || app.closeConfirmOpen {
		t.Errorf("直接退出未生效: quit=%v open=%v", quitCalled, app.closeConfirmOpen)
	}
	if app.CloseBehavior() != CloseBehaviorQuit {
		t.Errorf("首次选择后应记住直接关闭: %q", app.CloseBehavior())
	}

	hideCalled, quitCalled = false, false
	app.closeBehavior = CloseBehaviorAsk
	open()
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if hideCalled || quitCalled || app.closeConfirmOpen {
		t.Errorf("取消不应执行动作: hide=%v quit=%v open=%v", hideCalled, quitCalled, app.closeConfirmOpen)
	}
	if app.CloseBehavior() != CloseBehaviorAsk {
		t.Errorf("取消不应改变关闭行为: %q", app.CloseBehavior())
	}
}

func TestCloseBehaviorSettingUI(t *testing.T) {
	app, tt := openSettingsAt(t, "通用设置")
	if !tt.HasText("关闭主窗口时") {
		t.Fatalf("通用设置缺少关闭行为选项，texts=%q", tt.Texts())
	}
	if app.draft.closeBehavior != "询问一次（记住选择）" {
		t.Fatalf("草稿初始关闭行为 = %q", app.draft.closeBehavior)
	}
	app.draft.closeBehavior = "最小化到托盘"
	app.applySettingsDraft()
	app2 := New(app.ws)
	if app2.CloseBehavior() != CloseBehaviorTray {
		t.Errorf("设置应用后关闭行为 = %q", app2.CloseBehavior())
	}
}
