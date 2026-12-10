// Package vars 处理 {{name}} 形式的变量替换。
package vars

import "strings"

// Resolve 把 s 里的 {{key}} 替换成 scope 里的值或内置动态变量的值。
//
// 优先级：scope（用户/集合/环境变量） > 内置动态函数（$timestamp 等） >
// 原样保留。找不到的占位符原样保留，让用户能一眼看出哪个变量没定义，
// 而不是被替换成空串。注意不能因 scope 为空就跳过：动态变量不依赖 scope。
func Resolve(s string, scope map[string]string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))

	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			b.WriteString(s)
			break
		}
		end := strings.Index(s[start:], "}}")
		if end < 0 {
			b.WriteString(s)
			break
		}
		end += start

		b.WriteString(s[:start])
		key := strings.TrimSpace(s[start+2 : end])
		if v, ok := scope[key]; ok {
			b.WriteString(v)
		} else if v, ok := DynamicValue(key); ok {
			b.WriteString(v)
		} else {
			b.WriteString(s[start : end+2]) // 原样保留
		}
		s = s[end+2:]
	}
	return b.String()
}
