package httpx

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

func TestFollowRedirectsOption(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("final"))
	}))
	defer srv.Close()

	req := &model.Request{Method: "GET", URL: srv.URL + "/start"}
	res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, FollowRedirects: false})
	if err != nil {
		t.Fatalf("禁用跟随重定向时请求失败: %v", err)
	}
	if res.Status != http.StatusFound {
		t.Fatalf("禁用跟随重定向后状态码 = %d，期望 302", res.Status)
	}

	res, err = Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, FollowRedirects: true})
	if err != nil {
		t.Fatalf("跟随重定向时请求失败: %v", err)
	}
	if res.Status != http.StatusOK || string(res.Body) != "final" {
		t.Fatalf("跟随重定向后响应异常: status=%d body=%q", res.Status, res.Body)
	}
}

func TestTLSVerificationOption(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secure"))
	}))
	defer srv.Close()

	req := &model.Request{Method: "GET", URL: srv.URL}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second}); err == nil {
		t.Fatal("默认应校验自签名证书并失败")
	}
	res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, Insecure: true})
	if err != nil {
		t.Fatalf("关闭 TLS 校验后请求失败: %v", err)
	}
	if res.Status != http.StatusOK || string(res.Body) != "secure" {
		t.Fatalf("关闭 TLS 校验后响应异常: status=%d body=%q", res.Status, res.Body)
	}
}

func TestProxyOptionRoutesThroughProxy(t *testing.T) {
	var sawAbsolute atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAbsolute.Store(r.URL.IsAbs())
		_, _ = w.Write([]byte("via-proxy"))
	}))
	defer proxy.Close()

	req := &model.Request{Method: "GET", URL: "http://example.invalid/through-proxy"}
	res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, Proxy: proxy.URL})
	if err != nil {
		t.Fatalf("通过代理发送失败: %v", err)
	}
	if string(res.Body) != "via-proxy" || !sawAbsolute.Load() {
		t.Fatalf("请求未经过代理: body=%q absolute=%v", res.Body, sawAbsolute.Load())
	}
}

func TestInvalidProxyIsRejected(t *testing.T) {
	req := &model.Request{Method: "GET", URL: "http://example.invalid"}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, Proxy: "://bad-proxy"}); err == nil {
		t.Fatal("非法代理地址应返回错误")
	}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, Proxy: "ftp://proxy.invalid:21"}); err == nil {
		t.Fatal("不支持的代理协议应返回错误")
	}
}

func TestStreamSSERedirectOption(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/events", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: hi\n\n")
	}))
	defer srv.Close()

	req := &model.Request{Method: "GET", URL: srv.URL + "/start"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var events []string
	err := StreamSSE(ctx, req, nil, Options{FollowRedirects: true}, func(ev SSEEvent) {
		events = append(events, ev.Data)
	})
	if err != nil {
		t.Fatalf("跟随重定向 SSE 失败: %v", err)
	}
	if len(events) != 1 || events[0] != "hi" {
		t.Fatalf("跟随重定向 SSE 事件异常: %v", events)
	}
	if err := StreamSSE(ctx, req, nil, Options{FollowRedirects: false}, func(SSEEvent) {}); err == nil {
		t.Fatal("禁用跟随重定向时 SSE 应报告重定向状态")
	}
}
