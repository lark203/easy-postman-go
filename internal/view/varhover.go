package view

import (
	"fmt"
	"strings"

	"easy-postman-go/internal/vars"
)

// varHover 是输入框的悬浮提示：把里面每个 {{名称}} 解析成「来源 名 = 值」。
//
// T5.3：来源按实际生效的优先级标注（集合 > 环境 > 全局），动态变量单独说明，
// 未定义的变量也列出来，避免用户以为拼错了却看不到反馈。
func (a *App) varHover(text string) string {
	spans := varSpans(text)
	if len(spans) == 0 {
		return ""
	}
	seen := map[string]bool{}
	lines := make([]string, 0, len(spans))
	for _, sp := range spans {
		if seen[sp.Name] {
			continue
		}
		seen[sp.Name] = true
		if vars.IsDynamic(sp.Name) {
			lines = append(lines, fmt.Sprintf("动态变量 %s（每次发送时生成）", sp.Name))
			continue
		}
		source, value, ok := a.varSource(sp.Name)
		if ok {
			lines = append(lines, fmt.Sprintf("%s %s = %s", source, sp.Name, value))
		} else {
			lines = append(lines, fmt.Sprintf("变量 %s（未定义）", sp.Name))
		}
	}
	return strings.Join(lines, "\n")
}

// varSource 按优先级从高到低查找变量来源。
// 「本次发送临时变量」由前置脚本在发送时才写入，界面悬停时不展示。
func (a *App) varSource(name string) (source, value string, ok bool) {
	if tab := a.Cur(); tab != nil && tab.Req != nil {
		if v, found := a.ws.CollectionVariables(tab.Req.ID)[name]; found {
			return "集合变量", v, true
		}
	}
	if a.envName != "无环境" {
		if v, found := a.ws.ActiveVariables()[name]; found {
			return "环境变量", v, true
		}
	}
	for _, kv := range a.gvars {
		if kv.Enabled && kv.Key == name {
			return "全局变量", kv.Value, true
		}
	}
	return "", "", false
}
