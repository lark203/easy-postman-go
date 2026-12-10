package importer

import (
	"strings"
	"testing"
)

const sampleHAR = `{
  "log": {
    "version": "1.2",
    "creator": {"name": "Chrome", "version": "1"},
    "entries": [
      {
        "request": {
          "method": "GET",
          "url": "https://api.example.com/users?page=1",
          "headers": [
            {"name": "Accept", "value": "application/json"},
            {"name": ":method", "value": "GET"}
          ],
          "queryString": [{"name": "page", "value": "1"}]
        }
      },
      {
        "request": {
          "method": "POST",
          "url": "https://api.example.com/users",
          "headers": [{"name": "Content-Type", "value": "application/json"}],
          "postData": {"mimeType": "application/json", "text": "{\"name\":\"张三\"}"}
        }
      },
      {
        "request": {
          "method": "POST",
          "url": "https://cdn.example.com/form",
          "postData": {
            "mimeType": "application/x-www-form-urlencoded; charset=UTF-8",
            "params": [{"name": "a", "value": "1"}, {"name": "b", "value": "2"}]
          }
        }
      },
      {
        "request": {
          "method": "POST",
          "url": "https://api.example.com/up",
          "postData": {
            "mimeType": "multipart/form-data",
            "params": [
              {"name": "name", "value": "wangss"},
              {"name": "file", "value": "", "fileName": "/tmp/a.png", "contentType": "image/png"}
            ]
          }
        }
      },
      {
        "request": {"method": "GET", "url": "data:image/png;base64,AAAA"}
      },
      {
        "request": {"method": "GET", "url": "::::"}
      }
    ]
  }
}`

func TestParseHAR(t *testing.T) {
	root, warns, err := ParseHAR([]byte(sampleHAR))
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != "HAR 导入" || len(root.Children) != 2 {
		t.Fatalf("按 host 分组不对: %+v", root)
	}
	joined := strings.Join(warns, "|")
	if !strings.Contains(joined, "非 HTTP") || !strings.Contains(joined, "URL 无效") {
		t.Errorf("跳过条目应记 warning: %v", warns)
	}

	var api, cdn = root.Children[0], root.Children[1]
	if api.Name != "api.example.com" || cdn.Name != "cdn.example.com" {
		t.Errorf("分组名不对: %q / %q", api.Name, cdn.Name)
	}
	if len(api.Children) != 3 || len(cdn.Children) != 1 {
		t.Fatalf("分组下的请求数不对: api=%d cdn=%d", len(api.Children), len(cdn.Children))
	}

	get := api.Children[0].Data
	if get.Method != "GET" || get.URL != "https://api.example.com/users?page=1" {
		t.Errorf("GET 请求不对: %+v", get)
	}
	if len(get.Params) != 1 || get.Params[0].Key != "page" {
		t.Errorf("queryString 未转成 paramsList: %+v", get.Params)
	}
	if len(get.Headers) != 1 || get.Headers[0].Key != "Accept" {
		t.Errorf("伪头部应被跳过: %+v", get.Headers)
	}

	post := api.Children[1].Data
	if post.BodyType != "raw" || post.Body != `{"name":"张三"}` {
		t.Errorf("JSON postData 不对: %+v", post)
	}

	upload := api.Children[2].Data
	if upload.BodyType != "form-data" || len(upload.FormData) != 2 {
		t.Fatalf("multipart 不对: %+v", upload)
	}
	if upload.FormData[1].Type != "File" || upload.FormData[1].Value != "/tmp/a.png" {
		t.Errorf("文件字段不对: %+v", upload.FormData[1])
	}

	form := cdn.Children[0].Data
	if form.BodyType != "x-www-form-urlencoded" || len(form.Urlencoded) != 2 {
		t.Errorf("urlencoded postData 不对: %+v", form)
	}
}

// mimeType 是 urlencoded 但只给了 text 时，按 k=v&... 拆开。
func TestParseHARURLEncodedText(t *testing.T) {
	raw := `{"log":{"entries":[{"request":{"method":"POST","url":"https://x/f",
	  "postData":{"mimeType":"application/x-www-form-urlencoded","text":"a=1&b=hello%20world"}}}]}}`
	root, _, err := ParseHAR([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	d := root.Children[0].Children[0].Data
	if d.BodyType != "x-www-form-urlencoded" || len(d.Urlencoded) != 2 ||
		d.Urlencoded[1].Value != "hello world" {
		t.Errorf("text 表单解析不对: %+v", d)
	}
}

// 没有 mimeType / params、只有 text 时按 raw。
func TestParseHARRawText(t *testing.T) {
	raw := `{"log":{"entries":[{"request":{"method":"PUT","url":"https://x/u",
	  "postData":{"text":"plain body"}}}]}}`
	root, _, err := ParseHAR([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	d := root.Children[0].Children[0].Data
	if d.BodyType != "raw" || d.Body != "plain body" || d.Method != "PUT" {
		t.Errorf("raw text 解析不对: %+v", d)
	}
}

func TestParseHARErrors(t *testing.T) {
	if _, _, err := ParseHAR([]byte(`{"log":{"entries":[]}}`)); err == nil {
		t.Error("空 entries 应报错")
	}
	if _, _, err := ParseHAR([]byte(`not json`)); err == nil {
		t.Error("非法 JSON 应报错")
	}
	if _, _, err := ParseHAR([]byte(`{"log":{"entries":[{"request":{"method":"GET","url":"data:image/png;base64,AA"}}]}}`)); err == nil {
		t.Error("全是无效条目应报错")
	}
}

func TestParseDetectsHAR(t *testing.T) {
	res, err := Parse([]byte(sampleHAR))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Collections) != 1 || res.Collections[0].Name != "HAR 导入" {
		t.Fatalf("HAR 未被自动识别: %+v", res.Collections)
	}
	if len(res.Warnings) == 0 {
		t.Error("跳过的条目应带出 warnings")
	}
}
