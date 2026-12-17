package view

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/appmeta"
	"easy-postman-go/internal/imageutil"
	"easy-postman-go/internal/storefile"
)

const (
	defaultBackgroundOpacity = 0.5
	avatarFileName           = "avatar.png"
	backgroundFileName       = "background.img"
	// 读取原图前的文件大小上限，和 imageutil 的像素上限一起防止大图撑爆内存。
	maxAppearanceFileBytes = 24 << 20
)

// applyBackgroundTheme 让内容区、侧栏和菜单页的底色半透明，背景图才能透出来。
// 文字和控件本身不参与透明度，始终绘制在背景之上；Surface 保持较高不透明度，
// 避免列表、输入框和弹窗因背景图片而难以辨认。
func (a *App) applyBackgroundTheme(c *ui.Context) {
	if a.backgroundImage == nil {
		return
	}
	t := c.Theme()
	tt := *t
	tt.Background = withAlpha(t.Background, 0.55)
	tt.Surface = withAlpha(t.Surface, 0.72)
	tt.SurfaceHover = withAlpha(t.SurfaceHover, 0.80)
	tt.SurfacePressed = withAlpha(t.SurfacePressed, 0.88)
	c.SetTheme(&tt)
}

func withAlpha(c ui.Color, alpha float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, alpha)
}

// dialogSurface 让弹窗面板保持不透明，避免背景图片透进弹窗影响文字阅读。
func dialogSurface(t *ui.Theme) ui.Color { return withAlpha(t.Surface, 1) }

// 文件选择器写成变量，测试里替换成固定路径，不弹真实系统对话框。
var openImageFile = func(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: title,
		Filters: []mygo.FileFilter{
			{Name: "图片 (PNG / JPG / GIF)", Extensions: []string{"png", "jpg", "jpeg", "gif"}},
		},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func (a *App) appearancePath(name string) string {
	if a.ws == nil || a.ws.Dir == "" {
		return ""
	}
	return storefile.Path(a.ws.Dir, name)
}

// loadAppearanceImages 从当前工作区加载头像与背景图；文件不存在或损坏时回退默认样式。
func (a *App) loadAppearanceImages() {
	hadImages := a.avatarImage != nil || a.backgroundImage != nil
	a.avatarImage = nil
	a.backgroundImage = nil
	if path := a.appearancePath(avatarFileName); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if bmp, err := ui.DecodeBitmapScaled(data, imageutil.AvatarSize); err == nil {
				a.avatarImage = bmp
			}
		}
	}
	if path := a.appearancePath(backgroundFileName); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if bmp, err := ui.DecodeBitmapScaled(data, imageutil.BackgroundMaxWidth); err == nil {
				a.backgroundImage = bmp
			}
		}
	}
	if hadImages {
		scheduleAppearanceMemoryRelease()
	}
}

// scheduleAppearanceMemoryRelease 在视图重建后的下一小段时间触发一次 GC，
// 把被替换 / 移除 / 切换工作区的旧 bitmap 及时还给系统。
func scheduleAppearanceMemoryRelease() {
	time.AfterFunc(300*time.Millisecond, func() {
		runtime.GC()
		debug.FreeOSMemory()
	})
}

func readImageInput(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxAppearanceFileBytes {
		return nil, fmt.Errorf("图片文件过大（%.1f MB），上限 %d MB；请先缩小图片后再试",
			float64(info.Size())/(1<<20), maxAppearanceFileBytes>>20)
	}
	return os.ReadFile(path)
}

func (a *App) writeAppearanceFile(name string, data []byte) error {
	path := a.appearancePath(name)
	if path == "" {
		return fmt.Errorf("当前工作区不可用")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func removeAppearanceFile(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func formatLabel(format string) string {
	switch format {
	case "jpeg":
		return "JPEG"
	case "png":
		return "PNG"
	default:
		return format
	}
}

func humanBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

func (a *App) setAppearanceMessage(msg string, err bool) {
	a.appearanceMsg = msg
	a.appearanceErr = err
}

func (a *App) chooseAvatar() {
	a.setAppearanceMessage("", false)
	path, err := openImageFile("选择头像")
	if err != nil {
		a.setAppearanceMessage("选择头像失败："+err.Error(), true)
		return
	}
	if path == "" {
		return
	}
	data, err := readImageInput(path)
	if err != nil {
		a.setAppearanceMessage("读取头像失败："+err.Error(), true)
		return
	}
	res, err := imageutil.CompressAvatar(data)
	if err != nil {
		a.setAppearanceMessage("头像处理失败："+err.Error(), true)
		return
	}
	// 原图解码后的像素只用于压缩；这里先回收，再加载压缩后的小图。
	data = nil
	runtime.GC()
	if err := a.writeAppearanceFile(avatarFileName, res.Data); err != nil {
		a.setAppearanceMessage("保存头像失败："+err.Error(), true)
		return
	}
	if bmp, err := ui.DecodeBitmapScaled(res.Data, imageutil.AvatarSize); err == nil {
		a.avatarImage = bmp
	}
	scheduleAppearanceMemoryRelease()
	a.setAppearanceMessage(fmt.Sprintf("头像已压缩为 %d×%d %s（%s）并保存",
		res.Width, res.Height, formatLabel(res.Format), humanBytes(len(res.Data))), false)
}

func (a *App) removeAvatar() {
	if err := removeAppearanceFile(a.appearancePath(avatarFileName)); err != nil {
		a.setAppearanceMessage("移除头像失败："+err.Error(), true)
		return
	}
	a.avatarImage = nil
	scheduleAppearanceMemoryRelease()
	a.setAppearanceMessage("已恢复默认头像", false)
}

func (a *App) chooseBackground() {
	a.setAppearanceMessage("", false)
	path, err := openImageFile("选择背景图片")
	if err != nil {
		a.setAppearanceMessage("选择背景图片失败："+err.Error(), true)
		return
	}
	if path == "" {
		return
	}
	data, err := readImageInput(path)
	if err != nil {
		a.setAppearanceMessage("读取背景图片失败："+err.Error(), true)
		return
	}
	res, err := imageutil.CompressBackground(data)
	if err != nil {
		a.setAppearanceMessage("背景图片处理失败："+err.Error(), true)
		return
	}
	// 大图解码后立即回收，避免原图像素与压缩结果同时驻留。
	data = nil
	runtime.GC()
	if err := a.writeAppearanceFile(backgroundFileName, res.Data); err != nil {
		a.setAppearanceMessage("保存背景图片失败："+err.Error(), true)
		return
	}
	if bmp, err := ui.DecodeBitmapScaled(res.Data, imageutil.BackgroundMaxWidth); err == nil {
		a.backgroundImage = bmp
	}
	scheduleAppearanceMemoryRelease()
	a.setAppearanceMessage(fmt.Sprintf("背景已压缩为 %d×%d %s（%s）并保存",
		res.Width, res.Height, formatLabel(res.Format), humanBytes(len(res.Data))), false)
}

func (a *App) removeBackground() {
	if err := removeAppearanceFile(a.appearancePath(backgroundFileName)); err != nil {
		a.setAppearanceMessage("移除背景图片失败："+err.Error(), true)
		return
	}
	a.backgroundImage = nil
	scheduleAppearanceMemoryRelease()
	a.setAppearanceMessage("已移除背景图片", false)
}

// avatarDialog 是点击左下角头像后打开的头像与背景设置弹窗。
func (a *App) avatarDialog(c *ui.Context) {
	if !a.avatarDialogOpen {
		return
	}
	t := c.Theme()
	panelH := float32(620)
	if _, h := c.Size(); h > 0 {
		panelH = min(panelH, h-60)
	}
	ui.DialogBase(c, &a.avatarDialogOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(580).Height(panelH).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "头像与背景").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭头像与背景", 24, 13) {
						a.avatarDialogOpen = false
					}
				})
				ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(14, 16).
					Label("头像与背景正文").Children(func() {
					ui.Column(c).FillWidth().Gap(14).Children(func() {
						settingsCard(c, "头像", "支持 PNG / JPG / GIF，自动裁剪为正方形并压缩到 256×256 以内。", func() {
							ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
								preview := ui.Row(c).Width(84).Height(84).Radius(42).
									AlignItems(ui.Center).Justify(ui.Center).
									Background(selectionTint(t)).BorderWidth(1).BorderColor(t.Border).
									Label("头像预览")
								if a.avatarImage != nil {
									preview.Children(func() {
										ui.Image(c, a.avatarImage).Size(84, 84).Radius(42).Fit(ui.Cover)
									})
								} else {
									preview.Children(func() {
										ui.Icon(c, iconUser).Size(40, 40).TextColor(t.Accent)
									})
								}
								ui.Column(c).Grow(1).Gap(8).Children(func() {
									ui.Text(c, "自定义头像").FontSize(12).Bold()
									ui.Text(c, "原图只用于生成压缩后的头像文件，不会按原尺寸保留在内存中。").
										FontSize(10).TextColor(t.TextMuted)
									ui.Row(c).Gap(8).Children(func() {
										if ui.Button(c, "更换头像…").FontSize(11).Clicked() {
											a.chooseAvatar()
										}
										remove := ui.Button(c, "恢复默认头像").FontSize(11)
										if a.avatarImage == nil {
											remove.Disabled(true)
										}
										if remove.Clicked() {
											a.removeAvatar()
										}
									})
								})
							})
						})
						settingsCard(c, "背景图片", "显示在内容层下方，只改变内容区底色；文字与列表始终绘制在最上层。", func() {
							ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
								preview := ui.Row(c).Width(180).Height(100).Radius(6).Clip().
									AlignItems(ui.Center).Justify(ui.Center).
									Background(t.Background).BorderWidth(1).BorderColor(t.Border).
									Label("背景预览")
								if a.backgroundImage != nil {
									preview.Children(func() {
										ui.Image(c, a.backgroundImage).Size(180, 100).Fit(ui.Cover)
									})
								} else {
									preview.Children(func() {
										ui.Text(c, "未设置").FontSize(11).TextColor(t.TextMuted)
									})
								}
								ui.Column(c).Grow(1).Gap(8).Children(func() {
									ui.Text(c, "压缩到 1600×1000 以内，避免大图占用过多内存。").
										FontSize(10).TextColor(t.TextMuted)
									ui.Row(c).Gap(8).Children(func() {
										if ui.Button(c, "选择背景图片…").FontSize(11).Clicked() {
											a.chooseBackground()
										}
										remove := ui.Button(c, "移除背景").FontSize(11)
										if a.backgroundImage == nil {
											remove.Disabled(true)
										}
										if remove.Clicked() {
											a.removeBackground()
										}
									})
								})
							})
							opacity := float64(a.backgroundOpacity * 100)
							ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "透明度").FontSize(11).Width(50)
								if ui.Slider(c, &opacity, 0, 100).Grow(1).Label("背景透明度").Changed() {
									a.backgroundOpacity = clampF(float32(opacity/100), 0, 1)
									a.markSettingsDirty()
								}
								ui.Text(c, fmt.Sprintf("%.0f%%", opacity)).FontSize(11).
									Width(44).TextAlign(ui.End)
							})
							settingsHint(c, "背景图不能设置时也可只调整透明度；所有修改会随设置保存。")
						})
						settingsCard(c, "当前工作区", "头像与背景保存在当前工作区，切换工作区会读取各自配置。", func() {
							settingsInfoRow(c, "工作区", a.currentWorkspaceName(), false)
							settingsInfoRow(c, "版本", appmeta.Version, false)
							settingsInfoRow(c, "图片存储", ".easypostman/avatar.png、background.img", true)
						})
						if a.appearanceMsg != "" {
							msgColor := t.TextMuted
							if a.appearanceErr {
								msgColor = t.Danger
							}
							ui.Text(c, a.appearanceMsg).FontSize(11).TextColor(msgColor).
								Label("外观提示")
						}
					})
				})
				ui.Row(c).Height(52).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						if ui.Button(c, "关闭").FontSize(12).Clicked() {
							a.avatarDialogOpen = false
						}
					})
			})
	})
}
