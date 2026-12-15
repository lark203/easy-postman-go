package perf

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

func TestTargetConcurrencyModes(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		at   time.Duration
		want int
	}{
		{"固定并发", Config{Concurrency: 8, Mode: ModeFixed}, 5 * time.Second, 8},
		{"爬坡开始", Config{Concurrency: 10, Duration: 10 * time.Second, Mode: ModeRamp}, 0, 1},
		{"爬坡中段", Config{Concurrency: 10, Duration: 10 * time.Second, Mode: ModeRamp}, 5 * time.Second, 5},
		{"爬坡结束", Config{Concurrency: 10, Duration: 10 * time.Second, Mode: ModeRamp}, 10 * time.Second, 10},
		{"阶梯第一阶", Config{Concurrency: 10, Duration: 10 * time.Second, Mode: ModeStep, Steps: 5}, time.Second, 2},
		{"阶梯第三阶", Config{Concurrency: 10, Duration: 10 * time.Second, Mode: ModeStep, Steps: 5}, 5 * time.Second, 6},
		{"尖峰基准", Config{Concurrency: 20, Baseline: 5, Duration: 10 * time.Second, Mode: ModeSpike}, time.Second, 5},
		{"尖峰爆发", Config{Concurrency: 20, Baseline: 5, Duration: 10 * time.Second, Mode: ModeSpike}, 4500 * time.Millisecond, 20},
		{"尖峰恢复", Config{Concurrency: 20, Baseline: 5, Duration: 10 * time.Second, Mode: ModeSpike}, 7 * time.Second, 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := targetConcurrency(tc.cfg, tc.at); got != tc.want {
				t.Errorf("targetConcurrency = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestRunPlanFixedWithSamples(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
		_, _ = w.Write([]byte("hello perf"))
	}))
	defer srv.Close()

	var progresses int
	stats, err := RunPlan(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL},
		nil,
		Config{
			Concurrency: 4, Duration: 350 * time.Millisecond,
			Mode: ModeFixed, Timeout: 2 * time.Second, SampleEvery: 50 * time.Millisecond,
		},
		func(p Progress) {
			if p.Sample.Requests < 0 || p.Total < p.OK+p.Failed {
				t.Errorf("progress 数据不一致: %+v", p)
			}
			progresses++
		},
	)
	if err != nil {
		t.Fatalf("RunPlan 失败: %v", err)
	}
	if stats.Total == 0 || stats.OK == 0 || stats.Failed != 0 {
		t.Fatalf("统计错误: %+v", stats)
	}
	if stats.StatusCodes[http.StatusOK] == 0 {
		t.Errorf("状态码分布错误: %v", stats.StatusCodes)
	}
	if stats.P50 <= 0 || stats.P95 < stats.P50 || stats.RPS <= 0 {
		t.Errorf("延迟/吞吐统计错误: %+v", stats)
	}
	if stats.Bytes == 0 || stats.Throughput <= 0 {
		t.Errorf("数据量统计错误: %+v", stats)
	}
	if len(stats.Samples) == 0 || progresses == 0 {
		t.Errorf("应有趋势采样和进度回调: samples=%d progress=%d", len(stats.Samples), progresses)
	}
	if stats.Stopped {
		t.Errorf("自然到时不应标记为手动停止")
	}
	if stats.MaxConcurrency != 4 {
		t.Errorf("最大并发 = %d, 期望 4", stats.MaxConcurrency)
	}
}

func TestRunPlanTotalRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	stats, err := RunPlan(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL},
		nil,
		Config{Concurrency: 3, Total: 20, Mode: ModeFixed, Timeout: 2 * time.Second},
		nil,
	)
	if err != nil {
		t.Fatalf("RunPlan 失败: %v", err)
	}
	if stats.Total != 20 || stats.OK != 20 {
		t.Errorf("按总请求数执行未停在 20: %+v", stats)
	}
}

func TestRunPlanStopped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	stats, err := RunPlan(ctx,
		&model.Request{Method: "GET", URL: srv.URL},
		nil,
		Config{Concurrency: 2, Duration: 5 * time.Second, Mode: ModeFixed, Timeout: 2 * time.Second},
		nil,
	)
	if err != nil {
		t.Fatalf("RunPlan 失败: %v", err)
	}
	if !stats.Stopped {
		t.Errorf("外部取消应标记为已停止: %+v", stats)
	}
	if time.Since(start) > time.Second {
		t.Errorf("取消后应立即返回, 实际耗时 %s", time.Since(start))
	}
	if stats.Failed != 0 {
		t.Errorf("被取消的在途请求不应算失败: %+v", stats)
	}
}

func TestRunPlanRejectsMissingEnd(t *testing.T) {
	_, err := RunPlan(context.Background(), &model.Request{URL: "http://example.test"}, nil, Config{Concurrency: 1}, nil)
	if err == nil {
		t.Fatal("既没有 Duration 也没有 Total 时应报错")
	}
}
