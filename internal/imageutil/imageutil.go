// Package imageutil 把用户选择的头像 / 背景图压到固定的小尺寸，
// 避免原图（尤其是手机照片）解码后占用几十上百 MB 内存。
package imageutil

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	// AvatarSize 是头像压缩后的最大边长（正方形）。
	AvatarSize = 256
	// BackgroundMaxWidth / BackgroundMaxHeight 是背景图压缩后的最大尺寸。
	BackgroundMaxWidth  = 1600
	BackgroundMaxHeight = 1000
	// BackgroundQuality 是背景 JPEG 的质量；原图仍需先缩到上限尺寸以内。
	BackgroundQuality = 82
	// MaxSourcePixels 限制原始图片像素数，避免解码阶段就撑爆内存。
	// 16 MP 通常覆盖 4000×3000 照片；更大的图片会提示用户先缩小。
	MaxSourcePixels = 16_000_000
)

// Result 是压缩后的图片：Data 可直接写盘，Width/Height/Format 用于界面提示。
type Result struct {
	Data          []byte
	Width, Height int
	Format        string
}

// CompressAvatar 把头像中心裁剪成正方形并缩到 AvatarSize 以内，输出 PNG。
func CompressAvatar(data []byte) (Result, error) {
	return compressAvatar(data, MaxSourcePixels)
}

// CompressBackground 把背景缩到 BackgroundMaxWidth × BackgroundMaxHeight 以内；
// 不透明图输出 JPEG，带透明通道的图保留为 PNG。
func CompressBackground(data []byte) (Result, error) {
	return compressBackground(data, MaxSourcePixels)
}

func compressAvatar(data []byte, maxPixels int64) (Result, error) {
	img, _, err := decodeLimited(data, maxPixels)
	if err != nil {
		return Result{}, err
	}
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	if side <= 0 {
		return Result{}, errors.New("图片尺寸为空")
	}
	size := min(AvatarSize, side)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	sx := b.Min.X + (b.Dx()-side)/2
	sy := b.Min.Y + (b.Dy()-side)/2
	src := image.Rect(sx, sy, sx+side, sy+side)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, src, xdraw.Src, nil)

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, dst); err != nil {
		return Result{}, fmt.Errorf("头像压缩失败: %w", err)
	}
	return Result{Data: buf.Bytes(), Width: size, Height: size, Format: "png"}, nil
}

func compressBackground(data []byte, maxPixels int64) (Result, error) {
	img, _, err := decodeLimited(data, maxPixels)
	if err != nil {
		return Result{}, err
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return Result{}, errors.New("图片尺寸为空")
	}
	scale := 1.0
	if sw > BackgroundMaxWidth {
		scale = min(scale, float64(BackgroundMaxWidth)/float64(sw))
	}
	if sh > BackgroundMaxHeight {
		scale = min(scale, float64(BackgroundMaxHeight)/float64(sh))
	}
	dw := max(1, int(math.Round(float64(sw)*scale)))
	dh := max(1, int(math.Round(float64(sh)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)

	var buf bytes.Buffer
	format := "jpeg"
	if dst.Opaque() {
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: BackgroundQuality}); err != nil {
			return Result{}, fmt.Errorf("背景压缩失败: %w", err)
		}
	} else {
		// 透明 PNG 保留透明通道；同样已经缩到上限尺寸。
		format = "png"
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, dst); err != nil {
			return Result{}, fmt.Errorf("背景压缩失败: %w", err)
		}
	}
	return Result{Data: buf.Bytes(), Width: dw, Height: dh, Format: format}, nil
}

// decodeLimited 先读图片头并检查像素上限，再解码，避免大图在解码阶段占用过多内存。
func decodeLimited(data []byte, maxPixels int64) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New("无法识别的图片格式，请选择 PNG / JPG / GIF 图片")
	}
	switch format {
	case "png", "jpeg", "gif":
	default:
		return nil, "", fmt.Errorf("不支持的图片格式 %s，请选择 PNG / JPG / GIF", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", errors.New("图片尺寸无效")
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if maxPixels > 0 && pixels > maxPixels {
		return nil, "", fmt.Errorf("图片过大（%d×%d，约 %.1f MP），上限 %.0f MP；请先缩小图片后再试",
			cfg.Width, cfg.Height, float64(pixels)/1_000_000, float64(maxPixels)/1_000_000)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("图片解码失败: %w", err)
	}
	return img, format, nil
}
