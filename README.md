# EasyPostman (Go)

[lakernote/easy-postman](https://github.com/lakernote/easy-postman) 的 Go 重写：单二进制、原生 UI（[MyGo](https://mygo.egoist.dev)）、无 JVM。

## 为什么重写

原版是 Java 17 + Swing（FlatLaf）+ GraalVM JS 的桌面应用：1973 个 Java 文件、约 34 万行、14 个 Maven 模块。Go 侧实测：

| 指标 | 原版（Java） | 本仓库（Go） |
|---|---|---|
| 常驻内存 | 数百 MB 量级（JVM + GraalJS） | **工作集 72.9MB / 私有 76.6MB**（实测） |
| 运行时依赖 | 需 JRE（安装包自带） | 无，单文件 24.5MB |
| 分发 | JAR / 安装包 | exe + 7.2MB 安装包 |
| 压测并发模型 | 线程池 | goroutine |

## 进度

| 能力 | 状态 |
|---|---|
| 工作区读写（`collections.json` / `environments.json`，1:1 兼容） | ✅ |
| 原生界面（导航栏 / 集合树 / 请求页签 / 响应面板 / 状态栏 / 性能 / 功能 / 环境 / 历史） | ✅ |
| HTTP：query / header / raw / urlencoded / multipart / 重定向 / 代理 / TLS / cookie | ✅ |
| SSE / WebSocket | ✅ |
| 时间线（DNS / TCP / TLS / 首包，httptrace） | ✅ |
| 脚本（goja，Postman 常用子集：pm.test / pm.expect / pm.response / 变量） | ✅ |
| 压测（并发 / 持续时间 / 状态码分布 / P50-P95-P99 / RPS） | ✅ |
| MCP stdio 服务（list_requests / run_request / list_environments） | ✅ |
| Git 工作区（系统 git：init / status / commit / log） | ✅ |
| Mock Server | ⬜ 待做 |
| Postman / cURL 导入导出 | ⬜ 待做 |
| 插件体系 | ⬜ 不做（JAR/SPI 无法迁移，已与需求方确认） |

## 运行

```bash
# 图形界面
go run . -workspace testdata/demo-workspace

# 按工作区里保存的请求执行（带环境变量）
go run . -workspace testdata/demo-workspace -run demo-get

# 直接发一个 URL
go run . -workspace testdata/demo-workspace -send https://httpbingo.org/get

# MCP stdio 服务
go run . -workspace testdata/demo-workspace -mcp

# 打包（生成 exe 与 Windows 安装包）
go tool mygo build
```

## 结构

```
main.go                 入口：GUI / -send / -run / -mcp
internal/model          与工作区 JSON 对应的领域模型
internal/workspace      工作区读写（原子写盘）
internal/vars           {{name}} 变量替换
internal/httpx          HTTP / SSE / WebSocket 执行器 + 时间线
internal/script         goja 脚本运行时（Postman 常用子集）
internal/perf           压测引擎
internal/mcp            MCP stdio 服务
internal/gitx           Git 工作区（系统 git）
internal/view           MyGo 原生界面（shell / 侧栏 / 请求 / 响应 / 各页）
testdata/demo-workspace 演示工作区
docs/                   可行性与变更文档
```

## 已知差距

- 脚本不支持 `async/await`、ES Module、`require`、Chai 全量断言、`pm.sendRequest`；遇到会报错而不是静默忽略。
- 请求体只支持文本字段的 multipart，文件上传待做。
- 压测趋势目前是汇总统计，按秒采样的曲线待做。
- 不做 webview 富文档预览（按需求方决定）。
