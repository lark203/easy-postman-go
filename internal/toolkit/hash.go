package toolkit

import (
	"crypto/hmac"
	"crypto/md5"  //nolint:gosec // 工具集需要计算 MD5 摘要，界面会提示不适合安全用途
	"crypto/sha1" //nolint:gosec // 工具集需要计算 SHA-1 摘要
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

// HashAlgorithms 是哈希工具展示的算法顺序。
var HashAlgorithms = []string{"MD5", "SHA-1", "SHA-256", "SHA-512"}

// HashResult 是单个算法的摘要结果。
type HashResult struct {
	Algorithm string
	Hex       string
	Base64    string
}

// HashText 计算文本摘要。
func HashText(text string) []HashResult {
	results, _ := HashReader(strings.NewReader(text))
	return results
}

// HashReader 以流式方式同时计算全部摘要，适合大文件，避免整文件读入内存。
func HashReader(r io.Reader) ([]HashResult, error) {
	hashers := []struct {
		name string
		h    hash.Hash
	}{
		{"MD5", md5.New()},    //nolint:gosec // 用户主动选择 MD5
		{"SHA-1", sha1.New()}, //nolint:gosec // 用户主动选择 SHA-1
		{"SHA-256", sha256.New()},
		{"SHA-512", sha512.New()},
	}
	writers := make([]io.Writer, 0, len(hashers))
	for _, item := range hashers {
		writers = append(writers, item.h)
	}
	if _, err := io.Copy(io.MultiWriter(writers...), r); err != nil {
		return nil, fmt.Errorf("读取内容计算哈希失败: %w", err)
	}
	out := make([]HashResult, 0, len(hashers))
	for _, item := range hashers {
		sum := item.h.Sum(nil)
		out = append(out, HashResult{
			Algorithm: item.name,
			Hex:       hex.EncodeToString(sum),
			Base64:    base64.StdEncoding.EncodeToString(sum),
		})
	}
	return out, nil
}

// HashFile 流式计算文件摘要。
func HashFile(path string) ([]HashResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("请选择要计算哈希的文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()
	return HashReader(f)
}

// FormatHashResults 把哈希结果整理成可复制的文本。
func FormatHashResults(results []HashResult) string {
	var b strings.Builder
	for i, r := range results {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "%s\nHEX: %s\nBase64: %s", r.Algorithm, r.Hex, r.Base64)
	}
	return b.String()
}

// HMAC 计算消息认证码。
func HMAC(algorithm string, key, message []byte) ([]byte, error) {
	var newHash func() hash.Hash
	switch strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(algorithm), "-", "")) {
	case "MD5":
		newHash = md5.New //nolint:gosec // 用户主动选择 HMAC-MD5
	case "SHA1":
		newHash = sha1.New //nolint:gosec // 用户主动选择 HMAC-SHA1
	case "SHA256":
		newHash = sha256.New
	case "SHA384":
		newHash = sha512.New384
	case "SHA512":
		newHash = sha512.New
	default:
		return nil, fmt.Errorf("不支持的 HMAC 算法 %q（支持 MD5 / SHA-1 / SHA-256 / SHA-384 / SHA-512）", algorithm)
	}
	h := hmac.New(newHash, key)
	_, _ = h.Write(message)
	return h.Sum(nil), nil
}
