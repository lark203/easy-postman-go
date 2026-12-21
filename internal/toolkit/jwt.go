package toolkit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// JWTInfo 是 JWT 解析结果。签名不会在这里校验。
type JWTInfo struct {
	Algorithm string
	Header    string
	Payload   string
	HasExp    bool
	ExpiresAt time.Time
	Expired   bool
}

// DecodeJWT 解析 JWT 的 Header / Payload，并根据 exp 判断是否过期。
// 支持可选的 "Bearer " 前缀；不校验签名。
func DecodeJWT(token string, now time.Time) (JWTInfo, error) {
	s := strings.TrimSpace(token)
	if strings.HasPrefix(strings.ToLower(s), "bearer ") {
		s = strings.TrimSpace(s[len("bearer "):])
	}
	if s == "" {
		return JWTInfo{}, fmt.Errorf("请输入 JWT")
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return JWTInfo{}, fmt.Errorf("JWT 应为 3 段（Header.Payload.Signature）")
	}
	if parts[0] == "" || parts[1] == "" {
		return JWTInfo{}, fmt.Errorf("JWT 的 Header 或 Payload 为空")
	}
	headerBytes, err := decodeJWTPart(parts[0])
	if err != nil {
		return JWTInfo{}, fmt.Errorf("JWT Header 的 Base64URL 解码失败: %w", err)
	}
	payloadBytes, err := decodeJWTPart(parts[1])
	if err != nil {
		return JWTInfo{}, fmt.Errorf("JWT Payload 的 Base64URL 解码失败: %w", err)
	}
	if _, err := unmarshalJSONObject(headerBytes, "Header"); err != nil {
		return JWTInfo{}, err
	}
	payload, err := unmarshalJSONObject(payloadBytes, "Payload")
	if err != nil {
		return JWTInfo{}, err
	}
	headerPretty, err := jsonIndentBytes(headerBytes)
	if err != nil {
		return JWTInfo{}, fmt.Errorf("JWT Header 不是有效的 JSON: %w", err)
	}
	payloadPretty, err := jsonIndentBytes(payloadBytes)
	if err != nil {
		return JWTInfo{}, fmt.Errorf("JWT Payload 不是有效的 JSON: %w", err)
	}
	info := JWTInfo{
		Header:  headerPretty,
		Payload: payloadPretty,
	}
	var headerFields struct {
		Alg string `json:"alg"`
	}
	_ = json.Unmarshal(headerBytes, &headerFields)
	info.Algorithm = headerFields.Alg

	if raw, ok := payload["exp"]; ok {
		exp, err := jsonNumber(raw)
		if err != nil {
			return JWTInfo{}, fmt.Errorf("JWT Payload 的 exp 不是数字")
		}
		sec, nsec := math.Modf(exp)
		if math.IsNaN(exp) || math.IsInf(exp, 0) || sec > float64(math.MaxInt64) || sec < float64(math.MinInt64) {
			return JWTInfo{}, fmt.Errorf("JWT Payload 的 exp 超出可表示范围")
		}
		info.HasExp = true
		info.ExpiresAt = time.Unix(int64(sec), int64(nsec*float64(time.Second)))
		info.Expired = !now.Before(info.ExpiresAt)
	}
	return info, nil
}

func decodeJWTPart(part string) ([]byte, error) {
	s := stripWhitespace(part)
	if s == "" {
		return nil, fmt.Errorf("内容为空")
	}
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding} {
		out, err := enc.DecodeString(s)
		if err == nil {
			return out, nil
		}
	}
	return nil, fmt.Errorf("不是有效的 Base64URL 数据")
}

func unmarshalJSONObject(data []byte, name string) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("JWT %s 不是有效的 JSON 对象: %w", name, err)
	}
	if obj == nil {
		return nil, fmt.Errorf("JWT %s 不是 JSON 对象", name)
	}
	return obj, nil
}

func jsonIndentBytes(data []byte) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, bytes.TrimSpace(data), "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func jsonNumber(raw json.RawMessage) (float64, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return 0, err
	}
	n, ok := v.(json.Number)
	if !ok {
		return 0, fmt.Errorf("不是数字")
	}
	return n.Float64()
}
