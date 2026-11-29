# ADR 0017 · 外部 Agent 的本机通道与独立 CLI

Status: accepted

外部 Harness 需要在用户自己的终端里读写当前工作区，而 Feynman 的本地 HTTP + 会话 Token 通道只服务它自己的研究会话：Token 按研究会话发放，工作区绑定在注册时写入，外部进程拿不到。此 ADR 记录为外部 Agent 增加的第二条通道，以及随之拆出的独立 CLI。

**Decision**

- 通道是 `<UserData>/ipc.sock` 上的 Unix socket，父目录 `0700`、socket `0600`，在设置里显式启用前不监听；关闭时停止监听并删除 socket，启动时清理上一次崩溃留下的 socket，若仍有实例在应答则拒绝接管。
- 每行一条 JSON-RPC 消息，复用与 Feynman HTTP 相同的工具分发。连接的第一帧是客户端的工作目录 `{"cwd": ...}`，服务端把它规范化后选出包含它的最深已打开工作区根目录，绑定这条连接；没有匹配就返回 `WORKSPACE_NOT_OPEN`。stdio 垫片用自己的工作目录写这一帧，客户端只看到标准 MCP 消息。
- 工具面收敛为七项：`read_document`、`get_workspace`、`propose_edit`、`create_document`、`open_document`、`write_genui_view`、`create_checkpoint`。结果与审阅队列解耦：`propose_edit` 只回提案 id、修订号、hunk 数与一句摘要，`resources/list` 不再扫盘，文件清单有上限并报告 `truncated`。提案与检查点的来源由服务端按通道写入。
- 同时支持两个 MCP 时代：`server/discover` 与逐请求 `_meta` 版本（`2026-07-28`），不支持的版本回 `-32022` 并列出支持版本；旧 `initialize` 握手协商，未知版本回落到 `2025-11-25`。
- `cmd/markgogo` 是独立二进制，只链接纯 Go 包（`internal/ipc`、`internal/markdown`、`internal/genuikit`、`internal/appversion`），不链接 MyGo 桌面运行时。应用未运行时 `read` 与 `genui format` 走本地只读路径，写操作返回 `APP_NOT_RUNNING`，不静默改盘。

**Considered Options**
- 复用 Feynman 的 HTTP 端口与 Token：外部进程没有 Token 发放路径，而且把本机通道暴露成端口。
- 让 CLI 链接 `internal/workspace` 直接操作文件：会把 MyGo 桌面运行时拖进 CLI，并让 CLI 绕过应用内的审阅队列与检查点。

**Consequences**
- 章节与笔记解析下沉到无 GUI 的 `internal/markdown`，`internal/workspace` 与 `internal/genui` 保留原有名字作为薄别名。
- 通道的启用开关先落在 `settings.json` 的 `externalIPC` 字段；Settings 界面属于后续票。
- 写操作向 `<UserData>/mcp-audit.jsonl` 追加一条 JSONL 记录（时间、通道、根目录、工具、目标、结果码）。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- markgogo 是面向外部 agent 的薄客户端：应用运行时通过本地 socket 请求，应用未运行时自己读取文件，不链接桌面 UI；稳定错误码映射到独立 exit code，错误只写 stderr。
- 本地通道是用户数据目录中的 Unix socket，使用换行分隔的 JSON-RPC，首帧声明调用方工作目录；用户数据目录可由 MARKGOGO_USER_DATA 覆盖。
- stdio shim 在 MCP 客户端与 socket 之间转发完整消息。应用重启后重新连接并恢复旧协议握手，但结果未知的消息绝不重放，避免重复执行。
- CLI 安装只链接到用户自己的 bin 目录，不 sudo、不写 /usr/local/bin、不改 shell profile，也绝不覆盖不是本应用创建的路径。
- MCP 配置只包含 command 与 args，没有 port 或 token；未知 harness 归到 Other，保证保存或粘贴的值不会让设置页失去提示。

### 迁移原文

- **cmd/markgogo/main.go:1**：Command markgogo is the thin Mark Go Go client for external agents. It talks to the running app over its local socket and reads files itself when the app is not running; it does not link the desktop UI.
- **cmd/markgogo/main.go:26**：Exit codes. Each stable app error code has its own, so a script can branch on the status alone.
- **cmd/markgogo/main.go:134**：fail reports an error the way a script can read it, and never on stdout.
- **cmd/markgogo/main_test.go:20**：fakeApp serves the socket protocol so the CLI can be driven without the GUI.
- **internal/agentcli/agentcli.go:1**：Package agentcli puts the markgogo command this app carries into the user's own bin folder, and removes only the link this app made. It writes nothing outside that folder: no sudo, no /usr/local/bin, no shell profile.
- **internal/agentcli/agentcli.go:123**：Install links this build's command into Dir, creating the folder if it is missing. A path it did not make is never overwritten.
- **internal/agentguide/agentguide.go:39**：Harnesses are the agents Settings / External Agents offers, in the order it shows them.
- **internal/agentguide/agentguide.go:65**：HarnessByID finds a harness; an unknown ID is Other, so a saved or pasted value never leaves the page without a prompt.
- **internal/agentguide/agentguide.go:76**：MCPConfig is the JSON object an MCP client is given: a command and its arguments, no port and no token.
- **internal/agentguide/agentguide.go:84**：Prompt is the instructions to paste into a harness. The socket path is named because a reader may want to check that the app listens where the agent looks.
- **internal/ipc/ipc.go:1**：Package ipc is the local channel between the Mark Go Go app and the markgogo CLI: a Unix socket that speaks newline-delimited JSON-RPC, opened by a first frame that names the caller's working directory.
- **internal/ipc/ipc.go:24**：SocketName is the socket file inside the user data directory.
- **internal/ipc/ipc.go:29**：ChannelExternal names the local socket channel in proposal sources and audit records.
- **internal/ipc/ipc.go:35**：LegacyProtocolVersion is the newest handshake-based MCP revision.
- **internal/ipc/ipc.go:42**：Error codes the app and the CLI report in a stable, machine-readable form.
- **internal/ipc/ipc.go:52**：AppError is a failure the caller can act on, keyed by a stable code.
- **internal/ipc/ipc.go:72**：CodeOf reports the stable code of err, or "" when err carries none.
- **internal/ipc/ipc.go:92**：Hello is the first frame a caller writes to the socket.
- **internal/ipc/ipc.go:107**：UserDataDir is the directory the app keeps user data in: the MARKGOGO_USER_DATA override, else the platform config directory joined with the app name.
- **internal/ipc/ipc.go:121**：SocketPath is the socket inside a user data directory.
- **internal/ipc/ipc.go:176**：Client asks the running app for work over the local socket.
- **internal/ipc/ipc.go:185**：Connect opens the socket and completes the first frame.
- **internal/ipc/ipc.go:262**：withModernMeta adds the per-request protocol version and client identity the modern MCP revision requires, leaving params the caller already set alone.
- **internal/ipc/ipc.go:295**：NotRunning reports that nothing answered at the socket.
- **internal/ipc/ipc_test.go:30**：shortTempDir keeps a socket path inside the 104 byte limit Darwin gives Unix sockets.
- **internal/ipc/ipc_test.go:436**：the app quits right after the handshake。
- **internal/ipc/ipc_test.go:476**：hung app: never answers the repeated handshake。
- **internal/ipc/shim.go:19**：ShimOptions configures the stdio shim: `markgogo mcp` runs one of these between an MCP client's standard streams and the app's socket.
- **internal/ipc/shim.go:32**：RunShim copies newline-delimited MCP messages from stdin to the app socket and back, dialing again after the app restarts. It never replays a message whose result is unknown.
- **internal/ipc/shim.go:46**：Shim is the stdio to socket pipe.
- **internal/ipc/shim.go:104**：connectLocked dials the app when no connection is open and restores the legacy handshake a reconnect would otherwise lose. It returns the refusal so the caller can report it, and keeps the connection closed.
- **internal/ipc/shim.go:137**：negotiateLegacy repeats the initialize handshake on a new connection so an old client keeps the protocol revision it already agreed to.
- **internal/ipc/shim.go:276**：messageID reports a message's id and whether it is a request rather than a response or a notification.
- **internal/ipc/shim.go:295**：legacyVersionOf reports the revision a legacy initialize result negotiated.
