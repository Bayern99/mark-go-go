# ADR 0005 · 工作区、窗口与文档身份

一个窗口承载多个文件夹工作区，文档标签跨根目录切换，左栏只显示当前工作区。这个分工保留每个根目录的导航范围，同时减少跨文件夹编辑时的窗口切换。

窗口、根目录与文档各有身份，改名或迁移时延续文档会话。关闭文档、当前工作区与窗口分别确认同一范围，全部确认后才关闭该范围。原生菜单跟随活动文档。恢复布局时复用已有窗口，并恢复打开的文档和滚动位置；MyGo 保留未保存内容的恢复副本。

从 [宿主](../../internal/workspace/workspace.go)、[恢复](../../internal/workspace/restore_host.go) 和 [MyGo 受控补丁](../mygo-document-groups.md) 核对流程。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- 关闭预检只分类目标文档，不保存、不丢弃、不改变状态；能原地自动保存的文档不进入询问表，只有未命名、只读、冲突、已删除或保存失败的文档需要用户决定。
- 批量关闭先完成所有可能失败的保存，全部成功后才提交关闭；任何失败都保留脏标记，取消或被拒绝的关闭通过 RestoreDirty 恢复编辑状态。
- 磁盘基线只在确认干净的状态通知后更新；外部写入后到来的脏通知、失败的 Stat 或缺失文件都不能覆盖已知基线，否则后续保存会静默覆盖他人的修改。
- 移动目标在被占用或已被其他标签页打开时先拒绝；获准替换时先把原目标移到同目录临时兄弟文件，任何一步失败都能恢复双方，成功后临时副本才删除。
- 普通文档原地保存，只有未命名或只读文档使用系统 Save As；保存前重新检查磁盘，关闭和恢复阶段的错误留在 Portrait 窗口内，操作系统结束会话时则让 MyGo 原地写出。

### 迁移原文

- **internal/workspace/document_decisions.go:30**：ClosePlan is what a close preflight found. Documents in Silent save themselves in place, so the sheet never asks about a change autosave has already written. Documents in Prompt cannot decide alone and need the user's Save / Don't Save / Cancel choice.
- **internal/workspace/document_decisions.go:54**：SelectClose answers a plan with keep[i] telling, for each document of plan.Prompt in order, whether it should be saved. save is false for Don't Save, which discards every asked document.
- **internal/workspace/document_decisions.go:77**：SetAutosave records how the app's documents save, so a close asks only about the documents that cannot save themselves.
- **internal/workspace/document_decisions.go:92**：CloseTargetIDs returns every document that closing kind targets, taken from the workspace service rather than a window's editor cache: a tab the window never activated still closes, so it must still be preflighted. workspaceID names the root for a root close and the document for a single document close.
- **internal/workspace/document_decisions.go:122**：windowTabsLocked returns the tabs of every workspace the window hosts, in the order the session keeps them.
- **internal/workspace/document_decisions.go:158**：ClosePreflight classifies every edited document among ids. It never saves, discards or changes document state.
- **internal/workspace/document_decisions.go:190**：autosavesInPlace reports whether a document writes its own changes before a close: only then can the sheet pass over it, because MyGo's autosave timer has already put the draft on disk or will before the tab closes. closeInfo is a document's state with what its file says, for a session whose document has not been opened yet.
- **internal/workspace/document_decisions.go:229**：fileState reads the read-only and deleted state from the session's file, including live documents whose file disappeared before the watcher fired.
- **internal/workspace/document_decisions.go:269**：failedInfo describes a document whose save failed, with the reason and the conflict or read-only flag so the window promotes it to the matching sheet.
- **internal/workspace/document_decisions.go:288**：CommitClose marks the discarded documents clean. Call it only after every save of ResolveClose succeeded: until then the close may still abort, and a clean flag on an unwritten document would lose the next close's prompt.
- **internal/workspace/document_decisions.go:310**：RestoreDirty re-marks open documents as edited if the close that followed CommitClose was canceled or refused, so an unwritten draft never stays clean.
- **internal/workspace/document_decisions.go:354**：SaveForClose saves an ordinary document in place and uses the OS Save As panel only for an untitled or read-only document. It rechecks the disk first so closing a document another app changed never overwrites it silently; the caller shows the Portrait decision for the sentinel's id.
- **internal/workspace/document_decisions.go:434**：MoveToFolder performs a chosen move. A displaced destination is renamed to a temporary sibling first, so a move that fails in any way, a reservation, a permission, a cross-device copy, puts both files back instead of destroying the destination.
- **internal/workspace/document_decisions.go:508**：displaceFile renames path to an empty temporary sibling in the same folder and returns that sibling, so the caller can restore it or drop it once the replacement commits.
- **internal/workspace/document_decisions.go:555**：ChooseFolder is the OS-only escape hatch for a destination outside the workspace's Portrait folder list.
- **internal/workspace/document_decisions.go:573**：OpenFiles uses the OS picker but routes all subsequent errors to the caller instead of MyGo's document-error NSAlert. It also works with zero windows.
- **internal/workspace/document_decisions_test.go:96**：TestClosePreflightClassifiesRealDocumentStates names every condition a close must distinguish, with a real file behind each one.
- **internal/workspace/document_decisions_test.go:210**：TestFailedSaveKeepsEveryDocumentDirty checks the ordering a batch close must keep: no document loses its dirty flag before every save has succeeded.
- **internal/workspace/document_decisions_test.go:228**：The window never commits a close whose saves failed.
- **internal/workspace/document_decisions_test.go:259**：TestMoveRefusesATakenDestinationBeforeTouchingIt covers the entry guard: a replacement needs the user's confirmation, and asking for it must not have changed either file.
- **internal/workspace/document_decisions_test.go:280**：TestMoveRefusesADestinationAnotherTabHas checks the reservation before any rename, so an open destination is never lost.
- **internal/workspace/document_decisions_test.go:347**：The success path drops the displaced copy instead of restoring it.
- **internal/workspace/document_decisions_test.go:384**：TestMoveTargetOfAnUntitledDocumentIsChecked covers the destination MyGo computes for a document that has no file yet: the picker must be able to ask before that write replaces something.
- **internal/workspace/documentdisk_test.go:11**：A session's disk tracking is what tells Save and Close whether the file changed under unsaved edits, and it must not mistake the document's own autosave for another app's write. A session cannot hold a real *mygo.Document in a unit test, mygo creates its window on the app's main thread, which a go test process does not run, so these tests drive the session's own tracking the way mygo's writes and state notifications reach it, on real files.
- **internal/workspace/documentdisk_test.go:36**：Another app writes B, and the user types in Mark Go Go before MyGo's watcher catches up: the first keystroke delivers Edited=true with Conflict=false. syncDisk must NEVER adopt B as this session's baseline, or a subsequent Save would silently overwrite B.
- **internal/workspace/documentdisk_test.go:71**：Another app writes the file, then even if a dirty notification fires before the watcher catches up, changedOnDisk must still flag conflict.
- **internal/workspace/documentdisk_test.go:88**：Even a clean notification or direct recordDisk call on a missing file must not erase the known baseline, so Save/Close still detect deletion.
- **internal/workspace/documenthost.go:197**：Never overwrite an established baseline with unknown on a failed Stat (for example, an external delete before the watcher catches up); changedOnDisk must continue reporting the missing file.
- **internal/workspace/documenthost.go:211**：syncDisk updates a session's disk baseline ONLY on confirmed clean state notifications (no unsaved edits, no conflict, no deletion). Dirty edit notifications can arrive after another app writes the file and before MyGo's watcher raises Conflict, so adopting disk state while Edited is true would risk silently overwriting the foreign edit on Save.
- **internal/workspace/generate.go:296**：Pi speaks its own RPC mode, so it runs on the same orchestrator with its own runner instead of an ACP session.
- **internal/workspace/generate.go:309**：settingsSelection records what the agent confirmed, so the next run uses the values that took effect rather than the ones asked for.
- **internal/workspace/restore_host.go:234**：A window exists, so the Portrait shell owns its alerts: keep the failure in-window rather than raising a native one above it.
- **internal/workspace/restore_host.go:253**：The OS ends the session: the quit cannot be canceled, the process may exit as soon as this returns, and no sheet or alert could still be answered. Keep the session and let MyGo write each document in place on its way out.
- **internal/workspace/settings.go:24**：Provider is the provider the saved model belongs to. Pi names a provider in its credential check, its model write and its Terminal login, so the app records it beside the model instead of guessing from the model id.
- **internal/workspace/settings.go:45**：ExternalIPC opens the local socket external agents and the markgogo CLI use. It is off until the user turns it on.
- **internal/workspace/settings.go:345**：SetSelection records the model and effort an agent confirmed. Empty values are left as they are, so an agent that applies only the model does not erase the effort the user chose.
