package view

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMethodColorFollowsTheme(t *testing.T) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	if got := methodColor("get", light); got != methodColorsLight["GET"] {
		t.Errorf("浅色 GET = %v，期望 %v", got, methodColorsLight["GET"])
	}
	if got := methodColor("GET", dark); got != methodColorsDark["GET"] {
		t.Errorf("暗色 GET = %v，期望 %v", got, methodColorsDark["GET"])
	}
	if methodColor("GET", light) == methodColor("GET", dark) {
		t.Error("明暗主题的方法颜色应使用不同色值")
	}
	if got := methodColor("UNKNOWN", dark); got != ui.Hex("#9ca3af") {
		t.Errorf("暗色未知方法回退色 = %v", got)
	}
}

func TestStatusColorUsesTheme(t *testing.T) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	cases := []struct {
		code int
		want func(*ui.Theme) ui.Color
	}{
		{200, func(th *ui.Theme) ui.Color { return th.Success }},
		{302, func(th *ui.Theme) ui.Color { return th.Warning }},
		{500, func(th *ui.Theme) ui.Color { return th.Danger }},
		{0, func(th *ui.Theme) ui.Color { return th.TextMuted }},
	}
	for _, tc := range cases {
		for _, th := range []*ui.Theme{light, dark} {
			if got, want := statusColor(tc.code, th), tc.want(th); got != want {
				t.Errorf("statusColor(%d, dark=%v) = %v，期望 %v", tc.code, th.Dark, got, want)
			}
		}
	}
}
