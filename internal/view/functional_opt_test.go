package view

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 1) 勾选集合时，其下所有请求的复选框都应处于勾选状态（可见的三态）。
func TestFuncPickGroupShowsChildrenChecked(t *testing.T) {
	app := funcTestWS(t)
	g := app.ws.Collections[0]
	app.funcPickSel[nodeKey(g)] = true
	app.funcPickOpen = true

	// 展开后，集合 key 与全部后代请求 key 都应为勾选状态。
	ids := app.funcPickEffective()
	for _, id := range []string{nodeKey(g), "r1", "r2"} {
		if !ids[id] {
			t.Errorf("勾选集合后 %q 应处于勾选状态, effective=%v", id, ids)
		}
	}
	// 另一个集合不应被牵连。
	if ids[nodeKey(app.ws.Collections[1])] || ids["r3"] {
		t.Errorf("未勾选的集合二不应被选中, effective=%v", ids)
	}
}

// 2) 批量执行要共享 Cookie 与脚本变量：登录返回的 cookie/token 应被后续请求带上。
func TestFuncBatchSharesCookieAndToken(t *testing.T) {
	var gotCookie, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "cookie-123", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"token":"token-abc"}`)
		case "/me":
			if c, err := r.Cookie("sid"); err == nil {
				gotCookie = c.Value
			}
			gotToken = r.Header.Get("X-Token")
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	defer srv.Close()

	app := funcTestWS(t)
	app.ws.Collections[0].Children[0].Data.URL = srv.URL + "/login"
	app.ws.Collections[0].Children[1].Data.URL = srv.URL + "/me"
	app.ws.Collections[0].Children[0].Data.Postscript = `pm.environment.set("token", pm.response.json().token); pm.test("login ok", function(){ pm.expect(pm.response.code).to.equal(200); });`
	app.ws.Collections[0].Children[1].Data.Headers = []model.KV{{Enabled: true, Key: "X-Token", Value: "{{token}}"}}
	app.funcRows = []funcRow{{ID: "r1", Selected: true}, {ID: "r2", Selected: true}}

	app.runFunctional()
	if app.funcDone == nil {
		t.Fatal("功能测试未启动")
	}
	select {
	case <-app.funcDone:
	case <-time.After(3 * time.Second):
		t.Fatal("等待功能测试完成超时")
	}
	if gotCookie != "cookie-123" {
		t.Errorf("第二个请求应带上登录写入的 cookie, 得到 %q", gotCookie)
	}
	if gotToken != "token-abc" {
		t.Errorf("第二个请求应带上脚本注入的 token, 得到 %q", gotToken)
	}
	// 结果详情要记录请求头/响应体，供「请求/响应」页签展示。
	if len(app.funcHistory.Iterations) == 0 || len(app.funcHistory.Iterations[0].Results) != 2 {
		t.Fatalf("应记录 2 条执行详情, 得到 %+v", app.funcHistory)
	}
	first := app.funcHistory.Iterations[0].Results[0]
	if len(first.Tests) == 0 || !first.Tests[0].Passed {
		t.Errorf("登录的断言应记录为通过: %+v", first.Tests)
	}
	if !strings.Contains(string(first.RespBody), "token-abc") {
		t.Errorf("响应详情应保存响应体, 得到 %q", first.RespBody)
	}
}

// 3) 双击/回车请求配置表的行，应跳转到集合菜单里对应请求标签。
func TestFuncConfigRowOpensRequest(t *testing.T) {
	app := funcTestWS(t)
	app.funcRows = []funcRow{{ID: "r2", Selected: true}}
	app.page = PageFunctional
	app.funcSelRow = 0

	app.openFuncRow(app.funcSelRow)
	if app.page != PageCollections {
		t.Errorf("双击后应切到集合页, 得到 %v", app.page)
	}
	if cur := app.Cur(); cur == nil || cur.Req == nil || cur.Req.ID != "r2" {
		t.Errorf("双击后应打开 r2 标签, 当前=%+v", cur)
	}
}

// 4) 执行结果页：根节点显示统计卡与汇总表，迭代节点显示迭代详情，请求节点显示五个页签。
func TestFuncResultsOverviewAndDetails(t *testing.T) {
	app := funcTestWS(t)
	now := time.Now()
	app.funcHistory = &funcRunHistory{
		Start: now.Add(-33 * time.Millisecond), End: now,
		Iterations: []funcIteration{{
			Index: 0, Start: now.Add(-33 * time.Millisecond), End: now,
			Results: []funcRequestResult{{
				ID: "r1", Name: "登录", Method: "POST", URL: "http://api.test/login",
				Status: 200, Cost: 12 * time.Millisecond, Assertion: funcAssertPass,
				Tests: []funcAssertion{{Name: "login ok", Passed: true}},
			}},
		}},
	}
	app.funcResults = []HistoryEntry{{Time: now, Method: "POST", URL: "http://api.test/login", Status: 200, Duration: 12 * time.Millisecond}}
	app.funcTab = 1
	app.page = PageFunctional

	// 概览：统计卡 + 汇总表。
	app.funcResultSel = "root"
	tt := ui.NewTester(app.View, 1200, 720)
	for _, want := range []string{"执行概览", "总迭代次数", "总请求数量", "成功率", "100.0%", "平均耗时"} {
		if !tt.HasText(want) {
			t.Errorf("概览应显示 %q, texts=%q", want, tt.Texts())
		}
	}

	// 迭代详情。
	app.funcResultSel = "iter:0"
	tt = ui.NewTester(app.View, 1200, 720)
	if !tt.HasText("迭代详情") || !tt.HasText("第 1 轮") {
		t.Errorf("迭代详情应显示轮次信息, texts=%q", tt.Texts())
	}

	// 请求详情五个页签。
	app.funcResultSel = "req:0:0"
	tt = ui.NewTester(app.View, 1200, 720)
	for _, want := range []string{"请求", "响应", "时间线", "事件", "测试结果"} {
		if !tt.HasText(want) {
			t.Errorf("请求详情应显示页签 %q, texts=%q", want, tt.Texts())
		}
	}
	app.funcDetailTab = 4
	tt = ui.NewTester(app.View, 1200, 720)
	if !tt.HasText("login ok") {
		t.Errorf("测试结果页签应显示断言名称, texts=%q", tt.Texts())
	}
}

// 5) 请求详情展示实际发送的头与体。
func TestFuncResultRequestTabShowsHeadersAndBody(t *testing.T) {
	app := funcTestWS(t)
	app.funcHistory = &funcRunHistory{
		Start: time.Now(), End: time.Now(),
		Iterations: []funcIteration{{
			Index: 0, Results: []funcRequestResult{{
				ID: "r1", Name: "登录", Method: "POST", URL: "http://api.test/login", Status: 200,
				ReqHeaders: map[string]string{"Content-Type": "application/json", "X-Token": "token-abc"},
				ReqBody:    `{"user":"admin"}`,
				RespBody:   `{"ok":true}`,
			}},
		}},
	}
	app.funcResults = []HistoryEntry{{}}
	app.funcTab = 1
	app.funcResultSel = "req:0:0"
	app.funcDetailTab = 0
	app.page = PageFunctional
	tt := ui.NewTester(app.View, 1200, 720)
	for _, want := range []string{"Content-Type", "application/json", "X-Token", "token-abc", `{"user":"admin"}`} {
		if !tt.HasText(want) {
			t.Errorf("请求详情应展示 %q, texts=%q", want, tt.Texts())
		}
	}
	app.funcDetailTab = 1
	tt = ui.NewTester(app.View, 1200, 720)
	// 响应体是 JSON 时会格式化展示，逐行核对内容而非紧凑原文。
	if !tt.HasText(`"ok": true`) || !tt.HasText("Body") {
		t.Errorf("响应详情应展示格式化后的响应体, texts=%q", tt.Texts())
	}
}
