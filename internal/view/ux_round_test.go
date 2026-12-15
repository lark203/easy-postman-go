package view

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 1. 请求区「保存」只保存当前激活标签，其他标签的未保存改动保持不变。
func TestSaveButtonSavesOnlyCurrentTab(t *testing.T) {
	app := New(tempWS(t))
	r1 := &model.Request{ID: "r1", Name: "请求一", Method: "POST", URL: "https://x.test/1", BodyType: "raw", BodyLang: "JSON", Body: `{"n":1}`}
	r2 := &model.Request{ID: "r2", Name: "请求二", Method: "POST", URL: "https://x.test/2", BodyType: "raw", BodyLang: "JSON", Body: `{"n":2}`}
	app.ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合", Children: []*model.Node{
		{Type: "request", Data: r1}, {Type: "request", Data: r2},
	}}}
	app.open["g1"] = true
	app.page = PageCollections
	app.OpenRequest(r1)
	app.OpenRequest(r2)
	tab1, tab2 := app.tabs[0], app.tabs[1]
	tab1.Body = `{"n":100}`
	tab2.Body = `{"n":200}`

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if tab2.Dirty() {
		t.Error("当前标签保存后不应再显示未保存")
	}
	if !tab1.Dirty() {
		t.Error("非当前标签的未保存改动不应被保存")
	}

	ws, err := workspace.Open(app.ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got1, got2 := ws.FindRequest("r1"), ws.FindRequest("r2")
	if got2 == nil || got2.Body != `{"n":200}` {
		t.Errorf("当前标签未持久化: %+v", got2)
	}
	if got1 == nil || got1.Body != `{"n":1}` {
		t.Errorf("非当前标签被一起保存了: %+v", got1)
	}
}

// 2. form-data 表格列宽：类型列不被值列覆盖，删除按钮不被右侧裁切。
func TestFormDataTableColumnsLayout(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Tab = 4
	tab.BodyType = "form-data"
	tab.FormData = []model.KV{
		{Enabled: true, Key: "name", Value: "wangss", Type: "Text"},
		{Enabled: true, Key: "file", Value: "C:/tmp/a.pdf", Type: "File"},
	}
	tt := ui.NewTester(app.View, 1200, 900)

	table, ok := tt.Find("表单字段表")
	if !ok {
		t.Fatalf("找不到表单字段表, texts=%q", tt.Texts())
	}
	typ, ok := tt.Find("表单类型:0")
	if !ok {
		t.Fatalf("找不到类型列控件, texts=%q", tt.Texts())
	}
	val, ok := tt.Find("表单值:0")
	if !ok {
		t.Fatalf("找不到值列控件, texts=%q", tt.Texts())
	}
	if typ.X+typ.W > val.X+0.5 {
		t.Errorf("类型列被值列覆盖: type={X:%.1f W:%.1f} value={X:%.1f}", typ.X, typ.W, val.X)
	}
	// 类型下拉实际宽度不能被 mygo Select 默认 140 最小宽度撑爆（否则右箭头被裁切）。
	if typ.W < 88 {
		t.Errorf("类型列控件过窄或被裁切: %.1f", typ.W)
	}
	if typ.W > 110 {
		t.Errorf("类型下拉过宽超出列宽: %.1f", typ.W)
	}
	del, ok := tt.Find("删除该行")
	if !ok {
		t.Fatalf("找不到删除按钮, texts=%q", tt.Texts())
	}
	if del.X+del.W > table.X+table.W-2 {
		t.Errorf("删除按钮被右侧裁切: btn={X:%.1f W:%.1f} table={X:%.1f W:%.1f}",
			del.X, del.W, table.X, table.W)
	}
	if val.W < 120 {
		t.Errorf("值列过窄: %.1f", val.W)
	}
	// File 行的「选择…」按钮也要完整落在值列内。
	pick, ok := tt.Find("选择表单文件:1")
	if !ok {
		t.Fatalf("找不到文件选择按钮, texts=%q", tt.Texts())
	}
	if pick.X+pick.W > table.X+table.W-2 {
		t.Errorf("文件选择按钮超出表格: pick={X:%.1f W:%.1f} table={X:%.1f W:%.1f}",
			pick.X, pick.W, table.X, table.W)
	}
}

// 3. 响应体语言根据返回的 Content-Type / 内容自动判断。
func TestResponseLanguageAutoDetected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<root><a/></root>`))
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>hi</body></html>`))
		case "/text":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(`hello world`))
		case "/plainjson":
			// 文本类型但内容是 JSON：按 JSON 展示
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(`{"plain":1}`))
		}
	}))
	defer srv.Close()

	cases := []struct{ path, want string }{
		{"/json", "JSON"},
		{"/xml", "XML"},
		{"/html", "HTML"},
		{"/text", "Text"},
		{"/plainjson", "JSON"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.path, func(t *testing.T) {
			app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: srv.URL + c.path})
			tab := app.Cur()
			app.send(tab)
			waitSendDone(t, app)
			if tab.RespErr != "" {
				t.Fatalf("发送失败: %s", tab.RespErr)
			}
			if !strings.EqualFold(tab.RespLang, c.want) {
				t.Errorf("响应语言自动识别错误: got=%q want=%q", tab.RespLang, c.want)
			}
		})
	}
}

// 4. 文档页是 Markdown 文档：默认预览显示渲染结果，可切换分屏/编辑。
func TestDocPaneMarkdownPreviewAndModes(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Tab = 0
	tab.Doc = "# 接口说明\n\n- 支持 **加粗**\n\n| 参数 | 说明 |\n| --- | --- |\n| id | 编号 |"
	tt := ui.NewTester(app.View, 1000, 640)

	// 默认预览模式：只显示渲染结果，不显示 Markdown 源码编辑区。
	if _, ok := tt.Find("文档编辑器"); ok {
		t.Error("默认应为预览模式，不应显示编辑区")
	}
	if _, ok := tt.Find("文档预览"); !ok {
		t.Fatalf("默认预览模式缺少预览区, texts=%q", tt.Texts())
	}
	if !tt.HasText("接口说明") || !tt.HasText("编号") {
		t.Errorf("Markdown 预览未渲染标题/表格内容, texts=%q", tt.Texts())
	}
	for _, s := range tt.Texts() {
		if s == "# 接口说明" {
			t.Errorf("预览区不应显示 Markdown 源码标记: %q", s)
		}
	}

	// 切到分屏：编辑区与预览区同时显示。
	if err := tt.Click("分屏"); err != nil {
		t.Fatalf("切到分屏失败: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("文档编辑器"); !ok {
		t.Error("分屏模式缺少编辑区")
	}
	if _, ok := tt.Find("文档预览"); !ok {
		t.Error("分屏模式缺少预览区")
	}

	// 切到编辑：只显示编辑区。
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("切到编辑失败: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("文档编辑器"); !ok {
		t.Error("编辑模式应显示编辑区")
	}
	if _, ok := tt.Find("文档预览"); ok {
		t.Error("编辑模式不应显示预览区")
	}

	// 切回预览：隐藏编辑区。
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("切回预览失败: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("文档编辑器"); ok {
		t.Error("预览模式不应显示编辑区")
	}
	if _, ok := tt.Find("文档预览"); !ok {
		t.Error("预览模式应显示预览区")
	}
}
