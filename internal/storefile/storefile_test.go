package storefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPath(t *testing.T) {
	got := Path("/ws", "history.json")
	want := filepath.Join("/ws", ".easypostman", "history.json")
	if got != want {
		t.Errorf("Path = %q, 期望 %q", got, want)
	}
}

func TestEnsureCreatesDir(t *testing.T) {
	dir := t.TempDir()
	got := Ensure(dir, "globals.json")
	if filepath.Dir(got) != filepath.Join(dir, DirName) {
		t.Errorf("路径不在运行时目录: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName)); err != nil {
		t.Errorf("运行时目录未创建: %v", err)
	}
}

// 旧版本把 history/cookies/globals 写在根目录，升级后要自动搬到子目录。
func TestEnsureMigratesLegacy(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "history.json")
	want := []byte(`{"cap":500,"entries":[]}`)
	if err := os.WriteFile(legacy, want, 0o644); err != nil {
		t.Fatal(err)
	}

	got := Ensure(dir, "history.json")
	if got != filepath.Join(dir, DirName, "history.json") {
		t.Fatalf("迁移后路径 = %q", got)
	}
	data, err := os.ReadFile(got)
	if err != nil || string(data) != string(want) {
		t.Errorf("迁移后内容不一致: %q err=%v", data, err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Error("迁移后旧文件应不存在")
	}
}

// 新位置已有文件时不能被旧文件覆盖。
func TestEnsureKeepsExistingNew(t *testing.T) {
	dir := t.TempDir()
	next := filepath.Join(dir, DirName, "globals.json")
	if err := os.MkdirAll(filepath.Dir(next), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "globals.json"), []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := Ensure(dir, "globals.json")
	data, err := os.ReadFile(got)
	if err != nil || string(data) != "new" {
		t.Errorf("新位置内容被覆盖: %q err=%v", data, err)
	}
}
