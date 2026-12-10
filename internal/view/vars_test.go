package view

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// varRanges 只标出完整的 {{名称}}，且 End 是开区间。
func TestVarRanges(t *testing.T) {
	color := ui.Hex("#7aa2f7")

	cases := []struct {
		name string
		in   string
		want [][2]int
	}{
		{"单变量前缀", "{{baseUrl}}/post", [][2]int{{0, 11}}},
		{"多变量", "{{host}}/a/{{id}}", [][2]int{{0, 8}, {11, 17}}},
		{"中文变量", "{{令牌}}/x", [][2]int{{0, 6}}},
		{"无变量", "https://example.com", nil},
		{"未闭合", "{{baseUrl/post", nil},
		{"空名称忽略", "{{}}/x", nil},
		{"单花括号", "{a}/{{b}}", [][2]int{{4, 9}}},
	}

	for _, c := range cases {
		got := varRanges(c.in, color)
		if len(got) != len(c.want) {
			t.Fatalf("%s: 区间数 = %d, 期望 %d (%+v)", c.name, len(got), len(c.want), got)
		}
		for i, w := range c.want {
			if got[i].Start != w[0] || got[i].End != w[1] {
				t.Errorf("%s: 第 %d 段 = %d..%d, 期望 %d..%d", c.name, i, got[i].Start, got[i].End, w[0], w[1])
			}
		}
	}
}
