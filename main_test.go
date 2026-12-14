package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/view"
)

// 默认工作区必须落在用户数据目录，而不是仓库里的 testdata。
func TestDefaultWorkspaceDir(t *testing.T) {
	dir := defaultWorkspaceDir()
	if dir == "" || !strings.Contains(dir, "EasyPostman") {
		t.Errorf("默认工作区路径异常: %q", dir)
	}
	if strings.Contains(filepath.ToSlash(dir), "/testdata/") {
		t.Errorf("默认工作区不应指向仓库 testdata: %q", dir)
	}
}

// 首次启动会把演示工作区复制到默认目录，但只复制 collections/environments。
func TestSeedDemoWorkspace(t *testing.T) {
	dst := t.TempDir()
	seedDemoWorkspace(dst)
	if _, err := os.Stat(filepath.Join(dst, "collections.json")); err != nil {
		t.Fatalf("未复制 collections.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".easypostman")); !os.IsNotExist(err) {
		t.Error("运行时目录不应被复制")
	}
}

// 视图在无窗口环境下渲染，点击与输入都按真实用户路径走。
func TestViewRendersAndSelectsRequest(t *testing.T) {
	ws := tempWorkspace(t)
	app := view.New(ws)
	tt := ui.NewTester(app.View, 1280, 800)

	if !tt.HasText("示例集合") {
		t.Fatalf("侧边栏未渲染集合名，texts=%q", tt.Texts())
	}
	if err := tt.Click("POST JSON"); err != nil {
		t.Fatalf("点击请求节点失败: %v", err)
	}
	if app.URL() != "{{baseUrl}}/post" {
		t.Errorf("点击后 URL = %q, 期望 {{baseUrl}}/post", app.URL())
	}
	if app.Method() != "POST" {
		t.Errorf("点击后方法 = %q, 期望 POST", app.Method())
	}
}
