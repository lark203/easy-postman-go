//go:build windows

package gitx

import (
	"os/exec"
	"testing"
)

func TestHideConsoleSetsWindowsProcessFlags(t *testing.T) {
	cmd := exec.Command("git", "--version")
	hideConsole(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("hideConsole 未设置 SysProcAttr")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Error("hideConsole 应设置 HideWindow")
	}
	if cmd.SysProcAttr.CreationFlags != createNoWindow {
		t.Errorf("CreationFlags = %#x, 期望 CREATE_NO_WINDOW", cmd.SysProcAttr.CreationFlags)
	}
}
