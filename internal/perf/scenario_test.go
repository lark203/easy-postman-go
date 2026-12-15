package perf

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// 多请求 + 循环次数模式：并发 5 × 循环 10 × 2 个请求 = 100 次请求，
// 且整个场景应复用共享连接池，避免高并发下耗尽本地临时端口。
func TestRunScenarioLoopsAndConnectionReuse(t *testing.T) {
	var newConns atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	req1 := &model.Request{Method: "GET", URL: srv.URL + "/a"}
	req2 := &model.Request{Method: "POST", URL: srv.URL + "/b", BodyType: "raw", Body: "{}"}
	stats, err := RunScenario(context.Background(), []ScenarioGroup{{
		Name: "用户组",
		Config: Config{
			Concurrency: 5, Loops: 10, Mode: ModeFixed,
			Timeout: 2 * time.Second, SampleEvery: 50 * time.Millisecond,
		},
		Requests: []ScenarioRequest{
			{ID: "a", Name: "A", Request: req1},
			{ID: "b", Name: "B", Request: req2, Timer: time.Millisecond},
		},
	}}, nil, nil)
	if err != nil {
		t.Fatalf("RunScenario: %v", err)
	}
	if stats.Total != 100 || stats.OK != 100 || stats.Failed != 0 {
		t.Errorf("场景统计错误: %+v", stats)
	}
	if stats.MaxConcurrency != 5 {
		t.Errorf("最大并发 = %d, 期望 5", stats.MaxConcurrency)
	}
	if n := newConns.Load(); n > 10 {
		t.Errorf("场景应复用连接池，实际新建 %d 条连接", n)
	}
	if len(stats.PerRequest) != 2 {
		t.Fatalf("应按请求汇总 2 行，实际 %d", len(stats.PerRequest))
	}
	if stats.PerRequest[0].Name != "A" || stats.PerRequest[1].Name != "B" ||
		stats.PerRequest[0].Total != 50 || stats.PerRequest[1].Total != 50 {
		t.Errorf("按请求汇总数据错误: %+v", stats.PerRequest)
	}
}

// 断言回调失败应计入失败与错误分类，但不影响状态码分布。
func TestRunScenarioAssertionFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	stats, err := RunScenario(context.Background(), []ScenarioGroup{{
		Config: Config{Concurrency: 1, Loops: 2, Mode: ModeFixed, Timeout: 2 * time.Second},
		Requests: []ScenarioRequest{{
			ID:      "assert",
			Name:    "带断言",
			Request: &model.Request{Method: "GET", URL: srv.URL},
			Validate: func(*httpx.Result) error {
				return errors.New("断言失败: status is 200")
			},
		}},
	}}, nil, nil)
	if err != nil {
		t.Fatalf("RunScenario: %v", err)
	}
	if stats.Total != 2 || stats.OK != 0 || stats.Failed != 2 {
		t.Errorf("断言失败应计入失败: %+v", stats)
	}
	if stats.StatusCodes[200] != 2 {
		t.Errorf("断言失败仍应保留状态码分布: %v", stats.StatusCodes)
	}
	if stats.ErrorKinds["断言失败: status is 200"] != 2 {
		t.Errorf("错误分类未记录断言失败: %v", stats.ErrorKinds)
	}
	if stats.Assertions != 2 || stats.AssertionFailed != 2 {
		t.Errorf("断言统计错误: assertions=%d failed=%d", stats.Assertions, stats.AssertionFailed)
	}
	if len(stats.PerRequest) != 1 || stats.PerRequest[0].Assertions != 2 || stats.PerRequest[0].AssertionFailed != 2 {
		t.Errorf("按请求断言统计错误: %+v", stats.PerRequest)
	}
}

func TestResourceSampler(t *testing.T) {
	s := newResourceSampler()
	u := s.sample()
	if u.MemUsedMB <= 0 && u.ProcessMemoryMB <= 0 {
		t.Errorf("未采集到内存数据: %+v", u)
	}
	if u.MemPercent <= 0 && u.CPUPercent <= 0 {
		t.Errorf("未采集到 CPU / 整机内存数据: %+v", u)
	}
}
