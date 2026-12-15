package view

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"easy-postman-go/internal/perf"
	"easy-postman-go/internal/perfplan"
)

var perfModes = []string{"固定线程数", "阶梯加压", "爬坡", "尖峰"}

type perfPreset struct {
	Name        string
	Tip         string
	Mode        string
	Concurrency string
	Duration    string
	Steps       string
	Baseline    string
}

var perfPresets = []perfPreset{
	{Name: "快速", Tip: "5 并发 · 10 秒", Mode: "固定线程数", Concurrency: "5", Duration: "10", Steps: "5", Baseline: "2"},
	{Name: "标准", Tip: "20 并发 · 30 秒", Mode: "固定线程数", Concurrency: "20", Duration: "30", Steps: "5", Baseline: "5"},
	{Name: "阶梯", Tip: "6 阶升到 40 并发 · 30 秒", Mode: "阶梯加压", Concurrency: "40", Duration: "30", Steps: "6", Baseline: "10"},
	{Name: "高压", Tip: "100 并发 · 60 秒", Mode: "固定线程数", Concurrency: "100", Duration: "60", Steps: "5", Baseline: "25"},
}

func (a *App) performancePage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		ui.Row(c).Height(46).Padding(8, 10).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			if a.perfRunning {
				if textIconButton(c, iconStop, "停止", false).Clicked() {
					a.stopPerformance()
				}
			} else if textIconButton(c, iconPlay, "运行", true).Clicked() {
				a.runPerformance()
			}
			if iconButton(c, iconSave, "保存计划").Disabled(a.perfRunning).Clicked() {
				a.savePerfPlan()
			}
			if iconButton(c, iconImport, "加载计划").Disabled(a.perfRunning).Clicked() {
				a.loadPerfPlan()
			}
			if iconButton(c, iconRefresh, "重置结果").Clicked() {
				a.resetPerformance()
			}
			ui.Spacer(c)
			a.perfStatusView(c)
		})
		ui.SplitVerticalPercent(c, &a.perfTopPct, func() { a.perfTop(c) }, func() { a.perfBottom(c) }).
			Grow(1).MinHeight(0)
	})
}

func (a *App) perfStatusView(c *ui.Context) {
	t := c.Theme()
	color := t.TextMuted
	if a.perfRunning {
		color = t.Accent
	} else if a.perfRunErr != "" {
		color = t.Danger
	} else if a.perfStats != nil {
		if a.perfStats.Stopped {
			color = t.Warning
		} else {
			color = t.Success
		}
	}
	status := a.perfStatus
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Width(8).Height(8).Radius(4).Background(color)
		ui.Text(c, status).FontSize(11).TextColor(color).SingleLine().Tooltip(status)
	})
}

func (a *App) perfTop(c *ui.Context) {
	t := c.Theme()
	ui.Split(c, &a.sideW, func() {
		ui.Column(c).Fill().MinHeight(0).MinWidth(0).Background(t.Surface).Padding(10, 12).Gap(8).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconGauge).Size(14, 14).TextColor(t.Accent)
				ui.Text(c, "压测场景").FontSize(12).Bold()
				ui.Spacer(c)
				a.perfStateBadge(c)
			})
			ui.Divider(c)
			ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				a.perfScenarioTree(c)
			})
		})
	}, func() {
		ui.Column(c).Fill().MinHeight(0).MinWidth(0).Children(func() {
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
				a.perfConfigForm(c)
			})
		})
	}).SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 260}).Fill().MinHeight(0)
}

func (a *App) perfStateBadge(c *ui.Context) {
	t := c.Theme()
	text, color := "就绪", t.TextMuted
	if a.perfRunning {
		text, color = "运行中", t.Accent
	} else if a.perfRunErr != "" {
		text, color = "参数错误", t.Danger
	} else if a.perfStats != nil {
		if a.perfStats.Stopped {
			text, color = "已停止", t.Warning
		} else {
			text, color = "已完成", t.Success
		}
	}
	ui.RichText(c, panelChipSpan(text, color)).FontSize(10)
}

func (a *App) perfScenarioTree(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		perfTreeRow(c, 0, iconFolder, "Test Plan", "", t.Text)
		if tab := a.Cur(); tab != nil {
			perfTreeRow(c, 1, iconGauge, "线程组", a.perfThreadSummary(), t.Accent)
			ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Width(14)
				target := "压测目标：" + tab.Method + " " + a.displayURL(tab)
				ui.Text(c, target).FontSize(12).TextColor(t.Text).Grow(1).Tooltip(target)
			})
			perfTreeRow(c, 1, iconGlobe, "环境", a.envName, t.TextMuted)
		} else {
			ui.Text(c, "先打开一个请求作为压测目标").FontSize(11).TextColor(t.TextMuted).Padding(4, 0)
		}
		if st := a.perfStats; st != nil {
			color, title := t.Success, "已完成"
			if st.Stopped {
				color, title = t.Warning, "已停止"
			}
			perfTreeRow(c, 1, iconGrid, title, fmt.Sprintf("%d 请求 · %.1f RPS", st.Total, st.RPS), color)
		} else if a.perfRunErr != "" {
			perfTreeRow(c, 1, iconInfo, "运行失败", a.perfRunErr, t.Danger)
		}
		if a.perfPlanMsg != "" {
			ui.Text(c, a.perfPlanMsg).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

func perfTreeRow(c *ui.Context, depth int, ic *ui.SVG, title, detail string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		if depth > 0 {
			ui.Row(c).Width(float32(depth) * 14)
		}
		ui.Icon(c, ic).Size(13, 13).TextColor(color)
		ui.Text(c, title).FontSize(12).TextColor(t.Text).SingleLine()
		if detail != "" {
			ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine().Ellipsis("…").Tooltip(detail)
		}
	})
}

func (a *App) perfThreadSummary() string {
	parts := []string{a.perfMode}
	if v := strings.TrimSpace(a.perfConcurrency); v != "" {
		parts = append(parts, v+" 并发")
	}
	if v := strings.TrimSpace(a.perfDuration); v != "" {
		parts = append(parts, v+" 秒")
	}
	switch a.perfMode {
	case "阶梯加压":
		if v := strings.TrimSpace(a.perfSteps); v != "" {
			parts = append(parts, "阶梯 "+v)
		}
	case "尖峰":
		if v := strings.TrimSpace(a.perfBaseline); v != "" {
			parts = append(parts, "基准 "+v)
		}
	}
	if v := strings.TrimSpace(a.perfThinkMS); v != "" && v != "0" {
		parts = append(parts, "间隔 "+v+"ms")
	}
	return strings.Join(parts, " · ")
}

func (a *App) perfConfigForm(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconGauge).Size(14, 14).TextColor(t.Accent)
			ui.Text(c, "负载配置").FontSize(12).Bold()
			ui.Spacer(c)
			for _, preset := range perfPresets {
				preset := preset
				btn := ui.Button(c, preset.Name).FontSize(10).Tooltip(preset.Tip).Disabled(a.perfRunning)
				if btn.Clicked() {
					a.applyPerfPreset(preset)
				}
			}
		})

		perfFormRow(c, "负载模式", func() {
			ui.Select(c, &a.perfMode, perfModes).Label("压测模式").Width(160).Disabled(a.perfRunning)
		})
		perfFormRow(c, "并发数", func() {
			ui.TextInput(c, &a.perfConcurrency).Label("并发数").FontSize(12).Width(110).Disabled(a.perfRunning)
		})
		perfFormRow(c, "持续时间（秒）", func() {
			ui.TextInput(c, &a.perfDuration).Label("持续时间").FontSize(12).Width(110).Disabled(a.perfRunning)
		})
		perfFormRow(c, "超时（秒）", func() {
			ui.TextInput(c, &a.perfTimeout).Label("请求超时").FontSize(12).Width(110).Disabled(a.perfRunning)
		})
		perfFormRow(c, "请求间隔（毫秒）", func() {
			ui.TextInput(c, &a.perfThinkMS).Label("请求间隔").FontSize(12).Width(110).Disabled(a.perfRunning)
		})
		if a.perfMode == "阶梯加压" {
			perfFormRow(c, "阶梯数", func() {
				ui.TextInput(c, &a.perfSteps).Label("阶梯数").FontSize(12).Width(110).Disabled(a.perfRunning)
			})
		}
		if a.perfMode == "尖峰" {
			perfFormRow(c, "基准并发", func() {
				ui.TextInput(c, &a.perfBaseline).Label("基准并发").FontSize(12).Width(110).Disabled(a.perfRunning)
			})
		}
		ui.Text(c, a.perfModeHint()).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, "每个虚拟用户完成一次请求后等待「请求间隔」再发下一次，0 表示不等待。").FontSize(11).TextColor(t.TextMuted)
		if a.perfPlanMsg != "" {
			ui.Text(c, a.perfPlanMsg).FontSize(11).TextColor(t.TextMuted)
		}
		if a.perfRunErr != "" && !a.perfRunning {
			ui.Text(c, "上次运行失败："+a.perfRunErr).FontSize(11).TextColor(t.Danger)
		}
	})
}

func perfFormRow(c *ui.Context, label string, build func()) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(110).Shrink(0)
		build()
	})
}

func (a *App) perfModeHint() string {
	switch a.perfMode {
	case "阶梯加压":
		return fmt.Sprintf("按 %s 个阶梯逐步升到 %s 并发，总持续 %s 秒。", a.perfSteps, a.perfConcurrency, a.perfDuration)
	case "爬坡":
		return fmt.Sprintf("并发在 %s 秒内从 1 平滑爬升到 %s。", a.perfDuration, a.perfConcurrency)
	case "尖峰":
		return fmt.Sprintf("大部分时间保持 %s 并发，在中间 20%% 时间冲到峰值 %s。", a.perfBaseline, a.perfConcurrency)
	default:
		return fmt.Sprintf("全程保持 %s 并发，持续 %s 秒。", a.perfConcurrency, a.perfDuration)
	}
}

func (a *App) applyPerfPreset(p perfPreset) {
	if a.perfRunning {
		return
	}
	a.perfMode = p.Mode
	a.perfConcurrency = p.Concurrency
	a.perfDuration = p.Duration
	a.perfSteps = p.Steps
	a.perfBaseline = p.Baseline
	a.perfPlanMsg = "已应用预设：" + p.Tip
}

func (a *App) perfBottom(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(4, 10).Gap(10).AlignItems(ui.Center).Children(func() {
			tabStrip(c, &a.perfTab, "趋势", "报告", "结果树")
			ui.Spacer(c)
			if a.perfRunning {
				ui.Text(c, "实时采样中").FontSize(11).TextColor(t.TextMuted)
			}
		})
		switch a.perfTab {
		case 1:
			a.perfReport(c)
		case 2:
			a.perfResultTree(c)
		default:
			a.perfTrend(c)
		}
	})
}

func (a *App) perfSamplesForView() []perf.Sample {
	if len(a.perfSamples) > 0 {
		return a.perfSamples
	}
	if a.perfStats != nil {
		return a.perfStats.Samples
	}
	return nil
}

func (a *App) perfTrend(c *ui.Context) {
	t := c.Theme()
	samples := a.perfSamplesForView()
	if len(samples) == 0 {
		ui.Column(c).Grow(1).MinHeight(0).Center().Gap(8).Children(func() {
			ui.Icon(c, iconGauge).Size(38, 38).TextColor(t.TextMuted)
			ui.Text(c, "运行压测后在这里显示趋势").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "每秒采样一次，展示吞吐、错误率与延迟变化").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	last := samples[len(samples)-1]
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(10).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				perfMetricChip(c, "最近 QPS", fmt.Sprintf("%.1f", last.RPS), t.Accent)
				perfMetricChip(c, "错误率", fmt.Sprintf("%.1f%%", last.ErrorRate), perfErrorColor(last.ErrorRate, t))
				perfMetricChip(c, "P95", perfLatencyText(last.P95), t.Warning)
				perfMetricChip(c, "活跃用户", strconv.Itoa(last.Active), t.Success)
				ui.Spacer(c)
				if a.perfRunning {
					ui.Text(c, "实时更新中").FontSize(11).TextColor(t.TextMuted)
				}
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "显示指标").FontSize(11).TextColor(t.TextMuted)
				ui.Checkbox(c, &a.perfShowRPS, "QPS").FontSize(11)
				ui.Checkbox(c, &a.perfShowErr, "错误率").FontSize(11)
				ui.Checkbox(c, &a.perfShowLatency, "延迟").FontSize(11)
			})

			var left, right []perfChartSeries
			if a.perfShowRPS {
				left = append(left, perfChartSeries{Label: "QPS", Color: t.Accent, Value: func(s perf.Sample) float64 { return s.RPS }})
			}
			if a.perfShowErr {
				series := perfChartSeries{Label: "错误率", Color: t.Danger, Value: func(s perf.Sample) float64 { return s.ErrorRate }}
				if len(left) > 0 {
					series.Right = true
					right = append(right, series)
				} else {
					left = append(left, series)
				}
			}
			if len(left)+len(right) > 0 {
				leftUnit, rightUnit := " RPS", "%"
				if !a.perfShowRPS {
					leftUnit = "%"
				}
				perfChartCard(c, "吞吐与错误趋势", t.Accent, samples, left, right, leftUnit, rightUnit)
			} else {
				ui.Text(c, "已隐藏吞吐与错误曲线").FontSize(11).TextColor(t.TextMuted)
			}
			if a.perfShowLatency {
				latencySeries := []perfChartSeries{
					{Label: "P50", Color: t.Success, Value: func(s perf.Sample) float64 { return ms(s.P50) }},
					{Label: "P95", Color: t.Warning, Value: func(s perf.Sample) float64 { return ms(s.P95) }},
					{Label: "P99", Color: t.Danger, Value: func(s perf.Sample) float64 { return ms(s.P99) }},
				}
				perfChartCard(c, "延迟趋势", t.Warning, samples, latencySeries, nil, " ms", "")
			}
		})
	})
}

func perfErrorColor(rate float64, t *ui.Theme) ui.Color {
	if rate > 0 {
		return t.Danger
	}
	return t.Success
}

func perfRateColor(rate float64, t *ui.Theme) ui.Color {
	switch {
	case rate >= 100:
		return t.Success
	case rate >= 80:
		return t.Warning
	default:
		return t.Danger
	}
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

type perfChartSeries struct {
	Label string
	Color ui.Color
	Value func(perf.Sample) float64
	Right bool
}

func perfChartCard(c *ui.Context, title string, accent ui.Color, samples []perf.Sample, leftSeries, rightSeries []perfChartSeries, leftUnit, rightUnit string) {
	perfCardSection(c, title, accent, func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			for _, s := range append(append([]perfChartSeries{}, leftSeries...), rightSeries...) {
				s := s
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Width(8).Height(8).Radius(4).Background(s.Color)
					ui.Text(c, s.Label).FontSize(11).TextColor(c.Theme().TextMuted)
				})
			}
		})
		perfLinePlot(c, title, samples, leftSeries, rightSeries, leftUnit, rightUnit)
	})
}

func perfLinePlot(c *ui.Context, title string, samples []perf.Sample, leftSeries, rightSeries []perfChartSeries, leftUnit, rightUnit string) {
	t := c.Theme()
	if len(samples) == 0 {
		return
	}
	if len(leftSeries) == 0 && len(rightSeries) > 0 {
		leftSeries, rightSeries = rightSeries, nil
		leftUnit, rightUnit = rightUnit, ""
	}
	if len(leftSeries) == 0 {
		return
	}
	maxLeft, maxRight := 0.0, 0.0
	for _, s := range leftSeries {
		for _, sm := range samples {
			maxLeft = math.Max(maxLeft, s.Value(sm))
		}
	}
	for _, s := range rightSeries {
		for _, sm := range samples {
			maxRight = math.Max(maxRight, s.Value(sm))
		}
	}
	maxLeft = math.Max(maxLeft, 1)
	if len(rightSeries) > 0 {
		maxRight = math.Max(maxRight, 1)
	}
	xMax := samples[len(samples)-1].At.Seconds()
	if xMax < 1 {
		xMax = 1
	}
	xScale := chart.NewLinear(0, xMax).Nice(5)
	xScale.Format = func(v float64) string { return fmt.Sprintf("%.0fs", v) }
	yLeft := chart.NewLinear(0, maxLeft*1.15).Nice(4)
	yLeft.Format = func(v float64) string { return perfAxisLabel(v, leftUnit) }
	yRight := chart.NewLinear(0, maxRight*1.15).Nice(4)
	yRight.Format = func(v float64) string { return perfAxisLabel(v, rightUnit) }
	axes := chart.Axes{Left: yLeft.Ticks(4), Bottom: xScale.Ticks(5)}
	if len(rightSeries) > 0 {
		axes.Right = yRight.Ticks(4)
	}
	chart.Plot(c, axes, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tick := range yLeft.Ticks(4) {
				y := chart.Y(r, tick.At)
				p.Line(r.X, y, r.X+r.W, y, 1, t.Border)
			}
			draw := func(series []perfChartSeries, scale chart.Linear) {
				for _, s := range series {
					xs := make([]float32, len(samples))
					ys := make([]float32, len(samples))
					for i, sm := range samples {
						xs[i] = xScale.At(sm.At.Seconds())
						ys[i] = scale.At(s.Value(sm))
					}
					p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, s.Color)
				}
			}
			draw(leftSeries, yLeft)
			if len(rightSeries) > 0 {
				draw(rightSeries, yRight)
			}
		})
	}).Height(150).Gap(6).Label("性能趋势图:" + title)
}

func perfAxisLabel(v float64, unit string) string {
	if unit == "%" {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.0f%s", v, unit)
}

func perfMetricChip(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(12).Bold().TextColor(color)
	})
}

func perfCardSection(c *ui.Context, title string, accent ui.Color, build func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(6).Padding(9, 12).Background(t.Surface).
		BorderWidth(1).BorderColor(t.Border).Radius(6).Label("压测分区:" + title).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Width(3).Height(12).Radius(2).Background(accent)
			ui.Text(c, title).FontSize(12).Bold().TextColor(t.Text)
		})
		build()
	})
}

func (a *App) perfReport(c *ui.Context) {
	t := c.Theme()
	st := a.perfStats
	if st == nil {
		ui.Column(c).Grow(1).MinHeight(0).Center().Gap(8).Children(func() {
			ui.Icon(c, iconGauge).Size(38, 38).TextColor(t.TextMuted)
			ui.Text(c, "还没有压测报告").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "先点击「运行」完成一次性能测试").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "性能报告").FontSize(13).Bold()
				if !a.perfFinished.IsZero() {
					ui.Text(c, a.perfFinished.Format("2006-01-02 15:04:05")).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Spacer(c)
				if ui.Button(c, "复制报告").Label("复制性能报告").FontSize(11).Clicked() {
					c.WriteClipboard(a.perfReportText())
					a.aboutMsg = "已复制性能报告"
				}
			})
			if a.perfRunSummary != "" {
				ui.Text(c, "计划："+a.perfRunSummary).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(a.perfRunSummary)
			}
			a.perfMetricCards(c, st)
			perfCardSection(c, "延迟分布", t.Warning, func() {
				perfKVRow(c, "最小耗时", perfLatencyText(st.Min), t.Text)
				perfKVRow(c, "平均耗时", perfLatencyText(st.Avg), t.Text)
				perfKVRow(c, "P50", perfLatencyText(st.P50), t.Text)
				perfKVRow(c, "P90", perfLatencyText(st.P90), t.Text)
				perfKVRow(c, "P95", perfLatencyText(st.P95), t.Warning)
				perfKVRow(c, "P99", perfLatencyText(st.P99), t.Danger)
				perfKVRow(c, "最大耗时", perfLatencyText(st.Max), t.Text)
				perfKVRow(c, "平均首字节（TTFB）", perfLatencyText(st.AvgTTFB), t.Text)
			})
			perfStatusCodesCard(c, st)
			perfErrorsCard(c, st)
		})
	})
}

func (a *App) perfMetricCards(c *ui.Context, st *perf.Stats) {
	t := c.Theme()
	rate := 0.0
	if st.Total > 0 {
		rate = float64(st.OK) / float64(st.Total) * 100
	}
	failColor := t.TextMuted
	if st.Failed > 0 {
		failColor = t.Danger
	}
	ui.Row(c).Gap(8).Children(func() {
		perfMetricCard(c, "总请求", strconv.Itoa(st.Total), t.Accent)
		perfMetricCard(c, "成功", strconv.Itoa(st.OK), t.Success)
		perfMetricCard(c, "失败", strconv.Itoa(st.Failed), failColor)
		perfMetricCard(c, "成功率", fmt.Sprintf("%.1f%%", rate), perfRateColor(rate, t))
	})
	ui.Row(c).Gap(8).Children(func() {
		perfMetricCard(c, "吞吐量", fmt.Sprintf("%.1f req/s", st.RPS), t.Accent)
		perfMetricCard(c, "总耗时", perfElapsedText(st.Elapsed), t.Text)
		perfMetricCard(c, "最大并发", strconv.Itoa(st.MaxConcurrency), t.Text)
		perfMetricCard(c, "数据量", humanSize(st.Bytes), t.Text)
	})
	ui.Row(c).Gap(8).Children(func() {
		perfMetricCard(c, "平均耗时", perfLatencyText(st.Avg), t.Text)
		perfMetricCard(c, "P50 延迟", perfLatencyText(st.P50), t.Text)
		perfMetricCard(c, "P95 延迟", perfLatencyText(st.P95), t.Warning)
		perfMetricCard(c, "P99 延迟", perfLatencyText(st.P99), t.Danger)
	})
}

func perfMetricCard(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).Gap(2).Padding(8, 10).Background(t.Surface).
		BorderWidth(1).BorderColor(t.Border).Radius(6).Children(func() {
		ui.Text(c, value).FontSize(15).Bold().TextColor(color).SingleLine().Ellipsis("…").Tooltip(value)
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted).SingleLine()
	})
}

func perfKVRow(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(130).Shrink(0)
		ui.Text(c, value).FontSize(12).TextColor(color).FontWeight(500).Grow(1).Tooltip(value)
	})
}

func perfStatusCodesCard(c *ui.Context, st *perf.Stats) {
	t := c.Theme()
	codes := make([]int, 0, len(st.StatusCodes))
	total := 0
	for code, n := range st.StatusCodes {
		codes = append(codes, code)
		total += n
	}
	sort.Ints(codes)
	perfCardSection(c, "状态码分布", panelTeal(t), func() {
		if len(codes) == 0 {
			panelMuted(c, "暂无响应")
			return
		}
		for _, code := range codes {
			code := code
			n := st.StatusCodes[code]
			pct := 0.0
			if total > 0 {
				pct = float64(n) / float64(total) * 100
			}
			color := statusColor(code, t)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, strconv.Itoa(code)).FontSize(12).Bold().TextColor(color).Width(44).Shrink(0)
				ui.Row(c).Grow(1).Height(6).Radius(3).Background(t.Background).Children(func() {
					ui.Row(c).WidthPercent(float32(pct)).Height(6).Radius(3).Background(color)
				})
				ui.Text(c, fmt.Sprintf("%d · %.1f%%", n, pct)).FontSize(11).TextColor(t.TextMuted).
					Width(90).Shrink(0).TextAlign(ui.End)
			})
		}
	})
}

func perfErrorsCard(c *ui.Context, st *perf.Stats) {
	t := c.Theme()
	type errRow struct {
		msg string
		n   int
	}
	rows := make([]errRow, 0, len(st.ErrorKinds))
	for msg, n := range st.ErrorKinds {
		rows = append(rows, errRow{msg: msg, n: n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].msg < rows[j].msg
	})
	perfCardSection(c, "错误分布", t.Danger, func() {
		if len(rows) == 0 {
			panelMuted(c, "无错误")
			return
		}
		for _, row := range rows {
			row := row
			ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Width(3).Height(12).Radius(2).Background(t.Danger)
				ui.Text(c, row.msg).FontSize(11).TextColor(t.Text).Grow(1).Tooltip(row.msg)
				ui.Text(c, fmt.Sprintf("×%d", row.n)).FontSize(11).TextColor(t.Danger).Shrink(0)
			})
		}
	})
}

func (a *App) perfResultTree(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
		ui.Column(c).Gap(5).Children(func() {
			planSummary := a.perfRunSummary
			if planSummary == "" {
				planSummary = a.perfThreadSummary()
			}
			perfTreeRow(c, 0, iconGauge, "压测计划", planSummary, t.Accent)
			if tab := a.Cur(); tab != nil {
				perfTreeRow(c, 1, iconSend, "目标请求", tab.Method+" "+tab.Title, methodColor(tab.Method))
				ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Row(c).Width(14)
					url := a.displayURL(tab)
					ui.Text(c, url).FontSize(11).TextColor(t.TextMuted).Grow(1).Tooltip(url)
				})
			} else {
				ui.Text(c, "尚未选择请求").FontSize(11).TextColor(t.TextMuted)
			}
			if a.perfRunning {
				perfTreeRow(c, 1, iconClock, "运行中", fmt.Sprintf("%d 请求 · %d 活跃 · %.1f RPS",
					a.perfLive.Total, a.perfLive.Active, a.perfLive.RPS), t.Accent)
			}
			if st := a.perfStats; st != nil {
				title, color := "执行结果", t.Success
				if st.Stopped {
					title, color = "执行已停止", t.Warning
				}
				perfTreeRow(c, 1, iconGrid, title, fmt.Sprintf("%d 请求 · 成功 %d · 失败 %d · %.1f RPS",
					st.Total, st.OK, st.Failed, st.RPS), color)
				perfTreeRow(c, 2, iconClock, "耗时", perfElapsedText(st.Elapsed), t.Text)
				perfTreeRow(c, 2, iconInfo, "P95", perfLatencyText(st.P95), t.Warning)
				codes := make([]int, 0, len(st.StatusCodes))
				for code := range st.StatusCodes {
					codes = append(codes, code)
				}
				sort.Ints(codes)
				for _, code := range codes {
					perfTreeRow(c, 2, iconInfo, fmt.Sprintf("状态码 %d", code), fmt.Sprintf("%d 次", st.StatusCodes[code]), statusColor(code, t))
				}
				for msg, n := range st.ErrorKinds {
					perfTreeRow(c, 2, iconInfo, msg, fmt.Sprintf("×%d", n), t.Danger)
				}
			} else if a.perfRunErr != "" {
				perfTreeRow(c, 1, iconInfo, "运行失败", a.perfRunErr, t.Danger)
			} else if !a.perfRunning {
				ui.Text(c, "尚未运行压测").FontSize(11).TextColor(t.TextMuted).Padding(4, 0)
			}
		})
	})
}

func (a *App) currentPerfPlan() perfplan.Plan {
	return perfplan.Plan{
		Mode:        a.perfMode,
		Concurrency: a.perfConcurrency,
		Duration:    a.perfDuration,
		Steps:       a.perfSteps,
		Baseline:    a.perfBaseline,
		Timeout:     a.perfTimeout,
		ThinkMS:     a.perfThinkMS,
	}
}

func (a *App) applyPerfPlan(p perfplan.Plan) {
	if perfModeKnown(p.Mode) {
		a.perfMode = p.Mode
	}
	if p.Concurrency != "" {
		a.perfConcurrency = p.Concurrency
	}
	if p.Duration != "" {
		a.perfDuration = p.Duration
	}
	if p.Steps != "" {
		a.perfSteps = p.Steps
	}
	if p.Baseline != "" {
		a.perfBaseline = p.Baseline
	}
	if p.Timeout != "" {
		a.perfTimeout = p.Timeout
	}
	if p.ThinkMS != "" {
		a.perfThinkMS = p.ThinkMS
	}
}

func perfModeKnown(mode string) bool {
	for _, v := range perfModes {
		if v == mode {
			return true
		}
	}
	return false
}

func (a *App) savePerfPlan() {
	if a.ws == nil {
		a.perfPlanMsg = "没有工作区，无法保存压测计划"
		return
	}
	if err := perfplan.Save(a.ws.Dir, a.currentPerfPlan()); err != nil {
		a.perfPlanMsg = "保存计划失败：" + err.Error()
		return
	}
	a.perfPlanMsg = "压测计划已保存到当前工作区"
}

func (a *App) loadPerfPlan() {
	if a.ws == nil {
		a.perfPlanMsg = "没有工作区，无法加载压测计划"
		return
	}
	plan, ok, err := perfplan.Load(a.ws.Dir)
	if err != nil {
		a.perfPlanMsg = "读取计划失败：" + err.Error()
		return
	}
	if !ok {
		a.perfPlanMsg = "当前工作区还没有保存的压测计划"
		return
	}
	a.applyPerfPlan(plan)
	a.perfPlanMsg = "已加载保存的压测计划"
}

func (a *App) perfConfigFromFields() (perf.Config, error) {
	concurrency, err := perfIntField(a.perfConcurrency, "并发数", 1, 10000)
	if err != nil {
		return perf.Config{}, err
	}
	duration, err := perfIntField(a.perfDuration, "持续时间（秒）", 1, 86400)
	if err != nil {
		return perf.Config{}, err
	}
	timeout, err := perfIntField(a.perfTimeout, "超时（秒）", 1, 600)
	if err != nil {
		return perf.Config{}, err
	}
	think, err := perfIntField(a.perfThinkMS, "请求间隔（毫秒）", 0, 600000)
	if err != nil {
		return perf.Config{}, err
	}
	cfg := perf.Config{
		Concurrency: concurrency,
		Duration:    time.Duration(duration) * time.Second,
		Timeout:     time.Duration(timeout) * time.Second,
		ThinkTime:   time.Duration(think) * time.Millisecond,
		Mode:        perf.ModeFixed,
	}
	switch a.perfMode {
	case "阶梯加压":
		steps, err := perfIntField(a.perfSteps, "阶梯数", 2, 50)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Mode, cfg.Steps = perf.ModeStep, steps
	case "爬坡":
		cfg.Mode = perf.ModeRamp
	case "尖峰":
		baseline, err := perfIntField(a.perfBaseline, "基准并发", 1, concurrency)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Mode, cfg.Baseline = perf.ModeSpike, baseline
	}
	return cfg, nil
}

func perfIntField(raw, name string, minV, maxV int) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%s不能为空", name)
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%s必须是整数", name)
	}
	if n < minV || n > maxV {
		return 0, fmt.Errorf("%s需在 %d ~ %d 之间", name, minV, maxV)
	}
	return n, nil
}

func (a *App) runPerformance() {
	if a.perfRunning {
		return
	}
	tab := a.Cur()
	if tab == nil {
		a.aboutMsg = "先打开一个请求作为压测目标"
		return
	}
	cfg, err := a.perfConfigFromFields()
	if err != nil {
		a.perfRunErr = err.Error()
		a.perfStatus = "参数错误：" + err.Error()
		return
	}
	win := a.win
	if win == nil {
		a.perfRunErr = "窗口未就绪"
		a.perfStatus = "无法启动压测：窗口未就绪"
		return
	}
	req := tab.modelRequest()
	vars := a.activeVariables()

	a.perfRunning = true
	a.perfRunErr = ""
	a.perfPlanMsg = ""
	a.perfStatus = "运行中…"
	a.perfStats = nil
	a.perfSamples = nil
	a.perfLive = perf.Progress{}
	a.perfStart = time.Now()
	a.perfRunSummary = a.perfThreadSummary()
	a.perfFinished = time.Time{}
	a.perfGen++
	gen := a.perfGen
	ctx, cancel := context.WithCancel(context.Background())
	a.perfCancel = cancel

	go func() {
		defer cancel()
		stats, err := perf.RunPlan(ctx, req, vars, cfg, func(p perf.Progress) {
			win.Update(func() {
				if gen != a.perfGen || !a.perfRunning {
					return
				}
				a.perfLive = p
				a.perfStatus = fmt.Sprintf("运行中 %s · %d 请求 · %d 活跃 · %.1f RPS",
					perfElapsedText(p.Elapsed), p.Total, p.Active, p.RPS)
				if n := len(a.perfSamples); n == 0 || a.perfSamples[n-1].At < p.Sample.At {
					a.perfSamples = append(a.perfSamples, p.Sample)
				}
			})
		})
		win.Update(func() {
			if gen != a.perfGen {
				return
			}
			a.perfRunning = false
			a.perfCancel = nil
			if err != nil {
				a.perfRunErr = err.Error()
				a.perfStatus = "压测失败：" + err.Error()
				return
			}
			a.perfStats = stats
			a.perfSamples = append([]perf.Sample(nil), stats.Samples...)
			a.perfLive = perf.Progress{}
			a.perfFinished = time.Now()
			if stats.Stopped {
				a.perfStatus = fmt.Sprintf("已停止 · %d 请求 · %.1f RPS", stats.Total, stats.RPS)
			} else {
				a.perfStatus = fmt.Sprintf("完成 · %d 请求 · %.1f RPS", stats.Total, stats.RPS)
			}
		})
	}()
}

func (a *App) stopPerformance() {
	if !a.perfRunning {
		return
	}
	if a.perfCancel != nil {
		a.perfCancel()
		a.perfCancel = nil
	}
	a.perfStatus = "正在停止…"
}

func (a *App) resetPerformance() {
	if a.perfCancel != nil {
		a.perfCancel()
		a.perfCancel = nil
	}
	a.perfGen++
	a.perfRunning = false
	a.perfStats = nil
	a.perfSamples = nil
	a.perfLive = perf.Progress{}
	a.perfRunErr = ""
	a.perfPlanMsg = ""
	a.perfRunSummary = ""
	a.perfStatus = "就绪"
	a.perfStart = time.Time{}
	a.perfFinished = time.Time{}
}

func (a *App) perfReportText() string {
	st := a.perfStats
	if st == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("EasyPostman 性能测试报告\n")
	if tab := a.Cur(); tab != nil {
		fmt.Fprintf(&b, "目标: %s %s\n", tab.Method, a.displayURL(tab))
	}
	summary := a.perfRunSummary
	if summary == "" {
		summary = a.perfThreadSummary()
	}
	fmt.Fprintf(&b, "计划: %s\n", summary)
	if !a.perfFinished.IsZero() {
		fmt.Fprintf(&b, "结束时间: %s\n", a.perfFinished.Format("2006-01-02 15:04:05"))
	}
	rate := 0.0
	if st.Total > 0 {
		rate = float64(st.OK) / float64(st.Total) * 100
	}
	fmt.Fprintf(&b, "总请求: %d  成功: %d  失败: %d  成功率: %.1f%%\n", st.Total, st.OK, st.Failed, rate)
	fmt.Fprintf(&b, "总耗时: %s  吞吐: %.1f req/s  数据量: %s\n", perfElapsedText(st.Elapsed), st.RPS, humanSize(st.Bytes))
	fmt.Fprintf(&b, "延迟: 最小=%s 平均=%s P50=%s P90=%s P95=%s P99=%s 最大=%s TTFB=%s\n",
		perfLatencyText(st.Min), perfLatencyText(st.Avg), perfLatencyText(st.P50),
		perfLatencyText(st.P90), perfLatencyText(st.P95), perfLatencyText(st.P99),
		perfLatencyText(st.Max), perfLatencyText(st.AvgTTFB))
	codes := make([]int, 0, len(st.StatusCodes))
	for code := range st.StatusCodes {
		codes = append(codes, code)
	}
	sort.Ints(codes)
	for _, code := range codes {
		fmt.Fprintf(&b, "状态码 %d: %d\n", code, st.StatusCodes[code])
	}
	type errRow struct {
		msg string
		n   int
	}
	rows := make([]errRow, 0, len(st.ErrorKinds))
	for msg, n := range st.ErrorKinds {
		rows = append(rows, errRow{msg, n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].msg < rows[j].msg
	})
	for _, row := range rows {
		fmt.Fprintf(&b, "错误: %s ×%d\n", row.msg, row.n)
	}
	if st.Stopped {
		b.WriteString("状态: 手动停止\n")
	}
	return b.String()
}

func perfLatencyText(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	if d < time.Millisecond {
		return d.Round(time.Microsecond).String()
	}
	return d.Round(time.Millisecond).String()
}

func perfElapsedText(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
