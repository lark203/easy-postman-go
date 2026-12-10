# EasyPostman (Go)

用 Go 重写的 [EasyPostman](https://github.com/lakernote/easy-postman)：**单二进制、原生界面、无 JVM**。

界面由 [MyGo](https://mygo.egoist.dev) 直接绘制（非 WebView），请求执行、变量替换、脚本、压测全在 Go 进程内完成。
工作区文件与原版 **1:1 兼容**（`collections.json` / `environments.json`），可以直接接管原版的工作区目录。

![界面截图](docs/images/screenshot.png)

## 功能特性

**请求**

- `GET / POST / PUT / PATCH / DELETE / HEAD / OPTIONS`，query、请求头、`raw`（JSON/XML/Text）、`x-www-form-urlencoded`、`form-data`
- 重定向、超时、代理、TLS 校验开关、自动 Cookie 处理
- `SSE` 与 `WebSocket` 长连接
- 请求地址支持 `{{变量}}`：默认渲染成**蓝色变量块**，悬停显示「环境变量 名 = 值」，点击进入编辑

**组织**

- 集合树：新建子集合 / 新建请求、就地重命名（回车或失焦提交）、右键删除（二次确认）
- 集合选中后，「＋」新建的请求直接落到该集合下
- 多标签：未保存改动在标签上显示**小圆点**，悬停出现关闭按钮，支持右键「关闭 / 关闭其他 / 关闭右侧 / 关闭所有」

**变量与环境**

- 多环境切换，`{{name}}` 在请求地址、参数、请求头、表单中自动替换
- 变量高亮 + 未定义变量在悬停提示中显式标注

**调试与观测**

- 响应体（JSON 高亮、一键格式化）、响应头、测试结果、网络日志、**时间线**（DNS / TCP / TLS / 首包，`httptrace`）
- 底部控制台可拖动上边缘**调整高度**，显示请求日志与脚本 `console` 输出
- 右侧功能栏：代码片段（一键插入后置脚本）、请求概览

**脚本与测试**

- goja 运行 Postman 常用子集：`pm.test` / `pm.expect` / `pm.response` / `pm.environment.set`
- 前置脚本、后置脚本，支持断言与变量回写

**压测**

- 并发数 / 持续时间 / 状态码分布 / P50·P95·P99 / RPS，实时统计

**其他**

- 历史记录、环境管理、功能测试面板
- **MCP stdio 服务**：把工作区暴露给 AI 客户端（`list_requests` / `run_request` / `list_environments`）
- Git 工作区集成（系统 git：init / status / commit / log）
- 明暗主题切换、系统托盘、自定义标题栏

## 快速开始

要求 Go **1.27+**（见 `go.mod`），Windows / macOS / Linux 均可构建。

```bash
git clone https://github.com/lark203/easy-postman-go.git
cd easy-postman-go

# 直接运行（自带演示工作区）
go run . -workspace testdata/demo-workspace

# 编译成单文件（当前平台）
go build -o easypostman .
./easypostman -workspace testdata/demo-workspace
```

打包（生成可执行文件与 Windows 安装包）：

```bash
go tool mygo build
```

### 命令行模式

```bash
# 按工作区里保存的请求执行（带环境变量替换）
go run . -workspace testdata/demo-workspace -run demo-get

# 直接发一个 URL
go run . -workspace testdata/demo-workspace -send https://httpbingo.org/get

# 以 MCP stdio 服务运行
go run . -workspace testdata/demo-workspace -mcp
```

### 工作区

工作区就是一个目录，含两个文件：

```
my-workspace/
├── collections.json    # 集合与请求（与原版 EasyPostman 兼容）
└── environments.json   # 环境与变量
```

工作区目录必须已存在 `collections.json`；也可以直接指向原版 EasyPostman 的工作区（字段一一对应）。

## 交互速查

| 操作 | 说明 |
|---|---|
| 点集合名 | 选中该集合（右侧出现「＋ / 删除」快捷按钮） |
| 点集合左侧三角 | 展开 / 收起 |
| 右键集合 / 请求 | 新建请求、新建子集合、重命名、删除 |
| 重命名 | 输入后**回车**或**点击别处**即提交，无确定/取消按钮 |
| 标签小圆点 | 该请求有未保存改动 |
| 拖控制台上边缘 | 调整控制台高度（90~420） |
| 悬停 `{{变量}}` | 显示环境变量取值，未定义会标注 |
| 状态栏右侧 | 主题切换、设置、请求/响应布局切换、Cookie |

## 与原版对比

原版是 Java 17 + Swing（FlatLaf）+ GraalVM JS：约 1973 个 Java 文件、34 万行、14 个 Maven 模块。Go 侧重写后的实测：

| 指标 | 原版（Java） | 本仓库（Go） |
|---|---|---|
| 常驻内存 | 数百 MB 量级（JVM + GraalJS） | 工作集约 73 MB |
| 运行时依赖 | 需 JRE（安装包自带） | 无，单文件约 24 MB |
| 分发 | JAR / 安装包 | 单文件 + 7 MB 左右安装包 |
| 压测并发模型 | 线程池 | goroutine |

## 项目结构

```
main.go                 入口：GUI / -send / -run / -mcp，托盘与窗口图标
internal/model          与工作区 JSON 对应的领域模型
internal/workspace      工作区读写（原子写盘）
internal/vars           {{name}} 变量替换
internal/httpx          HTTP / SSE / WebSocket 执行器 + 时间线
internal/script         goja 脚本运行时（Postman 常用子集）
internal/perf           压测引擎
internal/mcp            MCP stdio 服务
internal/gitx           Git 工作区（系统 git）
internal/view           MyGo 原生界面
  ├─ shell.go           标题栏 / 导航栏 / 状态栏 / 控制台
  ├─ sidebar.go         集合树、请求标签栏、工作区
  ├─ request.go         请求区（地址栏、七个页签）
  ├─ urlfield.go        地址栏变量块与编辑态
  ├─ rightbar.go        右侧功能栏（代码片段 / 请求概览）
  ├─ dialogs.go         设置与 Cookie 弹窗
  └─ widgets.go         通用控件（表格、编辑器、按钮、变量高亮）
testdata/demo-workspace 演示工作区
docs/                   可行性分析、迭代变更文档、界面截图
```

## 开发与测试

```bash
go vet ./...
go test ./...          # 9 个包，含界面几何断言（ui.Tester）与变量扫描边界
```

界面测试用 MyGo 的 `ui.Tester` 在无窗口环境下渲染并断言：标签栏基线、控制台可拖拽、表格末列不被裁切、变量区间计算等。涉及像素级对齐的问题，用「窗口自截图 + 像素探针」核对，而不是靠肉眼。

## 已知限制

- 脚本不支持 `async/await`、ES Module、`require`、Chai 全量断言、`pm.sendRequest`；遇到会明确报错，不会静默忽略
- multipart 只支持文本字段，文件上传待做
- 压测目前是汇总统计，按秒采样的趋势曲线待做
- 未做 Postman / cURL 导入导出、Mock Server
- 不做 WebView 富文档预览（与原版需求方约定）

## 许可

[MIT](LICENSE) © 2026 wangss
