// Package cryptox 提供请求体加密 / 响应体解密用到的基础算法。
// 目前支持 AES-CBC / AES-ECB（PKCS#7）与 AES-GCM，密文可编码为 Base64 或 Hex。
package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"easy-postman-go/internal/model"
)

// Encrypt 用 key / iv 加密 plaintext，返回按 config.Encoding 编码后的密文。
func Encrypt(plain []byte, key, iv string, cfg model.CryptoConfig) ([]byte, error) {
	cfg = cfg.NormalizeCrypto()
	if cfg.Encoding != model.CryptoEncodingBase64 && cfg.Encoding != model.CryptoEncodingHex {
		return nil, fmt.Errorf("不支持的密文编码 %q（支持 Base64 / Hex）", cfg.Encoding)
	}
	keyBytes, err := decodeMaterial(key)
	if err != nil {
		return nil, fmt.Errorf("密钥格式错误: %w", err)
	}
	ivBytes, err := decodeMaterial(iv)
	if err != nil {
		return nil, fmt.Errorf("IV 格式错误: %w", err)
	}
	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("AES 密钥无效（需要 16 / 24 / 32 字节）: %w", err)
	}
	var ciphertext []byte
	switch cfg.Mode {
	case model.CryptoModeAESCBC:
		if len(ivBytes) != aes.BlockSize {
			return nil, fmt.Errorf("AES-CBC 需要 %d 字节 IV，当前 %d 字节", aes.BlockSize, len(ivBytes))
		}
		ciphertext = encryptCBC(block, plain, ivBytes)
	case model.CryptoModeAESECB:
		ciphertext = encryptECB(block, plain)
	case model.CryptoModeAESGCM:
		if len(ivBytes) != 12 {
			return nil, fmt.Errorf("AES-GCM 需要 12 字节 IV / Nonce，当前 %d 字节", len(ivBytes))
		}
		gcm, gcmErr := cipher.NewGCM(block)
		if gcmErr != nil {
			return nil, gcmErr
		}
		ciphertext = gcm.Seal(nil, ivBytes, plain, nil)
	default:
		return nil, fmt.Errorf("不支持的加解密算法 %q（支持 AES-CBC / AES-ECB / AES-GCM）", cfg.Mode)
	}
	return []byte(encodeCipher(ciphertext, cfg.Encoding)), nil
}

// Decrypt 解密 Base64 / Hex 编码的密文，返回原始明文。
func Decrypt(encoded []byte, key, iv string, cfg model.CryptoConfig) ([]byte, error) {
	cfg = cfg.NormalizeCrypto()
	if cfg.Encoding != model.CryptoEncodingBase64 && cfg.Encoding != model.CryptoEncodingHex {
		return nil, fmt.Errorf("不支持的密文编码 %q（支持 Base64 / Hex）", cfg.Encoding)
	}
	keyBytes, err := decodeMaterial(key)
	if err != nil {
		return nil, fmt.Errorf("密钥格式错误: %w", err)
	}
	ivBytes, err := decodeMaterial(iv)
	if err != nil {
		return nil, fmt.Errorf("IV 格式错误: %w", err)
	}
	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("AES 密钥无效（需要 16 / 24 / 32 字节）: %w", err)
	}
	ciphertext, err := decodeCipher(string(encoded), cfg.Encoding)
	if err != nil {
		return nil, err
	}
	switch cfg.Mode {
	case model.CryptoModeAESCBC:
		if len(ivBytes) != aes.BlockSize {
			return nil, fmt.Errorf("AES-CBC 需要 %d 字节 IV，当前 %d 字节", aes.BlockSize, len(ivBytes))
		}
		if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("AES-CBC 密文长度无效（%d 字节）", len(ciphertext))
		}
		out := make([]byte, len(ciphertext))
		cipher.NewCBCDecrypter(block, ivBytes).CryptBlocks(out, ciphertext)
		return unpadPKCS7(out)
	case model.CryptoModeAESECB:
		if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("AES-ECB 密文长度无效（%d 字节）", len(ciphertext))
		}
		out := make([]byte, len(ciphertext))
		for i := 0; i < len(ciphertext); i += aes.BlockSize {
			block.Decrypt(out[i:i+aes.BlockSize], ciphertext[i:i+aes.BlockSize])
		}
		return unpadPKCS7(out)
	case model.CryptoModeAESGCM:
		if len(ivBytes) != 12 {
			return nil, fmt.Errorf("AES-GCM 需要 12 字节 IV / Nonce，当前 %d 字节", len(ivBytes))
		}
		gcm, gcmErr := cipher.NewGCM(block)
		if gcmErr != nil {
			return nil, gcmErr
		}
		plain, openErr := gcm.Open(nil, ivBytes, ciphertext, nil)
		if openErr != nil {
			return nil, fmt.Errorf("AES-GCM 解密失败（密钥 / IV 或密文不匹配）: %w", openErr)
		}
		return plain, nil
	default:
		return nil, fmt.Errorf("不支持的加解密算法 %q（支持 AES-CBC / AES-ECB / AES-GCM）", cfg.Mode)
	}
}

func encryptCBC(block cipher.Block, plain, iv []byte) []byte {
	padded := padPKCS7(plain, block.BlockSize())
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out
}

func encryptECB(block cipher.Block, plain []byte) []byte {
	padded := padPKCS7(plain, block.BlockSize())
	out := make([]byte, len(padded))
	for i := 0; i < len(padded); i += block.BlockSize() {
		block.Encrypt(out[i:i+block.BlockSize()], padded[i:i+block.BlockSize()])
	}
	return out
}

func padPKCS7(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func unpadPKCS7(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("PKCS#7 明文长度无效")
	}
	pad := int(data[len(data)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(data) {
		return nil, fmt.Errorf("PKCS#7 填充无效")
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, fmt.Errorf("PKCS#7 填充无效")
		}
	}
	return data[:len(data)-pad], nil
}

func decodeMaterial(text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	low := strings.ToLower(text)
	switch {
	case strings.HasPrefix(low, "base64:"):
		return decodeBase64(text[len("base64:"):])
	case strings.HasPrefix(low, "hex:"):
		return decodeHex(text[len("hex:"):])
	default:
		return []byte(text), nil
	}
}

func encodeCipher(data []byte, encoding string) string {
	if encoding == model.CryptoEncodingHex {
		return hex.EncodeToString(data)
	}
	return base64.StdEncoding.EncodeToString(data)
}

func decodeCipher(text, encoding string) ([]byte, error) {
	if encoding == model.CryptoEncodingHex {
		return decodeHex(text)
	}
	return decodeBase64(text)
}

func decodeBase64(text string) ([]byte, error) {
	clean := stripWhitespace(text)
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
	return nil, fmt.Errorf("Base64 密文解码失败: %w", lastErr)
}

func decodeHex(text string) ([]byte, error) {
	out, err := hex.DecodeString(stripWhitespace(text))
	if err != nil {
		return nil, fmt.Errorf("Hex 密文解码失败: %w", err)
	}
	return out, nil
}

func stripWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}
