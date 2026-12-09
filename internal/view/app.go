// Package view 是 mygo 原生界面层：只负责把状态画出来、把输入改回状态。
//
// 布局对齐 Java 版 v6 主窗口：顶部工具栏（新建 / 搜索 / 工作区 / 环境 /
// 未保存标记）→ 左侧图标导航栏 → 集合树 → 请求标签栏 → 请求编辑区
// （文档 / 参数 / 授权 / 请求头 / 请求体 / 脚本 / 设置）→ 响应面板
// （响应体 / 响应头 / 测试结果 / 网络日志 / 时间线）→ 底部状态栏。
package view

import (
	"fmt"

	"github.com/egoist/mygo"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
	"easy-postman-go/internal/workspace"
)

// App 是窗口的全部状态：导航页、打开的标签、布局尺寸。
type App struct {
	ws  *workspace.Workspace
	win *mygo.Window

	page  Page
	query string
	open  map[string]bool

	tabs   []*OpenTab
	active int

	railW float32
	sideW float32
	// editorPct 是请求区在「请求 / 响应」垂直分割里占的高度百分比。
	editorPct float32

	envNames []string
	envName  string
	wsName   string

	dirty    bool
	aboutMsg string

	// 性能测试页
	perfTab         int
	perfMode        string
	perfConcurrency string
	perfDuration    string
	perfStatus      string
	perfStats       *perf.Stats
	perfRunning     bool
	perfTopPct      float32
	perfShowRPS     bool
	perfShowErr     bool

	// 功能测试页
	funcTab     int
	funcSel     map[string]bool
	funcResults []HistoryEntry

	// 环境页
	envSel int

	history []HistoryEntry
}

// New 创建工作区对应的界面状态。
func New(ws *workspace.Workspace) *App {
	a := &App{
		ws:              ws,
		open:            make(map[string]bool),
		funcSel:         make(map[string]bool),
		railW:           72,
		sideW:           180,
		editorPct:       46,
		perfMode:        "固定线程数",
		perfConcurrency: "20",
		perfDuration:    "10",
		perfStatus:      "就绪",
		perfTopPct:      42,
		perfShowRPS:     true,
		envSel:          0,
	}

	// 默认展开所有分组，首次打开就能看到请求。
	ws.Walk(func(n *model.Node) {
		if n.IsGroup() && n.ID != "" {
			a.open[n.ID] = true
		}
	})

	a.envNames = []string{"无环境"}
	a.envName = "无环境"
	for _, env := range ws.Environments {
		a.envNames = append(a.envNames, env.Name)
		if env.Active {
			a.envName = env.Name
		}
	}

	if first := ws.FirstRequest(); first != nil {
		a.OpenRequest(first)
	}
	return a
}

// Attach 绑定窗口，供异步任务回写状态。
func (a *App) Attach(win *mygo.Window) { a.win = win }

// Cur 返回当前标签。
func (a *App) Cur() *OpenTab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// OpenRequest 打开一个请求：已开过就切过去，否则新建标签。
func (a *App) OpenRequest(r *model.Request) {
	for i, t := range a.tabs {
		if t.Req != nil && t.Req.ID == r.ID {
			a.active = i
			a.page = PageCollections
			return
		}
	}
	a.tabs = append(a.tabs, newTab(r))
	a.active = len(a.tabs) - 1
	a.page = PageCollections
}

// CloseTab 关闭一个标签。
func (a *App) CloseTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
}

// Save 把所有标签的改动写回工作区并落盘。
func (a *App) Save() error {
	for _, t := range a.tabs {
		t.writeBack()
	}
	if err := a.ws.Save(); err != nil {
		a.aboutMsg = "保存失败：" + err.Error()
		return err
	}
	a.dirty = false
	a.aboutMsg = fmt.Sprintf("已保存到 %s", a.ws.Dir)
	return nil
}

// activeVariables 返回当前环境的变量表。
func (a *App) activeVariables() map[string]string {
	if a.envName == "无环境" {
		return map[string]string{}
	}
	return a.ws.ActiveVariables()
}

// Menu 构建原生菜单栏。
func (a *App) Menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "保存工作区", Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				_ = a.Save()
				if a.win != nil {
					a.win.Invalidate()
				}
			}},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "关于 EasyPostman (Go)", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.aboutMsg = "EasyPostman (Go) 0.1.0 · Go + MyGo 重写版 · 工作区格式与 Java 版一致"
				if a.win != nil {
					a.win.Invalidate()
				}
			}},
		}},
	})
}

// URL 返回当前标签的 URL（供测试与无界面模式使用）。
func (a *App) URL() string {
	if t := a.Cur(); t != nil {
		return t.URL
	}
	return ""
}

// Method 返回当前标签的方法。
func (a *App) Method() string {
	if t := a.Cur(); t != nil {
		return t.Method
	}
	return ""
}
