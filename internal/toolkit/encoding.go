package toolkit

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Base64Variant 选择编码输出变体；解码时自动识别标准与 URL-safe 变体。
type Base64Variant string

const (
	Base64Standard Base64Variant = "std"
	Base64URLSafe  Base64Variant = "url"
)

// 摘要输出编码。
const (
	DigestHex    = "hex"
	DigestBase64 = "base64"
)

// EncodeBase64 把 UTF-8 文本编码为 Base64。
func EncodeBase64(input string, variant Base64Variant) (string, error) {
	var enc *base64.Encoding
	switch variant {
	case "", Base64Standard:
		enc = base64.StdEncoding
	case Base64URLSafe:
		enc = base64.URLEncoding
	default:
		return "", fmt.Errorf("不支持的 Base64 变体 %q", variant)
	}
	return enc.EncodeToString([]byte(input)), nil
}

// DecodeBase64 解码 Base64，自动兼容标准 / URL-safe、带 / 不带填充与空白换行。
func DecodeBase64(input string) ([]byte, error) {
	clean := stripWhitespace(input)
	var lastErr error
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		out, err := enc.DecodeString(clean)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("Base64 解码失败: %w", lastErr)
}

// DecodeBase64Text 解码 Base64 并校验结果是有效的 UTF-8 文本。
func DecodeBase64Text(input string) (string, error) {
	out, err := DecodeBase64(input)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(out) {
		return "", fmt.Errorf("Base64 解码结果不是有效的 UTF-8 文本（%d 字节）", len(out))
	}
	return string(out), nil
}

// EncodeURL 对文本做 URL 编码。form=true 使用表单 / 查询规则（空格 → +）；
// 否则按 encodeURIComponent 的习惯保留 ! ' ( ) * 与 ~，空格 → %20。
func EncodeURL(input string, form bool) string {
	if form {
		return url.QueryEscape(input)
	}
	const safe = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(input); i++ {
		c := input[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// DecodeURL 解码 URL 编码文本。form=true 时把 + 视为空格；否则 + 保持原样。
func DecodeURL(input string, form bool) (string, error) {
	if form {
		out, err := url.QueryUnescape(input)
		if err != nil {
			return "", fmt.Errorf("URL 解码失败: %w", err)
		}
		return out, nil
	}
	out, err := url.PathUnescape(input)
	if err != nil {
		return "", fmt.Errorf("URL 解码失败: %w", err)
	}
	return out, nil
}

// EncodeHTML 转义 HTML 特殊字符。
func EncodeHTML(input string) string {
	return html.EscapeString(input)
}

// DecodeHTML 还原 HTML 实体；命名字体与数字实体都支持。
func DecodeHTML(input string) string {
	return html.UnescapeString(input)
}

// UnicodeEscape 把非 ASCII 字符转成 \uXXXX，辅助平面字符使用代理对。
// 换行、空格等 ASCII 字符保持原样。
func UnicodeEscape(input string) string {
	var b strings.Builder
	for _, r := range input {
		if r <= 0x7f {
			b.WriteRune(r)
			continue
		}
		if r <= 0xffff {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		r -= 0x10000
		hi := 0xd800 + (r >> 10)
		lo := 0xdc00 + (r & 0x3ff)
		fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
	}
	return b.String()
}

// UnicodeUnescape 还原 \uXXXX（支持代理对）与 \u{...} 形式的 Unicode 转义。
func UnicodeUnescape(input string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(input); {
		if input[i] != '\\' || i+1 >= len(input) || input[i+1] != 'u' {
			b.WriteByte(input[i])
			i++
			continue
		}
		start := i
		i += 2
		if i < len(input) && input[i] == '{' {
			end := strings.IndexByte(input[i:], '}')
			if end < 0 {
				return "", fmt.Errorf("Unicode 转义错误（位置 %d）：\\u{ 后缺少 }", start+1)
			}
			hexText := input[i+1 : i+end]
			if hexText == "" {
				return "", fmt.Errorf("Unicode 转义错误（位置 %d）：\\u{} 中没有码点", start+1)
			}
			v, err := parseCodePoint(hexText)
			if err != nil {
				return "", fmt.Errorf("Unicode 转义错误（位置 %d）：%w", start+1, err)
			}
			b.WriteRune(v)
			i += end + 1
			continue
		}
		if i+4 > len(input) {
			return "", fmt.Errorf("Unicode 转义错误（位置 %d）：\\u 后需要 4 位十六进制", start+1)
		}
		u, ok := parseHex16(input[i : i+4])
		if !ok {
			return "", fmt.Errorf("Unicode 转义错误（位置 %d）：\\u 后需要 4 位十六进制", start+1)
		}
		i += 4
		if u >= 0xd800 && u <= 0xdbff {
			if i+6 > len(input) || input[i] != '\\' || input[i+1] != 'u' {
				return "", fmt.Errorf("Unicode 转义错误（位置 %d）：高代理项后缺少低代理项", start+1)
			}
			lo, ok := parseHex16(input[i+2 : i+6])
			if !ok || lo < 0xdc00 || lo > 0xdfff {
				return "", fmt.Errorf("Unicode 转义错误（位置 %d）：低代理项无效", start+1)
			}
			i += 6
			b.WriteRune(rune(0x10000 + (u-0xd800)<<10 + (lo - 0xdc00)))
			continue
		}
		if u >= 0xdc00 && u <= 0xdfff {
			return "", fmt.Errorf("Unicode 转义错误（位置 %d）：孤立的低代理项", start+1)
		}
		b.WriteRune(rune(u))
	}
	return b.String(), nil
}

func parseHex16(s string) (int, bool) {
	if len(s) != 4 {
		return 0, false
	}
	var v int
	for i := 0; i < len(s); i++ {
		d, ok := hexDigit(s[i])
		if !ok {
			return 0, false
		}
		v = v<<4 | d
	}
	return v, true
}

func parseCodePoint(s string) (rune, error) {
	if len(s) > 6 {
		return 0, fmt.Errorf("码点位数过多")
	}
	var v uint32
	for i := 0; i < len(s); i++ {
		d, ok := hexDigit(s[i])
		if !ok {
			return 0, fmt.Errorf("码点包含非十六进制字符")
		}
		v = v<<4 | uint32(d)
	}
	if v > 0x10ffff {
		return 0, fmt.Errorf("码点超出 Unicode 范围（最大 10FFFF）")
	}
	if v >= 0xd800 && v <= 0xdfff {
		return 0, fmt.Errorf("码点不能是代理项")
	}
	return rune(v), nil
}

func hexDigit(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	default:
		return 0, false
	}
}

// EncodeBytes 按 hex / base64 输出字节编码。
func EncodeBytes(data []byte, encoding string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", DigestHex:
		return hex.EncodeToString(data), nil
	case DigestBase64:
		return base64.StdEncoding.EncodeToString(data), nil
	default:
		return "", fmt.Errorf("不支持的输出编码 %q（支持 Hex / Base64）", encoding)
	}
}

func stripWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
