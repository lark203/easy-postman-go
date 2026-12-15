package view

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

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
		panel.Width(600).Height(430).Background(t.Surface).Radius(10).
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
						ui.Text(c, "把本地工作区绑定到一个 Git 仓库并推送当前数据；远端已有工作区数据时请改用克隆。").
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

func (a *App) syncGitWorkspace(w workspaces.Workspace) {
	if a.wsreg == nil || w.Type != workspaces.TypeGit {
		return
	}
	if a.gitBusy {
		return
	}
	a.gitBusy = true
	defer func() { a.gitBusy = false }()

	if a.ws != nil && a.ws.Dir == w.Path {
		if err := a.saveWorkspaceForGit(); err != nil {
			a.setWorkspaceGitMsg(w.ID, "保存失败："+err.Error(), true)
			return
		}
	}
	a.setWorkspaceGitMsg(w.ID, "正在同步远程仓库…", false)
	result, updated, err := a.wsreg.SyncGit(w.ID, "Sync EasyPostman workspace "+time.Now().Format("2006-01-02 15:04:05"))
	if err != nil {
		a.setWorkspaceGitMsg(w.ID, "同步失败："+err.Error(), true)
		return
	}
	if a.ws != nil && a.ws.Dir == updated.Path {
		ws, openErr := workspace.Open(updated.Path)
		if openErr != nil {
			a.setWorkspaceGitMsg(w.ID, "同步完成，但重新加载失败："+openErr.Error(), true)
			return
		}
		a.loadWorkspace(ws)
	}
	msg := "同步完成"
	if result.Committed {
		msg += " · 已提交 " + result.Commit
	}
	if result.Branch != "" {
		msg += " · 分支 " + result.Branch
	}
	a.setWorkspaceGitMsg(updated.ID, msg, false)
	a.aboutMsg = "Git 同步完成：" + updated.Name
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
	if err := a.Save(); err != nil {
		return err
	}
	a.flushTabs()
	a.saveSettings()
	return nil
}
