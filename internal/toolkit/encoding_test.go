package toolkit

import (
	"strings"
	"testing"
)

func TestBase64RoundTripAndVariants(t *testing.T) {
	text := "hello 世界"
	std, err := EncodeBase64(text, Base64Standard)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeBase64Text(std)
	if err != nil {
		t.Fatalf("解码标准 Base64 失败: %v", err)
	}
	if got != text {
		t.Errorf("解码结果 = %q, 期望 %q", got, text)
	}

	urlSafe, err := EncodeBase64("\xfb\xff", Base64URLSafe)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(urlSafe, "+/") {
		t.Errorf("URL-safe 输出不应含 + /: %q", urlSafe)
	}
	raw, err := DecodeBase64(urlSafe)
	if err != nil || string(raw) != "\xfb\xff" {
		t.Errorf("URL-safe 解码错误: %q, %v", raw, err)
	}
	if _, err := DecodeBase64(strings.Join(strings.Split(std, ""), " \n")); err != nil {
		t.Errorf("带空白的 Base64 应能解码: %v", err)
	}
}

func TestDecodeBase64RejectsNonText(t *testing.T) {
	if _, err := DecodeBase64Text("/w=="); err == nil {
		t.Fatal("非 UTF-8 字节应报错")
	}
	if _, err := DecodeBase64("not base64!"); err == nil {
		t.Fatal("非法 Base64 应报错")
	}
}

func TestURLEncodeDecode(t *testing.T) {
	if got := EncodeURL("a b+c/中&x=1", false); got != "a%20b%2Bc%2F%E4%B8%AD%26x%3D1" {
		t.Errorf("组件编码 = %q", got)
	}
	if got := EncodeURL("a b+c", true); got != "a+b%2Bc" {
		t.Errorf("表单编码 = %q", got)
	}
	if got, err := DecodeURL("a%20b%2Bc%2F%E4%B8%AD", false); err != nil || got != "a b+c/中" {
		t.Errorf("组件解码 = %q, %v", got, err)
	}
	if got, err := DecodeURL("a+b%2Bc", true); err != nil || got != "a b+c" {
		t.Errorf("表单解码 = %q, %v", got, err)
	}
	if got, err := DecodeURL("a+b", false); err != nil || got != "a+b" {
		t.Errorf("组件解码不应把 + 当空格: %q, %v", got, err)
	}
	if _, err := DecodeURL("%zz", false); err == nil {
		t.Fatal("非法 % 转义应报错")
	}
}

func TestHTMLEntitiesRoundTrip(t *testing.T) {
	text := `<a href="x">Tom & Jerry's</a>`
	enc := EncodeHTML(text)
	if !strings.Contains(enc, "&lt;") || !strings.Contains(enc, "&amp;") {
		t.Errorf("HTML 转义结果 = %q", enc)
	}
	if got := DecodeHTML(enc); got != text {
		t.Errorf("HTML 还原 = %q, 期望 %q", got, text)
	}
}

func TestUnicodeEscapeRoundTrip(t *testing.T) {
	text := "中文😀\n保留 ASCII"
	esc := UnicodeEscape(text)
	if esc != `\u4e2d\u6587\ud83d\ude00`+"\n"+`\u4fdd\u7559 ASCII` {
		t.Errorf("Unicode 转义 = %q", esc)
	}
	got, err := UnicodeUnescape(esc)
	if err != nil {
		t.Fatalf("还原失败: %v", err)
	}
	if got != text {
		t.Errorf("还原结果 = %q, 期望 %q", got, text)
	}
	if got, err := UnicodeUnescape(`\u{1f600}`); err != nil || got != "😀" {
		t.Errorf("\\u{...} 还原失败: %q, %v", got, err)
	}
}

func TestUnicodeUnescapeErrors(t *testing.T) {
	for _, input := range []string{`\u12`, `\uZZZZ`, `\ud83d`, `\ud83dx`, `\udc00`, `\u{110000}`, `\u{d800}`, `\u{}`} {
		if _, err := UnicodeUnescape(input); err == nil {
			t.Errorf("输入 %q 应报错", input)
		}
	}
}

func TestEncodeBytes(t *testing.T) {
	data := []byte{0xfb, 0xff}
	if got, err := EncodeBytes(data, DigestHex); err != nil || got != "fbff" {
		t.Errorf("hex = %q, %v", got, err)
	}
	if got, err := EncodeBytes(data, DigestBase64); err != nil || got != "+/8=" {
		t.Errorf("base64 = %q, %v", got, err)
	}
	if _, err := EncodeBytes(data, "unknown"); err == nil {
		t.Fatal("未知编码应报错")
	}
}
