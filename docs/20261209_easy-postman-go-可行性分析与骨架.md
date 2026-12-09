# EasyPostman Go 重写：可行性与骨架

日期：2026-12-09
仓库：`D:\workbuddy\easy-postman-go`（骨架） / `D:\workbuddy\easy-postman`（Java 原版，仅作只读参考）

## 一、结论先行

**技术可行，但不是"翻译一遍"的量级。** 原版是 1973 个 Java 文件、约 34 万行、14 个 Maven 模块的成熟桌面应用；按 Go 的表达密度折算，等价实现约 9–12 万行。真正的工作量不在 HTTP（Go 反而更强），而在 **Swing 界面（653 个文件直接 import `javax.swing`）** 和 **GraalJS 脚本兼容**。

推荐路线：**MyGo 原生 UI + Go 核心库**，按垂直切片推进，先保证「打开工作区 → 选中请求 → 发送 → 看响应」这条主链路，再逐块补齐压测、脚本、Git、MCP。

## 二、原版现状（实测数据，非估算）

| 指标 | 数值 | 来源 |
|---|---|---|
| Java 文件数 | 1973 | `find . -name "*.java" \| wc -l` |
| Java 代码行数 | 340,032 | 逐文件 `wc -l` 求和 |
| Maven 模块 | 14 | 根 `pom.xml` |
| 直接使用 Swing 的文件 | 653 | `grep -rl javax.swing` |
| UI 面板类（app/panel） | 330 个文件 | 目录统计 |
| 脚本引擎 | GraalVM polyglot 24.2.1 + js-community | `pom.xml` |
| HTTP | OkHttp 5.5.0（含 sse / brotli / tls） | `pom.xml` |
| Git | JGit 7.3.0 + ssh.apache | `pom.xml` |
| 其他重依赖 | FlatLaf、RSyntaxTextArea、MigLayout、JFreeChart、Jedis、Hutool、Jackson 3 | `pom.xml` |

模块规模（文件数）：`app` 1222、`performance-core` 160、`plugins` 133、`ui` 128、`http-runtime` 91、`foundation` 70、`platform` 58、`request-core` 36、`plugin-api` 24、`plugin-runtime` 18、`collection-core` 14、`mock-core` 14、`mcp` 5。

> 内存对比：原版常驻内存由 JVM 堆 + GraalJS 上下文构成，桌面端通常落在数百 MB 量级（未实测，属经验值）；MyGo 官方标称原生 UI 约 44MB、带 webview 约 62MB。这是重写的主要收益，但**必须自己实测才算数**。

## 三、模块级可行性

| 原模块 | Go 方案 | 难度 | 风险点 |
|---|---|---|---|
| foundation / collection-core / request-core | `internal/model`、`internal/workspace` | 低 | 无；JSON 结构已 1:1 复刻 |
| http-runtime | `net/http` + `gorilla/websocket` + 自写 SSE | 中 | 多部分表单、cookie jar、证书、代理、重定向策略需逐项对齐 |
| performance-core（160 文件） | goroutine worker pool + 直方图 | 中 | 定时器、提取器、分布式 master/worker 要重做协议 |
| mcp | 官方 Go MCP SDK | 低 | 工具入参/返回需与 Java 版保持一致 |
| mock-core | `net/http` 动态路由 | 低 | 无 |
| ui（128）+ app/panel（330） | MyGo `ui` 组件 | **高** | 最大工作量；JSON 树、多标签、拖拽、主题、i18n 需自建 |
| plugin-api / plugin-runtime | **无法复用**：JAR + SPI 是 JVM 专属 | 高 | 只能重新定义插件协议（WASM 或进程外 JSON-RPC），属破坏性变更 |
| app（1222） | `internal/view` + service 分层 | 高 | 业务规则散落，需要按功能重新归拢 |

## 四、四个真实风险

1. **脚本引擎不兼容（最高优先级）**
   GraalJS 是 ES2023 全量 + Java 互操作；Go 侧 goja 只到 ES5.1 加部分 ES6，`async/await` 不支持。Postman 风格脚本里 `pm.test` / `pm.expect` / `pm.response.json()` 都要自建垫片。
   对策：先做兼容矩阵（哪些语法不支持就明确报错），再逐步补 polyfill；确实需要全量 ES2023 时才考虑 quickjs（引入 cgo，破坏纯 Go 交叉编译）。

2. **插件生态归零**
   Java 插件是 JAR + ServiceLoader，Go 无法加载。要么放弃插件兼容，要么定义新协议。这一点必须提前和用户讲清楚，不能默认"重写后插件还能用"。

3. **UI 是主要成本，不是次要成本**
   653 个 Swing 文件里包含大量手写布局与自定义绘制。MyGo 提供 code-editor（Zed 风格，语法高亮/折叠/多光标）、table（虚拟化）、tree、outline、tabs、split、sidebar、web-view，可覆盖 70% 左右的形态，剩下的自绘组件要按需实现。

4. **MyGo 版本策略**
   最新稳定版 v0.11.1；另有 v1.0.0-beta.8。beta 期 API 仍会变，骨架锁 v0.11.1，升级单独开分支验证。

## 五、MyGo 还是 GPUI

| 维度 | MyGo（Go） | GPUI（Rust） |
|---|---|---|
| 语言与团队 | Go，与现有 bestuav-go / bestuav-mygo 经验一致 | Rust，需要重新积累 |
| 内存 | 原生 UI 约 44MB，webview 约 62MB | 更低（无 GC），但优势在本项目不是瓶颈 |
| 组件 | 内置 editor / table / tree / split / tabs / sidebar / web-view | 生态早期，组件多需自绘 |
| 复用现有生态 | `net/http`、`encoding/json`、go-git、goja 直接可用 | HTTP/JSON/Git/脚本全部要换 Rust 库 |
| 渲染 | Direct3D 11 / Metal / OpenGL，纯 Go 无 cgo | GPU 自绘，性能上限更高 |
| 结论 | **选它** | 只有当"编辑器体验"是唯一核心竞争力、且团队愿意转 Rust 时才值得 |

## 六、已搭好的骨架

```
easy-postman-go/
├── main.go                  GUI / 无界面（-send）两种模式
├── mygo.json                com.easypostman.go, 0.1.0
├── internal/
│   ├── model/               与工作区 JSON 1:1 的领域模型
│   ├── workspace/           打开/保存（临时文件 + rename 原子写）
│   ├── vars/                {{name}} 替换（未定义原样保留）
│   ├── httpx/               请求执行器（方法/query/header/body/Bearer/Basic/超时）
│   ├── script/              脚本引擎契约 + Noop（待接 goja）
│   ├── perf/                压测最小闭环（并发/总数/状态码/P50-P95-P99/RPS）
│   └── view/                MyGo 原生界面（树 + 编辑器 + 响应面板）
├── testdata/demo-workspace/ 演示工作区（格式与原版一致）
└── docs/                    本文档
```

界面布局：左侧集合树（默认展开），右侧「方法下拉 + URL 输入 + 发送」，中间按 55% 垂直分割——上半 Headers/Body 分页，下半响应（状态码 · 耗时 · 大小 + JSON 美化）。发送走 goroutine，结果通过 `win.Update` 回主线程，不阻塞帧。

## 七、验证结果（本次实测）

| 项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 无告警 |
| `go test ./...` | 全部通过（httpx / vars / workspace / perf / 视图测试） |
| 真实请求冒烟 | `-send https://httpbingo.org/get` → `200 OK · 1.316s · 722 B` |
| GUI 启动冒烟 | 运行 8 秒无异常、无错误输出，被 timeout 正常终止（事件循环正常） |
| 二进制体积 | 19MB（单文件，无需 JVM） |
| 验证产物 | `.verify-app.exe` 已删除并复核 |

视图测试用 `ui.NewTester` 在无窗口环境渲染真实界面，点击「POST JSON」后断言 URL 与方法已切换——UI 改动可以进 CI。

## 八、后续路线

- **P1 请求链路补全**：multipart、cookie jar、重定向策略、代理、客户端证书、SSE、WebSocket；集合/请求的增删改与保存。
- **P2 脚本引擎**：goja + `pm.*` 垫片 + 断言结果面板；明确不支持的语法清单。
- **P3 压测**：线程组语义、定时器、提取器、实时曲线（复用 chart 组件）、HTML 报告。
- **P4 协作与集成**：Git 工作区（go-git）、Mock Server、MCP Server、headless CLI 参数对齐。
- **P5 插件与分发**：新插件协议（WASM 优先）、安装包与自动更新（`go tool mygo build`）。

## 九、待决策

1. 脚本兼容底线：只保证 Postman 常用子集，还是要追平 ES2023？（决定 goja 还是 quickjs）
2. 插件：彻底放弃 Java 插件，还是做一层 JVM 桥（违背"去 JVM"目标，不建议）。
3. 是否需要保留 webview 形态的富文档预览（MyGo 支持同应用混用两种窗口）。
