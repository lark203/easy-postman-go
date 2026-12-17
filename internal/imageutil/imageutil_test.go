package imageutil

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testImage(t *testing.T, w, h int, alpha uint8, opaque bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 255), G: uint8(y % 255), B: 120, A: alpha})
		}
	}
	if opaque {
		img = image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 255), G: uint8(y % 255), B: 120, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressAvatarCropsAndScales(t *testing.T) {
	res, err := CompressAvatar(testImage(t, 800, 400, 255, true))
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != AvatarSize || res.Height != AvatarSize || res.Format != "png" {
		t.Fatalf("头像结果 = %dx%d %s", res.Width, res.Height, res.Format)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != AvatarSize || img.Bounds().Dy() != AvatarSize {
		t.Errorf("头像实际尺寸 = %v", img.Bounds())
	}
}

func TestCompressBackgroundScalesToLimit(t *testing.T) {
	res, err := CompressBackground(testImage(t, 2000, 1000, 255, true))
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 1600 || res.Height != 800 {
		t.Fatalf("背景结果 = %dx%d，期望 1600x800", res.Width, res.Height)
	}
	if res.Format != "jpeg" {
		t.Fatalf("不透明背景应压成 JPEG，实际 %s", res.Format)
	}
	if len(res.Data) > 2<<20 {
		t.Errorf("背景压缩后过大: %d bytes", len(res.Data))
	}
}

func TestCompressBackgroundKeepsTransparency(t *testing.T) {
	res, err := CompressBackground(testImage(t, 300, 200, 80, false))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "png" {
		t.Fatalf("透明背景应保留 PNG，实际 %s", res.Format)
	}
	if res.Width != 300 || res.Height != 200 {
		t.Errorf("背景尺寸不应放大: %dx%d", res.Width, res.Height)
	}
}

func TestDecodeLimitRejectsOversized(t *testing.T) {
	data := testImage(t, 100, 100, 255, true)
	if _, _, err := decodeLimited(data, 1000); err == nil {
		t.Fatal("超过像素上限的图片应被拒绝")
	}
}
