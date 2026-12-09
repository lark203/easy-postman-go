// Package vars 处理 {{name}} 形式的变量替换。
package vars

import "strings"

// Resolve 把 s 里的 {{key}} 替换成 scope 里的值。
//
// 与 Postman / EasyPostman 的行为保持一致：找不到的占位符原样保留，
// 让用户能一眼看出哪个变量没定义，而不是被替换成空串。
func Resolve(s string, scope map[string]string) string {
	if len(scope) == 0 || !strings.Contains(s, "{{") {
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
		} else {
			b.WriteString(s[start : end+2]) // 原样保留
		}
		s = s[end+2:]
	}
	return b.String()
}
