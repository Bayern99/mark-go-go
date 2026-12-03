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
- `settings.json` 升到 `schemaVersion: 2`，`genui.backend` 选当前后端，`genui.backends[id]` 各自保存命令、参数、模型、模型所属 `provider`、模型列表与思考等级。v1 的顶层 `model`、`agentCommand`、`models` 迁到 Antigravity（v1 里就是 `agy`）。新用户按 `codex-acp` → `pi` → `agy` 轻探测首个已安装且已有 Runner 的后端，Codex 必须同时找到 `codex-acp` 与 `codex`；找不到时保持未设置，不写后端或模型。自动选择不持久化，旧设置里已有的后端和用户明确选择的后端不再被自动探测替换。
- `Settings / Plugins / GenUI` 是唯一的后端编辑器：`Backend` Select、当前后端的一行状态、只解析路径的 `Check again`、读取模型的 `Test & Refresh`、当前后端需要登录时的 `Sign in in Terminal`（通用系统 Terminal，Codex 用 `codex-acp login`，Antigravity 用 `agy acp --login`）、动态 `Model`、按能力出现的 `Reasoning effort`，以及默认只为 Custom ACP 展开的 `Advanced`（命令与参数）。未设置时 Backend 显示 `Not set up`、Model 显示 `—`；下拉按 Codex、Pi、Antigravity、Custom ACP 排列并显示各项状态。GenUI 面板保留后端与模型的只读摘要、`Configure…`、生成要求与生成动作；未设置时生成动作换成跳转设置页的 `Set up GenUI…`。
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

- **`internal/genui/orchestrator.go`**：orchestrator 拥有协议无关的生成流程：每轮独立目录、prompt、preview、校验和提交；Runner 只处理某个 agent 的协议。
- **`internal/acp/probe.go`**：probe 只证明无需生成即可证明的事实：executable 可解析、能回答版本、ACP initialize 握手兼容。缺少版本答案不是不可用证据，认证状态也必须由证据驱动，不能从 authMethods 猜测。
- **`internal/acp/generate.go`**：模型与 effort 只在 agent 声明的 options 中存在并提供所请求值时写入；失败不会误入 legacy 路径。只有 legacy 模型列表接受复合 id。设置与下一次运行记录 agent 实际确认的值，而不是请求值。
- **`internal/pigenui/pigenui.go`**：Pi 没有 sandbox 且工具调用前不询问，因此每次生成必须加载应用自带的 guard extension，并在握手证明 guard active 且版本匹配后才发送 prompt；否则拒绝生成。
- **`internal/pigenui/guard/policy.js`**：guard policy 与 Pi API 解耦，可用 plain Node 测试。路径按 Pi 的规则解释并解析存在部分的符号链接，读取限制在轮次目录内，写入只允许该轮 out.json；tool allowlist 只包含文件工具，从不向模型声明 shell。
- **`internal/pigenui/pigenui.go`**：每个 Pi 轮次使用自己的进程和目录，结束后关闭。Pi session 不能更换工作目录，guard 允许路径在进程生命周期内固定，因此复用进程会牺牲隔离。启动参数禁用其他 extensions、项目资源、MCP、context files 和 Pi history。
- **`internal/pigenui/probe.go`**：Pi 以 provider 命名凭证检查、模型写入和 Terminal 登录；应用把 provider 记录在所选模型旁。auth check 不请求或打印 credential，只用退出码区分 ready、not_ready 和 invalid。
- **`internal/pigenui/runner.go`**：取消、超时或窗口消失时先请求 Pi 停止并给出短暂宽限，再结束进程组。pirpc 只是按行 JSONL 传输和 id 关联，不理解后端命令语义。
- **`internal/acp/generate.go`**：reasoning effort 的协议名按后端兼容：agy 使用 `thought_level`，Codex 使用 `reasoning_effort`。
- **`internal/acp/generate.go`**：ACP 启动参数是后端协议的一部分：`codex-acp` 为空参数，agy 使用 `acp`。
- **`internal/acp/generate.go`**：turn 结束时只有 session 已关闭且进程 idle 的进程可以复用，其他进程必须退出，避免把不可交接状态带给下一轮。
- **`internal/acp/probe.go`**：Codex CLI 可由 `CODEX_PATH` 指定；未指定时按普通工具查找 `codex`。Codex 的自动选择与轻检查都必须同时找到 `codex-acp` 和这个底层 CLI。
- **`internal/acp/probe.go`**：`ListModels` 只执行 initialize、`session/new`、读取声明与 `session/close`；模型刷新绝不发送 prompt 或运行生成。
- **`internal/genui/backend.go`**：settings.json v1 中的 `agy` 是 Antigravity CLI 名称，迁移与规范化必须继续识别它。
- **`internal/genui/sectiontext.go`**：`SectionHashOf` 的引用文本使用 UTF-16 offsets，并排除 section 自身排除的 ranges；这是 view file 兼容约束。
- **`internal/genui/statementpreview.go`**：preview 可以读取尚未写完的 `out.json`，但在完整文件通过 `CheckCandidate` 前不做候选校验。
- **`internal/pigenui/guard.go`**：guard extension 写到 turn folder 之外的独立文件夹，使 agent 既不能读取也不能覆盖约束自己的代码。
- **`internal/pigenui/probe.go`**：Pi 对未知 provider 报告 `not_ready`；因为不存在可登录对象，这不表示 login-required。
- **`internal/pigenui/runner.go`**：Pi 的 `handled` 表示 extension 已消费 prompt，因此没有 generation run，也不会等到 `agent_settled`。
- **`internal/pigenui/runner.go`**：普通 Pi command 带着 turn cancellation 快速应答；prompt 先被 acknowledged，随后通过事件继续流式报告。
- **`internal/pigenui/runner.go`**：Pi 的流式 delta 嵌在 `message_update.assistantMessageEvent`，tool run 是顶层 `tool_execution` record；事件形状属于 RPC 兼容边界。
- **`internal/acp/generate.go`**：ACP agent 每轮只按后端声明的命令与参数启动一次，并始终在该轮自己的 folder 中运行。
- **`internal/nativegenui/settings_page_test.go`**：启动、窗口重新聚焦与 `Check again` 都重新读取自动选择并只解析各后端路径；没有用户选择时新出现的后端可以被选中。只有本会话已测试的后端会在聚焦时继续做进程级 probe，聚焦本身不打开 model session。
- **`internal/pigenui/models.go`**：模型刷新与凭证 probe 不提交 prompt，也不提交文档文本；它们在独立 folder 中短暂运行，并在返回前结束自己的进程。
- **`internal/pirpc/process_unix.go`**：受管 CLI 放进自己的 process group，停止时杀掉整组；否则 CLI 启动的 helper 会继续持有管道，使关闭无法完成。
- **`internal/workspace/settings.go`**：后端配置缺失的字段从 registry defaults 补齐，因此只写入部分字段的 settings 文件仍能启动对应 CLI。
- **`internal/workspace/settings.go`**：没有可用 probe 时后端与模型都保持空；自动探测只影响内存中的当前选择，写其他偏好时不把它保存成用户选择。v1 迁移与旧 v2 中已存的后端都视为明确选择，之后不被探测改写。Antigravity 不再带写死的默认模型或模型列表。
- **`internal/genui/runner.go`**：模型列表非空且没有登录、缺失、过旧或运行错误证据时才把后端标为 ready；Pi 的明确空列表是 login-required，ACP 空列表保持 unknown。生成失败只有 agent-not-found 与 auth-required 改写状态，取消、超时、无效输出和普通错误只保留本次失败。
- **`internal/nativegenui/panel.go`**：未设置后端或 Custom ACP 命令为空时，摘要不显示模型 ID，生成入口换成 `Set up GenUI…` 并深链到 GenUI 设置页；已有后端与命令的生成路径不变。
