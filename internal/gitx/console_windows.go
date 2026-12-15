//go:build windows

package gitx

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideConsole 让 git 子进程不创建或继承控制台窗口。GUI 版本用 go build -H windowsgui
// 启动时，如果直接 exec git，Windows 会额外弹出一个黑色命令提示符窗口；这里同时使用
// CREATE_NO_WINDOW 与 HideWindow，避免同步、克隆、拉取、推送时反复弹窗。
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
