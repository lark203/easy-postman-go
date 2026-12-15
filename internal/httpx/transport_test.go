package httpx

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

// 共享 Transport 应复用连接，不能每次 Send 都新建短连接。
func TestSendReusesSharedTransport(t *testing.T) {
	var newConns atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	tr := &http.Transport{MaxIdleConnsPerHost: 4}
	defer tr.CloseIdleConnections()
	req := &model.Request{Method: "GET", URL: srv.URL}
	for i := 0; i < 20; i++ {
		res, err := Send(context.Background(), req, nil, Options{Timeout: 2 * time.Second, Transport: tr})
		if err != nil {
			t.Fatalf("Send 失败: %v", err)
		}
		if res.Status != http.StatusOK {
			t.Fatalf("状态码 = %d", res.Status)
		}
	}
	if n := newConns.Load(); n > 2 {
		t.Errorf("20 次请求应复用连接，实际新建了 %d 条连接", n)
	}
}
