package httpx

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"easy-postman-go/internal/model"
)

// withDigest 在请求使用 Digest 认证时，把 transport 包一层「401 挑战 → 计算 → 重发」。
//
// 用 RoundTripper 而不是在 Send 里手工发两次，是为了让 httptrace、CookieJar、
// 重定向等既有逻辑都不受影响；Digest 只是透明地多一次往返。
func withDigest(base http.RoundTripper, req *model.Request, scope map[string]string) http.RoundTripper {
	if !strings.EqualFold(strings.TrimSpace(req.AuthType), model.AuthTypeDigest) {
		return base
	}
	user, okUser := resolveAuthValue(req.AuthUser, scope, false)
	pass, okPass := resolveAuthValue(req.AuthPass, scope, true)
	if !okUser || !okPass {
		return base
	}
	return &digestTransport{base: base, user: user, pass: pass}
}

type digestTransport struct {
	base       http.RoundTripper
	user, pass string
}

func (d *digestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := d.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	params, ok := parseDigestChallenge(resp.Header.Values("WWW-Authenticate"))
	// 有 body 但拿不到 GetBody 时无法重发，原样返回 401（不吞掉响应）。
	if !ok || (req.Body != nil && req.GetBody == nil) {
		return resp, nil
	}

	// 401 的响应体必须读完并关闭，连接才能复用；重发失败时把它还原成可读的空壳。
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	_ = resp.Body.Close()
	restore := func() { resp.Body = io.NopCloser(bytes.NewReader(body)) }

	auth, err := digestAuthorization(req.Method, req.URL.RequestURI(), params, d.user, d.pass)
	if err != nil {
		restore()
		return resp, nil
	}

	clone := req.Clone(req.Context())
	if req.GetBody != nil {
		b, gerr := req.GetBody()
		if gerr != nil {
			restore()
			return resp, nil
		}
		clone.Body = b
	}
	clone.Header.Set("Authorization", auth)
	return d.base.RoundTrip(clone)
}

// parseDigestChallenge 从 WWW-Authenticate 里挑出 Digest 挑战并解析参数。
// 可能有多个挑战（Basic 与 Digest 并存），只取第一个 Digest。
func parseDigestChallenge(values []string) (map[string]string, bool) {
	for _, v := range values {
		s := strings.TrimSpace(v)
		if len(s) < 6 || !strings.EqualFold(s[:6], "Digest") {
			continue
		}
		return parseAuthParams(strings.TrimSpace(s[6:])), true
	}
	return nil, false
}

// parseAuthParams 解析 key=value / key="value"。
// 逗号是分隔符，但引号内的逗号属于值（qop="auth,auth-int" 这种写法很常见）。
func parseAuthParams(s string) map[string]string {
	out := make(map[string]string)
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ',' || s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && s[i] != '=' && s[i] != ',' {
			i++
		}
		if i >= len(s) || s[i] != '=' {
			for i < len(s) && s[i] != ',' {
				i++
			}
			continue
		}
		key := strings.ToLower(strings.TrimSpace(s[start:i]))
		i++ // 跳过 '='
		var val strings.Builder
		if i < len(s) && s[i] == '"' {
			i++
			for i < len(s) {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					val.WriteByte(s[i])
					i++
					continue
				}
				if s[i] == '"' {
					i++
					break
				}
				val.WriteByte(s[i])
				i++
			}
		} else {
			for i < len(s) && s[i] != ',' {
				val.WriteByte(s[i])
				i++
			}
		}
		out[key] = strings.TrimSpace(val.String())
	}
	return out
}

// digestAuthorization 依据挑战生成 Authorization 头。
func digestAuthorization(method, uri string, p map[string]string, user, pass string) (string, error) {
	nonce := p["nonce"]
	if nonce == "" {
		return "", fmt.Errorf("Digest 挑战缺少 nonce")
	}
	algorithm := strings.ToUpper(strings.TrimSpace(p["algorithm"]))
	if algorithm == "" {
		algorithm = "MD5"
	}
	if _, ok := digestHash(algorithm); !ok {
		return "", fmt.Errorf("不支持的 Digest 算法 %q", algorithm)
	}

	// qop 可能是 "auth,auth-int"；当前只实现 auth（清单要求），没有 auth 时按 RFC 2617 旧式计算。
	qop := ""
	for _, q := range strings.Split(strings.ToLower(p["qop"]), ",") {
		if strings.TrimSpace(q) == "auth" {
			qop = "auth"
			break
		}
	}

	cnonce := randomHex(8)
	nc := "00000001"
	response, err := digestResponse(method, uri, algorithm, p["realm"], nonce, nc, cnonce, qop, user, pass)
	if err != nil {
		return "", err
	}

	parts := []string{
		`username=` + quoteDigest(user),
		`realm=` + quoteDigest(p["realm"]),
		`nonce=` + quoteDigest(nonce),
		`uri=` + quoteDigest(uri),
		`response=` + quoteDigest(response),
		`algorithm=` + algorithm,
	}
	if qop != "" {
		parts = append(parts, `qop=`+qop, `nc=`+nc, `cnonce=`+quoteDigest(cnonce))
	}
	if opaque := p["opaque"]; opaque != "" {
		parts = append(parts, `opaque=`+quoteDigest(opaque))
	}
	return "Digest " + strings.Join(parts, ", "), nil
}

// digestResponse 按 RFC 7616 计算 response 摘要。
//
// HA1 = H(user:realm:pass)，-sess 算法再 H(HA1:nonce:cnonce)；
// HA2 = H(method:uri)；qop=auth 时 response = H(HA1:nonce:nc:cnonce:qop:HA2)，
// 无 qop 时退回 RFC 2617 的 response = H(HA1:nonce:HA2)。
func digestResponse(method, uri, algorithm, realm, nonce, nc, cnonce, qop, user, pass string) (string, error) {
	algorithm = strings.ToUpper(strings.TrimSpace(algorithm))
	h, ok := digestHash(algorithm)
	if !ok {
		return "", fmt.Errorf("不支持的 Digest 算法 %q", algorithm)
	}
	ha1 := h(user + ":" + realm + ":" + pass)
	if strings.HasSuffix(algorithm, "-SESS") {
		ha1 = h(ha1 + ":" + nonce + ":" + cnonce)
	}
	ha2 := h(method + ":" + uri)
	if qop == "auth" {
		return h(strings.Join([]string{ha1, nonce, nc, cnonce, qop, ha2}, ":")), nil
	}
	return h(strings.Join([]string{ha1, nonce, ha2}, ":")), nil
}

func digestHash(algorithm string) (func(string) string, bool) {
	switch algorithm {
	case "MD5", "MD5-SESS":
		return func(s string) string {
			sum := md5.Sum([]byte(s)) //nolint:gosec // Digest 规范要求 MD5
			return hex.EncodeToString(sum[:])
		}, true
	case "SHA-256", "SHA-256-SESS":
		return func(s string) string {
			sum := sha256.Sum256([]byte(s))
			return hex.EncodeToString(sum[:])
		}, true
	default:
		return nil, false
	}
}

func quoteDigest(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
