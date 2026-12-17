package view

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/imageutil"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
)

// buildReadmeScreenshotApp 构造 README 主截图使用的演示工作区和请求/响应状态。
// 正常测试套件不会写文件；只有设置 EASYPOSTMAN_UPDATE_SCREENSHOT=1 时才渲染并覆盖
// docs/images/screenshot.png：
//
//	EASYPOSTMAN_UPDATE_SCREENSHOT=1 go test ./internal/view -run TestGenerateReadmeScreenshot -count=1
func buildReadmeScreenshotApp(t *testing.T) *App {
	t.Helper()
	ws := tempWS(t)
	users := []*model.Node{
		{Type: "request", Data: &model.Request{
			ID: "r1", Name: "获取用户列表", Method: "GET", URL: "{{baseUrl}}/users",
			Headers: []model.KV{
				{Enabled: true, Key: "Accept", Value: "application/json"},
				{Enabled: true, Key: "Authorization", Value: "Bearer {{token}}"},
			},
			Params: []model.KV{{Enabled: true, Key: "page", Value: "1"}, {Enabled: true, Key: "size", Value: "20"}},
		}},
		{Type: "request", Data: &model.Request{
			ID: "r2", Name: "创建用户", Method: "POST", URL: "{{baseUrl}}/users",
			BodyType: "raw", BodyLang: "JSON", Body: "{\n  \"name\": \"Ada Lovelace\",\n  \"role\": \"admin\"\n}",
		}},
		{Type: "request", Data: &model.Request{
			ID: "r3", Name: "删除用户", Method: "DELETE", URL: "{{baseUrl}}/users/42",
		}},
	}
	health := &model.Node{Type: "request", Data: &model.Request{
		ID: "r4", Name: "健康检查", Method: "GET", URL: "{{baseUrl}}/health",
	}}
	ws.Collections = []*model.Node{{
		Type: "group", ID: "g1", Name: "示例集合",
		Children: []*model.Node{
			{Type: "group", ID: "g2", Name: "用户管理", Children: users},
			health,
		},
	}}
	ws.Environments = []model.Environment{{
		ID: "e1", Name: "演示环境", Active: true,
		Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "https://api.example.com"},
			{Enabled: true, Key: "token", Value: "demo-token-8f3c2a"},
		},
	}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}

	app := New(ws)
	app.wsName = "演示工作区"
	app.sideW = 250
	app.consoleOpen = true
	app.consoleH = 150
	app.editorPct = 45
	app.open["g1"] = true
	app.open["g2"] = true
	app.selectedGroup = ws.Collections[0]
	app.OpenRequest(ws.FindRequest("r1"))
	app.OpenRequest(ws.FindRequest("r2"))
	app.active = 0

	tab := app.tabs[0]
	tab.Tab = 0
	tab.Doc = "# 获取用户列表\n\n获取工作区中的用户，支持分页与角色筛选。\n\n- `page` / `size` 控制分页\n- 返回 `total` 与 `items`；需要 `Bearer {{token}}`\n"
	tab.RespLang = "JSON"
	body := "{\n  \"page\": 1,\n  \"size\": 20,\n  \"total\": 128,\n  \"items\": [\n    {\"id\": 1001, \"name\": \"Ada Lovelace\", \"role\": \"admin\"},\n    {\"id\": 1002, \"name\": \"Alan Turing\", \"role\": \"member\"}\n  ]\n}"
	tab.Resp = &httpx.Result{
		Status: 200,
		Headers: http.Header{
			"Content-Type":  {"application/json; charset=utf-8"},
			"Cache-Control": {"no-store"},
			"X-Request-Id":  {"req_8f3c2a91"},
		},
		Body:     []byte(body),
		Duration: 128 * time.Millisecond,
		Timing:   httpx.Timing{DNS: 6 * time.Millisecond, Connect: 18 * time.Millisecond, TLS: 34 * time.Millisecond, TTFB: 86 * time.Millisecond},
	}
	tab.Tests = []TestResult{
		{Name: "status is 200", Passed: true},
		{Name: "body has items", Passed: true},
	}
	tab.Log = []string{
		"→ GET https://api.example.com/users?page=1&size=20",
		fmt.Sprintf("← 200 OK · 128 ms · %d B", len(body)),
		"script: 已加载 2 个用户",
		"✓ status is 200",
		"✓ body has items",
	}
	tab.markSaved()
	return app
}

func TestGenerateReadmeScreenshot(t *testing.T) {
	if os.Getenv("EASYPOSTMAN_UPDATE_SCREENSHOT") == "" {
		t.Skip("设置 EASYPOSTMAN_UPDATE_SCREENSHOT=1 才重新生成 README 截图")
	}
	app := buildReadmeScreenshotApp(t)
	writeReadmeScreenshot(t, app, 1400, 900, "screenshot.png")

	gitApp := buildReadmeGitScreenshotApp(t)
	writeReadmeScreenshot(t, gitApp, 1400, 900, "git-workspace.png")

	funcApp := buildReadmeFunctionalScreenshotApp(t)
	writeReadmeScreenshot(t, funcApp, 1400, 900, "functional.png")

	perfApp := buildReadmePerformanceScreenshotApp(t)
	writeReadmeScreenshot(t, perfApp, 1400, 900, "performance.png")

	settingsApp := buildReadmeScreenshotApp(t)
	settingsApp.settingsOpen = true
	settingsApp.settingsSection = "通用设置"
	writeReadmeScreenshot(t, settingsApp, 1400, 900, "settings.png")

	streamApp := buildReadmeStreamScreenshotApp(t)
	writeReadmeScreenshot(t, streamApp, 1400, 900, "stream.png")

	variablesApp := buildReadmeVariablesScreenshotApp(t)
	writeReadmeScreenshot(t, variablesApp, 1400, 900, "variables.png")

	exportApp := buildReadmeExportScreenshotApp(t)
	writeReadmeScreenshot(t, exportApp, 1400, 900, "export.png")

	importApp := buildReadmeImportScreenshotApp(t)
	writeReadmeScreenshot(t, importApp, 1400, 900, "import.png")

	updateApp := buildReadmeUpdateScreenshotApp(t)
	writeReadmeScreenshot(t, updateApp, 1400, 900, "update.png")

	bgApp := buildReadmeBackgroundScreenshotApp(t)
	writeReadmeScreenshot(t, bgApp, 1400, 900, "background.png")

	appearanceApp := buildReadmeBackgroundScreenshotApp(t)
	appearanceApp.avatarDialogOpen = true
	writeReadmeScreenshot(t, appearanceApp, 1400, 900, "appearance.png")
}

func writeReadmeScreenshot(t *testing.T, app *App, width, height int, name string) {
	t.Helper()
	app.darkMode = true
	tt := ui.NewTesterWith(app.View, width, height, ui.TesterOptions{Dark: true})
	img := tt.Image()
	f, err := os.Create(filepath.Join("..", "..", "docs", "images", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// buildReadmeBackgroundScreenshotApp 构造带自定义头像 / 背景图的演示界面。
func buildReadmeBackgroundScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)

	src := image.NewNRGBA(image.Rect(0, 0, 1600, 1000))
	for y := 0; y < 1000; y++ {
		for x := 0; x < 1600; x++ {
			r := uint8(36 + 140*x/1600)
			g := uint8(52 + 140*y/1000)
			b := uint8(92 + 130*(x+y)/(1600+1000))
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	res, err := imageutil.CompressBackground(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := app.writeAppearanceFile(backgroundFileName, res.Data); err != nil {
		t.Fatal(err)
	}
	if icon, err := os.ReadFile(filepath.Join("..", "..", "resources", "icon.png")); err == nil {
		if avatar, err := imageutil.CompressAvatar(icon); err == nil {
			_ = app.writeAppearanceFile(avatarFileName, avatar.Data)
		}
	}
	app.loadAppearanceImages()
	app.backgroundOpacity = 0.5
	return app
}

func buildReadmeGitScreenshotApp(t *testing.T) *App {
	t.Helper()
	setTestGitIdentity(t)
	app, reg, _, w2 := workspaceApp(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare remote: %v: %s", err, out)
	}
	if _, err := reg.LinkGit(w2.ID, remote, "main"); err != nil {
		t.Fatalf("关联 Git 工作区失败: %v", err)
	}
	if err := reg.Rename(w2.ID, "Git 演示工作区"); err != nil {
		t.Fatalf("重命名演示 Git 工作区失败: %v", err)
	}
	if _, _, err := reg.SyncGit(w2.ID, "README 演示同步"); err != nil {
		t.Fatalf("Git 演示同步失败: %v", err)
	}
	updated, ok := reg.Get(w2.ID)
	if !ok {
		t.Fatal("找不到演示 Git 工作区")
	}
	app.wsSel = w2.ID
	app.switchWorkspace(updated)
	app.page = PageWorkspaces
	app.consoleOpen = false
	app.wsGitID = w2.ID
	app.wsGitMsg = "同步完成 · 分支 main"
	app.wsGitErr = false
	app.aboutMsg = "Git 同步完成"
	return app
}

// buildReadmeStreamScreenshotApp 构造 WebSocket 交互会话截图：
// 已连接、实时收发记录、输入框「待发送」状态与响应区交互栏。
func buildReadmeStreamScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.ws.Environments[0].Variables = append(app.ws.Environments[0].Variables,
		model.KV{Enabled: true, Key: "wsUrl", Value: "ws://localhost:8080"})
	req := &model.Request{
		ID: "r-ws-demo", Name: "WebSocket 回声", Method: "GET", URL: "{{wsUrl}}/ws/echo",
		Protocol: "WebSocket", BodyType: "raw", BodyLang: "JSON",
		Body: "{\n  \"type\": \"message\",\n  \"text\": \"hello EasyPostman\"\n}",
	}
	group := &model.Node{
		Type: "group", ID: "g-stream", Name: "实时协议",
		Children: []*model.Node{{Type: "request", Data: req}},
	}
	app.ws.Collections[0].Children = append(app.ws.Collections[0].Children, group)
	app.open["g-stream"] = true
	app.selectedGroup = app.ws.Collections[0]
	app.tabs = nil
	app.active = 0
	app.OpenRequest(req)
	tab := app.Cur()
	tab.Tab = 4
	tab.Protocol = "WebSocket"
	tab.BodyType = "raw"
	tab.BodyLang = "JSON"
	tab.Body = req.Body
	tab.Sending = true
	tab.wsConn = &httpx.WSConn{}
	tab.streamInput = "再发送一条消息"
	tab.streamInputMsg = ""
	tab.RespTab = 0
	tab.RespLang = "Text"
	tab.Resp = &httpx.Result{
		Status: 101,
		Body: []byte(
			"WebSocket 已连接\n" +
				"→ {\"type\":\"message\",\"text\":\"hello EasyPostman\"}\n" +
				"← {\"type\":\"welcome\",\"message\":\"WebSocket 已连接，发送任意文本会原样回显\"}\n" +
				"← {\"type\":\"message\",\"text\":\"hello EasyPostman\"}\n"),
		Duration: 184 * time.Millisecond,
	}
	tab.Log = []string{
		"10:20:01 WebSocket 已连接",
		"10:20:01 → {\"type\":\"message\",\"text\":\"hello EasyPostman\"}",
		"10:20:01 ← {\"type\":\"welcome\",\"message\":\"WebSocket 已连接，发送任意文本会原样回显\"}",
		"10:20:01 ← {\"type\":\"message\",\"text\":\"hello EasyPostman\"}",
	}
	app.consoleOpen = false
	app.editorPct = 42
	return app
}

// buildReadmeVariablesScreenshotApp 构造「环境变量 + 全局变量」页面截图。
func buildReadmeVariablesScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.ws.Environments = []model.Environment{
		{ID: "e1", Name: "演示环境", Active: true, Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "https://api.example.com", Description: "接口地址"},
			{Enabled: true, Key: "token", Value: "demo-token-8f3c2a", Description: "Bearer Token"},
			{Enabled: true, Key: "region", Value: "cn-hangzhou", Description: "部署区域"},
			{Enabled: true, Key: "timeout", Value: "30", Description: "超时秒数"},
		}},
		{ID: "e2", Name: "测试环境", Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "https://test-api.example.com"},
			{Enabled: false, Key: "token", Value: "test-token"},
		}},
	}
	app.gvars = []model.KV{
		{Enabled: true, Key: "traceId", Value: "req-{{$timestamp}}", Description: "全局链路 ID"},
		{Enabled: true, Key: "operator", Value: "ada", Description: "操作人"},
		{Enabled: false, Key: "legacyFlag", Value: "off", Description: "已停用"},
	}
	app.refreshEnvNames()
	app.envName = "演示环境"
	app.envSel = 0
	app.envSplit = 300
	app.page = PageEnvironments
	app.consoleOpen = false
	return app
}

// buildReadmeExportScreenshotApp 构造变量导出弹窗截图（EasyPostman 原生全局变量）。
func buildReadmeExportScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.gvars = []model.KV{
		{Enabled: true, Key: "globalToken", Value: "demo-global-token", Description: "全局令牌"},
		{Enabled: true, Key: "traceId", Value: "req-{{$timestamp}}", Description: "全局链路 ID"},
		{Enabled: false, Key: "legacyFlag", Value: "off", Description: "已停用"},
	}
	app.exportTarget = "全局变量"
	app.exportFormat = "EasyPostman 原生"
	app.openExportDialog()
	return app
}

// buildReadmeImportScreenshotApp 构造变量导入弹窗截图（粘贴 Postman globals）。
func buildReadmeImportScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.importOpen = true
	app.importText = `{
  "id": "globals-demo",
  "name": "Globals",
  "values": [
    {"key": "globalToken", "value": "demo-global-token", "enabled": true},
    {"key": "traceId", "value": "req-{{$timestamp}}", "enabled": true}
  ],
  "_postman_variable_scope": "globals"
}`
	app.settingsOpen = false
	return app
}

// buildReadmeUpdateScreenshotApp 构造自动检查到新版本后的确认更新弹窗截图。
func buildReadmeUpdateScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.availableUpdate = &mygo.Update{
		Version: "1.7.0",
		Date:    time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
		Notes: "## 更新内容\n\n" +
			"- SSE / WebSocket 交互输入与实时消息显示\n" +
			"- 关闭标签自动取消运行中的请求\n" +
			"- 变量导入 / 导出：环境变量与全局变量\n" +
			"- 状态栏新版本下载入口与更新确认弹窗\n\n" +
			"## 修复\n\n" +
			"- 更新进度条尺寸约束\n" +
			"- WebSocket 握手认证补齐",
	}
	app.updateInstalling = true
	app.updateProgress = 0.42
	app.updateConfirmOpen = true
	app.consoleOpen = false
	return app
}

func buildReadmeFunctionalScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	now := time.Now()
	app.page = PageFunctional
	app.consoleOpen = false
	app.funcTab = 1
	app.funcResultSel = "root"
	app.funcResultSplit = 340
	app.funcRows = []funcRow{
		{ID: "r1", Selected: true, Status: 200, Duration: 86 * time.Millisecond},
		{ID: "r2", Selected: true, Status: 201, Duration: 124 * time.Millisecond},
		{ID: "r3", Selected: true, Status: 204, Duration: 48 * time.Millisecond},
	}
	app.funcResults = []HistoryEntry{
		{Time: now, Method: "GET", URL: "https://api.example.com/users", Status: 200, Duration: 86 * time.Millisecond},
		{Time: now, Method: "POST", URL: "https://api.example.com/users", Status: 201, Duration: 124 * time.Millisecond},
		{Time: now, Method: "DELETE", URL: "https://api.example.com/users/42", Status: 204, Duration: 48 * time.Millisecond},
	}
	app.funcHistory = &funcRunHistory{
		Start: now.Add(-420 * time.Millisecond), End: now,
		Iterations: []funcIteration{{
			Index: 0, Start: now.Add(-420 * time.Millisecond), End: now,
			Results: []funcRequestResult{
				{ID: "r1", Name: "获取用户列表", Method: "GET", URL: "https://api.example.com/users", Status: 200, Cost: 86 * time.Millisecond, Size: 2048, Assertion: funcAssertPass, Tests: []funcAssertion{{Name: "status is 200", Passed: true}, {Name: "body has items", Passed: true}}},
				{ID: "r2", Name: "创建用户", Method: "POST", URL: "https://api.example.com/users", Status: 201, Cost: 124 * time.Millisecond, Size: 512, Assertion: funcAssertPass, Tests: []funcAssertion{{Name: "status is 201", Passed: true}}},
				{ID: "r3", Name: "删除用户", Method: "DELETE", URL: "https://api.example.com/users/42", Status: 204, Cost: 48 * time.Millisecond, Size: 0, Assertion: funcAssertPass, Tests: []funcAssertion{{Name: "status is 204", Passed: true}}},
			},
		}},
	}
	app.funcTotal = 3
	app.funcStart = now.Add(-420 * time.Millisecond)
	app.funcLastElapsed = 420 * time.Millisecond
	return app
}

func buildReadmePerformanceScreenshotApp(t *testing.T) *App {
	t.Helper()
	app := buildReadmeScreenshotApp(t)
	app.page = PagePerformance
	app.consoleOpen = false
	app.perfTab = 0
	app.perfFinished = time.Now()
	app.perfRunSummary = app.perfScenarioSummary()
	if len(app.perfPlan.Groups) > 0 {
		g := &app.perfPlan.Groups[0]
		g.Name = "用户管理接口"
		g.Mode = "阶梯加压"
		g.Concurrency = "40"
		g.Duration = "30"
		g.Steps = "4"
		g.ThinkMS = "20"
		if len(g.Requests) == 0 {
			app.addPerfCurrentToGroup(g.ID)
		}
	}
	samples := []perf.Sample{
		{At: 1 * time.Second, Requests: 28, OK: 28, RPS: 28, Active: 8, P50: 18 * time.Millisecond, P95: 42 * time.Millisecond, P99: 61 * time.Millisecond, CPUPercent: 18, MemPercent: 36, ProcessCPUPercent: 7, ProcessMemoryMB: 132},
		{At: 2 * time.Second, Requests: 64, OK: 64, RPS: 36, Active: 16, P50: 22 * time.Millisecond, P95: 54 * time.Millisecond, P99: 78 * time.Millisecond, CPUPercent: 29, MemPercent: 39, ProcessCPUPercent: 12, ProcessMemoryMB: 148},
		{At: 3 * time.Second, Requests: 108, OK: 106, Failed: 2, RPS: 44, ErrorRate: 1.9, Active: 24, P50: 26 * time.Millisecond, P95: 64 * time.Millisecond, P99: 92 * time.Millisecond, CPUPercent: 38, MemPercent: 42, ProcessCPUPercent: 17, ProcessMemoryMB: 166},
		{At: 4 * time.Second, Requests: 156, OK: 153, Failed: 3, RPS: 48, ErrorRate: 1.9, Active: 32, P50: 30 * time.Millisecond, P95: 72 * time.Millisecond, P99: 108 * time.Millisecond, CPUPercent: 45, MemPercent: 44, ProcessCPUPercent: 21, ProcessMemoryMB: 182},
		{At: 5 * time.Second, Requests: 207, OK: 203, Failed: 4, RPS: 51, ErrorRate: 1.9, Active: 40, P50: 32 * time.Millisecond, P95: 78 * time.Millisecond, P99: 118 * time.Millisecond, CPUPercent: 52, MemPercent: 46, ProcessCPUPercent: 26, ProcessMemoryMB: 198},
	}
	app.perfStats = &perf.Stats{
		Total: 207, OK: 203, Failed: 4, Elapsed: 5 * time.Second, RPS: 41.4,
		P50: 32 * time.Millisecond, P90: 58 * time.Millisecond, P95: 78 * time.Millisecond, P99: 118 * time.Millisecond,
		Min: 12 * time.Millisecond, Avg: 36 * time.Millisecond, Max: 164 * time.Millisecond, AvgTTFB: 21 * time.Millisecond,
		Bytes: 128 * 1024, Throughput: 25 * 1024, MaxConcurrency: 40,
		StatusCodes: map[int]int{200: 203, 500: 4}, ErrorKinds: map[string]int{"请求超时": 4},
		Samples: samples, Assertions: 6, AssertionFailed: 1,
		PerRequest: []perf.RequestStats{
			{ID: "r1", Name: "获取用户列表", Total: 110, OK: 108, Failed: 2, RPS: 22, Min: 12 * time.Millisecond, Avg: 30 * time.Millisecond, Max: 120 * time.Millisecond, P90: 52 * time.Millisecond, P95: 68 * time.Millisecond, P99: 102 * time.Millisecond},
			{ID: "r2", Name: "创建用户", Total: 97, OK: 95, Failed: 2, RPS: 19.4, Min: 18 * time.Millisecond, Avg: 42 * time.Millisecond, Max: 164 * time.Millisecond, P90: 68 * time.Millisecond, P95: 88 * time.Millisecond, P99: 128 * time.Millisecond},
		},
	}
	app.perfSamples = samples
	return app
}
