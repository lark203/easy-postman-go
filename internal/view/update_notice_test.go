package view

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 自动检查到新版本时状态栏显示「新版本下载」，点击弹出确认框，可选择暂不更新或忽略。
func TestUpdateNoticeInStatusBarAndConfirmDialog(t *testing.T) {
	origEnabled, origCheck := updaterEnabled, updaterCheck
	t.Cleanup(func() { updaterEnabled, updaterCheck = origEnabled, origCheck })
	updaterEnabled = func() bool { return true }
	updaterCheck = func(ctx context.Context) (*mygo.Update, error) {
		return &mygo.Update{
			Version: "9.9.9",
			Notes:   "- 新版本说明",
			Date:    time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
		}, nil
	}

	app := appWithTab(t, &model.Request{
		ID: "r-update-notice", Name: "更新提示", Method: "GET", URL: "https://example.com",
	})
	app.AutoCheckUpdates()
	waitUpdateIdle(t, app)
	if app.pendingUpdate() == nil {
		t.Fatal("自动检查后应有待更新版本")
	}

	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("新版本下载"); !ok {
		t.Fatalf("状态栏应显示「新版本下载」，texts=%q", tt.Texts())
	}
	if err := tt.Click("新版本下载"); err != nil {
		t.Fatalf("点击新版本下载失败: %v, texts=%q", err, tt.Texts())
	}
	if !app.updateConfirmOpen {
		t.Fatal("点击后应打开更新确认弹窗")
	}
	tt.Frame()
	for _, want := range []string{"发现新版本 v9.9.9", "是否立即下载并更新", "新版本说明", "立即更新", "暂不更新", "忽略此版本"} {
		if !tt.HasText(want) {
			t.Errorf("更新确认弹窗缺少 %q，texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("暂不更新"); err != nil {
		t.Fatalf("点击暂不更新失败: %v", err)
	}
	if app.updateConfirmOpen {
		t.Error("点击暂不更新后弹窗应关闭")
	}
	if app.pendingUpdate() == nil {
		t.Error("暂不更新不应隐藏待更新版本")
	}

	tt.Frame()
	if err := tt.Click("新版本下载"); err != nil {
		t.Fatalf("再次点击新版本下载失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("忽略此版本"); err != nil {
		t.Fatalf("点击忽略此版本失败: %v", err)
	}
	if app.updateIgnored != "9.9.9" || app.updateConfirmOpen {
		t.Errorf("忽略版本后状态不对: ignored=%q open=%v", app.updateIgnored, app.updateConfirmOpen)
	}
	tt.Frame()
	if _, ok := tt.Find("新版本下载"); ok {
		t.Error("忽略该版本后状态栏不应再显示更新入口")
	}
}

// 下载更新期间状态栏与确认框都展示进度。
func TestUpdateNoticeShowsProgress(t *testing.T) {
	app := appWithTab(t, &model.Request{
		ID: "r-update-progress", Name: "更新进度", Method: "GET", URL: "https://example.com",
	})
	app.availableUpdate = &mygo.Update{Version: "9.9.9", Notes: "短说明"}
	app.updateInstalling = true
	app.updateProgress = 0.42
	app.updateConfirmOpen = true

	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("更新中 42%") {
		t.Errorf("状态栏应显示更新进度，texts=%q", tt.Texts())
	}
	if !tt.HasText("正在下载并更新…") || !tt.HasText("42%") {
		t.Errorf("确认框应显示更新进度，texts=%q", tt.Texts())
	}

	// 进度条尺寸固定，不能随更新说明内容变少而被弹性布局拉宽/拉高。
	short, ok := tt.Find("更新进度条")
	if !ok {
		t.Fatalf("找不到更新进度条, texts=%q", tt.Texts())
	}
	if short.W > 360.5 || short.H > 6.5 {
		t.Errorf("进度条尺寸未被约束: %+v", short)
	}
	app.availableUpdate.Notes = strings.Repeat("很长的更新说明\n", 80)
	tt.Frame()
	long, ok := tt.Find("更新进度条")
	if !ok {
		t.Fatalf("长说明时找不到更新进度条")
	}
	if long.W != short.W || long.H != short.H {
		t.Errorf("进度条尺寸随更新说明变化: 短=%+v 长=%+v", short, long)
	}
}
