// Package gitx 用系统 git 命令管理工作区仓库。
//
// 不引入 go-git：工作区场景只需要 init / status / add / commit / log，
// 交给用户已装好的 git 更可靠（凭据、SSH、LFS、hooks 全部复用系统配置）。
package gitx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func runGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Init 在目录里初始化仓库（已初始化则忽略）。
func Init(dir string) error {
	if _, err := run(dir, "rev-parse", "--git-dir"); err == nil {
		return nil
	}
	_, err := run(dir, "init")
	return err
}

// Status 是工作区仓库状态。
type Status struct {
	Branch string
	Clean  bool
	Files  []string
}

// StatusOf 读取仓库状态。
func StatusOf(dir string) (*Status, error) {
	// 空仓库还没有 HEAD，rev-parse 会失败，此时退回 symbolic-ref。
	branch, err := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		branch, _ = run(dir, "symbolic-ref", "--short", "HEAD")
	}
	if _, err := run(dir, "status", "--porcelain"); err != nil {
		return nil, err
	}
	raw, err := run(dir, "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, line := range strings.Split(strings.TrimRight(raw, "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			files = append(files, line)
		}
	}
	return &Status{
		Branch: strings.TrimSpace(branch),
		Clean:  len(files) == 0,
		Files:  files,
	}, nil
}

// CommitAll 暂存全部改动并提交，返回提交短哈希。
func CommitAll(dir, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("提交信息不能为空")
	}
	conflict, err := unmergedFiles(dir)
	if err != nil {
		return "", err
	}
	if conflict {
		return "", fmt.Errorf("仓库存在未解决的合并冲突，请先在命令行 git 中解决后再提交")
	}
	if _, err := run(dir, "add", "-A"); err != nil {
		return "", err
	}
	if _, err := run(dir, "commit", "-m", message); err != nil {
		return "", err
	}
	out, err := run(dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Log 返回最近 n 条提交（单行格式）。
func Log(dir string, n int) ([]string, error) {
	if n <= 0 {
		n = 10
	}
	out, err := run(dir, "log", fmt.Sprintf("-%d", n), "--pretty=%h %s")
	if err != nil {
		if strings.Contains(err.Error(), "does not have any commits") {
			return nil, nil
		}
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// Clone 把远程仓库克隆到 dir；dir 的父目录不存在时自动创建。
// 失败时错误里包含 git 的输出。目标目录的清理由调用方负责。
func Clone(remoteURL, dir string) error {
	remoteURL = strings.TrimSpace(remoteURL)
	dir = strings.TrimSpace(dir)
	if remoteURL == "" {
		return fmt.Errorf("远程仓库地址不能为空")
	}
	if dir == "" {
		return fmt.Errorf("克隆目录不能为空")
	}
	if parent := filepath.Dir(filepath.Clean(dir)); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("创建克隆目录的父目录失败: %w", err)
		}
	}
	_, err := runGit("clone", remoteURL, dir)
	return err
}

// CurrentBranch 返回当前分支名。
// 空仓库还没有 HEAD 提交，rev-parse 会失败，此时退回 symbolic-ref 读取分支名。
func CurrentBranch(dir string) (string, error) {
	out, err := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil {
		if b := strings.TrimSpace(out); b != "" && b != "HEAD" {
			return b, nil
		}
	}
	// 空仓库或分离 HEAD 时 rev-parse 拿不到分支名；symbolic-ref 对空仓库仍有效。
	refOut, refErr := run(dir, "symbolic-ref", "--short", "HEAD")
	if refErr != nil {
		if err != nil {
			return "", fmt.Errorf("无法读取当前分支: %v；%v", err, refErr)
		}
		return "", refErr
	}
	branch := strings.TrimSpace(refOut)
	if branch == "" {
		return "", fmt.Errorf("无法读取当前分支: symbolic-ref 输出为空")
	}
	return branch, nil
}

// HasCommits 报告仓库是否已有 HEAD 提交（空仓库返回 false）。
// 不是仓库或 git 出错时返回错误。
func HasCommits(dir string) (bool, error) {
	if _, err := run(dir, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		return true, nil
	}
	// rev-parse --verify 在没有 HEAD 时只返回退出码 1，需要再确认目录本身是仓库。
	if _, err := run(dir, "rev-parse", "--git-dir"); err != nil {
		return false, err
	}
	return false, nil
}

// CheckoutBranch 检出分支：
//   - 已有提交的仓库只做 checkout（本地或远端已有该分支时才能切换，不会凭空新建分支）；
//   - 空仓库（尚无 HEAD 提交）允许用 checkout -B 创建并切换到该分支。
//
// 非空仓库且分支不存在（本地与远端都没有）时返回 git 的原始错误，避免误建分支。
func CheckoutBranch(dir, branch string) error {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return fmt.Errorf("分支名不能为空")
	}
	has, err := HasCommits(dir)
	if err != nil {
		return err
	}
	if has {
		_, err = run(dir, "checkout", branch)
		return err
	}
	_, err = run(dir, "checkout", "-B", branch)
	return err
}

// SetRemote 设置 origin：不存在则 add，已存在则更新 URL。
func SetRemote(dir, remote string) error {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return fmt.Errorf("远程仓库地址不能为空")
	}
	if out, err := run(dir, "remote", "get-url", "origin"); err == nil && strings.TrimSpace(out) != "" {
		_, err := run(dir, "remote", "set-url", "origin", remote)
		return err
	}
	_, err := run(dir, "remote", "add", "origin", remote)
	return err
}

// RemoteBranchExistsAt 不依赖本地仓库，检查远端是否存在指定分支。
// 网络/认证等错误原样返回，不会当成「分支不存在」。
func RemoteBranchExistsAt(remote, branch string) (bool, error) {
	remote = strings.TrimSpace(remote)
	branch = strings.TrimSpace(branch)
	if remote == "" {
		return false, fmt.Errorf("远程仓库地址不能为空")
	}
	if branch == "" {
		return false, fmt.Errorf("分支名不能为空")
	}
	out, err := runGit("ls-remote", "--heads", remote, "refs/heads/"+branch)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			return true, nil
		}
	}
	return false, nil
}

// RemoteBranchExists 读取本地仓库的 origin 后检查远端分支是否存在。
func RemoteBranchExists(dir, branch string) (bool, error) {
	out, err := run(dir, "remote", "get-url", "origin")
	if err != nil {
		return false, fmt.Errorf("仓库没有配置 origin 远程: %w", err)
	}
	remote := strings.TrimSpace(out)
	if remote == "" {
		return false, fmt.Errorf("仓库没有配置 origin 远程")
	}
	return RemoteBranchExistsAt(remote, branch)
}

// RemoteBranchHasFile 不依赖本地仓库，检查远端分支是否包含指定文件（仓库根路径）。
// 实现是在临时 bare 仓库里浅拉取该分支，再用 ls-tree 精确匹配文件；临时目录用完即删。
func RemoteBranchHasFile(remote, branch, file string) (bool, error) {
	remote = strings.TrimSpace(remote)
	branch = strings.TrimSpace(branch)
	file = strings.TrimSpace(filepath.ToSlash(file))
	file = strings.TrimPrefix(file, "./")
	if remote == "" {
		return false, fmt.Errorf("远程仓库地址不能为空")
	}
	if branch == "" {
		return false, fmt.Errorf("分支名不能为空")
	}
	if file == "" {
		return false, fmt.Errorf("文件路径不能为空")
	}
	tmp, err := os.MkdirTemp("", "easypostman-git-check-")
	if err != nil {
		return false, fmt.Errorf("创建临时 git 仓库失败: %w", err)
	}
	defer os.RemoveAll(tmp)
	if _, err := run(tmp, "init", "--bare", "--quiet"); err != nil {
		return false, err
	}
	if _, err := run(tmp, "fetch", "--quiet", "--no-tags", "--depth=1", remote, "refs/heads/"+branch); err != nil {
		return false, fmt.Errorf("读取远程分支 %s 失败: %w", branch, err)
	}
	out, err := run(tmp, "ls-tree", "-r", "--name-only", "FETCH_HEAD", "--", file)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimRight(line, "\r") == file {
			return true, nil
		}
	}
	return false, nil
}

// AddLocalIgnore 把忽略规则写进本仓库的 .git/info/exclude（不写 .gitignore，避免污染远端）。
// 已存在的行不会重复添加；patterns 为空时不做任何事。
func AddLocalIgnore(dir string, patterns ...string) error {
	if len(patterns) == 0 {
		return nil
	}
	out, err := run(dir, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	excludePath := strings.TrimSpace(out)
	if excludePath == "" {
		return fmt.Errorf("无法定位 .git/info/exclude")
	}
	if !filepath.IsAbs(excludePath) {
		excludePath = filepath.Join(dir, excludePath)
	}
	excludePath = filepath.Clean(excludePath)

	raw, err := os.ReadFile(excludePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取 %s 失败: %w", excludePath, err)
	}
	content := string(raw)
	have := make(map[string]bool)
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			have[line] = true
		}
	}
	var add []string
	for _, rawPattern := range patterns {
		pattern := strings.TrimSpace(rawPattern)
		if pattern == "" || have[pattern] {
			continue
		}
		have[pattern] = true
		add = append(add, pattern)
	}
	if len(add) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		return fmt.Errorf("创建 %s 失败: %w", filepath.Dir(excludePath), err)
	}
	var b strings.Builder
	b.WriteString(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		b.WriteString("\n")
	}
	for _, pattern := range add {
		b.WriteString(pattern)
		b.WriteString("\n")
	}
	if err := os.WriteFile(excludePath, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", excludePath, err)
	}
	return nil
}

// SyncResult 是一次 Sync 的结果。
type SyncResult struct {
	Branch    string
	Commit    string
	Committed bool
}

// Sync 把工作区同步到 origin/<branch>：
//   - branch 为空时取当前分支，仍为空则用 main；
//   - 要求仓库已配置 origin；
//   - 远端已有同分支时先 git pull --rebase --autostash origin <branch>，把其他人的提交拉下来；
//   - 拉取并合并成功后再提交本地改动（Committed=true；message 为空用默认提交信息）；
//   - 最后 git push -u origin <branch>，返回分支、HEAD 短哈希与是否产生了自动提交。
//
// 空远端（尚无分支）、尚未有本地提交、网络/冲突错误都会返回带 git 输出的错误。
func Sync(dir, branch, message string) (SyncResult, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		if cur, err := CurrentBranch(dir); err == nil {
			branch = strings.TrimSpace(cur)
		}
		if branch == "" {
			branch = "main"
		}
	}
	if _, err := run(dir, "remote", "get-url", "origin"); err != nil {
		return SyncResult{}, fmt.Errorf("仓库未配置 origin 远程，无法同步: %w", err)
	}
	// 保证当前就在要同步的分支上：否则自动提交会落到别的分支，pull 也会拉错分支。
	// 空仓库允许创建该分支；非空仓库只切换已存在的分支。
	cur, curErr := CurrentBranch(dir)
	if curErr != nil || cur != branch {
		if err := CheckoutBranch(dir, branch); err != nil {
			if curErr == nil {
				return SyncResult{}, fmt.Errorf("当前分支为 %s，切换到同步分支 %s 失败: %w", cur, branch, err)
			}
			return SyncResult{}, fmt.Errorf("切换到同步分支 %s 失败: %w", branch, err)
		}
	}

	exists, err := RemoteBranchExists(dir, branch)
	if err != nil {
		return SyncResult{}, fmt.Errorf("检查远程分支 %s 失败: %w", branch, err)
	}
	if exists {
		// 先拉取其他人的提交；--autostash 暂时收起本机未提交改动，拉取合并后再放回，
		// 这样提交顺序是「先合并远端 → 再提交本地 → 推送」，不会在查看远端改动前先提交。
		if _, err := run(dir, "pull", "--rebase", "--autostash", "origin", branch); err != nil {
			if conflictErr := pullConflict(dir, branch); conflictErr != nil {
				return SyncResult{}, conflictErr
			}
			return SyncResult{}, fmt.Errorf("先拉取远程分支 %s 失败: %w", branch, err)
		}
		if conflictErr := pullConflict(dir, branch); conflictErr != nil {
			return SyncResult{}, conflictErr
		}
	}
	committed := false
	statusOut, err := run(dir, "status", "--porcelain")
	if err != nil {
		return SyncResult{}, err
	}
	if strings.TrimSpace(statusOut) != "" {
		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = "同步工作区改动"
		}
		if _, err := CommitAll(dir, msg); err != nil {
			return SyncResult{}, fmt.Errorf("自动提交工作区改动失败: %w", err)
		}
		committed = true
	}
	// 本地仍然没有任何提交时 push 只会得到难以理解的 refspec 错误，这里给出明确提示。
	if _, err := run(dir, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return SyncResult{}, fmt.Errorf("本地仓库还没有提交，无法推送到远程分支 %s", branch)
	}
	if err := pushBranch(dir, branch); err != nil {
		return SyncResult{}, err
	}
	head, err := run(dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return SyncResult{}, err
	}
	return SyncResult{Branch: branch, Commit: strings.TrimSpace(head), Committed: committed}, nil
}

// CommitWorkspace 只提交本地工作区改动，不进行网络操作。
func CommitWorkspace(dir, message string) (SyncResult, error) {
	st, err := StatusOf(dir)
	if err != nil {
		return SyncResult{}, err
	}
	committed := false
	if !st.Clean {
		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = "同步工作区改动"
		}
		if _, err := CommitAll(dir, msg); err != nil {
			return SyncResult{}, fmt.Errorf("提交工作区改动失败: %w", err)
		}
		committed = true
	}
	head := ""
	if out, err := run(dir, "rev-parse", "--short", "HEAD"); err == nil {
		head = strings.TrimSpace(out)
	}
	return SyncResult{Branch: strings.TrimSpace(st.Branch), Commit: head, Committed: committed}, nil
}

// Pull 拉取并 rebase 远端分支。未提交的本机改动通过 --autostash 暂存后拉取，拉取成功再放回，
// 因此可以先查看 / 合并其他人的提交，再由用户提交和推送。
func Pull(dir, branch string) (SyncResult, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		if cur, err := CurrentBranch(dir); err == nil {
			branch = strings.TrimSpace(cur)
		}
		if branch == "" {
			branch = "main"
		}
	}
	if _, err := run(dir, "remote", "get-url", "origin"); err != nil {
		return SyncResult{}, fmt.Errorf("仓库未配置 origin 远程，无法拉取: %w", err)
	}
	cur, curErr := CurrentBranch(dir)
	if curErr != nil || cur != branch {
		if err := CheckoutBranch(dir, branch); err != nil {
			if curErr == nil {
				return SyncResult{}, fmt.Errorf("当前分支为 %s，切换到同步分支 %s 失败: %w", cur, branch, err)
			}
			return SyncResult{}, fmt.Errorf("切换到同步分支 %s 失败: %w", branch, err)
		}
	}
	if _, err := run(dir, "pull", "--rebase", "--autostash", "origin", branch); err != nil {
		if conflictErr := pullConflict(dir, branch); conflictErr != nil {
			return SyncResult{}, conflictErr
		}
		return SyncResult{}, fmt.Errorf("拉取远程分支 %s 失败: %w", branch, err)
	}
	if conflictErr := pullConflict(dir, branch); conflictErr != nil {
		return SyncResult{}, conflictErr
	}
	head := ""
	if out, err := run(dir, "rev-parse", "--short", "HEAD"); err == nil {
		head = strings.TrimSpace(out)
	}
	return SyncResult{Branch: branch, Commit: head}, nil
}

// Push 推送当前分支到 origin。要求本地工作树干净，本地先提交再推送。
func Push(dir, branch string) (SyncResult, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		if cur, err := CurrentBranch(dir); err == nil {
			branch = strings.TrimSpace(cur)
		}
		if branch == "" {
			branch = "main"
		}
	}
	if _, err := run(dir, "remote", "get-url", "origin"); err != nil {
		return SyncResult{}, fmt.Errorf("仓库未配置 origin 远程，无法推送: %w", err)
	}
	cur, curErr := CurrentBranch(dir)
	if curErr != nil || cur != branch {
		if err := CheckoutBranch(dir, branch); err != nil {
			if curErr == nil {
				return SyncResult{}, fmt.Errorf("当前分支为 %s，切换到同步分支 %s 失败: %w", cur, branch, err)
			}
			return SyncResult{}, fmt.Errorf("切换到同步分支 %s 失败: %w", branch, err)
		}
	}
	st, err := StatusOf(dir)
	if err != nil {
		return SyncResult{}, err
	}
	if !st.Clean {
		return SyncResult{}, fmt.Errorf("本地有未提交改动，请先点击「提交」再推送")
	}
	if _, err := run(dir, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return SyncResult{}, fmt.Errorf("本地仓库还没有提交，无法推送到远程分支 %s", branch)
	}
	if err := pushBranch(dir, branch); err != nil {
		return SyncResult{}, err
	}
	head := ""
	if out, err := run(dir, "rev-parse", "--short", "HEAD"); err == nil {
		head = strings.TrimSpace(out)
	}
	return SyncResult{Branch: branch, Commit: head}, nil
}

// pullConflict 检查 pull 是否留下了未解决的冲突。git pull --rebase --autostash
// 在自动暂存恢复冲突时可能仍以 0 退出，所以不能只看命令退出码。
func pullConflict(dir, branch string) error {
	conflict, err := unmergedFiles(dir)
	if err != nil {
		return err
	}
	if !conflict {
		return nil
	}
	return fmt.Errorf("拉取远程分支 %s 时发生冲突，请先在命令行 git 中解决冲突（git status 查看，解决后 git add，并按提示完成 rebase / commit），再重试；自动暂存的本地改动可用 git stash list 查看", branch)
}

func unmergedFiles(dir string) (bool, error) {
	out, err := run(dir, "ls-files", "-u")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

func pushBranch(dir, branch string) error {
	if _, err := run(dir, "push", "-u", "origin", branch); err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "non-fast-forward") || strings.Contains(msg, "fetch first") || strings.Contains(msg, "rejected") {
			return fmt.Errorf("推送分支 %s 被拒绝：远端已有新提交，请先拉取远程更新并解决冲突后再推送: %w", branch, err)
		}
		return fmt.Errorf("推送分支 %s 失败: %w", branch, err)
	}
	return nil
}

// CheckoutBranchFromRemote 用于「本地还没有提交、但远端分支已存在」的关联场景：
// 先拉取 origin/branch，再基于它建立并检出本地分支。
//
// 本地与远端同名的未跟踪文件不会丢：检出前会临时备份，检出后恢复（本地内容优先），
// 这样本地未跟踪的 collections.json / environments.json 可以随后被 Sync 提交。
// 本地仓库已经包含提交时拒绝执行，避免用 -B 覆盖本地历史；目录/祖先路径冲突也会直接报错。
func CheckoutBranchFromRemote(dir, branch string) error {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return fmt.Errorf("分支名不能为空")
	}
	has, err := HasCommits(dir)
	if err != nil {
		return err
	}
	if has {
		return fmt.Errorf("本地仓库已有提交，无法基于远端分支 %s 重新建立本地分支", branch)
	}
	remoteRef := "origin/" + branch
	if _, err := run(dir, "fetch", "--no-tags", "origin", "+refs/heads/"+branch+":refs/remotes/"+remoteRef); err != nil {
		return err
	}
	out, err := run(dir, "ls-tree", "-r", "--name-only", remoteRef)
	if err != nil {
		return err
	}
	var remoteFiles []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimRight(line, "\r"); line != "" {
			remoteFiles = append(remoteFiles, line)
		}
	}

	// 找出本地已存在、且会与远端文件同路径冲突的文件。
	type backupFile struct {
		local string
		saved string
	}
	var backups []backupFile
	for _, rel := range remoteFiles {
		if err := checkLocalAncestors(dir, rel); err != nil {
			return err
		}
		local := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Lstat(local)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("检查本地文件 %s 失败: %w", local, err)
		}
		if info.IsDir() {
			return fmt.Errorf("本地目录 %s 与远端文件 %s 冲突，请先移走后重试", local, rel)
		}
		backups = append(backups, backupFile{local: local})
	}
	restoreAll := func() error { return nil }
	if len(backups) > 0 {
		gitDirOut, err := run(dir, "rev-parse", "--git-dir")
		if err != nil {
			return err
		}
		gitDir := strings.TrimSpace(gitDirOut)
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(dir, gitDir)
		}
		backupRoot, err := os.MkdirTemp(filepath.Clean(gitDir), "easypostman-link-")
		if err != nil {
			return fmt.Errorf("创建本地文件备份目录失败: %w", err)
		}
		// 逐个移走冲突文件；任何一步失败都回滚已移动的文件。
		moved := 0
		for i := range backups {
			saved := filepath.Join(backupRoot, fmt.Sprintf("file-%d", i))
			if err := os.Rename(backups[i].local, saved); err != nil {
				for j := moved - 1; j >= 0; j-- {
					_ = os.MkdirAll(filepath.Dir(backups[j].local), 0o755)
					_ = os.Rename(backups[j].saved, backups[j].local)
				}
				_ = os.RemoveAll(backupRoot)
				return fmt.Errorf("备份本地文件 %s 失败: %w", backups[i].local, err)
			}
			backups[i].saved = saved
			moved++
		}
		restoreAll = func() error {
			var firstErr error
			for i := range backups {
				if backups[i].saved == "" {
					continue
				}
				// 检出后原路径可能是远端版本的文件；先移除再放回本地备份。
				if err := os.Remove(backups[i].local); err != nil && !errors.Is(err, os.ErrNotExist) {
					if firstErr == nil {
						firstErr = fmt.Errorf("恢复本地文件 %s 失败（备份仍在 %s）: %w", backups[i].local, backups[i].saved, err)
					}
					continue
				}
				if err := os.MkdirAll(filepath.Dir(backups[i].local), 0o755); err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("恢复本地文件 %s 失败（备份仍在 %s）: %w", backups[i].local, backups[i].saved, err)
					}
					continue
				}
				if err := os.Rename(backups[i].saved, backups[i].local); err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("恢复本地文件 %s 失败（备份仍在 %s）: %w", backups[i].local, backups[i].saved, err)
					}
					continue
				}
				backups[i].saved = ""
			}
			if firstErr == nil {
				_ = os.RemoveAll(backupRoot)
			}
			return firstErr
		}
	}

	if _, err := run(dir, "checkout", "-B", branch, remoteRef); err != nil {
		if restoreErr := restoreAll(); restoreErr != nil {
			return fmt.Errorf("%v；同时恢复本地文件失败: %v", err, restoreErr)
		}
		return err
	}
	if err := restoreAll(); err != nil {
		return err
	}
	return nil
}

// checkLocalAncestors 检查远端相对路径的各级父目录：若本地同名路径是普通文件/符号链接，
// 检出时无法同时保留目录与文件，直接报错让用户先处理，避免静默覆盖。
func checkLocalAncestors(dir, rel string) error {
	parts := strings.Split(filepath.Clean(filepath.FromSlash(rel)), string(filepath.Separator))
	cur := dir
	for _, part := range parts[:len(parts)-1] {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("检查本地路径 %s 失败: %w", cur, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("本地文件 %s 与远端目录冲突，请先移走后重试", cur)
		}
	}
	return nil
}
