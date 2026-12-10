// Package runner 提供 GUI 之外的入口（CLI / MCP）共用的「一次请求执行」准备逻辑：
//
//   - 变量作用域：全局(globals.json) < 环境(active) < 集合(父链变量)
//   - 集合级继承：auth / 公共请求头 / 前后置脚本，只在发送副本上生效
//   - 前置脚本执行（可改写变量）、后置脚本断言收集
//
// GUI 不直接使用本包：界面上未保存的全局变量编辑存在 App 内存态里，
// 若在这里重新读盘会把用户刚输入但尚未保存的值丢掉。两者共用
// workspace.ApplyInheritance 与 vars.Resolve，语义保持一致。
package runner

import (
	"strings"

	"easy-postman-go/internal/globals"
	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/script"
	"easy-postman-go/internal/workspace"
)

// Scope 合并完整变量表：全局 < 环境 < 集合。
// 动态变量由 vars.Resolve 在执行器里统一处理，不需要进这张表。
// 第二个返回值是非致命警告（globals.json 损坏 / 读取失败），不阻断发送。
func Scope(ws *workspace.Workspace, requestID string) (map[string]string, []string) {
	scope := make(map[string]string)
	var logs []string
	if ws == nil {
		return scope, logs
	}
	if ws.Dir != "" {
		gs, err := globals.Open(ws.Dir)
		if err != nil {
			logs = append(logs, "全局变量加载提示："+err.Error())
		}
		if gs != nil {
			if w := gs.Warning(); w != "" {
				logs = append(logs, w)
			}
			for k, v := range gs.Map() {
				scope[k] = v
			}
		}
	}
	for k, v := range ws.ActiveVariables() {
		scope[k] = v
	}
	for k, v := range ws.CollectionVariables(requestID) {
		scope[k] = v
	}
	return scope, logs
}

// Prepare 按 Java 版语义准备一次请求执行，返回发送副本、变量表与日志。
//
// 日志包含：全局变量加载警告、父级未配置认证提示、前置脚本错误与 console 输出。
// 传入的 r 不会被修改（编辑态 / 工作区对象保持原样）。
func Prepare(ws *workspace.Workspace, r *model.Request) (*model.Request, map[string]string, []string) {
	if r == nil {
		return nil, map[string]string{}, nil
	}
	scope, logs := Scope(ws, r.ID)

	var req *model.Request
	if ws != nil {
		var info workspace.Inheritance
		req, info = ws.ApplyInheritance(r.ID, r)
		if strings.EqualFold(strings.TrimSpace(r.AuthType), model.AuthTypeInherit) && !info.AuthConfigured {
			if info.ChainFound {
				logs = append(logs, "父级未配置认证，已按无认证发送")
			} else {
				logs = append(logs, "未找到父级集合，已按无认证发送")
			}
		}
	} else {
		cp := *r
		cp.Headers = append([]model.KV(nil), r.Headers...)
		req = &cp
	}

	if strings.TrimSpace(req.Prescript) != "" {
		ctx := &script.Context{Vars: scope}
		if _, err := (script.Goja{}).Run(script.PhasePreRequest, req.Prescript, ctx); err != nil {
			logs = append(logs, "前置脚本错误："+err.Error())
		}
		for _, line := range ctx.Logs {
			logs = append(logs, "console: "+line)
		}
		scope = ctx.Vars
	}
	return req, scope, logs
}

// Finish 执行合并后的后置脚本，返回断言结果与日志。
func Finish(req *model.Request, scope map[string]string, res *httpx.Result) ([]script.Assertion, []string) {
	var logs []string
	if req == nil || res == nil || strings.TrimSpace(req.Postscript) == "" {
		return []script.Assertion{}, logs
	}
	ctx := &script.Context{
		Vars: scope,
		Response: &script.Response{
			Status:  res.Status,
			Headers: res.Headers,
			Body:    string(res.Body),
		},
	}
	assertions, err := (script.Goja{}).Run(script.PhaseTests, req.Postscript, ctx)
	if err != nil {
		logs = append(logs, "后置脚本错误："+err.Error())
	}
	for _, line := range ctx.Logs {
		logs = append(logs, "console: "+line)
	}
	if assertions == nil {
		assertions = []script.Assertion{}
	}
	return assertions, logs
}
