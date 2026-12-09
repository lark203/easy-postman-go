package view

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 方法徽章配色，与原版一致：GET 绿、POST 橙、PUT 蓝、DELETE 红、WS/SSE 紫蓝。
var methodColors = map[string]ui.Color{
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

func methodColor(m string) ui.Color {
	if c, ok := methodColors[strings.ToUpper(m)]; ok {
		return c
	}
	return ui.Hex("#6b7280")
}

// statusColor：2xx 绿、3xx 橙、其余红。
func statusColor(code int, t *ui.Theme) ui.Color {
	switch {
	case code == 0:
		return t.TextMuted
	case code < 300:
		return ui.Hex("#1f9d55")
	case code < 400:
		return ui.Hex("#c98a12")
	default:
		return ui.Hex("#d0453b")
	}
}

func mutedBorder(t *ui.Theme) ui.Color { return t.Border }

// selectionTint 是被选中行的底色：强调色的低透明度填充。
// 暗色主题下 SurfacePressed 与表面色太接近，选中态几乎看不出来，故显式着色。
func selectionTint(t *ui.Theme) ui.Color {
	return ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, 0.16)
}
