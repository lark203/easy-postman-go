package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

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

func openTest(t *testing.T, cap int) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), cap)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

// 写盘后重新打开，记录仍在且顺序为最新在前。
func TestAppendPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, DefaultCap)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	for i := 0; i < 3; i++ {
		if err := s.Append(Entry{
			Time:   base.Add(time.Duration(i) * time.Minute),
			Method: "GET", URL: fmt.Sprintf("https://x.test/%d", i), Status: 200 + i,
			DurationMs: int64(i + 1), Size: int64(100 * i),
			ReqHeaders: []KV{{Key: "X-Test", Value: fmt.Sprint(i)}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	re, err := Open(dir, DefaultCap)
	if err != nil {
		t.Fatal(err)
	}
	all := re.All()
	if len(all) != 3 {
		t.Fatalf("重启后条数 = %d，期望 3", len(all))
	}
	for i, e := range all {
		wantURL := fmt.Sprintf("https://x.test/%d", 2-i)
		if e.URL != wantURL {
			t.Errorf("第 %d 条 URL = %q，期望 %q（最新在前）", i, e.URL, wantURL)
		}
	}
	if all[0].ReqHeaders[0].Value != "2" {
		t.Error("请求头未随记录持久化")
	}

	// 原子写不应留下临时文件。
	if _, err := os.Stat(storefile.Path(dir, FileName+".tmp")); !os.IsNotExist(err) {
		t.Error("写盘后残留 .tmp 文件")
	}
	// 落盘结构带 cap 与 entries（运行时文件在 .easypostman/ 下）。
	raw, _ := os.ReadFile(storefile.Path(dir, FileName))
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("落盘不是合法 JSON: %v", err)
	}
	if f.Cap != DefaultCap || len(f.Entries) != 3 {
		t.Errorf("落盘结构不对: cap=%d len=%d", f.Cap, len(f.Entries))
	}
}

// 100 个并发 Append 后条数与按时间降序的顺序都正确。
func TestConcurrentAppendOrder(t *testing.T) {
	s := openTest(t, 0) // 不限，专门验证顺序
	base := time.Now().Add(-time.Hour).UTC()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = s.Append(Entry{
				Time:   base.Add(time.Duration(i) * time.Millisecond),
				Method: "GET", URL: fmt.Sprintf("https://x.test/%03d", i), Status: 200,
			})
		}(i)
	}
	wg.Wait()

	all := s.All()
	if len(all) != 100 {
		t.Fatalf("并发后条数 = %d，期望 100", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Time.Before(all[i].Time) {
			t.Fatalf("顺序错乱：第 %d 条 %v 早于第 %d 条 %v", i-1, all[i-1].Time, i, all[i].Time)
		}
	}
	if all[0].URL != "https://x.test/099" || all[99].URL != "https://x.test/000" {
		t.Errorf("首尾不对: %q / %q", all[0].URL, all[99].URL)
	}
}

// 超出上限按时间裁剪最旧，且 cap 持久化。
func TestCapTrimsOldest(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 10)
	base := time.Now().Add(-time.Hour).UTC()
	for i := 0; i < 25; i++ {
		_ = s.Append(Entry{Time: base.Add(time.Duration(i) * time.Minute), Method: "GET",
			URL: fmt.Sprintf("https://x.test/%02d", i), Status: 200})
	}
	if got := s.Len(); got != 10 {
		t.Fatalf("条数 = %d，期望 10", got)
	}
	all := s.All()
	if all[0].URL != "https://x.test/24" || all[9].URL != "https://x.test/15" {
		t.Errorf("裁剪掉的不是最旧: 首=%q 尾=%q", all[0].URL, all[9].URL)
	}
	re, _ := Open(dir, DefaultCap)
	if re.Cap() != 10 {
		t.Errorf("重启后 cap = %d，期望 10", re.Cap())
	}
	if re.Len() != 10 {
		t.Errorf("重启后条数 = %d", re.Len())
	}
}

// 修改上限后立即生效（下一次 Append 也按新上限裁剪）。
func TestSetCapTakesEffectImmediately(t *testing.T) {
	s := openTest(t, 0)
	base := time.Now().Add(-time.Hour).UTC()
	for i := 0; i < 150; i++ {
		_ = s.Append(Entry{Time: base.Add(time.Duration(i) * time.Second), Method: "GET",
			URL: fmt.Sprintf("https://x.test/%03d", i), Status: 200})
	}
	if s.Len() != 150 {
		t.Fatalf("不限时条数 = %d", s.Len())
	}
	if err := s.SetCap(100); err != nil {
		t.Fatal(err)
	}
	if s.Len() != 100 {
		t.Errorf("SetCap 后条数 = %d，期望 100", s.Len())
	}
	_ = s.Append(Entry{Time: base.Add(200 * time.Second), Method: "GET", URL: "https://x.test/new", Status: 201})
	if s.Len() != 100 {
		t.Errorf("新增后条数 = %d，期望仍为 100", s.Len())
	}
	if s.All()[0].URL != "https://x.test/new" {
		t.Error("最新一条被误裁")
	}
}

// 文件损坏不影响启动：回退空列表、给出提示、原文件另存、随后可正常写入。
func TestCorruptFileFallback(t *testing.T) {
	dir := t.TempDir()
	path := writeStoreFile(t, dir, FileName, []byte(`{"entries": [ 坏掉了`))
	s, err := Open(dir, DefaultCap)
	if err != nil {
		t.Fatalf("损坏文件不应导致启动失败: %v", err)
	}
	if s.Len() != 0 {
		t.Errorf("应回退空列表，实际 %d 条", s.Len())
	}
	if s.Warning() == "" {
		t.Error("缺少损坏提示")
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Error("原损坏文件未另存")
	}
	if err := s.Append(Entry{Time: time.Now(), Method: "GET", URL: "https://x.test/ok", Status: 200}); err != nil {
		t.Fatalf("损坏后无法写入: %v", err)
	}
	re, err := Open(dir, DefaultCap)
	if err != nil || re.Len() != 1 {
		t.Errorf("恢复后重新打开不对: len=%d err=%v", re.Len(), err)
	}
}

// 兼容纯数组写法（外部工具或早期版本）。
func TestOpenAcceptsPlainArray(t *testing.T) {
	dir := t.TempDir()
	raw := `[{"id":"a","time":"2026-01-01T00:00:00Z","method":"GET","url":"https://x.test","status":200}]`
	writeStoreFile(t, dir, FileName, []byte(raw))
	s, err := Open(dir, DefaultCap)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 1 || s.All()[0].ID != "a" {
		t.Errorf("纯数组未读回: %+v", s.All())
	}
}

func TestDeleteAndClear(t *testing.T) {
	s := openTest(t, DefaultCap)
	for i := 0; i < 3; i++ {
		_ = s.Append(Entry{Time: time.Now().Add(time.Duration(i) * time.Minute), Method: "GET",
			URL: fmt.Sprintf("https://x.test/%d", i), Status: 200})
	}
	all := s.All()
	ok, err := s.Delete(all[1].ID)
	if err != nil || !ok {
		t.Fatalf("Delete: ok=%v err=%v", ok, err)
	}
	if s.Len() != 2 {
		t.Errorf("删除后条数 = %d", s.Len())
	}
	if ok, _ := s.Delete("不存在"); ok {
		t.Error("删除不存在的 ID 不应报告命中")
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if s.Len() != 0 {
		t.Errorf("清空后条数 = %d", s.Len())
	}
	// s.Path() 是 <工作区>/.easypostman/history.json，向上两级才是工作区根。
	re, _ := Open(filepath.Dir(filepath.Dir(s.Path())), DefaultCap)
	if re.Len() != 0 {
		t.Error("清空未落盘")
	}
}

// 搜索 / 方法 / 状态段三个条件可以组合生效。
func TestFilterCombinations(t *testing.T) {
	now := time.Now().UTC()
	entries := []Entry{
		{Method: "GET", URL: "https://api.test/users", Status: 200},
		{Method: "POST", URL: "https://api.test/users", Status: 404},
		{Method: "GET", URL: "https://api.test/orders", Status: 500},
		{Method: "DELETE", URL: "https://api.test/users/1", Status: 0, Error: "connection refused"},
		{Method: "PUT", URL: "https://cdn.test/assets", Status: 302},
	}
	tests := []struct {
		name string
		f    Filter
		want int
	}{
		{"全部", Filter{}, 5},
		{"URL 子串", Filter{Query: "users"}, 3},
		{"URL 忽略大小写", Filter{Query: "API.TEST/ORDERS"}, 1},
		{"方法", Filter{Method: "get"}, 2},
		{"2xx", Filter{Status: "2xx"}, 1},
		{"3xx", Filter{Status: "3xx"}, 1},
		{"4xx", Filter{Status: "4xx"}, 1},
		{"5xx", Filter{Status: "5xx"}, 1},
		{"失败", Filter{Status: "失败"}, 1},
		{"组合", Filter{Query: "users", Method: "GET", Status: "2xx"}, 1},
		{"组合无结果", Filter{Query: "users", Method: "POST", Status: "5xx"}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := 0
			for _, e := range entries {
				if tc.f.Match(e) {
					got++
				}
			}
			if got != tc.want {
				t.Errorf("命中 %d 条，期望 %d", got, tc.want)
			}
		})
	}

	// 也验证 ToFilter 对「全部」文案的归一化，以及 List 真的过滤。
	s := openTest(t, DefaultCap)
	for i, e := range entries {
		e.Time = now.Add(time.Duration(i) * time.Second)
		_ = s.Append(e)
	}
	if got := len(s.List(ToFilter("users", "全部方法", "2xx"))); got != 1 {
		t.Errorf("ToFilter+List 命中 %d 条，期望 1", got)
	}
	_ = now
}
