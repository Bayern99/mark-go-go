# ADR 0007 · 工作区研究会话与单文档检查点

> Note: 本 ADR 中关于 `pi-acp`、Pi RPC 中继与 `sandbox-exec` 的决策已由 [ADR 0008](0008-direct-feynman-rpc-and-gui-shell.md) 取代；单文档 Git 检查点与变更审阅原则继续有效。

研究者会在计划、草稿和来源记录之间切换。每个文件夹工作区因此保留同一场 Feynman 会话，插件通过 pi-acp 恢复会话，并使用 Feynman 的模型和认证配置。

研究栏从已运行的 Feynman 读取工作流、Skills 与扩展清单。pi-acp 管理模型、认证、会话和工具流。宿主的 Pi RPC 中继把同一进程中的扩展表单、预填和可见消息送入研究栏，并在纯扩展操作完成后恢复输入。 [旧宿主](https://github.com/Bayern99/mark-go-go/blob/d7ab3257a14960480629b320549ba0c4d3b1b1ec/research_ui.go) · [旧中继](https://github.com/Bayern99/mark-go-go/blob/d7ab3257a14960480629b320549ba0c4d3b1b1ec/scripts/feynman-rpc.mjs) · [现行宿主](../../internal/agent/feynman/research.go) · [现行 RPC](../../internal/agent/feynman/rpc.go)

Feynman 的工具在本机写文件，工具通知可能晚于写入。研究进程在独立目录生成 Markdown，宿主将新文件发布到工作区。修改已有原文时，编辑器提供当前缓冲区副本，用户审阅差异后应用。编辑器在应用时核对文档身份、版本和正文，并通过 Markdown 编辑事务保留撤销能力。

Git 检查点面向正在编辑的一份原文。宿主按仓库内的路径将已保存的文字记录为独立本地引用，让该文件的版本恢复与同仓库的其他暂存工作互不干扰。恢复使用相同的编辑事务。不在 Git 仓库中时，每篇文档最多保留 50 个快照；之后执行 `git init` 仍可读取这些快照。检查点按路径记录，文档改名后从新路径重新开始。

## 代码层决定

- **`internal/nativereview/diff.go`**：审阅差异保留两侧原文，并让成对的删除行和插入行显示制表符、行尾空格、CRLF 与缺失末尾换行；只有空白差异的行必须能被看见。
- **`internal/review/proposal.go`**：提议被关闭时不直接丢失，而是保留可撤销状态；恢复只在目标文档没有更新的提议排队时进行，Undo 永远不能覆盖更新的工作。
- **`internal/nativereview/panels.go`**：提议标签超过可读数量上限后进入选择器，界面不能把所有标签压缩到不可读。
- **`internal/nativereview/scene.go`**：验收场景复用真实提议、检查点和差异绘制代码，不为截图复制一套界面逻辑。
- **`internal/nativereview/diff.go`**：diff 的文本切分保留每一行的行尾 terminator，最后一行没有换行时 terminator 为空；只有这样，CRLF、LF 与缺失末尾换行才能在审阅中区分。
- **`internal/nativereview/panels.go`**：被关闭的提议保留 hunks 与已作决定，Undo 以原 proposal ID 重新提交并回放决定；超时后的 toast 不再能恢复提议。
- **`internal/nativereview/panels.go`**：提议标签以 proposal ID 为 key，而不是以文件名或显示标签为 key；同名文档用所在文件夹消歧，因此 ID 记录不一致或 basename 相同也不会合并两个提议。
- **`internal/review/checkpoints.go`**：创建检查点与去重在同一把进程内锁里完成：先与这份原文最新一份快照逐字节比较（与 `Compare` 判定“相同”的口径一致），相同则返回那一份并标记未写入，不新建引用或本地快照，因此重复内容不占每篇 50 份的配额；比较与写入不能分开，否则两个并发调用都会写入。返回结构与存储格式无关，快照格式与配额不变。
- **`internal/mcp/toolcalls.go`**：`create_checkpoint` 的 `created` 取创建路径的真实结果，复用时为 `false`、`checkpointsCount` 不变；`markgogo checkpoint` 只是转调，原样输出同一个结果，因此重复保存时命令行也报告复用。
- **`internal/review/checkpoints.go`**：正文与最新快照逐字节相同时复用那一份，即使这次填了不同的标签也不改名、不另存；界面提示 `Already saved as “<原标签>” · <原时间>`，让用户看到沿用的是哪一份。
- **`internal/review/checkpoints.go`**：`Checkpoint`（`index.json`）与 `checkpointPayload` 新增可选 `contentHash`（正文的 SHA-256 十六进制），格式仍是 `markgogo-checkpoint-v1`。已写下的旧快照没有哈希时不迁移、不回填，读取与恢复照旧，只是不能靠哈希判定“与当前正文相同”。
- **`internal/review/checkpoints.go`**：`DiffStats` 把当前正文与每份快照做 `Compare`，汇总成 `+n −m`；快照记录的哈希与当前正文相同就直接判定相同，不读正文。
- **`internal/nativereview/checkpoints.go`**：列表行右侧先写与当前正文的差异（`+n −m`，相同时 `Same as current`）再写唯一一个时间；`Git ref` 与 `Local snapshot` 只留在无障碍名称里，内容哈希不出现在界面。打开列表时按哈希即时标出相同项，其余行在后台异步统计，正文变化后按新正文重算。
