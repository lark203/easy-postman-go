# EasyPostman (Go)

用 Go 重写的 [EasyPostman](https://github.com/lakernote/easy-postman)：**单二进制、原生界面、无 JVM**。

界面由 [MyGo](https://mygo.egoist.dev) 直接绘制（非 WebView），请求执行、变量替换、脚本、压测全在 Go 进程内完成。
工作区文件与原版 **1:1 兼容**（`collections.json` / `environments.json`），可以直接接管原版的工作区目录。

当前版本 **1.6.2**，更新记录见 [CHANGELOG.md](CHANGELOG.md)。

![界面截图](docs/images/screenshot.png)

## 功能特性

**请求**

- `GET / POST / PUT / PATCH / DELETE / HEAD / OPTIONS`，query、请求头、`raw`（JSON/XML/Text）、`x-www-form-urlencoded`、`form-data`（文本 + 文件）
- 重定向、超时、代理、TLS 校验开关、自动 Cookie 处理
- `SSE` 与 `WebSocket` 长连接：消息实时显示在响应体与网络日志，连接期间可通过输入框继续发送消息（WebSocket 复用连接；SSE 通过独立 HTTP POST），发送中可手动取消
- 导入 / 导出：EasyPostman 原生格式、Postman Collection v2.1、环境变量、全局变量、cURL、HAR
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
- 变量导入：支持 Postman globals、EasyPostman 变量数组 / `{"variables":[...]}` 与旧版全局变量导出，全局变量按 key 合并并落盘

**调试与观测**

- 响应体（JSON 高亮、一键格式化）、响应头、测试结果、网络日志、**时间线**（DNS / TCP / TLS / 首包，`httptrace`）
- 历史记录落盘（`history.json`）：筛选、重放、删除、清空、上限设置；成功 / 失败 / SSE / WS 全链路留痕
- 持久化 Cookie Jar（`cookies.json`）+ 可编辑 Cookie 管理器
- 底部控制台采用直角平面面板样式（Surface 底色、拖拽抓手），可拖动上边缘**调整高度**，显示请求日志与脚本 `console` 输出
- 右侧功能栏：代码片段（一键插入后置脚本）、请求概览、请求变量

**脚本与测试**

- goja 运行 Postman 常用子集：`pm.test` / `pm.expect` / `pm.response` / `pm.environment.set`
- 前置脚本、后置脚本，支持断言与变量回写
- 集合 / 文件夹级脚本按「外层→内层→请求级」自动合并执行（后置反序）

**功能测试**

- 从集合或单个请求加载测试清单，勾选后顺序批量执行；同一轮请求共享 Cookie、Token 与脚本变量
- 执行历史树：根节点概览、迭代详情、请求详情（请求 / 响应 / 时间线 / 事件 / 测试结果）
- 概览表展示迭代、请求、方法、状态、耗时与结果；成功请求（含无断言）显示绿色对勾，失败显示红色叉号
- 支持停止执行、清空测试清单与结果、配置持久化到 `.easypostman/functional.json`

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

**设置与更新**

- 设置弹框：左侧分类导航 + 搜索，右侧统一页头与分组卡片；包含通用设置、请求设置、快捷键、工作区、历史记录、版本信息
- 通用设置：明暗主题、界面字体、编辑器字体 / 字号与预览、导航文字、请求 / 响应排列、默认环境、控制台显示、启动恢复标签
- 请求设置：全局跟随重定向、TLS 校验、超时与代理；单个请求可继承或单独覆盖
- 快捷键：动作列表与键帽样式键位，支持录制修改、冲突检测与恢复默认
- 历史记录：条数上限与存储文件信息；工作区页：当前路径、集合 / 请求 / 环境统计、导入 / 导出
- 自动更新：每次启动软件自动检查一次；发现新版本时底部状态栏显示「新版本下载」入口，点击弹窗确认更新；运行期间也可通过「检查更新」手动触发，支持下载、ed25519 签名校验与就地安装

**其他**

- 多工作区管理：本地工作区与 Git 远程工作区；`workspaces.json` 记录当前工作区与列表
- **MCP stdio 服务**：把工作区暴露给 AI 客户端（`list_requests` / `run_request` / `list_environments`），执行时自动应用完整变量作用域、集合继承与前后置脚本
- Git 远程工作区：克隆 / 关联 / 同步 GitHub、Gitee 或其它 Git 仓库（系统 git）；标题栏提供提交 / 拉取 / 推送快捷图标，网络操作异步执行
- 明暗主题切换、系统托盘、自定义标题栏

## 界面截图

| Git 远程工作区 | 功能测试 |
| --- | --- |
| ![Git 远程工作区](docs/images/git-workspace.png) | ![功能测试](docs/images/functional.png) |
| **性能测试** | **设置** |
| ![性能测试](docs/images/performance.png) | ![设置](docs/images/settings.png) |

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
└── .easypostman/             # 运行时数据（Go 版新增；Git 工作区会自动本机忽略）
    ├── globals.json          # 全局变量
    ├── history.json          # 请求历史
    ├── cookies.json          # 持久化 Cookie
    ├── settings.json         # 界面偏好 / 布局 / 快捷键 / 更新记录
    ├── tabs.json             # 恢复标签页
    ├── functional.json       # 功能测试清单
    └── perf-plan.json        # 压测场景计划
```

功能测试配置与性能测试计划分别保存在 `.easypostman/functional.json`、`.easypostman/perf-plan.json`。

不带 `-workspace` 时启用多工作区模式，数据根目录为：

- Windows：`%USERPROFILE%\EasyPostman`
- macOS / Linux：`~/EasyPostman`
- 可用环境变量 `EASYPOSTMAN_HOME` 覆盖数据根

数据根下的 `workspaces.json` 保存工作区注册表与当前选择，工作区内容位于
`workspaces/<id>/`；默认工作区为 `workspaces/default/`，其它工作区由界面创建或从 Git 克隆。
首次启动会自动创建空的默认工作区。

旧版本留在 `%APPDATA%\EasyPostman\workspace` 或 `~/.easypostman/workspace` 的默认工作区，
以及旧版留在工作区根目录的 history / cookies / globals，会在首次打开时自动迁移到新位置。

也可以直接指向原版 EasyPostman 的工作区（字段一一对应）。集合 / 文件夹节点支持 `headers` 公共请求头、`variables` 集合变量与 `prescript` / `postscript`，子请求发送时自动继承。

### Git 远程工作区

工作区页右上角的 Git 图标可以**克隆远程工作区**（GitHub / Gitee / 其它 Git 仓库）；本地工作区详情里可以**关联到 Git 远程仓库**并推送当前数据；Git 工作区详情里提供「立即同步」。

当前工作区是 Git 工作区时，标题栏工作区下拉左侧会出现三个无边框图标按钮：

- ✓ 提交本地改动
- ↙ 拉取远程更新（`pull --rebase`）
- ↗ 推送本地提交（`push`）

「立即同步」、提交、拉取、推送都在后台线程执行，不会阻塞界面；Windows 下 git 子进程会隐藏控制台窗口。

- 同步范围：`collections.json`、`environments.json`
- `.easypostman/` 下的 Cookie、历史、设置、标签页等运行时数据会写入 `.git/info/exclude`，只保留在本机，不会上传
- 同步会自动提交本机改动，再 `pull --rebase` 并 `push`；发生合并冲突时需要在本机 git 中解决后重试
- 单独「提交」只写本地；单独拉取 / 推送要求工作树干净，本机有改动时请先提交。拉取 / 推送 / 同步成功后会把结果显示在工作区和状态栏
- 拉取或同步遇到合并冲突时会显示 git 原始错误，并提示先在命令行 git 中解决冲突再继续
- 同步期间继续编辑请求时，标签页草稿会在刷新前安全落盘并保留；如果同步期间修改了集合 / 环境结构，会保留当前内存内容、跳过自动刷新并提示
- 安全提示：`collections.json` / `environments.json` 可能包含 `Authorization`、API Key、Token 等敏感信息，请确认远程仓库为私有或先脱敏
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
| 设置 → 工作区 | 导入集合 / 环境 / 变量（可直接选文件）、导出集合 / 环境变量 / 全局变量 / cURL 到任意位置 |
| 工作区列表右上角 Git 图标 | 克隆远程 Git 工作区（GitHub / Gitee / 其它仓库） |
| 本地工作区详情 | 关联到 Git 远程仓库并推送 |
| Git 工作区详情 | 立即同步（自动提交 → pull --rebase → push） |
| Git 标题栏 ✓ / ↙ / ↗ | 提交本地改动 / 拉取远程更新 / 推送本地提交（异步） |
| 功能测试页 | 加载集合 / 请求清单，勾选后顺序执行并查看执行历史与断言 |
| 压测页 | 场景树配置用户组 / 请求副本，运行后查看趋势、报告与 API 结果表 |

## 与原版对比

原版是 Java 17 + Swing（FlatLaf）+ GraalVM JS：约 1973 个 Java 文件、34 万行、14 个 Maven 模块。Go 侧重写后的实测：

| 指标 | 原版（Java） | 本仓库（Go） |
|---|---|---|
| 常驻内存 | 数百 MB 量级（JVM + GraalJS） | 原生进程，随标签与工作区数据变化 |
| 运行时依赖 | 需 JRE（安装包自带） | 无 JVM / 无 WebView |
| 分发 | JAR / 安装包 | 单文件（当前 Windows amd64 约 38 MB）+ 安装包 |
| 压测并发模型 | 线程池 | goroutine |

## 项目结构

```
main.go                 入口：GUI / -send / -run / -mcp，托盘与窗口图标
internal/model          与工作区 JSON 1:1 对应的领域模型
internal/workspace      工作区读写（原子写盘）、集合级继承解析
internal/workspaces     多工作区注册表、Git 远程工作区（克隆 / 关联 / 同步）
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
internal/perfplan       压测场景（用户组 / 请求副本）持久化
internal/functional     功能测试清单持久化
internal/settings       界面偏好与布局持久化
internal/shortcut       快捷键动作、默认绑定与运行时解析
internal/storefile      `.easypostman/` 运行时文件路径与旧位置迁移
internal/appmeta        应用名称、版本、作者与项目信息
internal/mcp            MCP stdio 服务
internal/gitx           系统 git 封装（clone / branch / remote / sync / 本地忽略）
internal/view           MyGo 原生界面
  ├─ shell.go           标题栏 / 导航栏 / 状态栏 / 控制台
  ├─ sidebar.go         集合树、请求标签栏、工作区
  ├─ request.go         请求区（地址栏、文档 / 参数 / 授权 / 请求头 / 请求体 / 脚本 / 设置）
  ├─ response.go        响应体 / 响应头 / 测试结果 / 网络日志 / 时间线
  ├─ urlfield.go        地址栏变量块与编辑态
  ├─ rightbar.go        右侧功能栏（代码片段 / 请求概览 / 请求变量）
  ├─ functional*.go     功能测试清单、执行、历史与结果页
  ├─ performance.go / perfdialogs.go 压测场景、趋势 / 报告与弹窗
  ├─ workspaces_page.go / workspace_git.go 工作区管理、Git 仓库弹窗与同步
  ├─ settings_ui.go / dialogs.go 设置弹框分页、Cookie / 导入导出弹窗
  ├─ shortcuts.go       快捷键与录制
  ├─ tabs_store.go      标签页恢复
  └─ widgets.go         通用控件（表格、编辑器、按钮、变量高亮）
docs/                   可行性分析、迭代变更文档、界面截图
```

## 开发与测试

```bash
go vet ./...
go test ./...          # 全部包：界面几何断言（ui.Tester）、本地 git 集成、httptest 端到端
```

界面测试用 MyGo 的 `ui.Tester` 在无窗口环境下渲染并断言：标签栏基线、控制台可拖拽、表格末列不被裁切、变量区间计算等。涉及像素级对齐的问题，用「窗口自截图 + 像素探针」核对，而不是靠肉眼。

README 主截图由 `ui.Tester` 离线渲染，可以用下面的命令重新生成：

```bash
EASYPOSTMAN_UPDATE_SCREENSHOT=1 go test ./internal/view -run TestGenerateReadmeScreenshot -count=1
```

### 发布

打 tag 前必须同步修改以下三处，否则发布流水线会拒绝 tag，或更新窗口读不到发布说明：

1. `mygo.json` 的 `version`（tag 必须等于 `v` + 该版本号）
2. `CHANGELOG.md`：把 `## 未发布` 下的条目整理到 `## <version>` 标题下（mygo 用该章节作为发布说明）
3. `internal/appmeta/appmeta.go` 的 `Version`（本地开发时的兜底显示）

发布流程：

```bash
# 先完成 mygo.json / CHANGELOG.md / appmeta.go 的版本号与变更记录
go test ./... -count=1
go vet ./...
git add -A && git commit -m "release: vX.Y.Z"
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin main
git push origin vX.Y.Z
```

`.github/workflows/release.yml` 监听 `v*` tag，并校验 tag 必须等于 `v` + `mygo.json.version`。
校验通过后构建 Windows / macOS / Linux 三平台产物与更新清单（`update-*.json`，ed25519 签名），
上传到 GitHub draft release；确认产物后再手动发布为正式 release。

## 已知限制

- 脚本不支持 `async/await`、ES Module、`require`、Chai 全量断言、`pm.sendRequest`；遇到会明确报错，不会静默忽略
- WebSocket 握手暂不支持 Digest 认证（HTTP / SSE 已支持）
- 压测仅本机执行，暂不支持远端从机编排
- Git 工作区「克隆远程仓库」和「关联并推送」仍需等待 git 完成；立即同步、提交、拉取、推送已改为后台执行。合并冲突需在本机 git 中解决后重试
- 未做 Mock Server
- 不做 WebView 富文档预览（与原版需求方约定）

## 图标资源

| 主图标（黑白鲸鱼） | 备用蓝色海豚 | 备用线稿海豚 | 备用黑白鲸鱼 | 备用简笔画海豚 | 彩绘喷水鲸鱼 | 灰白喷水鲸鱼 |
| --- | --- | --- | --- | --- | --- | --- |
| <img src="resources/icon.png" width="96" alt="主图标：黑白鲸鱼"> | <img src="resources/icon-dolphin.png" width="96" alt="备用蓝色海豚"> | <img src="resources/icon-line.png" width="96" alt="备用线稿海豚"> | <img src="resources/icon-whale.png" width="96" alt="备用黑白鲸鱼"> | <img src="resources/icon-dolphin-bw.png" width="96" alt="备用白底黑线简笔画海豚"> | <img src="resources/icon-whale-spout.png" width="96" alt="彩绘喷水鲸鱼"> | <img src="resources/icon-whale-spout-gray.png" width="96" alt="灰白喷水鲸鱼"> |

## 许可

[MIT](LICENSE) © 2026 wangss

图标中的海豚 / 鲸鱼图形均基于 Twemoji 修改（CC BY 4.0），详见
[resources/icon-ATTRIBUTION.md](resources/icon-ATTRIBUTION.md)。
