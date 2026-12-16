package httpx

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"strings"

	"easy-postman-go/internal/model"
)

// SSEEvent 是一条 Server-Sent Events 事件。
type SSEEvent struct {
	Event string
	ID    string
	Data  string
}

// StreamSSE 连接 SSE 端点并逐条回调，直到 ctx 取消或服务端关闭。
func StreamSSE(ctx context.Context, req *model.Request, scope map[string]string, opt Options, onEvent func(SSEEvent)) error {
	opt = applyRequestOptions(opt, req)
	url, err := buildURL(req, scope)
	if err != nil {
		return err
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 0 // SSE 不设总超时，由 ctx 控制
	}

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	applyHeaders(httpReq, req, scope)
	applyAuth(httpReq, req, scope)
	if httpReq.Header.Get("Accept") == "" {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	httpReq.Header.Set("Cache-Control", "no-cache")

	client, err := sseClient(opt, req, scope)
	if err != nil {
		return err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("SSE 连接失败：HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var ev SSEEvent
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if ev.Data != "" || ev.Event != "" {
				onEvent(ev)
			}
			ev = SSEEvent{}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue // 注释/心跳
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			ev.Event = value
		case "id":
			ev.ID = value
		case "data":
			if ev.Data != "" {
				ev.Data += "\n"
			}
			ev.Data += value
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		return err
	}
	return ctx.Err()
}

func sseClient(opt Options, req *model.Request, scope map[string]string) (*http.Client, error) {
	client := &http.Client{}
	if opt.Jar != nil {
		client.Jar = opt.Jar
	}
	transport := &http.Transport{}
	if !opt.FollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	if opt.Insecure {
		transport.TLSClientConfig = insecureTLS()
	}
	if opt.Proxy != "" {
		proxy, err := proxyFunc(opt.Proxy)
		if err != nil {
			return nil, err
		}
		transport.Proxy = proxy
	}
	client.Transport = withDigest(transport, req, scope)
	return client, nil
}
