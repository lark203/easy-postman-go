package perfplan

import (
	"os"
	"path/filepath"
	"testing"

	"easy-postman-go/internal/model"
)

func TestSaveLoadScenarioRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := Plan{Groups: []Group{{
		ID: "g1", Name: "用户组 1", Enabled: true,
		Mode: "阶梯加压", Concurrency: "40", Execution: ExecutionLoops, Loops: "5",
		Duration: "30", Steps: "6", Baseline: "10", Timeout: "15", ThinkMS: "50",
		Requests: []Request{{
			ID: "r1", SourceID: "src-1", Name: "登录", Enabled: true, TimerMS: "100",
			Assertion: "pm.test('ok', function () {});",
			Request:   model.Request{ID: "r1", Name: "登录", Method: "POST", URL: "https://api.test/login"},
		}},
	}}}
	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := Load(dir)
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if len(got.Groups) != 1 {
		t.Fatalf("用户组数量 = %d", len(got.Groups))
	}
	g := got.Groups[0]
	if g.Name != want.Groups[0].Name || g.Execution != ExecutionLoops || g.Loops != "5" ||
		g.Mode != "阶梯加压" || g.Concurrency != "40" || g.Steps != "6" || g.ThinkMS != "50" {
		t.Errorf("用户组配置读回不一致: %+v", g)
	}
	if len(g.Requests) != 1 || g.Requests[0].SourceID != "src-1" ||
		g.Requests[0].TimerMS != "100" || g.Requests[0].Assertion != "pm.test('ok', function () {});" ||
		g.Requests[0].Request.URL != "https://api.test/login" {
		t.Errorf("请求副本读回不一致: %+v", g.Requests)
	}
	if got.SavedAt.IsZero() {
		t.Errorf("保存时间未记录")
	}
}

func TestLoadLegacySingleGroup(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".easypostman"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"mode":"固定线程数","concurrency":"20","duration":"10","timeout":"30","thinkMs":"0"}`
	if err := os.WriteFile(filepath.Join(dir, ".easypostman", FileName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Load(dir)
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if len(got.Groups) != 1 || got.Groups[0].Concurrency != "20" || got.Groups[0].Duration != "10" {
		t.Errorf("旧版单组计划未迁移: %+v", got.Groups)
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	if _, ok, err := Load(t.TempDir()); err != nil || ok {
		t.Fatalf("没有计划时应返回 ok=false, err=nil: ok=%v err=%v", ok, err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".easypostman"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".easypostman", FileName), []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Load(dir); err == nil || ok {
		t.Fatalf("损坏文件应报错且 ok=false: ok=%v err=%v", ok, err)
	}
}
