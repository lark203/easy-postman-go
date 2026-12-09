package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestServeHandshakeAndTools(t *testing.T) {
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_requests","arguments":{"workspace":"../../testdata/demo-workspace"}}}`,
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
