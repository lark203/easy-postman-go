package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 导入导出移入设置后，侧栏头部只剩「新建集合」+ 搜索框，搜索框必须恢复宽度。
func TestSidebarHeaderOnlyNewAndSearch(t *testing.T) {
	app := newExportApp(t)
	app.sideW = 200
	tt := ui.NewTester(app.View, 1000, 640)

	r, ok := tt.Find("搜索框")
	if !ok {
		t.Fatalf("找不到搜索框, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("导入集合"); ok {
		t.Error("侧栏不应再有导入按钮（已移入设置）")
	}
	if _, ok := tt.Find("导出"); ok {
		t.Error("侧栏不应再有导出按钮（已移入设置）")
	}
	// 侧栏 200 减去左右内边距与「+」按钮，搜索框应接近 150 宽；
	// 之前挤进两个图标后只剩 ~80。
	if r.W < 120 {
		t.Errorf("搜索框被挤窄: rect=%+v", r)
	}
	// 记录实测几何，便于人工复核（不算断言失败条件）。
	t.Logf("侧栏 %.0f 宽，搜索框 rect={X:%.1f Y:%.1f W:%.1f H:%.1f}", app.sideW, r.X, r.Y, r.W, r.H)
}

// 设置 →「数据 / 工作区」里必须有导入、导出入口，并能打开对应弹窗。
func TestSettingsWorkspaceImportExportEntries(t *testing.T) {
	app := newExportApp(t)
	app.settingsOpen = true
	app.settingsSection = "工作区"
	tt := ui.NewTester(app.View, 1000, 640)

	if !tt.HasText("导入 / 导出") {
		t.Errorf("工作区页缺少导入导出分区, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("导入集合 / 环境 / 变量…"); !ok {
		t.Errorf("找不到导入按钮, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("导出…"); !ok {
		t.Errorf("找不到导出按钮, texts=%q", tt.Texts())
	}

	if err := tt.Click("导入集合 / 环境 / 变量…"); err != nil {
		t.Fatalf("点击导入失败: %v", err)
	}
	if !app.importOpen {
		t.Error("点导入应打开导入弹窗")
	}
	if app.settingsOpen {
		t.Error("打开导入时应收起设置弹窗")
	}

	// 回到设置再点导出：应打开弹窗并预生成内容。
	app.importOpen = false
	app.settingsOpen = true
	app.settingsSection = "工作区"
	tt2 := ui.NewTester(app.View, 1000, 640)
	if err := tt2.Click("导出…"); err != nil {
		t.Fatalf("点击导出失败: %v", err)
	}
	if !app.exportOpen {
		t.Error("点导出应打开导出弹窗")
	}
	if app.exportErr != "" || app.exportText == "" {
		t.Errorf("导出应预生成内容: err=%q len=%d", app.exportErr, len(app.exportText))
	}
}

// 导入弹窗的「选择文件…」：选完文件直接读入并导入。
func TestPickImportFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "coll.json")
	data := `[{"type":"group","id":"g-file","name":"文件导入的集合","children":[
		{"type":"request","data":{"id":"r-file","name":"GET","method":"GET","url":"https://x"}}]}]`
	if err := os.WriteFile(src, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	ws := tempWS(t)
	app := New(ws)
	app.importOpen = true

	old := openImportFile
	openImportFile = func() (string, error) { return src, nil }
	defer func() { openImportFile = old }()

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("选择文件…"); err != nil {
		t.Fatalf("点击选择文件失败: %v", err)
	}
	if app.importErr != "" {
		t.Fatalf("文件导入失败: %s", app.importErr)
	}
	if len(ws.Collections) != 1 || ws.Collections[0].Name != "文件导入的集合" {
		t.Errorf("文件内容未导入: %+v", ws.Collections)
	}
	if app.importOpen {
		t.Error("导入成功后弹窗应自动关闭")
	}
}

// 导出弹窗的「保存到文件…」：用系统保存对话框选路径后写入。
func TestSaveExportToFile(t *testing.T) {
	app := newExportApp(t)
	app.exportForGroup(app.ws.Collections[0])
	if app.exportText == "" {
		t.Fatal("导出内容为空")
	}
	tt := ui.NewTester(app.View, 1000, 640)

	dst := filepath.Join(t.TempDir(), "saved.postman_collection.json")
	var gotDefault string
	old := saveExportFile
	saveExportFile = func(name string) (string, error) {
		gotDefault = name
		return dst, nil
	}
	defer func() { saveExportFile = old }()

	if err := tt.Click("保存到文件…"); err != nil {
		t.Fatalf("点击保存到文件失败: %v", err)
	}
	if app.exportErr != "" {
		t.Fatalf("保存失败: %s", app.exportErr)
	}
	if gotDefault == "" {
		t.Error("应把建议文件名传给保存对话框")
	}
	if !strings.Contains(app.exportMsg, "已保存到") {
		t.Errorf("缺少保存成功提示: %q", app.exportMsg)
	}
	disk, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("文件未写入: %v", err)
	}
	if string(disk) != app.exportText {
		t.Error("写入内容与生成内容不一致")
	}
}
