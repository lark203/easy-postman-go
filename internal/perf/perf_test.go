package perf

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

func TestRunCountsAndLatency(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	stats, err := Run(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL},
		nil,
		Config{Concurrency: 4, Total: 20, Timeout: 5 * time.Second},
	)
	if err != nil {
		t.Fatalf("Run 失败: %v", err)
	}
	if stats.Total != 20 || stats.OK != 20 || stats.Failed != 0 {
		t.Fatalf("统计错误: %+v", stats)
	}
	if stats.StatusCodes[http.StatusOK] != 20 {
		t.Errorf("状态码分布错误: %v", stats.StatusCodes)
	}
	if stats.P50 <= 0 || stats.P95 < stats.P50 || stats.RPS <= 0 {
		t.Errorf("延迟/RPS 统计异常: %+v", stats)
	}
}

func TestRunCountsFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // 关掉后连接必失败

	stats, err := Run(context.Background(),
		&model.Request{Method: "GET", URL: url},
		nil,
		Config{Concurrency: 2, Total: 4, Timeout: time.Second},
	)
	if err != nil {
		t.Fatalf("Run 失败: %v", err)
	}
	if stats.Failed != 4 || stats.OK != 0 {
		t.Fatalf("失败数统计错误: %+v", stats)
	}
}
