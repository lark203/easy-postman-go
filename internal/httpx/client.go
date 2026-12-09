// Package httpx 是请求执行器：把领域模型翻译成一次真实的 HTTP 调用。
//
// 骨架阶段覆盖：方法、URL、query 参数、header、raw body、Bearer/Basic 认证、
// 超时与耗时统计。后续要补：multipart、cookie jar、SSE、WebSocket、
// 客户端证书、代理、重定向策略（Java 版对应 easy-postman-http-runtime 模块）。
package httpx

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/vars"
)

// Options 是执行选项。
type Options struct {
	Timeout  time.Duration
	Insecure bool // 跳过 TLS 校验（对应 Java 版的「忽略证书」开关）
}

// Result 是一次请求的结果。
type Result struct {
	Status   int
	Headers  http.Header
	Body     []byte
	Duration time.Duration
}

// Send 执行一次请求。vars 用于替换 URL/header/body 里的 {{name}}。
func Send(ctx context.Context, req *model.Request, scope map[string]string, opt Options) (*Result, error) {
	if req == nil {
		return nil, fmt.Errorf("请求为空")
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 30 * time.Second
	}

	url, err := buildURL(req, scope)
	if err != nil {
		return nil, err
	}

	var body io.Reader
	if !strings.EqualFold(req.BodyType, "none") && req.Body != "" {
		body = strings.NewReader(vars.Resolve(req.Body, scope))
	}

	httpReq, err := http.NewRequestWithContext(ctx, strings.ToUpper(req.Method), url, body)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	applyHeaders(httpReq, req, scope)
	applyAuth(httpReq, req, scope)

	client := &http.Client{Timeout: opt.Timeout}
	if opt.Insecure {
		client.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 用户显式开启
		}
	}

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

	return &Result{
		Status:   resp.StatusCode,
		Headers:  resp.Header,
		Body:     raw,
		Duration: time.Since(start),
	}, nil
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

func applyHeaders(r *http.Request, req *model.Request, scope map[string]string) {
	for _, h := range req.Headers {
		if !h.Enabled || h.Key == "" {
			continue
		}
		r.Header.Set(vars.Resolve(h.Key, scope), vars.Resolve(h.Value, scope))
	}
	// 没有显式 Content-Type 时，按 body 形态补一个，避免服务端按表单解析。
	if r.Header.Get("Content-Type") == "" && req.Body != "" {
		trimmed := strings.TrimSpace(req.Body)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			r.Header.Set("Content-Type", "application/json")
		}
	}
}

func applyAuth(r *http.Request, req *model.Request, scope map[string]string) {
	switch strings.ToLower(strings.TrimSpace(req.AuthType)) {
	case "bearer token", "bearer":
		if req.AuthToken != "" {
			r.Header.Set("Authorization", "Bearer "+vars.Resolve(req.AuthToken, scope))
		}
	case "basic auth", "basic":
		r.SetBasicAuth(vars.Resolve(req.AuthUser, scope), vars.Resolve(req.AuthPass, scope))
	}
}
