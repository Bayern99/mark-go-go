# 外部 Agent 与 `markgogo` 命令

**Settings / External Agents** 把一个窗口的工作区交给你在终端里运行的 Agent。

- **`markgogo` 命令**：安装包在 `Contents/Resources/markgogo` 中带有这个独立的命令行程序。点 **Install** 会在 `~/.local/bin` 创建一个指向它的链接，**Uninstall** 只删除这个链接。整个过程不需要 sudo，不修改 shell 配置，也不动其他程序放在那里的文件。从源码直接运行应用时没有这份程序，页面显示 `Not in this build`。此时可以在仓库目录中运行 `go build -o ~/.local/bin/markgogo ./cmd/markgogo` 手动构建。`go install …@latest` 无法构建，因为 `go.mod` 用 `replace` 指向仓库内置的 MyGo。
- **本机通道**：默认关闭。打开后，应用在用户数据目录的 `ipc.sock` 上收发 JSON-RPC 消息，每条消息占一行。目录权限为 `0700`，socket 为 `0600`，只有你本人的账户能连接。通道不监听网络端口，也不使用 Token。页面显示通道是否在监听，以及最近一次外部调用的来源和时间。关闭后停止监听并删除 socket。
- **连接方式**：页面为 Codex、Pi 和其他 Agent 各提供一份提示词和一份 `SKILL.md`。能运行 shell 命令的 Agent 直接调用 `markgogo`。只支持 MCP 的客户端可以注册 `{"command":"markgogo","args":["mcp"]}`，它把 MCP 的标准输入输出转发到同一个 socket。沙箱型客户端（如 Codex）可能不允许访问 Unix socket，这时应在客户端一侧授予权限。
- **命令**：`status`、`read`（章节、行范围、批注）、`propose`、`new`、`open`、`genui format`、`genui write`、`checkpoint`、`doctor`、`agent-prompt`、`mcp`。其中 `read`、`genui format` 和 `agent-prompt` 不需要应用在运行。
- **诊断报告**：`markgogo doctor` 与 **Settings / Diagnostics** 的 **Copy diagnostics** 输出同一份 JSON，列出应用版本、系统与架构、本机通道状态、崩溃日志的路径与状态（是否存在、修改时间、字节大小，不含日志正文）和每个外部依赖的就绪状态，可以直接贴进 issue。应用在运行且通道可达时取自应用内的最新状态（`"source": "app"`），否则在命令行里读取用户数据目录中的设置并自行检查（`"source": "offline"`）。`$HOME` 前缀写作 `~`，报告不含环境变量的值。命令成功生成报告即返回 `0`，某个外部依赖缺失不算命令失败。
- **何时生效**：只有修改提案（`markgogo propose`，MCP 工具 `propose_edit`）会进入审阅队列，在你接受后才修改原文。其余写操作立即生效：
  - `markgogo new`（`create_document`）新建文档，不会覆盖已有文件；
  - `markgogo genui write`（`write_genui_view`）校验后替换阅读视图；
  - `markgogo checkpoint`（`create_checkpoint`）为已保存的文档创建快照；正文与该文档最新一份快照相同时不写入新快照，而是返回那一份与 `created: false`。
- **协议**：通道使用 MCP `2026-07-28`（`server/discover` 与逐请求的 `_meta` 版本），同时兼容旧客户端的 `2025-11-25` `initialize` 握手。

阅读视图的格式见 [GenUI 视图格式](genui/view-format.md)；生成阅读视图所用的本机 Agent 见 [GenUI 后端](genui/backends.md)。
