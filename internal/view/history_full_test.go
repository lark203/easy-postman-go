package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
)

// 历史记录保存完整请求（含请求体/类型/语言/头）与响应（头/体）。
func TestHistoryRecordsFullRequestAndResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Resp", "1")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"pong":true}`))
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{
		ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a",
		BodyType: "raw", BodyLang: "JSON", Body: `{"ping":1}`,
		Headers: []model.KV{{Enabled: true, Key: "X-Req", Value: "1"}},
	})
	tab := app.Cur()
	tab.URL = srv.URL + "/full"
	app.send(tab)
	waitSendDone(t, app)

	if len(app.history) == 0 {
		t.Fatal("没有历史记录")
	}
	e := app.history[0]
	if e.Request == nil {
		t.Fatal("历史未记录完整请求")
	}
	if e.Request.BodyType != "raw" || e.Request.BodyLang != "JSON" || e.Request.Body != `{"ping":1}` {
		t.Errorf("请求体记录不完整: %+v", e.Request)
	}
	if len(e.Request.Headers) == 0 || e.Request.Headers[0].Key != "X-Req" {
		t.Errorf("请求头未记录: %+v", e.Request.Headers)
	}
	if e.Response == nil {
		t.Fatal("历史未记录响应")
	}
	if e.Response.Status != 200 || !strings.Contains(e.Response.Body, "pong") {
		t.Errorf("响应记录不完整: %+v", e.Response)
	}
	if e.Response.Headers["X-Resp"] == nil {
		t.Errorf("响应头未记录: %+v", e.Response.Headers)
	}
}

// 重放把历史里的完整请求数据全部回填到新标签。
func TestReplayRestoresFullRequest(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	app.recordHistory(time.Now(), &model.Request{
		ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a",
		BodyType: "raw", BodyLang: "XML", Body: "<a>1</a>",
		Headers:  []model.KV{{Enabled: true, Key: "X-Req", Value: "1"}},
		Params:   []model.KV{{Enabled: true, Key: "q", Value: "go"}},
		AuthType: "Bearer Token", AuthToken: "tok",
	}, "https://x.test/a", nil, 200, time.Millisecond, 10, "", "")
	app.replayHistory(app.history[0])

	if len(app.tabs) != 2 {
		t.Fatalf("重放未打开新标签: %d", len(app.tabs))
	}
	tab := app.Cur()
	if tab.Body != "<a>1</a>" || tab.BodyType != "raw" || tab.BodyLang != "XML" {
		t.Errorf("重放未回填请求体: type=%q lang=%q body=%q", tab.BodyType, tab.BodyLang, tab.Body)
	}
	if len(tab.Headers) == 0 || tab.Headers[0].Key != "X-Req" {
		t.Errorf("重放未回填请求头: %+v", tab.Headers)
	}
	if len(tab.Params) == 0 || tab.Params[0].Value != "go" {
		t.Errorf("重放未回填查询参数: %+v", tab.Params)
	}
	if tab.AuthToken != "tok" {
		t.Errorf("重放未回填认证: %+v", tab.AuthToken)
	}
}

// 重放标签点保存后入集合，可被重开且二次保存不重复。
func TestReplayRequestSavesToCollection(t *testing.T) {
	app := New(tempWS(t))
	app.ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合"}}
	app.recordHistory(time.Now(), &model.Request{
		ID: "r0", Name: "r0", Method: "POST", URL: "https://x.test/a",
		BodyType: "raw", BodyLang: "JSON", Body: `{"a":1}`,
	}, "https://x.test/a", nil, 200, time.Millisecond, 10, "", "")
	app.replayHistory(app.history[0])
	tab := app.Cur()
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(tab.Req.ID, "replay-") {
		t.Errorf("保存后 ID 仍是临时重放 ID: %q", tab.Req.ID)
	}
	if app.ws.FindRequest(tab.Req.ID) == nil {
		t.Fatalf("重放请求未保存到集合: %q", tab.Req.ID)
	}
	ws := reopenWS(t, app)
	r := ws.FindRequest(tab.Req.ID)
	if r == nil || r.Body != `{"a":1}` {
		t.Errorf("重放请求重开后丢失: %+v", r)
	}
	// 再次保存不能重复建节点。
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}
	if len(app.ws.Collections[0].Children) != 1 {
		t.Errorf("二次保存重复入树: %d", len(app.ws.Collections[0].Children))
	}
}

// 请求/响应体超过上限时截断并标记。
func TestHistoryBodyCap(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	big := strings.Repeat("x", history.MaxBodyBytes+1024)
	app.recordHistory(time.Now(), &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a", BodyType: "raw", Body: big},
		"https://x.test/a", nil, 200, time.Millisecond, len(big), "", "")
	e := app.history[0]
	if e.Request == nil || len(e.Request.Body) > history.MaxBodyBytes || !e.ReqTruncated {
		t.Errorf("请求体未按上限截断: len=%v truncated=%v", len(e.Request.Body), e.ReqTruncated)
	}
}
