# EasyPostman (Go)

用 Go 重写的 [EasyPostman](https://github.com/lakernote/easy-postman)：**单二进制、原生界面、无 JVM**。

界面由 [MyGo](https://mygo.egoist.dev) 直接绘制（非 WebView），请求执行、变量替换、脚本、SSE / WebSocket、压测都在 Go 进程内完成。
工作区文件与原版 **1:1 兼容**（`collections.json` / `environments.json`），可以直接接管原版的工作区目录。

当前版本 **1.10.0**，更新记录见 [CHANGELOG.md](CHANGELOG.md)。

![EasyPostman 主界面](docs/images/screenshot.png)

## 为什么选择 Go 版

- **原生桌面体验**：MyGo 直接绘制原生界面，无 JVM、无 WebView、无常驻浏览器内核。
- **单文件分发**：一个可执行文件即可运行，Windows / macOS / Linux 跨平台。
- **完整协议支持**：HTTP、SSE、WebSocket，长连接消息实时显示并支持交互输入与取消。
- **变量体系完整**：全局变量、环境变量、集合变量、动态变量与变量导入 / 导出。
- **接口工作流闭环**：请求调试 → 脚本断言 → 功能测试 → 性能压测 → 历史回放。
- **工作区可协作**：本地工作区、Git 远程工作区、MCP stdio 服务。

## 界面预览

| 主界面（请求 / 文档 / 响应） | WebSocket 实时交互 |
| --- | --- |
| <img src="docs/images/screenshot.png" width="660" alt="主界面"> | <img src="docs/images/stream.png" width="660" alt="WebSocket 实时交互"> |
| 请求编辑区支持文档预览、参数 / 请求头 / 请求体 / 脚本 / 设置分页，响应区展示响应体、响应头、测试结果、网络日志与时间线。 | 连接期间实时显示 `→ 发送` / `← 接收` 消息，底部输入框支持继续发送；有输入显示「待发送」，发送成功后清空并显示「已发送」。 |

| 环境变量与全局变量 | 变量导出 |
| --- | --- |
| <img src="docs/images/variables.png" width="660" alt="环境变量与全局变量"> | <img src="docs/images/export.png" width="660" alt="变量导出"> |
| 环境变量与全局变量上下分栏，支持启用 / 停用、键值说明编辑、即时落盘；`{{变量}}` 优先级为 全局 < 环境 < 集合 < 临时。 | 导出弹窗支持集合、环境变量、全局变量与当前请求；变量支持 Postman v2.1 与 EasyPostman 原生格式。 |

| 变量导入 | 自动更新确认 |
| --- | --- |
| <img src="docs/images/import.png" width="660" alt="变量导入"> | <img src="docs/images/update.png" width="660" alt="自动更新确认"> |
| 导入弹窗支持集合 / 环境 / 变量文件自动识别；Postman globals、EasyPostman 变量数组与 `{"variables":[...]}` 都可导入。 | 自动检查到新版本后状态栏出现「新版本下载」，点击弹出确认框，展示版本、发布时间与更新说明；下载期间实时显示进度。 |

| 功能测试 | 性能测试 |
| --- | --- |
| <img src="docs/images/functional.png" width="660" alt="功能测试"> | <img src="docs/images/performance.png" width="660" alt="性能测试"> |
| 从集合或单个请求加载测试清单，批量执行并查看执行历史、请求详情与断言结果。 | 场景化压测：用户组、请求副本、四种负载模式、实时趋势与报告。 |

| Git 远程工作区 | 设置 |
| --- | --- |
| <img src="docs/images/git-workspace.png" width="660" alt="Git 远程工作区"> | <img src="docs/images/settings.png" width="660" alt="设置"> |
| 克隆 / 关联 Git 远程工作区，标题栏提供提交、拉取、推送快捷操作。 | 左侧分类导航 + 搜索，统一页头、分组卡片与快捷键录制。 |

| 背景图片 | 头像与背景设置 |
| --- | --- |
| <img src="docs/images/background.png" width="660" alt="背景图片"> | <img src="docs/images/appearance.png" width="660" alt="头像与背景设置"> |
| 背景图显示在内容层下方，可调透明度；侧栏 / 列表保持不透明，文字绘制在最上层。 | 点击左下角头像打开；支持更换 / 移除头像、选择 / 移除背景、调整透明度，所有图片自动压缩保存。 |

## 核心功能

### 请求调试

- 支持 `GET / POST / PUT / PATCH / DELETE / HEAD / OPTIONS`。
- URL 查询参数、Path 变量、请求头、Cookie Jar。
- 请求选项：跟随重定向、校验 TLS 证书、超时与代理，支持全局默认或单请求覆盖；覆盖值随请求保存；代理支持 HTTP / HTTPS / SOCKS5 / SOCKS5H。
- 请求 / 响应加解密：AES-CBC / AES-ECB / AES-GCM，Base64 / Hex，密钥与 IV 支持 `{{变量}}`（高亮并计入请求变量面板），请求加密与响应解密可独立开启。
- 请求体类型：`none`、`raw`（JSON / Text / XML / HTML）、`x-www-form-urlencoded`、`form-data`（文本 + 文件）、`binary` 文件上传。
- 认证：Bearer Token / Basic / API Key（Header 或 Query）/ Digest（RFC 7616 子集），支持集合级继承。
- 请求选项与加解密示例（跟随重定向 / TLS 校验 / 代理 / AES 请求响应加解密）见 [docs/20261216_请求选项与加解密.md](docs/20261216_请求选项与加解密.md)。
- 请求页、标签页、集合展开与各菜单的持久化排查见 [docs/20261216_持久化排查与修复.md](docs/20261216_持久化排查与修复.md)。
- 请求地址支持 `{{变量}}`：地址栏以**蓝色变量块**渲染，悬停显示来源与取值，点击进入编辑。
- 多标签页：未保存改动显示小圆点，支持关闭标签、关闭其他、关闭右侧、关闭全部；打开的标签草稿会自动保存，关闭标签 / 退出时立即刷新；集合分组展开状态重启后保持。

### SSE 与 WebSocket

- **SSE（Server-Sent Events）**：按事件逐条实时接收，事件名与数据写入网络日志，响应体实时汇总。
- **WebSocket**：连接后实时显示服务端消息；请求体中的文本可在连接建立后自动发送。
- 两种协议在连接期间都提供**消息输入框 +「发送消息」按钮**：
  - WebSocket 复用当前连接继续发送文本帧；
  - SSE 是服务端单向流，输入的消息通过独立的 HTTP POST 发送到同一地址（不影响 SSE 流本身）。
- 输入框状态：有输入显示「待发送」，发送中显示「发送中…」，发送成功自动清空并显示「已发送」，输入为空时按钮禁用且回车不会发送。
- SSE / WebSocket 取消后立即收尾并保留已收到内容，历史同样留痕；不再被固定 60 秒整体超时中断。

### 变量与环境

- 环境管理：多环境切换、环境变量表格编辑、设为当前环境、环境重命名 / 删除。
- **全局变量**（`globals.json`）、集合变量、动态变量（`$uuid` / `$timestamp` / `$randomInt` 等）。
- 优先级 `全局 < 环境 < 集合 < 本次发送临时`，悬停按实际生效来源提示；未定义变量显式标注。
- 变量导入：支持 Postman globals、EasyPostman 变量数组 / `{"variables":[...]}` 与旧版全局变量导出，全局变量按 key 合并（新增 / 更新 / 相同跳过）并落盘。

### 导入 / 导出

**导入**（设置 → 工作区 →「导入集合 / 环境 / 变量…」）：

- EasyPostman 集合 / 环境 / 变量
- Postman Collection v2.1、Postman 环境、Postman globals
- HAR 文件、curl 命令
- 可直接粘贴文本或选择文件；支持重复校验，默认跳过重复内容，可选允许重复导入（创建副本）

**导出**（设置 → 工作区 →「导出…」）：

- 目标：选中集合 / 全部集合 / 全部环境变量 / 当前环境变量 / 全局变量 / 当前请求
- 格式：Postman v2.1、EasyPostman 原生、cURL（仅当前请求）
- 生成后可复制到剪贴板或保存到任意位置

### 脚本与断言

- goja 运行 Postman 常用子集：`pm.test` / `pm.expect` / `pm.response` / `pm.environment.set` / `pm.crypto`（AES-CBC / AES-ECB / AES-GCM）。
- 前置脚本、后置脚本，支持断言结果、脚本日志与变量回写。
- 集合 / 文件夹级脚本按「外层→内层→请求级」自动合并执行（后置反序）。
- 右侧功能栏：代码片段（断言 / 变量 / 加解密片段，按「前置脚本 / 后置脚本」分组）、请求概览（含加解密配置与脚本信息）、请求变量。

### 工具集

左侧导航「工具集」内置本地开发常用工具。全部计算在本机完成，输入、密钥和结果只保存在当前进程内存中，不写入工作区、历史或日志：

- JSON 格式化 / 压缩 / 校验，保留原始数字精度与键顺序。
- Base64（标准 / URL-safe）、URL、HTML 实体、Unicode 转义。
- 哈希（MD5 / SHA-1 / SHA-256 / SHA-512，支持文本与流式文件）和 HMAC（MD5 / SHA-1 / SHA-256 / SHA-384 / SHA-512）。
- AES-CBC / ECB / GCM 加解密：支持 Base64 / Hex 密文编码，密钥与 IV 支持 `base64:` / `hex:` 原始字节前缀。
- JWT 解析：展示 Header / Payload 与 `exp` 有效期，不校验签名。
- 时间戳与日期时间互转：支持秒 / 毫秒自动识别、本地时区 / UTC、ISO 8601。
- 随机密码（密码学安全随机数、字符集与易混淆字符选项）和 UUID v4。
- 正则匹配 / 替换：支持环视、反向引用与命名捕获组；单次匹配带超时保护。

### 调试与观测

- 响应体（JSON 高亮、一键格式化）、响应头、测试结果、网络日志、**时间线**（DNS / TCP / TLS / 首包）。
- 历史记录落盘（`history.json`）：筛选、重放、删除、清空、上限设置；成功 / 失败 / SSE / WS 全链路留痕。
- 持久化 Cookie Jar（`cookies.json`）+ 可编辑 Cookie 管理器。
- 底部控制台面板：直角浮层样式，可拖动上边缘调整高度，展示请求日志与脚本 `console` 输出。

### 功能测试

- 从集合或单个请求加载测试清单，勾选后顺序批量执行；同一轮请求共享 Cookie、Token 与脚本变量。
- 执行历史树：根节点概览、迭代详情、请求详情（请求 / 响应 / 时间线 / 事件 / 测试结果）。
- 概览表展示迭代、请求、方法、状态、耗时与结果；成功请求（含无断言）显示绿色对勾，失败显示红色叉号。
- 支持停止执行、清空测试清单与结果，配置持久化到 `.easypostman/functional.json`。

### 性能测试

- 场景化压测：测试计划 → 用户组 → 请求副本；用户组独立配置并发 / 模式 / 时长 / 超时 / 请求间隔。
- 按时间压测与按循环次数压测；支持固定并发 / 阶梯加压 / 爬坡 / 尖峰脉冲四种负载模式。
- 请求副本支持启用 / 停用、重命名、定时器、断言脚本、从集合刷新；场景修改自动保存。
- 运行中实时进度，按秒采样趋势图（QPS / 错误率 / P50·P95·P99 延迟 / CPU / 内存）。
- 报告包含成功率、吞吐量、数据量、延迟分位、状态码分布、错误分布、断言通过率、按 API 汇总表与资源占用，可一键复制。

### 工作区与 Git

- 多工作区：本地工作区与 Git 远程工作区，`workspaces.json` 记录当前工作区与列表。
- 工作区页右上角支持克隆远程工作区（GitHub / Gitee / 其它 Git 仓库）；本地工作区可关联远程仓库并推送。
- Git 工作区标题栏提供提交 / 拉取 / 推送三个无边框图标按钮，网络操作异步执行不阻塞界面。
- 同步会先 `pull --rebase --autostash` 拉取并合并远端，确认无冲突后再提交本机改动并推送；冲突时停止且不会提前提交本地改动。
- 同步 / 拉取成功后当前工作区和已打开的请求标签立即刷新，无需重启；单独「拉取」也支持保留本地未提交改动。
- 同步范围：`collections.json`、`environments.json`；`.easypostman/` 下运行时数据写入 `.git/info/exclude`，只留在本机。
- 安全提示：`collections.json` / `environments.json` 可能包含 Authorization、API Key、Token 等敏感信息，请确认远程仓库为私有或先脱敏。
- 克隆 / 关联 / 同步遇到冲突时显示 git 原始错误并提示本机解决；Windows 下隐藏 git 子进程控制台窗口。

### 设置与自动更新

- 设置弹窗：左侧分类导航 + 搜索，统一页头与分组卡片；包含通用设置、请求设置、快捷键、工作区、历史记录、版本信息。
- 通用设置：明暗主题、界面字体、编辑器字体 / 字号与预览、导航文字、请求 / 响应排列、默认环境、控制台显示、启动恢复标签。
- 请求设置：全局跟随重定向、TLS 校验、超时与代理；单个请求可继承或单独覆盖。请求标签内还提供请求体加密 / 响应体解密配置。
- 快捷键：动作列表与键帽样式键位，支持录制修改、冲突检测与恢复默认。
- 历史记录：条数上限与存储文件信息。
- 自动更新：每次启动检查一次；发现新版本时底部状态栏显示下载图标与「新版本下载」入口，点击弹出确认框（版本、发布时间、更新说明、忽略 / 暂不更新 / 立即更新），下载期间实时显示进度，支持 ed25519 签名校验与就地安装。
- 关闭行为：首次关闭主窗口时弹窗选择「最小化到托盘 / 直接退出 / 取消」，选择后会被记住，后续关闭直接按选择处理；可在 设置 → 通用设置 → 布局与启动 中改为「询问一次（记住选择）」「最小化到托盘」或「直接关闭」；托盘菜单的「退出」始终直接退出。
- 托盘图标：单击或双击托盘图标恢复并显示主窗口，右键打开托盘菜单。
- 其他：系统托盘、自定义标题栏、左侧导航栏底部固定头像（菜单项滚动时头像固定）、可切换的明暗主题、单实例运行（重复启动会唤起已有窗口）。

### 头像与背景

- 点击左下角头像打开「头像与背景」弹窗：可更换 / 恢复默认头像，选择 / 移除背景图片，并调整背景透明度（0–100%）。
- 头像自动中心裁剪为正方形并压缩到 **256×256 PNG**；背景自动缩到 **1600×1000** 以内（不透明图输出 JPEG，透明图保留 PNG），避免大图占内存。
- 原始图片限制为 16 MP / 24 MB，超出会在弹窗中提示先缩小；压缩后文件保存在当前工作区 `.easypostman/avatar.png` 与 `.easypostman/background.img`。
- 背景图绘制在内容层下方，内容区、侧栏、菜单页、列表和标题栏的底色使用半透明主题，集合列表等区域也能看到背景；弹窗面板保持不透明，文字与列表始终绘制在最上层，不会被背景模糊或压暗。
- 更换 / 移除头像或背景、切换工作区时会释放旧 bitmap，并在新视图绘制后触发 GC 归还内存。

### MCP 与命令行

- **MCP stdio 服务**：把工作区暴露给 AI 客户端，支持 `list_requests` / `run_request` / `list_environments`；执行时自动应用完整变量作用域、集合继承与前后置脚本。
- **命令行**：按工作区请求 ID 执行（`-run`）、直接发送 URL（`-send`）、以 MCP 服务运行（`-mcp`）。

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

### macOS 安装

发布页提供通用二进制 `easypostman-<版本>.dmg`（同时支持 Apple Silicon 与 Intel）。当前构建使用 ad hoc 签名、未做 Apple 公证，直接从浏览器下载 dmg 首次打开会被 Gatekeeper 拦截（提示「无法验证开发者」或「已损坏」），任选下面一种方式安装即可。

**方式 A：dmg 手动移除隔离属性**

1. 打开 `easypostman-<版本>.dmg`，把 `EasyPostman.app` 拖进「应用程序」；
2. 在终端执行：

   ```bash
   xattr -dr com.apple.quarantine /Applications/EasyPostman.app
   ```

3. 正常打开。macOS 15 及以上右键「打开」已不可用，也可以到「系统设置 → 隐私与安全性 → 仍要打开」。

应用内自动更新替换的新版本是程序自行下载的，不带隔离属性，无需重复这一步；只有重新下载 dmg 时才需要再做一次。

**方式 B：`install.sh` 一行安装（推荐）**

```bash
curl -fsSL https://github.com/lark203/easy-postman-go/releases/latest/download/install.sh | sh
```

脚本会自动下载 `darwin-universal` 产物、校验更新清单的 Ed25519 签名、把 `EasyPostman.app` 安装到 `/Applications`（无写权限时为 `~/Applications`）并打开。由于 curl 下载不带隔离属性，不会触发 Gatekeeper 拦截。

脚本校验签名需要 OpenSSL 3.0+（macOS 自带的是 LibreSSL），缺少时脚本会报错退出，先安装并加入 PATH 再执行：

```bash
brew install openssl@3
export PATH="$(brew --prefix openssl@3)/bin:$PATH"
curl -fsSL https://github.com/lark203/easy-postman-go/releases/latest/download/install.sh | sh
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

工作区就是一个目录，`collections.json` 必需，其余可选。运行时文件收在 `.easypostman/` 子目录，工作区根保持与原版一致：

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

不带 `-workspace` 时启用多工作区模式，数据根目录为：

- Windows：`%USERPROFILE%\EasyPostman`
- macOS / Linux：`~/EasyPostman`
- 可用环境变量 `EASYPOSTMAN_HOME` 覆盖数据根

数据根下的 `workspaces.json` 保存工作区注册表与当前选择，工作区内容位于 `workspaces/<id>/`；默认工作区为 `workspaces/default/`，其它工作区由界面创建或从 Git 克隆。首次启动会自动创建默认工作区。

旧版本留在 `%APPDATA%\EasyPostman\workspace` 或 `~/.easypostman/workspace` 的默认工作区，以及旧版留在工作区根目录的 history / cookies / globals，会在首次打开时自动迁移到新位置。

也可以直接指向原版 EasyPostman 的工作区（字段一一对应）。集合 / 文件夹节点支持 `headers` 公共请求头、`variables` 集合变量与 `prescript` / `postscript`，子请求发送时自动继承。

### 本地 HTTP / SSE / WebSocket 验证服务

仓库配套的 Gin 演示服务位于 `D:\workspace\dev\go\leo-go-parent\leo-027-gin-web`，提供：

- `GET /redirect/start`：返回 `302` 并跳转到 `/redirect/target`（支持 `?code=301|302|303|307|308`）
- `GET /tls/info`：观察当前连接是否为 TLS；服务默认同时启动自签名 HTTPS `https://localhost:8443`（`HTTPS_PORT=0` 可关闭）
- `POST /crypto/aes-cbc`、`/crypto/aes-ecb`、`/crypto/aes-gcm`：AES 请求解密 / 响应加密演示；支持 `?encoding=base64|hex`
- `GET /sse/events?count=5&interval_ms=300`：推送 SSE `event: tick` 事件；`count=0` 持续推送
- `POST /sse/events`：接收客户端消息并广播给所有 SSE 订阅连接（用于 SSE 交互输入验证）
- `GET /ws/echo`：WebSocket 连接后推送 welcome 消息，之后原样回显消息
- `/auth/*`、`/cookie/*` 等 HTTP 认证 / Cookie 示例接口

启动服务后，在 EasyPostman 中打开「go学习测试 → 请求选项与加解密测试」或「SSE 与 WebSocket 测试」分组即可直接验证。演示环境已补充 `baseUrlTls`、`aesKey`、`aesIv`、`aesNonce` 变量。

## 交互速查

| 操作 | 说明 |
|---|---|
| 点集合名 | 选中该集合（右侧出现「＋ / 删除」快捷按钮） |
| 点集合左侧三角 | 展开 / 收起 |
| 右键集合 / 请求 | 新建请求、新建子集合、重命名、删除 |
| 重命名 | 输入后**回车**或**点击别处**即提交，无确定 / 取消按钮 |
| 标签小圆点 | 该请求有未保存改动 |
| 拖控制台上边缘 | 调整控制台高度（90~420） |
| 悬停 `{{变量}}` | 显示变量来源与取值，未定义会标注 |
| 状态栏右侧 | 主题切换、设置、请求 / 响应布局切换、Cookie |
| 设置 → 工作区 | 导入集合 / 环境 / 变量（可直接选文件）、导出集合 / 环境变量 / 全局变量 / cURL |
| 状态栏「新版本下载」 | 发现新版本时出现，点击弹出更新确认框 |
| 关闭主窗口 | 首次关闭询问「最小化到托盘 / 直接退出 / 取消」并记住选择，后续按设置处理 |
| 托盘图标 | 单击 / 双击恢复并显示主窗口，右键打开菜单 |
| 工作区列表右上角 Git 图标 | 克隆远程 Git 工作区（GitHub / Gitee / 其它仓库） |
| 本地工作区详情 | 关联到 Git 远程仓库并推送 |
| Git 工作区详情 | 立即同步（先 pull --rebase --autostash 拉取合并 → 提交 → push） |
| Git 标题栏 ✓ / ↙ / ↗ | 提交本地改动 / 拉取远程更新 / 推送本地提交（异步） |
| 功能测试页 | 加载集合 / 请求清单，勾选后顺序执行并查看执行历史与断言 |
| 压测页 | 场景树配置用户组 / 请求副本，运行后查看趋势、报告与 API 结果表 |
| SSE / WebSocket 连接期间 | 响应区输入消息后回车或点「发送消息」；点击顶部「取消」结束连接 |
| 工具集页 | 左侧搜索工具，输入后点击操作按钮；「清空」只清当前工具，不落盘 |

## 内存与渲染

- Windows 默认使用 MyGo 的**软件渲染器**，不加载 D3D11 / DXGI / DirectComposition，也不创建 GPU 资源，以降低常驻内存。
- 本机生产构建（1000×640 窗口、空工作区）实测：工作集约 **61 MB → 37 MB**，专用工作集约 **21 MB → 8 MB**，私有字节约 **70 MB → 56 MB**。
- Go 堆实际只占约 2 MB，主要内存来自 UI 渲染器与系统图形栈；调低 GOGC / GOMEMLIMIT 几乎没有收益，因此没有用 GC 频繁回收来换取纸面数据。
- 如需 GPU 加速（例如大窗口、高 DPI、频繁重绘），设置环境变量 `MYGO_GPU=1` 即可覆盖默认值；其他平台也可按需设置 `MYGO_GPU=0`。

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
internal/importer       EasyPostman / Postman / cURL / HAR / 变量导入
internal/exporter       Postman v2.1 / 原生格式 / cURL 导出
internal/history        请求历史落盘
internal/cookies        持久化 CookieJar
internal/runner         CLI / MCP 共用的执行准备层（变量作用域 + 继承 + 脚本）
internal/httpx          HTTP / SSE / WebSocket 执行器 + 时间线 + Digest
internal/cryptox        AES 请求 / 响应加解密（AES-CBC / AES-ECB / AES-GCM）
internal/toolkit        工具集的纯计算逻辑（JSON / 编码 / 哈希 / 时间 / 密码 / 正则 / JWT / AES）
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
  ├─ transport.go       HTTP / SSE / WebSocket 执行与取消收尾
  ├─ stream_interactive.go SSE / WebSocket 交互输入栏
  ├─ urlfield.go        地址栏变量块与编辑态
  ├─ rightbar.go        右侧功能栏（代码片段 / 请求概览 / 请求变量）
  ├─ functional*.go     功能测试清单、执行、历史与结果页
  ├─ performance.go / perfdialogs.go 压测场景、趋势 / 报告与弹窗
  ├─ workspaces_page.go / workspace_git.go 工作区管理、Git 仓库弹窗与同步
  ├─ settings_ui.go / dialogs.go 设置弹框分页、Cookie / 导入导出弹窗
  ├─ update.go          自动更新检查 / 状态栏入口 / 确认弹窗 / 安装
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

README 中的界面截图由 `ui.Tester` 使用真实视图离线渲染，可以用下面的命令重新生成：

```bash
EASYPOSTMAN_UPDATE_SCREENSHOT=1 go test ./internal/view -run TestGenerateReadmeScreenshot -count=1
```

生成的截图位于 `docs/images/`：主界面、SSE / WebSocket 交互、环境变量与全局变量、变量导入 / 导出、自动更新确认、Git 工作区、功能测试、性能测试、设置、背景图片与头像 / 背景设置。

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
- SSE 为服务端单向流，交互输入需要服务端额外提供接收 HTTP POST 的接口（演示服务已提供 `POST /sse/events`）
- 压测仅本机执行，暂不支持远端从机编排
- Git 工作区「克隆远程仓库」和「关联并推送」仍需等待 git 完成；立即同步、提交、拉取、推送已改为后台执行。合并冲突需在本机 git 中解决后重试
- 请求 / 响应自动加解密目前支持 AES-CBC / AES-ECB / AES-GCM（Base64 / Hex），暂不支持 RSA / SM4 / 分段加密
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
