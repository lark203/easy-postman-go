package model

import "strings"

// 加解密模式和密文编码的规范名称。
const (
	CryptoModeAESCBC = "AES-CBC"
	CryptoModeAESECB = "AES-ECB"
	CryptoModeAESGCM = "AES-GCM"

	CryptoEncodingBase64 = "Base64"
	CryptoEncodingHex    = "Hex"
)

// CryptoConfig 描述一次 HTTP 请求的请求体加密 / 响应体解密配置。
// Key / IV 可包含 {{变量}}；需要原始字节时可用 "base64:..." 或 "hex:..." 前缀。
type CryptoConfig struct {
	EncryptRequest  bool   `json:"encryptRequest,omitempty"`
	DecryptResponse bool   `json:"decryptResponse,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Key             string `json:"key,omitempty"`
	IV              string `json:"iv,omitempty"`
	Encoding        string `json:"encoding,omitempty"`
}

// NormalizeCrypto 把模式和编码收敛为规范名称，空值回退到 AES-CBC / Base64。
func (c CryptoConfig) NormalizeCrypto() CryptoConfig {
	switch strings.ToUpper(strings.TrimSpace(c.Mode)) {
	case "", "CBC", "AES", "AES-CBC":
		c.Mode = CryptoModeAESCBC
	case "ECB", "AES-ECB":
		c.Mode = CryptoModeAESECB
	case "GCM", "AES-GCM":
		c.Mode = CryptoModeAESGCM
	}
	switch strings.ToLower(strings.TrimSpace(c.Encoding)) {
	case "", "base64", "b64":
		c.Encoding = CryptoEncodingBase64
	case "hex":
		c.Encoding = CryptoEncodingHex
	}
	return c
}
