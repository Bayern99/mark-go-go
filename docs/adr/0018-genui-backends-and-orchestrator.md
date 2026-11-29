# ADR 0018 · GenUI 多后端、编排层与 Runner 接口

Status: accepted

## Context

GenUI 只有一条路：`agy acp`。生成流程又把 ACP 细节（进程缓存、会话、`configOptions`、权限回调）和每个后端都需要的编排（每轮隔离目录、`source.md`/`view.json`、提示词、25 ms 预览、候选校验与提交）写在同一处。要接入 Codex（`codex-acp`，无参数启动），并让用户配置 Custom ACP，需要先把两层分开，再把命令、参数与模型选择变成每个后端自己的配置。实测 `codex-acp 1.13.1` + `codex-cli 0.172.0`：`session/set_config_option(model, <已声明 id>)` 会随之声明 `reasoning_effort`；写成未声明的复合 id 返回 `-32602`；会话初始模型可能不在服务端模型列表里，且没有思考等级。

## Decision

- 生成拆成**协议无关的 Orchestrator** 与 **Runner**。Orchestrator 负责隔离目录、`source.md`、`view.json`、`GenerationPrompt`、每 25 ms 读取 `out.json` 的预览、`Merge`、候选校验、`ReplaceView`；失败、无效结果或取消都保留原视图。Runner 提供 `Probe`、`ListModels`、`ExecuteTurn`、`Close`，只管自己的协议、进程与会话。
- ACP 把**命令与参数分开**：Codex 用无参数的 `codex-acp`，Antigravity 用 `agy acp`，Custom ACP 用用户提供的命令与参数。`--version` 与 `login` 是独立入口，`CODEX_PATH` 指定底层 `codex`。进程缓存只在确认支持并成功 `session/close` 后保留。
- 模型发现与写入**以 `session/new` 的 `configOptions` 为准**，写入用 `session/set_config_option`；只有缺少 `model` 选项时才读 legacy `models.availableModels`，并在后端支持时用 `session/set_model` 兜底。主路径报错不转成 legacy 写入。选项以每次响应与 `config_option_update` 为准；类别与 ID 兼容 `thought_level`、`thoughtLevel`、`reasoning_effort`。复合 `modelId`（`gpt-6-sol[high]`）只在相符的 legacy 兜底里整段使用，标准路径拆成模型与等级两个已声明值。当前模型没有等级选项时隐藏选择，并跳过写入而不是让会话失败。
- `Probe` 独立确认可执行文件、版本与 ACP 握手，区分已登录、需登录与状态未知；`authMethods` 只说明可用认证方式，不算已登录。只有证据表明 CLI/app-server 或能力不兼容时才是 `agent-outdated`；普通 `-32602` 不算。`ListModels` 用短生命周期会话刷新模型，不提交生成提示或文档内容；刷新时先把已保存且该后端已声明的模型设为当前模型，再读取它支持的思考等级（实测 Codex 只有在模型成为当前模型后才声明 `reasoning_effort`）。
- Finder 启动没有 shell 初始化，因此除了 PATH 还查 `~/.local/bin`、fnm 的 `aliases/default/bin`、`~/.nvm/versions/node/*/bin`、`~/.volta/bin`、`~/.bun/bin`、`/opt/homebrew/bin`、`/usr/local/bin`；不使用瞬态的 `fnm_multishells`。
- `settings.json` 升到 `schemaVersion: 2`，`genui.backend` 选当前后端，`genui.backends[id]` 各自保存命令、参数、模型、模型所属 `provider`、模型列表与思考等级。v1 的顶层 `model`、`agentCommand`、`models` 迁到 Antigravity（v1 里就是 `agy`）。新用户按 `codex-acp` → `pi` → `agy` 探测首个已安装且已有 Runner 的后端。
- `Settings / Plugins / GenUI` 是唯一的后端编辑器：`Backend` Select、当前后端的一行状态、`Test & Refresh`、当前后端需要登录时的 `Sign in in Terminal`（通用系统 Terminal，Codex 用 `codex-acp login`，Antigravity 用 `agy acp --login`）、动态 `Model`、按能力出现的 `Reasoning effort`，以及默认只为 Custom ACP 展开的 `Advanced`（命令与参数）。GenUI 面板只保留后端与模型的只读摘要、`Configure…`、生成要求与生成动作。
- 权限回调不变：允许 `think`、`read`、`search` 与仅限 `out.json` 的 `edit`，拒绝 `execute` 和越界写入；自动批准可能不经过宿主回调，因此它不等于 OS 沙箱。
- Pi 后端（#194）不经 ACP：它用共享的 `internal/pirpc` 直连 `pi --mode rpc`，并自己决定命令行参数。Pi 没有沙箱、也不会逐次征求许可，因此 `--tools read,write,edit` 只限制工具种类，写入边界由随应用分发、以 `-e` 在 `--no-extensions` 下显式加载的守卫扩展给出：`read` 限本轮隔离目录、`write`/`edit` 限本轮 `out.json`，判定按解析符号链接后的绝对路径。守卫在 `session_start` 通过 `setStatus` 报告版本与本轮 token，宿主在收到该报告前不发 `prompt`；报告缺失、版本不符或未拿到路径都按失败处理，绝不在无守卫时降级生成。
- Pi 每轮新启动、结束即退出，不做暖进程缓存：`new_session` 不能换工作目录，守卫允许的路径也按轮固定，复用只省一次进程启动。取消先发 `abort`，3 秒未结束则清理整个进程组；`Main` 的模型与思考等级因此每轮写入。守卫扩展加载失败由 Pi 自身以非零退出与 stderr 说明，宿主把该输出原样作为失败详情。

## Consequences

- 旧 `settings.json` 升级后继续按 `agy` 工作；写入只发生在用户保存设置时。
- 持久化的模型若不在后端当前选项里，界面提示并沿用服务端当前值，不写入未声明的值。
- 真实 Codex 与 Antigravity 的模型刷新、登录与流式生成仍需在有这两个 CLI 的机器上实测；本 ADR 的自动化覆盖使用 Fake ACP。
- Pi 的后端只实现 `Runner`，编排层不再改动；其自动化覆盖用 Fake Pi，真实 Pi 的流式生成与越界写入拦截仍需在有 Pi 账户的机器上实测。
- Pi 的凭证检查用 `pi auth check --provider <p> --json --no-refresh`，只读退出码与状态，不请求也不输出凭证；未记录 `provider` 时登录状态保持未知，而不是显示已登录。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- orchestrator 拥有协议无关的生成流程：每轮独立目录、prompt、25ms preview 轮询、校验和提交；Runner 只处理某个 agent 的协议。每次 agent 写完后再读一次，避免 preview 停在最后一次 tick。
- probe 只证明无需生成即可证明的事实：executable 可解析、能回答版本、ACP initialize 握手兼容。缺少版本答案不是不可用证据，认证状态也必须由证据驱动，不能从 authMethods 猜测。
- 模型与 effort 只在 agent 声明的 options 中存在并提供所请求值时写入；失败不会误入 legacy 路径。只有 legacy 模型列表接受复合 id。设置与下一次运行记录 agent 实际确认的值，而不是请求值。
- Pi 没有 sandbox 且工具调用前不询问，因此每次生成必须加载应用自带的 guard extension，并在握手证明 guard active 且版本匹配后才发送 prompt；否则拒绝生成。
- guard policy 与 Pi API 解耦，可用 plain Node 测试。路径按 Pi 的规则解释并解析存在部分的符号链接，读取限制在轮次目录内，写入只允许该轮 out.json；tool allowlist 只包含文件工具，从不向模型声明 shell。
- 每个 Pi 轮次使用自己的进程和目录，结束后关闭。Pi session 不能更换工作目录，guard 允许路径在进程生命周期内固定，因此复用进程会牺牲隔离。启动参数禁用其他 extensions、项目资源、MCP、context files 和 Pi history。
- Pi 以 provider 命名凭证检查、模型写入和 Terminal 登录；应用把 provider 记录在所选模型旁。auth check 不请求或打印 credential，只用退出码区分 ready、not_ready 和 invalid。
- 取消、超时或窗口消失时先请求 Pi 停止并给出短暂宽限，再结束进程组。pirpc 只是按行 JSONL 传输和 id 关联，不理解后端命令语义。

### 迁移原文

- **internal/acp/generate.go:366**：applyModel writes the requested model through the declared model option and only falls back to the legacy model list when that option is missing. A failed write on the main path is reported as is: it never becomes a legacy write, because the agent already said which values it accepts.
- **internal/acp/generate.go:403**：The legacy model list is the only place a compound id may be used.
- **internal/acp/generate.go:425**：applyThoughtLevel writes the reasoning effort only when the current options declare an option for it and offer the requested value. A backend that knows neither is not a failure: the session simply runs at its own default.
- **internal/acp/generate.go:460**：confirmedSelection records what the agent reported, so the settings page and the next run use the values that took effect rather than the ones asked for.
- **internal/acp/generate.go:473**：Only the effort the agent reports back is recorded; an effort it did not confirm leaves the saved one alone.
- **internal/acp/generate.go:486**：turnRunner is the ACP adapter behind genui.Runner: it owns the process, the session and the declared options, and the orchestrator owns everything a generation needs regardless of protocol.
- **internal/acp/generate.go:571**：authRequired names the sign-in the backend actually has, not always agy's.
- **internal/acp/generate.go:994**：legacyModelValues reads the pre-configOptions model list an agent may still declare. It is consulted only when session/new had no model option.
- **internal/acp/generate_test.go:188**：An ACP agent only declares the reasoning effort for a model that has one; a model from outside the service list has none.
- **internal/acp/probe.go:22**：ProbeConfig names one backend's executables. Args are what makes the command speak ACP over stdio; its version entry point is always --version.
- **internal/acp/probe.go:37**：Dir is the short-lived session's working directory. It is never a document's folder.
- **internal/acp/probe.go:40**：Model is applied before the catalog is read, because an agent declares a model's reasoning effort only once that model is the current one.
- **internal/acp/probe.go:60**：Probe proves what can be proven without submitting a generation: the executable resolves, it answers --version, and its ACP initialize handshake is one this app speaks. authMethods only lists the ways an agent can sign in, so without further evidence the login state stays unknown.
- **internal/acp/probe.go:108**：A missing version answer is evidence, not proof the agent is unusable: the handshake below decides that.
- **internal/acp/probe.go:163**：A plain -32602 means the agent did not like a parameter, which says nothing about its version.
- **internal/acp/probe.go:360**：splitRequestedModel separates a saved legacy compound id from its base model.
- **internal/acp/process_cache_test.go:563**：A backend that declares no session/close leaves no way to end a session, so the cache must not keep its process for the next turn. This is the degraded path a Custom ACP setup reaches when it runs an adapter such as pi-acp.
- **internal/acp/process_cache_test.go:576**：The turn's process ends with the turn, because no session/close means no safe handover to the next one.
- **internal/genui/backend.go:12**：Backend describes one GenUI agent backend: the executable it starts, the arguments that make it speak ACP over stdio, and the separate entry points for its version and its Terminal login. Ready is false while the backend has no Runner yet; its card stays in Settings without being selectable.
- **internal/genui/backend.go:73**：ProbeOrder is the order a first run looks for an installed backend.
- **internal/genui/backend.go:117**：SplitCommand turns a command the user typed into the executable and its arguments, so a launch never hands exec a command line it cannot resolve.
- **internal/genui/backend.go:127**：SplitModelID separates the effort a compound model id carries, such as "gpt-6-sol[high]", from the model's own id. ACP agents declare the model and its reasoning effort as separate options; only the legacy model path accepts the compound form.
- **internal/genui/envelope.go:27**：AssembleView wraps agent messages in the view file envelope and reports the version it stamped: 3 for openui-lang statements, 2 for A2UI components.
- **internal/genui/orchestrator.go:24**：Orchestrator is the protocol-independent half of a generation. It gives every turn its own directory with source.md and, for an update, view.json, builds the prompt, polls out.json every 25 ms for a streaming preview, then merges, validates and commits the candidate. A Runner only ever speaks its agent's protocol.
- **internal/genui/orchestrator.go:44**：Called in order: OnDir once the turn's directory exists, Artifact for every file worth recording, Observe for validation events.
- **internal/genui/orchestrator.go:50**：PreviewInterval overrides the out.json poll. Tests set it; production keeps 25 ms.
- **internal/genui/orchestrator.go:178**：startPreview streams what the agent has written to out.json so far. It stops when the returned function is called, and does nothing for an update, whose candidate is a fragment the reader cannot render alone.
- **internal/genui/orchestrator.go:226**：The agent may have written the rest after the last tick: read once more so the reader sees the finished preview rather than whichever tick happened to land last.
- **internal/genui/runner.go:5**：AgentStatus is what a Probe found out about one backend. AuthMethods in an ACP initialize answer lists the ways an agent can authenticate; it says nothing about whether that already happened, so only evidence moves a backend off AgentStatusUnknown.
- **internal/genui/runner.go:29**：ModelOption is one model an agent offers. Provider is set by backends that name a provider beside the model, such as Pi, whose credential checks, model writes and Terminal login all take a provider rather than a model.
- **internal/genui/runner.go:50**：ModelCatalog is what ListModels learned without submitting a generation request. ThoughtLevels are the levels the current model offers, because an ACP agent only declares that option once a model is applied.
- **internal/genui/runner.go:78**：Runner is one agent backend's protocol adapter: everything the orchestrator needs to know about an agent, and nothing about ACP.
- **internal/genui/statementpreview.go:8**：StatementPreview is the part of a version 3 createSurface message that has been written completely enough to read. Statements contains only complete JSON strings; the OpenUI Lang stream parser handles the statements from there.
- **internal/pigenui/guard.go:12**：guardFiles is the guard extension that ships with this app. It is copied out per turn instead of being loaded from the user's Pi folders, so a Pi installation's own extensions, packages or settings can never replace it.
- **internal/pigenui/guard/guard.js:1**：The guard extension Mark Go Go loads into every Pi generation. The host passes the turn's allowed paths through the environment, which never changes for the life of the process, and this extension reports that it is guarding before the host sends a prompt. If it is not guarding, the host must not generate anything: Pi has no sandbox of its own.
- **internal/pigenui/guard/policy.js:1**：Guard policy for Mark Go Go's Pi backend. Pi has no sandbox and does not ask before a tool call, so the host loads this extension and Pi tells it about every call before the call runs. These are the decisions only: keeping them free of Pi's API is what lets this file's tests run under plain Node.
- **internal/pigenui/guard/policy.js:14**：asPiReadsIt rewrites a tool's path the way Pi's file tools do before they touch the disk (utils/paths.js normalizePath): unicode spaces, a leading @, ~ for the home folder and file:// URLs. Judging the raw text instead would let "~/x" or "@/x" pass as a file inside the turn's folder.
- **internal/pigenui/guard/policy.js:35**：canonical resolves the part of a path that exists and keeps the rest, so a symbolic link cannot move a read or a write away from the paths the host allowed. A file that is about to be created has no link of its own yet.
- **internal/pigenui/guard/policy.js:55**：isInside answers whether target sits in root or deeper, never at a sibling that merely shares root's prefix.
- **internal/pigenui/guard/policy.js:62**：blockedReason returns why a tool call must not run, or "" when it may. reads stay in the folder the turn was given; writes stay on that turn's out.json.
- **internal/pigenui/guard_test.go:12**：TestGuardPolicyKeepsToolCallsInTheTurn covers the guard's own decisions against real files: a read outside the turn's folder, a write that is not out.json, a climb with "..", and a symbolic link that leaves the folder. The policy is plain JavaScript so it runs under Node, which is what Pi itself needs; a machine without Node skips this and still runs the Go tests that prove a turn never starts without the guard.
- **internal/pigenui/guard_test.go:56**：The policy holds the version the guard reports; this package holds the one it accepts, and a mismatch stops a turn rather than generating unguarded.
- **internal/pigenui/pigenui.go:1**：Package pigenui is the GenUI backend that drives Pi's own RPC mode, the way Feynman is driven over RPC: no ACP adapter in between. It hands the shared JSONL transport a process it prepared itself and turns Pi's events into the progress the reader sees. Pi has no sandbox and does not ask before a tool call, so every generation loads the guard extension in this package and refuses to run without proof that the guard is active. Each turn starts its own process in its own folder and ends it again: a Pi session cannot change its working folder, and the guard's allowed paths are fixed for the life of the process, so reuse would trade isolation for one process start.
- **internal/pigenui/pigenui.go:29**：GuardVersion is the guard protocol this app knows. It must match GUARD_VERSION in guard/guard.js, and a guard that reports another version stops the run instead of generating unguarded.
- **internal/pigenui/pigenui.go:41**：toolAllowlist limits Pi to the three file tools. Plain names make this a complete allowlist rather than an addition to the defaults, so no shell is ever declared to the model.
- **internal/pigenui/pigenui.go:47**：Config is everything one backend launch needs. The provider is recorded beside the model because Pi names a provider in its auth check, its set_model and its Terminal login.
- **internal/pigenui/pigenui.go:86**：RunGeneration runs one GenUI generation on Pi. It is the Pi counterpart of an ACP generation: the orchestrator owns the folder, the prompt, the preview, validation and the commit, and this only supplies the runner.
- **internal/pigenui/pigenui.go:109**：launchArgs are the arguments this app chooses for a generation. Pi 1.6.0 has no --cwd, so the turn's folder is the process's working folder instead. --no-extensions still loads an explicit -e, so the guard is the only extension; --no-approve leaves project-local resources unloaded; --no-mcp and --no-context-files keep servers and instruction files out; --no-session keeps the run out of the reader's Pi history.
- **internal/pigenui/pigenui.go:129**：guardEnv tells the guard extension which paths this turn may touch. The paths never change while the process lives, and the token proves the handshake came from the guard this app loaded for this turn.
- **internal/pigenui/probe.go:17**：authCheckTimeout bounds the read-only credential check.
- **internal/pigenui/probe.go:20**：authCheck is the part of `pi auth check --json` this app reads. It never carries a credential: the app runs the check without --credentials and keeps only the state and the reason.
- **internal/pigenui/probe.go:29**：Probe answers what can be proven without starting a session that could generate: the CLI resolves, and the selected provider's credentials are ready. Pi names a provider rather than a model in `auth check`, so until a model has been refreshed the login state stays unknown: guessing it from the provider's own configuration would claim a login this app has not confirmed.
- **internal/pigenui/probe.go:92**：runAuthCheck asks Pi whether the provider's credentials are ready. The exit code is the answer: 0 ready, 1 not_ready, 2 invalid. Credentials are never requested or printed.
- **internal/pigenui/process_windows_test.go:7**：assertProcessGone has no portable proof on Windows; the turn's own shutdown path waits for the process to be reaped, which the exit records show.
- **internal/pigenui/runner.go:58**：A turn that ends because it was cancelled, timed out or lost its window asks Pi to stop before the process is closed, so nothing keeps working after the reader has moved on.
- **internal/pigenui/runner.go:122**：turn owns one Pi process for one generation: the guard handshake, the model and level writes, the prompt run and what Pi said while it ran. Nothing in it is shared with another turn.
- **internal/pigenui/runner.go:175**：The guard channel is dropped rather than closed: a late status report from a process that is already leaving must not panic a sender.
- **internal/pigenui/runner.go:183**：awaitGuard waits for the guard extension to report in. Without that report this app has no evidence that the tool calls are constrained, so no prompt is sent: a Pi process that is not guarded must never generate.
- **internal/pigenui/runner.go:241**：guardHint is what a reader is told when nothing ran: the refusal is the safe outcome, and only a broken installation can explain it.
- **internal/pigenui/runner.go:264**：applyModel asks Pi for the model the reader chose. Pi names both the model and its provider, and keeps its own current model when this app recorded no provider for it, rather than writing a value the agent would refuse.
- **internal/pigenui/runner.go:287**：applyThoughtLevel asks for the level only when the current model offers it. A level the model does not declare is left unwritten so the run keeps Pi's own default instead of failing.
- **internal/pigenui/runner.go:341**：cancel asks Pi to stop and gives it a short grace before the whole process group is killed, so a cancelled turn cannot leave work running.
- **internal/pigenui/runner.go:344**：The abort is written before the wait starts, so the grace period is spent on Pi's own work rather than on this app getting around to asking.
- **internal/pigenui/runner.go:516**：handleUIRequest answers Pi's extension UI records. The guard's own status report is how this app learns the guard is active; a dialog this app cannot show is declined and the run is aborted; notifications are dropped, because a generation has no window to show them in.
- **internal/pigenui/runner_test.go:98**：The guard file lives in a folder of its own, so its path is the one argument the test cannot know in advance.
- **internal/pirpc/pirpc.go:1**：Package pirpc speaks Pi's JSONL RPC transport: one JSON record per line on stdin and stdout, responses correlated by id, session events by type, and the extension UI sub-protocol. It knows nothing about which CLI arguments make a program speak RPC or what its commands mean; each backend names the program, prepares the *exec.Cmd, and reads the events it cares about.
- **internal/pirpc/pirpc.go:80**：New wires the program's pipes and starts it. Start must follow, once the caller has installed its handlers, so no record is dispatched into a client that is still being assembled.
- **internal/pirpc/process_windows.go:7**：Configure has nothing to prepare on Windows: a child process is not put in a group of its own here, so Stop ends the program itself.
- **internal/workspace/genui.go:19**：UsableModel is the model a generation may ask for: the saved one only while the backend's list still declares it. A stale choice is left out rather than written, so the agent keeps its own current model instead of refusing.
- **internal/workspace/genui.go:67**：ProbeGenUI confirms whether a backend can be started and what it answered. It never sends a generation request.
- **internal/workspace/genui.go:180**：OpenGenUILogin starts a backend's own sign-in command in the system Terminal. The app never inherits another plugin's command, profile or environment.
- **internal/workspace/genui.go:188**：A custom agent has no entry point this app could guess; the hint says to sign in with the agent's own command instead of running it here.
- **internal/workspace/genui.go:199**：Pi signs a provider in, not a model, so the app names the provider it recorded beside the model rather than asking Pi to guess.
- **internal/workspace/genui_pi.go:59**：rememberCatalog records what a refresh learned about a backend: its models, and the provider of its current model when none was recorded yet. The provider is what Pi's credential check, model write and Terminal login are named by.
- **internal/workspace/genui_pi_test.go:17**：writePiScript puts an executable at dir/pi and returns its path. The scripts below stand in for the Pi CLI, which is the only system boundary these tests cannot run for real.
