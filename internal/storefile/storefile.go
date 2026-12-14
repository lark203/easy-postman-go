// Package storefile 统一工作区里「运行时文件」的位置。
//
// history / cookies / globals 是 Go 版新增的运行时文件，不属于 Java 版工作区格式
// （原版只有 collections.json 与 environments.json）。把它们收进
// <workspace>/.easypostman/，工作区根才能保持与原版 1:1，也方便整体 gitignore。
//
// 旧版本把这三个文件写在根目录，Ensure 会在首次打开时自动迁移，避免升级后丢历史 / Cookie。
package storefile

import (
	"os"
	"path/filepath"
)

// DirName 是运行时文件在工作区里的子目录名。
const DirName = ".easypostman"

// Path 返回运行时文件的新路径（不保证文件存在）。
func Path(workspaceDir, name string) string {
	return filepath.Join(workspaceDir, DirName, name)
}

// Ensure 创建运行时目录，并把旧位置（工作区根）的同名文件迁移过来，返回新路径。
//
// 新位置已有文件时不覆盖（可能是用户手动放的），旧文件保持原样；
// 迁移失败也不阻断启动，调用方按「文件不存在」处理即可。
func Ensure(workspaceDir, name string) string {
	if workspaceDir == "" {
		// 没有工作区目录（测试里直接构造 Workspace）时不加子目录，
		// 否则会在进程当前目录下凭空创建 .easypostman/。
		return name
	}
	next := Path(workspaceDir, name)
	_ = os.MkdirAll(filepath.Dir(next), 0o755)
	if _, err := os.Stat(next); err == nil {
		return next
	}

	legacy := filepath.Join(workspaceDir, name)
	if _, err := os.Stat(legacy); err != nil {
		return next
	}
	if err := os.Rename(legacy, next); err == nil {
		return next
	}
	// 跨盘或被占用时退化为「复制 + 删除」。
	if data, err := os.ReadFile(legacy); err == nil {
		if os.WriteFile(next, data, 0o644) == nil {
			_ = os.Remove(legacy)
		}
	}
	return next
}
