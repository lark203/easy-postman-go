package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestRequestSettingsAndShortcutsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	follow, verify := false, true
	timeout := 45
	proxy := "http://127.0.0.1:7890"
	ignored := "0.2.0"
	want := Data{
		ReqFollowRedirects: &follow, ReqVerifyTLS: &verify,
		ReqTimeoutSec: &timeout, ReqProxy: &proxy,
		Shortcuts:      map[string]string{"tab.save": "cmd+alt+s"},
		IgnoredVersion: &ignored,
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.Get()
	if got.ReqFollowRedirects == nil || *got.ReqFollowRedirects ||
		got.ReqVerifyTLS == nil || !*got.ReqVerifyTLS ||
		got.ReqTimeoutSec == nil || *got.ReqTimeoutSec != 45 ||
		got.ReqProxy == nil || *got.ReqProxy != proxy {
		t.Fatalf("全局请求设置往返不一致: %+v", got)
	}
	if got.Shortcuts["tab.save"] != "cmd+alt+s" {
		t.Errorf("快捷键未持久化: %+v", got.Shortcuts)
	}
	if got.IgnoredVersion == nil || *got.IgnoredVersion != "0.2.0" {
		t.Errorf("忽略版本未持久化: %+v", got.IgnoredVersion)
	}

	// MarkUpdateChecked 单独更新检查时间（不动其它字段）。
	checkedAt := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	if err := s2.MarkUpdateChecked(checkedAt); err != nil {
		t.Fatal(err)
	}
	s3, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s3.Get(); got.LastUpdateCheck == nil || !got.LastUpdateCheck.Equal(checkedAt) {
		t.Errorf("最近更新检查时间未持久化: %+v", got.LastUpdateCheck)
	} else if got.Shortcuts["tab.save"] != "cmd+alt+s" {
		t.Errorf("单独记录检查时间不应清掉其它设置: %+v", got.Shortcuts)
	}
}
