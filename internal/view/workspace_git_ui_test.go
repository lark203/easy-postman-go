package view

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/gitx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
	"easy-postman-go/internal/workspaces"
)

func setTestGitIdentity(t *testing.T) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	body := "[user]\n\tname = EasyPostman Test\n\temail = test@example.com\n"
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
}

func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func TestGitConflictHint(t *testing.T) {
	if got := gitConflictHint(errors.New("CONFLICT (content): Merge conflict in collections.json")); got == "" {
		t.Error("应识别 git 合并冲突并给出提示")
	}
	if got := gitConflictHint(errors.New("network is unreachable")); got != "" {
		t.Errorf("非冲突错误不应追加冲突提示: %q", got)
	}
}

func waitGitIdle(t *testing.T, app *App) {
	t.Helper()
	done := app.gitOpDone
	if done == nil {
		t.Fatal("没有进行中的 Git 操作")
	}
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("等待 Git 异步操作超时")
	}
}

func TestGitWorkspaceDialogsRender(t *testing.T) {
	app, _, _, w2 := workspaceApp(t)
	app.page = PageWorkspaces
	app.wsSel = w2.ID
	localTT := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"Git 远程同步", "关联到 Git 远程仓库"} {
		if !localTT.HasText(want) {
			t.Errorf("本地工作区详情缺少 %q, texts=%q", want, localTT.Texts())
		}
	}

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("新建 Git 工作区"); err != nil {
		t.Fatalf("点击新建 Git 工作区失败: %v", err)
	}
	if !app.gitDialogOpen || app.gitDialogMode != "clone" {
		t.Fatalf("未打开克隆弹窗: open=%v mode=%q", app.gitDialogOpen, app.gitDialogMode)
	}
	tt2 := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{
		"添加 Git 远程工作区", "工作区名称", "远程仓库地址", "GitHub", "Gitee",
		"同步范围", ".easypostman/", "开始克隆",
	} {
		if !tt2.HasText(want) {
			t.Errorf("克隆弹窗缺少 %q, texts=%q", want, tt2.Texts())
		}
	}

	app.closeGitDialog()
	app.openGitLinkDialog(w2)
	if !app.gitDialogOpen || app.gitDialogMode != "link" || app.gitBranch != "main" {
		t.Fatalf("关联弹窗状态错误: open=%v mode=%q branch=%q", app.gitDialogOpen, app.gitDialogMode, app.gitBranch)
	}
	tt3 := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"关联到 Git 远程仓库", "要关联的本地工作区", "关联并推送", "第二工作区"} {
		if !tt3.HasText(want) {
			t.Errorf("关联弹窗缺少 %q, texts=%q", want, tt3.Texts())
		}
	}
}

func TestGitLinkAndSyncFromUI(t *testing.T) {
	setTestGitIdentity(t)
	app, reg, _, w2 := workspaceApp(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "--initial-branch=main", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare remote: %v: %s", err, out)
	}

	app.page = PageWorkspaces
	app.openGitLinkDialog(w2)
	app.gitRemote = remote
	app.gitBranch = "main"
	app.startGitDialogAction()
	if app.gitErr != "" || app.gitDialogOpen {
		t.Fatalf("关联并推送失败: err=%q open=%v", app.gitErr, app.gitDialogOpen)
	}
	updated, ok := reg.Get(w2.ID)
	if !ok || updated.Type != workspaces.TypeGit || updated.Remote != remote || updated.Branch != "main" {
		t.Fatalf("关联后注册表信息错误: %+v", updated)
	}
	if updated.LastSync.IsZero() {
		t.Error("首次推送后应记录最近同步时间")
	}
	if !strings.Contains(app.wsGitMsg, "已关联并推送") {
		t.Errorf("缺少成功提示: %q", app.wsGitMsg)
	}
	has, err := gitx.RemoteBranchHasFile(remote, "main", "collections.json")
	if err != nil || !has {
		t.Fatalf("远端 main 应已包含 collections.json: has=%v err=%v", has, err)
	}

	// 切到该 Git 工作区，修改后再次同步，验证当前工作区的同步按钮路径。
	app.switchWorkspace(updated)
	titleTT := ui.NewTester(app.View, 1000, 640)
	for _, want := range []string{"提交本地改动", "拉取远程更新", "推送本地提交"} {
		if !titleTT.HasText(want) {
			t.Errorf("Git 工作区标题栏缺少 %q, texts=%q", want, titleTT.Texts())
		}
	}
	app.ws.Collections = append(app.ws.Collections, &model.Node{
		Type: "group", ID: "g-new", Name: "同步新增集合",
	})
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}
	app.syncGitWorkspace(updated)
	waitGitIdle(t, app)
	if app.wsGitErr || !strings.Contains(app.wsGitMsg, "同步完成") {
		t.Fatalf("再次同步失败: err=%v msg=%q", app.wsGitErr, app.wsGitMsg)
	}
}

// Git 工作区的标题栏提供提交 / 拉取 / 推送三个无边框图标按钮，操作在后台执行。
func TestGitTitleBarActions(t *testing.T) {
	setTestGitIdentity(t)
	app, reg, _, w2 := workspaceApp(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "--initial-branch=main", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare remote: %v: %s", err, out)
	}
	app.page = PageWorkspaces
	app.openGitLinkDialog(w2)
	app.gitRemote = remote
	app.gitBranch = "main"
	app.startGitDialogAction()
	if app.gitErr != "" {
		t.Fatalf("关联失败: %q", app.gitErr)
	}
	updated, ok := reg.Get(w2.ID)
	if !ok {
		t.Fatal("找不到已关联的 Git 工作区")
	}
	app.switchWorkspace(updated)
	app.ws.Collections = append(app.ws.Collections, &model.Node{
		Type: "group", ID: "g-title-commit", Name: "标题栏提交测试",
	})
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("提交本地改动"); err != nil {
		t.Fatalf("点击提交失败: %v", err)
	}
	waitGitIdle(t, app)
	if app.wsGitErr || !strings.Contains(app.wsGitMsg, "已提交") {
		t.Fatalf("标题栏提交失败: err=%v msg=%q", app.wsGitErr, app.wsGitMsg)
	}
	if st, err := gitx.StatusOf(updated.Path); err != nil || !st.Clean {
		t.Errorf("提交后仓库应干净: %+v, %v", st, err)
	}

	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("推送本地提交"); err != nil {
		t.Fatalf("点击推送失败: %v", err)
	}
	waitGitIdle(t, app)
	if app.wsGitErr || !strings.Contains(app.wsGitMsg, "已推送") {
		t.Fatalf("标题栏推送失败: err=%v msg=%q", app.wsGitErr, app.wsGitMsg)
	}

	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("拉取远程更新"); err != nil {
		t.Fatalf("点击拉取失败: %v", err)
	}
	waitGitIdle(t, app)
	if app.wsGitErr || !strings.Contains(app.wsGitMsg, "已拉取") {
		t.Fatalf("标题栏拉取失败: err=%v msg=%q", app.wsGitErr, app.wsGitMsg)
	}
}

// 同步期间继续编辑当前请求，重新加载工作区时不能丢掉刚写的文档草稿。
func TestGitReloadPreservesTabEditsDuringOperation(t *testing.T) {
	app, _, def, _ := workspaceApp(t)
	tab := app.Cur()
	if tab == nil {
		t.Fatal("前置条件：默认工作区应打开一个请求标签")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	target := workspaces.Workspace{ID: def.ID, Path: def.Path, Type: workspaces.TypeGit}
	app.runGitAsync(target, "正在同步远程仓库…", "同步失败：", true, false, true,
		func() (gitx.SyncResult, error) {
			close(started)
			<-release
			return gitx.SyncResult{Branch: "main", Commit: "abc1234"}, nil
		},
		func(gitx.SyncResult) string { return "同步完成" })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("后台 git 操作未启动")
	}
	tab.Doc = "同步期间编辑的文档"
	close(release)
	waitGitIdle(t, app)
	if app.wsGitErr {
		t.Fatalf("同步失败: %q", app.wsGitMsg)
	}
	got := app.Cur()
	if got == nil || got.Doc != "同步期间编辑的文档" {
		t.Fatalf("重新加载后丢失了同步期间的文档编辑: %+v", got)
	}
}

// 同步期间修改集合结构时，不自动重新加载，以免覆盖本地结构变更。
func TestGitReloadSkipsWhenWorkspaceModelChanged(t *testing.T) {
	app, _, def, _ := workspaceApp(t)
	started := make(chan struct{})
	release := make(chan struct{})
	target := workspaces.Workspace{ID: def.ID, Path: def.Path, Type: workspaces.TypeGit}
	app.runGitAsync(target, "正在同步远程仓库…", "同步失败：", true, false, true,
		func() (gitx.SyncResult, error) {
			close(started)
			<-release
			return gitx.SyncResult{Branch: "main"}, nil
		},
		func(gitx.SyncResult) string { return "同步完成" })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("后台 git 操作未启动")
	}
	app.ws.Collections = append(app.ws.Collections, &model.Node{
		Type: "group", ID: "g-during-sync", Name: "同步期间新增的集合",
	})
	close(release)
	waitGitIdle(t, app)
	if app.wsGitErr {
		t.Fatalf("同步失败: %q", app.wsGitMsg)
	}
	if !strings.Contains(app.wsGitMsg, "未自动重新加载") {
		t.Errorf("应提示未自动重新加载: %q", app.wsGitMsg)
	}
	found := false
	for _, n := range app.ws.Collections {
		if n.ID == "g-during-sync" {
			found = true
			break
		}
	}
	if !found {
		t.Error("同步期间新增的集合被自动重载覆盖了")
	}
}

// 同步拿到远端新提交后，当前打开的工作区和标签页都应立即刷新，不需要重启软件。
func TestGitSyncRefreshesWorkspaceWithoutRestart(t *testing.T) {
	setTestGitIdentity(t)
	app, reg, _, w2 := workspaceApp(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "--initial-branch=main", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare remote: %v: %s", err, out)
	}
	if _, err := reg.LinkGit(w2.ID, remote, "main"); err != nil {
		t.Fatalf("关联 Git 工作区失败: %v", err)
	}
	if _, _, err := reg.SyncGit(w2.ID, "初始同步"); err != nil {
		t.Fatalf("初始同步失败: %v", err)
	}
	updated, _ := reg.Get(w2.ID)
	app.switchWorkspace(updated)
	if app.Cur() == nil || app.Cur().Req == nil || app.Cur().Req.ID != "r-w2" {
		t.Fatal("前置条件：应打开第二工作区的请求")
	}

	// 模拟另一位协作者向远端推送同一个请求的 URL 更新。
	other := filepath.Join(t.TempDir(), "other")
	if err := gitx.Clone(remote, other); err != nil {
		t.Fatal(err)
	}
	otherWS, err := workspace.Open(other)
	if err != nil {
		t.Fatal(err)
	}
	otherReq := otherWS.FindRequest("r-w2")
	if otherReq == nil {
		t.Fatal("远端克隆缺少演示请求")
	}
	otherReq.URL = "https://remote.example/updated"
	if err := otherWS.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.CommitWorkspace(other, "远端更新请求"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.Push(other, "main"); err != nil {
		t.Fatal(err)
	}

	app.syncGitWorkspace(updated)
	waitGitIdle(t, app)
	if app.wsGitErr {
		t.Fatalf("同步失败: %q", app.wsGitMsg)
	}
	if req := app.ws.FindRequest("r-w2"); req == nil || req.URL != "https://remote.example/updated" {
		t.Fatalf("同步后工作区请求未刷新: %+v", req)
	}
	if cur := app.Cur(); cur == nil || cur.URL != "https://remote.example/updated" {
		t.Fatalf("同步后当前标签未刷新: %+v", cur)
	}
}

func TestGitCloneFromUI(t *testing.T) {
	setTestGitIdentity(t)
	app, reg, _, _ := workspaceApp(t)

	seed := t.TempDir()
	if err := os.WriteFile(filepath.Join(seed, "collections.json"), []byte("[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, seed, "init")
	runGitTest(t, seed, "add", "collections.json")
	runGitTest(t, seed, "commit", "-m", "seed workspace")

	app.page = PageWorkspaces
	app.openGitCloneDialog()
	app.gitName = "克隆工作区"
	app.gitRemote = seed
	app.startGitDialogAction()
	if app.gitErr != "" || app.gitDialogOpen {
		t.Fatalf("克隆失败: err=%q open=%v", app.gitErr, app.gitDialogOpen)
	}
	list := reg.List()
	if len(list) != 3 {
		t.Fatalf("克隆后工作区数 = %d, 期望 3", len(list))
	}
	w, ok := reg.Get(app.wsSel)
	if !ok || w.Type != workspaces.TypeGit || w.Name != "克隆工作区" || w.Remote != seed || w.Branch == "" {
		t.Fatalf("克隆工作区信息错误: %+v", w)
	}
	if !strings.Contains(app.wsGitMsg, "已克隆 Git 工作区") {
		t.Errorf("缺少克隆成功提示: %q", app.wsGitMsg)
	}
	if _, err := os.Stat(filepath.Join(w.Path, "collections.json")); err != nil {
		t.Errorf("克隆目录缺少 collections.json: %v", err)
	}
	tt := ui.NewTester(app.View, 1000, 640)
	if !tt.HasText(w.Name) {
		t.Errorf("克隆后的工作区应出现在列表中")
	}
}
