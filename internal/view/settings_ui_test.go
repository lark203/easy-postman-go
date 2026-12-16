package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// openSettingsAt 以最小窗口 1000x640 打开设置弹窗的指定分区。
func openSettingsAt(t *testing.T, section string) (*App, *ui.Tester) {
	t.Helper()
	app := New(tempWS(t))
	app.settingsOpen = true
	app.settingsSection = section
	return app, ui.NewTester(app.View, 1000, 640)
}

// 每个设置页都有统一页头、分组卡片标题和底部按钮，且在最小窗口下不越界。
func TestSettingsPagesHaveHeadersAndGroupCards(t *testing.T) {
	cases := []struct {
		section string
		want    []string
	}{
		{"通用设置", []string{
			"通用设置", "集中管理界面外观", "外观", "布局与启动",
			"主题", "显示左侧导航文字", "请求/响应排列", "默认环境",
			"启动后显示控制台", "启动时恢复上次打开的标签",
			"界面字体", "编辑器主体字体", "编辑器字号",
		}},
		{"请求设置", []string{
			"请求设置", "请求行为", "超时与代理",
			"跟随重定向", "校验 TLS 证书", "超时（秒）", "代理",
		}},
		{"工作区", []string{
			"工作区", "当前工作区", "导入 / 导出",
			"导入集合 / 环境 / 变量…", "导出…",
		}},
		{"历史记录", []string{
			"历史记录", "记录上限", "历史记录上限",
		}},
		{"版本信息", []string{
			"版本信息", "应用信息", "软件更新", "检查更新",
			"作者", "wangss", "1063889643@qq.com",
			"github.com/lark203/easy-postman-go", "赞助支持",
			"开源协议", "运行时", "工作区格式",
		}},
		{"快捷键", []string{
			"快捷键", "动作绑定", "保存当前标签", "保存所有标签",
			"Ctrl+S", "Ctrl+Shift+S", "恢复默认", "修改",
		}},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.section, func(t *testing.T) {
			_, tt := openSettingsAt(t, tc.section)
			texts := strings.Join(tt.Texts(), " | ")
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("%s 页缺少 %q，texts=%s", tc.section, want, texts)
				}
			}
			// 页头标题位于窗口内，底部「取消 / 应用 / 保存」始终可见。
			if title, ok := tt.Find("分区标题"); !ok {
				t.Errorf("%s 页缺少页头标题", tc.section)
			} else if title.X < 0 || title.Y < 0 || title.X+title.W > 1000 || title.Y+title.H > 640 {
				t.Errorf("%s 页页头标题越界: %+v", tc.section, title)
			}
			for _, btn := range []string{"取消", "应用", "保存"} {
				r, ok := tt.Find(btn)
				if !ok {
					t.Errorf("%s 页缺少底部按钮 %q", tc.section, btn)
					continue
				}
				if r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 640 {
					t.Errorf("%s 页按钮 %q 越界: %+v", tc.section, btn, r)
				}
			}
		})
	}
}

// 通用设置页把布局/启动卡片放在合适位置：默认页首屏就能点到「显示左侧导航文字」。
// （根目录的布局测试也会在 1000x640 下直接点这个复选框。）
func TestSettingsGeneralControlsClickableAtMinimumWindow(t *testing.T) {
	app, tt := openSettingsAt(t, "通用设置")
	if err := tt.Click("显示左侧导航文字"); err != nil {
		t.Fatalf("1000x640 下应可直接点到「显示左侧导航文字」: %v", err)
	}
	if app.draft.railLabels {
		t.Error("点击后草稿应切换为隐藏左侧导航文字")
	}
}

// 历史记录页的选择控件仍可通过既有 label 找到。
func TestSettingsHistoryPageCapSelectLabel(t *testing.T) {
	_, tt := openSettingsAt(t, "历史记录")
	if _, ok := tt.Find("历史上限"); !ok {
		t.Errorf("找不到历史上限控件，texts=%s", strings.Join(tt.Texts(), " | "))
	}
}

// 快捷键录制态保留「取消录制」按钮与录制提示文案。
func TestSettingsShortcutRecordingKeepsExistingCopy(t *testing.T) {
	app, _ := openSettingsAt(t, "快捷键")
	app.shortcutCapture = "tab.save"
	tt := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"取消录制", "请按下新的组合键"} {
		if !tt.HasText(want) {
			t.Errorf("快捷键录制态缺少 %q，texts=%s", want, strings.Join(tt.Texts(), " | "))
		}
	}
}

// 左侧导航：搜索过滤、分组标题与切换分区仍工作；选中项有强调色。
func TestSettingsNavSearchAndSelection(t *testing.T) {
	app := New(tempWS(t))
	app.settingsOpen = true
	app.settingsQuery = "快捷"
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("搜索设置"); !ok {
		t.Errorf("找不到搜索设置控件，texts=%s", strings.Join(tt.Texts(), " | "))
	}
	if _, ok := tt.Find("设置项:快捷键"); !ok {
		t.Errorf("搜索「快捷」后应保留快捷键导航项")
	}
	if _, ok := tt.Find("设置项:工作区"); ok {
		t.Errorf("搜索「快捷」后不应显示工作区导航项")
	}

	app.settingsQuery = ""
	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("设置项:请求设置"); err != nil {
		t.Fatalf("点击请求设置导航项失败: %v", err)
	}
	tt.Image()
	if app.settingsSection != "请求设置" {
		t.Errorf("点击后当前分区 = %q，期望请求设置", app.settingsSection)
	}
	if !tt.HasText("请求行为") || !tt.HasText("超时与代理") {
		t.Errorf("切换到请求设置后未渲染对应卡片，texts=%s", strings.Join(tt.Texts(), " | "))
	}
}
