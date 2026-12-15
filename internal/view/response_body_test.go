package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// 合法 JSON 且语言为 JSON 时显示应缩进美化；非 JSON 或切到 Text 不格式化。
func TestResponseBodyJSONAutoFormat(t *testing.T) {
	app := New(tempWS(t))
	tab := &OpenTab{
		Resp:     &httpx.Result{Status: 200, Body: []byte(`{"b":1,"a":[1,2]}`)},
		RespLang: "JSON",
	}
	got := app.responseBodyText(tab)
	if !strings.Contains(got, "\n  \"b\": 1") || !strings.Contains(got, "\n  \"a\": [") {
		t.Errorf("JSON 未被格式化: %q", got)
	}

	plain := &OpenTab{Resp: &httpx.Result{Body: []byte(`not json`)}, RespLang: "JSON"}
	if app.responseBodyText(plain) != "not json" {
		t.Errorf("非 JSON 不应格式化: %q", app.responseBodyText(plain))
	}

	textLang := &OpenTab{Resp: &httpx.Result{Body: []byte(`{"b":1}`)}, RespLang: "Text"}
	if app.responseBodyText(textLang) != `{"b":1}` {
		t.Errorf("切到 Text 后不应格式化: %q", app.responseBodyText(textLang))
	}
}

// 界面渲染链路：RespState 里拿到的文本应为格式化后的 JSON。
func TestResponseBodyFormatsInUI(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Resp = &httpx.Result{Status: 200, Body: []byte(`{"x":1,"y":2}`)}
	tab.RespLang = "JSON"
	tab.invalidateResponseEditor()

	tt := ui.NewTester(app.View, 1000, 640)
	_ = tt
	if tab.RespState == nil {
		t.Fatal("响应编辑器未初始化")
	}
	if text := tab.RespState.Buffer.String(); !strings.Contains(text, "\n  \"x\": 1") {
		t.Errorf("响应体显示未格式化: %q", text)
	}
}
