# ADR 0013 · Arc 实验：布景、纸页与命令栏

Status: experimental (branch `t3/arc-inspired-editor-redesign`; amends ADR 0004, ADR 0010 and ADR 0012 only on this branch, pending evaluation)

> 布景、固定的蓝色强调色与"只有浅色外观"已由 [ADR 0014](0014-wuxing-spaces-per-space-accent-and-dark-mode.md) 改为八个五行 Space、每个 Space 自有的强调色与完整的深色外观；进一步扩充为五行十六境与门槛摄影图版边界见 [ADR 0021](0021-wuxing-16-spaces-and-threshold-plates.md)。

把 Mark Go Go 当作 Arc 浏览器设计团队从头设计的原生 Markdown 编辑器，重做窗口构成、导航、材质和字体，用来直接体验和评估。产品原则不变：Markdown 是主要产物，本地优先，一切皆插件，MyGo 原生界面，简单、快、读写体验好，已有功能全部保留。[internal/portrait](../../internal/portrait/) 仍是设计变量的唯一来源，[ADR 0012](0012-portrait-2-coss-reference-and-contracts.md) 的五类契约照旧生效，只是锁定的取值换了。界面说明见 [DESIGN.md](../../DESIGN.md)。

## 参考来源

来源标记 `arc@adr-0013` 指 2026 年 11 月 23 日读取的三份参考，只吸收设计语言与模式，不拷贝源码：

- [open-design 的 Arc 设计系统](https://github.com/nexu-io/open-design/blob/main/design-systems/arc/DESIGN.md)：磨砂面加一条主题渐变、侧栏优先、8 与 12 至 16 的圆角、少用边线、命令栏输入框。
- [shadcn.io 的 Arc 设计系统](https://www.shadcn.io/design/arc)：品牌蓝 `#3139fb`，以及"电压只出现一次"的克制用法。
- [Blake Crosley 的 Arc 设计解析](https://blakecrosley.com/guides/design/arc)：侧栏取代标签栏、Spaces、命令栏、界面重量与任务相称。

## 决定

| 方面 | 原 Portrait | 本实验 |
|---|---|---|
| 窗口 | 白色窗口，左右是玻璃面板 | 带颜色的布景上浮着一张白色纸页；侧栏直接在布景上 |
| 文档标签 | 顶部一行，放不下时进溢出菜单 | 侧栏里的竖排标签 |
| 文档界面 | 标签行、工具行、状态行共 104 点 | 纸页顶部一行 40 点 |
| 查找与命令 | 溢出菜单里的标签搜索；功能分散在各处按钮 | 命令栏 `⌘K` / `⌘T` 搜索原文、文件、标题和命令 |
| 工作区 | 一个名字和一个菜单 | 每个工作区一种布景，底部色点切换 |
| 研究面板 | 右侧玻璃面板 | 并排的第二张纸；窄窗仍是玻璃抽屉 |
| 标题栏 | 系统标题栏 | macOS 隐藏标题栏，红绿灯落在侧栏顶行 |
| 材质 | 渐变凸起面、多层内外阴影、带高光的玻璃 | 平面、发丝线、单层柔和投影；玻璃只用于浮层 |
| 字体 | IBM Plex Sans，标题 Barlow Semi Condensed ×1.05 | Inter，标题 Inter Display，字间距随字号收紧 |
| 强调色 | Teal `#2f6f62`，同时表示成功 | 蓝 `#3139fb`；成功是独立的绿 `#197a49`，Info 并入强调色 |
| 圆角 | 4、6、8、12、14，轨道 9 / 分段 7 | 4、6、8、12、16，轨道 10 / 分段 8 |

契约随之更新：C1 增加来源 `arc@adr-0013` 并登记 `Spaces`；C2 锁定新的颜色、材质、玻璃、圆角与布景取值；C3 增加 `Success` 色调，并检查每种布景两端上 Ink ≥ 7、Ink2 ≥ 4.5、选中行上 Ink3 ≥ 4.5；C4 的圆角集合换成新阶梯；C5 改为 `Info == Accent`、`Success` 与 `Accent` 色相差 ≥ 60°、纸页圆角等于 `Radii.L`、侧栏行高等于 `Sizes.Large`、同一根路径总得到同一种彩色布景。原生包的字面量 allowlist 因外壳改用设计变量而下调。

## 从第一性原理保留或拒绝的部分

- 墨色不换成 Arc 的灰度：`#8c8c93` 在白底上只有 3.3，达不到正文对比度。
- 强调色不随布景变化：正文链接、焦点环和主按钮必须在每种布景上都通过 C3，一种经过验算的蓝比六套配色稳妥。
- 布景上不用 Ink3：它在六种布景上只有 3.5 至 4.7。
- 控件高度不放大到 Arc 的尺寸：编辑器的信息密度比浏览器侧栏高。
- 不做悬停滑出侧栏、双原文分屏和标签自动归档：它们改变文档模型或需要框架没有的指针追踪，超出一次视觉与交互实验的范围。
- 右键菜单与应用菜单继续用 macOS 原生菜单。

**Considered Options**
- 只换颜色和圆角，保留顶部标签：成本低，但 Arc 的核心是把导航移到侧面并让内容成为唯一实体，换皮体验不到这一点。
- 让强调色跟随布景：更像 Arc，但 Portrait 的色调、材质和契约都在包初始化时定值，改成按窗口取值要重写全部控件，并让对比度检查乘以布景数量。
- 用系统字体代替打包的 Inter：最贴近 macOS，但 Linux 与 Windows 上字形和度量不同，测试也不再确定。
- 把命令栏做成独立窗口或原生菜单项：`ui.DialogBase` 加玻璃材质已能做到浮层、键盘导航和焦点归还，不需要新窗口。

## 代码层决定

- **internal/nativeui/appearance_gallery_test.go:137**：迁移的代码层决策：SpaceCard is a button. AccessSelected is the pressed // state, which the accessibility tree reports as Checked.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_contract_test.go:42**：迁移的代码层决策：documenthost.go is the one audited boundary for conflict-checked Save; // its Save method returns Portrait-decision sentinels before native prompts.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_contract_test.go:48**：迁移的代码层决策：A move must displace a taken destination, never delete it up front.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_contract_test.go:63**：迁移的代码层决策：A quit failure alert arrives while the sheet is up: it waits instead of // replacing the sheet and stranding the closing flags.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_dark_test.go:32**：迁移的代码层决策：rgba is a Portrait token as an 8-bit color.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_dark_test.go:95**：迁移的代码层决策：The value's stem is preselected, so the field must show the selection // tint somewhere inside it.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_dark_test.go:188**：迁移的代码层决策：TestDarkMovePickerTextIsReadable draws the production move picker in a dark // Space: its title, its explanation and the folders it offers must all stay // readable on the sheet it now paints with.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialog_dark_test.go:222**：迁移的代码层决策：TestDialogsPaintTheSharedSheetMaterial draws every modal dialog in a dark // Space and checks the sheet behind its text: paper, as Confirm, Decision and // Prompt paint, rather than the lighter pop surface a dialog used to keep.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:36**：迁移的代码层决策：setClosing protects documents whose edits must not reach the model while a // close is being resolved, and releases them once it is over.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:51**：迁移的代码层决策：cancelDialog closes the dialog that is up. Only the close dialog owns // closing flags, so a rename or move prompt never strands another dialog's // documents: those flags outlive every replacement and are released by the // close flow itself.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:66**：迁移的代码层决策：showDialog replaces the dialog that is up. A close decision owns its // documents until it resolves, so a later alert waits its turn instead of // replacing the sheet and stranding the flags; every other request waits too, // as a sheet blocks its window's commands.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:120**：迁移的代码层决策：requestClose preflights every document the close targets. Documents that // autosave in place are written first and never asked about; only untitled, // read-only, conflicted, deleted or failed documents reach the sheet.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:155**：迁移的代码层决策：closeTargets resolves the documents a close covers from the workspace // service, so a restored tab the window never activated is still asked about.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:186**：迁移的代码层决策：resolveClose answers the sheet. Every fallible save runs before anything is // discarded, and the close itself only runs once all of them succeeded. The // sheet stays up, showing progress, so the documents it protects cannot take // an edit the close would then drop.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:238**：迁移的代码层决策：promoteClose sends a document whose save failed back to a Portrait sheet // instead of a raw error string.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:340**：迁移的代码层决策：actionDialog runs an action and routes its failure to the sheet that can // resolve it: a conflict or read-only document gets its Portrait decision, // and anything else an in-window alert instead of a native dialog.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:371**：迁移的代码层决策：saveConflict is the inline conflict alert's Save Anyway: the user chose to // keep their version, so it writes without asking again.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:429**：迁移的代码层决策：chooseMove commits a chosen destination. A taken name asks first and is // only replaced once the user agrees.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:459**：迁移的代码层决策：ShowAlert presents errors in the Calm Portrait window rather than NSAlert.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/dialogs.go:507**：迁移的代码层决策：The saves are running. Escape cannot dismiss this one: the // documents stay protected until the close resolves.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/document.go:182**：迁移的代码层决策：welcomePlate resolves the five stage gates and returns only a decoded, // cached image. Misses load off the UI thread and invalidate this window when // the current generation finishes; loading, missing and damaged assets all // leave the ordinary paper welcome in place.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/document.go:223**：迁移的代码层决策：All process slots are currently pinned by other welcome windows. // Stay on plain paper without latching a permanent failure; onSlotFree // invalidates this window as soon as capacity returns.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/panels.go:104**：迁移的代码层决策：fallbackMode keeps GenUI out of reach while its plugin is off: a saved or // restored GenUI mode reads as Preview instead.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/portrait.go:16**：迁移的代码层决策：The research header shares the document page bar's 40pt row. One // hairline of inset replaces the drawer's 8pt padding, keeping both // headers on the same baseline instead of seven points apart.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/portrait.go:33**：迁移的代码层决策：scrollEdgeMask fades a scrolling list at the edge its content goes under. // The top fades only once the list has scrolled past its first row, and the // bottom only while rows wait to be scrolled into view, so the first and the // last row are whole at rest. ScrollState reports how far the container // scrolled and how far it can, as the last frame laid it out; the frame after // a resize or a first fill therefore shows the list without a fade.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/preferences_test.go:36**：迁移的代码层决策：Retrying the same value must not take the unchanged-value fast path.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/scene.go:12**：迁移的代码层决策：SceneWindow builds a Window around recorded workspace state, for the scene // exports and the contract tests that must draw the interface a real window // draws. It has no host and no native window: every dialog it shows comes from // the same drawDialog a running window uses.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/scene.go:79**：迁移的代码层决策：DrawDialog renders the open dialog inside the Space's theme, so its fields, // titles and Backdrop take the tokens the shell paints with rather than the // system appearance's.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/settings.go:375**：迁移的代码层决策：A page's link is drawn above its rows, but a keyword can // match the page's own name while none of its settings do. // The link is therefore filled in only once the page drew a // row, so a search never leaves an orphan heading or empty gap.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/settings_test.go:259**：迁移的代码层决策：TestSettingsSearchDropsAHeadingWithNoMatchingRows keeps a page's link with // its rows: a keyword that names a page whose settings no longer match leaves // no heading over nothing, only the empty state.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/shell.go:61**：迁移的代码层决策：Plates is shared by every window. WindowID scopes its full-size cache // entries to this shell; both are optional so tests and asset-light builds // safely retain the paper-only welcome.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/shortcuts.go:11**：迁移的代码层决策：shortcutPlatform is replaceable by tests so the Ctrl-platform presentation // is covered even when the test binary runs on macOS.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/shortcuts.go:15**：迁移的代码层决策：shortcutKeys formats the platform's primary modifier through ui.Cmd: Command // on macOS and Control elsewhere. Key names stay separate keycaps on macOS; // Ctrl platforms use their conventional joined spelling in one keycap.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/shortcuts_test.go:14**：迁移的代码层决策：ui.Cmd is fixed when the binary is built, so name Command as macOS // resolves it rather than through the host's ui.Cmd.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/sidebar.go:545**：迁移的代码层决策：navRow is one row of the file tree or the outline: a 28pt row whose 12pt // title sits under the workspace name's 14pt and the open tabs' 13pt, so a // folder reads as a hierarchy rather than a list of the same weight.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/sidebar.go:639**：迁移的代码层决策：The extension continues the title's paragraph as a span, so the line // still truncates as a whole and a long name never wraps.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/tabs.go:130**：迁移的代码层决策：Only the open document's tab is a step heavier, so the tab // strip reads as one selected tab rather than five of them.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/toast_test.go:118**：迁移的代码层决策：Clearing Generating without an explicit completion notification must not fabricate success.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/toast_test.go:129**：迁移的代码层决策：Empty-selection copy command must not fabricate a Copied toast.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/typography_test.go:15**：迁移的代码层决策：inkArea is the pixels of one band of the image that are not the paper // behind them: an icon's column is skipped, so a title's own ink is what the // measurement sees.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/typography_test.go:37**：迁移的代码层决策：paperBands renders a test image at twice the scale, so a pixel measurement // sees the glyphs' own shapes.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/typography_test.go:163**：迁移的代码层决策：TestOnlyTheSelectedTabIsHeavier keeps the tab strip's weight to its one // selected tab: the weight is set inside the selection check, never outside it.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/typography_test.go:182**：迁移的代码层决策：TestScrollEdgeMaskOnlyFadesWhatScrollsUnderIt keeps the fade off the rows at // rest: the top fades only once the list scrolled past its first row, and the // bottom only while rows wait below.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/welcome_stage_test.go:310**：迁移的代码层决策：Releasing one pinned window frees capacity; the 5th window retries // cleanly on its next frame rather than staying stuck in plateFailed.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/window.go:75**：迁移的代码层决策：AfterWorkspaceChange runs once a window has refreshed for a workspace // change. The app installs its Open Recent refresh here: the submenu is the // app's own, and MyGo only refreshes the role-based one.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/window.go:99**：迁移的代码层决策：ResetAllMenuStates invalidates cached Undo/Redo menu enablement across all // open Portrait windows after the application menu is rebuilt.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
- **internal/nativeui/window.go:209**：迁移的代码层决策：NewWindowWithPlates shares one lazy plate store across all application // windows while giving each window a stable cache and release identity.。保留原因：维持本 ADR 覆盖的协议、格式、平台、线程或兼容性契约。
