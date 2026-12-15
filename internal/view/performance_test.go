package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/perf"
)

func TestPerformancePageRendersRichControls(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	tt := ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{
		"压测场景", "负载配置", "保存计划", "加载计划", "重置结果",
		"趋势", "报告", "结果树", "负载模式", "并发数", "持续时间（秒）",
		"超时（秒）", "请求间隔（毫秒）", "压测目标：GET https://api.test/users",
	} {
		if !tt.HasText(want) {
			t.Errorf("性能测试页缺少 %q, texts=%q", want, tt.Texts())
		}
	}
	if !tt.HasText("运行") {
		t.Errorf("性能测试页缺少运行按钮")
	}
}

func TestPerformanceModeSpecificFields(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	app.perfMode = "阶梯加压"
	if tt := ui.NewTester(app.View, 1200, 900); !tt.HasText("阶梯数") {
		t.Errorf("阶梯模式应显示阶梯数字段")
	}
	app.perfMode = "尖峰"
	if tt := ui.NewTester(app.View, 1200, 900); !tt.HasText("基准并发") {
		t.Errorf("尖峰模式应显示基准并发字段")
	}
}

func TestPerformancePlanSaveLoadAndRestore(t *testing.T) {
	app := funcTestWS(t)
	app.perfMode = "阶梯加压"
	app.perfConcurrency = "80"
	app.perfDuration = "45"
	app.perfSteps = "8"
	app.perfBaseline = "12"
	app.perfTimeout = "15"
	app.perfThinkMS = "25"
	app.savePerfPlan()

	app.perfMode = "固定线程数"
	app.perfConcurrency = "3"
	app.perfDuration = "1"
	app.perfSteps = "2"
	app.perfBaseline = "1"
	app.perfTimeout = "5"
	app.perfThinkMS = "0"
	app.loadPerfPlan()
	if app.perfMode != "阶梯加压" || app.perfConcurrency != "80" || app.perfDuration != "45" ||
		app.perfSteps != "8" || app.perfBaseline != "12" || app.perfTimeout != "15" || app.perfThinkMS != "25" {
		t.Errorf("加载计划未恢复参数: mode=%q c=%q d=%q steps=%q base=%q timeout=%q think=%q",
			app.perfMode, app.perfConcurrency, app.perfDuration, app.perfSteps, app.perfBaseline, app.perfTimeout, app.perfThinkMS)
	}
	app2 := New(reopenWS(t, app))
	if app2.perfMode != "阶梯加压" || app2.perfConcurrency != "80" {
		t.Errorf("重启后未自动恢复压测计划: %+v", app2.currentPerfPlan())
	}
}

func TestPerfConfigFromFields(t *testing.T) {
	app := funcTestWS(t)
	app.perfConcurrency = "25"
	app.perfDuration = "12"
	app.perfTimeout = "9"
	app.perfThinkMS = "100"
	app.perfMode = "阶梯加压"
	app.perfSteps = "4"
	cfg, err := app.perfConfigFromFields()
	if err != nil {
		t.Fatalf("解析阶梯配置失败: %v", err)
	}
	if cfg.Mode != perf.ModeStep || cfg.Concurrency != 25 || cfg.Duration != 12*time.Second ||
		cfg.Timeout != 9*time.Second || cfg.ThinkTime != 100*time.Millisecond || cfg.Steps != 4 {
		t.Errorf("阶梯配置解析错误: %+v", cfg)
	}
	app.perfMode = "尖峰"
	app.perfBaseline = "5"
	cfg, err = app.perfConfigFromFields()
	if err != nil || cfg.Mode != perf.ModeSpike || cfg.Baseline != 5 {
		t.Errorf("尖峰配置解析错误: cfg=%+v err=%v", cfg, err)
	}
	app.perfBaseline = "99"
	if _, err := app.perfConfigFromFields(); err == nil {
		t.Errorf("基准并发大于并发数应报错")
	}
	app.perfMode = "固定线程数"
	app.perfConcurrency = "abc"
	if _, err := app.perfConfigFromFields(); err == nil {
		t.Errorf("非整数并发应报错")
	}
}

func TestPerformanceReportTrendAndResultTreeRender(t *testing.T) {
	app := envURLApp(t)
	app.page = PagePerformance
	samples := []perf.Sample{
		{At: time.Second, Requests: 10, OK: 10, RPS: 10, ErrorRate: 0, Active: 5, P50: 10 * time.Millisecond, P95: 20 * time.Millisecond, P99: 30 * time.Millisecond},
		{At: 2 * time.Second, Requests: 12, OK: 10, Failed: 2, RPS: 12, ErrorRate: 16.7, Active: 5, P50: 12 * time.Millisecond, P95: 30 * time.Millisecond, P99: 45 * time.Millisecond},
	}
	app.perfStats = &perf.Stats{
		Total: 120, OK: 118, Failed: 2, Elapsed: 2 * time.Second, RPS: 59,
		P50: 10 * time.Millisecond, P90: 15 * time.Millisecond, P95: 30 * time.Millisecond, P99: 40 * time.Millisecond,
		Min: 5 * time.Millisecond, Avg: 12 * time.Millisecond, Max: 60 * time.Millisecond, AvgTTFB: 8 * time.Millisecond,
		Bytes: 4096, Throughput: 2048, MaxConcurrency: 8,
		StatusCodes: map[int]int{200: 118, 500: 2},
		ErrorKinds:  map[string]int{"请求超时": 2},
		Samples:     samples,
	}
	app.perfSamples = samples
	app.perfFinished = time.Now()

	app.perfTab = 0
	tt := ui.NewTester(app.View, 1200, 900)
	if !tt.HasText("吞吐与错误趋势") || !tt.HasText("延迟趋势") {
		t.Errorf("趋势页缺少图表: texts=%q", tt.Texts())
	}

	app.perfTab = 1
	tt = ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{"性能报告", "总请求", "延迟分布", "状态码分布", "错误分布", "请求超时", "4.0 KB"} {
		if !tt.HasText(want) {
			t.Errorf("报告页缺少 %q, texts=%q", want, tt.Texts())
		}
	}

	app.perfTab = 2
	tt = ui.NewTester(app.View, 1200, 900)
	for _, want := range []string{"压测计划", "目标请求", "执行结果", "状态码 200", "请求超时"} {
		if !tt.HasText(want) {
			t.Errorf("结果树缺少 %q, texts=%q", want, tt.Texts())
		}
	}
}
