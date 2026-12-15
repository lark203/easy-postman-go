package view

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

var logTimeRE = regexp.MustCompile(`^\d{2}:\d{2}:\d{2} `)

// 网络日志行首要有时间戳、URL 是变量替换后的地址；历史记录同样存替换后的 URL。
func TestNetworkLogAndHistoryHaveTimeAndResolvedURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	app := New(tempWS(t))
	app.ws.Environments = []model.Environment{{
		ID: "e1", Name: "E", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "base", Value: srv.URL}},
	}}
	app.envName = "E"
	app.ws.Collections = []*model.Node{{
		Type: "group", ID: "g1", Name: "集合",
		Children: []*model.Node{{
			Type: "request",
			Data: &model.Request{ID: "r1", Name: "请求", Method: "GET", URL: "{{base}}/ping"},
		}},
	}}
	app.OpenRequest(app.ws.Collections[0].Children[0].Data)

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	waitSendDone(t, app)

	tab := app.Cur()
	if len(tab.Log) == 0 {
		t.Fatal("网络日志为空")
	}
	line := tab.Log[len(tab.Log)-1]
	if !logTimeRE.MatchString(line) {
		t.Errorf("网络日志行首缺少时间戳: %q", line)
	}
	if strings.Contains(line, "{{") {
		t.Errorf("网络日志 URL 仍是变量模板: %q", line)
	}
	if !strings.Contains(line, srv.URL+"/ping") {
		t.Errorf("网络日志未显示替换后的 URL: %q", line)
	}

	if len(app.history) == 0 {
		t.Fatal("历史记录为空")
	}
	h := app.history[len(app.history)-1]
	if h.URL != srv.URL+"/ping" {
		t.Errorf("历史 URL 应为替换后的地址，实际 %q", h.URL)
	}
}
