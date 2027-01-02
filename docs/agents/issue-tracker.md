# Issue 跟踪

- 仓库 Issues 统一用 `gh` 操作 `Bayern99/mark-go-go`：创建用 `gh issue create --repo Bayern99/mark-go-go --title ... --body ...`，读取用 `gh issue view <n> --repo Bayern99/mark-go-go --comments`，列表用 `gh issue list --repo Bayern99/mark-go-go --state open --label <label>`。
- 分诊状态与标签流转见 [triage-labels.md](triage-labels.md)；认领或进入实现前确认标签与验收标准。
- 子 issue（子任务）：在正文首行或标题注明 `Part of #<parent>`，并在父 issue 正文维护任务列表汇总子 issue 编号。
- 阻塞依赖：使用 GitHub 原生 `blocked_by` 依赖关系（可用 `gh api` 读写 issue dependencies），不要只在评论里口头说明先后关系。
- PRs as a request surface: no — 外部 PR 不作为新需求或缺陷的请求入口；需求、缺陷和验收项一律先登记为 Issue，PR 只负责关联并关闭对应 Issue。
