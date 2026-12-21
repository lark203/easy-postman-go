// Package toolkit 提供「工具集」页面使用的纯计算逻辑。
//
// 这里的函数不读写界面状态、不落盘、不发网络请求，便于单元测试与后续复用。
package toolkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// FormatJSON 校验并格式化 JSON。使用 json.Indent 而不是反序列化后再编码，
// 以保留原始数字精度、键顺序与字符串转义。
func FormatJSON(input, indent string) (string, error) {
	input = strings.TrimSpace(input)
	if err := ValidateJSON(input); err != nil {
		return "", err
	}
	if indent == "" {
		indent = "  "
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(input), "", indent); err != nil {
		return "", wrapJSONError(input, err)
	}
	return buf.String(), nil
}

// MinifyJSON 校验并压缩 JSON，保留原始数字与键顺序。
func MinifyJSON(input string) (string, error) {
	input = strings.TrimSpace(input)
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(input)); err != nil {
		return "", wrapJSONError(input, err)
	}
	return buf.String(), nil
}

// ValidateJSON 校验 JSON 语法；失败时返回带行列号的错误。
func ValidateJSON(input string) error {
	input = strings.TrimSpace(input)
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(input)); err != nil {
		return wrapJSONError(input, err)
	}
	return nil
}

// wrapJSONError 把 encoding/json 的字节偏移换算为行列号。
func wrapJSONError(input string, err error) error {
	offset := 0
	if se, ok := err.(*json.SyntaxError); ok {
		offset = int(se.Offset) - 1
	}
	line, col := lineColumnAt(input, offset)
	return fmt.Errorf("JSON 语法错误（第 %d 行第 %d 列）: %s", line, col, err.Error())
}

// lineColumnAt 按字节偏移计算从 1 开始的行列号；列按字符而不是字节计数。
func lineColumnAt(s string, offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(s) {
		offset = len(s)
	}
	prefix := s[:offset]
	line := 1 + strings.Count(prefix, "\n")
	lineStart := strings.LastIndexByte(prefix, '\n') + 1
	col := utf8.RuneCountInString(prefix[lineStart:]) + 1
	return line, col
}
