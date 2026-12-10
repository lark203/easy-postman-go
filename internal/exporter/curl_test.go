package exporter

import (
	"strings"
	"testing"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
)

func normBodyType(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func enabledKVs(list []model.KV) []model.KV {
	var out []model.KV
	for _, kv := range list {
		if kv.Enabled {
			out = append(out, kv)
		}
	}
	return out
}

func assertKVLists(t *testing.T, path string, want, got []model.KV, checkType bool) {
	t.Helper()
	w, g := enabledKVs(want), enabledKVs(got)
	if len(g) != len(w) {
		t.Errorf("%s 行数 got=%d want=%d", path, len(g), len(w))
		return
	}
	for i := range w {
		if g[i].Key != w[i].Key || g[i].Value != w[i].Value || g[i].Enabled != w[i].Enabled {
			t.Errorf("%s[%d] got %+v want %+v", path, i, g[i], w[i])
		}
		if checkType && g[i].Type != w[i].Type {
			t.Errorf("%s[%d].Type got=%q want=%q", path, i, g[i].Type, w[i].Type)
		}
	}
}

// 导出 → 再导入，method / url / headers / body 必须一致。
func TestCurlRoundTrip(t *testing.T) {
	cases := []*model.Request{
		{
			Method: "GET", URL: "https://example.com/a?b=1&c=2",
			Headers: []model.KV{{Enabled: true, Key: "Accept", Value: "application/json"}},
		},
		{
			Method: "POST", URL: "https://example.com/p", BodyType: "raw",
			Body:    `{"name":"张三","ok":true}`,
			Headers: []model.KV{{Enabled: true, Key: "Content-Type", Value: "application/json"}},
		},
		{
			Method: "PUT", URL: "https://example.com/u", BodyType: "x-www-form-urlencoded",
			Urlencoded: []model.KV{
				{Enabled: true, Key: "a", Value: "1"},
				{Enabled: true, Key: "q", Value: "hello world & more=less"},
				{Enabled: false, Key: "skip", Value: "x"},
			},
		},
		{
			Method: "POST", URL: "https://example.com/up", BodyType: "form-data",
			FormData: []model.KV{
				{Enabled: true, Key: "name", Value: "wangss", Type: "Text"},
				{Enabled: true, Key: "file", Value: "C:/tmp/发票.pdf", Type: "File"},
			},
		},
		{
			Method: "POST", URL: "https://example.com/special?q=a b&x=it's",
			BodyType: "raw",
			Body:     "包含 ' 单引号、\" 双引号、中文与\n换行",
			Headers: []model.KV{
				{Enabled: true, Key: "X-Note", Value: "it's ok: 中文"},
			},
		},
		{Method: "HEAD", URL: "https://example.com/head"},
	}

	for i, want := range cases {
		t.Run(want.Method+" "+want.URL, func(t *testing.T) {
			cmd := Curl(want)
			got, warns, err := importer.ParseCurl(cmd)
			if err != nil {
				t.Fatalf("导出的 curl 无法解析: %v\n%s", err, cmd)
			}
			if len(warns) != 0 {
				t.Errorf("round-trip 不应产生 warning: %v", warns)
			}
			if got.Method != methodOf(want.Method) {
				t.Errorf("method got=%q want=%q", got.Method, methodOf(want.Method))
			}
			if got.URL != want.URL {
				t.Errorf("url got=%q want=%q", got.URL, want.URL)
			}
			if normBodyType(got.BodyType) != normBodyType(want.BodyType) {
				t.Errorf("bodyType got=%q want=%q", got.BodyType, normBodyType(want.BodyType))
			}
			if got.Body != want.Body {
				t.Errorf("body got=%q want=%q", got.Body, want.Body)
			}
			assertKVLists(t, "headers", want.Headers, got.Headers, false)
			assertKVLists(t, "urlencoded", want.Urlencoded, got.Urlencoded, false)
			assertKVLists(t, "formData", want.FormData, got.FormData, true)
			_ = i
		})
	}
}

// 认证字段映射到 curl 选项，且解析回来能还原。
func TestCurlAuthMapping(t *testing.T) {
	t.Run("Basic", func(t *testing.T) {
		cmd := Curl(&model.Request{Method: "GET", URL: "https://x",
			AuthType: "Basic Auth", AuthUser: "u", AuthPass: "p"})
		if !strings.Contains(cmd, "-u 'u:p'") {
			t.Errorf("Basic 未生成 -u: %s", cmd)
		}
		got, _, err := importer.ParseCurl(cmd)
		if err != nil || got.AuthType != "Basic Auth" || got.AuthUser != "u" || got.AuthPass != "p" {
			t.Errorf("Basic 回读不对: %+v err=%v", got, err)
		}
	})

	t.Run("Bearer", func(t *testing.T) {
		cmd := Curl(&model.Request{Method: "GET", URL: "https://x",
			AuthType: "Bearer Token", AuthToken: "T-123"})
		if !strings.Contains(cmd, "Authorization: Bearer T-123") {
			t.Errorf("Bearer 未生成 -H: %s", cmd)
		}
		got, _, err := importer.ParseCurl(cmd)
		if err != nil || got.AuthType != "Bearer Token" || got.AuthToken != "T-123" {
			t.Errorf("Bearer 回读不对: %+v err=%v", got, err)
		}
		if len(got.Headers) != 0 {
			t.Errorf("Bearer 头不应重复进 headers: %+v", got.Headers)
		}
	})

	t.Run("API Key in query", func(t *testing.T) {
		cmd := Curl(&model.Request{Method: "GET", URL: "https://x/a",
			AuthType: model.AuthTypeAPIKey, AuthKeyName: "X-Api", AuthKeyValue: "k1", AuthKeyPlace: model.AuthPlaceQuery})
		if !strings.Contains(cmd, "X-Api=k1") {
			t.Errorf("API Key 未拼进 URL: %s", cmd)
		}
		got, _, err := importer.ParseCurl(cmd)
		if err != nil || !strings.Contains(got.URL, "X-Api=k1") {
			t.Errorf("API Key query 回读不对: %+v err=%v", got, err)
		}
	})

	t.Run("Digest", func(t *testing.T) {
		cmd := Curl(&model.Request{Method: "GET", URL: "https://x/digest",
			AuthType: model.AuthTypeDigest, AuthUser: "Mufasa", AuthPass: "Circle Of Life"})
		if !strings.Contains(cmd, "--digest") || !strings.Contains(cmd, "-u ") {
			t.Errorf("Digest 未生成 --digest -u: %s", cmd)
		}
		got, warns, err := importer.ParseCurl(cmd)
		if err != nil {
			t.Fatalf("Digest curl 无法回读: %v", err)
		}
		if got.AuthType != model.AuthTypeDigest || got.AuthUser != "Mufasa" || got.AuthPass != "Circle Of Life" {
			t.Errorf("Digest 认证回读不对: %+v", got)
		}
		for _, w := range warns {
			if strings.Contains(w, "--digest") {
				t.Errorf("--digest 不应再被当成未知选项: %v", warns)
			}
		}
	})
}

// shell 转义：单引号、双引号、$、反斜杠、中文都不应破坏命令结构。
func TestCurlShellEscaping(t *testing.T) {
	r := &model.Request{
		Method: "POST", URL: "https://x/a?name=O'Reilly&note=a $b \\ c",
		BodyType: "raw", Body: `it's "quoted" $HOME \ 中文`,
	}
	cmd := Curl(r)
	if !strings.Contains(cmd, `'\''`) {
		t.Errorf("单引号未做 shell 转义: %s", cmd)
	}
	got, _, err := importer.ParseCurl(cmd)
	if err != nil {
		t.Fatalf("特殊字符命令解析失败: %v\n%s", err, cmd)
	}
	if got.URL != r.URL || got.Body != r.Body {
		t.Errorf("特殊字符未保真:\n URL got=%q want=%q\n BODY got=%q want=%q",
			got.URL, r.URL, got.Body, r.Body)
	}
}
