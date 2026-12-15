package functional

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	rows := []Row{
		{RequestID: "r-1", Selected: true},
		{RequestID: "r-2", Selected: false},
	}
	if err := s.Replace(rows); err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	s2 := Open(dir)
	got := s2.All()
	if len(got) != 2 {
		t.Fatalf("加载条数 = %d, 期望 2: %+v", len(got), got)
	}
	if got[0].RequestID != "r-1" || !got[0].Selected {
		t.Errorf("第一行 = %+v", got[0])
	}
	if got[1].RequestID != "r-2" || got[1].Selected {
		t.Errorf("第二行 = %+v", got[1])
	}
}

func TestStoreClear(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	if err := s.Replace([]Row{{RequestID: "r-1", Selected: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName, FileName)); err != nil {
		t.Fatalf("保存后文件应存在: %v", err)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("清空失败: %v", err)
	}
	if got := Open(dir).All(); len(got) != 0 {
		t.Fatalf("清空后加载 = %+v, 期望空", got)
	}
}

func TestStoreCorruptFallsBack(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, DirName)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, FileName), []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	if got := s.All(); len(got) != 0 {
		t.Fatalf("损坏文件应回退空, 得到 %+v", got)
	}
	if s.Warning() == "" {
		t.Error("损坏文件应给出警告")
	}
	if _, err := os.Stat(filepath.Join(p, FileName+".corrupt")); err != nil {
		t.Errorf("损坏文件应另存 .corrupt: %v", err)
	}
}
