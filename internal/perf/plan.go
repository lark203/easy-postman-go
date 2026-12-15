package perf

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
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
	// 资源占用（运行时采样）。
	CPUPercent        float64
	MemPercent        float64
	MemUsedMB         float64
	ProcessCPUPercent float64
	ProcessMemoryMB   float64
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
		resources:   newResourceSampler(),
	}
	transport := newPerfTransport(cfg.Concurrency)
	defer transport.CloseIdleConnections()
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
				res, err := httpx.Send(runCtx, req, scope, httpx.Options{Timeout: cfg.Timeout, Transport: transport})
				if err != nil && runCtx.Err() != nil {
					// 压测时间到 / 用户停止时，正在途中的请求被取消，不计入失败。
					return
				}
				collector.record("", "", res, err, nil, false, time.Since(begin))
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
	activeAt := func(elapsed time.Duration) int { return targetConcurrency(cfg, elapsed) }
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		ticker := time.NewTicker(cfg.SampleEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				collector.takeSample(started, activeAt, false, &samples, &sampleMu, onProgress)
			case <-done:
				return
			}
		}
	}()

	wg.Wait()
	close(done)
	sampler.Wait()
	collector.takeSample(started, activeAt, true, &samples, &sampleMu, onProgress)

	elapsed := time.Since(started)
	fallbackMax := 0
	if cfg.Mode == ModeFixed {
		fallbackMax = cfg.Concurrency
	}
	return collector.stats(elapsed, samples, ctx.Err() != nil, fallbackMax), nil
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

	statusCodes     map[int]int
	errorKinds      map[string]int
	latencies       []time.Duration
	assertions      int
	assertionFailed int

	byReq    map[string]*requestCollector
	reqOrder []string

	resources *resourceSampler

	intervalRequests  int
	intervalOK        int
	intervalFailed    int
	intervalLatencies []time.Duration
}

type requestCollector struct {
	id   string
	name string

	requests        int
	ok              int
	failed          int
	assertions      int
	assertionFailed int
	statusCodes     map[int]int
	errorKinds      map[string]int
	latencies       []time.Duration
}

func (c *planCollector) initRequest(id, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requestEntryLocked(id, name)
}

func (c *planCollector) requestEntryLocked(id, name string) *requestCollector {
	if id == "" && name == "" {
		return nil
	}
	if id == "" {
		id = name
	}
	if c.byReq == nil {
		c.byReq = make(map[string]*requestCollector)
	}
	rc := c.byReq[id]
	if rc == nil {
		rc = &requestCollector{
			id: id, name: name,
			statusCodes: make(map[int]int), errorKinds: make(map[string]int),
		}
		c.byReq[id] = rc
		c.reqOrder = append(c.reqOrder, id)
	}
	if rc.name == "" {
		rc.name = name
	}
	return rc
}

// record 记录一次请求结果。transportErr 是网络/超时错误，assertionErr 是拿到响应后
// 断言脚本失败；两者都计入失败，但断言失败仍保留状态码、延迟和响应体统计。
func (c *planCollector) record(reqID, reqName string, res *httpx.Result, transportErr, assertionErr error, assertionRan bool, latency time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests++
	c.intervalRequests++
	rc := c.requestEntryLocked(reqID, reqName)
	if rc != nil {
		rc.requests++
	}
	if transportErr != nil {
		kind := classifyError(transportErr)
		c.failed++
		c.intervalFailed++
		c.errorKinds[kind]++
		if rc != nil {
			rc.failed++
			rc.errorKinds[kind]++
		}
		return
	}
	if res == nil {
		kind := "空响应"
		c.failed++
		c.intervalFailed++
		c.errorKinds[kind]++
		if rc != nil {
			rc.failed++
			rc.errorKinds[kind]++
		}
		return
	}
	c.statusCodes[res.Status]++
	if rc != nil {
		rc.statusCodes[res.Status]++
	}
	c.bytes += len(res.Body)
	c.latencies = append(c.latencies, latency)
	c.intervalLatencies = append(c.intervalLatencies, latency)
	if rc != nil {
		rc.latencies = append(rc.latencies, latency)
	}
	if res.Timing.TTFB > 0 {
		c.ttfbSum += res.Timing.TTFB
		c.ttfbN++
	}
	if assertionRan {
		c.assertions++
		if rc != nil {
			rc.assertions++
		}
	}
	if assertionErr != nil {
		kind := classifyError(assertionErr)
		c.failed++
		c.intervalFailed++
		c.errorKinds[kind]++
		c.assertionFailed++
		if rc != nil {
			rc.failed++
			rc.assertionFailed++
			rc.errorKinds[kind]++
		}
		return
	}
	c.ok++
	c.intervalOK++
	if rc != nil {
		rc.ok++
	}
}

func (c *planCollector) takeSample(started time.Time, activeAt func(time.Duration) int, force bool, samples *[]Sample, sampleMu *sync.Mutex, onProgress func(Progress)) {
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
		RPS: rates, ErrorRate: errRate, Active: 0,
		P50: percentile(intervalLat, 50), P95: percentile(intervalLat, 95), P99: percentile(intervalLat, 99),
	}
	if activeAt != nil {
		sample.Active = activeAt(elapsed)
	}
	if c.resources != nil {
		usage := c.resources.sample()
		sample.CPUPercent = usage.CPUPercent
		sample.MemPercent = usage.MemPercent
		sample.MemUsedMB = usage.MemUsedMB
		sample.ProcessCPUPercent = usage.ProcessCPUPercent
		sample.ProcessMemoryMB = usage.ProcessMemoryMB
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

func (c *planCollector) stats(elapsed time.Duration, samples []Sample, stopped bool, fallbackMax int) *Stats {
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
		Bytes: c.bytes, Assertions: c.assertions, AssertionFailed: c.assertionFailed,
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
	if st.MaxConcurrency == 0 {
		st.MaxConcurrency = fallbackMax
	}
	for _, id := range c.reqOrder {
		rc := c.byReq[id]
		if rc == nil {
			continue
		}
		lat := append([]time.Duration(nil), rc.latencies...)
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		rs := RequestStats{
			ID: rc.id, Name: rc.name,
			Total: rc.requests, OK: rc.ok, Failed: rc.failed,
			Assertions: rc.assertions, AssertionFailed: rc.assertionFailed,
			Min: percentile(lat, 0), Avg: averageDuration(lat), Max: percentile(lat, 100),
			P50: percentile(lat, 50), P90: percentile(lat, 90),
			P95: percentile(lat, 95), P99: percentile(lat, 99),
			StatusCodes: cloneIntMap(rc.statusCodes), ErrorKinds: cloneStringIntMap(rc.errorKinds),
		}
		if elapsed > 0 {
			rs.RPS = float64(rc.requests) / elapsed.Seconds()
		}
		st.PerRequest = append(st.PerRequest, rs)
	}
	return st
}

func averageDuration(lat []time.Duration) time.Duration {
	if len(lat) == 0 {
		return 0
	}
	var sum time.Duration
	for _, v := range lat {
		sum += v
	}
	return sum / time.Duration(len(lat))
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

// newPerfTransport 为一次压测创建共享连接池。压测必须复用长连接：如果每次请求都
// 新建 http.Transport，连接会残留到 idle 超时，高并发下很快耗尽本地临时端口，
// 表现为大量 "dial tcp ... bind: An operation on a socket could not be performed"。
func newPerfTransport(concurrency int) *http.Transport {
	if concurrency < 1 {
		concurrency = 1
	}
	maxIdle := max(64, concurrency*2)
	return &http.Transport{
		MaxIdleConns:        maxIdle,
		MaxIdleConnsPerHost: maxIdle,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}
}

// ScenarioRequest 是压测场景里的一个请求副本。
type ScenarioRequest struct {
	ID       string
	Name     string
	Request  *model.Request
	Timer    time.Duration
	Validate func(res *httpx.Result) error
	// Scope 是该请求使用的变量作用域；为空时用 RunScenario 传入的公共 scope。
	Scope map[string]string
}

// ScenarioGroup 是一个用户组：独立负载配置 + 按顺序执行的请求列表。
type ScenarioGroup struct {
	Name     string
	Config   Config
	Requests []ScenarioRequest
}

// RunScenario 执行完整压测场景：可以包含多个用户组，每组并发执行自己的请求列表。
// 执行方式由每个组的 Config 决定：
//   - Duration > 0 且 Loops <= 0：按时间压，持续到时间结束；
//   - Loops > 0：每个虚拟用户把该组请求顺序执行 Loops 轮（循环次数模式）；
//   - 两者都设置时以先到者结束。
func RunScenario(ctx context.Context, groups []ScenarioGroup, scope map[string]string, onProgress func(Progress)) (*Stats, error) {
	if len(groups) == 0 {
		return nil, errors.New("没有可运行的压测场景")
	}
	runnable := make([]ScenarioGroup, 0, len(groups))
	maxConcurrency := 1
	sampleEvery := time.Second
	for _, g := range groups {
		cfg, err := normalizeScenarioConfig(g.Config)
		if err != nil {
			if g.Name != "" {
				return nil, fmt.Errorf("用户组 %q: %w", g.Name, err)
			}
			return nil, err
		}
		reqs := make([]ScenarioRequest, 0, len(g.Requests))
		for _, r := range g.Requests {
			if r.Request != nil {
				reqs = append(reqs, r)
			}
		}
		if len(reqs) == 0 {
			continue
		}
		g.Config, g.Requests = cfg, reqs
		runnable = append(runnable, g)
		if cfg.Concurrency > maxConcurrency {
			maxConcurrency = cfg.Concurrency
		}
		if cfg.SampleEvery > 0 && cfg.SampleEvery < sampleEvery {
			sampleEvery = cfg.SampleEvery
		}
	}
	if len(runnable) == 0 {
		return nil, errors.New("没有可运行的请求，请先添加并启用请求")
	}

	started := time.Now()
	collector := &planCollector{
		statusCodes: make(map[int]int),
		errorKinds:  make(map[string]int),
		resources:   newResourceSampler(),
	}
	for gi := range runnable {
		for ri := range runnable[gi].Requests {
			req := &runnable[gi].Requests[ri]
			if req.ID == "" {
				req.ID = req.Name
			}
			collector.initRequest(req.ID, req.Name)
		}
	}
	transport := newPerfTransport(maxConcurrency)
	defer transport.CloseIdleConnections()

	var wg sync.WaitGroup
	for _, g := range runnable {
		g := g
		groupCtx := ctx
		var cancel context.CancelFunc
		if g.Config.Duration > 0 {
			groupCtx, cancel = context.WithTimeout(ctx, g.Config.Duration)
			defer cancel()
		}
		for id := 0; id < g.Config.Concurrency; id++ {
			id := id
			wg.Add(1)
			go func() {
				defer wg.Done()
				runScenarioWorker(groupCtx, started, g, id, scope, collector, transport)
			}()
		}
	}

	activeAt := func(elapsed time.Duration) int {
		total := 0
		for _, g := range runnable {
			if g.Config.Duration > 0 && elapsed >= g.Config.Duration {
				continue
			}
			if g.Config.Loops > 0 && g.Config.Duration <= 0 {
				total += g.Config.Concurrency
				continue
			}
			total += targetConcurrency(g.Config, elapsed)
		}
		return total
	}
	done := make(chan struct{})
	var samples []Sample
	var sampleMu sync.Mutex
	var sampler sync.WaitGroup
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		ticker := time.NewTicker(sampleEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				collector.takeSample(started, activeAt, false, &samples, &sampleMu, onProgress)
			case <-done:
				return
			}
		}
	}()

	wg.Wait()
	close(done)
	sampler.Wait()
	collector.takeSample(started, activeAt, true, &samples, &sampleMu, onProgress)
	elapsed := time.Since(started)

	maxWorkers := 0
	for _, g := range runnable {
		maxWorkers += g.Config.Concurrency
	}
	return collector.stats(elapsed, samples, ctx.Err() != nil, maxWorkers), nil
}

func normalizeScenarioConfig(cfg Config) (Config, error) {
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
		return cfg, errors.New("未知的压测模式：" + cfg.Mode)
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
	if cfg.Duration <= 0 && cfg.Loops <= 0 {
		return cfg, errors.New("需要设置持续时间或循环次数")
	}
	return cfg, nil
}

func runScenarioWorker(ctx context.Context, started time.Time, g ScenarioGroup, id int, scope map[string]string, c *planCollector, transport http.RoundTripper) {
	timeMode := g.Config.Loops <= 0 && g.Config.Duration > 0
	if timeMode {
		for {
			if ctx.Err() != nil {
				return
			}
			if id >= targetConcurrency(g.Config, time.Since(started)) {
				if !sleepCtx(ctx, 20*time.Millisecond) {
					return
				}
				continue
			}
			if !runScenarioIteration(ctx, g, scope, c, transport) {
				return
			}
		}
	}
	loops := g.Config.Loops
	if loops <= 0 {
		loops = 1
	}
	for i := 0; i < loops; i++ {
		if ctx.Err() != nil {
			return
		}
		if !runScenarioIteration(ctx, g, scope, c, transport) {
			return
		}
	}
}

func runScenarioIteration(ctx context.Context, g ScenarioGroup, scope map[string]string, c *planCollector, transport http.RoundTripper) bool {
	for _, step := range g.Requests {
		if ctx.Err() != nil {
			return false
		}
		if step.Timer > 0 && !sleepCtx(ctx, step.Timer) {
			return false
		}
		begin := time.Now()
		reqScope := step.Scope
		if reqScope == nil {
			reqScope = scope
		}
		res, err := httpx.Send(ctx, step.Request, reqScope, httpx.Options{Timeout: g.Config.Timeout, Transport: transport})
		latency := time.Since(begin)
		if err != nil && ctx.Err() != nil {
			return false
		}
		hadAssertion := step.Validate != nil
		var assertionErr error
		if err == nil && hadAssertion {
			assertionErr = step.Validate(res)
		}
		c.record(step.ID, step.Name, res, err, assertionErr, hadAssertion && err == nil && res != nil, latency)
		if g.Config.ThinkTime > 0 && !sleepCtx(ctx, g.Config.ThinkTime) {
			return false
		}
	}
	return true
}
