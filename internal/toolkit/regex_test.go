package toolkit

import (
	"strings"
	"testing"
)

func TestRegexMatchesGroupsAndPositions(t *testing.T) {
	input := "中文 a@x.com\nb@y.com"
	matches, err := RegexMatches(`(\w+)@(\w+)\.com`, input, RegexOptions{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("匹配数量 = %d: %+v", len(matches), matches)
	}
	if matches[0].Text != "a@x.com" || matches[0].Line != 1 || matches[0].Column != 4 {
		t.Errorf("第一个匹配位置错误: %+v", matches[0])
	}
	if len(matches[0].Groups) != 2 || matches[0].Groups[0].Text != "a" || matches[0].Groups[1].Text != "x" {
		t.Errorf("捕获组错误: %+v", matches[0].Groups)
	}
	if matches[1].Line != 2 || matches[1].Column != 1 {
		t.Errorf("第二个匹配位置错误: %+v", matches[1])
	}
	first, err := RegexMatches(`(\w+)@(\w+)\.com`, input, RegexOptions{})
	if err != nil || len(first) != 1 {
		t.Errorf("All=false 应只返回首个匹配: %+v, %v", first, err)
	}
}

func TestRegexFlagsAndLookahead(t *testing.T) {
	matches, err := RegexMatches(`^b`, "a\nb", RegexOptions{Multiline: true})
	if err != nil || len(matches) != 1 || matches[0].Line != 2 || matches[0].Column != 1 {
		t.Errorf("多行标志失败: %+v, %v", matches, err)
	}
	if matches, err := RegexMatches(`a.b`, "a\nb", RegexOptions{Singleline: true}); err != nil || len(matches) != 1 {
		t.Errorf("单行标志失败: %+v, %v", matches, err)
	}
	if matches, err := RegexMatches(`a.b`, "a\nb", RegexOptions{}); err != nil || len(matches) != 0 {
		t.Errorf("默认 . 不应匹配换行: %+v, %v", matches, err)
	}
	if matches, err := RegexMatches(`ABC`, "abc", RegexOptions{IgnoreCase: true}); err != nil || len(matches) != 1 {
		t.Errorf("忽略大小写失败: %+v, %v", matches, err)
	}
	if matches, err := RegexMatches(`foo(?=bar)`, "foobar", RegexOptions{}); err != nil || len(matches) != 1 || matches[0].Text != "foo" {
		t.Errorf("环视匹配失败: %+v, %v", matches, err)
	}
	if matches, err := RegexMatches(`(?<word>\w+)`, "abc", RegexOptions{}); err != nil || len(matches) != 1 ||
		len(matches[0].Groups) != 1 || matches[0].Groups[0].Name != "word" {
		t.Errorf("命名捕获组失败: %+v, %v", matches, err)
	}
	unmatched, err := RegexMatches(`(a)?b`, "b", RegexOptions{})
	if err != nil || len(unmatched) != 1 {
		t.Fatalf("可选捕获组匹配失败: %+v, %v", unmatched, err)
	}
	if len(unmatched[0].Groups) != 1 || unmatched[0].Groups[0].Matched || unmatched[0].Groups[0].Text != "" {
		t.Errorf("未参与的捕获组应标记为未匹配: %+v", unmatched[0].Groups)
	}
}

func TestRegexReplace(t *testing.T) {
	input := "a@x.com b@y.com"
	got, count, err := RegexReplace(`(\w+)@(\w+)\.com`, input, `$2:$1`, RegexOptions{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if got != "x:a y:b" || count != 2 {
		t.Errorf("替换全部结果 = %q, 次数 = %d", got, count)
	}
	got, count, err = RegexReplace(`(\w+)@(\w+)\.com`, input, `$2:$1`, RegexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got != "x:a b@y.com" || count != 1 {
		t.Errorf("替换首个结果 = %q, 次数 = %d", got, count)
	}
	got, count, err = RegexReplace(`xyz`, input, "Z", RegexOptions{All: true})
	if err != nil || got != input || count != 0 {
		t.Errorf("无匹配替换 = %q, 次数 = %d, %v", got, count, err)
	}
}

func TestRegexErrors(t *testing.T) {
	if _, err := RegexMatches("", "x", RegexOptions{}); err == nil {
		t.Error("空表达式应报错")
	}
	if _, err := RegexMatches("(", "x", RegexOptions{}); err == nil || !strings.Contains(err.Error(), "正则表达式错误") {
		t.Errorf("非法表达式错误信息 = %v", err)
	}
}
