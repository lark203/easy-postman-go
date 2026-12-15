package perfplan

import (
	"os"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := Plan{Mode: "阶梯加压", Concurrency: "40", Duration: "30", Steps: "6", Baseline: "10", Timeout: "15", ThinkMS: "50"}
	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := Load(dir)
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if got.Mode != want.Mode || got.Concurrency != want.Concurrency || got.Duration != want.Duration ||
		got.Steps != want.Steps || got.Baseline != want.Baseline || got.Timeout != want.Timeout || got.ThinkMS != want.ThinkMS {
		t.Errorf("读回参数不一致: got=%+v want=%+v", got, want)
	}
	if got.SavedAt.IsZero() {
		t.Errorf("保存时间未记录")
	}
}

func TestLoadMissing(t *testing.T) {
	_, ok, err := Load(t.TempDir())
	if err != nil || ok {
		t.Fatalf("没有计划时应返回 ok=false, err=nil: ok=%v err=%v", ok, err)
	}
}

func TestLoadCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/.easypostman", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/.easypostman/perf-plan.json", []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Load(dir); err == nil || ok {
		t.Fatalf("损坏文件应报错且 ok=false: ok=%v err=%v", ok, err)
	}
}
