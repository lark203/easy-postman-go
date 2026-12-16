// Package httpx 是请求执行器：把领域模型翻译成一次真实的 HTTP 调用。
//
// 覆盖：方法、URL、query、header、raw / form-data / x-www-form-urlencoded、
// Bearer / Basic 认证、代理、重定向策略、TLS 校验开关、cookie jar，
// 以及 httptrace 采集的 DNS / 连接 / TLS / 首包耗时（供「时间线」页展示）。
package httpx

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/vars"
)

// Options 是执行选项。
type Options struct {
	Timeout         time.Duration
	Insecure        bool           // 跳过 TLS 校验
	FollowRedirects bool           // false 时把 3xx 原样返回
	Proxy           string         // http://host:port、socks5://user:pass@host:port
	Jar             http.CookieJar // 复用同一会话的 cookie
	// Transport 可选的共享连接池。为空时 Send 会为本次请求新建 Transport 并在
	// 结束后关闭空闲连接；压测等高频调用方应传入同一个 Transport 复用长连接。
	// Transport 非空时，TLS 与代理由该 Transport 自己持有，Options.Insecure / Proxy 不生效。
	Transport http.RoundTripper
}

// Timing 是请求各阶段耗时。
type Timing struct {
	DNS     time.Duration
	Connect time.Duration
	TLS     time.Duration
	TTFB    time.Duration
}

// Result 是一次请求的结果。
type Result struct {
	Status   int
	Headers  http.Header
	Body     []byte
	Duration time.Duration
	Timing   Timing
	Cookies  []*http.Cookie
}

// Send 执行一次请求。scope 用于替换 URL/header/body 里的 {{name}}。
func Send(ctx context.Context, req *model.Request, scope map[string]string, opt Options) (*Result, error) {
	if req == nil {
		return nil, fmt.Errorf("请求为空")
	}
	opt = applyRequestOptions(opt, req)
	if opt.Timeout <= 0 {
		opt.Timeout = 30 * time.Second
	}

	target, err := buildURL(req, scope)
	if err != nil {
		return nil, err
	}

	body, contentType, err := buildBody(req, scope)
	if err != nil {
		return nil, err
	}
	cryptoKey, cryptoIV := "", ""
	if req.Crypto != nil && (req.Crypto.EncryptRequest || req.Crypto.DecryptResponse) {
		cryptoKey, cryptoIV, err = resolveCryptoKeyIV(req.Crypto, scope)
		if err != nil {
			return nil, err
		}
		body, contentType, err = encryptRequestBody(body, contentType, req.Crypto, cryptoKey, cryptoIV)
		if err != nil {
			return nil, err
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, strings.ToUpper(req.Method), target, body)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	applyHeaders(httpReq, req, scope)
	if contentType != "" {
		// form-data 的 boundary 必须与 body 一致：即使请求头里已有 Content-Type
		// （如原版导入的 multipart/form-data，不带 boundary），也必须用生成的替换，
		// 否则服务端拿不到 boundary，解析不出任何字段。
		existing := httpReq.Header.Get("Content-Type")
		if existing == "" || strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
			httpReq.Header.Set("Content-Type", contentType)
		}
	}
	applyAuth(httpReq, req, scope)

	// httptrace 采集时间线。
	var (
		mu       sync.Mutex
		timing   Timing
		dnsStart time.Time
		conStart time.Time
		tlsStart time.Time
		gotConn  time.Time
	)
	httpReq = httpReq.WithContext(httptrace.WithClientTrace(httpReq.Context(), &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			mu.Lock()
			timing.DNS = time.Since(dnsStart)
			mu.Unlock()
		},
		ConnectStart: func(string, string) { conStart = time.Now() },
		ConnectDone: func(_, _ string, _ error) {
			mu.Lock()
			timing.Connect = time.Since(conStart)
			mu.Unlock()
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			mu.Lock()
			timing.TLS = time.Since(tlsStart)
			mu.Unlock()
		},
		GotConn: func(httptrace.GotConnInfo) { gotConn = time.Now() },
		GotFirstResponseByte: func() {
			mu.Lock()
			if !gotConn.IsZero() {
				timing.TTFB = time.Since(gotConn)
			}
			mu.Unlock()
		},
	}))

	client := &http.Client{Timeout: opt.Timeout}
	if opt.Jar != nil {
		client.Jar = opt.Jar
	}
	if !opt.FollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	var base http.RoundTripper
	if opt.Transport != nil {
		base = opt.Transport
	} else {
		transport := &http.Transport{}
		if opt.Insecure {
			transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式关闭校验
		}
		if opt.Proxy != "" {
			proxy, err := proxyFunc(opt.Proxy)
			if err != nil {
				return nil, err
			}
			transport.Proxy = proxy
		}
		// 单次请求自建的 Transport 用完即关闭空闲连接，避免长期运行 / 压测时
		// 残留大量 idle connection，耗尽本地临时端口。
		defer transport.CloseIdleConnections()
		base = transport
	}
	client.Transport = withDigest(base, req, scope)

	start := time.Now()
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if req.Crypto != nil && req.Crypto.DecryptResponse {
		raw, err = decryptResponseBody(raw, req.Crypto, cryptoKey, cryptoIV)
		if err != nil {
			return nil, err
		}
	}

	mu.Lock()
	elapsed := time.Since(start)
	final := timing
	mu.Unlock()

	return &Result{
		Status:   resp.StatusCode,
		Headers:  resp.Header,
		Body:     raw,
		Duration: elapsed,
		Timing:   final,
		Cookies:  resp.Cookies(),
	}, nil
}

// ResolveURL 返回请求实际要发出的 URL：{{变量}} 替换、查询参数合并、缺 scheme 补 http://。
// 网络日志与历史用它记录「真实地址」，而不是 {{baseUrl}} 这类模板。
func ResolveURL(req *model.Request, scope map[string]string) (string, error) {
	return buildURL(req, scope)
}

func buildURL(req *model.Request, scope map[string]string) (string, error) {
	raw := strings.TrimSpace(vars.Resolve(req.URL, scope))
	if raw == "" {
		return "", fmt.Errorf("URL 为空")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("URL 非法: %w", err)
	}

	q := u.Query()
	for _, p := range req.Params {
		if !p.Enabled || p.Key == "" {
			continue
		}
		q.Add(vars.Resolve(p.Key, scope), vars.Resolve(p.Value, scope))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// buildBody 依据 bodyType 组装请求体，返回 body 与应设置的 Content-Type。
func buildBody(req *model.Request, scope map[string]string) (io.Reader, string, error) {
	switch strings.ToLower(req.BodyType) {
	case "raw":
		if req.Body == "" {
			return nil, "", nil
		}
		text := vars.Resolve(req.Body, scope)
		ct := ""
		t := strings.TrimSpace(text)
		if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			ct = "application/json"
		}
		return strings.NewReader(text), ct, nil

	case "x-www-form-urlencoded":
		values := url.Values{}
		for _, f := range req.Urlencoded {
			if f.Enabled && f.Key != "" {
				values.Add(vars.Resolve(f.Key, scope), vars.Resolve(f.Value, scope))
			}
		}
		return strings.NewReader(values.Encode()), "application/x-www-form-urlencoded", nil

	case "form-data":
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, f := range req.FormData {
			if !f.Enabled || strings.TrimSpace(f.Key) == "" {
				continue
			}
			field := vars.Resolve(f.Key, scope)
			if strings.EqualFold(strings.TrimSpace(f.Type), "File") {
				path := strings.TrimSpace(vars.Resolve(f.Value, scope))
				if path == "" {
					continue // 还没选文件的文件行跳过
				}
				if err := writeFormFile(w, field, path); err != nil {
					return nil, "", err
				}
				continue
			}
			if err := w.WriteField(field, vars.Resolve(f.Value, scope)); err != nil {
				return nil, "", err
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &buf, w.FormDataContentType(), nil

	case "binary":
		path := strings.TrimSpace(vars.Resolve(req.Body, scope))
		if path == "" {
			return nil, "", nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("读取请求体文件失败: %w", err)
		}
		return bytes.NewReader(data), detectContentType(path), nil
	}
	return nil, "", nil
}

// quoteEscaper 按 multipart 头部的规则转义引号与反斜杠。
var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

func escapeQuotes(s string) string { return quoteEscaper.Replace(s) }

// detectContentType 按文件扩展名推断 MIME，未知时退回 application/octet-stream。
func detectContentType(path string) string {
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// ContentTypeForFile 按扩展名推断文件 MIME（界面切到 binary / 选择文件时同步请求头用）。
func ContentTypeForFile(path string) string { return detectContentType(path) }

// writeFormFile 把一个本地文件作为 multipart 文件段写入（同名多行即多文件）。
func writeFormFile(w *multipart.Writer, field, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开上传文件失败: %w", err)
	}
	defer f.Close()
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`,
		escapeQuotes(field), escapeQuotes(filepath.Base(path))))
	h.Set("Content-Type", detectContentType(path))
	part, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return fmt.Errorf("读取上传文件失败: %w", err)
	}
	return nil
}

func applyHeaders(r *http.Request, req *model.Request, scope map[string]string) {
	for _, h := range req.Headers {
		if !h.Enabled || h.Key == "" {
			continue
		}
		r.Header.Set(vars.Resolve(h.Key, scope), vars.Resolve(h.Value, scope))
	}
}

func applyAuth(r *http.Request, req *model.Request, scope map[string]string) {
	switch strings.ToLower(strings.TrimSpace(req.AuthType)) {
	case "bearer token", "bearer":
		if v, ok := resolveAuthValue(req.AuthToken, scope, false); ok {
			r.Header.Set("Authorization", "Bearer "+v)
		}
	case "basic auth", "basic":
		user, okUser := resolveAuthValue(req.AuthUser, scope, false)
		pass, okPass := resolveAuthValue(req.AuthPass, scope, true)
		if okUser && okPass {
			r.SetBasicAuth(user, pass)
		}
	case "api key":
		name, okName := resolveAuthValue(req.AuthKeyName, scope, false)
		value, okValue := resolveAuthValue(req.AuthKeyValue, scope, false)
		if !okName || !okValue {
			return
		}
		if model.IsQueryPlacement(req.AuthKeyPlace) {
			q := r.URL.Query()
			q.Set(name, value)
			r.URL.RawQuery = q.Encode()
		} else {
			r.Header.Set(name, value)
		}
	case "digest auth", "digest":
		// Digest 需要在收到 401 + WWW-Authenticate 挑战后计算 response 并重发，
		// 由 digestRoundTripper 处理，这里不预先写 Authorization。
	}
}

// resolveAuthValue 解析认证字段里的 {{变量}}。
//
// 与 Java 版 PreparedRequestFinalizer 一致：仍含未解析占位符时不注入该字段，
// 避免把 "{{token}}" 这样的模板字面量当成真实凭据发出去；allowEmpty 用于
// Basic 密码这类允许为空、但不能含未解析占位符的字段。
func resolveAuthValue(raw string, scope map[string]string, allowEmpty bool) (string, bool) {
	v := vars.Resolve(raw, scope)
	if strings.Contains(v, "{{") && strings.Contains(v, "}}") {
		return "", false
	}
	if v == "" && !allowEmpty {
		return "", false
	}
	return v, true
}

func insecureTLS() *tls.Config {
	return &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式关闭校验
}

// proxyFunc 解析代理地址；没有 scheme 时按 HTTP 代理处理。非法地址直接报错，
// 不能静默回退成直连。
func proxyFunc(p string) (func(*http.Request) (*url.URL, error), error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return nil, nil
	}
	if !strings.Contains(p, "://") {
		p = "http://" + p
	}
	u, err := url.Parse(p)
	if err != nil {
		return nil, fmt.Errorf("代理地址无效 %q: %w", p, err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("不支持的代理协议 %q（支持 http / https / socks5 / socks5h）", u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" {
		return nil, fmt.Errorf("代理地址缺少主机名: %q", p)
	}
	return http.ProxyURL(u), nil
}
