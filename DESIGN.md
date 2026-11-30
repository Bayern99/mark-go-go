# Portrait 2.0 界面设计

Mark Go Go 的原生桌面界面由 MyGo Native UI 绘制，[internal/portrait](internal/portrait/) 是全部设计变量与共用控件的唯一来源。窗口采用受 Arc 启发的彩色布景与悬浮纸页结构，结合中国传统色五行十六境与统一设置中心：组件语义与契约见 [ADR 0012](docs/adr/0012-portrait-2-coss-reference-and-contracts.md)；布景、纸页与命令栏见 [ADR 0013](docs/adr/0013-arc-experiment-scenery-page-command-bar.md)；五行 Space、每个 Space 自有的强调色与深色外观见 [ADR 0014](docs/adr/0014-wuxing-spaces-per-space-accent-and-dark-mode.md) 与 [ADR 0021](docs/adr/0021-wuxing-16-spaces-and-threshold-plates.md)；统一设置中心见 [ADR 0015](docs/adr/0015-unified-settings-center.md)；实现入口见 [原生窗口外壳](internal/nativeui/shell.go) 和 [原生编辑器](internal/nativeeditor/)。

## 设计立场

- **窗口是一个房间，纸页是其中的主要实体。** 窗口本身是带颜色的布景，侧栏直接坐在布景上，不加卡片和边线；原文是浮在布景上的一张不透明白纸。卡片和按钮浮在各自所在的面上。
- **导航在侧面，不在顶上。** 打开的原文是侧栏里的竖排标签，文件名不会被挤短。原来的标签行、文档工具行和状态行三行界面合成纸页顶部的一行。
- **其余一切交给命令栏。** `⌘K` 或 `⌘T` 打开命令栏，搜索打开的原文、工作区文件、标题和全部命令，不必记住东西放在哪里。
- **工作区即 Space。** 每个文件夹工作区是十六个五行 Space 之一，布景、纸页、强调色和元素色都随它变，一眼认出身在哪个工作区。浅色与深色外观同样完整。
- **不照搬的部分。** 强调色属于 Space 而不随系统强调色变，32 套配色逐套验算对比度。Arc 的文字灰度达不到正文对比度，墨色是五行表中的墨色与霜白。界面与正文使用 Inter，摄影封面的标题与副标题另用带碑刻感的 Libertinus Sans。

## 窗口构成

- **布景 Scenery**：窗口底色是取自所在 Space 当前外观的 160° Oklab 三段渐变。未手选的工作区按永久冻结的旧八槽顺序做根路径哈希，再经只读别名映射到规范境，扩容不会改变既有工作区身份；已保存的十六个规范名与 `Wood` / `Fire` / `Earth` / `Metal` / `Water` 五个旧名都可解析。Space 与外观只在 `Settings / Appearance` 和命令栏切换：设置页是完整的 `1+3×5` 语义画廊与 System / Light / Dark 编辑器，命令栏保留 `Space: …`、`Appearance: …` 与 `Toggle Dark Mode`。工作区菜单和 macOS View 不再维护第二套编辑器，View 的 `Appearance…` 直接深链。主窗口布景保持不透明传统色，玻璃只用于浮层。 [布景](internal/portrait/space.go) · [设置中心](internal/nativeui/settings.go)
- **侧栏**：自上而下是窗口控件行、工作区切换器（应用内主题菜单，仅含工作区、Open Folder、Close Workspace 与 `Settings…`）、命令入口（`⌘K` 键帽）、打开的原文、`Files / Outline` 与按需 SearchField、零缩进目录钻取与祖先栈。底部保留多工作区色点、Settings 与新建原文；Plugins 菜单已迁入 `Settings / Plugins`。641 点及以上停靠，较窄时使用抽屉。 [侧栏](internal/nativeui/sidebar.go) · [设置页注册](internal/nativeui/settings_pages.go)
- **纸页 Page**：所在 Space 的纸色（浅色固定纯白，深色为各 Space 的深色纸）、圆角 12、带一圈发丝线和柔和投影，距窗口边缘 8 点。顶部一行依次是侧栏开关（侧栏未停靠时）、可点击定位的祖先路径与当前文件名、编辑状态、Preview / Markdown / GenUI 切换、检查点和研究面板开关；其下只有内容，不再有底部状态行。侧栏文件行、文档标签与纸页路径不弹出遮挡内容的完整路径悬浮提示。 [纸页](internal/nativeui/document.go)
- **欢迎舞台 Welcome stage**：无文档且研究面板未停靠时，窗口是一整张全出血封面，而不是纸页里的摄影窗。窗口至少 `720×520`、无错误提示横幅、未开启 High Contrast 且当前浅深图版就绪时，图版从窗口四边铺满，停靠侧栏、纸页、天头和页边距全部退场，照片本身承担 Space 身份，不再显示 Space 名称。唯一一组英文文字距左为窗口宽度的 6.5%，在左侧静区垂直居中并略向上移。`MARK GO GO` 使用 Inter 500、12pt、0.18em 字距和 62% 墨色。标题 `A Quiet Place for Markdown.` 使用 Libertinus Sans Regular 49.5pt、57pt 行高与 +0.002em 字距。副标题使用同一家族的 Italic 21pt、32pt 行高和 75% 墨色，宽度不超过窗口的 40%。下方相隔 30pt 是 Open Folder 主按钮（`ActionPrimary` / `AccentRaised`）与 New Document 次按钮（`ActionSecondary` / `Raised`），同高 `Sizes.Large`，悬停、按下与键盘焦点与应用其他按钮一致。封面不附快捷键提示。低于 960pt 宽时标题和副标题缩为 36.5pt 和 18pt。左下距底 40pt 是可选的 Recent 脚注，最多四个 13pt Inter 工作区名以 `·` 相隔，路径只留在无障碍名称中。顶部右侧只保留 55% 墨色的命令和设置图标；Space 与外观切换属于 Settings 与命令栏。左侧柔光与微弱底部渐变只帮助文字达到对比度，都不形成可见容器。打开原文后恢复常规侧栏与纸页；研究分屏、较窄窗口、错误提示横幅、高对比、加载中或缺图退回居中纯纸欢迎页。首帧绘制完成后在主线程释放大图 CPU 像素，离开欢迎态或关窗释放该窗口的大图槽位。 [欢迎舞台](internal/nativeui/document.go) · [图版缓存](internal/plates/plates.go)
- **研究面板**：启用 Feynman 后，1180 点及以上宽度时是并排的第二张纸，像 Arc 的分屏；两张纸之间的空隙可拖动调宽。较窄时是从右侧滑出的玻璃抽屉。抽屉关闭或按 Esc 后，焦点返回其入口。 [窗口外壳](internal/nativeui/shell.go) · [键盘与窄窗用例](internal/nativeui/shell_test.go)
- **窗口控件**：macOS 隐藏系统标题栏，常规纸页布局的红绿灯落在侧栏顶部；侧栏开关、路径和视图切换与红绿灯同处一条水平线，这一行可以拖动窗口。侧栏收起时纸页顶行让出红绿灯的位置；欢迎封面则在顶部悬浮行让出同一区域。Linux 与 Windows 保留系统标题栏。 [窗口适配](internal/nativeui/window.go) · [窗口控件用例](internal/nativeui/sidebar_test.go)

## 命令栏

命令栏是居中偏上的玻璃浮层：一行输入，下面是结果。结果列表按整行计算高度，最多 9 行，底部不出现半切行。任何来源打开或关闭时都立即落位。空白时先列其他打开的原文（按最近使用排序，当前原文排在最后），再列命令。输入后同时匹配打开的原文、当前原文的标题、工作区里的文件与标题，以及命令：新建原文、打开文件夹、切换视图、检查点、显示或收起侧栏、显示 Outline 或 Files、研究面板、启停插件、关闭原文、切换工作区、打开最近的工作区、更换 Space 和外观（`Toggle Dark Mode` 总在列表里，`Appearance: …` 与 `Space: …` 在输入后出现）。↑↓ 移动选中项，回车执行，Esc 关闭；选中项用带内顶高光与短投影的玻璃胶囊，图标用当前 Space 的强调色，标题用 500 字重的墨色。命令栏借用工作区搜索，关闭时把侧栏自己的过滤词还回去。Feynman Actions 与命令栏的键盘契约及未知斜杠草稿处理见 [键盘契约](docs/command-keyboard-contract.md)。 [命令栏](internal/nativeui/command.go) · [命令栏用例](internal/nativeui/command_test.go)

## 设置中心

`⌘,`、Settings 齿轮、命令栏和 macOS 菜单深链把主窗口切到统一设置中心。分类导航直接放在 Space 布景上，选中项用与文档侧栏相同的纸面胶囊，Diagnostics 固定在底部。右侧复用文档的 `Materials.Page`，沿窗缘内缩 8 点，保留 12 点圆角、发丝线和柔影。纸页顶部是 `Settings / Category` 与按需 Reset，内容列最大 720 点，顶部留白 34 点并与插件分区导轨第一项对齐。窗口不足 720 点时，顶部 64 点的布景栏保留 Space 色块、名称、返回与分类选择。搜索在纸页内，与卡片左缘对齐，Feynman 分区选择紧跟插件路径。打开与返回在一帧内完成，Esc 先清空搜索，再返回原文档与原先的焦点、滚动位置。欢迎封面、研究停靠与抽屉在返回时恢复。命令栏与文档决定对话框仍浮在设置之上。成功打开、创建或主动切到一篇文档时，目标窗口立即显示文档。取消、打开失败或切到空工作区时保留设置。

设置页由 `SettingsPage` 注册而不是硬编码：General、Appearance、Editor、Shortcuts、Plugins、Diagnostics 属于外壳；Appearance 的 Space 画廊保持太和通栏与 `3×5` 阳 / 阴 / 生矩阵，默认 1280×820 窗口内一屏看全，窄窗按可用宽度折行。图砖使用当前浅深外观的预生成 `640×360` 摄影缩略图，保持 16:9，以 Cover 和该境焦点裁切。英文名与中文气势名各占一行，选中图砖有 Accent 环与勾，色点放在悬停提示和无障碍描述中。方向键在图砖之间移动焦点，Home / End 到当前可视行的首尾，Enter 或 Space 选择。缩略图不可用时退回原渐变预览，设置页绝不读取或解码全尺寸图版，缩略图缓存最多 16 张；GenUI 与 Feynman 将分区注册到 `Settings / Plugins`。`OpenSettings` 是唯一深链入口，空值恢复上次位置。每个偏好只有 Settings Center 一个编辑器；chrome 仅保留工作区切换与深链，不再放 Space 或外观控件。General 持久化导航和默认文档视图，Editor 持久化阅读和源码偏好，Plugins 保存各插件的 `mgo.plugin.*` 开关并深链到插件自己的设置页，Diagnostics 可定位偏好文件或经确认重置全部设置。GenUI 缺省开启，关闭时文档回到 `Preview` 且不再监听或生成，已保存的视图留在磁盘上。`Settings / Plugins / GenUI` 是后端的唯一编辑器：`Backend` Select 带当前后端的一行状态、`Model`、`Test & Refresh` 与 `Advanced`；Codex、Antigravity 与 Pi 需要登录时出现 `Sign in in Terminal`，思考等级按能力出现，命令与参数在 `Advanced`（仅 Custom ACP 默认展开）；面板只保留后端与模型的只读摘要与 `Configure…`。External Agents 页是外部 Agent 的唯一编辑器（显示名 External Agents，页面 ID 仍为 `ai-integration`）：默认四项任务是 `Allow external agents`、`Agent` Select、`Copy prompt` 与 `Command Line Tool` 的状态和 Install / Uninstall；折叠的 `Advanced` 里是安装路径、socket 状态、最近一次外部调用、Copy connection、Install / Copy SKILL.md 与 MCP (stdio) 配置；页首写明外部 Harness 连接与 GenUI 后端登录是两件事。 [设置中心](internal/nativeui/settings.go) · [外壳设置页](internal/nativeui/settings_native.go) · [ADR 0015](docs/adr/0015-unified-settings-center.md) · [ADR 0018](docs/adr/0018-genui-backends-and-orchestrator.md) · [GenUI 设置页](internal/nativegenui/settings.go) · [External Agents 设置页](internal/nativeai/settings.go) · [ADR 0016](docs/adr/0016-ai-integration-faces.md)

## Portrait 模块

原生各包只从 Portrait 取字体、字号、颜色、材质和动效。 [守护测试](internal/portrait/contract_test.go) 在原生包中发现字号数字、颜色字面量或字体名时失败。每个设计变量登记 `webui@c6504af`、`coss@b2336c4`、`arc@adr-0013`、`wuxing@adr-0014`、`wuxing@adr-0021` 或 `portrait-derived` 之一。颜色、材质、色调和主题由当前 `(Space, 深浅)` 推导：窗口外壳每帧先调用 `portrait.Use`，原生各包照旧读取 `portrait.Colors`、`portrait.Materials`、`portrait.Tones` 和 `portrait.Theme()`。 [外观](internal/portrait/appearance.go)

- **字体**：界面与正文 Inter，一级和二级标题 Inter Display，代码 IBM Plex Mono，图标 Phosphor；汉字按字形回退到 IBM Plex Sans SC。摄影封面的标题与副标题使用 Libertinus Sans Regular 与 Italic，眉题和 Recent 脚注使用 Inter。字体和许可证随应用打包。 [字号与颜色](internal/portrait/portrait.go) · [字体资源](internal/portrait/fonts/)
- **字号阶梯**保持封闭：display 28/36、title 20/28、reading 16/28、small 14/22、ui 13/18、control 13/20、meta 12/16、code 13/22，新增 H3 18/28 与 mono CodeSmall 12/18；没有小于 12 的界面文字。欢迎封面的独立 `Shell.WelcomeTitle` 为 49.5/57，窄窗为 36.5/42，kicker、副标题和最近工作区也使用独立字级，只用于全出血摄影静区，不进入纸页内容。Preview 标题为 H1 28、H2 20、H3 18、H4 16、H5 14、H6 13。编辑器阅读字号 15–18、源码字号 12–14 与行宽 560/624/720 由独立 `EditorTokens` 派生，不改变界面 Type 阶梯。 [字号与颜色](internal/portrait/portrait.go) · [编辑器变量](internal/portrait/editor.go)
- **颜色**：每个 Space 在浅色与深色下各有布景两端、纸页、代码面、强调色、标记色和 Success / Warn / Danger，全部取自五行 742 色表的具名颜色（纸页与代码面为派生中性面）。浅色墨色 `#1D1B1C` / `#48484D` / `#6E6E73`，强调色上的字为白；深色墨色 `#F2F3F4` / `#CDD1D3` / `#959DA2`，强调色上的字为玄黑 `#0E100F`。焦点环是强调色的 28%（深色 40%）；`Info` 与 `Note` 是强调色的别名。深色下发丝线与填充是白色薄层，凸起与弹层由 `lift(...)` 略亮于纸面，凹面比纸暗。差异视图的新增行、复制成功的对勾和上升趋势用 `Success`。 [Space](internal/portrait/space.go) · [色调](internal/portrait/tone.go) · [五行契约](internal/portrait/wuxing_test.go)
- **材质**：窗口布景托起 `Page` 纸页。设置分组与浮层列表用 `Materials.Card`，圆角为 `Radii.L`，以发丝描边、内顶高光和短投影显出厚度。深色下用提亮纸面和深色投影表达同样的层次。设置组之间相隔 34 点，组标题下留空，卡内用行和发丝分隔。Plugins 列表以每项为一张卡，有详情的卡片可点，悬停时描边与投影加深，按下时投影缩短。画廊图砖沿用摄影缩略图。抽屉、菜单、命令栏和弹窗沿用 Glass 或 `Pop`。分段控件用 Track 与 Raised 选中格，Select 用标准 Raised。状态用 6 点圆点和 Meta 文字，只有 Success、Warning 与 Danger 用语义色。禁用按钮用中性面与次级墨色，技术输出沿用 `Colors.Code`。 [材质](internal/portrait/material.go)
- **选中态**：在纸面和布景上用 `PaperCapsule`，以 `Raised` 为面并保留短投影，用于侧栏、Settings 导航和分段控件。命令栏结果、菜单高亮项和工作区色点用 `GlassCapsule`，在 `GlassSelected` 上叠加内顶高光与同等短投影。工作区色点保持 `Radii.S`：色点只有十几点见方，用 `Radii.M` 会变成近似圆形、与旁边的色块不成一组。选中项有图标时使用强调色，标题用 500 字重。 [控件](internal/portrait/controls.go) · [Gallery 样张](internal/portrait/portraitgallery/material_roles.go)
- **按钮**：一个视图只突出一个主动作，主按钮用 `ActionPrimary`（`AccentRaised`），其余文字按钮用 `ActionSecondary`（`Raised`），包括折叠、排序和 GenUI 视图中保存的文字按钮。两者都有底缘和短投影，主按钮保留同色光晕。破坏性动作带文字时是次按钮加危险色文字，纯图标时是 Quiet 图标按钮，需要确认的走确认对话框的 Danger 主按钮。`Quiet` 用于纯图标，`Link` 用于行内文字。按钮沿用 `Press`，悬停切换面与投影，按下微缩并下沉。 [按钮](internal/portrait/button.go) · [动效](internal/portrait/controls.go)
- **圆角**只有 4、6、8、12、16 与胶囊形，外加嵌套的轨道 10 与分段 8。行与按钮 8，纸页、卡片与弹层 12，抽屉与命令栏 16。控件高度仍是 22、28、32；弹出菜单行高 32、内边距 6、最小宽度 220；侧栏的行高是阶梯的：打开的标签行 32，文件树行 28。字号同样分层，工作区名 14、打开的标签 13、文件树与大纲行 12，只有选中的标签或文件行加粗到 500。 [阶梯](internal/portrait/scale.go) · [外壳尺寸](internal/portrait/theme.go) · [文件树](internal/nativeui/sidebar.go)
- **动效**沿用原有时长与曲线：按下、切换、展开、进入、菜单、跳转和悬停（`Motion.Hover` 140ms）；键盘操作或减少动态效果偏好下，过渡直接落位。Settings 进出均瞬切；对话框与原地 Markdown 编辑草稿由指针打开时保留入场过渡；从编辑器上下文菜单打开的草稿立即落位。切境时，无文字的布景与欢迎图版以 `Motion.Scenery`（200ms）交叉淡出，前景文字与纸页同帧落地；键盘切换、命令栏回车、减少动态效果或跨浅深外观时直接瞬切。选中的文档标签、文件行与大纲行通过共享胶囊在行间平滑滑动；指针点击收放停靠侧栏平滑过渡宽度并避让标题栏窗口控件，`⌘0` 则单帧瞬切；大纲点击将目标标题定位到编辑区顶部附近并同步原生选中态；Preview 的标题折叠与展开直接到位，见 issue #96；折叠标记是随标题字号缩放的圆角实心三角，展开朝下、收起朝右；折叠态常驻，展开态静止隐去，在悬停或按下命中区、键盘聚焦、光标或选区落行、无悬停设备时以 `Ink3` 显现，悬停加深。GenUI 生成成功只播光晕，减少动态效果时不播。 [动效](internal/portrait/motion.go)
- **共用控件**：主次按钮、图标按钮、分段控件、TextField、SearchField、TextArea、Select、Stepper、Slider、Radio、DateField、Menu、ContextMenu、Popover、DialogShell、SettingsCardGroup/Row、Disclosure、OutputBlock、Chip、ListRow、Tooltip、Alert、Badge、Toast、Decision、Prompt、Confirm、Card、Frame、Skeleton 与 Phosphor 图标。图标尺寸只取 XS 12、S 14、M 16、L 20；除 GenUI 文档内容阅读器外，原生表面不直接调用框架的 Button/TextInput/TextArea/Select/Popover/Collapsible。 [控件](internal/portrait/controls.go) · [表单](internal/portrait/fields.go) · [设置行](internal/portrait/settings_controls.go)

## 玻璃材质

玻璃只留给盖在内容上面的东西：抽屉、弹层和命令栏。它使用与 vendored 框架同一上游提交的官方 [glass 插件](third_party/mygo/plugins/glass/)，先模糊背后已绘制的内容，再叠白色染色和一圈发丝线，不再有径向高光。停靠的侧栏不用玻璃，它就是布景；停靠的研究面板是纸。系统要求减少透明度或提高对比度时改用不透明纸面。`saturate()` 和 `brightness()` 暂无对应能力，见 issue #91。 [玻璃用例](internal/nativeui/glass_test.go)

## 阅读与编辑

- Preview、Markdown 和就地块编辑共用原文缓冲及 Undo/Redo。段落、表格、公式、Mermaid、脚注和批注在原生视图中呈现；表格列宽可在任意行的列边界拖拽调整，横向滚动留在表格区域；列宽按字形估算，汉字等全角字按一个字号宽计，长单元格在列内换行，行高随最高的单元格增长，不再裁切。文件菜单提供另存为、复制、重命名、移动和还原。`.md` 与 `.markdown` 文件可以从 Finder 直接打开。测试检查编辑前后原文的字节保真。 [原文状态](internal/nativeeditor/source.go) · [特殊块](internal/nativeeditor/special.go) · [表格](internal/nativeeditor/table.go) · [编辑测试](internal/nativeeditor/) · [Markdown 识别](internal/fsutil/fsutil.go)
- 表格在 GFM 边界内直接编辑原文：表格左侧与顶部各有一条 16 点的固定手柄槽，悬停、聚焦或选中时显形，点手柄选整行或整列，Shift 点击扩展；行下缘与列右缘的 12 点热区在悬停时显出 2 点强调色指示线与 14 点 `+` 插入钉。手柄、插入钉与格内右键都开同一张 Portrait 菜单：上方/下方插行、左侧/右侧插列、左/中/右对齐、清空选中格、删除行/列。插行、插列、删行、删列、改对齐与末格 `Tab` 增行都按解析器的实际分列规则拼成一段替换文本，裁去首尾相同字节后经共享缓冲一次写入：只改分隔行对应槽位与目标行，逐行保留原有 CRLF/LF，转义 `\|` 与反引号里的 `|` 按解析器的读法处理，单步 Undo 回到操作前，源码视图与 Preview 一致。插删列时显式迁移已调列宽与本地记录，只读文档不写回（菜单中的结构编辑项禁用），输入法组字态不写回、不开结构菜单。GFM 之外不做合并单元格、单元格底色、多表头行、标题列、列宽写回原文与行列拖拽重排。 [表格结构](internal/nativeeditor/tableops.go) · [手柄与菜单](internal/nativeeditor/tablemenu.go) · [ADR 0020](docs/adr/0020-preview-vertical-rhythm-and-native-tables.md)
- Preview 的垂直节奏由随 15–18 点阅读字号派生的 `EditorTokens` 驱动：段内折行与软/硬换行的净空隙为 0，16 点下紧凑列表项间 6 点、嵌套列表首项 5 点，段落、松散列表和表格等块外边界为 `ParagraphGap`（16 点）。标题前大后小，16 点下 H1–H6 分别为 38/14、30/10、24/10、22/6、20/5、20/4；文首标题上距为 0，相邻块取 `max(prev.after, curr.before)`，标题紧跟标题时后者的 `before` 减半。块间第一个结构空行仍是可编辑源行，行高固定压到 `ParagraphGap`（16 点），超出的标题前距以及无空行的块边界在可见行上使用显式高度的 `Above` 块，标题间距先于折叠块。代码块底部以真实 `Below` 块保留 12 点布局，令面板外的上下纸色空隙都为 16 点；分隔线高度随正文行高变化并保持居中发丝实线，引用竖线的声明与绘制宽度同为 3 点。 [编辑器变量](internal/portrait/editor.go) · [节奏实现](internal/nativeeditor/preview.go) · [ADR 0020](docs/adr/0020-preview-vertical-rhythm-and-native-tables.md)
- GenUI 是只读的衍生视图。来源动作定位回原文，未知组件保持隔离并给出可读反馈。还没有视图时，纸页中央是一个空状态和一个强调按钮。读取本地视图文件时，加载骨架在等待超过 300ms 后才出现，一旦出现至少保持 500ms；未到阈值时留白，不闪骨架。“Generating view…” 立即显示，不经这段延迟。版本 3 视图由布局与文本原语组成，网格按可用宽度减少列数，末行只剩一张卡时这张卡占满整行；并排的卡片等高；行里的标题只在词间换行，放不下时其余项换到下一行。卡片是圆角 12 的纸。视图格式和完整示例见 [GenUI 格式](docs/genui/view-format.md)。 [原生阅读器](internal/nativegenui/) · [延迟显示](internal/portrait/pending.go) · [格式校验](internal/genui/)
- 版本 3 的 `Title` 按声明的字号绘制，字重 600：sm 15、md 17、lg 21、xl 25、2xl 32、3xl 40 点；卡片、网格格子、列表项等紧凑位置里声明的字号保持顺序，"2xl"、"3xl" 画成 "xl" 的 25 点。卡片开头的 "sm"、"md" 标题不缩小，不小于同卡的列表项标题（15 点）和正文（15 点）。`Text` 正文 16 点，紧凑位置 15 点；声明字号时 xs 12、sm 14、md 16（紧凑位置 15）、lg 18 点。紧跟卡片开头标题的纯文字 `Text`，按副标题字号在所在宽度里排得下一行时是副标题：13 点（声明的字号更小时不放大）、次要色，与标题相距 2 点；排不下时按正文的字号和颜色绘制。同样的文字在同样的宽度下样式相同，与窗口此前的宽度无关。`Caption` 12 点、次要色，紧跟卡片开头标题时 13 点。 [字号表](internal/nativegenui/statements.go) · [字号用例](internal/nativegenui/statements_test.go)
- Feynman 研究面板聚焦 `Chat / Files / alphaXiv` 三栏。History、Actions、Model / Thinking 使用 Portrait 弹层、SearchField 与 ListRow；问题卡、工具输出、文件列表和 alphaXiv 分组共用 Card、Disclosure、Alert 与 OutputBlock。配置统一进入 `Settings / Plugins / Feynman`。面包屑的 Plugins 返回插件列表，详情左侧为 General（研究面板可见性和宽度）、Models & Providers（默认）、Search & Papers、MCP Servers、Packages 与 Diagnostics（Feynman CLI）。窄窗在页首用 Select 切换分区。研究齿轮、模型选择器底部和 alphaXiv Account 的深链仍到原分区，插件关闭时定位到 Plugins 的 Feynman 行。 [研究面板](internal/nativefeynman/extension.go) · [设置](internal/nativefeynman/settings.go) · [设置中心](internal/nativeui/settings.go)
- Review 差异视图按段显示行号、增删符号和增删底色，行号与符号对辅助技术隐藏，每行的内容节点自述其变更与行号（Added / Removed / Unchanged）；每段可接受、拒绝或清除选择。 [差异视图](internal/nativereview/diff.go)

## 状态与可访问性

状态同时使用可读文字或控件名称表达。侧栏的标签报告未保存、冲突、删除、只读和生成状态，窄位置用 6 点的色调圆点加提示，完整状态在无障碍说明里；纸页顶行用文字写出 Edited、Conflict、Read only 和 Generating。普通保存成功只通过 `Edited` 消失表达，不弹 Saved；`Save Anyway` 与 `Save As…` 仍提示 Saved。导出失败打开需手动关闭的 Portrait Alert，正文是完整错误；带警告的成功导出仍用提示。打开的原文是标签列表里的标签，方向键、Home 和 End 在其间移动；命令栏的结果是列表框里的选项；工作区色点是标签。可操作的标签、菜单、来源和输入控件提供原生角色与辅助说明。 [标签状态](internal/nativeui/tabs.go) · [可访问控件](internal/nativeui/)

## 界面改动如何验收

1. 先从目标交互找到原生窗口、状态与绘制代码。按需检查空态、错误、禁用、键盘焦点和窗口缩放行为。
2. 新的设计变量加入 Portrait 模块并登记来源，通过 [ADR 0012](docs/adr/0012-portrait-2-coss-reference-and-contracts.md) 的五类契约（取值与不变量按 [ADR 0013](docs/adr/0013-arc-experiment-scenery-page-command-bar.md) 与 [ADR 0014](docs/adr/0014-wuxing-spaces-per-space-accent-and-dark-mode.md) 更新，C3 覆盖全部 32 套配色）：来源登记、取值锁定、WCAG AA 实算、封闭阶梯和派生不变量；原生包的存量字面量只减不增。组件外观在 Portrait Visual Gallery 中以结构与关系型像素断言验收，界面行为通过 `ui.Tester` 在界面的公开绘制入口测试。
3. 运行覆盖该功能的 Go 测试；Markdown 编辑和 Preview 保真还由 [26 份原文语料](internal/testdata/markdown/) 覆盖。
4. 要看整窗效果时导出 2× 场景图：`MGG_SCENES_DIR=/tmp/mgg MGG_SCENES_PREFIX=v2_ MGG_SCENES_SET=wuxing go test ./internal/nativefeynman -run TestShellScenes -v`。除十六个 Space 的浅色/深色回归外，矩阵覆盖摄影欢迎舞台、Appearance 缩略图画廊、设置分类、搜索与窄窗、工作区菜单、研究弹层、检查点、提案、链接 hover、查找栏和 GenUI request；README 配图用 `MGG_SCENES_DIR="$PWD/docs/images/readme" MGG_SCENES_SET=readme go test ./internal/nativefeynman -run TestShellScenes -count=1`，夹具在 [internal/testdata/readme](internal/testdata/readme/)。场景测试在资源目录存在时向每扇 SceneWindow 注入共享图版 Store。 [场景](internal/nativefeynman/scenes_list_test.go)
   材质样张用 `MGG_MATERIAL_SCENES_DIR=/tmp/mgg go test ./internal/nativefeynman -run '^TestMaterialRoleScenes$' -count=1` 导出四境浅深的 Gallery、General 与 Plugins。交互预览可用 `go run ./cmd/portrait-gallery -space JiaWood -dark`。
5. 涉及原生菜单、Finder、输入法或辅助技术时，在 macOS 应用中执行 [原生 Automation 流程](docs/agents/native-automation.md)，并记录对应构建和实测结果。

## 已知边界

- 没有 Arc 的悬停滑出侧栏、两篇原文并排的分屏和标签自动归档。
- macOS 的系统侧栏材质跟随系统外观；所选外观与系统不同时布景改为不透明，桌面不再透出。
- macOS 菜单栏、窗口 chrome 与任意路径的文件打开/保存面板仍由系统绘制；应用内菜单、关闭决策、重命名、移动确认、恢复确认、导出失败和可定位到窗口的错误提示使用 Portrait，并跟随 Space 与深浅外观。
- Inter 的五个字重文件比原来的 IBM Plex Sans 与 Barlow 多约 1.5 MB。
- 隐藏标题栏与系统材质只在 macOS 上启用，Windows 与 Linux 的原生窗口尚未实测。
