// Package perf 是压测引擎的骨架。
//
// Java 版对应 easy-postman-performance-core（160 个类）：线程组、定时器、
// 提取器、实时指标、报告、master/worker 分布式。Go 的 goroutine 模型在这
// 一块天然占优——每个虚拟用户一个 goroutine，不需要线程池调参。
//
// Run / RunFor 保留固定并发、固定请求数 / 持续时间的经典接口；RunPlan 额外支持
// 爬坡 / 阶梯 / 尖峰负载模式、实时采样与更完整的延迟、吞吐和错误统计。
package perf

import (
	"context"
	"sort"
	"sync"
	"time"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// Config 是一次压测的参数。
type Config struct {
	Concurrency int           // 并发虚拟用户数
	Total       int           // 总请求数
	Timeout     time.Duration // 单请求超时
	// RunPlan 使用的扩展配置；Run / RunFor 忽略以下字段。
	Duration    time.Duration // 压测持续时间（与 Total 同时设置时先到者结束）
	Loops       int           // 循环次数（RunScenario 使用：每个虚拟用户执行多少轮）
	Mode        string        // fixed / ramp / step / spike
	Steps       int           // step 模式的阶梯数
	Baseline    int           // spike 模式的基准并发
	ThinkTime   time.Duration // 每个虚拟用户两次请求之间的间隔
	SampleEvery time.Duration // 趋势采样间隔
}

// Stats 是压测结果。
type Stats struct {
	Total       int
	OK          int
	Failed      int
	Elapsed     time.Duration
	RPS         float64
	P50         time.Duration
	P95         time.Duration
	P99         time.Duration
	StatusCodes map[int]int
	// 更细的延迟与吞吐指标（RunPlan 填充；Run / RunFor 保留原有字段兼容）。
	P90             time.Duration
	Min             time.Duration
	Avg             time.Duration
	Max             time.Duration
	AvgTTFB         time.Duration
	Bytes           int
	Throughput      float64 // 响应体字节 / 秒
	ErrorKinds      map[string]int
	Samples         []Sample
	Stopped         bool
	MaxConcurrency  int
	PerRequest      []RequestStats
	Assertions      int
	AssertionFailed int
}

// RequestStats 是单个请求副本在整次压测中的汇总，用于按 API 汇总表展示。
type RequestStats struct {
	ID              string
	Name            string
	Total           int
	OK              int
	Failed          int
	Assertions      int
	AssertionFailed int
	RPS             float64
	Min             time.Duration
	Avg             time.Duration
	Max             time.Duration
	P50             time.Duration
	P90             time.Duration
	P95             time.Duration
	P99             time.Duration
	StatusCodes     map[int]int
	ErrorKinds      map[string]int
}

// Run 执行压测。
func Run(ctx context.Context, req *model.Request, scope map[string]string, cfg Config) (*Stats, error) {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.Total <= 0 {
		cfg.Total = cfg.Concurrency
	}

	jobs := make(chan struct{}, cfg.Concurrency)
	latencies := make([]time.Duration, 0, cfg.Total)
	statusCodes := make(map[int]int)
	var (
		mu      sync.Mutex
		ok      int
		failed  int
		wg      sync.WaitGroup
		started = time.Now()
	)

	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				begin := time.Now()
				res, err := httpx.Send(ctx, req, scope, httpx.Options{Timeout: cfg.Timeout})

				mu.Lock()
				if err != nil {
					failed++
				} else {
					ok++
					statusCodes[res.Status]++
					latencies = append(latencies, time.Since(begin))
				}
				mu.Unlock()
			}
		}()
	}

	for i := 0; i < cfg.Total; i++ {
		jobs <- struct{}{}
	}
	close(jobs)
	wg.Wait()

	elapsed := time.Since(started)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	stats := &Stats{
		Total:       cfg.Total,
		OK:          ok,
		Failed:      failed,
		Elapsed:     elapsed,
		StatusCodes: statusCodes,
		P50:         percentile(latencies, 50),
		P95:         percentile(latencies, 95),
		P99:         percentile(latencies, 99),
	}
	if elapsed > 0 {
		stats.RPS = float64(ok) / elapsed.Seconds()
	}
	return stats, nil
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := (len(sorted) - 1) * p / 100
	return sorted[idx]
}

// RunFor 按「持续时间」压测：并发用户持续发请求直到 ctx 结束。
func RunFor(ctx context.Context, req *model.Request, scope map[string]string, concurrency int, timeout time.Duration) (*Stats, error) {
	if concurrency <= 0 {
		concurrency = 1
	}
	var (
		mu      sync.Mutex
		ok      int
		failed  int
		latency []time.Duration
		codes   = make(map[int]int)
		wg      sync.WaitGroup
	)
	started := time.Now()

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				begin := time.Now()
				res, err := httpx.Send(ctx, req, scope, httpx.Options{Timeout: timeout})
				mu.Lock()
				if err != nil {
					if ctx.Err() == nil {
						failed++
					}
				} else {
					ok++
					codes[res.Status]++
					latency = append(latency, time.Since(begin))
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	elapsed := time.Since(started)
	sort.Slice(latency, func(i, j int) bool { return latency[i] < latency[j] })
	stats := &Stats{
		Total:       ok + failed,
		OK:          ok,
		Failed:      failed,
		Elapsed:     elapsed,
		StatusCodes: codes,
		P50:         percentile(latency, 50),
		P95:         percentile(latency, 95),
		P99:         percentile(latency, 99),
	}
	if elapsed > 0 {
		stats.RPS = float64(ok) / elapsed.Seconds()
	}
	return stats, nil
}
