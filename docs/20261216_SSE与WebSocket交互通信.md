# SSE / WebSocket 交互通信

## 需求

SSE / WebSocket 请求发出后不应只能等待：连接期间应能继续输入消息与服务端交互。

## 实现

### 响应区交互栏

- SSE / WebSocket 处于发送中时，响应区显示「流式消息输入框」+「发送消息」按钮，支持回车发送。
- 输入框按标签页保存，状态显示在输入框右侧：
  - 有输入且未发送：`待发送`；
  - 发送成功：自动清空输入框，状态变为 `已发送`；
  - 输入为空：发送按钮禁用，回车也不会发送；
  - 发送中：`发送中…`，按钮禁用；
  - 发送失败：保留输入并显示 `发送失败：...`，重新编辑后恢复 `待发送`。
- 连接尚未建立（WebSocket）或正在取消时按钮禁用。

### WebSocket

- 连接保存到当前标签页（`OpenTab.wsConn`），输入框内容作为文本帧通过**同一条 WebSocket 连接**发送，不重新发起握手。
- 发送与接收实时追加到响应体和网络日志（`→` / `←`）。
- 后台读取协程与交互写入通过 `WSConn` 写锁串行化，避免并发写帧。
- 取消/断开后清空连接引用；每次发送递增 `sendSeq`，丢弃旧请求迟到的回调结果。

### SSE

- SSE 是服务端→客户端的单向流，SSE 连接本身不能发送消息。
- 交互输入通过**独立 HTTP POST** 发送到同一地址（继承当前请求的变量、请求头与认证，`Content-Type: text/plain`），SSE 流保持打开。
- 演示服务新增 `POST /sse/events`：接收纯文本或 `{"message":"..."}`，广播给所有 SSE 订阅者；订阅端收到 `event: client` 事件并在 EasyPostman 响应体实时显示。
- 请求参数仍保留在 POST 地址上（演示服务忽略）；发送结果状态与响应状态记录在网络日志。

## 验证

- `TestWebSocketInteractiveSendViaUI`：通过真实界面输入框输入并点击「发送消息」，同一连接收到回显，响应体实时出现 `→` / `←`，取消后连接结束。
- `TestSSEInteractiveSendViaPOST`：SSE 流打开时通过 POST 发送消息，服务端广播后从流中收到 `sse[client]` 事件。
- 服务端 `TestSSEBroadcastFromClient`：验证 POST 广播与订阅者收到的 `event: client`。
- 可选联调测试 `TestStreamInteractionAgainstLocalService` 对本地 Gin 服务验证两种协议的交互输入（默认跳过，设置 `EASYPOSTMAN_STREAM_BASE_URL` 启用）。

## 关闭标签时的请求取消

- `CloseTab`、`closeOthers`、`closeRight`、`closeAllTabs`、删除请求对应的标签、切换工作区、标签恢复替换时统一取消仍在发送中的标签请求。
- 取消覆盖 HTTP、SSE 流、WebSocket 连接会话，以及 SSE 交互输入发起的独立 HTTP POST（复用主请求 context）。
- `sendSeq` 防止旧请求的迟到回调写入新请求状态；取消后后台 goroutine 正常收尾并写入「已取消」历史。
- 新增测试：`TestCloseTabCancelsHTTPRequest`、`TestCloseTabCancelsWebSocket`、`TestCloseAllTabsCancelsRunningRequests`、`TestCloseTabCancelsSSEInteractivePost`。
