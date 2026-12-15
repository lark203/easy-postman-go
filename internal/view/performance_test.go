package view

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
	"easy-postman-go/internal/perfplan"
)

func TestPerformancePageRendersScenarioControls(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	tt := ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{
		"压测场景", "测试计划", "用户组 1", "负载配置", "线程模式", "执行方式",
		"循环次数", "持续时间（秒）", "超时（秒）", "请求间隔（毫秒）",
		"添加请求", "添加当前请求", "添加用户组", "删除用户组",
		"快速设置", "快速", "标准", "阶梯", "高压",
	} {
		if !tt.HasText(want) {
			t.Errorf("性能测试页缺少 %q, texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("保存计划") || tt.HasText("加载计划") {
		t.Errorf("场景应自动保存，不应再出现手动保存/加载计划按钮")
	}
}

func TestPerformancePresetButtons(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	g := &app.perfPlan.Groups[0]
	tt := ui.NewTester(app.View, 1200, 900)
	if err := tt.Click("阶梯"); err != nil {
		t.Fatalf("点击阶梯快速设置失败: %v", err)
	}
	tt.Frame()
	if g.Mode != "阶梯加压" || g.Concurrency != "40" || g.Execution != perfplan.ExecutionTime {
		t.Errorf("阶梯快速设置未应用: mode=%q concurrency=%q execution=%q", g.Mode, g.Concurrency, g.Execution)
	}
	if err := tt.Click("高压"); err != nil {
		t.Fatalf("点击高压快速设置失败: %v", err)
	}
	tt.Frame()
	if g.Mode != "固定线程数" || g.Concurrency != "100" || g.Duration != "60" {
		t.Errorf("高压快速设置未应用: mode=%q concurrency=%q duration=%q", g.Mode, g.Concurrency, g.Duration)
	}
}

// 右侧面板展开、场景栏拉到最宽时，快速设置按钮应换行，不能溢出负载配置卡片。
func TestPerformancePresetButtonsWrapInNarrowPanel(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.perfSel = "group:" + app.perfPlan.Groups[0].ID
	app.perfSideW = 460
	app.rightPanel = 1
	tt := ui.NewTester(app.View, 1000, 640)
	card, ok := tt.Find("压测分区:负载配置")
	if !ok {
		t.Fatalf("找不到负载配置卡片, texts=%q", tt.Texts())
	}
	if app.perfSideW > 310.5 {
		t.Errorf("右侧面板展开时应限制场景栏宽度，实际 %.1f", app.perfSideW)
	}
	if card.W < 240 {
		t.Errorf("负载配置卡片被挤得过窄: %.1f", card.W)
	}
	for _, name := range []string{"快速", "标准", "阶梯", "高压"} {
		btn, ok := tt.Find(name)
		if !ok {
			t.Errorf("找不到快速设置按钮 %q", name)
			continue
		}
		if btn.X < card.X-1 || btn.X+btn.W > card.X+card.W+1 {
			t.Errorf("快速设置按钮 %q 超出父卡片: btn=%+v card=%+v", name, btn, card)
		}
	}
}

func TestPerformanceModeSpecificFields(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.perfPlan.Groups[0].Mode = "阶梯加压"
	if tt := ui.NewTester(app.View, 1200, 900); !tt.HasText("阶梯数") {
		t.Errorf("阶梯模式应显示阶梯数字段")
	}
	app.perfPlan.Groups[0].Mode = "尖峰"
	if tt := ui.NewTester(app.View, 1200, 900); !tt.HasText("基准并发") {
		t.Errorf("尖峰模式应显示基准并发字段")
	}
}

func TestPerfConfigFromGroup(t *testing.T) {
	app := envURLApp(t)
	g := &app.perfPlan.Groups[0]
	g.Concurrency = "25"
	g.Duration = "12"
	g.Timeout = "9"
	g.ThinkMS = "100"
	g.Mode = "阶梯加压"
	g.Steps = "4"
	cfg, err := perfConfigFromGroup(g)
	if err != nil {
		t.Fatalf("解析时间模式失败: %v", err)
	}
	if cfg.Mode != perf.ModeStep || cfg.Concurrency != 25 || cfg.Duration != 12*time.Second ||
		cfg.Timeout != 9*time.Second || cfg.ThinkTime != 100*time.Millisecond || cfg.Steps != 4 {
		t.Errorf("时间模式配置解析错误: %+v", cfg)
	}
	g.Execution = perfplan.ExecutionLoops
	g.Loops = "3"
	cfg, err = perfConfigFromGroup(g)
	if err != nil {
		t.Fatalf("解析循环模式失败: %v", err)
	}
	if cfg.Loops != 3 || cfg.Duration != 0 {
		t.Errorf("循环次数模式配置错误: %+v", cfg)
	}
	g.Execution = perfplan.ExecutionTime
	g.Mode = "尖峰"
	g.Baseline = "5"
	cfg, err = perfConfigFromGroup(g)
	if err != nil || cfg.Mode != perf.ModeSpike || cfg.Baseline != 5 {
		t.Errorf("尖峰配置解析错误: cfg=%+v err=%v", cfg, err)
	}
	g.Baseline = "99"
	if _, err := perfConfigFromGroup(g); err == nil {
		t.Errorf("基准并发大于并发数应报错")
	}
	g.Mode = "固定线程数"
	g.Concurrency = "abc"
	if _, err := perfConfigFromGroup(g); err == nil {
		t.Errorf("非整数并发应报错")
	}
}

func TestPerformanceScenarioAutoSaveAndRestore(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	if len(app.perfPlan.Groups) != 1 {
		t.Fatalf("默认场景应有一个用户组: %+v", app.perfPlan)
	}
	if len(app.perfPlan.Groups[0].Requests) == 0 {
		app.addPerfCurrentToGroup(app.perfPlan.Groups[0].ID)
		app.perfSel = "group:" + app.perfPlan.Groups[0].ID
	}
	g := &app.perfPlan.Groups[0]
	g.Mode = "阶梯加压"
	g.Concurrency = "40"
	g.Duration = "30"
	g.Steps = "6"
	g.Execution = perfplan.ExecutionLoops
	g.Loops = "5"
	g.Timeout = "15"
	g.ThinkMS = "50"
	r := &g.Requests[0]
	r.Name = "压测登录"
	r.TimerMS = "100"
	r.Assertion = "pm.test('ok', function () {});"

	app.perfCheckedAt = time.Time{}
	app.syncPerfPersist()
	app2 := New(reopenWS(t, app))
	if len(app2.perfPlan.Groups) != 1 || len(app2.perfPlan.Groups[0].Requests) != 1 {
		t.Fatalf("重启后场景结构丢失: %+v", app2.perfPlan)
	}
	g2 := &app2.perfPlan.Groups[0]
	if g2.Mode != "阶梯加压" || g2.Concurrency != "40" || g2.Execution != perfplan.ExecutionLoops ||
		g2.Loops != "5" || g2.ThinkMS != "50" {
		t.Errorf("重启后用户组配置未恢复: %+v", g2)
	}
	r2 := &g2.Requests[0]
	if r2.Name != "压测登录" || r2.TimerMS != "100" || r2.Assertion != "pm.test('ok', function () {});" {
		t.Errorf("重启后请求副本配置未恢复: %+v", r2)
	}
}

func TestPerformanceAddGroupAndCurrentRequest(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.addPerfGroup()
	if len(app.perfPlan.Groups) != 2 {
		t.Fatalf("添加用户组后组数 = %d", len(app.perfPlan.Groups))
	}
	g2 := &app.perfPlan.Groups[1]
	if len(g2.Requests) != 0 {
		t.Fatalf("新用户组应为空")
	}
	app.addPerfCurrentToGroup(g2.ID)
	if len(g2.Requests) != 1 {
		t.Fatalf("添加当前请求后组内请求数 = %d", len(g2.Requests))
	}
	r := g2.Requests[0]
	if r.SourceID != "r1" || r.Request.URL != "{{base}}/users" {
		t.Errorf("请求副本应保留来源与原始 URL: %+v", r)
	}
	if !strings.HasPrefix(app.perfSel, "req:") {
		t.Errorf("添加后应选中所加请求，实际选择 %q", app.perfSel)
	}
}

func TestPerformancePickerAddsCopies(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.addPerfGroup()
	gid := app.perfPlan.Groups[1].ID
	app.openPerfPick(gid)
	if !app.perfPickOpen {
		t.Fatalf("应打开添加请求弹窗")
	}
	var targetKey string
	app.ws.Walk(func(n *model.Node) {
		if targetKey == "" && n.IsRequest() {
			targetKey = nodeKey(n)
		}
	})
	if targetKey == "" {
		t.Fatalf("测试工作区里没有请求")
	}
	app.perfPickSel[targetKey] = true
	app.confirmPerfPick()
	if app.perfPickOpen {
		t.Errorf("确认后弹窗应关闭")
	}
	if len(app.perfPlan.Groups[1].Requests) != 1 {
		t.Fatalf("勾选请求后应添加一个副本，实际 %d", len(app.perfPlan.Groups[1].Requests))
	}
	if app.perfPlan.Groups[1].Requests[0].SourceID != "r1" {
		t.Errorf("副本 SourceID 错误: %+v", app.perfPlan.Groups[1].Requests[0])
	}
}

func TestPerformanceAssertionDialogState(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	if len(app.perfPlan.Groups[0].Requests) == 0 {
		app.addPerfCurrentToGroup(app.perfPlan.Groups[0].ID)
	}
	r := &app.perfPlan.Groups[0].Requests[0]
	app.openPerfAssertion(r, true)
	if !app.perfAssertOpen || strings.TrimSpace(app.perfAssertText) == "" {
		t.Fatalf("添加断言应打开编辑并预填默认断言")
	}
	app.perfAssertText = "pm.test('x', function () {});"
	app.savePerfAssertion()
	if app.perfAssertOpen || r.Assertion != "pm.test('x', function () {});" {
		t.Errorf("断言保存失败: open=%v assertion=%q", app.perfAssertOpen, r.Assertion)
	}
}

func TestPerformanceReportTrendAndResultTreeRender(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	samples := []perf.Sample{
		{At: time.Second, Requests: 10, OK: 10, RPS: 10, ErrorRate: 0, Active: 5, P50: 10 * time.Millisecond, P95: 20 * time.Millisecond, P99: 30 * time.Millisecond, CPUPercent: 12.5, MemPercent: 40, MemUsedMB: 8192, ProcessCPUPercent: 4, ProcessMemoryMB: 120},
		{At: 2 * time.Second, Requests: 12, OK: 10, Failed: 2, RPS: 12, ErrorRate: 16.7, Active: 5, P50: 12 * time.Millisecond, P95: 30 * time.Millisecond, P99: 45 * time.Millisecond, CPUPercent: 25, MemPercent: 42, MemUsedMB: 8600, ProcessCPUPercent: 8, ProcessMemoryMB: 140},
	}
	app.perfStats = &perf.Stats{
		Total: 120, OK: 118, Failed: 2, Elapsed: 2 * time.Second, RPS: 59,
		P50: 10 * time.Millisecond, P90: 15 * time.Millisecond, P95: 30 * time.Millisecond, P99: 40 * time.Millisecond,
		Min: 5 * time.Millisecond, Avg: 12 * time.Millisecond, Max: 60 * time.Millisecond, AvgTTFB: 8 * time.Millisecond,
		Bytes: 4096, Throughput: 2048, MaxConcurrency: 8,
		StatusCodes:     map[int]int{200: 118, 500: 2},
		ErrorKinds:      map[string]int{"请求超时": 2},
		Samples:         samples,
		Assertions:      4,
		AssertionFailed: 1,
		PerRequest: []perf.RequestStats{
			{ID: "r1", Name: "登录", Total: 60, OK: 59, Failed: 1, Assertions: 2, AssertionFailed: 1, RPS: 30, Min: 5 * time.Millisecond, Avg: 10 * time.Millisecond, Max: 50 * time.Millisecond, P90: 15 * time.Millisecond, P95: 25 * time.Millisecond, P99: 40 * time.Millisecond},
			{ID: "r2", Name: "列表", Total: 60, OK: 59, Failed: 1, Assertions: 2, AssertionFailed: 0, RPS: 30, Min: 5 * time.Millisecond, Avg: 14 * time.Millisecond, Max: 60 * time.Millisecond, P90: 20 * time.Millisecond, P95: 30 * time.Millisecond, P99: 45 * time.Millisecond},
		},
	}
	app.perfSamples = samples
	app.perfFinished = time.Now()
	app.perfRunSummary = app.perfScenarioSummary()

	app.perfTab = 0
	tt := ui.NewTester(app.View, 1200, 900)
	if !tt.HasText("吞吐与错误趋势") || !tt.HasText("延迟趋势") || !tt.HasText("资源使用趋势") {
		t.Errorf("趋势页缺少图表: texts=%q", tt.Texts())
	}

	app.perfTab = 1
	tt = ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{"性能报告", "总请求", "延迟分布", "状态码分布", "错误分布", "请求超时", "4.0 KB",
		"API 结果明细", "登录", "列表", "断言失败", "断言通过率", "系统平均 CPU", "进程峰值内存"} {
		if !tt.HasText(want) {
			t.Errorf("报告页缺少 %q, texts=%q", want, tt.Texts())
		}
	}

	app.perfTab = 2
	tt = ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{"压测计划", "用户组 1", "执行结果", "状态码 200", "请求超时"} {
		if !tt.HasText(want) {
			t.Errorf("结果树缺少 %q, texts=%q", want, tt.Texts())
		}
	}
}

// API 结果明细表应铺满可用宽度：名称列吸收剩余空间，最后一列贴近表格右侧。
func TestPerfAPITableColumnsFillWidth(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.perfStats = &perf.Stats{
		Total: 10, OK: 10, Elapsed: time.Second, RPS: 10,
		PerRequest: []perf.RequestStats{{
			ID: "r1", Name: "验证json", Total: 10, OK: 10, RPS: 10,
			Min: time.Millisecond, Avg: 2 * time.Millisecond, Max: 3 * time.Millisecond,
			P90: 2 * time.Millisecond, P95: 2 * time.Millisecond, P99: 3 * time.Millisecond,
		}},
	}
	app.perfTab = 1
	tt := ui.NewTester(app.View, 1600, 900)
	table, ok := tt.Find("性能 API 结果表")
	if !ok {
		t.Fatalf("找不到性能 API 结果表")
	}
	p99, ok := tt.Find("P99")
	if !ok {
		t.Fatalf("找不到 API 结果表的 P99 列标题")
	}
	if gap := table.X + table.W - (p99.X + p99.W); gap > 120 {
		t.Errorf("API 结果表右侧仍有 %.1f DIP 空白，列未铺满表格", gap)
	}
}

func TestBuildPerfScenarioFromGroups(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	if len(app.perfPlan.Groups[0].Requests) == 0 {
		app.addPerfCurrentToGroup(app.perfPlan.Groups[0].ID)
	}
	g := &app.perfPlan.Groups[0]
	g.Mode = "固定线程数"
	g.Concurrency = "3"
	g.Execution = perfplan.ExecutionLoops
	g.Loops = "2"
	r := &g.Requests[0]
	r.Enabled = true
	r.TimerMS = "5"
	r.Assertion = "pm.test('status is 200', function () {});"
	groups, err := app.buildPerfScenario()
	if err != nil {
		t.Fatalf("buildPerfScenario: %v", err)
	}
	if len(groups) != 1 || groups[0].Config.Concurrency != 3 || groups[0].Config.Loops != 2 {
		t.Fatalf("场景配置错误: %+v", groups)
	}
	if len(groups[0].Requests) != 1 || groups[0].Requests[0].Timer != 5*time.Millisecond ||
		groups[0].Requests[0].Validate == nil {
		t.Errorf("请求副本的定时器/断言未进入引擎场景: %+v", groups[0].Requests)
	}
	r.TimerMS = ""
	groups, err = app.buildPerfScenario()
	if err != nil {
		t.Fatalf("定时器留空不应阻止压测: %v", err)
	}
	if groups[0].Requests[0].Timer != 0 {
		t.Errorf("定时器留空应按 0 处理，实际 %s", groups[0].Requests[0].Timer)
	}
	r.Enabled = false
	if _, err := app.buildPerfScenario(); err == nil {
		t.Errorf("全部请求停用时不应允许开始压测")
	}
}

// 同一用户组内连续添加多个请求时，每个请求必须有独立 ID；否则按 ID 选中时
// 会同时高亮多个请求节点。
func TestPerfRequestIDsUniqueAndSelectionSingle(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	g := &app.perfPlan.Groups[0]
	src := app.Cur().modelRequest()
	r1 := app.perfAppendRequestCopy(g, src, app.Cur().Req.ID)
	r2 := app.perfAppendRequestCopy(g, src, app.Cur().Req.ID)
	if r1.ID == "" || r2.ID == "" || r1.ID == r2.ID {
		t.Fatalf("连续添加的请求 ID 应唯一: %q / %q", r1.ID, r2.ID)
	}
	app.perfSel = "req:" + r1.ID
	tt := ui.NewTester(app.View, 1200, 900)
	if err := tt.Click("压测场景行:req:" + r2.ID); err != nil {
		t.Fatalf("点击第二个请求失败: %v", err)
	}
	tt.Frame()
	if app.perfSel != "req:"+r2.ID {
		t.Errorf("选择第二个请求后 perfSel = %q, 期望 req:%s", app.perfSel, r2.ID)
	}
}
