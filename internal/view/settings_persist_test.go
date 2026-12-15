package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 主题切换落盘：重开工作区仍是深色。
func TestThemeTogglePersists(t *testing.T) {
	app := New(tempWS(t))
	app.toggleTheme()
	if !app.darkMode {
		t.Fatal("toggleTheme 后应为深色")
	}

	app2 := New(app.ws)
	if !app2.darkMode {
		t.Errorf("主题切换未持久化: darkMode=%v", app2.darkMode)
	}
	if !app2.HasSavedTheme() {
		t.Error("应记录已保存过主题")
	}
}

// 设置弹窗应用（导航文字 / 布局）后落盘。
func TestSettingsApplyPersists(t *testing.T) {
	app := New(tempWS(t))
	app.draft = settingsDraft{railLabels: false, layoutSide: true, historyCap: "100"}
	app.applySettingsDraft()

	app2 := New(app.ws)
	if app2.railLabels {
		t.Error("railLabels=false 未持久化")
	}
	if !app2.layoutSide {
		t.Error("layoutSide=true 未持久化")
	}
}

// 状态栏开关（布局切换 / 隐藏导航文字 / 控制台）点击后落盘。
func TestStatusBarTogglesPersist(t *testing.T) {
	app := New(tempWS(t))
	app.page = PageEnvironments
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("切换请求/响应布局"); err != nil {
		t.Fatalf("点布局切换失败: %v", err)
	}
	if err := tt.Click("隐藏导航文字"); err != nil {
		t.Fatalf("点隐藏导航文字失败: %v", err)
	}
	if err := tt.Click("控制台"); err != nil {
		t.Fatalf("点控制台失败: %v", err)
	}

	app2 := New(app.ws)
	if !app2.layoutSide {
		t.Error("布局切换未持久化")
	}
	if app2.railLabels {
		t.Error("隐藏导航文字未持久化")
	}
	if !app2.consoleOpen {
		t.Error("控制台开关未持久化")
	}
}

// 布局尺寸（控制台高度 / 环境分栏 / 集合栏宽 / 左右布局比例）落盘。
func TestLayoutSizesPersist(t *testing.T) {
	app := New(tempWS(t))
	app.consoleH = 220
	app.envSplit = 350
	app.sideW = 240
	app.reqPercent = 60
	app.saveSettings()

	app2 := New(app.ws)
	if app2.consoleH != 220 || app2.envSplit != 350 || app2.sideW != 240 || app2.reqPercent != 60 {
		t.Fatalf("布局尺寸未持久化: consoleH=%.0f envSplit=%.0f sideW=%.0f req=%.0f",
			app2.consoleH, app2.envSplit, app2.sideW, app2.reqPercent)
	}
}

// 拖拽类尺寸：View 每帧 syncLayoutSizes，400ms 节流后写盘（拖拽结束仍会落盘）。
func TestLayoutSizeDragDebouncedPersist(t *testing.T) {
	app := New(tempWS(t))
	app.consoleH = 210
	app.syncLayoutSizes()
	time.Sleep(600 * time.Millisecond)

	app2 := New(app.ws)
	if app2.consoleH != 210 {
		t.Fatalf("拖拽后的控制台高度未落盘: %.0f", app2.consoleH)
	}
}

// 越界值加载时夹紧，避免损坏/手改的 settings.json 破坏布局。
func TestLayoutSizesClampedOnLoad(t *testing.T) {
	app := New(tempWS(t))
	app.consoleH = 9999 // 直接写超界值
	app.saveSettings()

	app2 := New(app.ws)
	if app2.consoleH > 420 {
		t.Errorf("控制台高度未夹紧: %.0f", app2.consoleH)
	}
}
