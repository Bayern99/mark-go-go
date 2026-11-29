# ADR 0005 · 工作区、窗口与文档身份

一个窗口承载多个文件夹工作区，文档标签跨根目录切换，左栏只显示当前工作区。这个分工保留每个根目录的导航范围，同时减少跨文件夹编辑时的窗口切换。

窗口、根目录与文档各有身份，改名或迁移时延续文档会话。关闭文档、当前工作区与窗口分别确认同一范围，全部确认后才关闭该范围。原生菜单跟随活动文档。恢复布局时复用已有窗口，并恢复打开的文档和滚动位置；MyGo 保留未保存内容的恢复副本。

从 [宿主](../../internal/workspace/workspace.go)、[恢复](../../internal/workspace/restore_host.go) 和 [MyGo 受控补丁](../mygo-document-groups.md) 核对流程。

## 代码层决定

- **`internal/workspace/document_decisions.go`**：关闭预检只分类目标文档，不保存、不丢弃、不改变状态；能原地自动保存的文档不进入询问表，只有未命名、只读、冲突、已删除或保存失败的文档需要用户决定。
- **`internal/workspace/document_decisions.go`**：批量关闭先完成所有可能失败的保存，全部成功后才提交关闭；任何失败都保留脏标记，取消或被拒绝的关闭通过 RestoreDirty 恢复编辑状态。
- **`internal/workspace/documenthost.go`**：磁盘基线只在确认干净的状态通知后更新；另一个应用写入后，即使用户在 MyGo watcher 追上之前继续输入，syncDisk 也不能把他人写入收养为本会话基线。外部写入后的脏通知仍报告冲突，失败的 Stat 或缺失文件也不能覆盖已知基线，Save 与 Close 因而仍能发现删除和外部修改。
- **`internal/workspace/document_decisions.go`**：移动目标在被占用或已被其他标签页打开时先拒绝；获准替换时先把原目标移到同目录临时兄弟文件，任何一步失败都能恢复双方，成功后临时副本才删除。
- **`internal/workspace/document_decisions.go`**：普通文档原地保存，只有未命名或只读文档使用系统 Save As；保存前重新检查磁盘，关闭和恢复阶段的错误留在 Portrait 窗口内，操作系统结束会话时则让 MyGo 原地写出。
- **`internal/workspace/document_decisions.go`**：移动目标命名保持文档身份：已保存文档沿用文件名，未命名文档使用 MyGo 为 Markdown 文档补上的扩展名，预检和替换确认都按这个目标判断。
- **`internal/workspace/settings.go`**：后端 `Args` 必须区分显式空列表与未设置：空列表表示删除默认参数，`nil` 表示继续使用注册表默认参数，因此该字段不能使用 `omitempty`。
- **`internal/workspace/document_decisions.go`**：移动失败恢复目的地时，若跨设备复制留下了部分目标文件而 source 仍完整，必须先清掉部分副本，原始目的地才能恢复。
- **`internal/workspace/documenthost.go`**：冲突与权限路径使用 `SaveAnyway` 而不是 `Save`：`Save` 会打开 MyGo 自己的 alert，而这里已经决定由哪张 Portrait sheet 回答。
- **`internal/workspace/settings.go`**：未选择后端时默认 Antigravity，因为 settings.json v1 的 `agy` 就是这个后端；v1 顶层 agent 字段也原样迁入 Antigravity。
- **`internal/workspace/settings.go`**：`setModels` 中 `nil` 表示本次没有声明新模型并保留旧列表，只有明确列表才覆盖记录。
- **`internal/nativeui/dialog_contract_test.go`**：Save、Close、Rename 与 Move 的决策归 Portrait surface；`documenthost.go` 是 conflict-checked Save 的唯一审计边界。move 只能置换被占用目标而不能先删除它；包括 quit failure alert 在内的每个请求都必须等待已打开的 sheet。
- **`internal/workspace/document_decisions.go`**：未命名文档以 MyGo 为该文档 kind 追加的第一个扩展名保存。
- **`internal/workspace/document_decisions.go`**：`ResolveClose` 只执行关闭前可能失败的保存并报告仍需决定的文档；它自己不丢弃任何内容，取消 Save As 或保存失败时每个文档仍保持 edited。
- **`internal/workspace/index.go`**：move picker 列出活动 workspace 的每个 folder，包括 sidebar 已折叠的 folder 与尚不含 Markdown 的 folder，不能只取可见 navigation entries。
- **`internal/workspace/settings.go`**：`writeLocked` 持久化已提交设置，并返回锁释放后才应调用的 listener。
- **`main.go`**：Open Recent 菜单以 Clear Recent 结尾，与 AppKit recent-documents menu 的形式一致。
