package toolkit

import (
	"fmt"
	"unicode/utf8"

	"easy-postman-go/internal/cryptox"
	"easy-postman-go/internal/model"
)

// AESOptions 描述一次 AES 加解密配置。Key / IV 支持 "base64:" 与 "hex:" 原始字节前缀。
type AESOptions struct {
	Mode     string
	Encoding string
	Key      string
	IV       string
}

func aesConfig(opt AESOptions) model.CryptoConfig {
	return model.CryptoConfig{
		Mode:     opt.Mode,
		Encoding: opt.Encoding,
		Key:      opt.Key,
		IV:       opt.IV,
	}
}

// AESEncrypt 加密 UTF-8 明文，返回按编码配置输出的密文。
func AESEncrypt(plain string, opt AESOptions) (string, error) {
	out, err := cryptox.Encrypt([]byte(plain), opt.Key, opt.IV, aesConfig(opt))
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// AESDecrypt 解密文本并校验明文是有效的 UTF-8。
func AESDecrypt(ciphertext string, opt AESOptions) (string, error) {
	out, err := cryptox.Decrypt([]byte(ciphertext), opt.Key, opt.IV, aesConfig(opt))
	if err != nil {
		return "", err
	}
	if !utf8.Valid(out) {
		return "", fmt.Errorf("解密结果不是有效的 UTF-8 文本（%d 字节）", len(out))
	}
	return string(out), nil
}
