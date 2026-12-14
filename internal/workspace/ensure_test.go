package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCreatesEmptyWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "ws")
	created, err := Ensure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Error("首次 Ensure 应报告新建")
	}
	if _, err := os.Stat(filepath.Join(dir, "collections.json")); err != nil {
		t.Errorf("collections.json 未创建: %v", err)
	}
	ws, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws.Collections) != 0 {
		t.Errorf("新工作区应为空: %d", len(ws.Collections))
	}

	created2, err := Ensure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if created2 {
		t.Error("已存在的工作区不应报告新建")
	}
}

// 已有工作区不能被 Ensure 覆盖。
func TestEnsureKeepsExistingData(t *testing.T) {
	dir := t.TempDir()
	raw := `[{"type":"group","id":"g","name":"保留"}]`
	if err := os.WriteFile(filepath.Join(dir, "collections.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err := Ensure(dir)
	if err != nil || created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "collections.json"))
	if string(data) != raw {
		t.Error("已有数据被覆盖")
	}
}
