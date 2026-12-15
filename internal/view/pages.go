package view

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
)

// ---------- 环境 ----------

func (a *App) environmentsPage(c *ui.Context) {
	ui.Split(c, &a.sideW, func() { a.envList(c) }, func() { a.envDetail(c) }).
		SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 260}).Fill()
}

func (a *App) envList(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		// 标题行最右放「新建环境」加号：新建即落盘，不再需要单独的新建/保存按钮行。
		ui.Row(c).Height(headerRowH).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "环境").FontSize(12).Bold()
			ui.Spacer(c)
			if iconButton(c, iconPlus, "新建环境").Clicked() {
				a.newEnvironment()
			}
		})
		ui.Scroll(c).Grow(1).Padding(4).Children(func() {
			for i := range a.ws.Environments {
				i := i
				env := &a.ws.Environments[i]
				row := ui.Row(c).Height(26).Padding(4, 8).Radius(4).AlignItems(ui.Center).Gap(6).
					Label("环境:" + env.Name)
				if i == a.envSel {
					row.Background(t.SurfacePressed)
				}

				// 右键「重命名」进入行内编辑：回车或失焦提交，与集合列表一致。
				if a.envRenameID == env.ID {
					var input ui.Element
					row.Children(func() {
						input = ui.TextInput(c, &a.envRenameText).Label("环境重命名输入").
							FontSize(12).Grow(1).AutoFocus()
					})
					if input.Focused() {
						a.envRenameSeen = true
					}
					if input.Submitted() || (a.envRenameSeen && !input.FocusWithin()) {
						a.CommitEnvRename()
					}
					continue
				}

				hovered := row.Hovered()
				quickDel := false
				row.Children(func() {
					ui.Icon(c, iconGlobe).Size(13, 13).TextColor(t.TextMuted)
					ui.Text(c, env.Name).FontSize(12)
					if env.Active {
						ui.Badge(c, "当前").FontSize(9)
					}
					ui.Spacer(c)
					// 与集合行一致：悬停或选中时显示快捷删除按钮。
					if hovered || i == a.envSel {
						if tinyIconButton(c, iconTrash, "删除环境").Clicked() {
							quickDel = true
						}
					}
				})
				row.ContextMenu(func(m *ui.Menu) {
					if m.Item("重命名").Chosen() {
						a.StartEnvRename(env)
					}
					m.Separator()
					if m.Item("删除").Chosen() {
						a.RequestDeleteEnv(env)
					}
				})
				switch {
				case quickDel:
					a.RequestDeleteEnv(env)
				case row.Clicked():
					a.envSel = i
				}
			}
		})
	})
}

// newEnvironment 新建一个空环境并立即落盘。
// ID 用 newID("env")（时间戳），删掉再建也不会撞同一个 ID。
func (a *App) newEnvironment() {
	a.ws.Environments = append(a.ws.Environments, model.Environment{
		ID: newID("env"), Name: "新环境",
	})
	a.refreshEnvNames()
	a.envSel = len(a.ws.Environments) - 1
	a.dirty = true
	a.persistStructure()
}

// envRenamed 环境改名后：同步当前环境名与下拉列表，并立即落盘。
func (a *App) envRenamed(env *model.Environment) {
	if env.Active {
		a.envName = env.Name
	}
	a.refreshEnvNames()
	a.persistEnvVars()
}

// envDetail 上半是当前环境变量，下半是全局变量（T5.1）。
// 全局变量不依赖选中的环境，切换环境时始终可见、不受影响。
func (a *App) envDetail(c *ui.Context) {
	// 环境变量与全局变量上下分栏，分割线可拖动调整各自高度。
	// 每侧直接用 Column 吃满分栏（不再套外层 Scroll）：标题固定，表格自适应当前高度，
	// 行数超出时由表格自身滚动，避免「表格没占满就先出现外层滚动条」。
	ui.SplitVertical(c, &a.envSplit, func() {
		ui.Column(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
			if a.envSel >= 0 && a.envSel < len(a.ws.Environments) {
				a.envVarsSection(c)
			} else {
				ui.Text(c, "选择一个环境查看 / 编辑其变量").FontSize(12).TextColor(c.Theme().TextMuted)
			}
		})
	}, func() {
		ui.Column(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
			a.globalsSection(c)
		})
	}).SplitLimits(ui.SplitLimits{FirstMin: 120, FirstMax: 560}).
		Label("环境变量分割").Grow(1).MinHeight(0)
}

func (a *App) envVarsSection(c *ui.Context) {
	env := &a.ws.Environments[a.envSel]
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, env.Name).FontSize(14).Bold()
			if ui.Button(c, "设为当前").FontSize(11).Clicked() {
				a.envName = env.Name
				a.applyEnvironment()
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "环境变量")
			ui.Spacer(c)
			if ui.Button(c, "添加一行").FontSize(11).Label("环境变量添加一行").Clicked() {
				env.Variables = append(env.Variables, model.KV{Enabled: true})
				a.dirty = true
				a.persistEnvVars()
			}
		})
		if del := a.kvTable(c, &env.Variables, 0, "环境变量表", a.persistEnvVars); del >= 0 {
			env.Variables = append(env.Variables[:del], env.Variables[del+1:]...)
			a.dirty = true
			a.persistEnvVars()
		}
	})
}

func (a *App) globalsSection(c *ui.Context) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "全局变量")
			ui.Text(c, "所有环境生效，优先级低于集合 / 环境变量").
				FontSize(11).TextColor(c.Theme().TextMuted)
			ui.Spacer(c)
			if ui.Button(c, "添加一行").FontSize(11).Label("全局变量添加一行").Clicked() {
				a.gvars = append(a.gvars, model.KV{Enabled: true})
				a.dirty = true
				a.persistEnvVars()
			}
		})
		if a.gWarn != "" {
			ui.Text(c, a.gWarn).FontSize(11).TextColor(c.Theme().TextMuted)
		}
		if del := a.kvTable(c, &a.gvars, 0, "全局变量表", a.persistEnvVars); del >= 0 {
			a.gvars = append(a.gvars[:del], a.gvars[del+1:]...)
			a.dirty = true
			a.persistEnvVars()
		}
	})
}

// ---------- 功能测试 ----------

// functionalPage 与 Java 版一致：页签（请求配置 / 执行结果）+ 工具栏 + 表格。
func (a *App) functionalPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(12).Children(func() {
		// 工具栏：加载 / 运行 / 停止 / 刷新 / 清空 + 耗时 + 进度。
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconImport, "加载请求（从集合多选）").Clicked() {
				a.funcPickSel = make(map[string]bool)
				a.funcPickOpen = true
			}
			if a.funcRunning {
				if iconButton(c, iconStop, "停止运行").Clicked() {
					a.stopFunctional()
				}
			} else if iconButton(c, iconPlay, "运行勾选的请求").Clicked() {
				a.runFunctional()
			}
			if iconButton(c, iconRefresh, "从集合刷新请求").Clicked() {
				a.refreshFunctional()
			}
			if iconButton(c, iconTrash, "清空列表").Clicked() {
				a.clearFuncRows()
			}
			ui.Spacer(c)
			ui.Icon(c, iconClock).Size(12, 12).TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf("%d ms", a.funcElapsed().Milliseconds())).FontSize(11).Bold()
			ui.Icon(c, iconFlask).Size(12, 12).TextColor(t.TextMuted)
			ui.Text(c, a.funcProgress()).FontSize(11).Bold()
		})
		tabStrip(c, &a.funcTab, "请求配置", "执行结果")
		if a.funcTab == 0 {
			a.funcConfigPane(c)
		} else {
			a.funcResultsPane(c)
		}
	})
}

// funcConfigPane 是「请求配置」页：加载的请求以表格逐行展示，可勾选、删除。
func (a *App) funcConfigPane(c *ui.Context) {
	t := c.Theme()
	if len(a.funcRows) == 0 {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconImport).Size(44, 44).TextColor(t.TextMuted)
			ui.Text(c, "还没有加载请求").FontSize(13).Bold().TextColor(t.TextMuted)
			ui.Text(c, "点左上角「加载请求」，可以选择整个集合或单个请求").
				FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	state := &ui.ListState{Key: func(row int) any {
		if row >= 0 && row < len(a.funcRows) {
			return a.funcRows[row].ID
		}
		return row
	}}
	state.CellMenu = func(m *ui.Menu, row, _ int) {
		if row < 0 || row >= len(a.funcRows) {
			return
		}
		if m.Item("移除此行").Chosen() {
			a.removeFuncRow(row)
		}
	}
	ui.Table(c, state, funcTableColumns(), len(a.funcRows), func(row, col int) {
		if row < 0 || row >= len(a.funcRows) {
			return
		}
		r := &a.funcRows[row]
		name, method, url := a.funcDisplay(r.ID)
		switch col {
		case 0:
			on := r.Selected
			cb := ui.Checkbox(c.Key(r.ID+"-func-sel"), &on, "")
			if cb.Changed() {
				r.Selected = on
				a.persistFuncRows()
			}
		case 1:
			ui.Text(c, name).FontSize(12).Tooltip(name).SingleLine()
		case 2:
			ui.Text(c, url).FontSize(11).Tooltip(url).SingleLine()
		case 3:
			ui.Text(c, method).FontSize(11).Bold().TextColor(methodColor(method))
		case 4:
			status := "-"
			if r.Status > 0 {
				status = fmt.Sprint(r.Status)
			} else if r.Err != "" {
				status = "错误"
			}
			ui.Text(c, status).FontSize(11).Bold().TextColor(statusColor(r.Status, t)).Tooltip(r.Err)
		case 5:
			if r.Duration > 0 {
				ui.Text(c, r.Duration.Round(time.Millisecond).String()).FontSize(11)
			} else {
				ui.Text(c, "-").FontSize(11).TextColor(t.TextMuted)
			}
		case 6:
			if r.Status >= 200 && r.Status < 300 {
				ui.Text(c, "通过").FontSize(11).Bold().TextColor(statusColor(r.Status, t))
			} else if r.Status > 0 || r.Err != "" {
				ui.Text(c, "失败").FontSize(11).Bold().TextColor(statusColor(500, t))
			} else {
				ui.Text(c, "-").FontSize(11).TextColor(t.TextMuted)
			}
		}
	}).Grow(1).MinHeight(0)
}

// funcResultsPane 展示批量运行的逐条记录（变量替换后的实际地址）。
func (a *App) funcResultsPane(c *ui.Context) {
	if len(a.funcResults) == 0 {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconFlask).Size(44, 44).TextColor(c.Theme().TextMuted)
			ui.Text(c, "还没有运行记录").FontSize(13).Bold().TextColor(c.Theme().TextMuted)
			ui.Text(c, "在「请求配置」里勾选请求后，点工具栏的运行按钮").
				FontSize(11).TextColor(c.Theme().TextMuted)
		})
		return
	}
	cols := []ui.TableColumn{
		{Title: "时间", ID: "time", Width: 150},
		{Title: "请求", ID: "req"},
		{Title: "状态", ID: "status", Width: 76},
		{Title: "耗时", ID: "cost", Width: 90},
	}
	ui.Table(c, nil, cols, len(a.funcResults), func(row, col int) {
		r := a.funcResults[row]
		switch col {
		case 0:
			ui.Text(c, r.Time.Format("2006-01-02 15:04:05")).FontSize(11)
		case 1:
			line := r.Method + " " + r.URL
			ui.Text(c, line).FontSize(12).Tooltip(line).SingleLine()
		case 2:
			ui.Text(c, fmt.Sprint(r.Status)).FontSize(12).Bold().TextColor(statusColor(r.Status, c.Theme()))
		case 3:
			ui.Text(c, r.Duration.Round(time.Millisecond).String()).FontSize(12)
		}
	}).Grow(1).MinHeight(0)
}

// ---------- 性能测试 ----------

func (a *App) performancePage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Height(42).Padding(8, 10).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			if textIconButton(c, iconPlay, "运行", true).Clicked() {
				a.runPerformance()
			}
			ui.Button(c, "停止").FontSize(11)
			ui.Button(c, "保存计划").FontSize(11)
			ui.Button(c, "加载计划").FontSize(11)
			ui.Spacer(c)
			ui.Text(c, a.perfStatus).FontSize(11).TextColor(t.TextMuted)
		})
		ui.SplitVerticalPercent(c, &a.perfTopPct, func() { a.perfTop(c) }, func() { a.perfBottom(c) }).Grow(1)
	})
}

func (a *App) perfTop(c *ui.Context) {
	t := c.Theme()
	ui.Split(c, &a.sideW, func() {
		ui.Column(c).Fill().Background(t.Surface).Padding(8).Gap(4).Children(func() {
			ui.Text(c, "线程组").FontSize(12).Bold()
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconChev).Size(11, 11).TextColor(t.TextMuted)
				ui.Text(c, "Test Plan").FontSize(12)
			})
			ui.Row(c).Padding(0, 14).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconGauge).Size(12, 12).TextColor(t.Accent)
				ui.Text(c, "线程组").FontSize(12).TextColor(t.Accent)
			})
		})
	}, func() {
		ui.Column(c).Fill().Gap(10).Padding(12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "线程模式").FontSize(12).Width(80)
				ui.Select(c, &a.perfMode, []string{"固定线程数", "阶梯加压", "尖峰", "爬坡"}).Width(180)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "用户数").FontSize(12).Width(80)
				ui.TextInput(c, &a.perfConcurrency).Width(90).FontSize(12)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "持续时间（秒）").FontSize(12).Width(110)
				ui.TextInput(c, &a.perfDuration).Width(90).FontSize(12)
			})
			if tab := a.Cur(); tab != nil {
				ui.Text(c, "压测目标："+tab.Method+" "+a.displayURL(tab)).FontSize(11).TextColor(t.TextMuted).SingleLine()
			}
			if a.perfStats != nil {
				st := a.perfStats
				ui.Text(c, fmt.Sprintf("总请求 %d · 成功 %d · 失败 %d · RPS %.1f", st.Total, st.OK, st.Failed, st.RPS)).
					FontSize(12).TextColor(t.Text)
				ui.Text(c, fmt.Sprintf("P50 %s · P95 %s · P99 %s", st.P50.Round(time.Millisecond), st.P95.Round(time.Millisecond), st.P99.Round(time.Millisecond))).
					FontSize(12).TextColor(t.TextMuted)
			}
		})
	}).Fill()
}

func (a *App) perfBottom(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(4, 10).Gap(10).AlignItems(ui.Center).Children(func() {
			tabStrip(c, &a.perfTab, "趋势", "报告", "结果树")
			ui.Spacer(c)
			ui.Checkbox(c, &a.perfShowRPS, "QPS").FontSize(11)
			ui.Checkbox(c, &a.perfShowErr, "错误率").FontSize(11)
		})
		ui.Column(c).Grow(1).Padding(12).Children(func() {
			if a.perfStats == nil {
				ui.Text(c, "运行压测后在这里显示趋势与统计").FontSize(12).TextColor(t.TextMuted)
				return
			}
			st := a.perfStats
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "状态码分布").FontSize(12).Bold()
				for code, n := range st.StatusCodes {
					ui.Text(c, fmt.Sprintf("%d × %d", code, n)).FontSize(12)
				}
				ui.Text(c, fmt.Sprintf("平均吞吐 %.1f req/s，总耗时 %s", st.RPS, st.Elapsed.Round(time.Millisecond))).FontSize(12)
			})
		})
	})
}

func (a *App) runPerformance() {
	tab := a.Cur()
	if tab == nil || a.win == nil {
		a.aboutMsg = "先打开一个请求作为压测目标"
		return
	}
	if a.perfRunning {
		return
	}
	var concurrency, seconds int
	fmt.Sscanf(a.perfConcurrency, "%d", &concurrency)
	fmt.Sscanf(a.perfDuration, "%d", &seconds)
	if concurrency <= 0 {
		concurrency = 10
	}
	if seconds <= 0 {
		seconds = 10
	}

	req := tab.modelRequest()
	vars := a.activeVariables()
	win := a.win
	a.perfRunning = true
	a.perfStatus = "运行中…"
	a.perfStats = nil

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
		defer cancel()
		stats, err := perf.RunFor(ctx, req, vars, concurrency, 30*time.Second)
		win.Update(func() {
			a.perfRunning = false
			if err != nil {
				a.perfStatus = "失败：" + err.Error()
				return
			}
			a.perfStats = stats
			a.perfStatus = fmt.Sprintf("完成 · %d 请求 · %.1f RPS", stats.Total, stats.RPS)
		})
	}()
}

// ---------- 历史 ----------

func (a *App) historyPage(c *ui.Context) {
	t := c.Theme()
	rows := a.visibleHistory()
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		// 工具条：搜索 / 方法 / 状态段三个条件可组合，右侧显示命中数。
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "请求历史").FontSize(14).Bold()
			ui.SearchField(c, &a.historyQuery).Label("历史搜索").
				Placeholder("搜索 URL").Width(200)
			ui.Select(c, &a.historyMethod, history.MethodOptions).
				Label("历史方法筛选").Width(120)
			ui.Select(c, &a.historyStatus, history.StatusOptions).
				Label("历史状态筛选").Width(120)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d / %d 条", len(rows), len(a.history))).
				FontSize(11).TextColor(t.TextMuted)
			if ui.Button(c, "清空").FontSize(11).Clicked() {
				a.askHistoryConfirm("clear", "确定清空全部历史记录？此操作无法撤销。")
			}
		})
		if a.historyWarn != "" {
			ui.Text(c, a.historyWarn).FontSize(11).TextColor(t.TextMuted)
		}
		if len(rows) == 0 {
			msg := "还没有请求记录"
			if len(a.history) > 0 {
				msg = "没有符合筛选条件的记录"
			}
			ui.Text(c, msg).FontSize(12).TextColor(t.TextMuted)
			return
		}

		cols := []ui.TableColumn{
			{Title: "时间", Width: 160}, {Title: "方法", Width: 70}, {Title: "URL"},
			{Title: "状态", Width: 70}, {Title: "耗时", Width: 90}, {Title: "操作", Width: 140},
		}
		ui.Table(c, nil, cols, len(rows), func(row, col int) {
			h := rows[row]
			switch col {
			case 0:
				ui.Text(c, h.Time.Format("2006-01-02 15:04:05")).FontSize(12)
			case 1:
				methodBadge(c, h.Method)
			case 2:
				ui.Text(c, h.URL).FontSize(12).Tooltip(h.URL)
			case 3:
				if h.Status > 0 {
					ui.Text(c, fmt.Sprint(h.Status)).FontSize(12).TextColor(statusColor(h.Status, t))
				} else {
					ui.Text(c, "失败").FontSize(12).TextColor(statusColor(0, t))
				}
			case 4:
				ui.Text(c, (time.Duration(h.DurationMs) * time.Millisecond).String()).FontSize(12)
			default:
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, "重放").FontSize(10).Clicked() {
						a.replayHistory(h)
					}
					if ui.Button(c, "删除").FontSize(10).Clicked() {
						a.askHistoryConfirm("delete:"+h.ID,
							"确定删除这条历史记录？此操作无法撤销。")
					}
				})
			}
		}).Grow(1)
	})
}
