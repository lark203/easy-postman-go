package view

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/imageutil"
)

func writeTestImage(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 255), G: uint8(y % 255), B: 150, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "source.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func stubImagePicker(t *testing.T, path string) {
	t.Helper()
	orig := openImageFile
	openImageFile = func(string) (string, error) { return path, nil }
	t.Cleanup(func() { openImageFile = orig })
}

func TestAvatarClickOpensDialog(t *testing.T) {
	app := New(tempWS(t))
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("用户头像"); err != nil {
		t.Fatalf("点击头像失败: %v", err)
	}
	if !app.avatarDialogOpen {
		t.Fatal("点击头像后应打开弹窗")
	}
	for _, want := range []string{"头像与背景", "自定义头像", "背景图片", "当前工作区", "更换头像…", "选择背景图片…", "背景透明度"} {
		if !tt.HasText(want) {
			t.Errorf("头像弹窗缺少 %q，texts=%q", want, tt.Texts())
		}
	}
}

func TestCustomAvatarCompressedAndPersisted(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	stubImagePicker(t, writeTestImage(t, 600, 400))
	app.chooseAvatar()
	if app.appearanceErr {
		t.Fatalf("头像处理失败: %s", app.appearanceMsg)
	}
	if app.avatarImage == nil {
		t.Fatal("头像未加载到界面")
	}
	path := app.appearancePath(avatarFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("头像文件未保存: %v", err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != imageutil.AvatarSize || cfg.Height != imageutil.AvatarSize || format != "png" {
		t.Errorf("头像未压缩为 256×256 PNG: %dx%d %s", cfg.Width, cfg.Height, format)
	}
	if !strings.Contains(app.appearanceMsg, "已压缩") {
		t.Errorf("缺少压缩提示: %q", app.appearanceMsg)
	}
	if app2 := New(ws); app2.avatarImage == nil {
		t.Error("重启后未加载自定义头像")
	}

	app.removeAvatar()
	if app.avatarImage != nil {
		t.Error("移除后界面头像应回退默认")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("移除后头像文件仍存在: %v", err)
	}
	if app2 := New(ws); app2.avatarImage != nil {
		t.Error("移除后重启不应再加载头像")
	}
}

func TestBackgroundCompressedAndOpacityPersists(t *testing.T) {
	ws := tempWS(t)
	app := New(ws)
	stubImagePicker(t, writeTestImage(t, 2000, 1000))
	app.chooseBackground()
	if app.appearanceErr {
		t.Fatalf("背景处理失败: %s", app.appearanceMsg)
	}
	if app.backgroundImage == nil {
		t.Fatal("背景未加载到界面")
	}
	path := app.appearancePath(backgroundFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("背景文件未保存: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > imageutil.BackgroundMaxWidth || cfg.Height > imageutil.BackgroundMaxHeight {
		t.Errorf("背景未压缩到上限内: %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Width != 1600 || cfg.Height != 800 {
		t.Errorf("背景尺寸 = %dx%d，期望 1600×800", cfg.Width, cfg.Height)
	}

	app.backgroundOpacity = 0.62
	app.saveSettings()
	app2 := New(ws)
	if app2.backgroundImage == nil {
		t.Error("重启后未加载背景图片")
	}
	if diff := app2.backgroundOpacity - 0.62; diff < -0.01 || diff > 0.01 {
		t.Errorf("背景透明度未持久化: %v", app2.backgroundOpacity)
	}

	// 背景启用时文字 / 列表仍能正常渲染。
	tt := ui.NewTester(app2.View, 1000, 640)
	if !tt.HasText("集合") || !tt.HasText("历史") {
		t.Error("启用背景后导航文字不可见")
	}
	if _, ok := tt.Find("背景图片"); !ok {
		t.Error("背景图片未渲染")
	}

	app2.removeBackground()
	if app2.backgroundImage != nil {
		t.Error("移除后背景应消失")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("移除后背景文件仍存在: %v", err)
	}
	if app3 := New(ws); app3.backgroundImage != nil {
		t.Error("移除后重启不应再加载背景")
	}
}
