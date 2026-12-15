package view

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// form-data / urlencoded 页签都能添加行（此前界面没有入口，只能依赖导入数据）。
func TestBodyPaneAddRowsForFormAndUrlencoded(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Tab = 4
	tab.BodyType = "form-data"
	tab.FormData = nil
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("添加一行"); !ok {
		t.Fatalf("form-data 页签缺少添加一行按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("添加一行"); err != nil {
		t.Fatal(err)
	}
	if len(tab.FormData) != 1 || !tab.FormData[0].Enabled {
		t.Fatalf("添加行未生效: %+v", tab.FormData)
	}
	if tab.FormData[0].Type != "Text" {
		t.Errorf("form-data 新行类型应默认 Text: %q", tab.FormData[0].Type)
	}

	tab.BodyType = "x-www-form-urlencoded"
	tab.Urlencoded = nil
	tt2 := ui.NewTester(app.View, 1000, 640)
	if err := tt2.Click("添加一行"); err != nil {
		t.Fatalf("urlencoded 缺少添加一行: %v", err)
	}
	if len(tab.Urlencoded) != 1 || !tab.Urlencoded[0].Enabled {
		t.Errorf("urlencoded 添加行未生效: %+v", tab.Urlencoded)
	}
}

// form-data 行支持 File 类型并通过文件选择写入路径。
func TestFormDataFilePicker(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(tmp, []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := openBodyFile
	openBodyFile = func(string) (string, error) { return tmp, nil }
	t.Cleanup(func() { openBodyFile = orig })

	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Tab = 4
	tab.BodyType = "form-data"
	tab.FormData = []model.KV{{Enabled: true, Key: "file", Type: "File"}}
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText("类型") {
		t.Errorf("form-data 表格缺少类型列, texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("选择表单文件:0"); !ok {
		t.Fatalf("文件行缺少选择文件按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("选择表单文件:0"); err != nil {
		t.Fatal(err)
	}
	if tab.FormData[0].Value != tmp {
		t.Errorf("选择文件后路径未写入: %q", tab.FormData[0].Value)
	}
}

// binary 请求体：界面提供类型选项与文件选择，选择后写入 Body（文件路径）。
func TestBinaryBodyPaneAndPicker(t *testing.T) {
	found := false
	for _, k := range bodyKinds {
		if k == "binary" {
			found = true
		}
	}
	if !found {
		t.Fatalf("请求体类型缺少 binary: %v", bodyKinds)
	}
	tmp := filepath.Join(t.TempDir(), "payload.bin")
	if err := os.WriteFile(tmp, []byte{1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	orig := openBodyFile
	openBodyFile = func(string) (string, error) { return tmp, nil }
	t.Cleanup(func() { openBodyFile = orig })

	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Tab = 4
	tab.BodyType = "binary"
	tab.Body = ""
	tt := ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("选择请求体文件"); !ok {
		t.Fatalf("binary 缺少选择文件按钮, texts=%q", tt.Texts())
	}
	if err := tt.Click("选择请求体文件"); err != nil {
		t.Fatal(err)
	}
	if tab.Body != tmp {
		t.Errorf("binary 选择文件后 Body 未更新: %q", tab.Body)
	}
}

// 携带显式 multipart/form-data 请求头 + 文件行的 form-data 通过界面发送链路能正常送达。
func TestUISendsFormDataWithFile(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(filePath, []byte("file-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	var field, file, fileData string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mr, err := r.MultipartReader()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			b, _ := io.ReadAll(p)
			if p.FileName() != "" {
				file, fileData = p.FileName(), string(b)
			} else {
				field = string(b)
			}
		}
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: srv.URL + "/up"})
	tab := app.Cur()
	tab.BodyType = "form-data"
	tab.Headers = []model.KV{{Enabled: true, Key: "Content-Type", Value: "multipart/form-data"}}
	tab.FormData = []model.KV{
		{Enabled: true, Key: "name", Value: "wangss", Type: "Text"},
		{Enabled: true, Key: "file", Value: filePath, Type: "File"},
	}
	app.send(tab)
	waitSendDone(t, app)
	if tab.RespErr != "" {
		t.Fatalf("发送失败: %s", tab.RespErr)
	}
	if field != "wangss" || file != "upload.txt" || fileData != "file-body" {
		t.Errorf("服务端收到内容不对: field=%q file=%q data=%q", field, file, fileData)
	}
	if tab.Resp == nil || tab.Resp.Status != http.StatusOK {
		t.Errorf("响应状态异常: %+v", tab.Resp)
	}
}

// 界面切换请求体类型 / 语言时自动维护 Content-Type 头，避免残留旧类型。
func TestSyncContentTypeHeaderOnBodyTypeSwitch(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
	tab := app.Cur()
	tab.Headers = []model.KV{
		{Enabled: true, Key: "X-Keep", Value: "1"},
		{Enabled: true, Key: "Content-Type", Value: "application/json"},
	}
	headerVal := func() string {
		for _, h := range tab.Headers {
			if h.Key == "Content-Type" && h.Enabled {
				return h.Value
			}
		}
		return ""
	}
	tab.BodyType = "raw"
	tab.BodyLang = "XML"
	app.syncContentTypeHeader(tab)
	if got := headerVal(); got != "application/xml" {
		t.Errorf("raw XML Content-Type 应为 application/xml: %q", got)
	}
	tab.BodyType = "form-data"
	app.syncContentTypeHeader(tab)
	if got := headerVal(); got != "multipart/form-data" {
		t.Errorf("form-data Content-Type 不对: %q", got)
	}
	tab.BodyType = "x-www-form-urlencoded"
	app.syncContentTypeHeader(tab)
	if got := headerVal(); got != "application/x-www-form-urlencoded" {
		t.Errorf("urlencoded Content-Type 不对: %q", got)
	}
	tab.BodyType = "binary"
	tab.Body = filepath.Join(t.TempDir(), "a.json")
	app.syncContentTypeHeader(tab)
	if got := headerVal(); got != "application/json" {
		t.Errorf("binary 应按扩展名设为 application/json: %q", got)
	}
	// 不应产生重复 Content-Type，且保留其他请求头。
	n := 0
	keep := false
	for _, h := range tab.Headers {
		if h.Key == "Content-Type" {
			n++
		}
		if h.Key == "X-Keep" {
			keep = true
		}
	}
	if n != 1 || !keep {
		t.Errorf("请求头维护异常: count=%d keep=%v %+v", n, keep, tab.Headers)
	}
	tab.BodyType = "none"
	app.syncContentTypeHeader(tab)
	if got := headerVal(); got != "" {
		t.Errorf("切到 none 应移除 Content-Type: %q", got)
	}
}
