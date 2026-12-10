// Package script 是脚本运行时（pre-request / tests）的抽象层。
//
// 这是 Java 版最重的一块：原实现基于 GraalVM polyglot 24.2.1（js-community），
// 是 ES2023 全量实现 + Java 互操作，也是常驻内存的主要来源之一。
//
// Go 侧计划用 goja（纯 Go，ES5.1 + 部分 ES6），落地时需要：
//   - pm.* API 垫片（pm.environment / pm.variables / pm.response / pm.test / pm.expect）
//   - ES6 语法与 Promise 的 polyfill（goja 部分支持，async/await 需自建）
//   - 单次执行超时（防止脚本死循环卡住 UI）
//
// 骨架阶段只定义契约与 Noop 实现，UI 与 HTTP 链路不依赖具体引擎。
package script

// Phase 是脚本执行阶段。
type Phase string

const (
	// PhasePreRequest 对应 Pre-request Script。
	PhasePreRequest Phase = "pre-request"
	// PhaseTests 对应 Tests Script。
	PhaseTests Phase = "tests"
)

// Assertion 是一条断言结果（对应 pm.test 的一次调用）。
// JSON tag 供 MCP 把测试结果放进 JSON-RPC 响应，字段名保持小写风格。
type Assertion struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

// Response 是脚本可见的响应快照，避免脚本层直接依赖 httpx。
type Response struct {
	Status  int
	Headers map[string][]string
	Body    string
}

// Context 是一次脚本执行的输入。
type Context struct {
	Vars     map[string]string // 可读写的环境/集合变量
	Response *Response         // 仅 PhaseTests 有值
	Logs     []string          // console.log 的输出
}

// Engine 是脚本引擎契约。
type Engine interface {
	// Run 执行一段脚本，返回断言结果（pre-request 阶段通常为空）。
	Run(phase Phase, source string, ctx *Context) ([]Assertion, error)
}

// Noop 是不执行任何脚本的引擎：骨架阶段使用，保证链路可跑通。
type Noop struct{}

// Run 实现 Engine。
func (Noop) Run(phase Phase, source string, ctx *Context) ([]Assertion, error) {
	_ = phase
	_ = ctx
	_ = source
	return nil, nil
}
