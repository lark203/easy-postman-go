package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

func TestSendResolvesVarsAndAuth(t *testing.T) {
	var got struct {
		Method string
		Query  string
		Header string
		Auth   string
		Body   string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		if r.ContentLength > 0 {
			_, _ = r.Body.Read(buf)
		}
		got.Method = r.Method
		got.Query = r.URL.Query().Get("source")
		got.Header = r.Header.Get("X-Test")
		got.Auth = r.Header.Get("Authorization")
		got.Body = string(buf)
		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
	}))
	defer srv.Close()

	req := &model.Request{
		Method:    "POST",
		URL:       "{{baseUrl}}/echo",
		Params:    []model.KV{{Enabled: true, Key: "source", Value: "{{tag}}"}},
		Headers:   []model.KV{{Enabled: true, Key: "X-Test", Value: "{{tag}}"}},
		BodyType:  "raw",
		Body:      `{"k":"{{tag}}"}`,
		AuthType:  "Bearer Token",
		AuthToken: "{{token}}",
	}
	scope := map[string]string{"baseUrl": srv.URL, "tag": "go", "token": "secret"}

	res, err := Send(context.Background(), req, scope, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("Send 失败: %v", err)
	}
	if res.Status != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", res.Status)
	}
	if got.Method != "POST" {
		t.Errorf("方法 = %q, 期望 POST", got.Method)
	}
	if got.Query != "go" {
		t.Errorf("query source = %q, 期望 go（变量未替换？）", got.Query)
	}
	if got.Header != "go" {
		t.Errorf("header = %q, 期望 go", got.Header)
	}
	if got.Auth != "Bearer secret" {
		t.Errorf("Authorization = %q, 期望 Bearer secret", got.Auth)
	}
	if got.Body != `{"k":"go"}` {
		t.Errorf("body = %q, 期望变量已替换", got.Body)
	}
	if res.Duration <= 0 {
		t.Error("Duration 未统计")
	}
}

func TestSendRejectsEmptyURL(t *testing.T) {
	if _, err := Send(context.Background(), &model.Request{Method: "GET"}, nil, Options{}); err == nil {
		t.Fatal("URL 为空时应返回错误")
	}
}

func TestSendDisabledParamsIgnored(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("off"); got != "" {
			t.Errorf("未启用的参数不应发送，实际 %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "GET",
		URL:    srv.URL,
		Params: []model.KV{{Enabled: false, Key: "off", Value: "1"}},
	}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("Send 失败: %v", err)
	}
}

// ---- T4.1 API Key 认证 ----

func TestSendAPIKeyHeader(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "GET", URL: srv.URL,
		AuthType:     model.AuthTypeAPIKey,
		AuthKeyName:  "X-Api-Key",
		AuthKeyValue: "{{key}}",
		AuthKeyPlace: model.AuthPlaceHeader,
	}
	if _, err := Send(context.Background(), req, map[string]string{"key": "k-123"}, Options{Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("Send 失败: %v", err)
	}
	if got.Header.Get("X-Api-Key") != "k-123" {
		t.Errorf("API Key 头 = %q, 期望 k-123", got.Header.Get("X-Api-Key"))
	}
	if got.URL.Query().Get("X-Api-Key") != "" {
		t.Error("Header 放置不应再进 query")
	}
}

func TestSendAPIKeyQueryPlacements(t *testing.T) {
	for _, place := range []string{model.AuthPlaceQuery, "Query", "query"} {
		var got *http.Request
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Clone(r.Context())
			w.WriteHeader(http.StatusOK)
		}))
		req := &model.Request{
			Method: "GET", URL: srv.URL + "/p?api_key=old",
			AuthType:     model.AuthTypeAPIKey,
			AuthKeyName:  "api_key",
			AuthKeyValue: "{{key}}",
			AuthKeyPlace: place,
		}
		_, err := Send(context.Background(), req, map[string]string{"key": "new"}, Options{Timeout: 5 * time.Second})
		srv.Close()
		if err != nil {
			t.Fatalf("place=%q Send 失败: %v", place, err)
		}
		vals := got.URL.Query()["api_key"]
		if len(vals) != 1 || vals[0] != "new" {
			t.Errorf("place=%q query api_key = %v, 期望 [new]（同名参数应被覆盖而非追加）", place, vals)
		}
		if got.Header.Get("api_key") != "" {
			t.Errorf("place=%q 不应写入请求头", place)
		}
	}
}

// 未定义的变量不能把 {{...}} 模板字面量当成凭据发出去（对齐 Java 版规则）。
func TestSendAuthSkipsUnresolvedVars(t *testing.T) {
	cases := []struct {
		name string
		req  *model.Request
		key  string
	}{
		{"Bearer", &model.Request{AuthType: model.AuthTypeBearer, AuthToken: "{{missing}}"}, "Authorization"},
		{"Basic", &model.Request{AuthType: model.AuthTypeBasic, AuthUser: "{{missing}}", AuthPass: "p"}, "Authorization"},
		{"APIKeyHeader", &model.Request{AuthType: model.AuthTypeAPIKey, AuthKeyName: "X-Api", AuthKeyValue: "{{missing}}", AuthKeyPlace: model.AuthPlaceHeader}, "X-Api"},
		{"APIKeyQuery", &model.Request{AuthType: model.AuthTypeAPIKey, AuthKeyName: "api_key", AuthKeyValue: "{{missing}}", AuthKeyPlace: model.AuthPlaceQuery}, "api_key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got *http.Request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Clone(r.Context())
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()
			c.req.Method, c.req.URL = "GET", srv.URL
			if _, err := Send(context.Background(), c.req, nil, Options{Timeout: 5 * time.Second}); err != nil {
				t.Fatal(err)
			}
			if got.Header.Get(c.key) != "" {
				t.Errorf("%s 不应注入未解析的模板值，实际 %q", c.key, got.Header.Get(c.key))
			}
			if got.URL.Query().Get(c.key) != "" {
				t.Errorf("%s 不应进 query", c.key)
			}
		})
	}
}

// Basic 允许空密码（Java 版 password 为 null 时按 "" 处理）。
func TestSendBasicAllowsEmptyPassword(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	req := &model.Request{Method: "GET", URL: srv.URL, AuthType: model.AuthTypeBasic, AuthUser: "u", AuthPass: ""}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second}); err != nil {
		t.Fatal(err)
	}
	if got != "Basic dTo=" { // base64("u:")
		t.Errorf("Authorization = %q, 期望 Basic dTo=", got)
	}
}
