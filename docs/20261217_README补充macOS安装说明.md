# README 补充 macOS 安装说明

## 背景与问题

项目没有 Apple Developer 账号，发布产物使用 mygo 默认的 ad hoc 签名、未做 Apple 公证。用户在 macOS 上从浏览器下载 `easypostman-<版本>.dmg` 后首次打开会被 Gatekeeper 拦截（提示「无法验证开发者」或「已损坏」），但 README / 发版说明中没有任何 Mac 安装指引，用户不知道该步骤存在也不知道如何绕过。

## 方案与文档变更

只改文档，不改代码与发布工作流：

- `README.md`：在「快速开始 → 打包」之后新增「macOS 安装」小节，给出两种无需开发者账号的安装方式：
  - **方式 A（dmg 手动移除隔离属性）**：拖入「应用程序」后执行 `xattr -dr com.apple.quarantine /Applications/EasyPostman.app`；补充 macOS 15+ 右键「打开」失效，可走「系统设置 → 隐私与安全性 → 仍要打开」；说明应用内自动更新不带隔离属性，重新下载 dmg 才需重做。
  - **方式 B（`install.sh` 一行安装，推荐）**：`curl -fsSL https://github.com/lark203/easy-postman-go/releases/latest/download/install.sh | sh`，脚本自动下载 `darwin-universal` 产物、校验更新清单 Ed25519 签名、安装到 `/Applications`（无写权限时为 `~/Applications`）并打开；curl 不带隔离属性，不触发 Gatekeeper。补充前置条件 OpenSSL 3.0+（macOS 自带 LibreSSL）及 `brew install openssl@3` + PATH 命令。
- `CHANGELOG.md`：新增 `## 未发布` 条目记录本次文档补充。

## 依据

- `mygo` v0.11.1 源码 `cmd/mygo/installscript.go` 注释与实现：macOS 分支下载清单指向的归档、校验 Ed25519、退出运行中的 app、装入 `/Applications` 或 `~/Applications` 并 `open`；`curl` 不设置 quarantine，因此不会触发 Gatekeeper；签名校验需要 OpenSSL 3.0+，缺失时脚本报错并提示。
- v1.9.0 release 资产清单：存在 `easypostman-1.9.0.dmg`、`easypostman-1.9.0-darwin-universal.tar.gz`、`install.sh`、`update-darwin-universal.json`、`SHA256SUMS`。
- `.github/workflows/release.yml` 在 `macos-latest` 上执行 `go tool mygo build -platform darwin/universal -upload`，`mygo.json` 未配置 `macos.signingIdentity` / `notarize`，故为 ad hoc 签名且未公证。

## 影响范围与验证

- 仅 README / CHANGELOG 文档，不涉及任何 Go 代码或构建流程变更。
- 已核对 Markdown 结构与代码块配对；Apple 平台行为未在 Windows 本机实测，需在真 Mac 上按 A/B 两种方式各验证一次（首次安装、应用内自动更新后不重复提示）。
