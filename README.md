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
- 导入 / 导出：EasyPostman 原生格式、Postman Collection v2.1、环境、cURL、HAR
- 认证：Bearer Token / Basic / API Key（Header 或 Query）/ Digest（RFC 7616 子集），支持集合级继承
- 请求地址支持 `{{变量}}`：默认渲染成**蓝色变量块**，悬停显示变量来源与取值，点击进入编辑

**组织**

- 集合树：新建子集合 / 新建请求、就地重命名（回车或失焦提交）、右键删除（二次确认）
- 集合选中后，「＋」新建的请求直接落到该集合下
- **集合 / 文件夹可配置公共请求头、前后置脚本与认证，子请求自动继承**（请求级同名优先）
- 多标签：未保存改动在标签上显示**小圆点**，悬停出现关闭按钮，支持右键「关闭 / 关闭其他 / 关闭右侧 / 关闭所有」

**变量与环境**

- 多环境切换，`{{name}}` 在请求地址、参数、请求头、表单中自动替换
- **全局变量**（`globals.json`）、集合变量、动态变量（`$uuid` / `$timestamp` / `$randomInt` 等）
- 优先级 `全局 < 环境 < 集合 < 本次发送临时`，悬停按实际生效来源提示；未定义变量显式标注

**调试与观测**

- 响应体（JSON 高亮、一键格式化）、响应头、测试结果、网络日志、**时间线**（DNS / TCP / TLS / 首包，`httptrace`）
- 历史记录落盘（`history.json`）：筛选、重放、删除、清空、上限设置；成功 / 失败 / SSE / WS 全链路留痕
- 持久化 Cookie Jar（`cookies.json`）+ 可编辑 Cookie 管理器
- 底部控制台采用浮层面板样式，可拖动上边缘**调整高度**，显示请求日志与脚本 `console` 输出
- 右侧功能栏：代码片段（一键插入后置脚本）、请求概览、请求变量

**脚本与测试**

- goja 运行 Postman 常用子集：`pm.test` / `pm.expect` / `pm.response` / `pm.environment.set`
- 前置脚本、后置脚本，支持断言与变量回写
- 集合 / 文件夹级脚本按「外层→内层→请求级」自动合并执行（后置反序）

**压测**

- 场景化压测：测试计划 → 用户组 → 请求副本；用户组独立配置并发 / 模式 / 时长 / 超时 / 请求间隔
- 支持按时间压测与按循环次数压测；顶层可添加用户组，组内可添加集合请求副本（支持多请求顺序执行）
- 请求副本支持启用 / 停用、重命名、可选定时器、断言脚本、从集合刷新；场景修改自动保存
- 固定并发 / 阶梯加压 / 爬坡 / 尖峰脉冲四种负载模式
- 负载配置提供「快速 / 标准 / 阶梯 / 高压」四个快速设置
- 运行中实时进度，按秒采样趋势图（QPS / 错误率 / P50·P95·P99 延迟 / CPU / 内存）
- 报告：成功率、吞吐量、数据量、延迟分位、状态码分布、错误分布、断言通过率、
  按 API 汇总表（总计 / 成功 / 失败 / 成功率 / 断言失败 / QPS / 延迟分位）、CPU / 内存占用，
  可一键复制

**其他**

- 历史记录、环境管理、功能测试面板
- **MCP stdio 服务**：把工作区暴露给 AI 客户端（`list_requests` / `run_request` / `list_environments`），执行时自动应用完整变量作用域、集合继承与前后置脚本
- Git 远程工作区：克隆 / 关联 / 同步 GitHub、Gitee 或其它 Git 仓库（系统 git）
- 明暗主题切换、系统托盘、自定义标题栏

## 快速开始

要求 Go **1.27+**（见 `go.mod`），Windows / macOS / Linux 均可构建。

```bash
git clone https://github.com/lark203/easy-postman-go.git
cd easy-postman-go

# 直接运行（首次自动创建用户数据目录下的工作区）
go run .

# 编译成单文件（当前平台）
go build -o easypostman .
./easypostman
```

打包（生成可执行文件与 Windows 安装包）：

```bash
go tool mygo build
```

### 命令行模式

```bash
# 按工作区里保存的请求执行（完整变量作用域 + 集合继承 + 前后置脚本）
go run . -workspace ./my-workspace -run <请求ID>

# 直接发一个 URL
go run . -send https://httpbingo.org/get

# 以 MCP stdio 服务运行
go run . -mcp
```

### 工作区

工作区就是一个目录，`collections.json` 必需，其余可选。运行时文件收在 `.easypostman/` 子目录，
工作区根保持与原版一致：

```
my-workspace/
├── collections.json          # 集合与请求（与原版 EasyPostman 兼容）
├── environments.json         # 环境与变量
└── .easypostman/             # 运行时数据（Go 版新增，可整体 gitignore）
    ├── globals.json          # 全局变量
    ├── history.json          # 请求历史
    └── cookies.json          # 持久化 Cookie
```

功能测试配置与性能测试计划分别保存在 `.easypostman/functional.json`、`.easypostman/perf-plan.json`。

不带 `-workspace` 时默认使用用户数据目录（Windows `%APPDATA%\EasyPostman\workspace`，
macOS `~/Library/Application Support/EasyPostman/workspace`，Linux `~/.config/EasyPostman/workspace`），
首次启动自动创建空工作区（仓库不再附带演示数据）。
旧版本留在工作区根目录的 history / cookies / globals 会在首次打开时自动迁移到 `.easypostman/`。

也可以直接指向原版 EasyPostman 的工作区（字段一一对应）。集合 / 文件夹节点支持 `headers` 公共请求头、`variables` 集合变量与 `prescript` / `postscript`，子请求发送时自动继承。

### Git 远程工作区

工作区页右上角的 Git 图标可以**克隆远程工作区**（GitHub / Gitee / 其它 Git 仓库）；本地工作区详情里可以**关联到 Git 远程仓库**并推送当前数据；Git 工作区详情里提供「立即同步」。

- 同步范围：`collections.json`、`environments.json`
- `.easypostman/` 下的 Cookie、历史、设置、标签页等运行时数据会写入 `.git/info/exclude`，只保留在本机，不会上传
- 同步会自动提交本机改动，再 `pull --rebase` 并 `push`；发生合并冲突时需要在本机 git 中解决后重试
- 新建仓库即使自带 README 也可以关联；如果远端分支已有 `collections.json`，应改用克隆，避免覆盖已有工作区
- 私有仓库使用系统 git 的 HTTPS 凭据或 SSH Key；使用该功能需要本机已安装 `git`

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
| 设置 → 数据 / 工作区 | 导入集合 / 环境（可直接选文件）、导出到任意位置 |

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
internal/model          与工作区 JSON 1:1 对应的领域模型
internal/workspace      工作区读写（原子写盘）、集合级继承解析
internal/vars           {{name}} 变量替换 + 动态变量
internal/globals        全局变量持久化
internal/importer       EasyPostman / Postman / cURL / HAR 导入
internal/exporter       Postman v2.1 / 原生格式 / cURL 导出
internal/history        请求历史落盘
internal/cookies        持久化 CookieJar
internal/runner         CLI / MCP 共用的执行准备层（变量作用域 + 继承 + 脚本）
internal/httpx          HTTP / SSE / WebSocket 执行器 + 时间线 + Digest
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
docs/                   可行性分析、迭代变更文档、界面截图
```

## 开发与测试

```bash
go vet ./...
go test ./...          # 16 个包，含界面几何断言（ui.Tester）、集成继承与端到端 httptest
```

界面测试用 MyGo 的 `ui.Tester` 在无窗口环境下渲染并断言：标签栏基线、控制台可拖拽、表格末列不被裁切、变量区间计算等。涉及像素级对齐的问题，用「窗口自截图 + 像素探针」核对，而不是靠肉眼。

## 已知限制

- 脚本不支持 `async/await`、ES Module、`require`、Chai 全量断言、`pm.sendRequest`；遇到会明确报错，不会静默忽略
- WebSocket 握手暂不支持 Digest 认证（HTTP / SSE 已支持）
- multipart 只支持文本字段，文件上传待做
- 压测仅本机执行，暂不支持远端从机编排
- 未做 Mock Server
- 不做 WebView 富文档预览（与原版需求方约定）

## 许可

[MIT](LICENSE) © 2026 wangss

应用图标中的海豚图形基于 Twemoji 修改（CC BY 4.0），详见
[resources/icon-ATTRIBUTION.md](resources/icon-ATTRIBUTION.md)；备用线稿图标见
[resources/icon-line.png](resources/icon-line.png)。
