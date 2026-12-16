package cryptox

import (
	"encoding/base64"
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

const (
	testKey = "0123456789abcdef" // 16 字节
	testIV  = "abcdef0123456789" // 16 字节
)

func TestAESCBCRoundTrip(t *testing.T) {
	plain := []byte(`{"name":"Ada","role":"admin"}`)
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESCBC, Encoding: model.CryptoEncodingBase64}
	enc, err := Encrypt(plain, testKey, testIV, cfg)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if string(enc) == string(plain) {
		t.Fatal("密文不应等于明文")
	}
	got, err := Decrypt(enc, testKey, testIV, cfg)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if string(got) != string(plain) {
		t.Errorf("解密结果 = %q，期望 %q", got, plain)
	}
}

func TestAESECBHexRoundTrip(t *testing.T) {
	plain := []byte("EasyPostman AES-ECB")
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESECB, Encoding: model.CryptoEncodingHex}
	enc, err := Encrypt(plain, testKey, "", cfg)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	got, err := Decrypt(enc, testKey, "", cfg)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if string(got) != string(plain) {
		t.Errorf("解密结果 = %q，期望 %q", got, plain)
	}
}

func TestDecryptAcceptsUnpaddedBase64(t *testing.T) {
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESCBC, Encoding: model.CryptoEncodingBase64}
	enc, err := Encrypt([]byte("unpadded"), testKey, testIV, cfg)
	if err != nil {
		t.Fatal(err)
	}
	unpadded := []byte(strings.TrimRight(string(enc), "="))
	got, err := Decrypt(unpadded, testKey, testIV, cfg)
	if err != nil {
		t.Fatalf("无填充 Base64 解密失败: %v", err)
	}
	if string(got) != "unpadded" {
		t.Errorf("解密结果 = %q", got)
	}
}

func TestAESGCMRoundTrip(t *testing.T) {
	nonce := "123456789012" // 12 字节
	plain := []byte(`{"secret":"ok"}`)
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESGCM, Encoding: model.CryptoEncodingBase64}
	enc, err := Encrypt(plain, testKey, nonce, cfg)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	got, err := Decrypt(enc, testKey, nonce, cfg)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if string(got) != string(plain) {
		t.Errorf("解密结果 = %q，期望 %q", got, plain)
	}
	// 修改一个密文字节必须解密失败。
	cipherBytes, err := base64.StdEncoding.DecodeString(string(enc))
	if err != nil {
		t.Fatal(err)
	}
	cipherBytes[0] ^= 1
	tampered := []byte(base64.StdEncoding.EncodeToString(cipherBytes))
	if _, err := Decrypt(tampered, testKey, nonce, cfg); err == nil {
		t.Error("GCM 密文被修改后应解密失败")
	}
}

func TestCryptoMaterialPrefixes(t *testing.T) {
	key := "base64:" + base64.StdEncoding.EncodeToString([]byte(testKey))
	iv := "hex:61626364656630313233343536373839" // abcdef0123456789
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESCBC, Encoding: model.CryptoEncodingBase64}
	enc, err := Encrypt([]byte("prefixed key"), key, iv, cfg)
	if err != nil {
		t.Fatalf("带前缀的密钥 / IV 加密失败: %v", err)
	}
	got, err := Decrypt(enc, key, iv, cfg)
	if err != nil {
		t.Fatalf("带前缀的密钥 / IV 解密失败: %v", err)
	}
	if string(got) != "prefixed key" {
		t.Errorf("解密结果 = %q", got)
	}
}

func TestCryptoRejectsInvalidConfig(t *testing.T) {
	cfg := model.CryptoConfig{Mode: model.CryptoModeAESCBC}
	if _, err := Encrypt([]byte("x"), "short", testIV, cfg); err == nil {
		t.Error("错误长度的 AES 密钥应报错")
	}
	if _, err := Encrypt([]byte("x"), testKey, "short", cfg); err == nil {
		t.Error("错误长度的 CBC IV 应报错")
	}
	gcm := model.CryptoConfig{Mode: model.CryptoModeAESGCM}
	if _, err := Encrypt([]byte("x"), testKey, testIV, gcm); err == nil {
		t.Error("错误长度的 GCM nonce 应报错")
	}
	if _, err := Decrypt([]byte("not-base64"), testKey, testIV, cfg); err == nil {
		t.Error("非法 Base64 密文应报错")
	}
}
