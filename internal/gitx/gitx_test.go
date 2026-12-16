package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitStatusCommit(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	// 避免继承外层的 git 身份配置问题：显式给仓库设一个作者。
	for _, kv := range [][2]string{{"user.name", "test"}, {"user.email", "test@example.com"}} {
		if _, err := run(dir, "config", kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "collections.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := StatusOf(dir)
	if err != nil {
		t.Fatalf("StatusOf 失败: %v", err)
	}
	if st.Clean || len(st.Files) == 0 {
		t.Fatalf("新文件应显示为未提交: %+v", st)
	}

	if _, err := CommitAll(dir, "初始化工作区"); err != nil {
		t.Fatalf("CommitAll 失败: %v", err)
	}
	st, err = StatusOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Clean {
		t.Errorf("提交后应干净: %+v", st)
	}

	logs, err := Log(dir, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("提交数 = %d, 期望 1: %v", len(logs), logs)
	}
}

// setupGitEnv 把 git 的全局配置指向临时文件，避免依赖或改动用户真实全局配置。
func setupGitEnv(t *testing.T) {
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

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := run(dir, args...)
	if err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
	return out
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf)
}

func newBareRepo(t *testing.T) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	parent := t.TempDir()
	if out, err := run(parent, "init", "--bare", "--initial-branch=main", bare); err != nil {
		t.Fatalf("创建裸仓库失败: %v\n%s", err, out)
	}
	return bare
}

// newSeedRemote 创建一个已在 main 上提交了 files 的本地裸仓库，作为不依赖网络的远端。
func newSeedRemote(t *testing.T, files map[string]string) string {
	t.Helper()
	bare := newBareRepo(t)
	seed := filepath.Join(t.TempDir(), "seed")
	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, seed, "init", "--initial-branch=main")
	for name, content := range files {
		mustWriteFile(t, filepath.Join(seed, filepath.FromSlash(name)), content)
	}
	mustGit(t, seed, "add", "-A")
	mustGit(t, seed, "commit", "-m", "seed")
	mustGit(t, seed, "remote", "add", "origin", bare)
	mustGit(t, seed, "push", "-u", "origin", "main")
	return bare
}

func TestCloneAndBranches(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{
		"collections.json": "[]\n",
		"README.md":        "# demo\n",
	})
	dir := filepath.Join(t.TempDir(), "clone")
	if err := Clone(remote, dir); err != nil {
		t.Fatalf("Clone 失败: %v", err)
	}
	if got := mustReadFile(t, filepath.Join(dir, "collections.json")); got != "[]\n" {
		t.Errorf("克隆内容 = %q", got)
	}
	branch, err := CurrentBranch(dir)
	if err != nil || branch != "main" {
		t.Fatalf("CurrentBranch = %q, %v; 期望 main", branch, err)
	}

	// 空仓库（尚无提交）也能从 symbolic-ref 读到分支名，并允许创建分支。
	empty := t.TempDir()
	if err := Init(empty); err != nil {
		t.Fatal(err)
	}
	if err := CheckoutBranch(empty, "dev"); err != nil {
		t.Fatalf("空仓库检出分支失败: %v", err)
	}
	if branch, err := CurrentBranch(empty); err != nil || branch != "dev" {
		t.Fatalf("空仓库 CurrentBranch = %q, %v; 期望 dev", branch, err)
	}

	// 已有提交的仓库：已有分支可切换。
	mustGit(t, dir, "branch", "feature")
	if err := CheckoutBranch(dir, "feature"); err != nil {
		t.Fatalf("切换到 feature 失败: %v", err)
	}
	if branch, err := CurrentBranch(dir); err != nil || branch != "feature" {
		t.Fatalf("当前分支 = %q, %v; 期望 feature", branch, err)
	}
	// 非空仓库、分支不存在：返回原错误，不新建分支。
	if err := CheckoutBranch(dir, "missing-branch"); err == nil {
		t.Fatal("不存在的分支应返回错误")
	} else if !strings.Contains(err.Error(), "missing-branch") {
		t.Errorf("错误应包含 git 输出: %v", err)
	}
	if _, err := run(dir, "rev-parse", "--verify", "refs/heads/missing-branch"); err == nil {
		t.Error("不应自动创建不存在的分支")
	}

	// 克隆失败要带 git 输出。
	err = Clone(filepath.Join(t.TempDir(), "no-such-remote.git"), filepath.Join(t.TempDir(), "bad-clone"))
	if err == nil {
		t.Fatal("克隆不存在的仓库应失败")
	}
	if !strings.Contains(err.Error(), "git clone") {
		t.Errorf("克隆错误应带 git 输出: %v", err)
	}
}

func TestSetRemoteAddsAndUpdates(t *testing.T) {
	setupGitEnv(t)
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(t.TempDir(), "first.git")
	second := filepath.Join(t.TempDir(), "second.git")
	if err := SetRemote(dir, first); err != nil {
		t.Fatalf("SetRemote(add) 失败: %v", err)
	}
	if got := strings.TrimSpace(mustGit(t, dir, "remote", "get-url", "origin")); filepath.Clean(got) != filepath.Clean(first) {
		t.Errorf("origin = %q, 期望 %q", got, first)
	}
	if err := SetRemote(dir, second); err != nil {
		t.Fatalf("SetRemote(set-url) 失败: %v", err)
	}
	if got := strings.TrimSpace(mustGit(t, dir, "remote", "get-url", "origin")); filepath.Clean(got) != filepath.Clean(second) {
		t.Errorf("origin = %q, 期望 %q", got, second)
	}
}

func TestRemoteBranchQueries(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{
		"collections.json":  "[]\n",
		"nested/other.json": "{}\n",
	})
	for _, tc := range []struct {
		file string
		want bool
	}{
		{"collections.json", true},
		{"nested/other.json", true},
		{"missing.json", false},
		{"other.json", false},
	} {
		got, err := RemoteBranchHasFile(remote, "main", tc.file)
		if err != nil {
			t.Fatalf("RemoteBranchHasFile(%q) 失败: %v", tc.file, err)
		}
		if got != tc.want {
			t.Errorf("RemoteBranchHasFile(%q) = %v, 期望 %v", tc.file, got, tc.want)
		}
	}

	ok, err := RemoteBranchExistsAt(remote, "main")
	if err != nil || !ok {
		t.Fatalf("RemoteBranchExistsAt(main) = %v, %v; 期望 true", ok, err)
	}
	ok, err = RemoteBranchExistsAt(remote, "missing")
	if err != nil || ok {
		t.Fatalf("RemoteBranchExistsAt(missing) = %v, %v; 期望 false", ok, err)
	}
	if _, err := RemoteBranchExistsAt(filepath.Join(t.TempDir(), "nope.git"), "main"); err == nil {
		t.Fatal("远端不存在/不可达时应返回错误")
	}

	dir := filepath.Join(t.TempDir(), "local")
	if err := Clone(remote, dir); err != nil {
		t.Fatal(err)
	}
	ok, err = RemoteBranchExists(dir, "main")
	if err != nil || !ok {
		t.Fatalf("RemoteBranchExists(main) = %v, %v; 期望 true", ok, err)
	}
	ok, err = RemoteBranchExists(dir, "missing")
	if err != nil || ok {
		t.Fatalf("RemoteBranchExists(missing) = %v, %v; 期望 false", ok, err)
	}
	plain := t.TempDir()
	if err := Init(plain); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoteBranchExists(plain, "main"); err == nil {
		t.Fatal("没有 origin 时应返回错误")
	}
}

func TestAddLocalIgnoreWritesRepoExclude(t *testing.T) {
	setupGitEnv(t)
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	if err := AddLocalIgnore(dir, ".easypostman/", "*.tmp", ".easypostman/"); err != nil {
		t.Fatalf("AddLocalIgnore 失败: %v", err)
	}
	excludePath := strings.TrimSpace(mustGit(t, dir, "rev-parse", "--git-path", "info/exclude"))
	if !filepath.IsAbs(excludePath) {
		excludePath = filepath.Join(dir, excludePath)
	}
	content := mustReadFile(t, excludePath)
	if strings.Count(content, ".easypostman/") != 1 || strings.Count(content, "*.tmp") != 1 {
		t.Errorf("忽略规则应各写一次:\n%s", content)
	}
	// 已存在的行不重复，新规则继续追加。
	if err := AddLocalIgnore(dir, "*.tmp", "extra.txt"); err != nil {
		t.Fatal(err)
	}
	content = mustReadFile(t, excludePath)
	if strings.Count(content, "*.tmp") != 1 || strings.Count(content, "extra.txt") != 1 {
		t.Errorf("忽略规则重复或缺失:\n%s", content)
	}
	// 规则生效：本机运行数据不出现在未提交列表里。
	mustWriteFile(t, filepath.Join(dir, ".easypostman", "history.json"), "{}")
	mustWriteFile(t, filepath.Join(dir, "draft.tmp"), "x")
	mustWriteFile(t, filepath.Join(dir, "collections.json"), "[]\n")
	st, err := StatusOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(st.Files, "\n")
	if !strings.Contains(joined, "collections.json") {
		t.Errorf("正常文件应显示为未提交: %q", joined)
	}
	if strings.Contains(joined, ".easypostman") || strings.Contains(joined, "draft.tmp") {
		t.Errorf("本机运行数据应被忽略: %q", joined)
	}
}

func TestSyncAutoCommitPullPush(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{"collections.json": "[]\n"})
	a := filepath.Join(t.TempDir(), "a")
	if err := Clone(remote, a); err != nil {
		t.Fatal(err)
	}
	// 修改已跟踪文件：Sync 自动提交并推送。
	collectionA := "[{\"type\":\"group\",\"id\":\"a1\",\"name\":\"A\"}]\n"
	mustWriteFile(t, filepath.Join(a, "collections.json"), collectionA)
	res, err := Sync(a, "main", "A 的更新")
	if err != nil {
		t.Fatalf("Sync A 失败: %v", err)
	}
	if !res.Committed || res.Branch != "main" || res.Commit == "" {
		t.Errorf("Sync A 结果异常: %+v", res)
	}
	if head := strings.TrimSpace(mustGit(t, a, "rev-parse", "--short", "HEAD")); res.Commit != head {
		t.Errorf("Commit = %q, 期望 HEAD 短哈希 %q", res.Commit, head)
	}
	if st, err := StatusOf(a); err != nil || !st.Clean {
		t.Errorf("同步后工作区应干净: %+v, %v", st, err)
	}

	// 另一份克隆能看到 A 的更新。
	b := filepath.Join(t.TempDir(), "b")
	if err := Clone(remote, b); err != nil {
		t.Fatal(err)
	}
	if got := mustReadFile(t, filepath.Join(b, "collections.json")); got != collectionA {
		t.Errorf("B 未看到 A 的更新: %q", got)
	}

	// B 提交自己的新文件；Sync 先 pull --rebase 再 push。
	mustWriteFile(t, filepath.Join(b, "b-only.txt"), "from B\n")
	resB, err := Sync(b, "main", "B 的新文件")
	if err != nil {
		t.Fatalf("Sync B 失败: %v", err)
	}
	if !resB.Committed {
		t.Errorf("B 应产生自动提交: %+v", resB)
	}
	if got := mustReadFile(t, filepath.Join(b, "collections.json")); got != collectionA {
		t.Errorf("B 未通过 pull 拿到 A 的更新: %q", got)
	}

	// 第三份克隆同时看到两边改动。
	c := filepath.Join(t.TempDir(), "c")
	if err := Clone(remote, c); err != nil {
		t.Fatal(err)
	}
	if got := mustReadFile(t, filepath.Join(c, "collections.json")); got != collectionA {
		t.Errorf("C 未看到 A 的更新: %q", got)
	}
	if got := mustReadFile(t, filepath.Join(c, "b-only.txt")); got != "from B\n" {
		t.Errorf("C 未看到 B 的新文件: %q", got)
	}

	// 没有改动时再次 Sync：不产生新提交。
	res2, err := Sync(a, "main", "无改动")
	if err != nil {
		t.Fatalf("第二次 Sync 失败: %v", err)
	}
	if res2.Committed || res2.Commit == "" || res2.Branch != "main" {
		t.Errorf("无改动时不应自动提交: %+v", res2)
	}
}

func TestSyncEdgeCases(t *testing.T) {
	setupGitEnv(t)

	t.Run("空远端首次推送", func(t *testing.T) {
		remote := newBareRepo(t)
		dir := t.TempDir()
		if err := Init(dir); err != nil {
			t.Fatal(err)
		}
		mustWriteFile(t, filepath.Join(dir, "collections.json"), "[]\n")
		if err := SetRemote(dir, remote); err != nil {
			t.Fatal(err)
		}
		res, err := Sync(dir, "main", "首次提交")
		if err != nil {
			t.Fatalf("空远端首次 Sync 失败: %v", err)
		}
		if !res.Committed || res.Branch != "main" || res.Commit == "" {
			t.Errorf("首次 Sync 结果异常: %+v", res)
		}
		ok, err := RemoteBranchExistsAt(remote, "main")
		if err != nil || !ok {
			t.Fatalf("远端应出现 main 分支: %v, %v", ok, err)
		}
	})

	t.Run("本地无提交", func(t *testing.T) {
		remote := newBareRepo(t)
		dir := t.TempDir()
		if err := Init(dir); err != nil {
			t.Fatal(err)
		}
		if err := SetRemote(dir, remote); err != nil {
			t.Fatal(err)
		}
		_, err := Sync(dir, "main", "空提交")
		if err == nil {
			t.Fatal("本地没有任何提交时应返回错误")
		}
		if !strings.Contains(err.Error(), "还没有提交") {
			t.Errorf("错误信息不清晰: %v", err)
		}
	})

	t.Run("没有 origin", func(t *testing.T) {
		dir := t.TempDir()
		if err := Init(dir); err != nil {
			t.Fatal(err)
		}
		mustWriteFile(t, filepath.Join(dir, "collections.json"), "[]\n")
		_, err := Sync(dir, "", "x")
		if err == nil {
			t.Fatal("没有 origin 时应返回错误")
		}
		if !strings.Contains(err.Error(), "origin") {
			t.Errorf("错误信息不清晰: %v", err)
		}
	})

	t.Run("branch 为空取当前分支", func(t *testing.T) {
		remote := newSeedRemote(t, map[string]string{"collections.json": "[]\n"})
		dir := filepath.Join(t.TempDir(), "work")
		if err := Clone(remote, dir); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, "checkout", "-b", "feature")
		mustWriteFile(t, filepath.Join(dir, "feature.txt"), "feature\n")
		res, err := Sync(dir, "", "feature 工作")
		if err != nil {
			t.Fatalf("Sync feature 失败: %v", err)
		}
		if res.Branch != "feature" || !res.Committed {
			t.Errorf("Sync 结果异常: %+v", res)
		}
		ok, err := RemoteBranchExistsAt(remote, "feature")
		if err != nil || !ok {
			t.Fatalf("远端应出现 feature 分支: %v, %v", ok, err)
		}
	})
}

// 提交 / 拉取 / 推送是分开的操作：提交只写本地；拉取会暂存本地未提交改动，推送要求工作树干净；
// 客户端 A 的提交可以通过客户端 B 推送、A 再拉取拿到。
func TestExplicitCommitPullPush(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{"collections.json": "[]\n"})

	a := filepath.Join(t.TempDir(), "a")
	if err := Clone(remote, a); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(a, "collections.json"), "[{\"type\":\"group\",\"id\":\"a\",\"name\":\"A\"}]\n")

	res, err := CommitWorkspace(a, "A 的提交")
	if err != nil {
		t.Fatalf("CommitWorkspace 失败: %v", err)
	}
	if !res.Committed || res.Commit == "" {
		t.Errorf("提交结果异常: %+v", res)
	}
	if st, err := StatusOf(a); err != nil || !st.Clean {
		t.Errorf("提交后工作树应干净: %+v, %v", st, err)
	}
	res2, err := CommitWorkspace(a, "没有改动")
	if err != nil {
		t.Fatalf("第二次 CommitWorkspace 失败: %v", err)
	}
	if res2.Committed {
		t.Errorf("没有改动时不应产生提交: %+v", res2)
	}

	// 拉取可以带本地未提交改动（autostash）；推送仍要求先提交。
	mustWriteFile(t, filepath.Join(a, "dirty.txt"), "dirty\n")
	if _, err := Pull(a, "main"); err != nil {
		t.Fatalf("带本地改动的 Pull 失败: %v", err)
	}
	if got := mustReadFile(t, filepath.Join(a, "dirty.txt")); got != "dirty\n" {
		t.Errorf("Pull 后本地未提交文件丢失: %q", got)
	}
	if _, err := Push(a, "main"); err == nil || !strings.Contains(err.Error(), "提交") {
		t.Errorf("脏工作树 Push 应提示先提交: %v", err)
	}
	if _, err := CommitWorkspace(a, "提交 dirty"); err != nil {
		t.Fatal(err)
	}
	if _, err := Push(a, "main"); err != nil {
		t.Fatalf("Push 失败: %v", err)
	}

	// 另一份克隆提交并推送，A 通过显式 Pull 拿到更新。
	b := filepath.Join(t.TempDir(), "b")
	if err := Clone(remote, b); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(b, "from-b.txt"), "B 的更新\n")
	if _, err := CommitWorkspace(b, "B 的提交"); err != nil {
		t.Fatal(err)
	}
	if _, err := Push(b, "main"); err != nil {
		t.Fatalf("B Push 失败: %v", err)
	}
	if _, err := Pull(a, "main"); err != nil {
		t.Fatalf("A Pull 失败: %v", err)
	}
	if got := mustReadFile(t, filepath.Join(a, "from-b.txt")); got != "B 的更新\n" {
		t.Errorf("A Pull 后未拿到 B 的文件: %q", got)
	}
	if st, err := StatusOf(a); err != nil || !st.Clean {
		t.Errorf("Pull 后工作树应干净: %+v, %v", st, err)
	}
}

// 同步必须先拉取远端并处理冲突，再提交本地改动；拉取失败时不能已经把本地改动提交进历史。
func TestSyncPullsBeforeCommit(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{
		"collections.json": "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"base\"}]\n",
	})
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	if err := Clone(remote, a); err != nil {
		t.Fatal(err)
	}
	if err := Clone(remote, b); err != nil {
		t.Fatal(err)
	}

	// B 把远端同一行改成另一份内容并推送。
	mustWriteFile(t, filepath.Join(b, "collections.json"), "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"remote\"}]\n")
	if _, err := CommitWorkspace(b, "B 的远端修改"); err != nil {
		t.Fatal(err)
	}
	if _, err := Push(b, "main"); err != nil {
		t.Fatal(err)
	}
	// A 只有未提交的本地改动，Sync 应先拉取远端；冲突时不能提前生成 A 的提交。
	mustWriteFile(t, filepath.Join(a, "collections.json"), "[{\"type\":\"group\",\"id\":\"g1\",\"name\":\"local\"}]\n")
	if _, err := Sync(a, "main", "不应提前提交"); err == nil {
		t.Fatal("远端与本地改动冲突时 Sync 应失败")
	} else if !strings.Contains(err.Error(), "冲突") {
		t.Errorf("冲突错误提示不清晰: %v", err)
	}
	if _, err := CommitWorkspace(a, "冲突未解决时不应提交"); err == nil {
		t.Error("存在未解决冲突时 CommitWorkspace 应拒绝提交")
	}
	logs := mustGit(t, a, "log", "--all", "--format=%s")
	if strings.Contains(logs, "不应提前提交") {
		t.Errorf("拉取失败前不应提交本地改动:\n%s", logs)
	}
}

func TestPushRejectedWhenRemoteHasNewerCommit(t *testing.T) {
	setupGitEnv(t)
	remote := newSeedRemote(t, map[string]string{"collections.json": "[]\n"})
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	if err := Clone(remote, a); err != nil {
		t.Fatal(err)
	}
	if err := Clone(remote, b); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(a, "a.txt"), "from a\n")
	if _, err := CommitWorkspace(a, "A 的提交"); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(b, "b.txt"), "from b\n")
	if _, err := CommitWorkspace(b, "B 的提交"); err != nil {
		t.Fatal(err)
	}
	if _, err := Push(b, "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := Push(a, "main"); err == nil {
		t.Fatal("远端已有新提交时 Push 应被拒绝")
	} else if !strings.Contains(err.Error(), "被拒绝") || !strings.Contains(err.Error(), "拉取") {
		t.Errorf("推送被拒绝的错误提示不清晰: %v", err)
	}
}
