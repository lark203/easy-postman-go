package view

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/script"
	"easy-postman-go/internal/vars"
)

// funcAssertState 是功能测试的断言结论；无断言时结果列显示 "💨"。
type funcAssertState int

const (
	funcAssertNone funcAssertState = iota
	funcAssertPass
	funcAssertFail
)

// funcAssertion 是功能测试里一条 pm.test 的结果。
type funcAssertion struct {
	Name    string
	Passed  bool
	Message string
}

// funcRequestResult 是一次请求的完整执行快照，对应 Java 版 RequestResult，
// 供执行结果页的「请求 / 响应 / 时间线 / 事件 / 测试结果」页签展示。
type funcRequestResult struct {
	ID        string // 对应 funcRows 里的请求 ID，双击可跳回集合标签
	Name      string
	Method    string
	URL       string // 变量替换后的实际地址
	Time      time.Time
	Status    int
	Cost      time.Duration
	Size      int
	Assertion funcAssertState
	Error     string
	Tests     []funcAssertion

	// 请求快照：变量替换后的请求头与请求体。
	ReqHeaders map[string]string
	ReqBody    string

	// 响应快照。
	RespHeaders http.Header
	RespBody    string
	Protocol    string
	Timing      httpx.Timing
}

// funcIteration 是一轮迭代（本版每轮把所有勾选请求各发一次）。
type funcIteration struct {
	Index   int // 从 0 起，展示时 +1
	Start   time.Time
	End     time.Time
	Results []funcRequestResult
}

// funcRunHistory 是一组执行历史（对应 Java 版 BatchExecutionHistory）。
type funcRunHistory struct {
	Start      time.Time
	End        time.Time
	Iterations []funcIteration
}

// funcPickEffective 把多选弹窗里勾选的集合展开成「集合 key + 全部后代请求 key」，
// 保证选中集合时其下请求的复选框也显示为勾选（视觉与确认结果一致）。
func (a *App) funcPickEffective() map[string]bool {
	out := make(map[string]bool, len(a.funcPickSel))
	var walk func(n *model.Node, ancestor bool)
	walk = func(n *model.Node, ancestor bool) {
		if n == nil {
			return
		}
		on := ancestor || a.funcPickSel[nodeKey(n)]
		if on {
			out[nodeKey(n)] = true
		}
		for _, ch := range n.Children {
			walk(ch, on)
		}
	}
	for _, n := range a.ws.Collections {
		walk(n, false)
	}
	return out
}

// funcPickGroupState 计算集合复选框的三态：全选 / 部分 / 未选。
func (a *App) funcPickGroupState(n *model.Node) ui.CheckState {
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
			if a.funcPickSel[nodeKey(x)] || a.funcPickSel[nodeKey(n)] {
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
		if a.funcPickSel[nodeKey(n)] {
			return ui.CheckOn
		}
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

// funcPickSetGroup 勾选/取消集合：显式写入其下所有请求 key，视觉与确认一致。
func (a *App) funcPickSetGroup(n *model.Node, on bool) {
	if n == nil {
		return
	}
	if on {
		a.funcPickSel[nodeKey(n)] = true
	} else {
		delete(a.funcPickSel, nodeKey(n))
	}
	var walk func(*model.Node)
	walk = func(x *model.Node) {
		if x == nil {
			return
		}
		if x.IsRequest() {
			if on {
				a.funcPickSel[nodeKey(x)] = true
			} else {
				delete(a.funcPickSel, nodeKey(x))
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

// openFuncRow 打开请求配置表里指定行对应的集合请求标签。
func (a *App) openFuncRow(row int) {
	if row < 0 || row >= len(a.funcRows) {
		return
	}
	a.ws.Walk(func(n *model.Node) {
		if n.IsRequest() && n.Data != nil && n.Data.ID == a.funcRows[row].ID {
			a.OpenRequest(n.Data)
		}
	})
}

// funcRunScripts 按 Java 版顺序执行前置/后置脚本；vars 在同一轮请求间共享，
// 登录脚本写入的 token 因此能被后续请求解析。
func (a *App) funcRunScripts(source string, phase script.Phase, v map[string]string, res *httpx.Result) ([]funcAssertion, string, []string) {
	if strings.TrimSpace(source) == "" {
		return nil, "", nil
	}
	ctx := &script.Context{Vars: v}
	if phase == script.PhaseTests && res != nil {
		ctx.Response = &script.Response{
			Status:  res.Status,
			Headers: map[string][]string(res.Headers),
			Body:    string(res.Body),
		}
	}
	assertions, err := (script.Goja{}).Run(phase, source, ctx)
	out := make([]funcAssertion, 0, len(assertions))
	for _, as := range assertions {
		out = append(out, funcAssertion{Name: as.Name, Passed: as.Passed, Message: as.Message})
	}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	return out, errMsg, ctx.Logs
}

// funcSnapshotRequest 生成「已发送请求」快照：变量已替换，含集合继承来的头与认证。
func (a *App) funcSnapshotRequest(eff *model.Request, v map[string]string, target string) (map[string]string, string) {
	headers := map[string]string{}
	if eff != nil {
		for _, h := range eff.Headers {
			if h.Enabled && h.Key != "" {
				headers[vars.Resolve(h.Key, v)] = vars.Resolve(h.Value, v)
			}
		}
		switch strings.ToLower(strings.TrimSpace(eff.AuthType)) {
		case "bearer token", "bearer":
			if tok := strings.TrimSpace(vars.Resolve(eff.AuthToken, v)); tok != "" && !strings.Contains(tok, "{{") {
				headers["Authorization"] = "Bearer " + tok
			}
		case "api key":
			if k := strings.TrimSpace(vars.Resolve(eff.AuthKeyName, v)); k != "" && !strings.Contains(k, "{{") &&
				!model.IsQueryPlacement(eff.AuthKeyPlace) {
				headers[k] = vars.Resolve(eff.AuthKeyValue, v)
			}
		}
		if !strings.EqualFold(strings.TrimSpace(eff.AuthType), model.AuthTypeInherit) &&
			strings.EqualFold(strings.TrimSpace(eff.AuthType), "basic auth") {
			user, pass := vars.Resolve(eff.AuthUser, v), vars.Resolve(eff.AuthPass, v)
			headers["Authorization"] = "Basic " + basicAuthValue(user, pass)
		}
	}
	cookieEnabled := eff == nil || eff.CookieJarEnabled == nil || *eff.CookieJarEnabled
	if u, err := url.Parse(target); err == nil && cookieEnabled && a.cookieStore != nil {
		if cs := a.cookieStore.Cookies(u); len(cs) > 0 {
			parts := make([]string, 0, len(cs))
			for _, c := range cs {
				parts = append(parts, c.Name+"="+c.Value)
			}
			headers["Cookie"] = strings.Join(parts, "; ")
		}
	}
	body := ""
	if eff != nil {
		body = vars.Resolve(eff.Body, v)
	}
	return headers, body
}

// runFunctional 顺序执行勾选的请求：应用集合继承、共享脚本变量与 Cookie Jar，
// 逐条写回配置表状态，并把完整快照记入执行历史供结果页展示。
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
	done := make(chan struct{})
	a.funcDone = done

	// 变量与 Cookie 在一轮执行里共享：登录脚本/响应写入后，后续请求立即可见。
	varsScope := a.activeVariables()
	opts := a.optionsFor(nil) // 含持久化 Cookie Jar 与全局请求设置
	iteration := funcIteration{Index: 0, Start: a.funcStart}
	win := a.win

	type job struct {
		idx int
		req *model.Request
	}
	jobs := make([]job, 0, len(picked))
	for _, idx := range picked {
		var req *model.Request
		a.ws.Walk(func(n *model.Node) {
			if req == nil && n.IsRequest() && n.Data != nil && n.Data.ID == a.funcRows[idx].ID {
				req = n.Data
			}
		})
		if req != nil {
			jobs = append(jobs, job{idx: idx, req: req})
		}
	}

	go func() {
		for _, j := range jobs {
			if a.funcStop || gen != a.funcGen {
				break
			}
			eff, _ := a.ws.ApplyInheritance(j.req.ID, j.req)
			if eff == nil {
				eff = j.req
			}
			started := time.Now()
			r := funcRequestResult{
				ID: j.req.ID, Name: j.req.Name, Method: strings.ToUpper(j.req.Method),
				URL: resolvedURL(eff, varsScope), Time: started,
			}
			var res *httpx.Result
			var err error

			if _, preErr, _ := a.funcRunScripts(eff.Prescript, script.PhasePreRequest, varsScope, nil); preErr != "" {
				err = fmt.Errorf("前置脚本: %s", preErr)
			} else {
				res, err = httpx.Send(context.Background(), eff, varsScope, opts)
			}
			dur := time.Since(started)
			r.Cost = dur

			// 快照请求头/体：脚本可能已改写变量，必须在发送后取。
			r.ReqHeaders, r.ReqBody = a.funcSnapshotRequest(eff, varsScope, r.URL)

			if err != nil {
				r.Status, r.Error, r.Assertion = 0, err.Error(), funcAssertFail
			} else {
				r.Status = res.Status
				r.Size = len(res.Body)
				r.RespHeaders = res.Headers
				r.RespBody = string(res.Body)
				r.Protocol = "http/1.1"
				r.Timing = res.Timing
				tests, postErr, _ := a.funcRunScripts(eff.Postscript, script.PhaseTests, varsScope, res)
				r.Tests = tests
				switch {
				case postErr != "" || r.Status >= 400:
					r.Assertion = funcAssertFail
					if postErr != "" {
						r.Error = postErr
					}
				case len(tests) > 0:
					r.Assertion = funcAssertPass
					for _, t := range tests {
						if !t.Passed {
							r.Assertion = funcAssertFail
							break
						}
					}
				default:
					r.Assertion = funcAssertNone
				}
			}
			iteration.Results = append(iteration.Results, r)

			if gen != a.funcGen {
				return
			}
			if win != nil {
				win.Update(func() {
					if gen != a.funcGen || j.idx >= len(a.funcRows) {
						return
					}
					row := &a.funcRows[j.idx]
					row.Duration = dur
					row.Status = r.Status
					row.Err = r.Error
					entry := HistoryEntry{Time: started, Method: j.req.Method, URL: r.URL, Duration: dur}
					if err == nil {
						entry.Status = res.Status
						entry.Size = len(res.Body)
					}
					a.funcResults = append(a.funcResults, entry)
				})
			} else {
				row := &a.funcRows[j.idx]
				row.Duration, row.Status, row.Err = dur, r.Status, r.Error
				entry := HistoryEntry{Time: started, Method: j.req.Method, URL: r.URL, Duration: dur}
				if err == nil {
					entry.Status, entry.Size = res.Status, len(res.Body)
				}
				a.funcResults = append(a.funcResults, entry)
			}
		}
		iteration.End = time.Now()
		elapsed := iteration.End.Sub(a.funcStart)
		commit := func() {
			if gen != a.funcGen {
				return
			}
			if a.funcHistory == nil {
				a.funcHistory = &funcRunHistory{Start: a.funcStart}
			}
			a.funcHistory.End = iteration.End
			a.funcHistory.Iterations = append(a.funcHistory.Iterations, iteration)
			a.funcResultSel = fmt.Sprintf("iter:%d", len(a.funcHistory.Iterations)-1)
			a.funcRunning = false
			a.funcLastElapsed = elapsed
			close(done)
		}
		if win != nil {
			win.Update(commit)
		} else {
			commit()
		}
	}()
}

// basicAuthValue 给请求详情快照展示 Basic 头用，避免依赖 http.Request。
func basicAuthValue(user, pass string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
}
