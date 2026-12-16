package view

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/workspace"
	"easy-postman-go/internal/workspaces"
)

// workspacesPage：本地工作区管理（列表 + 基本信息），交互与环境菜单一致（无搜索框）。
func (a *App) workspacesPage(c *ui.Context) {
	if a.wsreg == nil {
		// 单工作区模式（-workspace 启动）：只展示当前工作区信息。
		a.workspaceDetail(c)
		return
	}
	ui.Split(c, &a.sideW, func() { a.workspaceList(c) }, func() { a.workspaceDetail(c) }).
		SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 260}).Fill().MinHeight(0)
}

// workspaceList：工作区列表，标题行最右是加号新建；右键重命名 / 删除，悬停或选中显示快捷删除。
func (a *App) workspaceList(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Height(headerRowH).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "工作区").FontSize(12).Bold()
			ui.Spacer(c)
			if iconButton(c, iconPlus, "新建工作区").Clicked() {
				a.newWorkspace()
			}
			if iconButton(c, iconGit, "新建 Git 工作区").Clicked() {
				a.openGitCloneDialog()
			}
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(4).Children(func() {
			if a.wsreg == nil {
				return
			}
			cur := a.wsreg.Current()
			for _, w := range a.wsreg.List() {
				w := w
				isCurrent := w.ID == cur.ID
				row := ui.Row(c).Height(26).Padding(4, 8).Radius(4).AlignItems(ui.Center).Gap(6).
					Label("工作区:" + w.Name)
				if w.ID == a.wsSel {
					row.Background(t.SurfacePressed)
				}

				// 右键「重命名」进入行内编辑（默认工作区不可重命名）。
				if a.wsRenameID == w.ID {
					var input ui.Element
					row.Children(func() {
						input = ui.TextInput(c, &a.wsRenameText).Label("工作区重命名输入").
							FontSize(12).Grow(1).AutoFocus()
					})
					if input.Focused() {
						a.wsRenameSeen = true
					}
					if input.Submitted() || (a.wsRenameSeen && !input.FocusWithin()) {
						a.CommitWSRename()
					}
					continue
				}

				hovered := row.Hovered()
				quickDel := false
				row.Children(func() {
					if w.Type == workspaces.TypeGit {
						ui.Icon(c, iconGit).Size(13, 13).TextColor(t.Accent)
					} else {
						ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
					}
					ui.Text(c, w.Name).FontSize(12)
					if w.Type == workspaces.TypeGit {
						ui.Badge(c, "Git").FontSize(9)
					}
					if isCurrent {
						ui.Badge(c, "当前").FontSize(9)
					}
					ui.Spacer(c)
					if (hovered || w.ID == a.wsSel) && !workspaces.IsDefault(w) {
						if tinyIconButton(c, iconTrash, "删除工作区").Clicked() {
							quickDel = true
						}
					}
				})
				row.ContextMenu(func(m *ui.Menu) {
					if m.Item("重命名").Disabled(workspaces.IsDefault(w)).Chosen() {
						a.StartWSRename(w)
					}
					m.Separator()
					if m.Item("删除").Disabled(workspaces.IsDefault(w)).Chosen() {
						a.RequestDeleteWS(w)
					}
				})
				switch {
				case quickDel:
					a.RequestDeleteWS(w)
				case row.Clicked():
					a.wsSel = w.ID
				}
			}
		})
	})
}

// workspaceDetail：右侧基本信息、Git 同步入口与切换按钮。
func (a *App) workspaceDetail(c *ui.Context) {
	t := c.Theme()
	w, ok := a.selectedWorkspace()
	if !ok {
		ui.Text(c, "还没有工作区").FontSize(12).TextColor(t.TextMuted).Padding(12)
		return
	}
	curID := ""
	if a.wsreg != nil {
		curID = a.wsreg.Current().ID
	} else if a.ws != nil {
		curID = w.ID
	}
	isCurrent := w.ID == curID
	isGit := w.Type == workspaces.TypeGit

	ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(14).Children(func() {
		ui.Column(c).Gap(14).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				icon := iconFolder
				if isGit {
					icon = iconGit
				}
				ui.Column(c).Width(30).Height(30).Center().Radius(8).
					Background(ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, 0.12)).
					Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(t.Accent) })
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, w.Name).FontSize(14).Bold().SingleLine()
					ui.Text(c, workspaceTypeLabel(w)).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Spacer(c)
				if isCurrent {
					ui.Badge(c, "当前工作区").FontSize(9)
				}
			})

			workspaceCard(c, "基本信息", func() {
				for _, kv := range [][2]string{
					{"名称", w.Name},
					{"类型", workspaceTypeLabel(w)},
					{"路径", w.Path},
					{"描述", w.Description},
					{"创建时间", w.CreatedAt.Format("2006-01-02 15:04:05")},
				} {
					kv := kv
					workspaceField(c, kv[0], kv[1])
				}
			})

			if a.wsreg != nil {
				workspaceCard(c, "Git 远程同步", func() {
					if isGit {
						remote := w.Remote
						if remote == "" {
							remote = "未设置"
						}
						branch := w.Branch
						if branch == "" {
							branch = "未设置"
						}
						lastSync := "尚未同步"
						if !w.LastSync.IsZero() {
							lastSync = w.LastSync.Local().Format("2006-01-02 15:04:05")
						}
						workspaceField(c, "远程仓库", remote)
						workspaceField(c, "分支", branch)
						workspaceField(c, "最近同步", lastSync)
						if a.wsGitID == w.ID && a.wsGitMsg != "" {
							color := t.Accent
							if a.wsGitErr {
								color = t.Danger
							}
							ui.Text(c, a.wsGitMsg).FontSize(11).TextColor(color)
						}
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if a.gitBusy && a.wsGitID == w.ID {
								ui.Spinner(c).Size(13, 13).Label("正在同步 Git 工作区")
							}
							if ui.PrimaryButton(c, "立即同步").FontSize(11).Disabled(a.gitBusy).Clicked() {
								a.syncGitWorkspace(w)
							}
							ui.Text(c, "先拉取远程 → 合并本机改动 → 提交并推送").FontSize(10).TextColor(t.TextMuted)
						})
						ui.Text(c, "同步 collections.json 与 environments.json；.easypostman/ 内的 Cookie、历史、设置与标签页只留在本机，不会提交到仓库。").
							FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, "安全提示：collections.json / environments.json 可能包含 Authorization、API Key、Token 等敏感信息，请确认远程仓库为私有或先脱敏。").
							FontSize(10).TextColor(t.Warning)
					} else {
						ui.Text(c, "把当前本地工作区绑定到 GitHub、Gitee 或其它 Git 仓库，即可在其它设备克隆并同步集合与环境。").
							FontSize(11).TextColor(t.TextMuted)
						if ui.Button(c, "关联到 Git 远程仓库").FontSize(11).Clicked() {
							a.openGitLinkDialog(w)
						}
						ui.Text(c, "可推送到空仓库或远端尚未存在的新分支；远端已有工作区数据时，请点列表右上角的 Git 图标克隆远程工作区。").
							FontSize(10).TextColor(t.TextMuted)
					}
				})
			}

			if !isCurrent {
				if ui.PrimaryButton(c, "切换到此工作区").FontSize(11).Clicked() {
					a.switchWorkspace(w)
				}
				ui.Text(c, "切换后集合、环境、全局变量、历史、Cookie、设置与打开的标签都会随工作区切换。").
					FontSize(10).TextColor(t.TextMuted)
			}
		})
	})
}

// workspaceCard 是工作区详情里的统一分组卡片。
func workspaceCard(c *ui.Context, title string, build func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(8).Padding(12).Background(t.Surface).
		BorderWidth(1).BorderColor(t.Border).Radius(8).Children(func() {
		ui.Text(c, title).FontSize(12).Bold().TextColor(t.Text)
		build()
	})
}

func workspaceField(c *ui.Context, label, value string) {
	t := c.Theme()
	if value == "" {
		value = "—"
	}
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(12).SingleLine().Tooltip(value)
	})
}

func workspaceTypeLabel(w workspaces.Workspace) string {
	if w.Type == workspaces.TypeGit {
		if p := gitProviderLabel(w.Remote); p != "" {
			return "Git 远程工作区 · " + p
		}
		return "Git 远程工作区"
	}
	return "本地工作区"
}

func gitProviderLabel(remote string) string {
	lower := strings.ToLower(remote)
	switch {
	case strings.Contains(lower, "github.com"):
		return "GitHub"
	case strings.Contains(lower, "gitee.com"):
		return "Gitee"
	case strings.Contains(lower, "gitlab.com"):
		return "GitLab"
	case strings.TrimSpace(remote) != "":
		return "其它 Git"
	default:
		return ""
	}
}

// selectedWorkspace 返回详情面板要展示的工作区：优先 wsSel，找不到用当前工作区。
func (a *App) selectedWorkspace() (workspaces.Workspace, bool) {
	if a.wsreg == nil {
		if a.ws == nil {
			return workspaces.Workspace{}, false
		}
		return workspaces.Workspace{
			ID: "local", Name: workspaceBaseName(a.ws.Dir), Path: a.ws.Dir,
			Type: workspaces.TypeLocal, Description: "单工作区模式（-workspace）",
		}, true
	}
	if w, ok := a.wsreg.Get(a.wsSel); ok {
		return w, true
	}
	return a.wsreg.Current(), true
}

// workspaceBaseName 取路径最后一段作为单工作区模式下的展示名。
func workspaceBaseName(dir string) string {
	if dir == "" {
		return "本地工作区"
	}
	dir = strings.TrimRight(dir, `/\`)
	if i := strings.LastIndexAny(dir, `/\`); i >= 0 && i+1 < len(dir) {
		return dir[i+1:]
	}
	return dir
}

// newWorkspace 新建本地工作区（新目录 + 注册表）并选中它；不自动切换。
func (a *App) newWorkspace() {
	if a.wsreg == nil {
		return
	}
	w, err := a.wsreg.Create("新工作区")
	if err != nil {
		a.aboutMsg = "新建工作区失败：" + err.Error()
		return
	}
	a.wsSel = w.ID
	a.aboutMsg = "已新建工作区「" + w.Name + "」"
}

// StartWSRename 让工作区行进入重命名态（默认工作区不可重命名）。
func (a *App) StartWSRename(w workspaces.Workspace) {
	if workspaces.IsDefault(w) {
		a.aboutMsg = workspaces.ErrDefaultProtected.Error()
		return
	}
	a.wsRenameID = w.ID
	a.wsRenameText = w.Name
	a.wsRenameSeen = false
}

// CancelWSRename 退出工作区重命名态。
func (a *App) CancelWSRename() {
	a.wsRenameID, a.wsRenameText, a.wsRenameSeen = "", "", false
}

// CommitWSRename 提交工作区重命名并写盘。
func (a *App) CommitWSRename() {
	id := a.wsRenameID
	name := strings.TrimSpace(a.wsRenameText)
	a.CancelWSRename()
	if a.wsreg == nil || id == "" || name == "" {
		return
	}
	if w, ok := a.wsreg.Get(id); ok && w.Name == name {
		return
	}
	if err := a.wsreg.Rename(id, name); err != nil {
		a.aboutMsg = "重命名失败：" + err.Error()
		return
	}
	a.aboutMsg = "已重命名为「" + name + "」"
}

// RequestDeleteWS 打开工作区删除确认（默认工作区不可删除）。
func (a *App) RequestDeleteWS(w workspaces.Workspace) {
	if workspaces.IsDefault(w) {
		a.aboutMsg = workspaces.ErrDefaultProtected.Error()
		return
	}
	a.pendingWS = &w
	a.confirmOpen = true
}

// deletePendingWS 执行工作区删除；若删的是当前工作区，自动切回默认工作区。
func (a *App) deletePendingWS() {
	w := a.pendingWS
	a.pendingWS = nil
	a.confirmOpen = false
	if w == nil || a.wsreg == nil {
		return
	}
	if workspaces.IsDefault(*w) {
		a.aboutMsg = workspaces.ErrDefaultProtected.Error()
		return
	}
	wasCurrent := a.wsreg.Current().ID == w.ID
	if wasCurrent {
		a.flushTabs()
	}
	if err := a.wsreg.Delete(w.ID); err != nil {
		a.aboutMsg = "删除工作区失败：" + err.Error()
		return
	}
	if a.wsSel == w.ID {
		a.wsSel = a.wsreg.Current().ID
	}
	if wasCurrent {
		if def, err := a.wsreg.EnsureDefault(); err == nil {
			a.switchWorkspace(def)
		}
	}
	a.aboutMsg = "已删除工作区「" + w.Name + "」"
}

// switchWorkspace 切换当前工作区：先落盘当前标签，再按新工作区重载
// 集合 / 环境 / 全局变量 / 历史 / Cookie / 设置 / 标签（工作区、环境、变量联动）。
func (a *App) switchWorkspace(w workspaces.Workspace) {
	if a.wsreg != nil {
		if cur := a.wsreg.Current(); cur.ID == w.ID && a.ws != nil && a.ws.Dir == w.Path {
			a.wsSel = w.ID
			return
		}
		if err := a.wsreg.SetCurrent(w.ID); err != nil {
			a.aboutMsg = "切换工作区失败：" + err.Error()
			return
		}
	}
	// 当前工作区的标签快照先写盘，避免切换时丢掉未保存草稿。
	a.flushTabs()
	ws, err := workspace.Open(w.Path)
	if err != nil {
		a.aboutMsg = "打开工作区失败：" + err.Error()
		return
	}
	a.loadWorkspace(ws)
	a.wsSel = w.ID
	// 主题按工作区隔离：新工作区没有设置过主题时默认亮色，不沿用上一个工作区的主题。
	if !a.themeSaved {
		a.darkMode = false
	}
	if a.win != nil {
		if a.darkMode {
			mygo.Theme.SetSource(mygo.ThemeDark)
		} else {
			mygo.Theme.SetSource(mygo.ThemeLight)
		}
		a.darkMode = mygo.Theme.IsDark()
	}
	a.aboutMsg = "已切换到工作区「" + w.Name + "」"
}

// switchWorkspaceByName 供标题栏下拉按工作区名称快速切换。
func (a *App) switchWorkspaceByName(name string) {
	if a.wsreg == nil {
		return
	}
	if cur := a.wsreg.Current(); cur.Name == name {
		return
	}
	for _, w := range a.wsreg.List() {
		if w.Name == name {
			a.switchWorkspace(w)
			return
		}
	}
}
