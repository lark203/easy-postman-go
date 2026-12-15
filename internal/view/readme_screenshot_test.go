package view

import (
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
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
	app.darkMode = true
	tt := ui.NewTesterWith(app.View, 1400, 900, ui.TesterOptions{Dark: true})
	img := tt.Image()
	f, err := os.Create(filepath.Join("..", "..", "docs", "images", "screenshot.png"))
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
