package workspaces

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
