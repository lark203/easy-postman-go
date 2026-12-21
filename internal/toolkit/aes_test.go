package toolkit

import (
	"encoding/base64"
	"strings"
	"testing"
)

const (
	aesKey16 = "0123456789abcdef"
	aesKey32 = "0123456789abcdef0123456789abcdef"
	aesIV16  = "abcdef0123456789"
	aesIV12  = "abcdef012345"
)

func TestAESRoundTripModesAndEncodings(t *testing.T) {
	cases := []struct {
		name string
		opt  AESOptions
	}{
		{"CBC-Base64", AESOptions{Mode: "AES-CBC", Encoding: "Base64", Key: aesKey16, IV: aesIV16}},
		{"CBC-Hex", AESOptions{Mode: "AES-CBC", Encoding: "Hex", Key: aesKey32, IV: "hex:000102030405060708090a0b0c0d0e0f"}},
		{"ECB", AESOptions{Mode: "AES-ECB", Encoding: "Base64", Key: "base64:" + base64.StdEncoding.EncodeToString([]byte(aesKey16))}},
		{"GCM", AESOptions{Mode: "AES-GCM", Encoding: "Base64", Key: aesKey32, IV: aesIV12}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plain := "hello 世界 " + tc.name
			cipher, err := AESEncrypt(plain, tc.opt)
			if err != nil {
				t.Fatalf("加密失败: %v", err)
			}
			got, err := AESDecrypt(cipher, tc.opt)
			if err != nil {
				t.Fatalf("解密失败: %v", err)
			}
			if got != plain {
				t.Errorf("解密结果 = %q, 期望 %q", got, plain)
			}
		})
	}
}

func TestAESErrors(t *testing.T) {
	opt := AESOptions{Mode: "AES-CBC", Encoding: "Base64", Key: "short", IV: aesIV16}
	if _, err := AESEncrypt("x", opt); err == nil {
		t.Error("无效密钥应报错")
	}
	opt = AESOptions{Mode: "AES-CBC", Encoding: "Base64", Key: aesKey16, IV: aesIV16}
	if _, err := AESDecrypt("not-base64", opt); err == nil {
		t.Error("非法密文应报错")
	}
	opt = AESOptions{Mode: "AES-GCM", Encoding: "Base64", Key: aesKey16, IV: aesIV16}
	if _, err := AESEncrypt("x", opt); err == nil {
		t.Error("GCM 非 12 字节 IV 应报错")
	}
	if _, err := AESEncrypt("x", AESOptions{Mode: "AES-XXX", Encoding: "Base64", Key: aesKey16, IV: aesIV16}); err == nil {
		t.Error("未知模式应报错")
	}
}

func TestAESDecryptRejectsNonText(t *testing.T) {
	opt := AESOptions{Mode: "AES-CBC", Encoding: "Base64", Key: aesKey16, IV: aesIV16}
	cipher, err := AESEncrypt(string([]byte{0xff, 0xfe}), opt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AESDecrypt(cipher, opt); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("二进制明文应提示不是 UTF-8 文本: %v", err)
	}
}
