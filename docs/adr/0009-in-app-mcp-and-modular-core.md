# ADR 0009 · 进程内 MCP Bridge、无头 GenUI 校验与 MyGo 模块边界

Status: accepted

Mark Go Go 在桌面端 Go 进程内提供一个仅监听 `127.0.0.1` 随机端口、按会话校验 Bearer Token 的 Streamable HTTP MCP Server，通过 `<work>/.pi/mcp.json` 自动注入 Feynman（未来可零改动复用到外部 Agent）。同时将 A2UI 1.0 + Catalog 校验下沉为纯 Go 无头校验器，并按 MyGo 最佳实践重整 Go 模块边界。

本 ADR 记录原生 UI 迁移前的宿主决定。迁移后的窗口和视图由 [MyGo Native UI](../../ARCHITECTURE.md) 绘制；原先生成 WebView TypeScript 绑定的方式已退役。

**Considered Options**
- 继续使用整篇拷贝 `<work>/current-document.md` + 提示词拼接，并保留 GenUI 校验对活 WebView `EvalContext` 的依赖：Feynman 看不到未保存缓冲与 `<!-- note: ... -->` 批注，无法提交局部变更提案，且 Go 后端无法无头校验 GenUI 产物。
- 保留无点号模块名 `module markgogo` 与根目录单 `package main`：子模块可直接抢锁读写 `documentHost` 内部字段；且 `third_party/mygo/internal/tsgen/source.go` 要求包路径首段包含 `.` 才会为纯 DTO 子包保留 TypeScript JSDoc 与枚举联合类型。

**Consequences**
- MCP Server 同时提供只读 Resources（`workspace`、`document`、`sections`、`notes`）与结构化 Tools（`propose_edit`、`create_document`、`open_document`、`write_genui_view`、`create_checkpoint`），所有对已有原文的修改均进入 Agent 无关的 Hunk 级 `Change proposal` 队列，并在当前视图模式下以单次可撤销事务合入。
- `go.mod` 模块路径迁移为 `github.com/Bayern99/mark-go-go`，Go 后端拆分为职责单一的 `internal/` 领域包（工作区/文档、审阅/检查点、GenUI 无头校验、Feynman/ACP 适配、MCP Server），`package main` 负责依赖装配。原生窗口直接使用 Go 服务；WebView TypeScript 绑定留在固定的 [迁移前提交](https://github.com/Bayern99/mark-go-go/tree/81522cb48ec9718bffbda0255df1039692a2f6cd)。
- 单文档检查点在 Git 仓库内沿用独立本地引用并补充标签/来源元数据，在非 Git 工作区回退为应用内轻量本地快照。

## 代码层决定

- **internal/mcp/errors.go:14**：迁移的代码层决策：appError is the stable, machine-readable failure a tool returns in // structuredContent when isError is true.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/errors.go:42**：迁移的代码层决策：classifyFailure turns a failure from the workspace or review service into a // stable app error.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:27**：迁移的代码层决策：unknownClient is what the channel calls a request whose _meta named no // client: the legacy handshake may not, and Settings says so rather than // inventing a name.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:41**：迁移的代码层决策：ExternalServer is the opt-in local socket channel: newline-delimited // JSON-RPC at <UserData>/ipc.sock, opened by a first frame that names the // caller's working directory.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:73**：迁移的代码层决策：Listening reports whether the socket is being served now.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:80**：迁移的代码层决策：LastCall reports the most recent request the socket answered. A server that // has answered none reports false, and the page says no agent has called yet.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:88**：迁移的代码层决策：note records the request in line as the last thing the channel saw. A // notification carries a method but no id, and a client that names itself in // one request rarely repeats the name in the next: only requests count, so the // page never reports "an unknown client" one frame after a named one. It reads // only what the page shows, so a malformed message stays the dispatcher's // business.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:134**：迁移的代码层决策：Start listens on the socket, cleaning up a socket a previous run left behind.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:155**：迁移的代码层决策：The socket's parent folder holds only the user's own files.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:191**：迁移的代码层决策：clearStaleSocket removes a socket file that nothing answers on, and refuses // to take over one that another instance is serving.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external.go:365**：迁移的代码层决策：Close stops listening, closes the open connections, and removes the socket.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external_test.go:359**：迁移的代码层决策：A leftover socket file from a crashed run must not stop the next start.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/external_test.go:941**：迁移的代码层决策：A legacy client names itself nowhere, and the page says as much.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/protocol.go:6**：迁移的代码层决策：modernProtocolVersion declares its version on every request.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/protocol.go:8**：迁移的代码层决策：latestLegacyProtocolVersion is the newest handshake-based revision the // server answers when a legacy client asks for one it does not know.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/protocol.go:11**：迁移的代码层决策：defaultProtocolVersion serves a legacy client that never initializes.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/protocol.go:14**：迁移的代码层决策：channelFeynman names the Feynman HTTP channel in proposal sources and // audit records; channelExternal names the local socket.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/protocol.go:25**：迁移的代码层决策：errCodeUnsupportedProtocolVersion reports a request that states a // protocol revision this server does not implement.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/server.go:62**：迁移的代码层决策：source is the provenance tag the server writes for this channel; a caller // cannot claim another one.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/server.go:518**：迁移的代码层决策：handleInitialize answers a legacy handshake, agreeing to the requested // revision or, when it is unknown, to the newest one the handshake supports.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/server.go:538**：迁移的代码层决策：The socket carries one MCP session per connection.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/mcp/toolcalls.go:79**：迁移的代码层决策：truncateAtLine cuts a read at a line boundary without breaking a rune, and // reports whether anything was dropped.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/workspace/mcp_bridge.go:23**：迁移的代码层决策：MaxWorkspaceListingFiles bounds the file list an MCP client receives so // that listing a large folder never becomes an unbounded transfer.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/workspace/mcp_bridge.go:28**：迁移的代码层决策：Errors MCP callers map onto their stable error codes.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/workspace/mcp_bridge.go:136**：迁移的代码层决策：MCPBindRoot ties a connection to the workspace instances open at its handshake.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
