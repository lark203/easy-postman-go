package view

import (
	"fmt"
	"strings"
)

// varHover 是输入框的悬浮提示：把里面每个 {{名称}} 解析成「环境变量 名 = 值」。
// 未定义的变量也列出来，避免用户以为拼错了却看不到反馈。
func (a *App) varHover(text string) string {
	spans := varSpans(text)
	if len(spans) == 0 {
		return ""
	}
	scope := a.activeVariables()
	seen := map[string]bool{}
	lines := make([]string, 0, len(spans))
	for _, sp := range spans {
		if seen[sp.Name] {
			continue
		}
		seen[sp.Name] = true
		if v, ok := scope[sp.Name]; ok {
			lines = append(lines, fmt.Sprintf("环境变量 %s = %s", sp.Name, v))
		} else {
			lines = append(lines, fmt.Sprintf("环境变量 %s（未定义）", sp.Name))
		}
	}
	return strings.Join(lines, "\n")
}
