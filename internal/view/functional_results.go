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

// 结果页配色：请求状态徽标与分区强调色，统一在一处便于调整。
var (
	colorPass   = ui.Hex("#22c55e")
	colorFail   = ui.Hex("#ef4444")
	colorNoTest = ui.Hex("#9ca3af")
)

// funcResultsPane 对齐 Java 版「执行结果」：左侧执行历史树（根节点 / 迭代 / 请求），
// 右侧按选中节点显示执行概览、迭代详情或请求详情五页签。
func (a *App) funcResultsPane(c *ui.Context) {
	t := c.Theme()
	if a.funcHistory == nil || len(a.funcHistory.Iterations) == 0 {
		ui.Column(c).Fill().MinHeight(0).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconFlask).Size(44, 44).TextColor(t.TextMuted)
			ui.Text(c, "还没有运行记录").FontSize(13).Bold().TextColor(t.TextMuted)
			ui.Text(c, "在「请求配置」里勾选请求后，点工具栏的运行按钮").
				FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	// 左侧默认 300 宽、可拉到 460。分隔与拖动合为 Split 自带的 1px 线：
	// SplitGap 会把这条线画掉、只把 handle 留在空隙中央；额外再画一条死线就会
	// 变成「死线 + 空白 + 隐形拖动线」两条线割裂。呼吸感改由右侧内容左内边距提供。
	if a.funcResultSplit <= 0 {
		a.funcResultSplit = 300
	}
	ui.Split(c, &a.funcResultSplit, func() {
		a.funcHistoryTree(c)
	}, func() {
		ui.Column(c).Fill().MinHeight(0).Padding(0, 0, 0, 14).
			Label("执行结果内容区").Children(func() {
			a.funcResultDetail(c)
		})
	}).SplitLimits(ui.SplitLimits{FirstMin: 250, FirstMax: 460}).Grow(1).MinHeight(0)
}

// funcHistoryTree 左侧执行历史树。整体与内容区同底色、去掉硬边框，
// 只用一条细分隔线区分标题，避免与右侧内容割裂。
func (a *App) funcHistoryTree(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Background(t.Background).Label("执行历史面板").Children(func() {
		ui.Row(c).Height(34).Padding(0, 8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFlask).Size(14, 14).TextColor(t.Accent)
			ui.Text(c, "执行历史").FontSize(12).Bold().MarginStart(6)
			ui.Spacer(c)
			if iconButton(c, iconRefresh, "刷新结果").Clicked() {
				a.funcResultSel = "root"
			}
		})
		ui.Row(c).Height(1).FillWidth().Background(t.Border)
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(6, 4).Children(func() {
			// 与集合菜单侧栏同一套实现：摊平成行，每行一个普通 Row，缩进手动算。
			// 这样图标列天然对齐，也不会有 Tree 的层级缩进错位。
			for _, row := range a.flattenFuncHistory() {
				a.funcHistoryRow(c, row)
			}
		})
	})
}

// funcTreeExpanded 读取节点展开状态；缺省展开（与旧版行为一致）。
func (a *App) funcTreeExpanded(key string) bool {
	if v, ok := a.funcTreeOpen[key]; ok {
		return v
	}
	return true
}

// funcHistRow 是摊平后的一行，kind 决定图标与文字，depth 决定缩进。
type funcHistRow struct {
	key   string
	kind  int // 0 根 / 1 迭代 / 2 请求
	depth int
	label string
	branch bool
	// 请求节点专用
	status    int
	assertion funcAssertState
}

// flattenFuncHistory 按展开状态把执行历史摊平成行（对齐集合菜单 flattenNodes）。
func (a *App) flattenFuncHistory() []funcHistRow {
	var out []funcHistRow
	rootOpen := a.funcTreeExpanded("root")
	out = append(out, funcHistRow{
		key: "root", kind: 0, depth: 0, branch: true,
		label: fmt.Sprintf("%d 轮迭代，总耗时 %s", len(a.funcHistory.Iterations),
			a.funcHistory.End.Sub(a.funcHistory.Start).Round(time.Millisecond)),
	})
	if !rootOpen {
		return out
	}
	for ii, it := range a.funcHistory.Iterations {
		ik := fmt.Sprintf("iter:%d", ii)
		pass := 0
		for _, r := range it.Results {
			if r.Assertion == funcAssertPass {
				pass++
			}
		}
		out = append(out, funcHistRow{
			key: ik, kind: 1, depth: 1, branch: true,
			label: fmt.Sprintf("第 %d 轮 (%d/%d 通过, %s)", ii+1, pass, len(it.Results),
				it.End.Sub(it.Start).Round(time.Millisecond)),
		})
		if !a.funcTreeExpanded(ik) {
			continue
		}
		for ri, r := range it.Results {
			out = append(out, funcHistRow{
				key: fmt.Sprintf("req:%d:%d", ii, ri), kind: 2, depth: 2,
				label: r.Status2Name(), status: r.Status, assertion: r.Assertion,
			})
		}
	}
	return out
}

// Status2Name 让 funcHistRow 的生成保持简洁：请求名就是展示文字。
// 单独定义避免与 funcRequestResult.Name 字段混淆。
func (r funcRequestResult) Status2Name() string { return r.Name }

// funcHistoryRow 画一行：缩进占位 + 箭头 + 图标 + 文字（对齐集合菜单 treeRow）。
func (a *App) funcHistoryRow(c *ui.Context, f funcHistRow) {
	t := c.Theme()
	row := ui.Row(c).Height(26).Gap(5).AlignItems(ui.Center).Padding(2, 6)
	if a.funcResultSel == f.key {
		row.Background(selectionTint(t)).Label("结果行选中:" + f.key)
	}
	var toggle bool
	row.Children(func() {
		if f.depth > 0 {
			ui.Row(c).Width(float32(f.depth) * 16)
		}
		// 箭头列：三层都留 16px，图标列对齐；分支节点显示可点击箭头。
		chev := ui.Row(c).Width(16).Height(16).Center()
		if f.branch {
			if a.funcTreeExpanded(f.key) {
				chev.Children(func() { ui.Icon(c, iconChev).Size(11, 11).TextColor(t.TextMuted) })
			} else {
				chev.Children(func() { ui.Icon(c, iconChevR).Size(11, 11).TextColor(t.TextMuted) })
			}
		}
		toggle = chev.Clicked()

		// 图标列：根=概览、迭代=时钟、请求=状态徽标。
		switch f.kind {
		case 0:
			ui.Row(c).Width(14).Height(14).Center().Label("历史节点图标:root").Children(func() {
				ui.Icon(c, iconGrid).Size(13, 13).TextColor(t.Accent)
			})
		case 1:
			ui.Row(c).Width(14).Height(14).Center().Label("历史节点图标:" + f.key).Children(func() {
				ui.Icon(c, iconClock).Size(13, 13).TextColor(t.Accent)
			})
		default:
			badge := ui.Row(c).Width(13).Height(13).Radius(7).Center().Label("历史节点图标:" + f.key)
			switch f.assertion {
			case funcAssertPass:
				badge.Background(colorPass)
				badge.Children(func() { ui.Text(c, "✓").FontSize(9).Bold().TextColor(ui.Hex("#ffffff")) })
			case funcAssertFail:
				badge.Background(colorFail)
				badge.Children(func() { ui.Text(c, "✕").FontSize(9).Bold().TextColor(ui.Hex("#ffffff")) })
			default:
				badge.BorderWidth(1).BorderColor(colorNoTest)
				badge.Children(func() { ui.Text(c, "○").FontSize(7).TextColor(colorNoTest) })
			}
		}

		// 文字 + 状态码。
		nameColor := t.Text
		if a.funcResultSel == f.key {
			nameColor = t.Accent
		}
		labelText := ui.Text(c, f.label).FontSize(11).TextColor(nameColor).SingleLine().Tooltip(f.label)
		if f.kind == 0 {
			labelText.Bold()
		}
		if f.kind == 2 {
			ui.Text(c, fmt.Sprint(f.status)).FontSize(10).TextColor(statusColor(f.status, t))
		}
	})
	if toggle {
		a.funcTreeOpen[f.key] = !a.funcTreeExpanded(f.key)
	} else if row.Clicked() {
		a.funcResultSel = f.key
		if f.kind == 2 {
			a.funcDetailTab = 0
		}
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

// funcDetailSection 把详情页内容分区渲染成带强调色标题的卡片，颜色区分各段。
func funcDetailSection(c *ui.Context, title string, accent ui.Color, build func()) {
	ui.Column(c).FillWidth().Gap(5).Padding(8, 10).Background(c.Theme().Surface).
		Radius(6).Label("详情分区:" + title).Children(func() {
		ui.Row(c).Height(16).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Row(c).Width(3).Height(14).Radius(2).Background(accent)
			ui.Text(c, title).FontSize(11).Bold().TextColor(accent)
		})
		build()
	})
}

// funcOverview Java 版「执行概览」：8 张统计卡 + 汇总表。
func (a *App) funcOverview(c *ui.Context) {
	t := c.Theme()
	totalIter := len(a.funcHistory.Iterations)
	totalReq, pass, fail := 0, 0, 0
	totalCost := time.Duration(0)
	cards := make([]funcRequestResult, 0)
	cardIters := make([]int, 0) // 与 cards 平行：记录每行实际所属迭代轮次（从 0 起）。
	for ii, it := range a.funcHistory.Iterations {
		totalCost += it.End.Sub(it.Start)
		for _, r := range it.Results {
			totalReq++
			cards = append(cards, r)
			cardIters = append(cardIters, ii)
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

	ui.Column(c).Fill().MinHeight(0).Gap(10).Padding(0, 0, 0, 2).Children(func() {
		ui.Text(c, "执行概览").FontSize(13).Bold()
		// 统计卡：4 列 × 2 行，与 Java 版一致。
		card := func(value, label string, accent ui.Color) {
			ui.Column(c).Grow(1).Gap(3).Padding(8, 10).Background(t.Surface).Radius(6).Children(func() {
				ui.Text(c, value).FontSize(16).Bold().TextColor(accent)
				ui.Text(c, label).FontSize(10).TextColor(t.TextMuted)
			})
		}
		rateColor := colorPass
		if rate < 60 {
			rateColor = colorFail
		}
		ui.Row(c).Gap(8).Children(func() {
			card(strconv.Itoa(totalIter), "总迭代次数", t.Accent)
			card(strconv.Itoa(totalReq), "总请求数量", t.Accent)
			card(fmt.Sprintf("%.1f%%", rate), "成功率", rateColor)
			card(totalCost.Round(time.Millisecond).String(), "总耗时", t.Accent)
		})
		ui.Row(c).Gap(8).Children(func() {
			card(start.Format("15:04:05"), "开始时间", t.Text)
			card(end.Format("15:04:05"), "结束时间", t.Text)
			card(avg.Round(time.Millisecond).String(), "平均耗时", t.Text)
			statusText, statusCol := "已完成", colorPass
			if fail > 0 {
				statusText, statusCol = "有失败", colorFail
			}
			card(statusText, "状态", statusCol)
		})

		cols := []ui.TableColumn{
			{Title: "迭代", ID: "iter", Width: 70},
			{Title: "请求名称", ID: "name"}, // Width 0：吸收剩余宽度，填满表格。
			{Title: "方法", ID: "method", Width: 76},
			{Title: "状态", ID: "status", Width: 76},
			{Title: "耗时", ID: "cost", Width: 90},
			{Title: "结果", ID: "result", Width: 80},
		}
		// 复用同一个 ListState，滚轮滚动位置才能跨帧保留。
		state := &a.funcResultList
		state.Selected = &a.funcSelRow
		state.Columns = a.funcResultCols
		table := ui.Table(c, state, cols, len(cards), func(row, col int) {
			r := cards[row]
			switch col {
			case 0:
				iter := 0
				if row < len(cardIters) {
					iter = cardIters[row]
				}
				ui.Text(c, fmt.Sprintf("#%d", iter+1)).FontSize(11)
			case 1:
				ui.Text(c, r.Name).FontSize(11).SingleLine().Tooltip(r.Name)
			case 2:
				ui.Text(c, r.Method).FontSize(11).Bold().TextColor(methodColor(r.Method))
			case 3:
				ui.Text(c, fmt.Sprint(r.Status)).FontSize(11).Bold().TextColor(statusColor(r.Status, t))
			case 4:
				ui.Text(c, r.Cost.Round(time.Millisecond).String()).FontSize(11)
			case 5:
				switch r.Assertion {
				case funcAssertPass:
					ui.Text(c, "✓").FontSize(12).Bold().TextColor(colorPass)
				case funcAssertFail:
					ui.Text(c, "✕").FontSize(12).Bold().TextColor(colorFail)
				default:
					ui.Text(c, "○").FontSize(12).TextColor(colorNoTest)
				}
			}
		}).Grow(1).MinHeight(0).FillWidth().KeepScrollbars(true).Label("执行概览表")
		a.funcResultCols = state.Columns
		if table.Submitted() && a.funcSelRow >= 0 && a.funcSelRow < len(cards) {
			a.openFuncRowByID(cards[a.funcSelRow].ID)
		}
	})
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
	ui.Column(c).Fill().MinHeight(0).Gap(10).Padding(0, 2).Children(func() {
		ui.Text(c, "迭代详情").FontSize(13).Bold()
		funcDetailSection(c, "基本信息", t.Accent, func() {
			for _, row := range rows {
				ui.Row(c).Height(26).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, row[0]+":").FontSize(11).TextColor(t.TextMuted).Width(90)
					ui.Text(c, row[1]).FontSize(11).Bold()
				})
			}
		})
	})
}

// funcRequestDetail 请求详情五个页签，各页签内容用彩色分区卡片承载。
func (a *App) funcRequestDetail(c *ui.Context, r *funcRequestResult) {
	tabStrip(c, &a.funcDetailTab, "请求", "响应", "时间线", "事件", "测试结果")
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(10, 2).Children(func() {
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
	ui.Column(c).Fill().MinHeight(0).Gap(8).Children(func() {
		funcDetailSection(c, "URL", methodColor(r.Method), func() {
			ui.Text(c, r.URL).FontSize(11).SingleLine().Tooltip(r.URL)
		})
		funcDetailSection(c, "Method", methodColor(r.Method), func() {
			ui.Text(c, r.Method).FontSize(11).Bold().TextColor(methodColor(r.Method))
		})
		funcDetailSection(c, "Sent Headers", t.Accent, func() {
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
		})
		funcDetailSection(c, "Sent Body", colorPass, func() {
			body := r.ReqBody
			if body == "" {
				body = "（无）"
			}
			ui.Text(c, body).FontSize(11)
		})
	})
}

// funcReceivedResponse 响应页签：Status / Headers / Body。
func (a *App) funcReceivedResponse(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Gap(8).Children(func() {
		funcDetailSection(c, "Status", statusColor(r.Status, t), func() {
			ui.Row(c).Height(22).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, fmt.Sprint(r.Status)).FontSize(12).Bold().TextColor(statusColor(r.Status, t))
				ui.Text(c, r.Protocol).FontSize(11).TextColor(t.TextMuted)
			})
			if r.Error != "" {
				ui.Text(c, "错误："+r.Error).FontSize(11).TextColor(colorFail)
			}
		})
		funcDetailSection(c, "Headers", t.Accent, func() {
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
		})
		funcDetailSection(c, "Body", colorPass, func() {
			body := r.RespBody
			if strings.TrimSpace(body) != "" && (strings.HasPrefix(strings.TrimSpace(body), "{") || strings.HasPrefix(strings.TrimSpace(body), "[")) {
				body = prettyJSON(body)
			}
			if body == "" {
				body = "（无）"
			}
			ui.Text(c, body).FontSize(11)
		})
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
	ui.Column(c).Fill().MinHeight(0).Gap(8).Children(func() {
		funcDetailSection(c, "阶段耗时", t.Accent, func() {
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
	})
}

// funcRequestEvents 事件页签：连接摘要与关键事件时间戳（由各阶段耗时推算）。
func (a *App) funcRequestEvents(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Gap(8).Children(func() {
		funcDetailSection(c, "Summary", t.Accent, func() {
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
		})
		funcDetailSection(c, "Event Timestamps", colorPass, func() {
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
	})
}

// funcRequestTests 测试结果页签：断言名称 / 结果 / 说明。
func (a *App) funcRequestTests(c *ui.Context, r *funcRequestResult) {
	t := c.Theme()
	if len(r.Tests) == 0 {
		ui.Text(c, "该请求没有断言脚本").FontSize(12).TextColor(t.TextMuted)
		return
	}
	funcDetailSection(c, "测试结果", colorPass, func() {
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
				mark, col := "✕", colorFail
				if as.Passed {
					mark, col = "✓", colorPass
				}
				ui.Text(c, mark).FontSize(12).Bold().TextColor(col)
			case 2:
				ui.Text(c, as.Message).FontSize(11).SingleLine().Tooltip(as.Message)
			}
		}).Grow(1).MinHeight(0).FillWidth().KeepScrollbars(true)
	})
}

// openFuncRowByID 用 ID 打开集合请求标签（概览表双击）。
func (a *App) openFuncRowByID(id string) {
	a.ws.Walk(func(n *model.Node) {
		if n.IsRequest() && n.Data != nil && n.Data.ID == id {
			a.OpenRequest(n.Data)
		}
	})
}
