package httpx

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
)

// WSConn 是一条 WebSocket 连接。
type WSConn struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

// DialWS 建立 WebSocket 连接。
func DialWS(ctx context.Context, req *model.Request, scope map[string]string, opt Options) (*WSConn, error) {
	opt = applyRequestOptions(opt, req)
	// gorilla 的握手不走 http.Client，无法套 Digest 的挑战-重发层；明确报错而不是
	// 静默发一个不带认证的握手请求。HTTP / SSE 已支持 Digest。
	if req != nil && strings.EqualFold(strings.TrimSpace(req.AuthType), model.AuthTypeDigest) {
		return nil, fmt.Errorf("WebSocket 暂不支持 Digest 认证（HTTP / SSE 已支持）")
	}
	target, err := buildURL(req, scope)
	if err != nil {
		return nil, err
	}
	// gorilla 只认 ws/wss：http(s) 先等价转换。
	target = strings.Replace(target, "https://", "wss://", 1)
	target = strings.Replace(target, "http://", "ws://", 1)
	if !strings.HasPrefix(target, "ws") {
		target = "ws://" + target
	}

	header := http.Header{}
	for _, h := range req.Headers {
		if h.Enabled && h.Key != "" {
			header.Set(h.Key, h.Value)
		}
	}
	// 与 HTTP / SSE 保持一致：发送前注入 Bearer / Basic / API Key 认证
	// （API Key 放 Query 时会改写握手地址；Digest 已在上方明确拒绝）。
	if u, perr := url.Parse(target); perr == nil {
		authReq := &http.Request{Method: http.MethodGet, URL: u, Header: header}
		applyAuth(authReq, req, scope)
		header = authReq.Header
		target = authReq.URL.String()
	}

	// CookieJar 按 http(s) 语义工作，ws/wss 等价映射回去；
	// 握手请求带上匹配的 Cookie，握手响应的 Set-Cookie 也写回同一个 Jar。
	jarURL := strings.Replace(strings.Replace(target, "wss://", "https://", 1), "ws://", "http://", 1)
	if opt.Jar != nil {
		if u, perr := url.Parse(jarURL); perr == nil {
			parts := make([]string, 0)
			for _, ck := range opt.Jar.Cookies(u) {
				parts = append(parts, ck.Name+"="+ck.Value)
			}
			if len(parts) > 0 && header.Get("Cookie") == "" {
				header.Set("Cookie", strings.Join(parts, "; "))
			}
		}
	}

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	d := websocket.Dialer{HandshakeTimeout: timeout}
	if opt.Insecure {
		d.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式关闭校验
	}
	if opt.Proxy != "" {
		proxy, perr := proxyFunc(opt.Proxy)
		if perr != nil {
			return nil, perr
		}
		d.Proxy = proxy
	}

	conn, resp, err := d.DialContext(ctx, target, header)
	if resp != nil && opt.Jar != nil {
		if u, perr := url.Parse(jarURL); perr == nil {
			opt.Jar.SetCookies(u, resp.Cookies())
		}
	}
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("WebSocket 握手失败：HTTP %d", resp.StatusCode)
		}
		return nil, err
	}
	return &WSConn{conn: conn}, nil
}

// Send 发送一条文本消息。
func (c *WSConn) Send(text string) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.WriteMessage(websocket.TextMessage, []byte(text))
}

// Read 读取一条消息（阻塞，直到消息、错误或 ctx 取消）。
func (c *WSConn) Read(ctx context.Context) (string, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.conn.SetReadDeadline(deadline)
	}
	_, data, err := c.conn.ReadMessage()
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// Close 关闭连接。
func (c *WSConn) Close() error { return c.conn.Close() }
