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
	"mime/multipart"
	"net/http"
	"net/http/httptrace"
	"net/url"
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
	Proxy           string         // http://host:port
	Jar             http.CookieJar // 复用同一会话的 cookie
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

	httpReq, err := http.NewRequestWithContext(ctx, strings.ToUpper(req.Method), target, body)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	applyHeaders(httpReq, req, scope)
	if contentType != "" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", contentType)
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

	transport := &http.Transport{}
	if opt.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式关闭校验
	}
	if opt.Proxy != "" {
		if pu, err := url.Parse(opt.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	client.Transport = withDigest(transport, req, scope)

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
			if !f.Enabled || f.Key == "" || strings.EqualFold(f.Type, "File") {
				continue // 文件字段尚未支持上传，先跳过而不是塞空值
			}
			_ = w.WriteField(vars.Resolve(f.Key, scope), vars.Resolve(f.Value, scope))
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &buf, w.FormDataContentType(), nil
	}
	return nil, "", nil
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

func proxyURL(p string) func(*http.Request) (*url.URL, error) {
	if u, err := url.Parse(p); err == nil {
		return http.ProxyURL(u)
	}
	return nil
}
