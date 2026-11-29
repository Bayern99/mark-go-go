# ADR 0005 · 工作区、窗口与文档身份

一个窗口承载多个文件夹工作区，文档标签跨根目录切换，左栏只显示当前工作区。这个分工保留每个根目录的导航范围，同时减少跨文件夹编辑时的窗口切换。

窗口、根目录与文档各有身份，改名或迁移时延续文档会话。关闭文档、当前工作区与窗口分别确认同一范围，全部确认后才关闭该范围。原生菜单跟随活动文档。恢复布局时复用已有窗口，并恢复打开的文档和滚动位置；MyGo 保留未保存内容的恢复副本。

从 [宿主](../../internal/workspace/workspace.go)、[恢复](../../internal/workspace/restore_host.go) 和 [MyGo 受控补丁](../mygo-document-groups.md) 核对流程。

## 代码层决定

- **`internal/workspace/document_decisions.go`**：关闭预检只分类目标文档，不保存、不丢弃、不改变状态；能原地自动保存的文档不进入询问表，只有未命名、只读、冲突、已删除或保存失败的文档需要用户决定。
- **`internal/workspace/document_decisions.go`**：批量关闭先完成所有可能失败的保存，全部成功后才提交关闭；任何失败都保留脏标记，取消或被拒绝的关闭通过 RestoreDirty 恢复编辑状态。
- **`internal/workspace/documenthost.go`**：磁盘基线只在确认干净的状态通知后更新；外部写入后到来的脏通知、失败的 Stat 或缺失文件都不能覆盖已知基线，否则后续保存会静默覆盖他人的修改。
- **`internal/workspace/document_decisions.go`**：移动目标在被占用或已被其他标签页打开时先拒绝；获准替换时先把原目标移到同目录临时兄弟文件，任何一步失败都能恢复双方，成功后临时副本才删除。
- **`internal/workspace/document_decisions.go`**：普通文档原地保存，只有未命名或只读文档使用系统 Save As；保存前重新检查磁盘，关闭和恢复阶段的错误留在 Portrait 窗口内，操作系统结束会话时则让 MyGo 原地写出。
