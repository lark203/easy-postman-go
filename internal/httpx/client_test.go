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
