package httpx

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"easy-postman-go/internal/cryptox"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/vars"
)

// resolveCryptoKeyIV 解析加解密配置里的密钥和 IV（支持 {{变量}} 与 base64: / hex: 前缀）。
func resolveCryptoKeyIV(cfg *model.CryptoConfig, scope map[string]string) (string, string, error) {
	if cfg == nil {
		return "", "", nil
	}
	key := strings.TrimSpace(vars.Resolve(cfg.Key, scope))
	iv := strings.TrimSpace(vars.Resolve(cfg.IV, scope))
	if strings.Contains(key, "{{") || strings.Contains(key, "}}") {
		return "", "", fmt.Errorf("加密密钥中存在未解析变量")
	}
	if strings.Contains(iv, "{{") || strings.Contains(iv, "}}") {
		return "", "", fmt.Errorf("加密 IV 中存在未解析变量")
	}
	if key == "" {
		return "", "", fmt.Errorf("请求加解密已启用，但密钥为空")
	}
	return key, iv, nil
}

// encryptRequestBody 对最终请求体加密；空请求体保持为空。返回的 Content-Type 默认用
// text/plain（调用方显式设置的请求头仍优先），避免把 Base64 密文标成 application/json。
func encryptRequestBody(body io.Reader, contentType string, cfg *model.CryptoConfig, key, iv string) (io.Reader, string, error) {
	if cfg == nil || !cfg.EncryptRequest || body == nil {
		return body, contentType, nil
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, "", fmt.Errorf("读取请求体失败: %w", err)
	}
	if len(raw) == 0 {
		return nil, contentType, nil
	}
	enc, err := cryptox.Encrypt(raw, key, iv, *cfg)
	if err != nil {
		return nil, "", fmt.Errorf("请求体加密失败: %w", err)
	}
	return bytes.NewReader(enc), "text/plain", nil
}

// decryptResponseBody 在读取响应、交给脚本和界面之前还原明文响应体。
func decryptResponseBody(raw []byte, cfg *model.CryptoConfig, key, iv string) ([]byte, error) {
	if cfg == nil || !cfg.DecryptResponse || len(raw) == 0 {
		return raw, nil
	}
	plain, err := cryptox.Decrypt(raw, key, iv, *cfg)
	if err != nil {
		return nil, fmt.Errorf("响应体解密失败: %w", err)
	}
	return plain, nil
}
