package view

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/gitx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
	"easy-postman-go/internal/workspaces"
)

func (a *App) openGitCloneDialog() {
	if a.wsreg == nil {
		a.aboutMsg = "当前为单工作区模式，无法新建 Git 工作区"
		return
	}
	a.gitDialogOpen = true
	a.gitDialogMode = "clone"
	a.gitName = ""
	a.gitRemote = ""
	a.gitBranch = ""
	a.gitErr = ""
	a.gitLinkID = ""
}

func (a *App) openGitLinkDialog(w workspaces.Workspace) {
	if a.wsreg == nil {
		a.aboutMsg = "当前为单工作区模式，无法关联 Git 远程仓库"
		return
	}
	if w.Type == workspaces.TypeGit {
		return
	}
	a.gitDialogOpen = true
	a.gitDialogMode = "link"
	a.gitName = w.Name
	a.gitRemote = w.Remote
	a.gitBranch = w.Branch
	if strings.TrimSpace(a.gitBranch) == "" {
		a.gitBranch = "main"
	}
	a.gitErr = ""
	a.gitLinkID = w.ID
}

func (a *App) closeGitDialog() {
	a.gitDialogOpen = false
	a.gitErr = ""
	a.gitDialogMode = ""
	a.gitLinkID = ""
}

func (a *App) gitWorkspaceDialog(c *ui.Context) {
	if !a.gitDialogOpen {
		return
	}
	t := c.Theme()
	cloneMode := a.gitDialogMode != "link"
	title := "添加 Git 远程工作区"
	if !cloneMode {
		title = "关联到 Git 远程仓库"
	}
	ui.DialogBase(c, &a.gitDialogOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(600).Height(460).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(42).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Icon(c, iconGit).Size(16, 16).TextColor(t.Accent)
					ui.Text(c, title).FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭 Git 工作区对话框", 24, 13) {
						a.closeGitDialog()
					}
				})

				ui.Column(c).Grow(1).Padding(16, 18).Gap(12).Children(func() {
					if cloneMode {
						ui.Text(c, "从 GitHub、Gitee 或其它 Git 仓库克隆 EasyPostman 工作区；远程仓库根目录需要已有 collections.json。").
							FontSize(11).TextColor(t.TextMuted)
					} else {
						ui.Text(c, "把本地工作区绑定到一个 Git 仓库；首次同步会先检查 / 拉取远端，再提交并推送当前数据。远端已有工作区数据时请改用克隆。").
							FontSize(11).TextColor(t.TextMuted)
					}

					if cloneMode {
						gitFormRow(c, "工作区名称", func() {
							ui.TextInput(c.Key("git-workspace-name"), &a.gitName).
								Label("Git 工作区名称").FontSize(12).Grow(1).
								Placeholder("留空则使用仓库名")
						})
					} else {
						workspaceCard(c, "要关联的本地工作区", func() {
							ui.Text(c, a.gitName).FontSize(12).Bold().SingleLine()
							if a.wsreg != nil {
								if w, ok := a.wsreg.Get(a.gitLinkID); ok {
									ui.Text(c, w.Path).FontSize(10).TextColor(t.TextMuted).SingleLine().Tooltip(w.Path)
								}
							}
						})
					}

					gitFormRow(c, "远程仓库地址", func() {
						ui.TextInput(c.Key("git-workspace-remote"), &a.gitRemote).
							Label("远程仓库地址").FontSize(12).Grow(1).AutoFocus().
							Placeholder("https://github.com/user/repo.git 或 git@gitee.com:user/repo.git")
					})
					gitFormRow(c, "分支", func() {
						placeholder := "留空自动检测"
						if !cloneMode {
							placeholder = "main"
						}
						ui.TextInput(c.Key("git-workspace-branch"), &a.gitBranch).
							Label("Git 分支").FontSize(12).Width(200).Placeholder(placeholder)
					})

					ui.Column(c).FillWidth().Gap(4).Padding(9, 11).Background(t.Background).
						BorderWidth(1).BorderColor(t.Border).Radius(6).Children(func() {
						ui.Text(c, "同步范围").FontSize(10).Bold().TextColor(t.TextMuted)
						ui.Text(c, "• collections.json 与 environments.json 会随 Git 同步").FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, "• .easypostman/ 内的 Cookie、历史、设置与标签页只留在本机，不会上传").FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, "• 分支请与远端一致（如 main / master）；远端没有该分支时会新建").FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, "• 需要本机已安装 git；私有仓库使用系统 HTTPS 凭据或 SSH Key").FontSize(10).TextColor(t.TextMuted)
						ui.Text(c, "• 安全提示：collections.json / environments.json 可能包含 Authorization、API Key、Token 等敏感信息，请确认远程仓库为私有或先脱敏").FontSize(10).TextColor(t.Warning)
					})
					if a.gitErr != "" {
						ui.Text(c, "操作失败："+a.gitErr).FontSize(11).TextColor(t.Danger)
					}
				})

				ui.Row(c).Height(56).Padding(0, 16).Gap(10).AlignItems(ui.Center).Justify(ui.End).
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
					if a.gitBusy {
						ui.Text(c, "正在处理，请稍候…").FontSize(11).TextColor(t.TextMuted)
						ui.Spacer(c)
					}
					if ui.Button(c, "取消").FontSize(12).Disabled(a.gitBusy).Clicked() {
						a.closeGitDialog()
					}
					action := "开始克隆"
					if !cloneMode {
						action = "关联并推送"
					}
					if ui.PrimaryButton(c, action).FontSize(12).Disabled(a.gitBusy).Clicked() {
						a.startGitDialogAction()
					}
				})
			})
	})
}

func gitFormRow(c *ui.Context, label string, build func()) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).Width(110)
		build()
	})
}

func (a *App) startGitDialogAction() {
	if a.gitBusy || a.wsreg == nil {
		return
	}
	remote := strings.TrimSpace(a.gitRemote)
	if remote == "" {
		a.gitErr = "请填写远程仓库地址"
		return
	}
	a.gitBusy = true
	a.gitErr = ""
	defer func() { a.gitBusy = false }()

	if a.gitDialogMode == "clone" {
		w, err := a.wsreg.CreateGit(strings.TrimSpace(a.gitName), remote, strings.TrimSpace(a.gitBranch))
		if err != nil {
			a.gitErr = err.Error()
			return
		}
		a.gitDialogOpen = false
		a.gitDialogMode = ""
		a.gitErr = ""
		a.wsSel = w.ID
		a.wsGitID = w.ID
		a.wsGitMsg = "已克隆 Git 工作区「" + w.Name + "」，可在右侧切换到它"
		a.wsGitErr = false
		a.aboutMsg = a.wsGitMsg
		return
	}

	w, ok := a.wsreg.Get(a.gitLinkID)
	if !ok {
		a.gitErr = "找不到要关联的本地工作区"
		return
	}
	// 当前打开的工作区先保存，避免把上一次编辑前的内容推上去。
	if a.ws != nil && a.ws.Dir == w.Path {
		if err := a.saveWorkspaceForGit(); err != nil {
			a.gitErr = "保存当前工作区失败：" + err.Error()
			return
		}
	}
	if _, err := a.wsreg.LinkGit(w.ID, remote, strings.TrimSpace(a.gitBranch)); err != nil {
		a.gitErr = err.Error()
		return
	}
	result, updated, err := a.wsreg.SyncGit(w.ID, "Initial sync from EasyPostman "+time.Now().Format("2006-01-02 15:04:05"))
	if err != nil {
		// 关联已经写入注册表，但首次推送失败；保留 Git 类型让用户修复后重试同步。
		a.gitErr = "关联已建立，但首次推送失败：" + err.Error()
		a.wsGitID = w.ID
		a.wsGitMsg = "Git 远程已关联，首次推送失败：" + err.Error()
		a.wsGitErr = true
		return
	}
	a.gitDialogOpen = false
	a.gitDialogMode = ""
	a.gitErr = ""
	a.wsSel = updated.ID
	a.wsGitID = updated.ID
	a.wsGitMsg = "已关联并推送到 Git 远程"
	if result.Committed {
		a.wsGitMsg += " · 提交 " + result.Commit
	}
	a.wsGitErr = false
	a.aboutMsg = a.wsGitMsg
}

func (a *App) currentGitWorkspace() (workspaces.Workspace, bool) {
	if a.wsreg == nil {
		return workspaces.Workspace{}, false
	}
	w, ok := a.wsreg.Get(a.wsreg.Current().ID)
	if !ok || w.Type != workspaces.TypeGit || strings.TrimSpace(w.Remote) == "" {
		return workspaces.Workspace{}, false
	}
	return w, true
}

// gitTitleActions 在标题栏工作区下拉左侧显示 Git 快捷操作：提交、拉取、推送。
func (a *App) gitTitleActions(c *ui.Context) {
	w, ok := a.currentGitWorkspace()
	if !ok {
		return
	}
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		a.gitTitleButton(c, iconCheck, "提交本地改动", func() { a.startGitCommit(w) })
		a.gitTitleButton(c, iconPull, "拉取远程更新", func() { a.startGitPull(w) })
		a.gitTitleButton(c, iconPush, "推送本地提交", func() { a.startGitPush(w) })
		if a.gitBusy {
			ui.Spinner(c).Size(14, 14).Label("Git 操作进行中")
		}
	})
}

func (a *App) gitTitleButton(c *ui.Context, ic *ui.SVG, label string, action func()) {
	t := c.Theme()
	btn := ui.Row(c).Label(label).Tooltip(label).Width(24).Height(24).Center().Radius(4)
	if !a.gitBusy && btn.Hovered() {
		btn.Background(selectionTint(t))
	}
	iconColor := t.TextMuted
	if a.gitBusy {
		iconColor = t.Border
	}
	btn.Children(func() {
		ui.Icon(c, ic).Size(14, 14).TextColor(iconColor)
	})
	if !a.gitBusy && btn.Clicked() {
		action()
	}
}

func (a *App) startGitCommit(w workspaces.Workspace) {
	a.runGitAsync(w, "正在提交本地改动…", "提交失败：", false, false, false,
		func() (gitx.SyncResult, error) {
			return gitx.CommitWorkspace(w.Path, "Save EasyPostman workspace "+time.Now().Format("2006-01-02 15:04:05"))
		},
		func(res gitx.SyncResult) string {
			if res.Committed {
				return "已提交 · " + res.Commit
			}
			return "没有需要提交的改动"
		})
}

func (a *App) startGitPull(w workspaces.Workspace) {
	a.runGitAsync(w, "正在拉取远程更新…", "拉取失败：", true, true, true,
		func() (gitx.SyncResult, error) {
			return gitx.Pull(w.Path, w.Branch)
		},
		func(res gitx.SyncResult) string {
			if res.Commit != "" {
				return "已拉取远程更新 · " + res.Commit
			}
			return "已拉取远程更新"
		})
}

func (a *App) startGitPush(w workspaces.Workspace) {
	a.runGitAsync(w, "正在推送本地提交…", "推送失败：", false, true, false,
		func() (gitx.SyncResult, error) {
			return gitx.Push(w.Path, w.Branch)
		},
		func(res gitx.SyncResult) string {
			if res.Commit != "" {
				return "已推送 · " + res.Commit
			}
			return "已推送"
		})
}

func (a *App) syncGitWorkspace(w workspaces.Workspace) {
	if a.wsreg == nil || w.Type != workspaces.TypeGit {
		return
	}
	a.runGitAsync(w, "正在同步远程仓库…", "同步失败：", true, true, true,
		func() (gitx.SyncResult, error) {
			return gitx.Sync(w.Path, w.Branch, "Sync EasyPostman workspace "+time.Now().Format("2006-01-02 15:04:05"))
		},
		func(res gitx.SyncResult) string {
			msg := "同步完成"
			if res.Committed {
				msg += " · 已提交 " + res.Commit
			}
			if res.Branch != "" {
				msg += " · 分支 " + res.Branch
			}
			return msg
		})
}

// runGitAsync 在后台执行 git 命令，完成后回到 UI 线程写回结果。git 运行期间只访问
// 文件系统与 git 仓库，不触碰 Registry；Registry 的 LastSync 更新放在 UI 回调里，
// 避免与界面读取发生竞态。
func (a *App) runGitAsync(w workspaces.Workspace, busyMsg, failPrefix string, reload, updateRegistry, conflictHint bool, fn func() (gitx.SyncResult, error), success func(gitx.SyncResult) string) {
	if a.gitBusy {
		a.aboutMsg = "已有 Git 操作正在进行，请稍候"
		return
	}
	modelBefore := ""
	var tabSnapshotsBefore map[string]string
	if a.ws != nil && a.ws.Dir == w.Path {
		if err := a.saveWorkspaceForGit(); err != nil {
			a.setWorkspaceGitMsg(w.ID, "保存失败："+err.Error(), true)
			return
		}
		modelBefore = gitWorkspaceModelJSON(a.ws)
		tabSnapshotsBefore = a.tabContentSnapshots()
	} else if ws, err := workspace.Open(w.Path); err == nil {
		modelBefore = gitWorkspaceModelJSON(ws)
	}
	a.gitBusy = true
	done := make(chan struct{})
	a.gitOpDone = done
	a.setWorkspaceGitMsg(w.ID, busyMsg, false)
	a.aboutMsg = busyMsg

	go func() {
		res, err := fn()
		a.uiUpdate(func() {
			defer func() {
				a.gitBusy = false
				close(done)
			}()
			if err != nil {
				msg := failPrefix + err.Error()
				if conflictHint {
					if hint := gitConflictHint(err); hint != "" {
						msg += "（" + hint + "）"
					}
				}
				a.setWorkspaceGitMsg(w.ID, msg, true)
				return
			}
			target := w
			if updateRegistry && a.wsreg != nil {
				updated, regErr := a.wsreg.MarkGitSynced(w.ID, res.Branch)
				if regErr != nil {
					a.setWorkspaceGitMsg(w.ID, "更新工作区状态失败："+regErr.Error(), true)
					return
				}
				target = updated
			}
			if reload && a.ws != nil && a.ws.Dir == target.Path {
				// 标签页里的未落盘编辑保存在 tabs.json，先落盘再重新加载才能恢复；
				// 集合 / 环境模型如果在同步期间被改动，则保留当前内存内容，不自动刷新，
				// 避免用旧快照覆盖用户刚做的结构编辑。
				a.flushTabs()
				if modelBefore == "" || gitWorkspaceModelJSON(a.ws) != modelBefore {
					msg := success(res) + "；同步期间检测到本地工作区改动，已保留当前编辑，未自动重新加载"
					a.setWorkspaceGitMsg(w.ID, msg, false)
					a.aboutMsg = msg
					return
				}
				changedTabs := map[string]bool{}
				if tabSnapshotsBefore != nil {
					now := a.tabContentSnapshots()
					for id, before := range tabSnapshotsBefore {
						if now[id] != before {
							changedTabs[id] = true
						}
					}
					for id := range now {
						if _, existed := tabSnapshotsBefore[id]; !existed {
							changedTabs[id] = true
						}
					}
				}
				ws, openErr := workspace.Open(target.Path)
				if openErr != nil {
					a.setWorkspaceGitMsg(w.ID, "操作完成，但重新加载工作区失败："+openErr.Error(), true)
					return
				}
				a.loadWorkspace(ws)
				if tabSnapshotsBefore != nil {
					// 同步期间没有编辑过的标签刷新为合并后的远端数据；编辑过的标签保留草稿。
					for _, t := range a.tabs {
						if t == nil || t.Req == nil || changedTabs[t.Req.ID] {
							continue
						}
						if tree := a.ws.FindRequest(t.Req.ID); tree != nil {
							t.refreshRequestFields(tree)
						}
					}
					a.flushTabs()
				}
			}
			msg := success(res)
			a.setWorkspaceGitMsg(w.ID, msg, false)
			a.aboutMsg = msg
		})
	}()
}

func gitWorkspaceModelJSON(ws *workspace.Workspace) string {
	if ws == nil {
		return ""
	}
	buf, err := json.Marshal(struct {
		Collections  []*model.Node       `json:"collections"`
		Environments []model.Environment `json:"environments"`
	}{
		Collections:  ws.Collections,
		Environments: ws.Environments,
	})
	if err != nil {
		return ""
	}
	return string(buf)
}

func gitConflictHint(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "conflict") || strings.Contains(msg, "could not apply") || strings.Contains(msg, "merge conflict") {
		return "检测到合并冲突：请在命令行 git 中解决冲突，再继续提交或推送"
	}
	return ""
}

func (a *App) setWorkspaceGitMsg(id, msg string, isErr bool) {
	a.wsGitID = id
	a.wsGitMsg = msg
	a.wsGitErr = isErr
	if isErr {
		a.aboutMsg = msg
	}
}

// saveWorkspaceForGit 在 git 同步前落盘当前工作区数据。.easypostman/ 不会被提交，
// 但 collections.json / environments.json 必须是最新的。
func (a *App) saveWorkspaceForGit() error {
	if a.ws == nil {
		return nil
	}
	// 没有用户编辑时不要调用 Save：Save 会把模型里的默认字段规范化写盘，
	// 可能制造出与远端无关的整文件 diff，进而在同步时产生假冲突。
	if a.hasUnsavedChanges() {
		if err := a.Save(); err != nil {
			return err
		}
	}
	a.flushTabs()
	a.saveSettings()
	return nil
}
