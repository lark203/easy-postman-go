package importer

import (
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

func hasKV(list []model.KV, key, value string) bool {
	for _, kv := range list {
		if kv.Key == key && kv.Value == value && kv.Enabled {
			return true
		}
	}
	return false
}

func hasHeader(r *model.Request, key, value string) bool { return hasKV(r.Headers, key, value) }

// 8 类典型命令 + 边界（引号 / $'...' / 反斜杠 / 续行 / 未知选项）。
func TestParseCurlCases(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want func(*testing.T, *model.Request, []string)
	}{
		{
			name: "GET 带 query",
			cmd:  `curl 'https://example.com/a?b=1&c=2'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "GET" || r.URL != "https://example.com/a?b=1&c=2" || r.BodyType != "none" {
					t.Errorf("GET 解析不对: %+v", r)
				}
			},
		},
		{
			name: "POST JSON",
			cmd:  `curl -X POST -H 'Content-Type: application/json' -d '{"a":1}' 'https://example.com/p'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "POST" || r.BodyType != "raw" || r.Body != `{"a":1}` {
					t.Errorf("POST JSON 解析不对: %+v", r)
				}
				if !hasHeader(r, "Content-Type", "application/json") {
					t.Error("Content-Type 头丢失")
				}
			},
		},
		{
			name: "POST 表单（多个 -d）",
			cmd:  `curl -d 'a=1' -d 'b=2' 'https://example.com/f'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "POST" || r.BodyType != "x-www-form-urlencoded" {
					t.Errorf("表单解析不对: %+v", r)
				}
				if !hasKV(r.Urlencoded, "a", "1") || !hasKV(r.Urlencoded, "b", "2") {
					t.Errorf("表单字段不对: %+v", r.Urlencoded)
				}
			},
		},
		{
			name: "multipart（含文件字段）",
			cmd:  `curl -F 'name=wangss' -F 'file=@/tmp/a.png' 'https://example.com/up'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "POST" || r.BodyType != "form-data" || len(r.FormData) != 2 {
					t.Fatalf("multipart 解析不对: %+v", r)
				}
				if r.FormData[0].Type != "Text" || r.FormData[0].Value != "wangss" {
					t.Errorf("文本字段不对: %+v", r.FormData[0])
				}
				if r.FormData[1].Type != "File" || r.FormData[1].Value != "/tmp/a.png" {
					t.Errorf("文件字段不对: %+v", r.FormData[1])
				}
			},
		},
		{
			name: "Basic 认证",
			cmd:  `curl -u 'user:pass' 'https://example.com'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.AuthType != "Basic Auth" || r.AuthUser != "user" || r.AuthPass != "pass" {
					t.Errorf("Basic 认证不对: %+v", r)
				}
			},
		},
		{
			name: "带代理与未知选项（不静默丢弃）",
			cmd:  `curl -x 'http://proxy:8080' --foo bar -k 'https://example.com'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.URL != "https://example.com" {
					t.Errorf("URL 被多余参数污染: %q", r.URL)
				}
				joined := strings.Join(w, "|")
				if !strings.Contains(joined, "代理") || !strings.Contains(joined, "未知选项") || !strings.Contains(joined, "-k") {
					t.Errorf("warning 没记全: %v", w)
				}
			},
		},
		{
			name: "--data-urlencode（URL 编码值）",
			cmd:  `curl --data-urlencode 'q=hello%20world' --data-urlencode 'n=2' 'https://example.com/s'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.BodyType != "x-www-form-urlencoded" || !hasKV(r.Urlencoded, "q", "hello world") ||
					!hasKV(r.Urlencoded, "n", "2") {
					t.Errorf("urlencode 解析不对: %+v", r)
				}
			},
		},
		{
			name: "多行续行",
			cmd: "curl -X POST \\\n  -H 'X-A: 1' \\\n  -d 'a=1' \\\n  'https://example.com'",
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "POST" || r.URL != "https://example.com" ||
					!hasHeader(r, "X-A", "1") || r.BodyType != "x-www-form-urlencoded" {
					t.Errorf("续行解析不对: %+v", r)
				}
			},
		},
		{
			name: "单引号内的单引号",
			cmd:  `curl -H 'X-Note: it'\''s ok' 'https://example.com'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if !hasHeader(r, "X-Note", "it's ok") {
					t.Errorf("单引号转义不对: %+v", r.Headers)
				}
			},
		},
		{
			name: "$'...' ANSI-C 引号",
			cmd:  `curl --data-raw $'line1\nline2' 'https://example.com'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.BodyType != "raw" || r.Body != "line1\nline2" {
					t.Errorf("ANSI-C 引号解析不对: %q", r.Body)
				}
			},
		},
		{
			name: "反斜杠转义空格",
			cmd:  `curl https://example.com/a\ b`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.URL != "https://example.com/a b" {
					t.Errorf("URL = %q", r.URL)
				}
			},
		},
		{
			name: "--url 与 -X",
			cmd:  `curl --url 'https://example.com/u' -X PUT`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "PUT" || r.URL != "https://example.com/u" {
					t.Errorf("--url 解析不对: %+v", r)
				}
			},
		},
		{
			name: "有 -d 但未写 -X 时默认 POST",
			cmd:  `curl -d 'a=1' 'https://example.com'`,
			want: func(t *testing.T, r *model.Request, w []string) {
				if r.Method != "POST" {
					t.Errorf("默认方法 = %q", r.Method)
				}
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, warns, err := ParseCurl(c.cmd)
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			c.want(t, r, warns)
		})
	}
}

func TestParseCurlErrors(t *testing.T) {
	for _, cmd := range []string{
		`curl -H '未闭合 https://example.com`,
		`curl -X POST`,
		``,
	} {
		if _, _, err := ParseCurl(cmd); err == nil {
			t.Errorf("应报错: %q", cmd)
		}
	}
}

// Parse 的自动识别：粘贴 curl 文本也应能导入。
func TestParseDetectsCurl(t *testing.T) {
	cmd := `curl -X POST -H 'Content-Type: application/json' -d '{"a":1}' 'https://example.com/p'`
	res, err := Parse([]byte(cmd))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Collections) != 1 || res.Collections[0].Name != "cURL 导入" {
		t.Fatalf("cURL 未包装成集合: %+v", res.Collections)
	}
	children := res.Collections[0].Children
	if len(children) != 1 || !children[0].IsRequest() {
		t.Fatalf("cURL 请求节点不对: %+v", children)
	}
	if children[0].Data.Method != "POST" || children[0].Data.Body != `{"a":1}` {
		t.Errorf("cURL 请求字段不对: %+v", children[0].Data)
	}
}

func TestParseRejectsUnknownText(t *testing.T) {
	if _, err := Parse([]byte(`hello world`)); err == nil {
		t.Error("无关文本应报错")
	}
	if _, err := Parse([]byte(`{"foo":1}`)); err == nil {
		t.Error("无关 JSON 应报错")
	}
}
