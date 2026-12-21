// Package view 是 mygo 原生界面层：只负责把状态画出来、把输入改回状态。
//
// 布局对齐 Java 版 v6 主窗口：顶部工具栏（新建 / 搜索 / 工作区 / 环境 /
// 未保存标记）→ 左侧图标导航栏 → 集合树 → 请求标签栏 → 请求编辑区
// （文档 / 参数 / 授权 / 请求头 / 请求体 / 脚本 / 设置）→ 响应面板
// （响应体 / 响应头 / 测试结果 / 网络日志 / 时间线）→ 底部状态栏。
package view

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"easy-postman-go/internal/cookies"
	"easy-postman-go/internal/functional"
	"easy-postman-go/internal/globals"
	"easy-postman-go/internal/history"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/perf"
	"easy-postman-go/internal/perfplan"
	"easy-postman-go/internal/settings"
	"easy-postman-go/internal/shortcut"
	"easy-postman-go/internal/workspace"
	"easy-postman-go/internal/workspaces"
)

// App 是窗口的全部状态：导航页、打开的标签、布局尺寸。
type App struct {
	ws  *workspace.Workspace
	win *mygo.Window
	// headlessMu 在无窗口测试环境中串行化后台 uiUpdate 与 View 渲染；
	// 真实窗口由 win.Update 排队到 UI 线程，不经过这把锁。
	headlessMu sync.Mutex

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
	// 环境列表的行内重命名态与待确认删除的环境（与集合列表同一套交互）。
	envRenameID   string
	envRenameText string
	envRenameSeen bool
	pendingEnv    *model.Environment

	// tabMenuOpen 是标签栏右侧「全部标签」下拉面板是否展开。
	tabMenuOpen bool
	// tabSeen 记录上一帧的 active：active 变化时把选中标签自动滚入可视区。
	tabSeen          int
	tabScrollPending bool
	wsName           string

	dirty    bool
	aboutMsg string

	// 性能测试页
	perfTab          int
	perfPlan         perfplan.Plan
	perfSel          string
	perfSideW        float32
	perfOpenTabs     map[string]*OpenTab
	perfPickOpen     bool
	perfPickSel      map[string]bool
	perfPickGroupID  string
	perfAssertOpen   bool
	perfAssertReqID  string
	perfAssertText   string
	perfSavedJSON    string
	perfCheckedAt    time.Time
	perfStatus       string
	perfStats        *perf.Stats
	perfSamples      []perf.Sample
	perfLive         perf.Progress
	perfRunning      bool
	perfCancel       func()
	perfGen          int
	perfRunErr       string
	perfPlanMsg      string
	perfRunSummary   string
	perfStart        time.Time
	perfFinished     time.Time
	perfTopPct       float32
	perfShowRPS      bool
	perfShowErr      bool
	perfShowLatency  bool
	perfShowResource bool

	// 功能测试页
	funcTab         int
	funcRows        []funcRow
	funcPickSel     map[string]bool // 多选弹窗里勾选的集合/请求（nodeKey）
	funcPickOpen    bool
	funcStart       time.Time
	funcLastElapsed time.Duration // 运行结束后定格的耗时
	funcTotal       int           // 本次运行的请求总数（快照）
	funcRunning     bool
	funcStop        bool
	funcDone        chan struct{}
	funcGen         int
	funcResults     []HistoryEntry
	funcStore       *functional.Store

	// 功能测试结果：一次运行 = 一轮迭代，逐条保存请求/响应快照与断言。
	funcHistory     *funcRunHistory
	funcResultSel   string // 结果树选中节点："root" / "iter:<n>" / "req:<n>:<m>"
	funcDetailTab   int    // 请求详情里的子页签：请求/响应/时间线/事件/测试结果
	funcResultSplit float32
	funcSelRow      int             // 请求配置表选中的行（-1 表示无）
	funcTreeOpen    map[string]bool // 执行历史树的展开状态（缺省展开）
	// 两个表格的列宽/列序：由 Table 随用户拖拽更新，随视图每帧重建而保留。
	funcCols       ui.TableLayout
	funcResultCols ui.TableLayout
	// 两个表格的列表状态必须跨帧复用：Table 的行滚动位置绑在 ListState 上，
	// 每帧新建 &ui.ListState{} 会把它当成一张全新的表，滚轮一滚就回到顶部。
	funcConfigList ui.ListState
	funcResultList ui.ListState

	// 环境页
	envSel int
	// envSplit 是环境变量 / 全局变量上下分栏的分割线高度（像素）。
	envSplit float32

	// 树的重命名态：目标节点键、编辑中的文本、是否已获得过焦点
	renameKey  string
	renameText string
	renameNode *model.Node
	renameSeen bool

	// 选中的集合（决定「新建请求」落在哪个集合下）
	selectedGroup *model.Node

	// 右侧功能栏：0 关闭、1 代码片段、2 请求概览
	rightPanel  int
	sideHidden  bool
	rightHidden bool

	// railLabels 控制左侧导航是否显示文字；false 时只留图标并收窄
	railLabels bool
	// consoleOpen 控制底部控制台面板
	consoleOpen bool
	// settingsOpen / cookiesOpen 控制两个弹窗
	settingsOpen bool
	cookiesOpen  bool
	// 设置弹窗的分类、搜索词与草稿
	settingsSection     string
	settingsQuery       string
	settingsDraftInited bool
	draft               settingsDraft
	// 导入弹窗：粘贴 JSON 后写入工作区
	importOpen bool
	importText string
	importMsg  string
	importErr  string
	// allowDupImport 勾选后跳过「重复校验」，按原行为创建副本。
	allowDupImport bool
	// 导出弹窗：目标 / 格式 / 生成结果 / 落盘文件名 / 提示
	exportOpen   bool
	exportTarget string
	exportFormat string
	exportText   string
	exportFile   string
	exportMsg    string
	exportErr    string

	// Cookie 弹窗：持久化 Jar、编辑态与提示
	cookiesQuery       string
	cookiesRefresh     int
	cookieStore        *cookies.Store
	cookieWarn         string
	cookieSel          string
	cookieEditKey      string // "" / "new" / <选中行的 key>
	cookieForm         cookieForm
	cookieMsg          string
	cookieConfirmClear bool
	// consoleH 是控制台高度，可拖动上边缘调整
	consoleH float32
	// darkMode 缓存当前主题，避免视图里调用 mygo.Theme（无窗口环境下会阻塞）
	darkMode bool
	// layoutSide 为 true 时请求与响应左右排列，否则上下
	layoutSide bool
	reqPercent float32

	// 删除确认
	confirmOpen   bool
	pendingDelete *model.Node

	// 请求历史：落盘到 <workspace>/history.json，history 只是给视图读的快照。
	hstore      *history.Store
	history     []history.Entry
	historyWarn string

	// 全局变量：落盘到 <workspace>/globals.json；gvars 是界面直接编辑的快照，
	// 未点保存也参与变量替换（与环境变量行为一致）。
	gstore *globals.Store
	gvars  []model.KV
	gWarn  string

	// 历史页的筛选条件与二次确认（T2.3）
	historyQuery       string
	historyMethod      string
	historyStatus      string
	historyConfirm     string // "" / "clear" / "delete:<id>"
	historyConfirmMsg  string
	historyConfirmOpen bool

	// 界面偏好（主题 / 布局开关与尺寸）的持久化；themeSaved 表示用户明确选过主题。
	settingsStore   *settings.Store
	themeSaved      bool
	settingsDirty   bool
	settingsTimer   *time.Timer
	settingsMu      sync.Mutex
	savedConsoleH   float32
	savedEnvSplit   float32
	savedSideW      float32
	savedReqPercent float32

	// 字体设置：uiFont 空 = 系统默认；editorFont 空 = 自动选择；editorSize 0 = 默认 13。
	uiFont     string
	editorFont string
	editorSize float32

	// 全局请求设置：标签未单独配置（reqCustom=false）时使用。
	reqFollowRedirects bool
	reqVerifyTLS       bool
	reqTimeoutSec      int
	reqProxy           string

	// 自定义快捷键：overrides 是持久化的用户覆盖（动作 id → 键位串），
	// shortcuts 是解析后的运行时绑定；shortcutCapture 非空表示正在设置页录制键位。
	shortcutOverrides map[string]string
	shortcuts         map[string]shortcut.Binding
	shortcutCapture   string
	shortcutMsg       string

	// 软件更新（mygo.Updater：GitHub Release + ed25519 签名校验）。
	updateChecking   bool
	updateDisabled   bool
	updateChecked    bool
	availableUpdate  *mygo.Update
	updateErr        string
	updateInstalling bool
	updateProgress   float64
	updateDone       chan struct{}
	lastUpdateCheck  time.Time
	updateIgnored    string
	// updateConfirmOpen 控制状态栏「新版本下载」打开的确认更新弹窗。
	updateConfirmOpen bool
	// autoChecked 表示本次进程启动后的启动自动检查已经触发过；不持久化。
	autoChecked bool

	// 文档页（接口描述）：0 分屏 / 1 编辑 / 2 预览（默认）；mdOpts 供 Markdown 渲染复用。
	docMode int
	docPct  float32
	mdOpts  markdown.Options

	// 标签页恢复：restoreTabs 对应设置项（默认开）；tabsPath 是 tabs.json，
	// tabsSavedJSON 是上次写入内容（避免无变化时重复写盘）。
	restoreTabs   bool
	tabsPath      string
	tabsSavedJSON string
	tabsCheckedAt time.Time

	// closeBehavior 控制关闭主窗口的行为（ask / tray / quit）；默认每次询问。
	closeBehavior    string
	closeConfirmOpen bool
	// appQuitting 由 main 的 OnBeforeQuit 标记，用来区分用户关闭窗口与真正退出应用。
	appQuitting bool
	// trayAvailable 表示系统托盘创建成功；托盘不可用时关闭窗口只能直接退出。
	trayAvailable bool

	// 头像 / 背景图（文件保存在工作区 .easypostman/ 下，已压缩）。
	avatarImage       *ui.Bitmap
	backgroundImage   *ui.Bitmap
	backgroundOpacity float32
	avatarDialogOpen  bool
	appearanceMsg     string
	appearanceErr     bool

	// 多工作区（本地）：wsreg 由 main 注入；nil 表示单工作区模式（-workspace 启动 / 测试）。
	wsreg        *workspaces.Registry
	wsSel        string
	wsRenameID   string
	wsRenameText string
	wsRenameSeen bool
	pendingWS    *workspaces.Workspace

	// Git 远程工作区：新增/关联弹窗、后台克隆与同步状态。
	gitDialogOpen bool
	gitDialogMode string // clone / link
	gitName       string
	gitRemote     string
	gitBranch     string
	gitErr        string
	gitBusy       bool
	gitOpDone     chan struct{}
	gitLinkID     string
	wsGitID       string
	wsGitMsg      string
	wsGitErr      bool

	// 工具集：仅保存在当前进程内存中的输入、结果与选项，不写工作区 / 设置 / 历史。
	tools toolkitState
}

// New 创建工作区对应的界面状态。
func New(ws *workspace.Workspace) *App {
	a := &App{
		open:             make(map[string]bool),
		funcPickSel:      make(map[string]bool),
		funcRows:         nil,
		funcResultSel:    "root",
		funcSelRow:       -1,
		funcTreeOpen:     make(map[string]bool),
		railW:            72,
		sideW:            200,
		editorPct:        46,
		docPct:           50,
		docMode:          2,
		perfStatus:       "就绪",
		perfTopPct:       60,
		perfSideW:        300,
		perfOpenTabs:     make(map[string]*OpenTab),
		perfPickSel:      make(map[string]bool),
		perfShowRPS:      true,
		perfShowErr:      true,
		perfShowLatency:  true,
		perfShowResource: true,
		railLabels:       true,
		consoleH:         170,
		reqPercent:       50,
		envSel:           0,
		envSplit:         280,
		tabSeen:          -1,
		exportTarget:     "选中集合",
		exportFormat:     "Postman v2.1",
		historyMethod:    "全部方法",
		historyStatus:    "全部状态",
		restoreTabs:      true,
		tools:            newToolkitState(),
	}
	a.loadWorkspace(ws)
	return a
}

// SetWorkspaceRegistry 注入本地工作区注册表（main 在默认启动方式下调用）。
// 为 nil 时工作区页只展示单工作区信息，不做多工作区管理（-workspace 启动 / 测试）。
func (a *App) SetWorkspaceRegistry(reg *workspaces.Registry) {
	a.wsreg = reg
	if reg != nil {
		a.wsSel = reg.Current().ID
	}
}

// loadWorkspace 把界面状态绑定到指定工作区：重开历史 / Cookie / 全局变量 / 设置 / 标签快照，
// 并重置与上一个工作区相关的选择状态。New 与切换工作区共用这条路径。
func (a *App) loadWorkspace(ws *workspace.Workspace) {
	// 切换工作区前取消旧标签页中仍在进行的请求，避免后台线程/连接继续运行。
	a.cancelTabs(a.tabs)
	a.ws = ws
	a.tabs = nil
	a.active = 0
	a.dirty = false
	a.open = make(map[string]bool)
	a.funcPickSel = make(map[string]bool)
	a.funcPickOpen = false
	a.funcHistory = nil
	a.funcResultSel = "root"
	a.funcSelRow = -1
	a.funcConfigList = ui.ListState{}
	a.funcResultList = ui.ListState{}
	a.funcStore = functional.Open(ws.Dir)
	a.selectedGroup = nil
	a.history = nil
	a.historyWarn = ""
	a.gvars = nil
	a.gWarn = ""
	a.envSel = 0
	a.envName = "无环境"
	a.envNames = nil
	a.tabsSavedJSON = ""
	a.tabsCheckedAt = time.Time{}
	a.wsRenameID, a.wsRenameText, a.wsRenameSeen = "", "", false
	a.pendingWS = nil
	a.wsGitID, a.wsGitMsg, a.wsGitErr = "", "", false
	a.tabMenuOpen = false
	a.historyQuery, a.historyMethod, a.historyStatus = "", "全部方法", "全部状态"

	// 界面偏好按工作区隔离：先回到默认值，再由该工作区的 settings.json 覆盖，
	// 避免切换后把上一个工作区的主题 / 布局 / 字体带过来。
	a.darkMode = false
	a.themeSaved = false
	a.railLabels = true
	a.layoutSide = false
	a.consoleOpen = false
	a.consoleH = 170
	a.envSplit = 280
	a.sideW = 200
	a.reqPercent = 50
	a.uiFont = ""
	a.editorFont = ""
	a.editorSize = 0
	a.restoreTabs = true
	a.closeBehavior = CloseBehaviorAsk
	a.closeConfirmOpen = false
	a.backgroundOpacity = defaultBackgroundOpacity
	a.avatarDialogOpen = false
	a.appearanceMsg = ""
	a.appearanceErr = false
	a.docPct = 50
	a.docMode = 2
	// 性能测试：停止上一个工作区的运行并回到默认值，随后尝试加载本工作区保存的计划。
	a.perfRunning = false
	if a.perfCancel != nil {
		a.perfCancel()
		a.perfCancel = nil
	}
	a.perfGen++
	a.perfStats = nil
	a.perfSamples = nil
	a.perfLive = perf.Progress{}
	a.perfRunErr = ""
	a.perfPlanMsg = ""
	a.perfRunSummary = ""
	a.perfStart = time.Time{}
	a.perfFinished = time.Time{}
	a.perfTab = 0
	a.perfSel = "root"
	a.perfSideW = 300
	a.perfOpenTabs = make(map[string]*OpenTab)
	a.perfPickOpen = false
	a.perfPickSel = make(map[string]bool)
	a.perfPickGroupID = ""
	a.perfAssertOpen = false
	a.perfAssertReqID, a.perfAssertText = "", ""
	a.perfStatus = "就绪"
	a.perfTopPct = 60
	a.perfShowRPS = true
	a.perfShowErr = true
	a.perfShowLatency = true
	a.perfShowResource = true
	perfPlanFromDisk := false
	if plan, ok, err := perfplan.Load(ws.Dir); err == nil && ok {
		a.perfPlan = plan
		perfPlanFromDisk = true
	} else {
		a.perfPlan = a.defaultPerfPlan()
		a.perfPlanMsg = "已创建默认测试计划，点击用户组里的「添加请求」开始压测"
	}
	if len(a.perfPlan.Groups) > 0 {
		a.perfSel = "group:" + a.perfPlan.Groups[0].ID
	}
	a.perfSavedJSON = a.perfPlanSnapshotJSON()
	a.perfCheckedAt = time.Time{}
	// 全局请求设置默认值：跟随重定向、校验 TLS、超时 30 秒、无代理。
	a.reqFollowRedirects = true
	a.reqVerifyTLS = true
	a.reqTimeoutSec = 30
	a.reqProxy = ""
	// 快捷键先回到默认绑定，随后由该工作区 settings.json 的覆盖项合并。
	a.shortcutOverrides = nil
	a.shortcutCapture = ""
	a.shortcutMsg = ""
	a.rebuildShortcuts()
	a.updateIgnored = ""
	a.lastUpdateCheck = time.Time{}

	// 历史文件是可选数据：缺失不报错，损坏回退空列表并给出提示。
	hs, err := history.Open(ws.Dir, history.DefaultCap)
	if err != nil {
		a.aboutMsg = "历史加载失败：" + err.Error()
	}
	a.hstore = hs
	a.history = hs.All()
	if w := hs.Warning(); w != "" {
		a.historyWarn = w
		a.aboutMsg = w
	}

	// Cookie 文件同样是可选数据，损坏不阻断启动。
	cs, err := cookies.Open(ws.Dir)
	if err != nil {
		a.aboutMsg = "Cookie 加载失败：" + err.Error()
	}
	a.cookieStore = cs
	if w := cs.Warning(); w != "" {
		a.cookieWarn = w
		a.aboutMsg = w
	}

	// globals.json 同样是可选数据，缺失按空、损坏回退并提示。
	gs, err := globals.Open(ws.Dir)
	if err != nil {
		a.aboutMsg = "全局变量加载失败：" + err.Error()
	}
	a.gstore = gs
	a.gvars = gs.All()
	if w := gs.Warning(); w != "" {
		a.gWarn = w
		a.aboutMsg = w
	}

	a.refreshEnvNames()
	a.envName = "无环境"
	for _, env := range ws.Environments {
		if env.Active {
			a.envName = env.Name
		}
	}

	// 默认选中第一个集合：让「新建请求」的目标一眼可见，也避免用户不知道建到哪。
	ws.Walk(func(n *model.Node) {
		if a.selectedGroup == nil && n.IsGroup() {
			a.selectedGroup = n
		}
	})

	// 恢复上次保存的界面偏好（主题 / 布局开关与尺寸）；文件缺失或损坏时保持默认。
	if st, err := settings.Open(ws.Dir); err == nil {
		a.settingsStore = st
		a.applySettingsData(st.Get())
	} else {
		a.settingsStore = nil
	}
	a.loadAppearanceImages()

	// 恢复上次打开的标签（默认开，含未保存草稿）；无快照或关闭选项时打开第一个请求。
	a.tabsPath = tabsPathFor(ws)
	if !a.restoreTabs || !a.restoreTabsFromDisk() {
		if first := ws.FirstRequest(); first != nil {
			a.OpenRequest(first)
		}
	}
	// 选中集合跟随当前激活标签所在的集合（而不是永远停在第一个集合）。
	a.syncSelectedGroupToActive()
	// 功能测试配置按工作区恢复；集合里已删除的请求会被跳过。
	a.loadFuncRows()
	// 首次打开（本工作区还没有保存过性能测试场景）时，把当前请求同步为副本，
	// 让性能测试页一打开就能直接运行；之后由场景树管理，不再自动追加。
	if !perfPlanFromDisk && a.Cur() != nil && a.Cur().Req != nil && len(a.perfPlan.Groups) > 0 && len(a.perfPlan.Groups[0].Requests) == 0 {
		src := a.Cur().modelRequest()
		a.perfAppendRequestCopy(&a.perfPlan.Groups[0], src, a.Cur().Req.ID)
		a.perfPlanMsg = ""
	}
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
			a.syncSelectedGroupToActive()
			return
		}
	}
	a.tabs = append(a.tabs, newTab(r))
	a.active = len(a.tabs) - 1
	a.page = PageCollections
	a.syncSelectedGroupToActive()
}

// findParentGroup 找到请求直接所属的集合节点。
func findParentGroup(nodes []*model.Node, reqID string) *model.Node {
	for _, n := range nodes {
		if n == nil || !n.IsGroup() {
			continue
		}
		for _, ch := range n.Children {
			if ch != nil && ch.IsRequest() && ch.Data != nil && ch.Data.ID == reqID {
				return n
			}
		}
		if g := findParentGroup(n.Children, reqID); g != nil {
			return g
		}
	}
	return nil
}

// syncSelectedGroupToActive 把选中集合对齐到当前激活标签所在的集合。
func (a *App) syncSelectedGroupToActive() {
	cur := a.Cur()
	if cur == nil || cur.Req == nil || a.ws == nil {
		return
	}
	if g := findParentGroup(a.ws.Collections, cur.Req.ID); g != nil {
		a.selectedGroup = g
	}
}

// CloseTab 关闭一个标签。
func (a *App) CloseTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	closed := a.tabs[i]
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
	// 关闭正在发送的标签时取消请求，避免后台 goroutine / SSE / WebSocket 连接泄漏。
	a.cancelSend(closed)
	a.flushTabs()
}

// cancelTabs 取消一组标签中仍在进行的请求（关闭标签、删除请求、切换工作区时使用）。
func (a *App) cancelTabs(tabs []*OpenTab) {
	for _, tab := range tabs {
		a.cancelSend(tab)
	}
}

// nodeKey 给树节点一个稳定标识：分组用 ID，请求用其 data.ID。
func nodeKey(n *model.Node) string {
	if n.IsRequest() {
		return n.Data.ID
	}
	return n.ID
}

// StartRename 让某个节点进入重命名态。
func (a *App) StartRename(n *model.Node, current string) {
	a.renameKey = nodeKey(n)
	a.renameText = current
	a.renameNode = n
	a.renameSeen = false
}

// RequestDelete 打开删除确认。删除是不可逆操作，必须先确认。
func (a *App) RequestDelete(n *model.Node) {
	a.pendingDelete = n
	a.confirmOpen = true
}

// deletePending 执行挂起的删除：连子项一起移除，并关掉相关标签。
func (a *App) deletePending() {
	n := a.pendingDelete
	a.pendingDelete = nil
	if n == nil {
		return
	}

	removed := map[string]bool{}
	if n.IsRequest() {
		removed[n.Data.ID] = true
	} else {
		var walk func(*model.Node)
		walk = func(x *model.Node) {
			if x.IsRequest() {
				removed[x.Data.ID] = true
			}
			for _, ch := range x.Children {
				walk(ch)
			}
		}
		walk(n)
	}

	a.ws.Collections, _ = removeNode(a.ws.Collections, n)
	if a.selectedGroup == n {
		a.selectedGroup = nil
	}

	// 关掉被删请求对应的标签，并修正当前索引。
	if len(removed) > 0 {
		var kept []*OpenTab
		var removedTabs []*OpenTab
		activeID := ""
		if cur := a.Cur(); cur != nil && cur.Req != nil {
			activeID = cur.Req.ID
		}
		for _, tab := range a.tabs {
			if tab.Req != nil && removed[tab.Req.ID] {
				removedTabs = append(removedTabs, tab)
				continue
			}
			kept = append(kept, tab)
		}
		a.cancelTabs(removedTabs)
		a.tabs = kept
		a.active = 0
		for i, tab := range kept {
			if tab.Req != nil && tab.Req.ID == activeID {
				a.active = i
				break
			}
		}
		if a.active >= len(kept) {
			a.active = len(kept) - 1
		}
		if a.active < 0 {
			a.active = 0
		}
	}

	a.CancelRename()
	a.dirty = true
	a.persistStructure()
}

// removeNode 从树里摘掉节点，返回新切片与是否命中。
func removeNode(list []*model.Node, target *model.Node) ([]*model.Node, bool) {
	for i, n := range list {
		if n == target {
			return append(list[:i], list[i+1:]...), true
		}
		if len(n.Children) > 0 {
			if kids, ok := removeNode(n.Children, target); ok {
				n.Children = kids
				return list, true
			}
		}
	}
	return list, false
}

// CommitRename 落地重命名：分组改 Name，请求改 Data.Name 并同步已打开的标签。
func (a *App) CommitRename() {
	n := a.renameNode
	name := strings.TrimSpace(a.renameText)
	if n != nil && name != "" {
		if n.IsRequest() {
			n.Data.Name = name
			for _, tab := range a.tabs {
				if tab.Req != nil && tab.Req.ID == n.Data.ID {
					tab.Title = name
				}
			}
		} else {
			n.Name = name
		}
		a.dirty = true
		a.persistStructure()
	}
	a.CancelRename()
}

// CancelRename 退出重命名态。
func (a *App) CancelRename() {
	a.renameKey, a.renameText, a.renameNode = "", "", nil
}

// SetDark 同步当前主题状态（由 main 在窗口就绪后调用）。
func (a *App) SetDark(v bool) { a.darkMode = v }

// DarkTheme 返回当前是否深色主题（供 main 恢复主题与测试使用）。
func (a *App) DarkTheme() bool { return a.darkMode }

// HasSavedTheme 返回用户是否明确选过主题（未选过则启动时跟随系统）。
func (a *App) HasSavedTheme() bool { return a.themeSaved }

// toggleTheme 切换明暗主题；无窗口（测试）时只改缓存值。切换后立即落盘。
func (a *App) toggleTheme() {
	if a.win == nil {
		a.darkMode = !a.darkMode
		a.saveSettings()
		return
	}
	if a.darkMode {
		mygo.Theme.SetSource(mygo.ThemeLight)
	} else {
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	a.darkMode = mygo.Theme.IsDark()
	a.saveSettings()
}

// applySettingsData 把已保存的界面偏好覆盖到默认值（nil 项保持默认），尺寸夹紧到合法范围。
func (a *App) applySettingsData(d settings.Data) {
	if d.Dark != nil {
		a.darkMode = *d.Dark
		a.themeSaved = true
	}
	if d.RailLabels != nil {
		a.railLabels = *d.RailLabels
	}
	if d.LayoutSide != nil {
		a.layoutSide = *d.LayoutSide
	}
	if d.ConsoleOpen != nil {
		a.consoleOpen = *d.ConsoleOpen
	}
	if d.ConsoleH != nil {
		a.consoleH = clampF(*d.ConsoleH, 90, 420)
	}
	if d.EnvSplit != nil {
		a.envSplit = clampF(*d.EnvSplit, 120, 560)
	}
	if d.SideW != nil {
		a.sideW = clampF(*d.SideW, 150, 260)
	}
	if d.ReqPercent != nil {
		a.reqPercent = clampF(*d.ReqPercent, 15, 85)
	}
	if d.UIFont != nil {
		a.uiFont = *d.UIFont
	}
	if d.EditorFont != nil {
		a.editorFont = *d.EditorFont
	}
	if d.EditorSize != nil {
		a.editorSize = clampF(*d.EditorSize, 10, 24)
	}
	if d.RestoreTabs != nil {
		a.restoreTabs = *d.RestoreTabs
	}
	if d.CloseBehavior != nil {
		a.closeBehavior = normalizeCloseBehavior(*d.CloseBehavior)
	}
	if d.BackgroundOpacity != nil {
		a.backgroundOpacity = clampF(*d.BackgroundOpacity, 0, 1)
	}
	a.open = make(map[string]bool, len(d.OpenGroups))
	for _, id := range d.OpenGroups {
		if id != "" {
			a.open[id] = true
		}
	}
	if d.ReqFollowRedirects != nil {
		a.reqFollowRedirects = *d.ReqFollowRedirects
	}
	if d.ReqVerifyTLS != nil {
		a.reqVerifyTLS = *d.ReqVerifyTLS
	}
	if d.ReqTimeoutSec != nil {
		a.reqTimeoutSec = clampInt(*d.ReqTimeoutSec, 1, 600)
	}
	if d.ReqProxy != nil {
		a.reqProxy = strings.TrimSpace(*d.ReqProxy)
	}
	if len(d.Shortcuts) > 0 {
		a.shortcutOverrides = cloneStringMap(d.Shortcuts)
	}
	a.rebuildShortcuts()
	if d.IgnoredVersion != nil {
		a.updateIgnored = *d.IgnoredVersion
	}
	if d.LastUpdateCheck != nil {
		a.lastUpdateCheck = *d.LastUpdateCheck
	}
	a.rememberLayoutSizes()
}

// applyUIFont 把「界面字体」应用到当前主题：只覆盖字体族，不动颜色与字号。
// 在 View 开头调用一次；mygo 切换主题重建 theme 后这里会重新覆盖。
func (a *App) applyUIFont(c *ui.Context) {
	t := c.Theme()
	if t.Font == a.uiFont {
		return
	}
	tt := *t
	tt.Font = a.uiFont
	c.SetTheme(&tt)
}

// invalidateEditorStates 清空各标签的编辑器缓存，字体/字号改动后下次渲染按新设置重建。
func (a *App) invalidateEditorStates() {
	for _, t := range a.tabs {
		t.DocState, t.BodyState, t.PreState, t.PostState, t.RespState = nil, nil, nil, nil, nil
	}
}

// cloneStringMap 复制字符串映射，空映射返回 nil（JSON omitempty）。
func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// rememberLayoutSizes 记录当前布局尺寸为「已落盘值」，View 据此判断拖拽是否产生新变化。
func (a *App) rememberLayoutSizes() {
	a.savedConsoleH = a.consoleH
	a.savedEnvSplit = a.envSplit
	a.savedSideW = a.sideW
	a.savedReqPercent = a.reqPercent
}

// syncLayoutSizes 供 View 每帧调用：拖拽改动了布局尺寸就标记待保存。
func (a *App) syncLayoutSizes() {
	if a.consoleH != a.savedConsoleH || a.envSplit != a.savedEnvSplit ||
		a.sideW != a.savedSideW || a.reqPercent != a.savedReqPercent {
		a.markSettingsDirty()
	}
}

// markSettingsDirty 400ms 节流写盘：拖拽期间不会每帧写文件，停止后仍会落盘。
func (a *App) markSettingsDirty() {
	if a.settingsStore == nil {
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	a.settingsDirty = true
	if a.settingsTimer != nil {
		return
	}
	a.settingsTimer = time.AfterFunc(400*time.Millisecond, func() {
		a.uiUpdate(func() {
			a.settingsMu.Lock()
			defer a.settingsMu.Unlock()
			a.settingsTimer = nil
			if a.settingsDirty {
				a.settingsDirty = false
				a.saveSettings()
			}
		})
	})
}

// saveSettings 把当前界面偏好与布局尺寸写入 settings.json。
func (a *App) saveSettings() {
	if a.settingsStore == nil {
		return
	}
	dark, rail, side, console := a.darkMode, a.railLabels, a.layoutSide, a.consoleOpen
	ch, es, sw, rp := a.consoleH, a.envSplit, a.sideW, a.reqPercent
	uiFont, editorFont, editorSize := a.uiFont, a.editorFont, a.editorSize
	restoreTabs := a.restoreTabs
	closeBehavior := a.closeBehavior
	backgroundOpacity := a.backgroundOpacity
	rf, rv, rt, rproxy := a.reqFollowRedirects, a.reqVerifyTLS, a.reqTimeoutSec, a.reqProxy
	d := settings.Data{
		Dark: &dark, RailLabels: &rail, LayoutSide: &side, ConsoleOpen: &console,
		ConsoleH: &ch, EnvSplit: &es, SideW: &sw, ReqPercent: &rp,
		UIFont: &uiFont, EditorFont: &editorFont, EditorSize: &editorSize,
		RestoreTabs:        &restoreTabs,
		CloseBehavior:      &closeBehavior,
		BackgroundOpacity:  &backgroundOpacity,
		OpenGroups:         a.openGroupIDs(),
		ReqFollowRedirects: &rf, ReqVerifyTLS: &rv, ReqTimeoutSec: &rt, ReqProxy: &rproxy,
		Shortcuts: cloneStringMap(a.shortcutOverrides),
	}
	if a.updateIgnored != "" {
		ignored := a.updateIgnored
		d.IgnoredVersion = &ignored
	}
	if !a.lastUpdateCheck.IsZero() {
		last := a.lastUpdateCheck
		d.LastUpdateCheck = &last
	}
	if err := a.settingsStore.Save(d); err != nil {
		a.aboutMsg = "设置保存失败：" + err.Error()
		return
	}
	a.themeSaved = true
	a.rememberLayoutSizes()
}

// PersistRuntimeState 在窗口关闭时同步保存界面运行态：打开的标签 / 草稿、布局设置、
// 功能测试勾选与压测场景。请求正文仍遵守显式「保存」，不会在这里自动写回集合。
func (a *App) PersistRuntimeState() {
	a.flushTabs()
	a.flushPerfPersist()
	a.persistFuncRows()
	a.saveSettings()
}

// openGroupIDs 返回当前工作区中处于展开状态的分组 ID（排序后写盘，避免顺序抖动）。
func (a *App) openGroupIDs() []string {
	if a.ws == nil {
		return nil
	}
	var ids []string
	a.ws.Walk(func(n *model.Node) {
		if n.IsGroup() && n.ID != "" && a.open[n.ID] {
			ids = append(ids, n.ID)
		}
	})
	sort.Strings(ids)
	return ids
}

// RailLabels 返回左侧导航是否显示文字（供测试使用）。
func (a *App) RailLabels() bool { return a.railLabels }

// ConsoleHeight 返回控制台当前高度（供测试使用）。
func (a *App) ConsoleHeight() float32 { return a.consoleH }

// LayoutSide 返回请求与响应是否左右排列（供测试使用）。
func (a *App) LayoutSide() bool { return a.layoutSide }

// SelectedGroup 返回当前选中的集合（供测试与界面使用）。
func (a *App) SelectedGroup() *model.Node { return a.selectedGroup }

// newRequestForSelection 新建请求：选中集合时落到该集合下，否则落第一个集合。
func (a *App) newRequestForSelection() {
	if a.selectedGroup != nil {
		a.newRequestIn(a.selectedGroup, false)
		return
	}
	a.newRequest()
}

// closeOthers 只保留第 keep 个标签。
func (a *App) closeOthers(keep int) {
	if keep < 0 || keep >= len(a.tabs) {
		return
	}
	kept := a.tabs[keep]
	for _, tab := range a.tabs {
		if tab != kept {
			a.cancelSend(tab)
		}
	}
	a.tabs = []*OpenTab{kept}
	a.active = 0
	a.flushTabs()
}

// closeRight 关闭第 from 个标签右侧的全部标签。
func (a *App) closeRight(from int) {
	if from < 0 || from >= len(a.tabs) {
		return
	}
	a.cancelTabs(a.tabs[from+1:])
	a.tabs = a.tabs[:from+1]
	if a.active > from {
		a.active = from
	}
	a.flushTabs()
}

// closeAllTabs 关闭全部标签。
func (a *App) closeAllTabs() {
	a.cancelTabs(a.tabs)
	a.tabs = nil
	a.active = 0
	a.flushTabs()
}

// TabCount 返回已打开标签数（供测试与界面判断）。
func (a *App) TabCount() int { return len(a.tabs) }

// Save 把所有标签的改动写回工作区并落盘。
func (a *App) Save() error {
	for _, t := range a.tabs {
		t.writeBack()
		// 重放等临时标签不在集合树里：保存时自动挂进当前集合，
		// 否则改动只留在内存，重开工作区就丢了。
		if t.Req != nil && a.ws.FindRequest(t.Req.ID) == nil {
			a.attachTempRequest(t)
		}
	}
	if err := a.persistWorkspace(); err != nil {
		return err
	}
	a.dirty = false
	for _, t := range a.tabs {
		t.markSaved()
	}
	a.aboutMsg = fmt.Sprintf("已保存到 %s", a.ws.Dir)
	return nil
}

// hasUnsavedChanges 判断当前工作区或任一打开标签是否有尚未落盘的编辑。
func (a *App) hasUnsavedChanges() bool {
	if a.dirty {
		return true
	}
	for _, t := range a.tabs {
		if t != nil && t.isDirty() {
			return true
		}
	}
	return false
}

// SaveCurrentTab 只保存当前激活的请求标签：写回该请求并落盘，
// 不改动其他标签的未保存编辑（它们的未保存圆点保留）。
func (a *App) SaveCurrentTab() error {
	tab := a.Cur()
	if tab == nil {
		return nil
	}
	tab.writeBack()
	if tab.Req != nil && a.ws.FindRequest(tab.Req.ID) == nil {
		a.attachTempRequest(tab)
	}
	if err := a.persistWorkspace(); err != nil {
		return err
	}
	tab.markSaved()
	anyDirty := false
	for _, t := range a.tabs {
		if t.isDirty() {
			anyDirty = true
			break
		}
	}
	if !anyDirty {
		a.dirty = false
	}
	a.aboutMsg = fmt.Sprintf("已保存到 %s", a.ws.Dir)
	return nil
}

// persistWorkspace 把工作区模型与全局变量写盘（不触碰标签编辑态）。
func (a *App) persistWorkspace() error {
	if err := a.ws.Save(); err != nil {
		a.aboutMsg = "保存失败：" + err.Error()
		return err
	}
	if a.gstore != nil {
		if err := a.gstore.Replace(a.gvars); err != nil {
			a.aboutMsg = "全局变量保存失败：" + err.Error()
			return err
		}
	}
	return nil
}

// attachTempRequest 把不在集合树里的标签请求（重放产生的临时请求）挂进当前选中集合，
// 分配稳定 ID；没有集合时新建一个「我的集合」。挂入后标签与节点共享同一个 *model.Request，
// 后续保存继续写回同一节点，不会重复建档。
func (a *App) attachTempRequest(t *OpenTab) {
	target := a.selectedGroup
	if target == nil || !target.IsGroup() {
		target = nil
		for _, n := range a.ws.Collections {
			if n != nil && n.IsGroup() {
				target = n
				break
			}
		}
	}
	if target == nil {
		target = &model.Node{Type: "group", ID: newID("col"), Name: "我的集合"}
		a.ws.Collections = append(a.ws.Collections, target)
	}
	r := t.Req
	// 重放 ID 是临时的（replay-*），入树后换稳定唯一 ID，避免与下次重放冲突。
	if r.ID == "" || strings.HasPrefix(r.ID, "replay-") {
		r.ID = newID("req")
	}
	target.Children = append(target.Children, &model.Node{Type: "request", Data: r})
	if target.ID != "" {
		a.open[target.ID] = true
		a.saveSettings()
	}
	a.dirty = true
	if target.Name != "" {
		a.aboutMsg = "已保存到集合「" + target.Name + "」"
	}
}

// persistStructure 把结构变更（新增/删除/重命名集合与请求、新建环境）立即落盘。
//
// 只写工作区模型，不 writeBack 标签：请求内容的编辑仍由「保存」按钮与标签圆点管理，
// 结构操作不该顺手把用户尚未保存的编辑一起固化。
func (a *App) persistStructure() {
	if err := a.ws.Save(); err != nil {
		a.aboutMsg = "保存失败：" + err.Error()
		return
	}
	a.aboutMsg = "已保存到 " + a.ws.Dir
}

// persistEnvVars 环境变量 / 全局变量编辑后立即落盘。
// 只写 environments.json 与 globals.json，不重写 collections.json。
func (a *App) persistEnvVars() {
	if err := a.ws.SaveEnvironments(); err != nil {
		a.aboutMsg = "环境保存失败：" + err.Error()
		return
	}
	if a.gstore != nil {
		if err := a.gstore.Replace(a.gvars); err != nil {
			a.aboutMsg = "全局变量保存失败：" + err.Error()
			return
		}
	}
	a.aboutMsg = "已保存到 " + a.ws.Dir
}

// envByID 按 ID 找环境（ID 才是稳定身份，名字可改、可能重名）。
func (a *App) envByID(id string) *model.Environment {
	for i := range a.ws.Environments {
		if a.ws.Environments[i].ID == id {
			return &a.ws.Environments[i]
		}
	}
	return nil
}

// StartEnvRename 让环境行进入重命名态（右键菜单触发）。
func (a *App) StartEnvRename(env *model.Environment) {
	a.envRenameID = env.ID
	a.envRenameText = env.Name
	a.envRenameSeen = false
}

// CancelEnvRename 退出环境重命名态。
func (a *App) CancelEnvRename() {
	a.envRenameID, a.envRenameText, a.envRenameSeen = "", "", false
}

// CommitEnvRename 提交环境改名：同步当前环境 / 下拉并立即落盘。
func (a *App) CommitEnvRename() {
	env := a.envByID(a.envRenameID)
	name := strings.TrimSpace(a.envRenameText)
	if env != nil && name != "" && name != env.Name {
		env.Name = name
		a.envRenamed(env)
	}
	a.CancelEnvRename()
}

// RequestDeleteEnv 打开环境删除确认。
func (a *App) RequestDeleteEnv(env *model.Environment) {
	a.pendingEnv = env
	a.confirmOpen = true
}

// deletePendingEnv 执行环境删除：移除、修当前选择、同步下拉并落盘。
func (a *App) deletePendingEnv() {
	env := a.pendingEnv
	a.pendingEnv = nil
	if env == nil {
		return
	}
	idx := -1
	for i := range a.ws.Environments {
		if a.ws.Environments[i].ID == env.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	wasCurrent := a.ws.Environments[idx].Name == a.envName || a.ws.Environments[idx].Active
	a.ws.Environments = append(a.ws.Environments[:idx], a.ws.Environments[idx+1:]...)
	if wasCurrent {
		a.envName = "无环境"
	}
	if a.envSel >= len(a.ws.Environments) {
		a.envSel = len(a.ws.Environments) - 1
	}
	if a.envSel < 0 {
		a.envSel = 0
	}
	a.refreshEnvNames()
	a.dirty = true
	a.persistEnvVars()
}

// refreshEnvNames 按当前环境列表重建下拉选项（「无环境」始终在首位）。
func (a *App) refreshEnvNames() {
	a.envNames = []string{"无环境"}
	for _, env := range a.ws.Environments {
		a.envNames = append(a.envNames, env.Name)
	}
}

// activeVariables 按「全局 < 环境 < 集合 < 本次发送临时」合并变量表。
//
// 临时变量由前置脚本在 send 里写进返回的 map，天然处于最高优先级；
// 集合变量按当前请求的父链合并（内层覆盖外层），与环境互不干扰。
func (a *App) activeVariables() map[string]string {
	out := make(map[string]string)
	for _, kv := range a.gvars {
		if kv.Enabled && kv.Key != "" {
			out[kv.Key] = kv.Value
		}
	}
	if a.envName != "无环境" {
		for k, v := range a.ws.ActiveVariables() {
			out[k] = v
		}
	}
	if tab := a.Cur(); tab != nil && tab.Req != nil {
		for k, v := range a.ws.CollectionVariables(tab.Req.ID) {
			out[k] = v
		}
	}
	return out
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
