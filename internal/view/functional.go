package view

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/functional"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// funcRow 是功能测试表格里的一行。ID / Selected 持久化；名称、方法、URL
// 每次从集合实时解析（见 funcDisplay），保证集合改动和环境切换后立即跟上。
type funcRow struct {
	ID       string
	Selected bool

	Status   int
	Duration time.Duration
	Err      string
}

// funcDisplay 从集合里取请求的最新名称/方法/实际地址。URL 用当前变量替换，
// 与历史/日志口径一致；请求已被集合删除时返回占位文本。
func (a *App) funcDisplay(id string) (name, method, url string) {
	var req *model.Request
	a.ws.Walk(func(n *model.Node) {
		if req == nil && n.IsRequest() && n.Data.ID == id {
			req = n.Data
		}
	})
	if req == nil {
		return "（请求已删除）", "-", "-"
	}
	m := strings.ToUpper(req.Method)
	return req.Name, m, resolvedURL(req, a.activeVariables())
}

// loadFuncRows 从工作区配置恢复行：按 ID 找请求，找不到（集合里已删除）就跳过。
func (a *App) loadFuncRows() {
	a.funcRows = nil
	a.funcResults = nil
	a.funcRunning = false
	a.funcStop = false
	a.funcStart = time.Time{}
	a.funcLastElapsed = 0
	a.funcTotal = 0
	a.funcGen++
	if a.funcStore == nil {
		return
	}
	if w := a.funcStore.Warning(); w != "" && a.aboutMsg == "" {
		a.aboutMsg = w
	}
	for _, saved := range a.funcStore.All() {
		var req *model.Request
		a.ws.Walk(func(n *model.Node) {
			if req == nil && n.IsRequest() && n.Data.ID == saved.RequestID {
				req = n.Data
			}
		})
		if req == nil {
			continue
		}
		a.funcRows = append(a.funcRows, funcRow{ID: req.ID, Selected: saved.Selected})
	}
}

// persistFuncRows 只把 ID 与勾选写盘，不写请求副本。
func (a *App) persistFuncRows() {
	if a.funcStore == nil {
		return
	}
	rows := make([]functional.Row, 0, len(a.funcRows))
	for _, r := range a.funcRows {
		rows = append(rows, functional.Row{RequestID: r.ID, Selected: r.Selected})
	}
	if err := a.funcStore.Replace(rows); err != nil {
		a.aboutMsg = "功能测试配置保存失败：" + err.Error()
	}
}

// confirmFuncPick 把多选弹窗里勾选的集合/请求加入表格，按 ID 去重。
func (a *App) confirmFuncPick() {
	if len(a.funcPickSel) == 0 {
		return
	}
	var picked []*model.Request
	seen := map[string]bool{}
	var walk func(n *model.Node, ancestorSelected bool)
	walk = func(n *model.Node, ancestorSelected bool) {
		on := ancestorSelected || a.funcPickSel[nodeKey(n)]
		if n.IsRequest() {
			if on && n.Data != nil && !seen[n.Data.ID] {
				seen[n.Data.ID] = true
				picked = append(picked, n.Data)
			}
			return
		}
		for _, child := range n.Children {
			walk(child, on)
		}
	}
	for _, n := range a.ws.Collections {
		walk(n, false)
	}

	existing := make(map[string]bool, len(a.funcRows))
	for _, r := range a.funcRows {
		existing[r.ID] = true
	}
	added := 0
	for _, req := range picked {
		if existing[req.ID] {
			continue
		}
		existing[req.ID] = true
		a.funcRows = append(a.funcRows, funcRow{ID: req.ID, Selected: true})
		added++
	}
	if len(a.funcRows) > 0 {
		a.persistFuncRows()
	}
	a.funcPickSel = make(map[string]bool)
	a.funcPickOpen = false
	if added == 0 && len(picked) > 0 {
		a.aboutMsg = "选中的请求已在列表中"
	}
}

// removeFuncRow 删除指定行并写盘。
func (a *App) removeFuncRow(idx int) {
	if idx < 0 || idx >= len(a.funcRows) {
		return
	}
	a.funcRows = append(a.funcRows[:idx], a.funcRows[idx+1:]...)
	a.persistFuncRows()
}

// clearFuncRows 清空全部行、结果与进度，并删除配置文件。
func (a *App) clearFuncRows() {
	a.funcRows = nil
	a.funcResults = nil
	a.funcRunning = false
	a.funcStop = false
	a.funcStart = time.Time{}
	a.funcLastElapsed = 0
	a.funcTotal = 0
	a.funcGen++
	a.funcTab = 0
	if a.funcStore != nil {
		if err := a.funcStore.Clear(); err != nil {
			a.aboutMsg = "清空功能测试配置失败：" + err.Error()
		}
	}
}

// refreshFunctional 同步集合里的请求；剔除已删除的请求。
func (a *App) refreshFunctional() {
	kept := a.funcRows[:0]
	for _, row := range a.funcRows {
		found := false
		a.ws.Walk(func(n *model.Node) {
			if !found && n.IsRequest() && n.Data.ID == row.ID {
				found = true
			}
		})
		if found {
			kept = append(kept, row)
		}
	}
	a.funcRows = kept
	a.persistFuncRows()
}

// runFunctional 顺序执行勾选的请求，逐条把结果写回表格，并切到结果页。
func (a *App) runFunctional() {
	if a.funcRunning {
		return
	}
	var picked []int
	for i := range a.funcRows {
		if a.funcRows[i].Selected {
			picked = append(picked, i)
		}
	}
	if len(picked) == 0 {
		a.aboutMsg = "先加载并勾选要运行的请求"
		return
	}

	a.funcTab = 1
	a.funcResults = nil
	a.funcRunning = true
	a.funcStop = false
	a.funcStart = time.Now()
	a.funcLastElapsed = 0
	a.funcTotal = len(picked)
	a.funcGen++
	gen := a.funcGen
	vars := a.activeVariables()
	win := a.win

	// 复制要发送的请求，避免异步运行时用户删除行导致越界。
	jobs := make([]struct {
		idx int
		req *model.Request
	}, 0, len(picked))
	for _, idx := range picked {
		var req *model.Request
		a.ws.Walk(func(n *model.Node) {
			if req == nil && n.IsRequest() && n.Data.ID == a.funcRows[idx].ID {
				req = n.Data
			}
		})
		if req != nil {
			jobs = append(jobs, struct {
				idx int
				req *model.Request
			}{idx: idx, req: req})
		}
	}

	go func() {
		for _, job := range jobs {
			if a.funcStop || gen != a.funcGen {
				break
			}
			start := time.Now()
			res, err := httpx.Send(context.Background(), job.req, vars, httpx.Options{Timeout: 30 * time.Second})
			dur := time.Since(start)
			if gen != a.funcGen {
				return
			}
			if win != nil {
				win.Update(func() {
					if gen != a.funcGen || job.idx >= len(a.funcRows) {
						return
					}
					row := &a.funcRows[job.idx]
					row.Duration = dur
					if err != nil {
						row.Status = 0
						row.Err = err.Error()
					} else {
						row.Status = res.Status
						row.Err = ""
					}
					// 结果页也记录一条，口径与历史一致（变量替换后的实际地址）。
					entry := HistoryEntry{Time: time.Now(), Method: job.req.Method, URL: resolvedURL(job.req, vars), Duration: dur}
					if err == nil {
						entry.Status = res.Status
						entry.Size = len(res.Body)
					}
					a.funcResults = append(a.funcResults, entry)
				})
			}
		}
		elapsed := time.Since(a.funcStart)
		if win != nil {
			win.Update(func() {
				if gen == a.funcGen {
					a.funcRunning = false
					a.funcLastElapsed = elapsed
				}
			})
		} else {
			a.funcRunning = false
			a.funcLastElapsed = elapsed
		}
	}()
}

// stopFunctional 停止正在执行的批量请求。
func (a *App) stopFunctional() {
	if a.funcRunning {
		a.funcStop = true
	}
}

// funcElapsed 返回已用时间（运行中实时，结束后定格）。
func (a *App) funcElapsed() time.Duration {
	if a.funcRunning && !a.funcStart.IsZero() {
		return time.Since(a.funcStart)
	}
	return a.funcLastElapsed
}

// funcProgress 返回「已完成/本次总数」；分母在运行开始时快照，
// 之后取消勾选不会改变它（与 Java 版一致）。
func (a *App) funcProgress() string {
	return fmt.Sprintf("%d/%d", len(a.funcResults), a.funcTotal)
}

// funcTableColumns 是结果表格的列定义；URL 占据剩余宽度，其余定宽。
func funcTableColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{Title: "", ID: "sel", Width: 42, Fixed: true},
		{Title: "名称", ID: "name", Width: 150},
		{Title: "URL", ID: "url"},
		{Title: "方法", ID: "method", Width: 76},
		{Title: "状态", ID: "status", Width: 70},
		{Title: "耗时", ID: "cost", Width: 84},
		{Title: "结果", ID: "result", Width: 62},
	}
}
