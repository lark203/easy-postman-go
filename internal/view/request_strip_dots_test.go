package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 请求头 / 请求体页签有数据时显示小绿点，无数据或空白时不显示。
func TestRequestTabDotsForHeadersAndBody(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tab := app.Cur()

	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("绿点:请求头"); ok {
		t.Error("无请求头时不应显示绿点")
	}
	if _, ok := tt.Find("绿点:请求体"); ok {
		t.Error("无请求体时不应显示绿点")
	}

	tab.Headers = []model.KV{{Enabled: true, Key: "X-A", Value: "1"}}
	tab.Body = `{"a":1}`
	tt2 := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt2.Find("绿点:请求头"); !ok {
		t.Error("请求头有数据应显示绿点")
	}
	if _, ok := tt2.Find("绿点:请求体"); !ok {
		t.Error("请求体有数据应显示绿点")
	}

	// 禁用行、空白键、空白 body 都不算数据。
	tab.Headers = []model.KV{{Enabled: false, Key: "X-A", Value: "1"}, {Enabled: true, Key: "  "}}
	tab.Body = "   "
	tt3 := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt3.Find("绿点:请求头"); ok {
		t.Error("禁用行/空键不应算请求头有数据")
	}
	if _, ok := tt3.Find("绿点:请求体"); ok {
		t.Error("空白请求体不应显示绿点")
	}
}
