# ADR 0023 · 零依赖可用与外部依赖的就绪状态

Status: accepted

## Context

0.7.0-rc.1 在一台没有任何 AI CLI 的 Mac 上首次启动时（#285–#289），Feynman 缺 CLI 只有一条字符串错误，并把已经在设置页的用户指回设置页；几个按钮点了没有可见变化；研究面板的 Send 看起来能点；GenUI 没有后端时显示 Antigravity 和一个具体模型。GenUI 有类型化的 `AgentStatus`，Feynman 没有；两者查找可执行文件的目录也不同。ADR 0016 已规定应用只调用用户本机已装、未修改的 CLI，不代管凭证。#291 要求三处界面读同一个状态，并且每个未就绪状态只有一个明确的下一步。

## Decision

- **零依赖可用。** 不装任何外部依赖时，Markdown 编辑、预览、Checkpoints 与导出（Pandoc 除外）完整可用；首次启动不弹出配置向导，Setup 卡片只在用户打开某个插件时出现。
- **术语。** 外部依赖指用户自己安装、应用会调用的命令；就绪状态是某个外部依赖当前能否使用。插件的就绪状态由它当前用到的外部依赖推出。GenUI 没有选后端，或所选 Custom ACP 的命令为空时，是插件级的 `Not set up`，不是依赖的就绪状态。
- **状态集合。** `checking`、`ready`、`unverified`、`not-installed`、`needs-login`、`outdated`、`broken`。GenUI 的 `AgentStatus` 一一对应：`ready`→`ready`，`unknown`→`unverified`，`login-required`→`needs-login`，`agent-outdated`→`outdated`，`not-installed`→`not-installed`，`failed`→`broken`。只找到可执行文件、没有更多证据时是 `unverified`。
- **什么算 ready。** GenUI 后端在模型列表读取成功且不需要登录时才是 `ready`；ACP 握手成功只说明 `unverified`。Pi 与 Feynman 明确返回空模型列表时是 `needs-login`；ACP 后端的空模型列表不足以判断，保持 `unverified`，只有收到需要认证的错误才是 `needs-login`。Feynman 连接成功并读到非空模型列表才是 `ready`。
- **什么会阻止操作。** 只有已知会失败的状态（`Not set up`、`not-installed`、`needs-login`、`outdated`、`broken`）把生成或发送换成 Setup 卡片；`unverified` 与首次 `checking` 不阻止。依赖就绪与会话可用是两件事：Feynman 的发送还要求研究会话已经连上，连接中与连接失败由研究面板自己的状态表达。只有能证明依赖本身有问题的失败（命令缺失、明确要求登录）才改写就绪状态；取消、超时、输出无效只报告这一次失败。
- **探测分轻重。** 启动、窗口重新获得焦点和 `Check again` 只解析可执行文件，不启动进程；命令消失时旧的 `ready` 作废，重新找到后从 `unverified` 开始。首装引导里启动进程的探测只在用户点击时运行（`Load models`、Feynman 已启用且有工作区时的 `Check again` 重新连接）；此外只有本次会话已测试、已发起登录的后端会在焦点探测时重新运行进程级检查。GenUI 只在用户没有明确选择后端时自动选择；旧版设置里已存的后端一律视为用户的选择，因为首次运行的回退与用户选择写入的字段相同，无法区分。
- **可执行文件查找共用一处。** Feynman 与 GenUI 用同一份 Finder 启动场景的目录列表（含 Feynman 原先额外查的 `/usr/bin`、`/bin`）。带路径分隔符的命令也要确认文件存在且可执行。Codex 后端同时查 `codex-acp` 与 `CODEX_PATH`（默认 `codex`），缺任何一个都是 `not-installed`。
- **完整引导只在设置中心。** 遵循 ADR 0015“一个偏好只有一个编辑器”：选后端、模型、provider 等步骤只在插件详情页页首的 Setup 卡片里完成；文档视图与插件面板只显示紧凑卡片，说明当前状态，主操作跳到对应的设置页。已有的阅读视图照常显示。
- **界面位置。** Plugins 列表的每一行（包括未启用的插件）显示状态圆点与一行文字，没有外部依赖的插件不画圆点；列表行不展开 Setup 卡片，点击进入详情页。Setup 卡片出现在插件详情页页首和插件面板里，文案说明缺什么、找过哪里、下一步做什么，只给一个主操作；不出现“打开某某设置”，除非当前确实不在设置里且这句话本身可以点击。
- **异步操作的反馈。** 可点的异步操作按下的同一帧进入进行中状态并禁止重复提交，结束后显示带时间的结果行；结果与上次相同也刷新时间。这条规则以 Portrait 的共用组件实现，写进 `DESIGN.md`。长任务的已用时间与取消暂不做。
- **空结果也是结果。** 比较、刷新、搜索返回空时显示明确的空状态。创建 checkpoint 时内容与最新一份快照相同则不写入，提示已保存过；界面、MCP 的 `create_checkpoint` 与 `markgogo checkpoint` 走同一条创建路径，重复时 MCP 返回已有 checkpoint 与 `created: false`。

## Consequences

- 首装用户不用点击就能在 Plugins 列表里看到每个插件还差什么；装好 CLI 后回到应用，焦点探测即可更新状态，不需要重启。
- 依赖缺失时，Feynman 设置页不再并发启动注定失败的 CLI 子命令。
- GenUI 不再有写死的默认模型；ADR 0018 中“首次运行没有可用 probe 时保持 Antigravity”与“重新聚焦不探测未测试过的后端”两条随 #289 修改。
- 第一版只覆盖 Feynman CLI 与 GenUI 的四个后端。Pandoc 保留现有状态行；`markgogo doctor --json`、`Copy diagnostics`、Windows 的查找目录、checkpoint 列表的差异统计另开 issue。

## 代码层决定

- **`internal/fsutil/fsutil.go`**：Windows 只查 `%APPDATA%\npm`、`%USERPROFILE%\.local\bin`、`%LOCALAPPDATA%\Programs`、`%USERPROFILE%\.volta\bin`、`%USERPROFILE%\.bun\bin`、`%USERPROFILE%\scoop\shims`、`%LOCALAPPDATA%\fnm_multishells` 与 `%NVM_SYMLINK%`，不混入 Unix 目录；无扩展名的命令按 `PATHEXT`（缺省 `.COM;.EXE;.BAT;.CMD`）拼接扩展名查找，不把无扩展名的裸文件当候选，已带扩展名的命令原样查找。平台与进程环境以 `hostLayout` 注入，Windows 规则在 macOS 上可单测。Feynman 裁剪 `PATH` 时在 Windows 上不区分键名大小写（#305）。
- **`internal/fsutil/fsutil.go`**：`ResolveExecutableDetails` 是共用的可执行文件解析器，返回路径与实际搜索目录；`ResolveExecutable` 保留原调用形式并委托给它。显式路径必须是存在且可执行的普通文件；`DefaultUserBinDirs` 补齐 Feynman 原先额外检查的 `/usr/bin` 与 `/bin`。
- **`internal/readiness/readiness.go`**：插件无关的就绪状态值包含七个状态、外部依赖、说明、搜索目录、可执行文件、版本、检查时间与至多一个补救动作。
- **`internal/genui/runner.go`**：`ProbeResult.Readiness` 是 GenUI `AgentStatus` 到共用状态的唯一映射；没有更具体证据的 `unknown` 映射为 `unverified`。
- **`internal/acp/probe.go`**：`CheckReadiness` 只解析路径，不运行 `--version` 或 ACP 握手。Codex 必须同时解析 `codex-acp` 与 `CODEX_PATH`（默认 `codex`）；进程级 `Probe` 的版本与握手判定不变。
- **`internal/agent/feynman/process.go`**：Feynman 的轻检查与原有进程启动路径共用解析结果；轻检查只找到 CLI 时为 `unverified`。查找与传给 Feynman 的 PATH 只含绝对路径目录，沿用原先的做法，避免当前目录里的同名文件被当作 CLI。缺失时的补救文案仍是原来那句，由 #296 按本 ADR 的界面规则改写。
- **`internal/portrait/async.go`**：Portrait 以 `AsyncOperation`、`AsyncButton` 与 `AsyncResult` 分别保存单次操作状态、绘制固定 key 的进行中按钮和绘制带完成时间的结果行。开始操作同步发生在点击回调里，完成回调沿用各窗口已有的主线程 `Update` 路径，不在后台 goroutine 直接改界面。
- **`internal/nativefeynman/async.go`**：Feynman 的操作状态随 `paneState` 按工作区隔离；完成时间由可注入时钟产生，界面测试用可控 host 动作决定何时完成，不等待真实 CLI。重复完成同一文案仍写入新时间并触发 Jump 高亮。
- **`internal/nativefeynman/async.go`**：第一批只接入 Reconnect、Files Refresh、Diagnostics Refresh、Run Doctor、Verify Preview 与 alphaXiv annotation List。其他 Feynman 操作以及 GenUI 保持原路径（Checkpoints 的 Compare 由 #301 接入）；设置操作现有的 `cliBusy` 串行约束不变。
- **`internal/nativefeynman/files.go`**：Files Refresh 与 alphaXiv List 的空集合分别显示 `No research files` / `No annotations` 结果行，并保留列表区域的明确空状态。Reconnect 的结果行独立于连接按钮的显隐，连接成功后仍可读到本次结果。
- **`internal/agent/feynman/process.go`**：未安装提示只说安装指南，不在错误里指向 Feynman 设置；`runCLI` 与 `Connect` 在各自命令工厂之前共用同一个未安装错误，因此 CLI 缺失时不会启动进程。
- **`internal/nativefeynman/readiness.go`**：设置页与研究面板读取面板持有的同一份 Feynman readiness；启动、焦点与 `Check again` 只解析路径，找到后转为 `unverified`；Feynman 已启用且有工作区时，`Check again` 随后重新连接（#297），是否 `ready` 由连接后的模型列表决定。未安装时 compact Setup 卡片代替 composer，草稿只读保留，面板主操作深链到设置。
- **`internal/nativefeynman/settings.go`**：设置首次加载先做轻检查，缺失时跳过其余 CLI 子命令；`internal/nativeui` 的 `SettingsPage.DrawHead` 让合并注册的 General 与其他 Feynman 分区都在工作区空状态之前绘制同一张 Setup 卡片。
- **`internal/nativeui/settings.go`**：插件的 `DrawHead` 在普通浏览时画在当前分区顶部；搜索时同一插件只画一次，放在它第一个命中的分区前，避免一页出现多张 Setup 卡片。
- **`internal/nativefeynman/settings_diagnostics.go`**：CLI 未安装时 Diagnostics 不提供 Run Doctor、Verify Preview、Run Setup in Terminal 与 Refresh，由页首 Setup 卡片的 `Check again` 作为唯一主操作；仍未找到时结果行以失败语义显示原因。
- **`internal/workspace/genui.go`**：`CheckGenUIReadiness` 对没有活动后端或 Custom ACP 空命令返回插件级未设置，不调用 `acp.CheckReadiness`；其他后端共用路径解析轻检查，Codex 的双命令条件不变。
- **`internal/genui/runner.go`**：模型列表结果与生成失败通过同一状态分类入口更新 GenUI 状态；Pi 空列表、ACP 空列表和认证错误按本 ADR 区分，取消、超时、无效输出与普通生成错误不覆盖已有就绪状态。
- **`internal/genui/runner.go`**：`ModelProbeResult` 只在读到非空模型列表时给出 `ready`；列表未读到、读取失败、被取消或超时时，Pi 凭证检查得到的 `ready` 退回 `unverified`，已知的需登录等状态保持不变。
- **`internal/nativegenui/settings_actions.go`**：生成操作在未设置、未安装、需登录、版本过旧或无法运行时换成 `Set up GenUI…`；`unverified` 与未检查不阻止生成。
- **`internal/workspace/settings.go`**：在设置里为当前自动探测出的后端选择模型，也算用户明确选择了这个后端，之后的探测不再改写它。
- **`internal/review/diff.go`**：`Compare` 在 hunks 之外返回“相同”标记，判定为逐字节相等；只有空白、制表符或 CRLF 不同的两份文字仍算不同，沿用审阅差异里这些差异必须可见的约定。
- **`internal/nativereview/checkpoints.go`**：Compare 用 Portrait 的异步按钮与结果行；相同版本显示带该检查点标签与时间的空状态，`Restore shown version` 保持禁用，并在可访问说明与提示里写明原因。
- **`internal/nativereview/checkpoints.go`**：检查点面板通过 `checkpointSource` 小接口调用 `review.CheckpointHost`，主线程回调与完成时间可注入；界面测试因此能同步驱动一次比较，不启动真实文件与 Git。
- **`internal/agent/feynman/session_readiness.go`**：研究会话握手调用 `get_available_models` 时不再丢弃错误；非空模型列表为 `ready`，成功但为空为 `needs-login`（`Run Setup in Terminal`），调用失败或缺少 `models` 字段保持 `unverified`。`SessionReadiness` 只报告本次会话已有的证据，未连接时不改写依赖状态；`RefreshModels` 成功后更新同一份证据。
- **`internal/nativefeynman/readiness.go`**：面板把 `CheckReadiness` 的路径结果与会话模型证据合并成一份 readiness；命令消失时旧的 `ready` 作废。Setup 卡片覆盖 `not-installed`、`needs-login`、`outdated` 与 `broken`（#298 起由 `researchComposerReadiness` 统一判定）；`needs-login` 标题为 `No models available`，唯一主操作是 `Run Setup in Terminal`，其余为 `Check again`。`Check again` 只解析路径；插件已启用且有工作区时随后重连研究会话并重新加载设置，没有工作区或未启用时只更新 readiness。
- **`internal/nativefeynman/extension.go`**：CLI 缺失时不再把工作区记作已连接，重新找到后下一次同步或 `Check again` 会发起连接；重试连接保留同一工作区的草稿与面板状态。窗口焦点只做轻探测，模型刷新沿用已连上的会话，不启动新进程。
- **`internal/nativefeynman/readiness.go`**：需登录时，设置页 Setup 卡片的唯一主操作是 `Run Setup in Terminal`；研究面板的紧凑卡片只深链到 Feynman 设置，不直接启动向导，Diagnostics 也不再提供第二个同名按钮。
- **`internal/agent/feynman/focus.go`**：`RefreshModels` 与握手共用同一个模型列表读取，回复缺少 `models` 字段或调用失败时记为 `unverified`，并保留上一次的模型列表。
- **`internal/nativegenui/setup_guidance.go`**：完整 Setup 卡片只从 GenUI 设置页的 `DrawHead` 绘制，文档视图与面板复用同一状态生成紧凑卡片；已安装后端的预选只改会话内设置，不经过保存路径，只有用户点击后端才成为明确选择。轻检查与模型读取使用互斥的 `AsyncOperation`，绘制卡片不重新读取设置存储或启动进程；只有 `Load models` 启动模型会话，只有 `Generate reading view` 调用现有生成路径。
- **`internal/nativegenui/setup_guidance.go`**：文档视图与面板只在后端已知会失败时显示紧凑卡片，`unverified` 与未检查照常显示生成操作；设置页的分步卡片在同样条件下出现，开始后保留到当前文档有第一个阅读视图，第 5 步才有 `Generate reading view`。卡片同一时刻只有一个主操作：模型列表读到之前是 `Load models`，之后是 `Generate reading view`。自检命令与 Pi 登录命令取自后端定义与用户填写的命令。
- **`internal/nativereview/checkpoints.go`**：保存检查点走 Portrait 的异步按钮与结果行，进行中显示 `Saving…`；结果行在写入时写 `Saved as “<label>”`，复用已有快照时写 `Already saved as “<label>”` 并选中那一行，快照数量不变。
- **`internal/nativereview/scene.go`**：验收场景可以直接带上一次复用保存的结果，截图基线覆盖重复保存状态，按钮与结果行仍由生产绘制代码画出。
- **`internal/nativefeynman/readiness.go`**：`researchComposerReadiness` 统一决定依赖的 Setup 卡片、连接中与连接失败的 composer 表现及提交原因；只有依赖不阻止且会话为 `ready` 才能提交，未就绪按 Enter 只保留草稿并显示原因，恢复后不自动发送。Reconnect 的失败原因同时进入 composer 状态行，异步结果仍保留完成时间。
- **`internal/nativefeynman/chat.go`**：MyGo 不为禁用控件显示悬停提示，所以禁用 Send 的原因写进它的可访问描述，并以可见的状态行显示在输入框上方；按 Enter 的提示只在原因不变时保留，原因变化即清除。Diagnostics 在任何 Setup 卡片状态下都不提供操作按钮。
- **`internal/nativeui/panels.go`**：`Panels.PluginReadiness` 通过 `Slots` 向 Plugins 列表提供只读状态函数；返回 `(Readiness, setUp)`，`setUp=false` 专用于插件级 `Not set up`，不扩张外部依赖的七种状态。外壳只负责状态文案与色调，不重新判断依赖；Git Checkpoints 不注册状态函数。
- **`internal/nativefeynman/readiness.go`**：Plugins 列表的 getter 只返回面板当前 `readiness`，不调用 `refreshReadiness`；详情页、研究面板与列表因此读取同一快照。
- **`internal/nativegenui/settings_actions.go`**：Plugins 列表的 getter 只读取当前后端的 `backendStatus.probe` 并复用 `ProbeResult.Readiness` 映射；无后端或 Custom ACP 空命令返回 `setUp=false`，读取列表不执行轻探测或进程级探测。
- **`internal/nativegenui/setup_guidance.go`**：`Check again` 与 `Load models` 的操作状态按后端分开保存，结果写回发起它的后端，切换后端时调用 `AsyncOperation.Reset` 清空全部结果（DESIGN.md 信息呈现原则第 4 条），因此切换后才完成的异步结果不会落到新后端的卡片上。Codex 的自检同 `acp.CheckReadiness` 一样要求两条命令，列出 `codex-acp --version` 与 `genui.CodexCommand() --version`。
- **`internal/portrait/async.go`**：`AsyncOperation.Reset` 清空进行中标记、结果、失败标记与完成时间，让操作状态可以随所属对象一起作废。
