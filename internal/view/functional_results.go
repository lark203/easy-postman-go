package view

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// funcResultsPane 对齐 Java 版「执行结果」：左侧执行历史树（根节点 / 迭代 / 请求），
// 右侧按选中节点显示执行概览、迭代详情或请求详情五页签。
func (a *App) funcResultsPane(c *ui.Context) {
	t := c.Theme()
	if a.funcHistory == nil || len(a.funcHistory.Iterations) == 0 {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconFlask).Size(44, 44).TextColor(t.TextMuted)
			ui.Text(c, "还没有运行记录").FontSize(13).Bold().TextColor(t.TextMuted)
			ui.Text(c, "在「请求配置」里勾选请求后，点工具栏的运行按钮").
				FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	ui.Split(c, &a.funcResultSplit, func() {
		a.funcHistoryTree(c)
	}, func() {
		a.funcResultDetail(c)
	}).SplitLimits(ui.SplitLimits{FirstMin: 170, FirstMax: 300}).Grow(1).MinHeight(0)
}

// funcHistoryTree 左侧执行历史树：根节点为汇总，迭代节点下挂每条请求。
func (a *App) funcHistoryTree(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Height(34).Padding(0, 10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "执行历史").FontSize(12).Bold()
			ui.Spacer(c)
			if iconButton(c, iconRefresh, "刷新结果").Clicked() {
				a.funcResultSel = "root"
			}
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(4).Children(func() {
			ui.Tree(c, func() {
				rootOpen := true
				if v, ok := a.funcTreeOpen["root"]; ok {
					rootOpen = v
				}
				label := fmt.Sprintf("%d 轮迭代，总耗时 %s",
					len(a.funcHistory.Iterations),
					a.funcHistory.End.Sub(a.funcHistory.Start).Round(time.Millisecond))
				root := ui.TreeItem(c, label, &rootOpen, func() {
					for ii := range a.funcHistory.Iterations {
						a.funcIterNode(c, ii)
					}
				})
				a.funcTreeOpen["root"] = rootOpen
				if root.Clicked() {
					a.funcResultSel = "root"
				}
			})
		})
	})
}

// funcIterNode 渲染一轮迭代及其请求结果。
func (a *App) funcIterNode(c *ui.Context, ii int) {
	it := a.funcHistory.Iterations[ii]
	pass := 0
	for _, r := range it.Results {
		if r.Assertion == funcAssertPass {
			pass++
		}
	}
	key := fmt.Sprintf("iter:%d", ii)
	open := true
	if v, ok := a.funcTreeOpen[key]; ok {
		open = v
	}
	label := fmt.Sprintf("第 %d 轮 (%d/%d 通过, %s)", ii+1, pass, len(it.Results),
		it.End.Sub(it.Start).Round(time.Millisecond))
	node := ui.TreeItem(c, label, &open, func() {
		for ri := range it.Results {
			r := it.Results[ri]
			mark := "○"
			switch r.Assertion {
			case funcAssertPass, funcAssertFail:
				mark = "●"
			}
			child := ui.TreeItem(c, fmt.Sprintf("%s %s | %d", mark, r.Name, r.Status), nil, nil)
			if child.Clicked() {
				a.funcResultSel = fmt.Sprintf("req:%d:%d", ii, ri)
				a.funcDetailTab = 0
			}
		}
	})
	a.funcTreeOpen[key] = open
	if node.Clicked() {
		a.funcResultSel = fmt.Sprintf("iter:%d", ii)
	}
}

// funcResultDetail 右侧详情：按选中节点分派到概览 / 迭代 / 请求详情。
func (a *App) funcResultDetail(c *ui.Context) {
	sel := a.funcResultSel
	if sel == "" {
		sel = "root"
	}
	switch {
	case strings.HasPrefix(sel, "req:"):
		parts := strings.Split(sel, ":")
		if len(parts) == 3 {
			ii, _ := strconv.Atoi(parts[1])
			ri, _ := strconv.Atoi(parts[2])
			if ii >= 0 && ii < len(a.funcHistory.Iterations) && ri >= 0 && ri < len(a.funcHistory.Iterations[ii].Results) {
				a.funcRequestDetail(c, &a.funcHistory.Iterations[ii].Results[ri])
				return
			}
		}
		a.funcOverview(c)
	case strings.HasPrefix(sel, "iter:"):
		ii, _ := strconv.Atoi(strings.TrimPrefix(sel, "iter:"))
		if ii >= 0 && ii < len(a.funcHistory.Iterations) {
			a.funcIterationDetail(c, &a.funcHistory.Iterations[ii])
			return
		}
		a.funcOverview(c)
	default:
		a.funcOverview(c)
	}
}

// funcOverview Java 版「执行概览」：8 张统计卡 + 汇总表。
func (a *App) funcOverview(c *ui.Context) {
	t := c.Theme()
	totalIter := len(a.funcHistory.Iterations)
	totalReq, pass, fail := 0, 0, 0
	totalCost := time.Duration(0)
	cards := make([]funcRequestResult, 0)
	for _, it := range a.funcHistory.Iterations {
		totalCost += it.End.Sub(it.Start)
		for _, r := range it.Results {
			totalReq++
			cards = append(cards, r)
			switch r.Assertion {
			case funcAssertPass:
				pass++
			case funcAssertFail:
				fail++
			}
		}
	}
	rate := 0.0
	if pass+fail > 0 {
		rate = float64(pass) / float64(pass+fail) * 100
	}
	avg := time.Duration(0)
	if totalReq > 0 {
		avg = totalCost / time.Duration(totalReq)
	}
	start, end := a.funcHistory.Start, a.funcHistory.End
	if start.IsZero() {
		start = time.Now()
	}
	if end.IsZero() {
		end = start
	}

	ui.Column(c).Fill().Gap(10).Padding(0, 0, 0, 10).Children(func() {
		ui.Text(c, "执行概览").FontSize(13).Bold()
		// 统计卡：4 列 × 2 行，与 Java 版一致。
		card := func(value, label string, accent bool) {
			ui.Column(c).Grow(1).Gap(3).Padding(8, 10).Background(t.Surface).Radius(6).Children(func() {
				v := ui.Text(c, value).FontSize(16).Bold()
				if accent {
					v.TextColor(statusColor(pass*100, t))
				}
				ui.Text(c, label).FontSize(10).TextColor(t.TextMuted)
			})
		}
		ui.Row(c).Gap(8).Children(func() {
			card(strconv.Itoa(totalIter), "总迭代次数", false)
			card(strconv.Itoa(totalReq), "总请求数量", false)
			card(fmt.Sprintf("%.1f%%", rate), "成功率", true)
			card(totalCost.Round(time.Millisecond).String(), "总耗时", false)
		})
		ui.Row(c).Gap(8).Children(func() {
			card(start.Format("15:04:05"), "开始时间", false)
			card(end.Format("15:04:05"), "结束时间", false)
			card(avg.Round(time.Millisecond).String(), "平均耗时", false)
			card("已完成", "状态", true)
		})

		cols := []ui.TableColumn{
			{Title: "迭代", ID: "iter", Width: 70},
			{Title: "请求名称", ID: "name", Width: 170},
			{Title: "方法", ID: "method", Width: 76},
			{Title: "状态", ID: "status", Width: 76},
			{Title: "耗时", ID: "cost", Width: 90},
			{Title: "结果", ID: "result", Width: 80},
		}
		state := &ui.ListState{Selected: &a.funcSelRow}
		table := ui.Table(c, state, cols, len(cards), func(row, col int) {
			r := cards[row]
			switch col {
			case 0:
				ui.Text(c, fmt.Sprintf("#%d", findIterIndex(a.funcHistory, r.ID)+1)).FontSize(11)
			case 1:
				ui.Text(c, r.Name).FontSize(11).SingleLine().Tooltip(r.Name)
			case 2:
				ui.Text(c, r.Method).FontSize(11).Bold().TextColor(methodColor(r.Method))
			case 3:
				ui.Text(c, fmt.Sprint(r.Status)).FontSize(11).Bold().TextColor(statusColor(r.Status, t))
			case 4:
				ui.Text(c, r.Cost.Round(time.Millisecond).String()).FontSize(11)
			case 5:
				mark := "💨"
				if r.Assertion == funcAssertPass {
					mark = "✅"
				} else if r.Assertion == funcAssertFail {
					mark = "❌"
				}
				ui.Text(c, mark).FontSize(12)
			}
		}).Grow(1).MinHeight(0)
		if table.Submitted() {
			a.openFuncRowByID(cards[a.funcSelRow].ID)
		}
	})
}

func findIterIndex(h *funcRunHistory, reqID string) int {
	for i, it := range h.Iterations {
		for _, r := range it.Results {
			if r.ID == reqID {
				return i
			}
		}
	}
	return 0
}

// funcIterationDetail Java 版「迭代详情」：批次、开始时间、执行时长、请求数量。
func (a *App) funcIterationDetail(c *ui.Context, it *funcIteration) {
	t := c.Theme()
	rows := [][2]string{
		{"迭代批次", fmt.Sprintf("第 %d 轮", it.Index+1)},
		{"开始时间", it.Start.Format("15:04:05")},
		{"执行时长", it.End.Sub(it.Start).Round(time.Millisecond).String()},
		{"请求数量", strconv.Itoa(len(it.Results))},
	}
	ui.Column(c).Fill().Gap(8).Padding(12).Children(func() {
		ui.Text(c, "迭代详情").FontSize(13).Bold()
		for _, row := range rows {
			ui.Row(c).Height(26).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, row[0]+":").FontSize(11).TextColor(t.TextMuted).Width(90)
				ui.Text(c, row[1]).FontSize(11).Bold()
			})
		}
	})
}

// funcRequestDetail 请求详情五个页签，对齐 Java 版 RequestDetail。
func (a *App) funcRequestDetail(c *ui.Context, r *funcRequestResult) {
	tabStrip(c, &a.funcDetailTab, "请求", "响应", "时间线", "事件", "测试结果")
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(10, 12).Children(func() {
		switch a.funcDetailTab {
		case 0:
			a.funcSentRequest(c, r)
		case 1:
			a.funcReceivedResponse(c, r)
		case 2:
			a.funcRequestTimeline(c, r)
		case 3:
			a.funcRequestEvents(c, r)
		case 4:
			a.funcRequestTests(c, r)
		}
	})
}

// funcSentRequest 请求页签：URL / Method / Sent Headers / Sent Body。
func (a *App) funcSentRequest(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(6).Children(func() {
		ui.Row(c).Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "URL：").FontSize(11).TextColor(t.TextMuted).Width(70)
			ui.Text(c, r.URL).FontSize(11).SingleLine().Tooltip(r.URL)
		})
		ui.Row(c).Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Method：").FontSize(11).TextColor(t.TextMuted).Width(70)
			ui.Text(c, r.Method).FontSize(11).Bold().TextColor(methodColor(r.Method))
		})
		ui.Text(c, "Sent Headers").FontSize(11).Bold().TextColor(t.Accent)
		keys := make([]string, 0, len(r.ReqHeaders))
		for k := range r.ReqHeaders {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ui.Row(c).Height(20).AlignItems(ui.Center).Children(func() {
				ui.Text(c, k+": ").FontSize(11).Bold().Width(150)
				ui.Text(c, r.ReqHeaders[k]).FontSize(11).SingleLine().Tooltip(r.ReqHeaders[k])
			})
		}
		ui.Text(c, "Sent Body").FontSize(11).Bold().TextColor(t.Accent)
		body := r.ReqBody
		if body == "" {
			body = "（无）"
		}
		ui.Text(c, body).FontSize(11)
	})
}

// funcReceivedResponse 响应页签：Status / Protocol / Headers / Body。
func (a *App) funcReceivedResponse(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(6).Children(func() {
		for _, row := range [][2]string{
			{"Status", fmt.Sprint(r.Status)},
			{"Protocol", r.Protocol},
		} {
			ui.Row(c).Height(22).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row[0]+": ").FontSize(11).Bold().Width(90)
				ui.Text(c, row[1]).FontSize(11)
			})
		}
		if r.Error != "" {
			ui.Text(c, "错误："+r.Error).FontSize(11).TextColor(statusColor(500, t))
		}
		ui.Text(c, "Headers").FontSize(11).Bold().TextColor(t.Accent)
		keys := make([]string, 0, len(r.RespHeaders))
		for k := range r.RespHeaders {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			val := strings.Join(r.RespHeaders[k], ", ")
			ui.Row(c).Height(20).AlignItems(ui.Center).Children(func() {
				ui.Text(c, k+": ").FontSize(11).Bold().Width(150)
				ui.Text(c, val).FontSize(11).SingleLine().Tooltip(val)
			})
		}
		ui.Text(c, "Body").FontSize(11).Bold().TextColor(t.Accent)
		body := r.RespBody
		if strings.TrimSpace(body) != "" && (strings.HasPrefix(strings.TrimSpace(body), "{") || strings.HasPrefix(strings.TrimSpace(body), "[")) {
			body = prettyJSON(body)
		}
		if body == "" {
			body = "（无）"
		}
		ui.Text(c, body).FontSize(11)
	})
}

// funcRequestTimeline 时间线页签：各阶段耗时与占比条。
func (a *App) funcRequestTimeline(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	tm := r.Timing
	rows := []struct {
		label string
		value time.Duration
	}{
		{"Queueing", 0},
		{"DNS Lookup", tm.DNS},
		{"TCP Connect", tm.Connect},
		{"TLS Handshake", tm.TLS},
		{"Request Sent", 0},
		{"Waiting (TTFB)", tm.TTFB},
		{"Content Download", r.Cost - tm.TTFB - tm.DNS - tm.Connect - tm.TLS},
		{"Other", 0},
	}
	total := r.Cost
	if total <= 0 {
		total = time.Nanosecond
	}
	ui.Column(c).Fill().Gap(5).Children(func() {
		ui.Row(c).Height(22).Children(func() {
			ui.Text(c, "Phase").FontSize(11).Bold().Width(160)
			ui.Text(c, "Time").FontSize(11).Bold().Width(90)
			ui.Text(c, "Bar").FontSize(11).Bold()
		})
		for _, row := range rows {
			v := row.value
			if v < 0 {
				v = 0
			}
			ui.Row(c).Height(20).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row.label).FontSize(11).Width(160)
				ui.Text(c, v.Round(time.Microsecond).String()).FontSize(11).Width(90)
				if v > 0 {
					ui.Row(c).Height(6).Radius(3).Width(float32(260) * float32(v) / float32(total)).Background(t.Accent)
				}
			})
		}
		ui.Row(c).Height(22).Children(func() {
			ui.Text(c, "Total").FontSize(11).Bold().Width(160)
			ui.Text(c, r.Cost.Round(time.Microsecond).String()).FontSize(11).Bold()
		})
	})
}

// funcRequestEvents 事件页签：连接摘要与关键事件时间戳（由各阶段耗时推算）。
func (a *App) funcRequestEvents(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(6).Children(func() {
		ui.Text(c, "Summary").FontSize(11).Bold().TextColor(t.Accent)
		for _, row := range [][2]string{
			{"Remote Address", r.URL},
			{"Protocol", r.Protocol},
			{"Threads", "-"},
		} {
			ui.Row(c).Height(20).Children(func() {
				ui.Text(c, row[0]+": ").FontSize(11).TextColor(t.TextMuted).Width(160)
				ui.Text(c, row[1]).FontSize(11).SingleLine().Tooltip(row[1])
			})
		}
		ui.Text(c, "Event Timestamps").FontSize(11).Bold().TextColor(t.Accent)
		base := r.Time
		events := []struct {
			name string
			at   time.Duration
		}{
			{"QueueStart", 0},
			{"CallStart", 0},
			{"ConnectionAcquired", r.Timing.DNS + r.Timing.Connect},
			{"RequestHeadersStart", r.Timing.DNS + r.Timing.Connect + r.Timing.TLS},
			{"RequestBodyEnd", r.Timing.DNS + r.Timing.Connect + r.Timing.TLS},
			{"ResponseHeadersStart", r.Timing.DNS + r.Timing.Connect + r.Timing.TLS + r.Timing.TTFB},
			{"ResponseBodyEnd", r.Cost},
			{"CallEnd", r.Cost},
		}
		for _, ev := range events {
			ui.Row(c).Height(20).Children(func() {
				ui.Text(c, ev.name).FontSize(11).Width(180)
				ui.Text(c, base.Add(ev.at).Format("15:04:05.000")).FontSize(11)
			})
		}
	})
}

// funcRequestTests 测试结果页签：断言名称 / 结果 / 说明。
func (a *App) funcRequestTests(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	if len(r.Tests) == 0 {
		ui.Text(c, "该请求没有断言脚本").FontSize(12).TextColor(t.TextMuted)
		return
	}
	cols := []ui.TableColumn{
		{Title: "Name", ID: "name"},
		{Title: "Result", ID: "result", Width: 100},
		{Title: "Message", ID: "message", Width: 220},
	}
	ui.Table(c, nil, cols, len(r.Tests), func(row, col int) {
		as := r.Tests[row]
		switch col {
		case 0:
			ui.Text(c, as.Name).FontSize(11).SingleLine().Tooltip(as.Name)
		case 1:
			mark, col := "❌", statusColor(500, t)
			if as.Passed {
				mark, col = "✅", statusColor(200, t)
			}
			ui.Text(c, mark).FontSize(12).TextColor(col)
		case 2:
			ui.Text(c, as.Message).FontSize(11).SingleLine().Tooltip(as.Message)
		}
	}).Grow(1).MinHeight(0)
}

// openFuncRowByID 用 ID 打开集合请求标签（概览表双击）。
func (a *App) openFuncRowByID(id string) {
	a.ws.Walk(func(n *model.Node) {
		if n.IsRequest() && n.Data != nil && n.Data.ID == id {
			a.OpenRequest(n.Data)
		}
	})
}
