package view

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/gitx"
	"easy-postman-go/internal/model"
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
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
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
	app.ws.Collections = append(app.ws.Collections, &model.Node{
		Type: "group", ID: "g-new", Name: "同步新增集合",
	})
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}
	app.syncGitWorkspace(updated)
	if app.wsGitErr || !strings.Contains(app.wsGitMsg, "同步完成") {
		t.Fatalf("再次同步失败: err=%v msg=%q", app.wsGitErr, app.wsGitMsg)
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
