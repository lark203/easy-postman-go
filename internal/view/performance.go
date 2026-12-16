package view

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
	"easy-postman-go/internal/perfplan"
	"easy-postman-go/internal/script"
)

var perfModes = []string{"固定线程数", "阶梯加压", "爬坡", "尖峰"}

var perfExecOptions = []string{"按时间", "按循环次数"}

type perfPreset struct {
	Name        string
	Tip         string
	Mode        string
	Concurrency string
	Duration    string
	Steps       string
	Baseline    string
}

// perfPresets 是用户组负载配置的四个快速设置，字段对应负载配置表单。
var perfPresets = []perfPreset{
	{"快速", "5 并发 · 10 秒", "固定线程数", "5", "10", "5", "2"},
	{"标准", "20 并发 · 30 秒", "固定线程数", "20", "30", "5", "5"},
	{"阶梯", "6 阶升到 40 并发 · 30 秒", "阶梯加压", "40", "30", "6", "10"},
	{"高压", "100 并发 · 60 秒", "固定线程数", "100", "60", "5", "25"},
}

const defaultPerfAssertion = `pm.test('status is 200', function () {
    pm.response.to.have.status(200);
});`

func (a *App) defaultPerfGroup() perfplan.Group {
	return perfplan.Group{
		ID: newID("pgroup"), Name: "用户组 1", Enabled: true,
		Mode: "固定线程数", Concurrency: "20", Execution: perfplan.ExecutionTime,
		Loops: "1", Duration: "10", Steps: "5", Baseline: "5", Timeout: "30", ThinkMS: "0",
	}
}

func (a *App) defaultPerfPlan() perfplan.Plan {
	return perfplan.Plan{Version: perfplan.Version, Groups: []perfplan.Group{a.defaultPerfGroup()}}
}

func perfExecutionLabel(v string) string {
	if v == perfplan.ExecutionLoops {
		return perfExecOptions[1]
	}
	return perfExecOptions[0]
}

func perfExecutionValue(label string) string {
	if label == perfExecOptions[1] {
		return perfplan.ExecutionLoops
	}
	return perfplan.ExecutionTime
}

func perfModeValue(label string) string {
	switch label {
	case "阶梯加压":
		return perf.ModeStep
	case "爬坡":
		return perf.ModeRamp
	case "尖峰":
		return perf.ModeSpike
	default:
		return perf.ModeFixed
	}
}

func (a *App) applyPerfPreset(g *perfplan.Group, preset perfPreset) {
	if g == nil {
		return
	}
	g.Mode = preset.Mode
	g.Concurrency = preset.Concurrency
	g.Execution = perfplan.ExecutionTime
	g.Duration = preset.Duration
	g.Steps = preset.Steps
	g.Baseline = preset.Baseline
	a.perfPlanMsg = "已应用快速设置：" + preset.Tip
}

func (a *App) perfGroupByID(id string) *perfplan.Group {
	for i := range a.perfPlan.Groups {
		if a.perfPlan.Groups[i].ID == id {
			return &a.perfPlan.Groups[i]
		}
	}
	return nil
}

func (a *App) perfRequestByID(id string) (*perfplan.Group, *perfplan.Request) {
	for i := range a.perfPlan.Groups {
		g := &a.perfPlan.Groups[i]
		for j := range g.Requests {
			if g.Requests[j].ID == id {
				return g, &g.Requests[j]
			}
		}
	}
	return nil, nil
}

func (a *App) ensurePerfSelection() {
	if a.perfSel == "" {
		a.perfSel = "root"
		return
	}
	switch {
	case a.perfSel == "root":
		return
	case strings.HasPrefix(a.perfSel, "group:"):
		if a.perfGroupByID(strings.TrimPrefix(a.perfSel, "group:")) == nil {
			a.perfSel = "root"
		}
	case strings.HasPrefix(a.perfSel, "req:"):
		if _, r := a.perfRequestByID(strings.TrimPrefix(a.perfSel, "req:")); r == nil {
			a.perfSel = "root"
		}
	default:
		a.perfSel = "root"
	}
}

func (a *App) perfPlanSnapshotJSON() string {
	buf, err := json.Marshal(a.perfPlan)
	if err != nil {
		return ""
	}
	return string(buf)
}

func (a *App) preparePerfMutation() {
	a.syncPerfTabsToPlan()
	a.clearPerfTabs()
}

func (a *App) clearPerfTabs() {
	a.perfOpenTabs = make(map[string]*OpenTab)
}

// syncPerfTabsToPlan 把性能请求编辑器里的改动同步回场景中的请求副本。
func (a *App) syncPerfTabsToPlan() {
	for id, tab := range a.perfOpenTabs {
		if tab == nil {
			continue
		}
		_, r := a.perfRequestByID(id)
		if r == nil {
			continue
		}
		if r.Name != "" {
			r.Request.Name = r.Name
		}
		tab.Req = &r.Request
		tab.writeBack()
	}
}

func (a *App) perfTabFor(r *perfplan.Request) *OpenTab {
	if a.perfOpenTabs == nil {
		a.perfOpenTabs = make(map[string]*OpenTab)
	}
	if tab := a.perfOpenTabs[r.ID]; tab != nil {
		return tab
	}
	if r.Request.Method == "" {
		r.Request.Method = "GET"
	}
	tab := newTab(&r.Request)
	if r.Name != "" {
		tab.Title = r.Name
	}
	// 默认停在最有信息量的页签：有请求体看请求体，否则看请求头 / 文档。
	switch {
	case strings.TrimSpace(tab.Body) != "":
		tab.Tab = 4
	case len(tab.Headers) > 0:
		tab.Tab = 3
	}
	a.perfOpenTabs[r.ID] = tab
	return tab
}

func (a *App) syncPerfPersist() {
	if a.ws == nil {
		return
	}
	now := time.Now()
	if !a.perfCheckedAt.IsZero() && now.Sub(a.perfCheckedAt) < 400*time.Millisecond {
		return
	}
	a.perfCheckedAt = now
	a.flushPerfPersist()
}

// flushPerfPersist 立即把压测场景写盘；窗口关闭时也会调用，避免丢失最后一次编辑。
func (a *App) flushPerfPersist() {
	if a.ws == nil {
		return
	}
	a.syncPerfTabsToPlan()
	js := a.perfPlanSnapshotJSON()
	if js == a.perfSavedJSON {
		return
	}
	if err := perfplan.Save(a.ws.Dir, a.perfPlan); err != nil {
		a.perfPlanMsg = "保存压测场景失败：" + err.Error()
		return
	}
	a.perfSavedJSON = js
}

func clonePerfRequest(src *model.Request) model.Request {
	cp := *src
	cp.Params = append([]model.KV(nil), src.Params...)
	cp.PathVariables = append([]model.KV(nil), src.PathVariables...)
	cp.Headers = append([]model.KV(nil), src.Headers...)
	cp.FormData = append([]model.KV(nil), src.FormData...)
	cp.Urlencoded = append([]model.KV(nil), src.Urlencoded...)
	cp.Response = append([]byte(nil), src.Response...)
	if src.CookieJarEnabled != nil {
		v := *src.CookieJarEnabled
		cp.CookieJarEnabled = &v
	}
	return cp
}

// perfAppendRequestCopy 把一个集合请求复制进用户组。SourceID 指向原请求，
// 便于从集合刷新副本；副本的 Request.ID 仍使用原 ID，从而保留集合继承链。
func (a *App) perfAppendRequestCopy(g *perfplan.Group, src *model.Request, sourceID string) *perfplan.Request {
	if g == nil || src == nil {
		return nil
	}
	entryID := newID("preq")
	if sourceID == "" {
		sourceID = src.ID
	}
	cp := clonePerfRequest(src)
	if sourceID != "" {
		cp.ID = sourceID
	} else if cp.ID == "" {
		cp.ID = entryID
	}
	if strings.TrimSpace(cp.Method) == "" {
		cp.Method = "GET"
	}
	if strings.TrimSpace(cp.Name) == "" {
		cp.Name = "未命名请求"
	}
	g.Requests = append(g.Requests, perfplan.Request{
		ID: entryID, SourceID: sourceID, Name: cp.Name, Enabled: true, Request: cp,
	})
	return &g.Requests[len(g.Requests)-1]
}

func (a *App) addPerfGroup() {
	a.preparePerfMutation()
	idx := len(a.perfPlan.Groups) + 1
	g := a.defaultPerfGroup()
	g.Name = fmt.Sprintf("用户组 %d", idx)
	a.perfPlan.Groups = append(a.perfPlan.Groups, g)
	a.perfSel = "group:" + g.ID
	a.perfPlanMsg = "已添加用户组，请在右侧配置负载并添加请求"
}

func (a *App) deletePerfGroup(id string) {
	a.preparePerfMutation()
	for i := range a.perfPlan.Groups {
		if a.perfPlan.Groups[i].ID != id {
			continue
		}
		a.perfPlan.Groups = append(a.perfPlan.Groups[:i], a.perfPlan.Groups[i+1:]...)
		if strings.HasPrefix(a.perfSel, "group:"+id) {
			a.perfSel = "root"
		}
		break
	}
	a.ensurePerfSelection()
	a.perfPlanMsg = "已删除用户组"
}

func (a *App) addPerfCurrentToGroup(id string) {
	g := a.perfGroupByID(id)
	tab := a.Cur()
	if g == nil || tab == nil || tab.Req == nil {
		a.perfPlanMsg = "先打开一个请求再添加到用户组"
		return
	}
	a.preparePerfMutation()
	src := tab.modelRequest()
	req := a.perfAppendRequestCopy(g, src, tab.Req.ID)
	if req != nil {
		a.perfSel = "req:" + req.ID
		a.perfPlanMsg = "已把当前请求复制到用户组"
	}
}

func (a *App) deletePerfRequest(reqID string) {
	g, r := a.perfRequestByID(reqID)
	if g == nil || r == nil {
		return
	}
	gid := g.ID
	a.preparePerfMutation()
	for i := range g.Requests {
		if g.Requests[i].ID != reqID {
			continue
		}
		g.Requests = append(g.Requests[:i], g.Requests[i+1:]...)
		break
	}
	delete(a.perfOpenTabs, reqID)
	if a.perfSel == "req:"+reqID {
		a.perfSel = "group:" + gid
	}
	a.ensurePerfSelection()
	a.perfPlanMsg = "已删除请求副本"
}

func (a *App) refreshPerfRequest(r *perfplan.Request) {
	if r == nil {
		return
	}
	var src *model.Request
	a.ws.Walk(func(n *model.Node) {
		if src == nil && n.IsRequest() && n.Data != nil && n.Data.ID == r.SourceID {
			src = n.Data
		}
	})
	if src == nil {
		a.perfPlanMsg = "集合中找不到原始请求，刷新失败"
		return
	}
	a.syncPerfTabsToPlan()
	cp := clonePerfRequest(src)
	cp.ID = r.SourceID
	if strings.TrimSpace(r.Name) != "" {
		cp.Name = r.Name
	}
	r.Request = cp
	delete(a.perfOpenTabs, r.ID)
	a.perfPlanMsg = "已从集合刷新请求副本"
}

func (a *App) openPerfAssertion(r *perfplan.Request, add bool) {
	if r == nil {
		return
	}
	a.perfAssertReqID = r.ID
	a.perfAssertText = r.Assertion
	if add && strings.TrimSpace(a.perfAssertText) == "" {
		a.perfAssertText = defaultPerfAssertion
	}
	a.perfAssertOpen = true
}

func (a *App) savePerfAssertion() {
	if _, r := a.perfRequestByID(a.perfAssertReqID); r != nil {
		r.Assertion = strings.TrimSpace(a.perfAssertText)
		a.perfPlanMsg = "断言已保存"
	}
	a.perfAssertOpen = false
}

func perfGroupHint(g *perfplan.Group) string {
	if g.Execution == perfplan.ExecutionLoops {
		hint := fmt.Sprintf("按循环次数执行：每个虚拟用户按顺序执行组内请求 %s 轮。", g.Loops)
		if g.Mode != "固定线程数" {
			hint += " 循环模式下按固定并发执行；需要阶梯 / 爬坡 / 尖峰时请选择「按时间」。"
		}
		return hint
	}
	switch g.Mode {
	case "阶梯加压":
		return fmt.Sprintf("按 %s 个阶梯逐步升到 %s 并发，持续 %s 秒。", g.Steps, g.Concurrency, g.Duration)
	case "爬坡":
		return fmt.Sprintf("并发在 %s 秒内从 1 平滑爬升到 %s。", g.Duration, g.Concurrency)
	case "尖峰":
		return fmt.Sprintf("大部分时间保持 %s 并发，在中间 20%% 时间冲到峰值 %s。", g.Baseline, g.Concurrency)
	default:
		return fmt.Sprintf("全程保持 %s 并发，持续 %s 秒。", g.Concurrency, g.Duration)
	}
}

func (a *App) perfGroupSummary(g *perfplan.Group) string {
	parts := []string{g.Mode}
	if g.Concurrency != "" {
		parts = append(parts, g.Concurrency+" 并发")
	}
	if g.Execution == perfplan.ExecutionLoops {
		parts = append(parts, "循环 "+g.Loops+" 次")
	} else {
		parts = append(parts, "持续 "+g.Duration+" 秒")
	}
	if g.ThinkMS != "" && g.ThinkMS != "0" {
		parts = append(parts, "间隔 "+g.ThinkMS+"ms")
	}
	return strings.Join(parts, " · ")
}

func (a *App) perfScenarioSummary() string {
	groups, reqs := 0, 0
	for i := range a.perfPlan.Groups {
		g := &a.perfPlan.Groups[i]
		if !g.Enabled {
			continue
		}
		groups++
		for j := range g.Requests {
			if g.Requests[j].Enabled {
				reqs++
			}
		}
	}
	return fmt.Sprintf("%d 个用户组 · %d 个启用请求", groups, reqs)
}

func (a *App) performancePage(c *ui.Context) {
	a.ensurePerfSelection()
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
	// 场景栏可以拉宽，但不能把右侧负载配置区挤到放不下表单：按窗口实际可用宽度
	// 动态限制左栏上限，至少给右侧留 330 DIP。右功能面板展开时可用宽度会变小，
	// 之前固定 460 的上限会让快速设置按钮和表单溢出父卡片。
	maxSide := float32(460)
	if w, _ := c.Size(); w > 0 {
		available := w - a.railW
		if a.rightPanel != 0 {
			available -= 260
		}
		if !a.rightHidden {
			available -= 30
		}
		if limit := available - 330; limit < maxSide {
			maxSide = limit
		}
	}
	if maxSide < 240 {
		maxSide = 240
	}
	if a.perfSideW > maxSide {
		a.perfSideW = maxSide
	}
	ui.Split(c, &a.perfSideW, func() {
		ui.Column(c).Fill().MinHeight(0).MinWidth(0).Background(t.Surface).Padding(8, 10).Gap(6).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconGauge).Size(14, 14).TextColor(t.Accent)
				ui.Text(c, "压测场景").FontSize(12).Bold()
				ui.Spacer(c)
				if iconButton(c, iconPlus, "添加用户组").Clicked() {
					a.addPerfGroup()
				}
			})
			ui.Divider(c)
			ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				a.perfScenarioTree(c)
			})
			msg := a.perfPlanMsg
			if msg == "" {
				msg = "场景修改自动保存"
			}
			ui.Text(c, msg).FontSize(10).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(msg)
		})
	}, func() {
		ui.Column(c).Fill().MinHeight(0).MinWidth(0).Children(func() {
			a.perfDetail(c)
		})
	}).SplitLimits(ui.SplitLimits{FirstMin: 240, FirstMax: maxSide}).Fill().MinHeight(0)
}

func (a *App) perfScenarioTree(c *ui.Context) {
	t := c.Theme()
	var pending []func()
	ui.Column(c).Gap(2).Children(func() {
		row := ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Padding(2, 6)
		row.Label("压测场景行:root")
		if a.perfSel == "root" {
			row.Background(selectionTint(t))
		}
		row.Children(func() {
			ui.Icon(c, iconGauge).Size(14, 14).TextColor(t.Accent)
			ui.Text(c, "测试计划").FontSize(12).Bold().TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d 组", len(a.perfPlan.Groups))).FontSize(10).TextColor(t.TextMuted)
		})
		if row.Clicked() {
			a.perfSel = "root"
			a.perfPlanMsg = ""
		}
		row.ContextMenu(func(m *ui.Menu) {
			if m.Item("添加用户组").Chosen() {
				pending = append(pending, func() { a.addPerfGroup() })
			}
		})
		if len(a.perfPlan.Groups) == 0 {
			ui.Text(c, "还没有用户组，点右上角「+」添加").FontSize(11).TextColor(t.TextMuted).Padding(4, 8)
		}
		for gi := range a.perfPlan.Groups {
			g := &a.perfPlan.Groups[gi]
			grow := ui.Row(c).Height(26).Gap(5).AlignItems(ui.Center).Padding(2, 6)
			grow.Label("压测场景行:group:" + g.ID)
			if a.perfSel == "group:"+g.ID {
				grow.Background(selectionTint(t))
			}
			grow.Children(func() {
				ui.Row(c).Width(14)
				ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
				nameColor := t.Text
				if !g.Enabled {
					nameColor = t.TextMuted
				}
				if a.perfSel == "group:"+g.ID {
					nameColor = t.Accent
				}
				name := g.Name
				if strings.TrimSpace(name) == "" {
					name = "（未命名用户组）"
				}
				ui.Text(c, name).FontSize(12).TextColor(nameColor).SingleLine()
				if !g.Enabled {
					ui.RichText(c, panelChipSpan("停用", t.TextMuted)).FontSize(10)
				}
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d 个请求", len(g.Requests))).FontSize(10).TextColor(t.TextMuted)
			})
			if grow.Clicked() {
				a.perfSel = "group:" + g.ID
				a.perfPlanMsg = ""
			}
			gid, genabled := g.ID, g.Enabled
			grow.ContextMenu(func(m *ui.Menu) {
				if m.Item("添加请求").Chosen() {
					pending = append(pending, func() { a.openPerfPick(gid) })
				}
				if m.Item("添加当前请求").Disabled(a.Cur() == nil).Chosen() {
					pending = append(pending, func() { a.addPerfCurrentToGroup(gid) })
				}
				if m.Item("重命名").Chosen() {
					a.perfSel = "group:" + gid
					a.perfPlanMsg = "在右侧修改用户组名称"
				}
				toggleLabel := "停用"
				if !genabled {
					toggleLabel = "启用"
				}
				if m.Item(toggleLabel).Chosen() {
					pending = append(pending, func() {
						if gg := a.perfGroupByID(gid); gg != nil {
							gg.Enabled = !gg.Enabled
							a.perfPlanMsg = "已切换用户组启用状态"
						}
					})
				}
				m.Separator()
				if m.Item("删除用户组").Chosen() {
					pending = append(pending, func() { a.deletePerfGroup(gid) })
				}
			})
			for ri := range g.Requests {
				r := &g.Requests[ri]
				rrow := ui.Row(c).Height(26).Gap(5).AlignItems(ui.Center).Padding(2, 6)
				rrow.Label("压测场景行:req:" + r.ID)
				if a.perfSel == "req:"+r.ID {
					rrow.Background(selectionTint(t))
				}
				rrow.Children(func() {
					ui.Row(c).Width(28)
					method := r.Request.Method
					if strings.TrimSpace(method) == "" {
						method = "GET"
					}
					methodBadge(c, method)
					nameColor := t.Text
					if !r.Enabled {
						nameColor = t.TextMuted
					}
					if a.perfSel == "req:"+r.ID {
						nameColor = t.Accent
					}
					name := r.Name
					if strings.TrimSpace(name) == "" {
						name = "（未命名请求）"
					}
					ui.Text(c, name).FontSize(12).TextColor(nameColor).SingleLine()
					if !r.Enabled {
						ui.RichText(c, panelChipSpan("停用", t.TextMuted)).FontSize(10)
					}
					ui.Spacer(c)
					if strings.TrimSpace(r.TimerMS) != "" && strings.TrimSpace(r.TimerMS) != "0" {
						ui.RichText(c, panelChipSpan("定时", t.Warning)).FontSize(10)
					}
					if strings.TrimSpace(r.Assertion) != "" {
						ui.RichText(c, panelChipSpan("断言", t.Success)).FontSize(10)
					}
				})
				if rrow.Clicked() {
					a.perfSel = "req:" + r.ID
					a.perfPlanMsg = ""
				}
				rid, sourceID, renabled := r.ID, r.SourceID, r.Enabled
				rrow.ContextMenu(func(m *ui.Menu) {
					if m.Item("重命名").Chosen() {
						a.perfSel = "req:" + rid
						a.perfPlanMsg = "在右侧修改请求名称"
					}
					if m.Item("添加断言").Chosen() {
						pending = append(pending, func() {
							if _, rr := a.perfRequestByID(rid); rr != nil {
								a.openPerfAssertion(rr, strings.TrimSpace(rr.Assertion) == "")
							}
						})
					}
					if m.Item("添加定时器").Chosen() {
						pending = append(pending, func() {
							if _, rr := a.perfRequestByID(rid); rr != nil {
								if strings.TrimSpace(rr.TimerMS) == "" || strings.TrimSpace(rr.TimerMS) == "0" {
									rr.TimerMS = "1000"
								}
								a.perfSel = "req:" + rid
								a.perfPlanMsg = "已添加定时器，可在右侧修改毫秒数"
							}
						})
					}
					toggleLabel := "停用"
					if !renabled {
						toggleLabel = "启用"
					}
					if m.Item(toggleLabel).Chosen() {
						pending = append(pending, func() {
							if _, rr := a.perfRequestByID(rid); rr != nil {
								rr.Enabled = !rr.Enabled
								a.perfPlanMsg = "已切换请求启用状态"
							}
						})
					}
					if m.Item("从集合刷新副本").Disabled(sourceID == "").Chosen() {
						pending = append(pending, func() {
							if _, rr := a.perfRequestByID(rid); rr != nil {
								a.refreshPerfRequest(rr)
							}
						})
					}
					m.Separator()
					if m.Item("删除请求").Chosen() {
						pending = append(pending, func() { a.deletePerfRequest(rid) })
					}
				})
			}
		}
	})
	for _, fn := range pending {
		fn()
	}
}

func (a *App) perfDetail(c *ui.Context) {
	switch {
	case strings.HasPrefix(a.perfSel, "group:"):
		if g := a.perfGroupByID(strings.TrimPrefix(a.perfSel, "group:")); g != nil {
			a.perfGroupDetail(c, g)
			return
		}
	case strings.HasPrefix(a.perfSel, "req:"):
		if _, r := a.perfRequestByID(strings.TrimPrefix(a.perfSel, "req:")); r != nil {
			a.perfRequestDetail(c, r)
			return
		}
	}
	a.perfPlanDetail(c)
}

func (a *App) perfPlanDetail(c *ui.Context) {
	t := c.Theme()
	add := false
	gs, reqs, enabled := len(a.perfPlan.Groups), 0, 0
	for i := range a.perfPlan.Groups {
		g := &a.perfPlan.Groups[i]
		reqs += len(g.Requests)
		if g.Enabled {
			for j := range g.Requests {
				if g.Requests[j].Enabled {
					enabled++
				}
			}
		}
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(12).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconGauge).Size(15, 15).TextColor(t.Accent)
				ui.Text(c, "测试计划").FontSize(14).Bold()
			})
			ui.Text(c, "测试计划包含多个用户组；每个用户组有独立的并发 / 动力配置，并按顺序执行组内请求副本。").FontSize(12).TextColor(t.TextMuted)
			if ui.PrimaryButton(c, "添加用户组").Clicked() {
				add = true
			}
			ui.Row(c).Gap(8).Children(func() {
				perfMetricCard(c, "用户组", strconv.Itoa(gs), t.Accent)
				perfMetricCard(c, "请求副本", strconv.Itoa(reqs), t.Text)
				perfMetricCard(c, "启用请求", strconv.Itoa(enabled), t.Success)
			})
			if a.perfPlanMsg != "" {
				ui.Text(c, a.perfPlanMsg).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Text(c, "场景修改会自动保存到当前工作区，不需要手动保存 / 加载计划。").FontSize(11).TextColor(t.TextMuted)
		})
	})
	if add {
		a.addPerfGroup()
	}
}

func (a *App) perfGroupDetail(c *ui.Context, g *perfplan.Group) {
	t := c.Theme()
	addPick, addCurrent, del := false, false, false
	ui.Column(c).Fill().MinHeight(0).MinWidth(0).Padding(10).Gap(10).Children(func() {
		perfCardSection(c, "用户组", t.Accent, func() {
			perfFormRow(c, "名称", func() {
				ui.TextInput(c.Key("perf-group-name-"+g.ID), &g.Name).Label("用户组名称").FontSize(12).Width(220)
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c.Key("perf-group-enabled-"+g.ID), &g.Enabled, "启用该用户组").FontSize(11)
				ui.Text(c, fmt.Sprintf("%d 个请求", len(g.Requests))).FontSize(11).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "添加请求").FontSize(11).Clicked() {
					addPick = true
				}
				if a.Cur() != nil {
					if ui.Button(c, "添加当前请求").FontSize(11).Clicked() {
						addCurrent = true
					}
				}
				ui.Spacer(c)
				if ui.Button(c, "删除用户组").FontSize(11).Clicked() {
					del = true
				}
			})
		})
		perfCardSection(c, "负载配置", t.Warning, func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "快速设置").FontSize(11).TextColor(t.TextMuted)
				for _, preset := range perfPresets {
					preset := preset
					btn := ui.Button(c, preset.Name).FontSize(10).Tooltip(preset.Tip)
					if btn.Clicked() {
						a.applyPerfPreset(g, preset)
					}
				}
			})
			ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					perfFormRow(c, "线程模式", func() {
						ui.Select(c.Key("perf-group-mode-"+g.ID), &g.Mode, perfModes).Label("线程模式").Width(160).
							Disabled(g.Execution == perfplan.ExecutionLoops)
					})
					perfFormRow(c, "并发数", func() {
						ui.TextInput(c.Key("perf-group-conc-"+g.ID), &g.Concurrency).Label("并发数").FontSize(12).Width(110)
					})
					perfFormRow(c, "执行方式", func() {
						exec := perfExecutionLabel(g.Execution)
						if ui.Select(c.Key("perf-group-exec-"+g.ID), &exec, perfExecOptions).Label("执行方式").Width(140).Changed() {
							g.Execution = perfExecutionValue(exec)
							if g.Execution == perfplan.ExecutionLoops {
								g.Mode = "固定线程数"
							}
						}
					})
					perfFormRow(c, "循环次数", func() {
						ui.TextInput(c.Key("perf-group-loops-"+g.ID), &g.Loops).Label("循环次数").FontSize(12).Width(110).
							Disabled(g.Execution != perfplan.ExecutionLoops)
					})
					perfFormRow(c, "持续时间（秒）", func() {
						ui.TextInput(c.Key("perf-group-duration-"+g.ID), &g.Duration).Label("持续时间").FontSize(12).Width(110).
							Disabled(g.Execution == perfplan.ExecutionLoops)
					})
					perfFormRow(c, "超时（秒）", func() {
						ui.TextInput(c.Key("perf-group-timeout-"+g.ID), &g.Timeout).Label("请求超时").FontSize(12).Width(110)
					})
					perfFormRow(c, "请求间隔（毫秒）", func() {
						ui.TextInput(c.Key("perf-group-think-"+g.ID), &g.ThinkMS).Label("请求间隔").FontSize(12).Width(110)
					})
					if g.Mode == "阶梯加压" {
						perfFormRow(c, "阶梯数", func() {
							ui.TextInput(c.Key("perf-group-steps-"+g.ID), &g.Steps).Label("阶梯数").FontSize(12).Width(110)
						})
					}
					if g.Mode == "尖峰" {
						perfFormRow(c, "基准并发", func() {
							ui.TextInput(c.Key("perf-group-base-"+g.ID), &g.Baseline).Label("基准并发").FontSize(12).Width(110)
						})
					}
					ui.Text(c, perfGroupHint(g)).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, "每个虚拟用户执行完一个请求后等待「请求间隔」再发下一次，0 表示不等待。").FontSize(11).TextColor(t.TextMuted)
				})
			})
		}).Grow(1).MinHeight(0)
	})
	if addPick {
		a.openPerfPick(g.ID)
	}
	if addCurrent {
		a.addPerfCurrentToGroup(g.ID)
	}
	if del {
		a.deletePerfGroup(g.ID)
	}
}

func (a *App) perfRequestDetail(c *ui.Context, r *perfplan.Request) {
	t := c.Theme()
	refresh, del, openAssert := false, false, false
	tab := a.perfTabFor(r)
	ui.Column(c).Fill().MinHeight(0).MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().Padding(6, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Icon(c, iconInfo).Size(13, 13).TextColor(t.Warning)
			ui.Text(c, "这是请求的副本，用于性能测试。如果在集合中修改了原始请求，请点击刷新按钮更新。").
				FontSize(11).TextColor(t.TextMuted).Grow(1)
			if r.SourceID != "" {
				if iconButton(c, iconRefresh, "从集合刷新请求").Clicked() {
					refresh = true
				}
			}
		})
		ui.Row(c).Padding(6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c.Key("perf-req-enabled-"+r.ID), &r.Enabled, "启用").FontSize(11)
			ui.TextInput(c.Key("perf-req-name-"+r.ID), &r.Name).Label("请求名称").FontSize(12).Grow(1).MinWidth(80)
			if ui.Button(c, "删除").FontSize(10).Label("删除性能请求").Clicked() {
				del = true
			}
		})
		ui.Row(c).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "定时器（毫秒）").FontSize(11).TextColor(t.TextMuted)
			ui.TextInput(c.Key("perf-req-timer-"+r.ID), &r.TimerMS).Label("请求定时器（毫秒）").FontSize(12).Width(80).
				Placeholder("0").Tooltip("留空或填 0 表示不等待")
			label := "添加断言"
			if strings.TrimSpace(r.Assertion) != "" {
				label = "编辑断言"
			}
			if ui.Button(c, label).FontSize(11).Label("性能请求断言").Clicked() {
				openAssert = true
			}
			ui.Spacer(c)
		})
		target := "压测目标：" + tab.Method + " " + resolvedURL(tab.modelRequest(), a.perfVariablesFor(r.SourceID))
		ui.Row(c).Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, target).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(target)
		})
		ui.Column(c).Grow(1).MinHeight(0).MinWidth(0).Children(func() {
			a.perfRequestEditor(c, tab)
		})
	})
	if refresh {
		a.refreshPerfRequest(r)
	}
	if openAssert {
		a.openPerfAssertion(r, strings.TrimSpace(r.Assertion) == "")
	}
	if del {
		a.deletePerfRequest(r.ID)
	}
}

func (a *App) perfRequestEditor(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).MinWidth(0).Background(t.Background).Children(func() {
		ui.Row(c).Gap(8).Padding(6, 10).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &tab.Method, httpMethods).Width(88)
			a.urlField(c, tab)
		})
		ui.ScrollHorizontal(c).Padding(0, 10).Height(30).Children(func() {
			tabStripDots(c, &tab.Tab, reqTabDots(tab), reqTabs...)
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).MinHeight(0).MinWidth(0).Padding(8).Children(func() {
			a.requestTabBody(c, tab)
		})
	})
}

func perfFormRow(c *ui.Context, label string, build func()) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(110).Shrink(0)
		build()
	})
}

func (a *App) openPerfPick(groupID string) {
	a.perfPickGroupID = groupID
	a.perfPickSel = make(map[string]bool)
	a.perfPickOpen = true
}

func (a *App) perfPickGroupState(n *model.Node) ui.CheckState {
	if n == nil {
		return ui.CheckOff
	}
	total, on := 0, 0
	var walk func(*model.Node)
	walk = func(x *model.Node) {
		if x == nil {
			return
		}
		if x.IsRequest() {
			total++
			if a.perfPickSel[nodeKey(x)] {
				on++
			}
			return
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	if total == 0 {
		return ui.CheckOff
	}
	if on == 0 {
		return ui.CheckOff
	}
	if on == total {
		return ui.CheckOn
	}
	return ui.CheckMixed
}

func (a *App) perfPickSetGroup(n *model.Node, on bool) {
	if n == nil {
		return
	}
	delete(a.perfPickSel, nodeKey(n))
	var walk func(*model.Node)
	walk = func(x *model.Node) {
		if x == nil {
			return
		}
		if x.IsRequest() {
			if on {
				a.perfPickSel[nodeKey(x)] = true
			} else {
				delete(a.perfPickSel, nodeKey(x))
			}
			return
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	for _, ch := range n.Children {
		walk(ch)
	}
}

func (a *App) confirmPerfPick() {
	if len(a.perfPickSel) == 0 {
		return
	}
	g := a.perfGroupByID(a.perfPickGroupID)
	if g == nil {
		a.perfPlanMsg = "目标用户组不存在"
		return
	}
	var picked []*model.Request
	var walk func(n *model.Node, ancestor bool)
	walk = func(n *model.Node, ancestor bool) {
		if n == nil {
			return
		}
		on := ancestor || a.perfPickSel[nodeKey(n)]
		if n.IsRequest() {
			if on && n.Data != nil {
				picked = append(picked, n.Data)
			}
			return
		}
		for _, ch := range n.Children {
			walk(ch, on)
		}
	}
	for _, n := range a.ws.Collections {
		walk(n, false)
	}
	if len(picked) == 0 {
		a.perfPickOpen = false
		a.perfPickSel = make(map[string]bool)
		return
	}
	a.preparePerfMutation()
	var first *perfplan.Request
	for _, src := range picked {
		req := a.perfAppendRequestCopy(g, src, src.ID)
		if first == nil {
			first = req
		}
	}
	if first != nil {
		a.perfSel = "req:" + first.ID
	}
	a.perfPlanMsg = fmt.Sprintf("已添加 %d 个请求副本", len(picked))
	a.perfPickSel = make(map[string]bool)
	a.perfPickOpen = false
}

// perfConfigFromGroup 把用户组的界面配置转换成引擎配置。
func perfConfigFromGroup(g *perfplan.Group) (perf.Config, error) {
	concurrency, err := perfIntField(g.Concurrency, "并发数", 1, 10000)
	if err != nil {
		return perf.Config{}, err
	}
	timeout, err := perfIntField(g.Timeout, "超时（秒）", 1, 600)
	if err != nil {
		return perf.Config{}, err
	}
	think, err := perfOptionalIntField(g.ThinkMS, "请求间隔（毫秒）", 0, 600000)
	if err != nil {
		return perf.Config{}, err
	}
	cfg := perf.Config{
		Concurrency: concurrency,
		Timeout:     time.Duration(timeout) * time.Second,
		ThinkTime:   time.Duration(think) * time.Millisecond,
		Mode:        perfModeValue(g.Mode),
	}
	if g.Execution == perfplan.ExecutionLoops {
		loops, err := perfIntField(g.Loops, "循环次数", 1, 1000000)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Loops, cfg.Mode = loops, perf.ModeFixed
	} else {
		duration, err := perfIntField(g.Duration, "持续时间（秒）", 1, 86400)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Duration = time.Duration(duration) * time.Second
	}
	if cfg.Mode == perf.ModeStep {
		steps, err := perfIntField(g.Steps, "阶梯数", 2, 50)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Steps = steps
	}
	if cfg.Mode == perf.ModeSpike {
		baseline, err := perfIntField(g.Baseline, "基准并发", 1, concurrency)
		if err != nil {
			return perf.Config{}, err
		}
		cfg.Baseline = baseline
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

// perfOptionalIntField 与 perfIntField 相同，但允许留空；空值按 0 处理。
// 定时器、请求间隔都属于可选项，用户不填写时不应阻止压测启动。
func perfOptionalIntField(raw, name string, minV, maxV int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return perfIntField(raw, name, minV, maxV)
}

func (a *App) perfVariablesFor(sourceID string) map[string]string {
	out := make(map[string]string)
	for _, kv := range a.gvars {
		if kv.Enabled && kv.Key != "" {
			out[kv.Key] = kv.Value
		}
	}
	if a.envName != "无环境" && a.ws != nil {
		for k, v := range a.ws.ActiveVariables() {
			out[k] = v
		}
	}
	if sourceID != "" && a.ws != nil {
		for k, v := range a.ws.CollectionVariables(sourceID) {
			out[k] = v
		}
	}
	return out
}

func (a *App) perfValidatorFor(r *perfplan.Request, scope map[string]string) func(*httpx.Result) error {
	var parts []string
	if s := strings.TrimSpace(r.Request.Postscript); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(r.Assertion); s != "" {
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return nil
	}
	source := strings.Join(parts, "\n")
	return func(res *httpx.Result) error {
		varsCopy := make(map[string]string, len(scope))
		for k, v := range scope {
			varsCopy[k] = v
		}
		ctx := &script.Context{Vars: varsCopy}
		if res != nil {
			ctx.Response = &script.Response{
				Status:  res.Status,
				Headers: map[string][]string(res.Headers),
				Body:    string(res.Body),
			}
		}
		assertions, err := (script.Goja{}).Run(script.PhaseTests, source, ctx)
		if err != nil {
			return fmt.Errorf("断言脚本错误: %w", err)
		}
		for _, as := range assertions {
			if !as.Passed {
				msg := strings.TrimSpace(as.Message)
				if msg == "" {
					msg = as.Name
				}
				return fmt.Errorf("断言失败: %s", msg)
			}
		}
		return nil
	}
}

func (a *App) buildPerfScenario() ([]perf.ScenarioGroup, error) {
	if a.ws == nil {
		return nil, fmt.Errorf("没有工作区")
	}
	a.syncPerfTabsToPlan()
	var out []perf.ScenarioGroup
	for gi := range a.perfPlan.Groups {
		g := &a.perfPlan.Groups[gi]
		if !g.Enabled {
			continue
		}
		cfg, err := perfConfigFromGroup(g)
		if err != nil {
			name := g.Name
			if name == "" {
				name = "未命名用户组"
			}
			return nil, fmt.Errorf("用户组 %q：%w", name, err)
		}
		sg := perf.ScenarioGroup{Name: g.Name, Config: cfg}
		for ri := range g.Requests {
			r := &g.Requests[ri]
			if !r.Enabled {
				continue
			}
			sourceID := r.SourceID
			if sourceID == "" {
				sourceID = r.Request.ID
			}
			eff, _ := a.ws.ApplyInheritance(sourceID, &r.Request)
			if eff == nil {
				cp := clonePerfRequest(&r.Request)
				eff = &cp
			}
			timerMS, err := perfOptionalIntField(r.TimerMS, "定时器（毫秒）", 0, 86400000)
			if err != nil {
				return nil, fmt.Errorf("请求 %q：%w", r.Name, err)
			}
			scope := a.perfVariablesFor(sourceID)
			sg.Requests = append(sg.Requests, perf.ScenarioRequest{
				ID: r.ID, Name: r.Name, Request: eff, Timer: time.Duration(timerMS) * time.Millisecond,
				Validate: a.perfValidatorFor(r, scope), Scope: scope,
			})
		}
		if len(sg.Requests) == 0 {
			continue
		}
		out = append(out, sg)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有可运行的请求：请启用至少一个用户组并在其中添加请求")
	}
	return out, nil
}

func (a *App) runPerformance() {
	if a.perfRunning {
		return
	}
	groups, err := a.buildPerfScenario()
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
	a.perfRunning = true
	a.perfRunErr = ""
	a.perfPlanMsg = ""
	a.perfStatus = "运行中…"
	a.perfStats = nil
	a.perfSamples = nil
	a.perfLive = perf.Progress{}
	a.perfStart = time.Now()
	a.perfRunSummary = a.perfScenarioSummary()
	a.perfFinished = time.Time{}
	a.perfGen++
	gen := a.perfGen
	ctx, cancel := context.WithCancel(context.Background())
	a.perfCancel = cancel

	go func() {
		defer cancel()
		stats, err := perf.RunScenario(ctx, groups, nil, func(p perf.Progress) {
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
				ui.Checkbox(c, &a.perfShowResource, "CPU/内存").FontSize(11)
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
			if a.perfShowResource {
				if perfHasResources(samples) {
					resourceSeries := []perfChartSeries{
						{Label: "CPU %", Color: t.Danger, Value: func(s perf.Sample) float64 { return s.CPUPercent }},
						{Label: "内存 %", Color: t.Success, Value: func(s perf.Sample) float64 { return s.MemPercent }},
					}
					perfChartCard(c, "资源使用趋势", panelTeal(t), samples, resourceSeries, nil, "%", "")
				} else {
					ui.Text(c, "未采集到 CPU / 内存数据").FontSize(11).TextColor(t.TextMuted)
				}
			}
		})
	})
}

func perfHasResources(samples []perf.Sample) bool {
	for _, s := range samples {
		if s.CPUPercent > 0 || s.MemPercent > 0 || s.MemUsedMB > 0 || s.ProcessMemoryMB > 0 {
			return true
		}
	}
	return false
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

func perfCardSection(c *ui.Context, title string, accent ui.Color, build func()) ui.Element {
	t := c.Theme()
	col := ui.Column(c).FillWidth().Gap(6).Padding(9, 12).Background(t.Surface).
		BorderWidth(1).BorderColor(t.Border).Radius(6).Label("压测分区:" + title)
	col.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Width(3).Height(12).Radius(2).Background(accent)
			ui.Text(c, title).FontSize(12).Bold().TextColor(t.Text)
		})
		build()
	})
	return col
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
				ui.Text(c, "场景："+a.perfRunSummary).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(a.perfRunSummary)
			}
			a.perfMetricCards(c, st)
			a.perfPerAPICard(c, st)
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
	assertRate := "—"
	assertColor := t.TextMuted
	if st.Assertions > 0 {
		passed := st.Assertions - st.AssertionFailed
		pct := float64(passed) / float64(st.Assertions) * 100
		assertRate = fmt.Sprintf("%.1f%%", pct)
		assertColor = perfRateColor(pct, t)
	}
	ui.Row(c).Gap(8).Children(func() {
		perfMetricCard(c, "断言执行", strconv.Itoa(st.Assertions), t.Accent)
		perfMetricCard(c, "断言失败", strconv.Itoa(st.AssertionFailed), failColor)
		perfMetricCard(c, "断言通过率", assertRate, assertColor)
		perfMetricCard(c, "平均首字节（TTFB）", perfLatencyText(st.AvgTTFB), t.Text)
	})
	if len(st.Samples) > 0 {
		cpuAvg, cpuMax, memAvg, memMax, procCPUAvg, procCPUMax, procMemAvg, procMemMax := perfResourceSummary(st.Samples)
		ui.Row(c).Gap(8).Children(func() {
			perfMetricCard(c, "系统平均 CPU", fmt.Sprintf("%.1f%%", cpuAvg), t.Warning)
			perfMetricCard(c, "系统峰值 CPU", fmt.Sprintf("%.1f%%", cpuMax), t.Danger)
			perfMetricCard(c, "系统平均内存", fmt.Sprintf("%.1f%%", memAvg), t.Success)
			perfMetricCard(c, "系统峰值内存", fmt.Sprintf("%.1f%%", memMax), t.Warning)
		})
		if procCPUAvg > 0 || procCPUMax > 0 || procMemAvg > 0 || procMemMax > 0 {
			ui.Row(c).Gap(8).Children(func() {
				perfMetricCard(c, "进程平均 CPU", fmt.Sprintf("%.1f%%", procCPUAvg), t.Warning)
				perfMetricCard(c, "进程峰值 CPU", fmt.Sprintf("%.1f%%", procCPUMax), t.Danger)
				perfMetricCard(c, "进程平均内存", fmt.Sprintf("%.1f MB", procMemAvg), t.Success)
				perfMetricCard(c, "进程峰值内存", fmt.Sprintf("%.1f MB", procMemMax), t.Warning)
			})
		}
	}
}

func perfResourceSummary(samples []perf.Sample) (cpuAvg, cpuMax, memAvg, memMax, procCPUAvg, procCPUMax, procMemAvg, procMemMax float64) {
	if len(samples) == 0 {
		return
	}
	var cpuSum, memSum, procCPUSum, procMemSum float64
	for _, s := range samples {
		cpuSum += s.CPUPercent
		if s.CPUPercent > cpuMax {
			cpuMax = s.CPUPercent
		}
		memSum += s.MemPercent
		if s.MemPercent > memMax {
			memMax = s.MemPercent
		}
		procCPUSum += s.ProcessCPUPercent
		if s.ProcessCPUPercent > procCPUMax {
			procCPUMax = s.ProcessCPUPercent
		}
		procMemSum += s.ProcessMemoryMB
		if s.ProcessMemoryMB > procMemMax {
			procMemMax = s.ProcessMemoryMB
		}
	}
	n := float64(len(samples))
	return cpuSum / n, cpuMax, memSum / n, memMax, procCPUSum / n, procCPUMax, procMemSum / n, procMemMax
}

// perfPerAPICard 是按 API（请求副本）汇总的结果表，列与 Java 版性能报告对齐。
func (a *App) perfPerAPICard(c *ui.Context, st *perf.Stats) {
	t := c.Theme()
	if len(st.PerRequest) == 0 {
		return
	}
	cols := []ui.TableColumn{
		// API 名称列不设固定宽度，吸收其余列留下的空间，撑满整张表。
		{Title: "API 名称", ID: "name", MinWidth: 160},
		{Title: "总计", ID: "total", Width: 68},
		{Title: "成功", ID: "ok", Width: 64},
		{Title: "失败", ID: "failed", Width: 64},
		{Title: "成功率", ID: "rate", Width: 74},
		{Title: "断言失败", ID: "assertFail", Width: 78},
		{Title: "QPS", ID: "qps", Width: 68},
		{Title: "平均耗时", ID: "avg", Width: 80},
		{Title: "最小耗时", ID: "min", Width: 80},
		{Title: "最大耗时", ID: "max", Width: 80},
		{Title: "P90", ID: "p90", Width: 66},
		{Title: "P95", ID: "p95", Width: 66},
		{Title: "P99", ID: "p99", Width: 66},
	}
	totalRows := len(st.PerRequest) + 1
	perfCardSection(c, "API 结果明细", panelTeal(t), func() {
		ui.Table(c, nil, cols, totalRows, func(row, col int) {
			isTotal := row == len(st.PerRequest)
			name := "总计"
			total, ok, failed, assertFail := st.Total, st.OK, st.Failed, st.AssertionFailed
			qps := totalQPS(st)
			minD, avgD, maxD := st.Min, st.Avg, st.Max
			p90, p95, p99 := st.P90, st.P95, st.P99
			if !isTotal {
				rs := st.PerRequest[row]
				name = rs.Name
				total, ok, failed, assertFail = rs.Total, rs.OK, rs.Failed, rs.AssertionFailed
				qps = rs.RPS
				minD, avgD, maxD = rs.Min, rs.Avg, rs.Max
				p90, p95, p99 = rs.P90, rs.P95, rs.P99
			}
			text := func(s string, color ui.Color) {
				el := ui.Text(c, s).FontSize(11).TextColor(color)
				if isTotal {
					el.Bold()
				}
			}
			switch col {
			case 0:
				text(name, t.Text)
			case 1:
				text(strconv.Itoa(total), t.Text)
			case 2:
				text(strconv.Itoa(ok), t.Success)
			case 3:
				color := t.TextMuted
				if failed > 0 {
					color = t.Danger
				}
				text(strconv.Itoa(failed), color)
			case 4:
				rate := 0.0
				if total > 0 {
					rate = float64(ok) / float64(total) * 100
				}
				text(fmt.Sprintf("%.1f%%", rate), perfRateColor(rate, t))
			case 5:
				color := t.TextMuted
				if assertFail > 0 {
					color = t.Danger
				}
				text(strconv.Itoa(assertFail), color)
			case 6:
				text(fmt.Sprintf("%.1f", qps), t.Text)
			case 7:
				text(perfLatencyText(avgD), t.Text)
			case 8:
				text(perfLatencyText(minD), t.Text)
			case 9:
				text(perfLatencyText(maxD), t.Text)
			case 10:
				text(perfLatencyText(p90), t.Text)
			case 11:
				text(perfLatencyText(p95), t.Warning)
			case 12:
				text(perfLatencyText(p99), t.Danger)
			}
		}).Height(float32(totalRows+1)*34 + 4).FillWidth().KeepScrollbars(true).Label("性能 API 结果表")
	})
}

func totalQPS(st *perf.Stats) float64 {
	if st == nil || st.Elapsed <= 0 {
		return 0
	}
	return float64(st.Total) / st.Elapsed.Seconds()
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
			summary := a.perfRunSummary
			if summary == "" {
				summary = a.perfScenarioSummary()
			}
			perfTreeRow(c, 0, iconGauge, "压测计划", summary, t.Accent)
			for gi := range a.perfPlan.Groups {
				g := &a.perfPlan.Groups[gi]
				if !g.Enabled {
					continue
				}
				perfTreeRow(c, 1, iconFolder, g.Name, a.perfGroupSummary(g), t.Text)
				for ri := range g.Requests {
					r := &g.Requests[ri]
					if !r.Enabled {
						continue
					}
					method := r.Request.Method
					if strings.TrimSpace(method) == "" {
						method = "GET"
					}
					url := resolvedURL(&r.Request, a.perfVariablesFor(r.SourceID))
					perfTreeRow(c, 2, iconSend, r.Name, method+" "+url, methodColor(method, c.Theme()))
				}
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

func (a *App) perfReportText() string {
	st := a.perfStats
	if st == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("EasyPostman 性能测试报告\n")
	summary := a.perfRunSummary
	if summary == "" {
		summary = a.perfScenarioSummary()
	}
	fmt.Fprintf(&b, "场景: %s\n", summary)
	for gi := range a.perfPlan.Groups {
		g := &a.perfPlan.Groups[gi]
		if !g.Enabled {
			continue
		}
		reqs := 0
		for j := range g.Requests {
			if g.Requests[j].Enabled {
				reqs++
			}
		}
		fmt.Fprintf(&b, "用户组 %s: %s · %d 个请求\n", g.Name, a.perfGroupSummary(g), reqs)
	}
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
	for _, rs := range st.PerRequest {
		fmt.Fprintf(&b, "API %s: 总计=%d 成功=%d 失败=%d 断言失败=%d QPS=%.1f 平均=%s 最小=%s 最大=%s P90=%s P95=%s P99=%s\n",
			rs.Name, rs.Total, rs.OK, rs.Failed, rs.AssertionFailed, rs.RPS,
			perfLatencyText(rs.Avg), perfLatencyText(rs.Min), perfLatencyText(rs.Max),
			perfLatencyText(rs.P90), perfLatencyText(rs.P95), perfLatencyText(rs.P99))
	}
	if len(st.Samples) > 0 {
		cpuAvg, cpuMax, memAvg, memMax, procCPUAvg, procCPUMax, procMemAvg, procMemMax := perfResourceSummary(st.Samples)
		fmt.Fprintf(&b, "资源: 系统 CPU 平均=%.1f%% 峰值=%.1f%% 内存平均=%.1f%% 峰值=%.1f%%；进程 CPU 平均=%.1f%% 峰值=%.1f%% 内存平均=%.1f MB 峰值=%.1f MB\n",
			cpuAvg, cpuMax, memAvg, memMax, procCPUAvg, procCPUMax, procMemAvg, procMemMax)
	}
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
