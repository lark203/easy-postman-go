package view

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 方法徽章配色：浅色主题沿用原版配色；暗色主题使用更亮的一组，保证在深色背景上可读。
var methodColorsLight = map[string]ui.Color{
	"GET":     ui.Hex("#2f9e5f"),
	"POST":    ui.Hex("#c98a12"),
	"PUT":     ui.Hex("#2f6fd0"),
	"PATCH":   ui.Hex("#8a5cd6"),
	"DELETE":  ui.Hex("#d0453b"),
	"HEAD":    ui.Hex("#6b7280"),
	"OPTIONS": ui.Hex("#6b7280"),
	"WS":      ui.Hex("#7b5cd6"),
	"SSE":     ui.Hex("#2f8fbf"),
}

var methodColorsDark = map[string]ui.Color{
	"GET":     ui.Hex("#4ade80"),
	"POST":    ui.Hex("#fbbf24"),
	"PUT":     ui.Hex("#60a5fa"),
	"PATCH":   ui.Hex("#c084fc"),
	"DELETE":  ui.Hex("#f87171"),
	"HEAD":    ui.Hex("#9ca3af"),
	"OPTIONS": ui.Hex("#9ca3af"),
	"WS":      ui.Hex("#c084fc"),
	"SSE":     ui.Hex("#38bdf8"),
}

func methodColor(m string, t *ui.Theme) ui.Color {
	colors := methodColorsLight
	fallback := ui.Hex("#6b7280")
	if t != nil && t.Dark {
		colors = methodColorsDark
		fallback = ui.Hex("#9ca3af")
	}
	if c, ok := colors[strings.ToUpper(m)]; ok {
		return c
	}
	return fallback
}

// statusColor：2xx 绿、3xx 橙、其余红，全部跟随当前主题。
func statusColor(code int, t *ui.Theme) ui.Color {
	if t == nil {
		t = ui.LightTheme()
	}
	switch {
	case code == 0:
		return t.TextMuted
	case code < 300:
		return t.Success
	case code < 400:
		return t.Warning
	default:
		return t.Danger
	}
}

func mutedBorder(t *ui.Theme) ui.Color { return t.Border }

// selectionTint 是被选中行的底色：强调色的低透明度填充。
// 暗色主题下 SurfacePressed 与表面色太接近，选中态几乎看不出来，故显式着色。
func selectionTint(t *ui.Theme) ui.Color {
	return ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, 0.16)
}
