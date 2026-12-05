# MyGo 受控补丁

应用通过 `go.mod` 的 `replace` 使用仓库内 MyGo。版本及上游提交见 [SOURCE.txt](../third_party/mygo/SOURCE.txt)。上游按一窗一文档管理原生文档。补丁让多个根目录共享窗口，同时让原生菜单命中实际活动文档。产品取舍见 [ADR 0005](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0005-workspace-document-window-model.md)。

| 升级时检查 | 入口 |
|---|---|
| 文档身份、活动槽、关闭事务 | [document_group.go](../third_party/mygo/document_group.go) · [用例](../third_party/mygo/document_group_test.go) |
| 保存目标、文档打开与会话 | [document.go](../third_party/mygo/document.go) · [document_file.go](../third_party/mygo/document_file.go) · [document_flow.go](../third_party/mygo/document_flow.go) |
| 菜单路由和原生校验 | [document_menu.go](../third_party/mygo/document_menu.go) · [menu.go](../third_party/mygo/menu.go) · [Darwin WebKit](../third_party/mygo/internal/darwin/webview.go) · [Darwin window](../third_party/mygo/internal/darwin/window.go) · [Linux menu](../third_party/mygo/internal/linux/menu.go) · [Windows menu](../third_party/mygo/internal/windows/menu.go) · [Windows 菜单来源](../third_party/mygo/internal/windows/menuinput.go) |
| 原生 Content 与 WebKit 的按需初始化 | [Darwin 启动](../third_party/mygo/internal/darwin/app.go) · [窗口创建](../third_party/mygo/internal/darwin/window.go) · [原生界面](../third_party/mygo/ui/) · [Markdown 源码编辑器](../third_party/mygo/ui/editor/) |
| macOS 最近使用标签切换 | [AppKit 窗口的 Ctrl+Tab 转发](../third_party/mygo/internal/darwin/window.go) · [工作区快捷键](../internal/nativeui/shell.go) |
| 可编辑 Markdown Preview、精确换行、选区、回车续写与共用撤销 | [编辑端](../internal/nativeeditor/) · [原生缓冲](../third_party/mygo/ui/editor/buffer.go) · [Markdown 续写](../third_party/mygo/ui/editor/markdown.go) |

## 文档控制器胶水（v0.11.1）

升级到 MyGo v0.11.1 后，本地文档组与路径占锁补丁对齐了四项上游变更：

- **写盘与路径租约（#2315 / #2313）**：[document_file.go](../third_party/mygo/document_file.go) 的 `writeHoldingIO` 返回 `(wrote, moved, err)` 并接收显式 `claimed bool`（即使 `ReservePath == nil` 或原地保存返回 `release == nil` 也不重复 `claimPath`）；[document_flow.go](../third_party/mygo/document_flow.go) 的 `askPath` 与 `moveTo`（未命名与已保存两分支）统一先 `claimPath` 再 `confirmReplace`，取消或失败立即释放租约，`saveInteractive` 与 `rename("")` 复用 `askPath` 返回的 `release` 不再二次占锁。
- **取消退出恢复与关闭状态（#2320）**：[document.go](../third_party/mygo/document.go) 的 `docBase.closing` 改为受 `b.mu` 保护，在 [document_group.go](../third_party/mygo/document_group.go) 的 `closeDocument` 入口置 `true`（`confirmClose` 失败清回 `false`）；`documentsQuitCanceled` 在加 `b.mu` 之前读取 `b.isGroupClosing()` 以避免锁序反转，锁内仅在 `b.discarded && !b.closing && !b.closed && !groupClosing` 时复活恢复副本。
- **改名后恢复路径同步（#2316）**：[session.go](../internal/workspace/session.go) 的 `planSessionRestore` 按 `ID` 复用恢复文档时以非空 `doc.Path` 同步 `pt.Path`，避免同工作区改名崩溃恢复后误报旧路径缺失。
- **高亮器解包（#1939）**：[markdown.go](../third_party/mygo/ui/editor/markdown.go) 的 `markdownFenced` 通过 `Unwrap() Highlighter` 解包自定义高亮器以复用缓存行状态，避免长文档回车全量重扫。

## 打开文档与设置页（#230）

[MyGo 文档控制器](../third_party/mygo/document.go) 在新建、打开或重开文档成功后调用 `DocumentOpened`。Settings 监听工作区的 [DocumentPresented](../internal/workspace/workspace.go)，在目标文档就绪后立即让位。决定对话框临时聚焦文档仍走 `DocumentFocused`。 [原生 Finder 回归](../scripts/native-automation-smoke.sh)

## 原生菜单激活来源（#237）

[MyGo 菜单回调](../third_party/mygo/menu.go) 在处理菜单动作时通过 `MenuActivationByKeyboard()` 暴露键盘来源，供应用在回调内读取并带到稍后绘制的确认框或 Alert。Quit 菜单角色也在派发时记录来源，并经 `QuitEvent.Keyboard` 传到会话保存；macOS 应用菜单的 Quit 经过 MyGo 菜单回调。此时界面的焦点状态不足以判断来源。后端分别使用 [macOS AppKit 当前事件](../third_party/mygo/internal/darwin/menu.go)、[Linux GTK 当前事件](../third_party/mygo/internal/linux/menu.go) 和 [Windows 加速键路径](../third_party/mygo/internal/windows/menu.go) 区分来源。macOS arm64 用隔离的原生应用和注入的 AppKit 键盘事件验证了 `⌘,` 重开 Feynman 设置详情以及 `⌘W` 打开未保存确认框时，首帧不入场过渡，指针关闭文档时仍有入场。MyGo 模块的 `go test ./...` 在 macOS 通过。Linux amd64 与 Windows amd64 只做了交叉编译。

Windows 曾只识别加速键：使用 Alt 或 F10 打开菜单，再用方向键选择并按 Enter 激活菜单项时，仍按指针触发处理（[#247](https://github.com/Bayern99/mark-go-go/issues/247)）。现在 [Windows 菜单会话来源](../third_party/mygo/internal/windows/menuinput.go) 由 `WM_MENUSELECT` 记录：带 `MF_MOUSESELECT` 的选中记为指针，不带该标志的选中与打开菜单的 `SC_KEYMENU`（Alt、F10、Alt+字母）记为键盘；`WM_ENTERMENULOOP` 与 `WM_EXITMENULOOP` 计会话深度，菜单栏下拉与其中子菜单共用一个会话，会话中的最后一次选中决定来源。命令在循环结束后才到（`WM_COMMAND` 或 `TrackPopupMenuEx` 的返回），所以刚关闭会话的来源留给它激活的命令，下一次会话从指针重新开始，不沿用上次状态。`WM_COMMAND` 与 `popupMenuBar` 读取该来源；加速键、上下文菜单与托盘菜单保持原样。用例 [menuinput_test.go](../third_party/mygo/internal/windows/menuinput_test.go) 随 `scripts/verify.sh windows` 在 `windows-latest` 运行，本机只做交叉编译。Windows 实机的 Alt/F10、加速键与混合输入验收见 PR 交给 Devin 的 Windows 环境项。

升级前对照 `SOURCE.txt` 指定的上游提交核对补丁，跑文档组用例与三平台编译，再做 [macOS 原生 smoke](../scripts/native-automation-smoke.sh)。
