# Mark Go Go 术语

| 术语 | 含义 |
|---|---|
| 窗口页面 · Window page | 服务层快照明确给出的 `Home` 或 `Workspace` 身份；不得由活动文档、后台索引或图版状态推断。 |
| 首页 · Home / 工作区空状态 | Home 隐藏工作界面并保留会话，图版仅影响外观；Workspace 空状态保留 Files 与新建入口，不显示摄影封面。 |
| GenUI 视图 · GenUI view | 从原文派生的只读阅读视图；批注属于原文，修改批注不触发「原文已改」。 |
| 外部 Agent · External agent | 经 `markgogo` CLI 或 stdio MCP 读写工作区的终端 Harness，与只生成单篇阅读视图的 GenUI 后端是两件事（设置页显示名 External Agents，深链 ID 仍为 `ai-integration`）。 |
| 外部依赖 · External dependency | 用户自行安装的工具（Feynman、GenUI 后端、Pandoc）；应用不代装也不代管凭证。应用自带的 `markgogo` 不算外部依赖。 |
| 就绪状态 · Readiness | 外部依赖的本机状态；GenUI 未选后端或 Custom ACP 命令为空属于插件自己的「未设置（Not set up）」，不是某个依赖的就绪状态。 |
| 变更提案 · Change proposal | 只有 `propose_edit` / `markgogo propose` 进入审阅队列；`create_document`、`write_genui_view`、`create_checkpoint` 均立即生效。 |
| Space | 十六个五行 Space 之一；未手选的工作区沿用冻结的旧八槽根路径哈希，旧五行名透明解析到对应阳干。 |
| 进门过渡 · Home → Workspace entry | 仅在指针触发的明确 Home → Workspace 同景承接时播放 200ms 退场，目标首帧直接落位可操作；键盘、高对比、减少动态效果或普通状态更新均瞬切。 |
