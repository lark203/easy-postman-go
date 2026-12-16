package view

import (
	"encoding/json"
	"os"
	"time"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
	"easy-postman-go/internal/workspace"
)

// tabsFileName 是工作区运行时目录里的标签页快照文件名。
const tabsFileName = "tabs.json"

// tabReqCustom 是标签单独覆盖的请求设置（缺省时跟随全局）。
type tabReqCustom struct {
	FollowRedirects bool   `json:"followRedirects"`
	VerifyTLS       bool   `json:"verifyTLS"`
	TimeoutSec      string `json:"timeoutSec"`
	Proxy           string `json:"proxy,omitempty"`
}

// tabSnapshot 是单个标签的持久化快照：完整请求（当前编辑值，含未保存草稿）+ 页签状态。
type tabSnapshot struct {
	Req       *model.Request `json:"req"`
	Tab       int            `json:"tab,omitempty"`
	ScriptTab int            `json:"scriptTab,omitempty"`
	RespTab   int            `json:"respTab,omitempty"`
	ReqCustom *tabReqCustom  `json:"reqCustom,omitempty"`
}

// tabsFile 是 tabs.json 的结构：激活位置 + 按显示顺序排列的标签。
type tabsFile struct {
	Active int           `json:"active"`
	Tabs   []tabSnapshot `json:"tabs"`
}

func tabsPathFor(ws *workspace.Workspace) string {
	if ws == nil || ws.Dir == "" {
		return ""
	}
	return storefile.Ensure(ws.Dir, tabsFileName)
}

// snapshotTabs 把当前打开的标签收成快照（请求用当前编辑值，草稿一并保存）。
func (a *App) snapshotTabs() tabsFile {
	f := tabsFile{Active: a.active}
	for _, t := range a.tabs {
		if t == nil || t.Req == nil {
			continue
		}
		snap := tabSnapshot{
			Req: t.modelRequest(), Tab: t.Tab, ScriptTab: t.ScriptTab, RespTab: t.RespTab,
		}
		if t.reqCustom {
			snap.ReqCustom = &tabReqCustom{
				FollowRedirects: t.FollowRedirects, VerifyTLS: t.VerifyTLS,
				TimeoutSec: t.TimeoutSec, Proxy: t.Proxy,
			}
		}
		f.Tabs = append(f.Tabs, snap)
	}
	return f
}

// tabsSnapshotJSON 返回当前标签快照的 JSON 文本（用于判断是否有变化）。
func (a *App) tabsSnapshotJSON() string {
	buf, err := json.Marshal(a.snapshotTabs())
	if err != nil {
		return ""
	}
	return string(buf)
}

// tabContentSnapshots 按请求 ID 记录每个打开标签的内容快照，供 Git 同步完成时
// 只刷新同步期间没有编辑过的标签。
func (a *App) tabContentSnapshots() map[string]string {
	out := make(map[string]string, len(a.tabs))
	for _, t := range a.tabs {
		if t == nil || t.Req == nil {
			continue
		}
		out[t.Req.ID] = snapshotOf(t.modelRequest())
	}
	return out
}

// flushTabs 立即把当前标签快照写入 <workspace>/.easypostman/tabs.json（无变化不写）。
func (a *App) flushTabs() {
	if a.tabsPath == "" {
		return
	}
	js := a.tabsSnapshotJSON()
	if js == "" || js == a.tabsSavedJSON {
		return
	}
	if err := writeFileAtomic(a.tabsPath, []byte(js)); err != nil {
		a.aboutMsg = "标签页保存失败：" + err.Error()
		return
	}
	a.tabsSavedJSON = js
}

// syncTabsPersist 供 View 每帧调用：最多每 300ms 检查一次快照，有变化才写盘。
// 这样编辑草稿、增删标签、切子页签后最迟 300ms 内落盘，且不会每帧写文件。
func (a *App) syncTabsPersist() {
	if a.tabsPath == "" {
		return
	}
	now := time.Now()
	if !a.tabsCheckedAt.IsZero() && now.Sub(a.tabsCheckedAt) < 300*time.Millisecond {
		return
	}
	a.tabsCheckedAt = now
	a.flushTabs()
}

// restoreTabsFromDisk 按 tabs.json 重建上次打开的标签（含未保存草稿与页签状态）。
// 返回 false 表示没有可用快照（由调用方回退到「打开第一个请求」）。
// 快照合法但标签为空（上次关闭了所有标签）时返回 true 且不打开任何标签。
func (a *App) restoreTabsFromDisk() bool {
	buf, err := os.ReadFile(a.tabsPath)
	if err != nil || len(buf) == 0 {
		return false
	}
	var f tabsFile
	if err := json.Unmarshal(buf, &f); err != nil {
		return false
	}
	if len(f.Tabs) == 0 {
		a.cancelTabs(a.tabs)
		a.tabs = nil
		a.active = 0
		a.tabsSavedJSON = a.tabsSnapshotJSON()
		return true
	}
	tabs := make([]*OpenTab, 0, len(f.Tabs))
	for _, snap := range f.Tabs {
		if snap.Req == nil {
			continue
		}
		t := newTab(snap.Req)
		t.Tab = clampInt(snap.Tab, 0, len(reqTabs)-1)
		t.ScriptTab = clampInt(snap.ScriptTab, 0, 1)
		t.RespTab = clampInt(snap.RespTab, 0, 4)
		if snap.ReqCustom != nil {
			t.reqCustom = true
			t.FollowRedirects = snap.ReqCustom.FollowRedirects
			t.VerifyTLS = snap.ReqCustom.VerifyTLS
			t.TimeoutSec = snap.ReqCustom.TimeoutSec
			t.Proxy = snap.ReqCustom.Proxy
		}
		if tree := a.ws.FindRequest(snap.Req.ID); tree != nil {
			// 草稿与树内版本比较：已保存快照按同一套归一化规则（如 BodyLang 默认 JSON）
			// 从树数据生成，草稿有改动时仍保留未保存圆点，未改动的不误标脏。
			t.savedJSON = snapshotOf(newTab(tree).modelRequest())
			// 关键：标签的 Req 必须指向集合树里的同一节点。
			// 否则保存当前标签时 writeBack 只写进 tabs.json 的快照副本，集合树与磁盘不会更新。
			t.Req = tree
		} else {
			// 临时标签（重放）：没有已保存版本，始终视为未保存。
			t.savedJSON = ""
		}
		tabs = append(tabs, t)
	}
	if len(tabs) == 0 {
		return false
	}
	a.cancelTabs(a.tabs)
	a.tabs = tabs
	a.active = clampInt(f.Active, 0, len(tabs)-1)
	a.tabsSavedJSON = a.tabsSnapshotJSON()
	return true
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// writeFileAtomic 先写临时文件再 rename，避免中途崩溃留下半个 JSON。
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
