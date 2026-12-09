// Package gitx 用系统 git 命令管理工作区仓库。
//
// 不引入 go-git：工作区场景只需要 init / status / add / commit / log，
// 交给用户已装好的 git 更可靠（凭据、SSH、LFS、hooks 全部复用系统配置）。
package gitx

import (
	"fmt"
	"os/exec"
	"strings"
)

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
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
