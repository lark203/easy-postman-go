// Package mcp 提供最小可用的 MCP（Model Context Protocol）stdio 服务：
// 让 Codex / Claude Desktop / Cursor 之类的客户端列出工作区、列出请求并执行请求。
//
// 协议：JSON-RPC 2.0，按行分隔。实现 initialize、ping、tools/list、tools/call，
// 其余通知类消息忽略。与 Java 版的差别是不支持在服务里切换 UI 状态，也不缓存会话。
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"easy-postman-go/internal/appmeta"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/runner"
	"easy-postman-go/internal/workspace"
)

// Server 是 stdio MCP 服务。
type Server struct {
	DefaultWorkspace string
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve 处理 stdin 上的请求，直到 EOF。
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(response{JSONRPC: "2.0", ID: nil, Error: &rpcError{Code: -32700, Message: "解析失败"}})
			continue
		}
		// 通知（无 id）不需要回复。
		if len(req.ID) == 0 {
			continue
		}
		if err := enc.Encode(s.handle(req)); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handle(req request) response {
	switch req.Method {
	case "initialize":
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Result: map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "easy-postman-go", "version": appmeta.BuildVersion()},
		}}
	case "ping":
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Result: map[string]any{}}
	case "tools/list":
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Result: map[string]any{"tools": tools()}}
	case "tools/call":
		return s.callTool(req)
	default:
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Error: &rpcError{Code: -32601, Message: "不支持的方法: " + req.Method}}
	}
}

func rawID(id json.RawMessage) any {
	var v any
	if err := json.Unmarshal(id, &v); err != nil {
		return nil
	}
	return v
}

func tools() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_requests",
			"description": "列出工作区里的所有已保存请求（id、名称、方法、URL）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace": map[string]any{"type": "string", "description": "工作区目录，省略则用服务默认值"},
				},
			},
		},
		{
			"name":        "run_request",
			"description": "执行工作区里的一个已保存请求（自动应用全局/环境/集合变量、集合级继承与前后置脚本），返回状态码、耗时、响应体、脚本日志与断言结果",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace": map[string]any{"type": "string"},
					"requestId": map[string]any{"type": "string", "description": "请求 id"},
				},
				"required": []string{"requestId"},
			},
		},
		{
			"name":        "list_environments",
			"description": "列出工作区环境及其变量名（不返回值，避免泄露密钥）",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"workspace": map[string]any{"type": "string"}},
			},
		},
	}
}

func (s *Server) callTool(req request) response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Error: &rpcError{Code: -32602, Message: "参数非法"}}
	}

	var args struct {
		Workspace string `json:"workspace"`
		RequestID string `json:"requestId"`
	}
	_ = json.Unmarshal(params.Arguments, &args)
	if args.Workspace == "" {
		args.Workspace = s.DefaultWorkspace
	}

	text, err := s.dispatch(params.Name, args.Workspace, args.RequestID)
	if err != nil {
		return response{JSONRPC: "2.0", ID: rawID(req.ID), Result: map[string]any{
			"isError": true,
			"content": []map[string]any{{"type": "text", "text": err.Error()}},
		}}
	}
	return response{JSONRPC: "2.0", ID: rawID(req.ID), Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}}
}

func (s *Server) dispatch(name, dir, requestID string) (string, error) {
	ws, err := workspace.Open(dir)
	if err != nil {
		return "", err
	}
	switch name {
	case "list_requests":
		type item struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Method string `json:"method"`
			URL    string `json:"url"`
		}
		var list []item
		ws.Walk(func(n *model.Node) {
			if n.IsRequest() {
				list = append(list, item{n.Data.ID, n.Data.Name, n.Data.Method, n.Data.URL})
			}
		})
		buf, _ := json.MarshalIndent(list, "", "  ")
		return string(buf), nil
	case "list_environments":
		type item struct {
			Name   string   `json:"name"`
			Keys   []string `json:"keys"`
			Active bool
		}
		var list []item
		for _, env := range ws.Environments {
			keys := make([]string, 0, len(env.Variables))
			for _, kv := range env.Variables {
				keys = append(keys, kv.Key)
			}
			list = append(list, item{env.Name, keys, env.Active})
		}
		buf, _ := json.MarshalIndent(list, "", "  ")
		return string(buf), nil
	case "run_request":
		r := ws.FindRequest(requestID)
		if r == nil {
			return "", fmt.Errorf("找不到请求 %s", requestID)
		}
		// 与 GUI / CLI 共用 runner：全局+环境+集合变量、集合级继承、前后置脚本。
		req, scope, logs := runner.Prepare(ws, r)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := httpx.Send(ctx, req, scope, httpx.Options{Timeout: 30 * time.Second, FollowRedirects: true})
		if err != nil {
			return "", err
		}
		assertions, postLogs := runner.Finish(req, scope, res)
		allLogs := append([]string{}, logs...)
		allLogs = append(allLogs, postLogs...)
		out := map[string]any{
			"status":     res.Status,
			"duration":   res.Duration.String(),
			"body":       string(res.Body),
			"scriptLogs": allLogs,
			"tests":      assertions,
		}
		buf, _ := json.MarshalIndent(out, "", "  ")
		return string(buf), nil
	}
	return "", fmt.Errorf("未知工具: %s", name)
}
