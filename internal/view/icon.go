package view

import (
	"github.com/egoist/mygo/ui"
)

// appLogo 是窗口标题栏与托盘用的应用图标（来自原版 EasyPostman 的 icon.png）。
var appLogo *ui.Bitmap

// SetAppIcon 解码 PNG 图标；解码失败时保持 nil，界面退化为不显示图标。
func SetAppIcon(png []byte) {
	if bmp, err := ui.DecodeBitmap(png); err == nil {
		appLogo = bmp
	}
}
