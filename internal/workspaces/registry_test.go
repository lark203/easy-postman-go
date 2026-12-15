package workspaces

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-postman-go/internal/gitx"
	"easy-postman-go/internal/workspace"
)

func TestOpenDefaultsToDefaultWorkspace(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	list := r.List()
	if len(list) != 1 || list[0].ID != DefaultID || list[0].Name != DefaultName {
		t.Fatalf("初始应只有默认工作区: %+v", list)
	}
	if r.Current().ID != DefaultID {
		t.Errorf("初始当前应为默认: %+v", r.Current())
	}
	if want := filepath.Join(root, "workspaces", "default"); list[0].Path != want {
		t.Errorf("默认工作区路径 = %q, want %q", list[0].Path, want)
	}
	def, err := r.EnsureDefault()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(def.Path, "collections.json")); err != nil {
		t.Errorf("默认工作区未初始化: %v", err)
	}
}

func TestCreateRenameSwitchDelete(t *testing.T) {
	root := t.TempDir()
	r, _ := Open(root)
	if _, err := r.EnsureDefault(); err != nil {
		t.Fatal(err)
	}

	ws, err := r.Create("项目 A")
	if err != nil {
		t.Fatal(err)
	}
	if ws.ID == DefaultID || ws.Name != "项目 A" || ws.Type != TypeLocal {
		t.Fatalf("新建工作区字段异常: %+v", ws)
	}
	if _, err := os.Stat(filepath.Join(ws.Path, "collections.json")); err != nil {
		t.Errorf("新工作区未初始化: %v", err)
	}

	if err := r.Rename(ws.ID, "项目 B"); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ws.ID); got.Name != "项目 B" {
		t.Errorf("重命名未生效: %+v", got)
	}

	if err := r.SetCurrent(ws.ID); err != nil {
		t.Fatal(err)
	}
	if r.Current().ID != ws.ID {
		t.Errorf("切换未生效: %+v", r.Current())
	}

	if err := r.Delete(ws.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Get(ws.ID); ok {
		t.Error("删除后仍在列表")
	}
	if _, err := os.Stat(ws.Path); !os.IsNotExist(err) {
		t.Errorf("工作区目录未删除: %v", err)
	}
	if r.Current().ID != DefaultID {
		t.Errorf("删除当前后应回退默认: %+v", r.Current())
	}

	// 默认工作区不可删 / 不可改名。
	if err := r.Delete(DefaultID); err != ErrDefaultProtected {
		t.Errorf("默认工作区应不可删除: %v", err)
	}
	if err := r.Rename(DefaultID, "x"); err != ErrDefaultProtected {
		t.Errorf("默认工作区应不可改名: %v", err)
	}
}

func TestRegistryPersists(t *testing.T) {
	root := t.TempDir()
	r, _ := Open(root)
	ws, err := r.Create("持久化")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetCurrent(ws.ID); err != nil {
		t.Fatal(err)
	}

	r2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r2.List()) != 2 || r2.Current().ID != ws.ID || r2.List()[1].Name != "持久化" {
		t.Fatalf("注册表未持久化: %+v", r2.List())
	}
}

func TestMigrateDefaultCopiesLegacyOnce(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "legacy")
	if err := os.MkdirAll(filepath.Join(legacy, ".easypostman"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(legacy, "collections.json"), []byte(`[{"type":"group","id":"g","name":"旧集合"}]`), 0o644)
	_ = os.WriteFile(filepath.Join(legacy, "environments.json"), []byte(`[]`), 0o644)
	_ = os.WriteFile(filepath.Join(legacy, ".easypostman", "history.json"), []byte(`{"entries":[]}`), 0o644)

	dst := filepath.Join(base, "root", "workspaces", "default")
	migrated, err := MigrateDefault(dst, legacy)
	if err != nil || !migrated {
		t.Fatalf("迁移失败: migrated=%v err=%v", migrated, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "collections.json")); err != nil {
		t.Errorf("collections 未复制: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".easypostman", "history.json")); err != nil {
		t.Errorf("运行时目录未复制: %v", err)
	}

	// 第二次：新目录已有数据 → 不再迁移（一次性），旧目录后改不影响新目录。
	_ = os.WriteFile(filepath.Join(legacy, "collections.json"), []byte(`[{"type":"group","id":"g2","name":"新改"}]`), 0o644)
	migrated2, err := MigrateDefault(dst, legacy)
	if err != nil || migrated2 {
		t.Fatalf("不应重复迁移: migrated=%v err=%v", migrated2, err)
	}
	buf, _ := os.ReadFile(filepath.Join(dst, "collections.json"))
	if !strings.Contains(string(buf), "旧集合") {
		t.Errorf("新目录内容被覆盖: %s", buf)
	}
}

// setupGitConfig 把 git 全局配置指向临时文件，不依赖或改动用户真实全局配置。
func setupGitConfig(t *testing.T) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	const content = `[user]
	name = EasyPostman Test
	email = test@example.com
[init]
	defaultBranch = main
[core]
	autocrlf = false
[commit]
	gpgsign = false
`
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
}

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf)
}

func newBareRemote(t *testing.T) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	cmd := exec.Command("git", "init", "--bare", "--initial-branch=main", bare)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare 失败: %v\n%s", err, out)
	}
	return bare
}

// newSeededRemote 创建在 main 上包含 files 的本地裸仓库，作为不依赖网络的远端。
func newSeededRemote(t *testing.T, files map[string]string) string {
	t.Helper()
	bare := newBareRemote(t)
	seed := filepath.Join(t.TempDir(), "seed")
	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	gitTest(t, seed, "init", "--initial-branch=main")
	for name, content := range files {
		writeTestFile(t, filepath.Join(seed, filepath.FromSlash(name)), content)
	}
	gitTest(t, seed, "add", "-A")
	gitTest(t, seed, "commit", "-m", "seed")
	gitTest(t, seed, "remote", "add", "origin", bare)
	gitTest(t, seed, "push", "-u", "origin", "main")
	return bare
}

func workspaceDirCount(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "workspaces"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			n++
		}
	}
	return n
}

func readLocalExclude(t *testing.T, dir string) string {
	t.Helper()
	p := strings.TrimSpace(gitTest(t, dir, "rev-parse", "--git-path", "info/exclude"))
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return readTestFile(t, p)
}

func TestGitNameFromRemote(t *testing.T) {
	cases := []struct {
		remote string
		want   string
	}{
		{"https://github.com/org/my-repo.git", "my-repo"},
		{"https://github.com/org/my-repo/", "my-repo"},
		{"git@github.com:org/my-repo.git", "my-repo"},
		{"git@github.com:my-repo.git", "my-repo"},
		{"ssh://git@host:2222/org/demo.git", "demo"},
		{`D:\repos\demo.git`, "demo"},
		{`C:\repos\demo`, "demo"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := gitNameFromRemote(tc.remote); got != tc.want {
			t.Errorf("gitNameFromRemote(%q) = %q, 期望 %q", tc.remote, got, tc.want)
		}
	}
}

func TestNormalizePreservesGitFields(t *testing.T) {
	root := t.TempDir()
	synced := time.Now().Truncate(time.Second)
	f := file{Current: DefaultID, Items: []Workspace{{
		ID: DefaultID, Name: "旧名", Description: "旧描述", Type: TypeGit, Path: "old/path",
		Remote: "https://example.com/a.git", Branch: "dev", LastSync: synced,
	}}}
	buf, err := json.MarshalIndent(f, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), buf, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w, ok := r.Get(DefaultID)
	if !ok {
		t.Fatal("缺少默认工作区")
	}
	if w.Type != TypeGit || w.Remote != "https://example.com/a.git" || w.Branch != "dev" || !w.LastSync.Equal(synced) {
		t.Errorf("默认工作区的 git 字段被覆盖: %+v", w)
	}
	if w.Name != DefaultName || w.Description != DefaultDesc || w.Path != r.DefaultPath() {
		t.Errorf("默认工作区 Name/Description/Path 未按规则覆盖: %+v", w)
	}
}

func TestCreateGitCloneAndPersist(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{
		"collections.json": "[]\n",
		"README.md":        "# demo\n",
	})
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := r.CreateGit("", remote, "main")
	if err != nil {
		t.Fatalf("CreateGit 失败: %v", err)
	}
	if ws.Type != TypeGit || ws.Remote != remote || ws.Branch != "main" || ws.LastSync.IsZero() {
		t.Errorf("CreateGit 字段异常: %+v", ws)
	}
	if ws.Name != "remote" {
		t.Errorf("名称应从远端推断为 remote: %q", ws.Name)
	}
	if ws.ID == "" || ws.ID == DefaultID {
		t.Errorf("ID 异常: %q", ws.ID)
	}
	if _, err := workspace.Open(ws.Path); err != nil {
		t.Errorf("克隆目录应可被 workspace.Open 打开: %v", err)
	}
	exclude := readLocalExclude(t, ws.Path)
	if !strings.Contains(exclude, ".easypostman/") || !strings.Contains(exclude, "*.tmp") {
		t.Errorf("本地忽略规则未写入 .git/info/exclude:\n%s", exclude)
	}
	// 写盘后重新打开，Git 字段完整保留。
	r2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := r2.Get(ws.ID)
	if !ok {
		t.Fatal("重新打开后找不到 Git 工作区")
	}
	if got.Type != TypeGit || got.Remote != remote || got.Branch != "main" || got.LastSync.IsZero() {
		t.Errorf("Git 工作区未持久化: %+v", got)
	}
	// 再次创建，ID 必须唯一；未指定分支时取当前分支。
	ws2, err := r.CreateGit("第二个", remote, "")
	if err != nil {
		t.Fatalf("第二次 CreateGit 失败: %v", err)
	}
	if ws2.ID == ws.ID {
		t.Errorf("CreateGit ID 重复: %q", ws2.ID)
	}
	if ws2.Branch != "main" {
		t.Errorf("未指定分支时应取当前分支 main: %q", ws2.Branch)
	}
	if n := workspaceDirCount(t, root); n != 2 {
		t.Errorf("应有 2 个工作区目录，实际 %d", n)
	}
}

func TestCreateGitChecksOutRequestedBranch(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{"collections.json": "[]\n", "branch.txt": "main\n"})
	// 在远端再加一个 feature 分支，内容不同。
	seed := filepath.Join(t.TempDir(), "branch-seed")
	if err := gitx.Clone(remote, seed); err != nil {
		t.Fatal(err)
	}
	gitTest(t, seed, "checkout", "-b", "feature")
	writeTestFile(t, filepath.Join(seed, "collections.json"), "[{\"type\":\"group\",\"id\":\"f\",\"name\":\"feature\"}]\n")
	gitTest(t, seed, "add", "-A")
	gitTest(t, seed, "commit", "-m", "feature")
	gitTest(t, seed, "push", "origin", "feature")

	root := t.TempDir()
	r, _ := Open(root)
	ws, err := r.CreateGit("分支工作区", remote, "feature")
	if err != nil {
		t.Fatalf("CreateGit(feature) 失败: %v", err)
	}
	if ws.Branch != "feature" {
		t.Errorf("Branch = %q, 期望 feature", ws.Branch)
	}
	if branch := strings.TrimSpace(gitTest(t, ws.Path, "rev-parse", "--abbrev-ref", "HEAD")); branch != "feature" {
		t.Errorf("本地当前分支 = %q, 期望 feature", branch)
	}
	// 指定分支不存在：失败、清理目录、不注册。
	if _, err := r.CreateGit("坏分支", remote, "no-such-branch"); err == nil {
		t.Fatal("不存在的分支应报错")
	}
	if got := len(r.List()); got != 2 {
		t.Errorf("失败后注册表列表长度 = %d, 期望 2", got)
	}
	if n := workspaceDirCount(t, root); n != 1 {
		t.Errorf("失败后应清理克隆目录，目录数 = %d", n)
	}
}

func TestCreateGitRejectsNonWorkspaceRepos(t *testing.T) {
	setupGitConfig(t)

	t.Run("缺少 collections.json", func(t *testing.T) {
		remote := newSeededRemote(t, map[string]string{"README.md": "# no collections\n"})
		root := t.TempDir()
		r, _ := Open(root)
		_, err := r.CreateGit("x", remote, "main")
		if err == nil || !strings.Contains(err.Error(), "collections.json") {
			t.Fatalf("应提示缺少 collections.json: %v", err)
		}
		if n := workspaceDirCount(t, root); n != 0 {
			t.Errorf("失败后应清理克隆目录，目录数 = %d", n)
		}
		if got := len(r.List()); got != 1 {
			t.Errorf("失败后不应注册，列表长度 = %d", got)
		}
	})

	t.Run("collections.json 无法解析", func(t *testing.T) {
		remote := newSeededRemote(t, map[string]string{"collections.json": "not-json\n"})
		root := t.TempDir()
		r, _ := Open(root)
		_, err := r.CreateGit("x", remote, "main")
		if err == nil || !strings.Contains(err.Error(), "collections.json") {
			t.Fatalf("应提示 collections.json 无法解析: %v", err)
		}
		if n := workspaceDirCount(t, root); n != 0 {
			t.Errorf("失败后应清理克隆目录，目录数 = %d", n)
		}
	})

	t.Run("克隆失败", func(t *testing.T) {
		root := t.TempDir()
		r, _ := Open(root)
		_, err := r.CreateGit("x", filepath.Join(t.TempDir(), "missing.git"), "main")
		if err == nil {
			t.Fatal("克隆不存在的远端应失败")
		}
		if !strings.Contains(err.Error(), "git clone") {
			t.Errorf("错误应带 git 输出: %v", err)
		}
		if n := workspaceDirCount(t, root); n != 0 {
			t.Errorf("失败后应清理克隆目录，目录数 = %d", n)
		}
		if got := len(r.List()); got != 1 {
			t.Errorf("失败后不应注册，列表长度 = %d", got)
		}
	})
}

func TestLinkGitRejectsRemoteBranchWithCollections(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{"collections.json": "[]\n"})
	root := t.TempDir()
	r, _ := Open(root)
	local, err := r.Create("本地")
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.LinkGit(local.ID, remote, "main")
	if err == nil {
		t.Fatal("远端已有包含 collections.json 的分支时应拒绝")
	}
	if !strings.Contains(err.Error(), "已有分支") || !strings.Contains(err.Error(), "collections.json") {
		t.Errorf("错误提示不清晰: %v", err)
	}
	got, _ := r.Get(local.ID)
	if got.Type != TypeLocal || got.Remote != "" || got.Branch != "" {
		t.Errorf("拒绝时不应修改注册表: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(local.Path, ".git")); !os.IsNotExist(err) {
		t.Errorf("拒绝时不应在本地初始化仓库: %v", err)
	}
	// 参数与远端错误。
	if _, err := r.LinkGit(local.ID, "", "main"); err == nil {
		t.Error("remote 为空应报错")
	}
	if _, err := r.LinkGit(local.ID, filepath.Join(t.TempDir(), "nope.git"), "main"); err == nil {
		t.Error("远端不可达应报错")
	}
	if _, err := r.LinkGit("not-exist", remote, "main"); !errors.Is(err, ErrNotFound) {
		t.Errorf("不存在的 ID 应返回 ErrNotFound: %v", err)
	}
	got, _ = r.Get(local.ID)
	if got.Type != TypeLocal || got.Remote != "" {
		t.Errorf("失败后注册表被修改: %+v", got)
	}
}

func TestLinkGitThenSyncGitPushesLocalWorkspace(t *testing.T) {
	setupGitConfig(t)
	remote := newBareRemote(t)
	root := t.TempDir()
	r, _ := Open(root)
	local, err := r.Create("本地工作区")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(local.Path, "collections.json"), "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"本地集合\"}]\n")
	writeTestFile(t, filepath.Join(local.Path, "environments.json"), "[{\"id\":\"e1\",\"name\":\"本地环境\",\"active\":true,\"variableList\":[]}]\n")

	ws, err := r.LinkGit(local.ID, remote, "main")
	if err != nil {
		t.Fatalf("LinkGit 失败: %v", err)
	}
	if ws.Type != TypeGit || ws.Remote != remote || ws.Branch != "main" {
		t.Errorf("LinkGit 字段异常: %+v", ws)
	}
	// 还没有提交的空仓库只能用 symbolic-ref 读分支名。
	if branch := strings.TrimSpace(gitTest(t, ws.Path, "symbolic-ref", "--short", "HEAD")); branch != "main" {
		t.Errorf("本地当前分支 = %q, 期望 main", branch)
	}
	if got := strings.TrimSpace(gitTest(t, ws.Path, "remote", "get-url", "origin")); filepath.Clean(got) != filepath.Clean(remote) {
		t.Errorf("origin = %q, 期望 %q", got, remote)
	}
	exclude := readLocalExclude(t, ws.Path)
	if !strings.Contains(exclude, ".easypostman/") || !strings.Contains(exclude, "*.tmp") {
		t.Errorf("本地忽略规则未写入 .git/info/exclude:\n%s", exclude)
	}
	// 不自动 push：远端 main 仍不存在。
	if ok, err := gitx.RemoteBranchExistsAt(remote, "main"); err != nil || ok {
		t.Fatalf("LinkGit 不应自动 push: exists=%v err=%v", ok, err)
	}
	// 父代理随后调用 SyncGit 完成首次推送。
	res, synced, err := r.SyncGit(ws.ID, "初始提交")
	if err != nil {
		t.Fatalf("SyncGit 失败: %v", err)
	}
	if !res.Committed || res.Branch != "main" || res.Commit == "" {
		t.Errorf("SyncGit 结果异常: %+v", res)
	}
	if synced.Type != TypeGit || synced.Branch != "main" || synced.LastSync.IsZero() {
		t.Errorf("SyncGit 返回的工作区未更新: %+v", synced)
	}
	if ok, err := gitx.RemoteBranchExistsAt(remote, "main"); err != nil || !ok {
		t.Fatalf("SyncGit 后远端应出现 main: exists=%v err=%v", ok, err)
	}
	verify := filepath.Join(t.TempDir(), "verify")
	if err := gitx.Clone(remote, verify); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(verify, "collections.json")); !strings.Contains(got, "本地集合") {
		t.Errorf("远端 collections.json 未包含本地内容: %q", got)
	}
	if got := readTestFile(t, filepath.Join(verify, "environments.json")); !strings.Contains(got, "本地环境") {
		t.Errorf("远端 environments.json 未包含本地内容: %q", got)
	}
	// 持久化。
	r2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := r2.Get(ws.ID)
	if !ok || got.Type != TypeGit || got.Remote != remote || got.Branch != "main" || got.LastSync.IsZero() {
		t.Errorf("Git 工作区未持久化: %+v, %v", got, ok)
	}
}

func TestLinkGitRemoteBranchWithoutCollections(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{
		"README.md":     "# 远端说明\n",
		"docs/guide.md": "guide\n",
	})
	root := t.TempDir()
	r, _ := Open(root)
	local, err := r.Create("本地")
	if err != nil {
		t.Fatal(err)
	}
	localCollections := "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"本地集合\"}]\n"
	localEnvs := "[{\"id\":\"e1\",\"name\":\"本地环境\",\"active\":true,\"variableList\":[]}]\n"
	writeTestFile(t, filepath.Join(local.Path, "collections.json"), localCollections)
	writeTestFile(t, filepath.Join(local.Path, "environments.json"), localEnvs)

	ws, err := r.LinkGit(local.ID, remote, "main")
	if err != nil {
		t.Fatalf("LinkGit 失败（远端分支无 collections.json）: %v", err)
	}
	if ws.Type != TypeGit || ws.Remote != remote || ws.Branch != "main" {
		t.Errorf("LinkGit 字段异常: %+v", ws)
	}
	if got := readTestFile(t, filepath.Join(ws.Path, "README.md")); got != "# 远端说明\n" {
		t.Errorf("远端 README 未检出: %q", got)
	}
	if got := readTestFile(t, filepath.Join(ws.Path, "docs", "guide.md")); got != "guide\n" {
		t.Errorf("远端 docs/guide.md 未检出: %q", got)
	}
	// 本地未跟踪的 collections.json / environments.json 原样保留。
	if got := readTestFile(t, filepath.Join(ws.Path, "collections.json")); got != localCollections {
		t.Errorf("本地 collections.json 被改动: %q", got)
	}
	if got := readTestFile(t, filepath.Join(ws.Path, "environments.json")); got != localEnvs {
		t.Errorf("本地 environments.json 被改动: %q", got)
	}
	if branch := strings.TrimSpace(gitTest(t, ws.Path, "rev-parse", "--abbrev-ref", "HEAD")); branch != "main" {
		t.Errorf("本地当前分支 = %q, 期望 main", branch)
	}
	// 尚未 push。
	if has, err := gitx.RemoteBranchHasFile(remote, "main", "collections.json"); err != nil || has {
		t.Fatalf("LinkGit 不应自动 push: has=%v err=%v", has, err)
	}
	// SyncGit 提交本地工作区并推送。
	res, synced, err := r.SyncGit(ws.ID, "加入工作区数据")
	if err != nil {
		t.Fatalf("SyncGit 失败: %v", err)
	}
	if !res.Committed || res.Branch != "main" || synced.LastSync.IsZero() {
		t.Errorf("SyncGit 结果异常: %+v, %+v", res, synced)
	}
	verify := filepath.Join(t.TempDir(), "verify")
	if err := gitx.Clone(remote, verify); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(verify, "collections.json")); got != localCollections {
		t.Errorf("远端 collections.json 不正确: %q", got)
	}
	if got := readTestFile(t, filepath.Join(verify, "environments.json")); got != localEnvs {
		t.Errorf("远端 environments.json 不正确: %q", got)
	}
	if got := readTestFile(t, filepath.Join(verify, "README.md")); got != "# 远端说明\n" {
		t.Errorf("远端 README 丢失: %q", got)
	}
}

func TestLinkGitPreservesConflictingLocalFiles(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{
		"README.md":         "# 远端\n",
		"environments.json": "[{\"id\":\"remote\",\"name\":\"远端环境\",\"active\":true,\"variableList\":[]}]\n",
	})
	root := t.TempDir()
	r, _ := Open(root)
	local, err := r.Create("本地")
	if err != nil {
		t.Fatal(err)
	}
	localCollections := "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"本地集合\"}]\n"
	localEnvs := "[{\"id\":\"local\",\"name\":\"本地环境\",\"active\":true,\"variableList\":[]}]\n"
	writeTestFile(t, filepath.Join(local.Path, "collections.json"), localCollections)
	writeTestFile(t, filepath.Join(local.Path, "environments.json"), localEnvs)

	ws, err := r.LinkGit(local.ID, remote, "main")
	if err != nil {
		t.Fatalf("LinkGit 失败: %v", err)
	}
	// 与远端同名的未跟踪文件：本地内容优先，不能被远端覆盖或丢弃。
	if got := readTestFile(t, filepath.Join(ws.Path, "environments.json")); got != localEnvs {
		t.Errorf("同名未跟踪文件应保留本地内容: %q", got)
	}
	if got := readTestFile(t, filepath.Join(ws.Path, "collections.json")); got != localCollections {
		t.Errorf("本地 collections.json 被改动: %q", got)
	}
	if got := readTestFile(t, filepath.Join(ws.Path, "README.md")); got != "# 远端\n" {
		t.Errorf("远端 README 未检出: %q", got)
	}
	// SyncGit 提交后，远端以本地环境为准，同时保留 README。
	if _, _, err := r.SyncGit(ws.ID, "本地环境覆盖远端环境"); err != nil {
		t.Fatalf("SyncGit 失败: %v", err)
	}
	verify := filepath.Join(t.TempDir(), "verify")
	if err := gitx.Clone(remote, verify); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(verify, "environments.json")); got != localEnvs {
		t.Errorf("远端 environments.json 应为本地内容: %q", got)
	}
	if got := readTestFile(t, filepath.Join(verify, "README.md")); got != "# 远端\n" {
		t.Errorf("远端 README 丢失: %q", got)
	}
}

func TestLinkGitRemoteWithoutCollectionsRejectsLocalCommits(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{"README.md": "# remote\n"})
	root := t.TempDir()
	r, _ := Open(root)
	local, err := r.Create("本地")
	if err != nil {
		t.Fatal(err)
	}
	// 本地已经是包含提交的 Git 仓库。
	gitTest(t, local.Path, "init", "--initial-branch=main")
	gitTest(t, local.Path, "add", "-A")
	gitTest(t, local.Path, "commit", "-m", "本地提交")
	headBefore := strings.TrimSpace(gitTest(t, local.Path, "rev-parse", "HEAD"))

	if _, err := r.LinkGit(local.ID, remote, "main"); err == nil {
		t.Fatal("本地已有提交时应拒绝自动重建分支")
	} else if !strings.Contains(err.Error(), "已有提交") {
		t.Errorf("错误信息不清晰: %v", err)
	}
	headAfter := strings.TrimSpace(gitTest(t, local.Path, "rev-parse", "HEAD"))
	if headBefore != headAfter {
		t.Errorf("本地提交不应被改写: %s -> %s", headBefore, headAfter)
	}
	got, _ := r.Get(local.ID)
	if got.Type != TypeLocal {
		t.Errorf("拒绝时不应修改注册表: %+v", got)
	}
}

func TestCreateGitSyncBetweenClones(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{"collections.json": "[]\n"})
	root := t.TempDir()
	r, _ := Open(root)
	a, err := r.CreateGit("A", remote, "main")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.CreateGit("B", remote, "main")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("CreateGit 生成了重复 ID")
	}

	collectionA := "[{\"type\":\"group\",\"id\":\"a1\",\"name\":\"来自 A\"}]\n"
	writeTestFile(t, filepath.Join(a.Path, "collections.json"), collectionA)
	resA, wsA, err := r.SyncGit(a.ID, "A 的更新")
	if err != nil {
		t.Fatalf("SyncGit A 失败: %v", err)
	}
	if !resA.Committed || wsA.Branch != "main" || wsA.LastSync.IsZero() {
		t.Errorf("SyncGit A 结果异常: %+v, %+v", resA, wsA)
	}
	// 新的独立克隆能看到 A 的更新。
	c := filepath.Join(t.TempDir(), "c")
	if err := gitx.Clone(remote, c); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(c, "collections.json")); got != collectionA {
		t.Errorf("C 未看到 A 的更新: %q", got)
	}
	// B 新增自己的文件并同步：pull --rebase 拿到 A 的更新后再 push。
	writeTestFile(t, filepath.Join(b.Path, "b.txt"), "from B\n")
	resB, wsB, err := r.SyncGit(b.ID, "B 的新文件")
	if err != nil {
		t.Fatalf("SyncGit B 失败: %v", err)
	}
	if !resB.Committed || wsB.Branch != "main" {
		t.Errorf("SyncGit B 结果异常: %+v, %+v", resB, wsB)
	}
	if got := readTestFile(t, filepath.Join(b.Path, "collections.json")); got != collectionA {
		t.Errorf("B 未通过 pull 拿到 A 的更新: %q", got)
	}
	// 最终远端同时包含两边改动。
	d := filepath.Join(t.TempDir(), "d")
	if err := gitx.Clone(remote, d); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(d, "collections.json")); got != collectionA {
		t.Errorf("D 未看到 A 的更新: %q", got)
	}
	if got := readTestFile(t, filepath.Join(d, "b.txt")); got != "from B\n" {
		t.Errorf("D 未看到 B 的新文件: %q", got)
	}
	// 没有改动时再次同步不产生提交。
	res, _, err := r.SyncGit(a.ID, "无改动")
	if err != nil {
		t.Fatalf("二次 SyncGit A 失败: %v", err)
	}
	if res.Committed {
		t.Errorf("无改动时不应自动提交: %+v", res)
	}
}

func TestSyncGitFailureKeepsLastSync(t *testing.T) {
	setupGitConfig(t)
	remote := newSeededRemote(t, map[string]string{"collections.json": "[]\n"})
	root := t.TempDir()
	r, _ := Open(root)
	ws, err := r.CreateGit("A", remote, "main")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.SyncGit(ws.ID, "noop"); err != nil {
		t.Fatalf("首次 SyncGit 失败: %v", err)
	}
	before, _ := r.Get(ws.ID)
	if before.LastSync.IsZero() {
		t.Fatal("SyncGit 后 LastSync 应更新")
	}
	// 让远端不可用，模拟同步失败。
	moved := remote + ".moved"
	if err := os.Rename(remote, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, remote)

	if _, _, err := r.SyncGit(ws.ID, "应失败"); err == nil {
		t.Fatal("远端不可用时 SyncGit 应失败")
	}
	after, _ := r.Get(ws.ID)
	if !after.LastSync.Equal(before.LastSync) {
		t.Errorf("失败时不应修改 LastSync: before=%v after=%v", before.LastSync, after.LastSync)
	}

	// 非 Git 工作区与不存在的 ID。
	local, err := r.Create("本地")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.SyncGit(local.ID, "x"); err == nil {
		t.Error("非 Git 工作区应报错")
	}
	if _, _, err := r.SyncGit("missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("不存在的 ID 应返回 ErrNotFound: %v", err)
	}
}
