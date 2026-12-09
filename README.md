# EasyPostman (Go)

[lakernote/easy-postman](https://github.com/lakernote/easy-postman) 的 Go 重写探索：单二进制、原生 UI（[MyGo](https://mygo.egoist.dev)）、无 JVM。

## 为什么重写

原版是 Java 17 + Swing（FlatLaf）+ GraalVM JS 的桌面应用：1973 个 Java 文件、约 34 万行、14 个 Maven 模块。常驻内存与启动速度主要由 JVM 与 GraalJS 决定。Go 侧的目标：

- 常驻内存：MyGo 官方标称原生 UI 约 44MB、带 webview 约 62MB
- 启动：无 JVM 预热
- 分发：一个可执行文件，不需要用户装 Java
- 压测：goroutine 取代线程池

## 当前进度（骨架）

| 能力 | 状态 |
|---|---|
| 工作区读写（`collections.json` / `environments.json`，格式 1:1 兼容） | 已实现 + 测试 |
| `{{变量}}` 替换 | 已实现 + 测试 |
| HTTP 执行（方法/query/header/body/Bearer/Basic/超时） | 已实现 + 测试 |
| 原生 UI（集合树 + 请求编辑 + 响应面板 + 可拖拽分隔） | 已实现（视图测试覆盖） |
| 压测引擎（并发/总数/状态码分布/P50-P95-P99） | 最小实现 + 测试 |
| 脚本引擎（pre-request / tests） | 仅接口 + Noop 实现 |
| SSE / WebSocket / multipart / cookie / 客户端证书 | 未开始 |
| Git 工作区、Mock Server、MCP、插件体系 | 未开始 |

## 运行

```bash
# 图形界面
go run . -workspace testdata/demo-workspace

# 无界面冒烟（不建窗口，便于 CI）
go run . -workspace testdata/demo-workspace -send https://httpbingo.org/get
```

## 结构

```
main.go                 入口：GUI / 无界面两种模式
internal/model          与工作区 JSON 对应的领域模型
internal/workspace      工作区读写（原子写盘）
internal/vars           {{name}} 变量替换
internal/httpx          请求执行器
internal/script         脚本引擎契约（待接 goja）
internal/perf           压测引擎
internal/view           MyGo 原生界面
testdata/demo-workspace 演示工作区
docs/                   设计与可行性文档
```
