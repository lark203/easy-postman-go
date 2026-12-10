package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// varSpans 只标出完整的 {{名称}}，End 是开区间，名称按 rune 取。
func TestVarSpans(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		spans []varSpan
	}{
		{"单变量前缀", "{{baseUrl}}/post", []varSpan{{0, 11, "baseUrl"}}},
		{"多变量", "{{host}}/a/{{id}}", []varSpan{{0, 8, "host"}, {11, 17, "id"}}},
		{"中文变量", "{{令牌}}/x", []varSpan{{0, 6, "令牌"}}},
		{"无变量", "https://example.com", nil},
		{"未闭合", "{{baseUrl/post", nil},
		{"空名称忽略", "{{}}/x", nil},
		{"单花括号", "{a}/{{b}}", []varSpan{{4, 9, "b"}}},
	}

	for _, c := range cases {
		got := varSpans(c.in)
		if len(got) != len(c.spans) {
			t.Fatalf("%s: 段数 = %d, 期望 %d (%+v)", c.name, len(got), len(c.spans), got)
		}
		for i, want := range c.spans {
			if got[i] != want {
				t.Errorf("%s: 第 %d 段 = %+v, 期望 %+v", c.name, i, got[i], want)
			}
		}
	}
}

// 有变量时 varRanges 产出对应数量的着色区间。
func TestVarRangesCount(t *testing.T) {
	if got := varRanges("{{a}}/{{b}}", ui.Hex("#79c0ff")); len(got) != 2 {
		t.Errorf("区间数 = %d, 期望 2", len(got))
	}
	if got := varRanges("no vars", ui.Hex("#79c0ff")); len(got) != 0 {
		t.Errorf("无变量应为 0 段，实际 %d", len(got))
	}
}

// 悬浮提示要给出环境变量名与取值；未定义的也要点名。
func TestVarHover(t *testing.T) {
	// 用临时工作区自造环境，绝不打开仓库里的 testdata fixture：
	// New() 会按 ws.Dir 初始化 history / cookies / globals 存储，
	// 直接指向真实目录会让测试把演示工作区写脏。
	ws := tempWS(t)
	ws.Environments = []model.Environment{{
		ID: "e1", Name: "演示环境", Active: true,
		Variables: []model.KV{{Enabled: true, Key: "baseUrl", Value: "https://httpbingo.org"}},
	}}
	app := New(ws)

	tip := app.varHover("{{baseUrl}}/get")
	if !strings.Contains(tip, "环境变量 baseUrl = https://httpbingo.org") {
		t.Errorf("提示内容不对：%q", tip)
	}

	tip = app.varHover("{{nope}}/x")
	if !strings.Contains(tip, "未定义") {
		t.Errorf("未定义变量应标注：%q", tip)
	}

	if tip := app.varHover("/no-vars"); tip != "" {
		t.Errorf("无变量不应有提示：%q", tip)
	}
}
