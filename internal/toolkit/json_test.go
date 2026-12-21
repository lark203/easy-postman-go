package toolkit

import (
	"strings"
	"testing"
)

func TestFormatJSONPreservesOrderAndNumbers(t *testing.T) {
	input := `{"b":1,"a":12345678901234567890}`
	got, err := FormatJSON(input, "  ")
	if err != nil {
		t.Fatalf("FormatJSON: %v", err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": 12345678901234567890\n}"
	if got != want {
		t.Errorf("格式化结果不对:\n%s\n期望:\n%s", got, want)
	}
	min, err := MinifyJSON(got)
	if err != nil {
		t.Fatalf("MinifyJSON: %v", err)
	}
	if min != input {
		t.Errorf("压缩结果 = %q, 期望 %q", min, input)
	}
}

func TestValidateJSONReportsLineAndColumn(t *testing.T) {
	err := ValidateJSON("{\n  \"a\": }")
	if err == nil {
		t.Fatal("缺少语法错误")
	}
	if !strings.Contains(err.Error(), "第 2 行") {
		t.Errorf("错误信息缺少行号: %v", err)
	}
	if !strings.Contains(err.Error(), "第") || !strings.Contains(err.Error(), "列") {
		t.Errorf("错误信息缺少行列号: %v", err)
	}
}

func TestJSONRejectsEmptyInput(t *testing.T) {
	if err := ValidateJSON("  "); err == nil {
		t.Fatal("空白输入应报错")
	}
}

func TestJSONErrorColumnCountsCharacters(t *testing.T) {
	err := ValidateJSON(`{"中文": }`)
	if err == nil {
		t.Fatal("缺少语法错误")
	}
	if !strings.Contains(err.Error(), "第 1 行第 8 列") {
		t.Errorf("中文后的列号应按字符计算: %v", err)
	}
}
