# ADR 0008 · Direct Feynman RPC 与全量原生 GUI 壳

Status: accepted (supersedes ADR 0007's pi-acp / Pi RPC relay / sandbox-exec decisions)

Mark Go Go 直接通过 Go 子进程对接 Feynman 官方内置且有上游 CI 保障的 `feynman --mode rpc`，并用非阻塞子进程封装 Feynman 的全部文档化 CLI 管理命令（`status`/`doctor`、`model`、`alpha`、`mcp`、`search`、`packages`、`update`）为侧边栏原生英文 Portrait 界面，不再引入 `pi-acp`、外部 `node`、MITM 中继脚本、侧带 Unix Socket 或内置 `@xterm/xterm` + `creack/pty` 终端页签。

**Considered Options**
- 保留 `pi-acp` + `scripts/feynman-rpc.mjs` + 侧带 `ui.sock`：多一层第三方上游依赖，丢失 `steer`/`follow_up`/`fork`/`get_tree`/`get_session_stats` 与动态 `sourceInfo`，且依赖 `pi-acp` 私有环境变量与 `session-map.json`。
- 保留内置黑底终端页签承载管理命令：破坏 Portrait 视觉统一、引入 329 KB 前端终端包与 PTY 维护成本，且与对话会话互斥。
- 保留 macOS 专用 `/usr/bin/sandbox-exec` 硬编码写白名单：阻断跨平台支持，且 Feynman 上游新增缓存/配置目录时立即触发 `EPERM`。

**Consequences**
- 命令、工作流、Skills 与扩展列表由 `get_commands` 动态驱动。配置通常通过 Feynman 自身的 CLI 子命令写入。Feynman 0.5.71 的搜索命令会同时重置路由和偏好，因此逐项清除 API key 时，应用用 `search status` 验证自身 profile 的 `web-search.json`，然后原子移除所选供应商的字段。
- 仅 3 个依赖 `@clack/prompts` 交互式 TTY 的登录向导（`feynman model login`、`feynman alpha login`、`feynman setup`）在 Portrait 面板内一键唤起系统外部 Terminal，并在窗口重获焦点时自动刷新状态，保持零 `xterm`/零 `creack/pty`/零 `auth.json` 格式耦合；其余全部命令与 API-Key 表单均在侧边栏原生完成。
- Feynman 进程使用应用准备的 `<UserData>/research/<hash>/work` 作为 `--cwd`，把 `.pi/mcp.json` 与脚手架留在该目录。会话 `.jsonl` 使用应用 Feynman profile 的 `.feynman/sessions`。该目录尚未创建时，应用会链接已有全局会话目录。会话按 `cwd` 过滤，兼容 `session-search` 技能。
- 移除 `sandbox-exec` 后，文档写安全由产品级的 Change proposal 审阅流、单文档检查点与外部修改冲突检测保障，同步解锁跨平台运行。
- 会话历史列表与删除通过读取标准 Pi `.jsonl` 会话文件头实现，恢复/切换/分支使用原生 RPC 命令。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- Feynman 重连只由明确的用户动作触发，失败不形成自动重试循环；切换 root 时丢弃旧工作区的会话、分叉和树视图，避免旧状态泄漏。
- 提交失败后的草稿可以恢复，但不能覆盖用户在请求期间新输入的内容；失败提交及其来源单独保留，供用户显式取回。
- 动作弹层把名称保持完整，描述另起一行，窄面板也不能把动作名截成省略号。
- 测试中的等待以事件或状态达成为准，挂起保护只把坏等待变成失败；成功的测试从不依靠时间流逝。

### 迁移原文

- **internal/agent/feynman/research_test.go:154**：The prompt's result and the large update can arrive in either order, so each is received exactly once; the guard only turns a hang into a failure.
- **internal/agent/feynman/research_test.go:847**：researchTestHangGuard only turns a broken wait into a failure. Tests pass when their event or condition arrives, never because a duration elapsed.
- **internal/nativefeynman/chat.go:625**：The name stays whole and the description takes its own line, so a short panel never cuts an action to an ellipsis.
- **internal/nativefeynman/extension.go:128**：reconnect tears down the current connection and starts a new one. It is only called from explicit user actions, so failures never start a retry loop.
- **internal/nativefeynman/extension.go:239**：switchRoot drops every view that describes the previous workspace so stale conversations, forks, and trees cannot leak into the new root.
- **internal/nativefeynman/interaction_regression_test.go:378**：Whitespace-only indentation + attachment in the composer must not be overwritten.
- **internal/nativefeynman/interaction_regression_test.go:417**：Sending the active draft must not discard the held failed draft.
- **internal/nativefeynman/interaction_regression_test.go:431**：Swapping a sources-only composer keeps the held attachment visible and swappable back.
- **internal/nativefeynman/scenes_test.go:379**：Each production surface must show a control only it has, so a scene cannot pass with a stand-in panel.
- **internal/nativefeynman/state.go:104**：restoreDraft returns submitted input to the composer after a failure without overwriting anything the user typed while the request was in flight. When the user already started a new draft, the failed submission and its sources stay separately available for recovery instead of being dropped or merged.
