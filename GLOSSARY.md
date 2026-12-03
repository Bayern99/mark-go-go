# Mark Go Go 术语

| 术语 | 含义 |
|---|---|
| 原文 · Document | 用户编辑的 Markdown。 |
| 未命名原文 · Untitled document | 尚未首次保存的原文。 |
| 工作区 · Workspace | 一个文件夹根目录及其文件导航。 |
| 工作区窗口 · Workspace window | 承载一组文档标签与一个或多个工作区的窗口。 |
| 窗口页面 · Window page | 服务层窗口快照明确给出的 `Home` 或 `Workspace` 呈现身份；活动文档、后台索引与图版状态不用于推断页面。 |
| 首页 · Home | 可主动进入的窗口页面，用来继续当前工作、切换已打开或最近工作区、打开文件夹或新建原文；进入时隐藏工作界面并保留工作区、活动文档、草稿、阅读位置与研究状态，摄影资产是否就绪只决定外观。 |
| 工作区空状态 · Workspace empty state | 已选中文件夹工作区但没有活动文档的 Workspace 页面；保留 Files、目录名和新建原文入口，不显示摄影封面。 |
| 当前工作区 · Selected workspace | 左栏正在显示文件树与过滤结果的工作区。 |
| 文档标签 · Document tab | 侧栏里切换原文的竖排控件。 |
| 视图模式 · View mode | 同一原文在中央的 Preview、Markdown 或 GenUI。 |
| Markdown 预览 · Markdown Preview | 渲染后的可编辑视图，按钮显示 `Preview`。 |
| Markdown | 直接编辑原文文本的视图。 |
| 原地 Markdown 编辑 · In-place Markdown editing | 在特殊块内直接编辑该块的 Markdown。 |
| GenUI 视图 · GenUI view | 从原文派生的只读阅读视图。 |
| 组件目录 · Catalog | GenUI 接受的组件及规则。 |
| 语句 · Statement | 版本 3 视图里的一行 OpenUI Lang：`名称 = 组件(参数)`。 |
| 原语 · Primitive | 版本 3 组件目录中的布局、文本等基础组件。 |
| 来源引用 · Source reference | 组件所依据的原文章节。 |
| 原文已改 · Source changed | 来源章节的内容已有变化。仅修改批注不触发。 |
| 生成要求 · Generation request | 读者随 GenUI 保存并可沿用的生成偏好。 |
| 批注 · Note | 与原文一同保存的读者文字意见。 |
| 研究会话 · Research session | 同一文件夹工作区内跨文档续接的研究对话（内置支持 Feynman，不绑死核心编辑模型）。 |
| 外部 Agent · External agent | 用户在自己的终端里运行、经 `markgogo` 命令或 stdio 垫片读写当前工作区的 Harness（Codex、Pi 等）；它不生成阅读视图，与 GenUI 后端是两件事。在 `Settings / External Agents` 里配置。 |
| 外部 Agent 设置 · External Agents | Settings Center 中连接外部 Agent 的页面；显示名是 External Agents，页面 ID 与 `OpenSettings` 深链仍为 `ai-integration`。 |
| 外部通道 · External IPC | 应用在用户数据目录里的 `ipc.sock` 上按行接收 JSON-RPC 的本机通道，默认关闭；外部 Agent 与 `markgogo` CLI 经它读写当前工作区。 |
| stdio 垫片 · stdio shim | `markgogo mcp`：把 MCP 客户端的标准输入输出按行接到外部通道，客户端不需要非标准字段。 |
| 守卫扩展 · Guard extension | 随应用分发、由 GenUI 的 Pi 后端在每轮生成时以 `-e` 显式加载的扩展；把读取限制在本轮隔离目录、写入限制在本轮 `out.json`，未确认加载时不生成。 |
| 变更提案 · Change proposal | 由任意 Agent 提交、尚未写入原文、等待在编辑器中审阅后接受或拒绝的改动草稿。 |
| 检查点 · Checkpoint | 原文在某一时刻的本地版本快照（可附带标签与来源），可与编辑中的文字比较或恢复。 |
| Portrait | Mark Go Go 的界面设计语言，统一规定字体、颜色、材质与动效。 |
| 布景 · Scenery | 窗口的彩色底面，侧栏直接坐在上面；取自所在 Space 当前外观的两端颜色。 |
| Space | 一个工作区的颜色身份：十六个五行 Space 之一，浅色与深色下各有布景、纸页、强调色和元素色，共 32 套配色。未手选的工作区沿用冻结的旧八槽根路径哈希；旧 `Wood` / `Fire` / `Earth` / `Metal` / `Water` 名称分别透明解析到对应阳干。 |
| 外观 · Appearance | System、Light 或 Dark；System 跟随系统的浅色或深色外观。设置页以五列语义画廊展示当前外观的摄影缩略图，缺图时退回渐变。 |
| 图版 · Plate | 某个 Space 在指定浅深外观下的门槛摄影资产；欢迎舞台使用大图，Appearance 只使用预生成的 `640×360` 缩略图，二者都按每境焦点以 Cover 裁切。 |
| 纸页 · Page | 浮在布景上的不透明圆角纸面，承载当前原文及其顶行，或设置内容；浅色固定纯白，深色随 Space 使用各境深色纸。 |
| 欢迎舞台 · Welcome stage | Home 的全出血摄影封面呈现，图版铺满窗口并承担 Space 身份。左侧是 Libertinus Sans 英文标题与斜体副标题、Inter 眉题；有会话时以标明工作区和文档的 Resume 为主操作，无会话时以 Open Folder 为主操作，New Document 与最近工作区仍可用。窗口不足 `720×520`、出现错误提示、高对比或图版未就绪时，退回纯纸首页；Workspace 空目录不使用这个封面。 |
| 进门过渡 · Home → Workspace entry | 明确的 Home → Workspace 呈现事件触发的短暂同景承接。源与目标 `PlateBase + Dark` 相同且指针进入时，目标文档与导航首帧直接落位并可操作，已显示图版在底层以 200ms 退成渐变；键盘、减少动态效果、高对比、缺图或槽位不足时瞬切，结束立即释放图版，不形成纸页外常驻景物。 |
| 侧栏 · Sidebar | 布景左侧的导航：命令入口、文档标签、工作区、文件或大纲；底栏保留多工作区色点、Settings 与新建原文。Space 与外观在 `Settings / Appearance` 和命令栏切换。 |
| 设置中心 · Settings Center | `⌘,` 打开的主窗口设置视图。分类导航直接坐在 Space 布景上，分组卡片在复用的文档纸页里。窄窗的分类入口在布景栏，搜索在纸页里。返回后恢复原来的工作区视图。 |
| 设置页 · Settings page | 通过 `SettingsPage` 注册的设置分类或插件详情分区；拥有标签、图标、关键词、绘制、可见性与可选重置行为。 |
| 插件 · Plugin | 可在 `Settings / Plugins` 单独开关的功能模块（Feynman、GenUI、Git Checkpoints）。GenUI 缺省开启，其余缺省关闭；开关保存在 `mgo.plugin.*`。插件自己的设置在 `Settings / Plugins / <Plugin>`。 |
| 外部依赖 · External dependency | 用户自己安装、应用会调用的命令：Feynman CLI、GenUI 各后端的命令（Codex 还需要它背后的 `codex`，Custom ACP 是用户填写的命令）与 Pandoc。应用不代装，也不代管凭证。应用自己的 `markgogo` 命令不算外部依赖。 |
| 就绪状态 · Readiness | 某个外部依赖在本机当前能否使用：检查中（checking）、可用（ready）、已找到未确认（unverified）、未安装（not-installed）、需登录（needs-login）、版本过旧（outdated）、无法运行（broken）。插件的就绪状态由它当前用到的外部依赖推出；GenUI 没有选后端，或所选 Custom ACP 的命令为空时，是插件自己的未设置（Not set up），不是某个依赖的就绪状态。没有外部依赖的功能始终可用。 |
| Setup 卡片 · Setup card | 插件未就绪时，在插件详情页页首与插件面板里代替不可用操作的卡片：写明缺什么、找过哪里、下一步做什么，只给一个主操作。 |
| 命令栏 · Command Bar | `⌘K` 打开的浮层，搜索原文、文件、标题并执行命令。 |
| 色调 · Tone | Portrait 的一组语义配色：Neutral、Accent（即 Success）、Info、Warning 或 Danger。 |
| 托盘 · Frame | 放在纸面上、比内容外扩一圈的浅色衬底，用来把一组卡片或控件收在一起。 |
| 卡片 · Card | 承载一块独立内容的白色纸片容器，可放在纸面或玻璃面上。 |
| 抽屉 · Drawer | 窄窗时从窗口边缘滑出、暂时覆盖内容的玻璃侧栏或研究面板。 |
| 输入框 · InputFrame | 文字输入控件的外框与焦点环，不含输入行为本身。 |
