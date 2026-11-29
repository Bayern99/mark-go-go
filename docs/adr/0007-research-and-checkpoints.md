# ADR 0007 · 工作区研究会话与单文档检查点

> Note: 本 ADR 中关于 `pi-acp`、Pi RPC 中继与 `sandbox-exec` 的决策已由 [ADR 0008](0008-direct-feynman-rpc-and-gui-shell.md) 取代；单文档 Git 检查点与变更审阅原则继续有效。

研究者会在计划、草稿和来源记录之间切换。每个文件夹工作区因此保留同一场 Feynman 会话，插件通过 pi-acp 恢复会话，并使用 Feynman 的模型和认证配置。

研究栏从已运行的 Feynman 读取工作流、Skills 与扩展清单。pi-acp 管理模型、认证、会话和工具流。宿主的 Pi RPC 中继把同一进程中的扩展表单、预填和可见消息送入研究栏，并在纯扩展操作完成后恢复输入。 [旧宿主](https://github.com/Bayern99/mark-go-go/blob/d7ab3257a14960480629b320549ba0c4d3b1b1ec/research_ui.go) · [旧中继](https://github.com/Bayern99/mark-go-go/blob/d7ab3257a14960480629b320549ba0c4d3b1b1ec/scripts/feynman-rpc.mjs) · [现行宿主](../../internal/agent/feynman/research.go) · [现行 RPC](../../internal/agent/feynman/rpc.go)

Feynman 的工具在本机写文件，工具通知可能晚于写入。研究进程在独立目录生成 Markdown，宿主将新文件发布到工作区。修改已有原文时，编辑器提供当前缓冲区副本，用户审阅差异后应用。编辑器在应用时核对文档身份、版本和正文，并通过 Markdown 编辑事务保留撤销能力。

Git 检查点面向正在编辑的一份原文。宿主按仓库内的路径将已保存的文字记录为独立本地引用，让该文件的版本恢复与同仓库的其他暂存工作互不干扰。恢复使用相同的编辑事务。不在 Git 仓库中时，每篇文档最多保留 50 个快照；之后执行 `git init` 仍可读取这些快照。检查点按路径记录，文档改名后从新路径重新开始。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- 审阅差异保留两侧原文，并让成对的删除行和插入行显示制表符、行尾空格、CRLF 与缺失末尾换行；只有空白差异的行必须能被看见。
- 提议被关闭时不直接丢失，而是保留可撤销状态；恢复只在目标文档没有更新的提议排队时进行，Undo 永远不能覆盖更新的工作。
- 提议标签超过可读数量上限后进入选择器，界面不能把所有标签压缩到不可读。
- 验收场景复用真实提议、检查点和差异绘制代码，不为截图复制一套界面逻辑。

### 迁移原文

- **internal/nativereview/diff.go:13**：diffSides are the two texts a diff was computed from. A review shows them so the view can mark whitespace the lines themselves cannot show: a tab, spaces at a line's end, a CRLF against a LF, or a missing last newline.
- **internal/nativereview/diff.go:133**：hunkMarks marks each changed line of a hunk: a delete and the insert that replaces it are compared, so the row can show the whitespace they differ by rather than two identical-looking lines.
- **internal/nativereview/diff.go:236**：pairMarks compares a delete with the insert replacing it. Lines that differ only in whitespace are marked with what tells them apart; lines whose text differs keep only the trailing whitespace marker, which is always visible.
- **internal/nativereview/diff.go:275**：normalizeLine folds the whitespace a monospace row cannot show as a change.
- **internal/nativereview/panels.go:201**：maxProposalTabs is how many tabs still fit a readable label; past it the documents move into a selector instead of squeezing every label.
- **internal/nativereview/panels.go:390**：dismissProposal removes a proposal but keeps enough of it to put it back: the popover shows an Undo toast instead of deleting the work silently.
- **internal/nativereview/scene.go:19**：Scene draws the review surfaces from recorded state, so the acceptance images come from the same proposal, checkpoint and diff code a running window draws rather than a copy of it.
- **internal/review/proposal.go:162**：RestoreProposal restores a previously dismissed proposal only when its target document has no newer proposal queued, so Undo never overwrites newer work.
