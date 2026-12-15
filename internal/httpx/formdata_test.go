package httpx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

// 历史导入的 form-data 请求自带 Content-Type: multipart/form-data（没有 boundary）：
// 发送时必须改用带 boundary 的 Content-Type，否则服务端解析不出字段。
func TestSendFormDataOverridesStaleMultipartContentType(t *testing.T) {
	var gotCT string
	var fields []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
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
			fields = append(fields, p.FormName()+"="+string(b))
		}
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "POST", URL: srv.URL + "/insert", BodyType: "form-data",
		Headers: []model.KV{{Enabled: true, Key: "Content-Type", Value: "multipart/form-data"}},
		FormData: []model.KV{
			{Enabled: true, Key: "name", Value: "wangss", Type: "Text"},
			{Enabled: true, Key: "age", Value: "{{age}}"},
		},
	}
	res, err := Send(context.Background(), req, map[string]string{"age": "17"}, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusOK {
		t.Fatalf("服务端解析 multipart 失败: status=%d body=%s", res.Status, string(res.Body))
	}
	if !strings.Contains(gotCT, "boundary=") {
		t.Errorf("Content-Type 缺少 boundary: %q", gotCT)
	}
	if len(fields) != 2 || fields[0] != "name=wangss" || fields[1] != "age=17" {
		t.Errorf("form-data 字段未正确送达: %v", fields)
	}
}

type partInfo struct {
	Name, FileName, ContentType, Data string
}

// form-data 的 File 行要真正读取文件上传（支持同名多文件、文本字段混排、变量替换路径）。
func TestSendFormDataUploadsFiles(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "发票.txt")
	if err := os.WriteFile(f1, []byte("hello-file"), 0o644); err != nil {
		t.Fatal(err)
	}
	f2 := filepath.Join(dir, "b.bin")
	if err := os.WriteFile(f2, []byte{0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatal(err)
	}

	var gotCT string
	var parts []partInfo
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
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
			parts = append(parts, partInfo{
				Name: p.FormName(), FileName: p.FileName(),
				ContentType: p.Header.Get("Content-Type"), Data: string(b),
			})
		}
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "POST", URL: srv.URL + "/upload", BodyType: "form-data",
		Headers: []model.KV{{Enabled: true, Key: "Content-Type", Value: "multipart/form-data"}},
		FormData: []model.KV{
			{Enabled: true, Key: "name", Value: "wangss", Type: "Text"},
			{Enabled: true, Key: "files", Value: "{{p1}}", Type: "File"},
			{Enabled: true, Key: "files", Value: f2, Type: "File"},
			{Enabled: false, Key: "skip", Value: f2, Type: "File"},
		},
	}
	res, err := Send(context.Background(), req, map[string]string{"p1": f1}, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusOK {
		t.Fatalf("上传失败: status=%d body=%s", res.Status, string(res.Body))
	}
	if !strings.Contains(gotCT, "boundary=") {
		t.Errorf("Content-Type 缺少 boundary: %q", gotCT)
	}
	if len(parts) != 3 {
		t.Fatalf("应收到 3 个 part（1 文本 + 2 文件）: %+v", parts)
	}
	if parts[0].Name != "name" || parts[0].Data != "wangss" {
		t.Errorf("文本字段不对: %+v", parts[0])
	}
	if parts[1].Name != "files" || parts[1].FileName != "发票.txt" || parts[1].Data != "hello-file" {
		t.Errorf("第一个文件不对: %+v", parts[1])
	}
	if !strings.Contains(parts[1].ContentType, "text/plain") {
		t.Errorf("文本文件 Content-Type 应识别为 text/plain: %q", parts[1].ContentType)
	}
	if parts[2].Name != "files" || parts[2].FileName != "b.bin" || parts[2].Data != "\x01\x02\x03" {
		t.Errorf("第二个文件不对: %+v", parts[2])
	}
}

// 文件不存在时发送要报错，而不是静默丢字段。
func TestSendFormDataMissingFileErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	req := &model.Request{
		Method: "POST", URL: srv.URL, BodyType: "form-data",
		FormData: []model.KV{{Enabled: true, Key: "file", Value: filepath.Join(t.TempDir(), "nope.pdf"), Type: "File"}},
	}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second}); err == nil {
		t.Fatal("文件不存在时应返回错误")
	} else if !strings.Contains(err.Error(), "上传文件") {
		t.Errorf("错误信息应指出上传文件问题: %v", err)
	}
}

// binary 请求体读取指定文件作为原始字节发送，并识别 Content-Type。
func TestSendBinaryBody(t *testing.T) {
	p := filepath.Join(t.TempDir(), "payload.json")
	content := `{"binary":true}`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotBody, gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "POST", URL: srv.URL + "/bin", BodyType: "binary",
		Body: "{{file}}",
	}
	res, err := Send(context.Background(), req, map[string]string{"file": p}, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusOK {
		t.Fatalf("status=%d", res.Status)
	}
	if gotBody != content {
		t.Errorf("binary body 不对: %q", gotBody)
	}
	if !strings.Contains(gotCT, "application/json") {
		t.Errorf("binary Content-Type 应按扩展名识别为 JSON: %q", gotCT)
	}
}
