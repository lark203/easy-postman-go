package perf

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// 负载模式。固定并发是默认模式，其余模式通过随时间变化的活跃虚拟用户数模拟阶段加压。
const (
	ModeFixed = "fixed"
	ModeRamp  = "ramp"
	ModeStep  = "step"
	ModeSpike = "spike"
)

// Sample 是趋势图的一次区间采样。
type Sample struct {
	At        time.Duration // 距开始的时间
	Requests  int           // 本区间完成的请求数
	OK        int
	Failed    int
	RPS       float64 // 本区间请求 / 秒
	ErrorRate float64 // 本区间失败率（0-100）
	Active    int     // 采样时的目标并发
	P50       time.Duration
	P95       time.Duration
	P99       time.Duration
}

// Progress 是运行期间的累计进度，回调按采样间隔触发。
type Progress struct {
	Elapsed time.Duration
	Total   int
	OK      int
	Failed  int
	Active  int
	RPS     float64 // 累计成功请求 / 秒
	Sample  Sample
}

// RunPlan 按配置执行压测。它支持固定并发、爬坡、阶梯和尖峰模式，支持按持续时间或
// 按总请求数结束，并通过 onProgress 汇报实时进度与采样点。
//
// ctx 是外部取消信号（界面上的「停止」）；Duration 另有自己的计时器。二者任一结束
// 都会停止发起新请求，已完成的请求保留在结果中。
func RunPlan(ctx context.Context, req *model.Request, scope map[string]string, cfg Config, onProgress func(Progress)) (*Stats, error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.SampleEvery <= 0 {
		cfg.SampleEvery = time.Second
	}
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = ModeFixed
	}
	switch cfg.Mode {
	case ModeFixed, ModeRamp, ModeStep, ModeSpike:
	default:
		return nil, errors.New("未知的压测模式：" + cfg.Mode)
	}
	if cfg.Steps <= 0 {
		cfg.Steps = 5
	}
	if cfg.Baseline <= 0 {
		cfg.Baseline = max(1, cfg.Concurrency/4)
	}
	if cfg.Baseline > cfg.Concurrency {
		cfg.Baseline = cfg.Concurrency
	}
	if cfg.Duration <= 0 && cfg.Total <= 0 {
		return nil, errors.New("需要设置持续时间或总请求数")
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if cfg.Duration > 0 {
		runCtx, cancel = context.WithTimeout(ctx, cfg.Duration)
		defer cancel()
	}

	started := time.Now()
	collector := &planCollector{
		statusCodes: make(map[int]int),
		errorKinds:  make(map[string]int),
	}
	var issued atomic.Int64
	var wg sync.WaitGroup

	for id := 0; id < cfg.Concurrency; id++ {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if runCtx.Err() != nil {
					return
				}
				elapsed := time.Since(started)
				if id >= targetConcurrency(cfg, elapsed) {
					if !sleepCtx(runCtx, 20*time.Millisecond) {
						return
					}
					continue
				}
				if cfg.Total > 0 && issued.Add(1) > int64(cfg.Total) {
					return
				}
				begin := time.Now()
				res, err := httpx.Send(runCtx, req, scope, httpx.Options{Timeout: cfg.Timeout})
				if err != nil && runCtx.Err() != nil {
					// 压测时间到 / 用户停止时，正在途中的请求被取消，不计入失败。
					return
				}
				collector.record(res, err, time.Since(begin))
				if cfg.ThinkTime > 0 && !sleepCtx(runCtx, cfg.ThinkTime) {
					return
				}
			}
		}()
	}

	done := make(chan struct{})
	var samples []Sample
	var sampleMu sync.Mutex
	var sampler sync.WaitGroup
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		ticker := time.NewTicker(cfg.SampleEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				collector.takeSample(started, cfg, false, &samples, &sampleMu, onProgress)
			case <-done:
				return
			}
		}
	}()

	wg.Wait()
	close(done)
	sampler.Wait()
	collector.takeSample(started, cfg, true, &samples, &sampleMu, onProgress)

	elapsed := time.Since(started)
	return collector.stats(elapsed, samples, cfg, ctx.Err() != nil), nil
}

// targetConcurrency 返回 elapsed 时刻应按计划激活的虚拟用户数。
func targetConcurrency(cfg Config, elapsed time.Duration) int {
	c := cfg.Concurrency
	if c <= 0 {
		c = 1
	}
	if elapsed < 0 {
		elapsed = 0
	}
	switch cfg.Mode {
	case ModeRamp:
		if cfg.Duration <= 0 {
			return c
		}
		f := float64(elapsed) / float64(cfg.Duration)
		if f >= 1 {
			return c
		}
		n := int(math.Ceil(f * float64(c)))
		if n < 1 {
			n = 1
		}
		if n > c {
			n = c
		}
		return n
	case ModeStep:
		if cfg.Duration <= 0 {
			return c
		}
		steps := cfg.Steps
		if steps <= 0 {
			steps = 1
		}
		f := float64(elapsed) / float64(cfg.Duration)
		if f >= 1 {
			return c
		}
		step := int(math.Floor(f * float64(steps)))
		if step >= steps {
			step = steps - 1
		}
		n := int(math.Ceil(float64(c) * float64(step+1) / float64(steps)))
		if n < 1 {
			n = 1
		}
		if n > c {
			n = c
		}
		return n
	case ModeSpike:
		if cfg.Duration <= 0 {
			return c
		}
		base := cfg.Baseline
		if base <= 0 {
			base = max(1, c/4)
		}
		if base > c {
			base = c
		}
		f := float64(elapsed) / float64(cfg.Duration)
		if f >= 0.4 && f < 0.6 {
			return c
		}
		return base
	default:
		return c
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type planCollector struct {
	mu sync.Mutex

	requests int
	ok       int
	failed   int
	bytes    int
	ttfbSum  time.Duration
	ttfbN    int

	statusCodes map[int]int
	errorKinds  map[string]int
	latencies   []time.Duration

	intervalRequests  int
	intervalOK        int
	intervalFailed    int
	intervalLatencies []time.Duration
}

func (c *planCollector) record(res *httpx.Result, err error, latency time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests++
	c.intervalRequests++
	if err != nil {
		c.failed++
		c.intervalFailed++
		c.errorKinds[classifyError(err)]++
		return
	}
	c.ok++
	c.intervalOK++
	c.statusCodes[res.Status]++
	c.bytes += len(res.Body)
	c.latencies = append(c.latencies, latency)
	c.intervalLatencies = append(c.intervalLatencies, latency)
	if res.Timing.TTFB > 0 {
		c.ttfbSum += res.Timing.TTFB
		c.ttfbN++
	}
}

func (c *planCollector) takeSample(started time.Time, cfg Config, force bool, samples *[]Sample, sampleMu *sync.Mutex, onProgress func(Progress)) {
	c.mu.Lock()
	intervalRequests := c.intervalRequests
	if intervalRequests == 0 && !force {
		c.mu.Unlock()
		return
	}
	intervalOK, intervalFailed := c.intervalOK, c.intervalFailed
	intervalLat := append([]time.Duration(nil), c.intervalLatencies...)
	c.intervalRequests, c.intervalOK, c.intervalFailed = 0, 0, 0
	c.intervalLatencies = c.intervalLatencies[:0]
	total, ok, failed := c.requests, c.ok, c.failed
	c.mu.Unlock()

	sort.Slice(intervalLat, func(i, j int) bool { return intervalLat[i] < intervalLat[j] })
	elapsed := time.Since(started)

	sampleMu.Lock()
	lastAt := time.Duration(0)
	if n := len(*samples); n > 0 {
		lastAt = (*samples)[n-1].At
	}
	if intervalRequests == 0 && len(*samples) > 0 {
		sampleMu.Unlock()
		return
	}
	dt := elapsed - lastAt
	rates := 0.0
	if dt > 0 {
		rates = float64(intervalRequests) / dt.Seconds()
	}
	errRate := 0.0
	if intervalRequests > 0 {
		errRate = float64(intervalFailed) / float64(intervalRequests) * 100
	}
	sample := Sample{
		At: elapsed, Requests: intervalRequests, OK: intervalOK, Failed: intervalFailed,
		RPS: rates, ErrorRate: errRate, Active: targetConcurrency(cfg, elapsed),
		P50: percentile(intervalLat, 50), P95: percentile(intervalLat, 95), P99: percentile(intervalLat, 99),
	}
	*samples = append(*samples, sample)
	sampleMu.Unlock()

	if onProgress != nil {
		cumulativeRPS := 0.0
		if elapsed > 0 {
			cumulativeRPS = float64(ok) / elapsed.Seconds()
		}
		onProgress(Progress{
			Elapsed: elapsed, Total: total, OK: ok, Failed: failed,
			Active: sample.Active, RPS: cumulativeRPS, Sample: sample,
		})
	}
}

func (c *planCollector) stats(elapsed time.Duration, samples []Sample, cfg Config, stopped bool) *Stats {
	c.mu.Lock()
	defer c.mu.Unlock()

	lat := append([]time.Duration(nil), c.latencies...)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	st := &Stats{
		Total: c.requests, OK: c.ok, Failed: c.failed, Elapsed: elapsed,
		P50: percentile(lat, 50), P90: percentile(lat, 90),
		P95: percentile(lat, 95), P99: percentile(lat, 99),
		StatusCodes: cloneIntMap(c.statusCodes), ErrorKinds: cloneStringIntMap(c.errorKinds),
		Samples: append([]Sample(nil), samples...), Stopped: stopped,
		Bytes: c.bytes,
	}
	if len(lat) > 0 {
		st.Min, st.Max = lat[0], lat[len(lat)-1]
		var sum time.Duration
		for _, v := range lat {
			sum += v
		}
		st.Avg = sum / time.Duration(len(lat))
	}
	if c.ttfbN > 0 {
		st.AvgTTFB = c.ttfbSum / time.Duration(c.ttfbN)
	}
	if elapsed > 0 {
		st.RPS = float64(c.ok) / elapsed.Seconds()
		st.Throughput = float64(c.bytes) / elapsed.Seconds()
	}
	for _, s := range samples {
		if s.Active > st.MaxConcurrency {
			st.MaxConcurrency = s.Active
		}
	}
	if st.MaxConcurrency == 0 && cfg.Mode == ModeFixed {
		st.MaxConcurrency = cfg.Concurrency
	}
	return st
}

func classifyError(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "请求超时"
	case errors.Is(err, context.Canceled):
		return "已取消"
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "未知错误"
	}
	if r := []rune(msg); len(r) > 120 {
		msg = string(r[:120]) + "…"
	}
	return msg
}

func cloneIntMap(src map[int]int) map[int]int {
	out := make(map[int]int, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneStringIntMap(src map[string]int) map[string]int {
	out := make(map[string]int, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
