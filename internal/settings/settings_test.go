package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func TestOpenMissingReturnsEmpty(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().Dark != nil || s.Get().RailLabels != nil {
		t.Error("缺省应为空设置（未设置项保持默认）")
	}
}

func TestSaveAndOpenRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Data{
		Dark: boolPtr(true), RailLabels: boolPtr(false),
		LayoutSide: boolPtr(true), ConsoleOpen: boolPtr(true),
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".easypostman", FileName)); err != nil {
		t.Fatalf("settings.json 不在运行时目录: %v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.Get()
	if got.Dark == nil || !*got.Dark ||
		got.RailLabels == nil || *got.RailLabels ||
		got.LayoutSide == nil || !*got.LayoutSide ||
		got.ConsoleOpen == nil || !*got.ConsoleOpen {
		t.Fatalf("往返不一致: %+v", got)
	}
}

func TestOpenCorruptReturnsEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".easypostman"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".easypostman", FileName), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("损坏文件不应阻断启动: %v", err)
	}
	if s.Get().Dark != nil {
		t.Error("损坏时应回退空设置")
	}
}
