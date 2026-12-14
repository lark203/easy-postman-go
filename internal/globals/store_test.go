package globals

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

// writeStoreFile 把内容写到运行时文件的新位置（.easypostman/ 下），自动建目录。
func writeStoreFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := storefile.Path(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenMissingFile(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 0 || s.Warning() != "" {
		t.Errorf("缺失文件应为空且无警告: len=%d warn=%q", s.Len(), s.Warning())
	}
}

func TestReplaceAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	want := []model.KV{
		{Enabled: true, Key: "g", Value: "global-1"},
		{Enabled: false, Key: "off", Value: "ignored"},
	}
	if err := s.Replace(want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storefile.Path(dir, globalsFile+".tmp")); !os.IsNotExist(err) {
		t.Error("原子写后不应残留 .tmp")
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Len() != 2 || s2.All()[0].Value != "global-1" {
		t.Errorf("重启后全局变量丢失: %+v", s2.All())
	}
	m := s2.Map()
	if m["g"] != "global-1" {
		t.Errorf("Map 缺少启用变量: %v", m)
	}
	if _, ok := m["off"]; ok {
		t.Error("禁用变量不应进 Map")
	}
}

// 兼容 {"variables":[...]} 写法（有些工具会这么导出）。
func TestOpenObjectShape(t *testing.T) {
	dir := t.TempDir()
	writeStoreFile(t, dir, globalsFile,
		[]byte(`{"variables":[{"enabled":true,"key":"g","value":"v","description":""}]}`))
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Map()["g"] != "v" {
		t.Errorf("对象写法未读回: %v", s.Map())
	}
}

func TestOpenCorruptFallsBack(t *testing.T) {
	dir := t.TempDir()
	path := writeStoreFile(t, dir, globalsFile, []byte(`{not json`))
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 0 {
		t.Error("损坏文件应回退空列表")
	}
	if s.Warning() == "" {
		t.Error("损坏文件应给出警告")
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Error("损坏内容应另存 .corrupt")
	}
}

func TestStoreConcurrent(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = s.Replace([]model.KV{{Enabled: true, Key: "k", Value: string(rune('a' + i))}})
			_ = s.Map()
			_ = s.All()
			_ = s.Len()
		}(i)
	}
	wg.Wait()
	if s.Len() != 1 {
		t.Errorf("并发 Replace 后行数 = %d, 期望 1", s.Len())
	}
}
