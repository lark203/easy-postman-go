package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
)

// newExportApp 造一个含集合 / 请求 / 环境的工作区。
func newExportApp(t *testing.T) *App {
	t.Helper()
	ws := tempWS(t)
	ws.Collections = []*model.Node{{
		Type: "group", ID: "g1", Name: "导出测试集合",
		Children: []*model.Node{{Type: "request", Data: &model.Request{
			ID: "r1", Name: "示例请求", Method: "POST", URL: "https://example.com/a",
			BodyType: "raw", Body: `{"a":1}`,
			Headers: []model.KV{{Enabled: true, Key: "Content-Type", Value: "application/json"}},
		}}},
	}}
	ws.Environments = []model.Environment{{
		ID: "e1", Name: "Dev", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "baseUrl", Value: "https://example.com"}},
	}}
	return New(ws)
}

func TestGenerateExportPostmanAndSave(t *testing.T) {
	app := newExportApp(t)
	app.exportTarget, app.exportFormat = "选中集合", "Postman v2.1"
	app.generateExport()

	if app.exportErr != "" {
		t.Fatalf("生成失败: %s", app.exportErr)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(app.exportText), &obj); err != nil {
		t.Fatalf("导出内容不是合法 JSON: %v\n%s", err, app.exportText)
	}
	if _, ok := obj["info"]; !ok {
		t.Error("缺少 info")
	}
	if _, ok := obj["item"]; !ok {
		t.Error("缺少 item")
	}

	// 保存到用户选择的文件位置（测试里替换系统保存对话框为固定路径）。
	dst := filepath.Join(t.TempDir(), "export.json")
	oldSave := saveExportFile
	saveExportFile = func(string) (string, error) { return dst, nil }
	defer func() { saveExportFile = oldSave }()

	app.saveExportToFile()
	if app.exportErr != "" {
		t.Fatalf("保存失败: %s", app.exportErr)
	}
	disk, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("导出文件不存在: %v", err)
	}
	if string(disk) != app.exportText {
		t.Error("落盘内容与生成内容不一致")
	}
}

// 原生格式导出后必须能被导入层原样读回。
func TestGenerateExportEasyFormatsRoundTrip(t *testing.T) {
	app := newExportApp(t)
	app.exportTarget, app.exportFormat = "全部集合", "EasyPostman 原生"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatal(app.exportErr)
	}
	back, _, err := importer.ParseEasyCollections([]byte(app.exportText))
	if err != nil {
		t.Fatalf("原生集合导出无法回读: %v", err)
	}
	if len(back) != 1 || back[0].Name != "导出测试集合" {
		t.Errorf("集合回读不对: %+v", back)
	}

	app.exportTarget, app.exportFormat = "全部环境变量", "EasyPostman 原生"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatal(app.exportErr)
	}
	envs, err := importer.ParseEasyEnvironments([]byte(app.exportText))
	if err != nil || len(envs) != 1 || envs[0].Name != "Dev" {
		t.Errorf("环境回读不对: %+v err=%v", envs, err)
	}
}

func TestGenerateExportCurl(t *testing.T) {
	app := newExportApp(t)
	app.exportTarget, app.exportFormat = "当前请求", "cURL"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatal(app.exportErr)
	}
	if !strings.HasPrefix(app.exportText, "curl -X") {
		t.Fatalf("不是 curl 命令: %s", app.exportText)
	}
	got, _, err := importer.ParseCurl(app.exportText)
	if err != nil {
		t.Fatalf("导出的 curl 无法回读: %v", err)
	}
	if got.Method != "POST" || got.URL != "https://example.com/a" || got.Body != `{"a":1}` {
		t.Errorf("cURL 回读不对: %+v", got)
	}
}

// 全局变量导出：Postman 格式可被 Postman 识别为 globals，原生格式可被导入层回读为变量集合。
func TestGenerateExportGlobalsRoundTrip(t *testing.T) {
	app := newExportApp(t)
	app.gvars = []model.KV{
		{Enabled: true, Key: "globalToken", Value: "g-1", Description: "令牌"},
		{Enabled: false, Key: "disabledVar", Value: "g-2"},
	}

	app.exportTarget, app.exportFormat = "全局变量", "Postman v2.1"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatalf("Postman 全局变量导出失败: %s", app.exportErr)
	}
	var obj struct {
		Scope  string `json:"_postman_variable_scope"`
		Values []struct {
			Key     string `json:"key"`
			Value   string `json:"value"`
			Enabled bool   `json:"enabled"`
		} `json:"values"`
	}
	if err := json.Unmarshal([]byte(app.exportText), &obj); err != nil {
		t.Fatalf("全局变量导出不是合法 JSON: %v", err)
	}
	if obj.Scope != "globals" || len(obj.Values) != 2 || obj.Values[0].Key != "globalToken" ||
		obj.Values[0].Value != "g-1" || !obj.Values[0].Enabled || obj.Values[1].Enabled {
		t.Errorf("Postman 全局变量内容不对: %+v", obj)
	}
	// 现有导入层识别 Postman globals，应读回全局变量而不是环境。
	res, err := importer.Parse([]byte(app.exportText))
	if err != nil || len(res.Globals) != 2 || len(res.Environments) != 0 {
		t.Fatalf("Postman 全局变量无法回读: res=%+v err=%v", res, err)
	}
	if res.Globals[0].Key != "globalToken" || res.Globals[0].Value != "g-1" || !res.Globals[0].Enabled ||
		res.Globals[1].Key != "disabledVar" || res.Globals[1].Enabled {
		t.Errorf("Postman 全局变量回读内容不对: %+v", res.Globals)
	}

	app.exportTarget, app.exportFormat = "全局变量", "EasyPostman 原生"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatalf("原生全局变量导出失败: %s", app.exportErr)
	}
	envs, err := importer.ParseEasyEnvironments([]byte(app.exportText))
	if err != nil || len(envs) != 1 || len(envs[0].Variables) != 2 {
		t.Fatalf("原生全局变量环境数组解析不对: envs=%+v err=%v", envs, err)
	}
	// 通过统一导入入口应识别为全局变量（兼容旧版原生导出格式）。
	res, err = importer.Parse([]byte(app.exportText))
	if err != nil || len(res.Globals) != 2 || len(res.Environments) != 0 {
		t.Fatalf("原生全局变量未识别为全局变量: res=%+v err=%v", res, err)
	}
	if res.Globals[0].Key != "globalToken" || res.Globals[0].Value != "g-1" ||
		res.Globals[1].Key != "disabledVar" || res.Globals[1].Enabled {
		t.Errorf("原生全局变量内容不对: %+v", res.Globals)
	}

	// 没有全局变量时明确提示，不生成空内容。
	app.gvars = nil
	app.generateExport()
	if app.exportErr == "" || app.exportText != "" {
		t.Errorf("空全局变量应报错且不生成内容: err=%q text=%q", app.exportErr, app.exportText)
	}
}

// 环境变量导出：全部环境（原生多环境 / Postman 单环境限制）与当前激活环境。
func TestGenerateExportEnvironmentVariables(t *testing.T) {
	app := newExportApp(t)
	app.ws.Environments = append(app.ws.Environments, model.Environment{
		ID: "e2", Name: "Prod", Variables: []model.KV{{Enabled: true, Key: "host", Value: "prod.example.com"}},
	})

	// 全部环境变量：原生格式一次导出多个环境；Postman v2.1 单文件只能放一个环境，给出明确限制提示。
	app.exportTarget, app.exportFormat = "全部环境变量", "EasyPostman 原生"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatalf("原生多环境导出失败: %s", app.exportErr)
	}
	envs, err := importer.ParseEasyEnvironments([]byte(app.exportText))
	if err != nil || len(envs) != 2 || envs[0].Name != "Dev" || envs[1].Variables[0].Key != "host" {
		t.Fatalf("原生多环境回读不对: envs=%+v err=%v", envs, err)
	}
	app.exportTarget, app.exportFormat = "全部环境变量", "Postman v2.1"
	app.generateExport()
	if app.exportErr == "" || app.exportText != "" {
		t.Errorf("多环境导出 Postman v2.1 应提示限制: err=%q text=%q", app.exportErr, app.exportText)
	}

	// 当前环境变量：导出激活环境（Dev），两种格式都应带完整变量并能回读。
	app.exportTarget, app.exportFormat = "当前环境变量", "Postman v2.1"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatalf("当前环境 Postman 导出失败: %s", app.exportErr)
	}
	if app.exportFile != "Dev.postman_environment.json" {
		t.Errorf("导出文件名 = %q", app.exportFile)
	}
	env, err := importer.ParsePostmanEnvironment([]byte(app.exportText))
	if err != nil || env.Name != "Dev" || len(env.Variables) != 1 || env.Variables[0].Key != "baseUrl" {
		t.Fatalf("Postman 环境回读不对: env=%+v err=%v", env, err)
	}
	app.exportTarget, app.exportFormat = "当前环境变量", "EasyPostman 原生"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatalf("当前环境原生导出失败: %s", app.exportErr)
	}
	if app.exportFile != "Dev.environments.json" {
		t.Errorf("原生导出文件名 = %q", app.exportFile)
	}
	envs, err = importer.ParseEasyEnvironments([]byte(app.exportText))
	if err != nil || len(envs) != 1 || envs[0].Name != "Dev" {
		t.Fatalf("当前环境原生回读不对: envs=%+v err=%v", envs, err)
	}

	// 没有激活环境时明确提示。
	for i := range app.ws.Environments {
		app.ws.Environments[i].Active = false
	}
	app.envName = "无环境"
	app.exportTarget, app.exportFormat = "当前环境变量", "Postman v2.1"
	app.generateExport()
	if app.exportErr == "" || app.exportText != "" {
		t.Errorf("无激活环境应报错: err=%q text=%q", app.exportErr, app.exportText)
	}
}

// 不支持的「目标 × 格式」组合要给明确提示，不能生成空内容。
func TestGenerateExportInvalidCombos(t *testing.T) {
	cases := []struct{ target, format string }{
		{"选中集合", "cURL"},
		{"全部环境变量", "cURL"},
		{"当前环境变量", "cURL"},
		{"全局变量", "cURL"},
		{"当前请求", "Postman v2.1"},
	}
	for _, c := range cases {
		app := newExportApp(t)
		app.gvars = []model.KV{{Enabled: true, Key: "k", Value: "v"}}
		app.exportTarget, app.exportFormat = c.target, c.format
		app.generateExport()
		if app.exportErr == "" {
			t.Errorf("%s + %s 应报错", c.target, c.format)
		}
		if app.exportText != "" {
			t.Errorf("%s + %s 不应生成内容", c.target, c.format)
		}
	}
}

func TestExportForGroup(t *testing.T) {
	app := newExportApp(t)
	app.exportForGroup(app.ws.Collections[0])
	if !app.exportOpen {
		t.Error("应打开导出弹窗")
	}
	if app.exportTarget != "选中集合" || app.exportFormat != "Postman v2.1" {
		t.Errorf("目标/格式不对: %q %q", app.exportTarget, app.exportFormat)
	}
	if app.exportText == "" || app.exportErr != "" {
		t.Errorf("未生成导出内容: err=%q", app.exportErr)
	}
}

func TestFileSafe(t *testing.T) {
	if got := fileSafe("a/b:c\\d"); strings.ContainsAny(got, "/\\:") {
		t.Errorf("文件名不安全: %q", got)
	}
	if got := fileSafe("  "); got != "export" {
		t.Errorf("空名应回退: %q", got)
	}
}

// HAR 也可以通过导入弹窗直接粘贴进来。
func TestImportHARThroughUI(t *testing.T) {
	app := newExportApp(t)
	app.importText = `{"log":{"entries":[{"request":{"method":"GET","url":"https://x.test/a"}}]}}`
	app.doImport()
	if app.importErr != "" {
		t.Fatalf("HAR 导入失败: %s", app.importErr)
	}
	last := app.ws.Collections[len(app.ws.Collections)-1]
	if last.Name != "HAR 导入" || len(last.Children) != 1 {
		t.Errorf("HAR 未导入成集合: %+v", last)
	}
}

// 导出弹窗必须真的渲染出来，且带生成结果。
func TestExportDialogRenders(t *testing.T) {
	app := newExportApp(t)
	app.exportForGroup(app.ws.Collections[0])
	tt := ui.NewTester(app.View, 1000, 640)

	if !tt.HasText("导出集合 / 环境变量 / 全局变量 / cURL") {
		t.Errorf("弹窗标题未渲染, texts=%q", tt.Texts())
	}
	if r, ok := tt.Find("导出内容"); !ok {
		t.Error("找不到导出内容输入框")
	} else if r.W < 200 || r.H < 100 || r.X < 0 || r.Y < 0 ||
		r.X+r.W > 1000 || r.Y+r.H > 640 {
		t.Errorf("导出内容框越界或过小: %+v", r)
	}
	if !tt.HasText("已生成，可复制或保存到文件") {
		t.Error("缺少生成成功提示")
	}
}

func menuHas(menu []string, want string) bool {
	for _, s := range menu {
		if s == want {
			return true
		}
	}
	return false
}

// 集合 / 请求右键菜单里的导出与 cURL 入口必须存在。
func TestExportContextMenuEntries(t *testing.T) {
	t.Run("集合", func(t *testing.T) {
		app := newExportApp(t)
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.RightClick("导出测试集合"); err != nil {
			t.Fatalf("右键集合失败: %v", err)
		}
		if menu := tt.Menu(); !menuHas(menu, "导出集合（Postman v2.1）") {
			t.Errorf("集合右键菜单缺少导出项: %v", menu)
		}
	})
	t.Run("请求", func(t *testing.T) {
		app := newExportApp(t)
		app.open["g1"] = true // 分组默认收起，右键请求前先展开
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.RightClick("示例请求"); err != nil {
			t.Fatalf("右键请求失败: %v", err)
		}
		if menu := tt.Menu(); !menuHas(menu, "复制为 cURL") {
			t.Errorf("请求右键菜单缺少复制为 cURL: %v", menu)
		}
	})
}
