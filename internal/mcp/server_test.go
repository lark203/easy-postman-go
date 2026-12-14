package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

func TestServeHandshakeAndTools(t *testing.T) {
	// 演示工作区已从仓库移除，这里用临时目录 + 内置 fixture。
	dir := t.TempDir()
	fixture := `[{"type":"group","id":"demo","name":"示例集合","children":[
		{"type":"request","data":{"id":"demo-get","name":"GET 查询参数","method":"GET","url":"https://x.test/get"}}]}]`
	if err := os.WriteFile(filepath.Join(dir, "collections.json"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "environments.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_requests","arguments":{"workspace":` + strconv.Quote(dir) + `}}}`,
	}, "\n")

	var out strings.Builder
	srv := &Server{}
	if err := srv.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve 失败: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("回复条数 = %d, 期望 3（通知不应回复）:\n%s", len(lines), out.String())
	}

	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &init); err != nil {
		t.Fatal(err)
	}
	if init.Result.ProtocolVersion == "" || init.Result.ServerInfo.Name != "easy-postman-go" {
		t.Errorf("initialize 结果异常: %s", lines[0])
	}

	if !strings.Contains(lines[1], "list_requests") || !strings.Contains(lines[1], "run_request") {
		t.Errorf("tools/list 缺工具: %s", lines[1])
	}

	if !strings.Contains(lines[2], "demo-get") || !strings.Contains(lines[2], "GET") {
		t.Errorf("list_requests 结果不含示例请求: %s", lines[2])
	}
}

func TestUnknownMethod(t *testing.T) {
	var out strings.Builder
	srv := &Server{}
	_ = srv.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"nope"}`), &out)
	if !strings.Contains(out.String(), "-32601") {
		t.Errorf("未知方法应返回 -32601: %s", out.String())
	}
}

// writeInheritWorkspace 造一个带父集合 headers / 变量 / 前后置脚本的真实工作区目录。
func writeInheritWorkspace(t *testing.T, baseURL string) string {
	t.Helper()
	dir := t.TempDir()
	req := &model.Request{
		ID: "r1", Name: "继承请求", Method: "GET", URL: baseURL + "/{{suffix}}",
		AuthType: model.AuthTypeInherit,
		Headers:  []model.KV{{Enabled: true, Key: "X-Token", Value: "{{shared}}"}},
	}
	root := &model.Node{
		Type: "group", ID: "g1", Name: "父集合", AuthType: model.AuthTypeInherit,
		Headers:    []model.KV{{Enabled: true, Key: "X-From-Group", Value: "yes"}},
		Prescript:  `console.log('GROUP_PRE'); pm.variables.set('suffix','pre');`,
		Postscript: `pm.test('status ok', function () { pm.expect(pm.response.code).to.equal(200); });`,
		Variables:  []model.KV{{Enabled: true, Key: "shared", Value: "collection"}},
		Children:   []*model.Node{{Type: "request", Name: "继承请求", Data: req}},
	}
	envs := []model.Environment{{
		ID: "e1", Name: "测试环境", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "suffix", Value: "environment"}},
	}}
	model.NormalizeForSave([]*model.Node{root}, envs)

	collJSON, _ := json.Marshal([]*model.Node{root})
	envJSON, _ := json.Marshal(envs)
	if err := os.WriteFile(filepath.Join(dir, "collections.json"), collJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "environments.json"), envJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "globals.json"),
		[]byte(`[{"enabled":true,"key":"shared","value":"global"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// run_request 必须与 GUI 一样应用完整作用域链与集合继承（这是 P1-3 的核心验收）。
func TestRunRequestAppliesInheritance(t *testing.T) {
	var gotPath, gotToken, gotGroup string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotToken, gotGroup = r.URL.Path, r.Header.Get("X-Token"), r.Header.Get("X-From-Group")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	dir := writeInheritWorkspace(t, srv.URL)
	input := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"run_request","arguments":` +
		`{"workspace":` + strconv.Quote(dir) + `,"requestId":"r1"}}}`
	var out strings.Builder
	if err := (&Server{}).Serve(strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve 失败: %v", err)
	}

	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out.String())), &rpc); err != nil {
		t.Fatalf("JSON-RPC 解析失败: %v\n%s", err, out.String())
	}
	if rpc.Result.IsError || len(rpc.Result.Content) == 0 {
		t.Fatalf("run_request 不应报错: %s", out.String())
	}
	var payload struct {
		Status     int      `json:"status"`
		Body       string   `json:"body"`
		ScriptLogs []string `json:"scriptLogs"`
		Tests      []struct {
			Name   string `json:"name"`
			Passed bool   `json:"passed"`
		} `json:"tests"`
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &payload); err != nil {
		t.Fatalf("工具结果解析失败: %v\n%s", err, rpc.Result.Content[0].Text)
	}

	if payload.Status != http.StatusOK || payload.Body == "" {
		t.Errorf("原有 status/body 字段应保持: %+v", payload)
	}
	if gotPath != "/pre" {
		t.Errorf("前置脚本应覆盖环境变量（suffix=pre），path=%q", gotPath)
	}
	if gotToken != "collection" {
		t.Errorf("集合变量应覆盖全局变量，X-Token=%q", gotToken)
	}
	if gotGroup != "yes" {
		t.Errorf("父集合公共请求头未生效，X-From-Group=%q", gotGroup)
	}
	if len(payload.Tests) != 1 || !payload.Tests[0].Passed || payload.Tests[0].Name != "status ok" {
		t.Errorf("后置脚本断言未收集: %+v", payload.Tests)
	}
	if !strings.Contains(strings.Join(payload.ScriptLogs, "\n"), "console: GROUP_PRE") {
		t.Errorf("前置脚本日志未返回: %v", payload.ScriptLogs)
	}
}
