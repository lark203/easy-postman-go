package httpx

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

func TestApplyRequestOptions(t *testing.T) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	disabled := false
	req := &model.Request{
		CookieJarEnabled: &disabled,
		RequestOptions: &model.RequestOptions{
			FollowRedirects: true,
			VerifyTLS:       false,
			TimeoutSec:      17,
			Proxy:           "  http://127.0.0.1:7890  ",
		},
	}
	opt := applyRequestOptions(Options{
		Timeout: 5 * time.Second, FollowRedirects: false, Jar: jar,
	}, req)
	if !opt.FollowRedirects || !opt.Insecure || opt.Timeout != 17*time.Second ||
		opt.Proxy != "http://127.0.0.1:7890" || opt.Jar != nil {
		t.Fatalf("请求选项覆盖不正确: %+v", opt)
	}
}

// 保存到请求里的重定向设置应覆盖调用方传入的默认 Options。
func TestSendAppliesRequestOptions(t *testing.T) {
	req := &model.Request{
		ID: "r-opt", Name: "请求选项", Method: "GET",
		RequestOptions: &model.RequestOptions{FollowRedirects: true, VerifyTLS: true},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("final"))
	}))
	defer srv.Close()
	req.URL = srv.URL + "/start"
	res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second, FollowRedirects: false})
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if res.Status != 200 || string(res.Body) != "final" {
		t.Fatalf("请求级跟随重定向未生效: status=%d body=%q", res.Status, res.Body)
	}
}
