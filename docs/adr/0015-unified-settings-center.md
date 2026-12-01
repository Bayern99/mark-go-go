# ADR 0015 · Unified Settings Center and deep-surface controls

Status: experimental (branch on top of ADR 0014, pending evaluation)

> 随着 [ADR 0021](0021-wuxing-16-spaces-and-threshold-plates.md) 将五行 Space 扩充至十六境，完整的摄影画廊与重置唯一归属 `Settings / Appearance`。issue #234 撤回侧栏当前境弹层与昼夜按钮这一 chrome 例外：Space 与外观只留在 Settings 与命令栏。

## Context

ADR 0013/0014 的 Settings 只有外观与少量 Feynman 配置，Space、Appearance、插件与 GenUI 仍同时存在于工作区菜单、macOS View 菜单、侧栏底栏和研究页。各深层表面还分别搭建输入框、弹层、折叠区与按钮，导致同一个偏好有多个编辑器，浅色/深色与键盘行为不一致。

## Decision

采用 **Unified Settings Center · 设置中心**：

- `⌘,` 与深链把主窗口切到设置视图。左侧是布景上的分类导航与搜索，右侧复用内缩 8 点、圆角 12 点的文档纸页，页首保留 `Settings / Category` 与按需 Reset。普通表单内容列最大 880 点，Appearance 画廊最大 720 点。窗口不足 720 点时，64 点高的布景栏承载 Space 名称、返回与分类选择，搜索与内容列对齐，置于纸页内。
- 每组采用一张 `Materials.Card`，组与组之间留 34 点。卡内用行和发丝线分隔。分类选中态用 `PaperCapsule`，分段控件用 Track 与 Raised 选中格，Select 用标准 Raised。状态用 6 点圆点与 Meta 文字，只在成功、警告和错误时用语义色。禁用按钮使用中性面与次级墨色，技术输出保留 `Colors.Code`。
- 进入与返回在一帧内完成。返回恢复原文档的焦点和滚动位置、研究面板或抽屉的状态与宽度；从欢迎封面进入时，返回封面。文档决定对话框和命令栏仍在设置之上。打开、创建或主动切到文档成功后，目标窗口立即显示文档。取消或打开失败保留设置；除下述明确 Open Folder 成功路径外，其他切到空工作区的动作仍保留设置。
- **修订（issue #270）**：Settings 内明确执行 Open Folder 是成功即导航的动作。新目录与已有目录两条成功分支都进入所选 Workspace；即使没有活动文档，也显示 Files、文件夹空状态与新建入口。取消或失败仍留在 Settings。普通 `WorkspaceChanged`、后台索引和图版就绪只更新数据或外观，不选择页面；其他工作区选择动作的既有语义不变。
- **修订（issue #273）**：服务层 `WindowPage` 记录窗口处于 Home 或 Workspace，Settings 是覆盖其上的本地导航状态。Show Home 从 Workspace 或 Settings 进入 Home，清除原生文档活动上下文但保留各工作区的活动文档与编辑会话；Resume 等价于重新激活此前工作区。Home → Settings → 返回回到 Home，Workspace → Settings → 返回回到 Workspace；从 Home 打开的 Settings 中也可执行 Show Home。明确的系统打开请求即使指向已保留的同一文档，也呈现该文档所在 Workspace；后台焦点与状态通知不选择页面。`WorkspacePresented` 标识明确呈现，其 `FromHome` 只标记 Home → Workspace 导航并作为 #275 进门过渡的唯一触发来源；普通切换到空工作区仍保留 Settings。
- 设置页通过 `nativeui.SettingsPage` 注册。`nativeui` 提供 General、Appearance、Editor、Shortcuts、Plugins、Diagnostics。有插件归属的 `SettingsPage` 注册为 `plugins/<plugin>/<section>`，插件列表的 Configure 打开默认分区。Feynman 的六个分区只在详情左侧显示，窄窗改为页首 Select。GenUI 只有一个分区，不显示二级列表。默认分区为 Models & Providers，面包屑可返回插件列表。`OpenSettings` 保留单一深链入口，空字符串回到上次位置。`models`、`search`、`mcp`、`packages` 和兼容别名 `tools` 仍打开对应 Feynman 分区，旧 `genui` 深链打开 GenUI 详情；插件关闭时定位到 Plugins 的对应行。
- 搜索复用真实设置行，不维护另一套搜索结果 UI。第一次 Esc 清空查询，第二次返回工作区；Down 进入结果，Enter 打开第一个匹配分类。
- 一个偏好只有一个编辑器，即设置中心。窗口 chrome 只保留工作区切换与深链，不再放 Space 或外观控件。[ADR 0021](0021-wuxing-16-spaces-and-threshold-plates.md) 的十六境画廊与 System / Light / Dark 唯一归属 `Settings / Appearance`，命令栏保留 `Space: …`、`Appearance: …` 与 `Toggle Dark Mode`。工作区菜单不再包含 Space/Appearance 子菜单，侧栏不再包含 Plugins 菜单，macOS View 以 `Appearance…` 深链替代两个子菜单。
- 核心 General 持久化侧栏、默认 Files/Outline 和默认文档视图；Feynman 的 General 管理研究面板可见性和宽度，Feynman 的 Diagnostics 管理 CLI。局部 Reset 只重置对应分区的偏好；Editor 增加阅读字号、行宽、源码字号与行号偏好，并提供按文档重置折叠和表格列宽。空偏好值始终表示默认值。
- Portrait 增加 Form、Settings、Editor 与 IconSizes 变量，以及 TextField、SearchField、TextArea、Select、Stepper、Menu、DialogShell、SettingsCardGroup/Row、Disclosure、OutputBlock、Chip 和 ListRow。现有 RadiusScale、SizeScale 和既有 Type 字号保持封闭；编辑器字号在独立 EditorTokens 中变化。
- Feynman、Review、Checkpoints、Editor hover/find 与 GenUI 全局设置迁到这些原语。GenUI 文档内容阅读器保留独立 Reader tokens；编辑器上下文菜单保留原生实现，以承载系统文本服务与输入法项目。

## Consequences

- 所有设置类别都可从命令栏按 `Settings: <Category>` 到达；帮助菜单提供 Keyboard Shortcuts。
- 原生控件 allowlist 只减不增；除 `nativegenui/controls.go` 与 `reading.go` 的文档内容控件外，原生包不再直接调用 `ui.Button`、`ui.TextInput`、`ui.TextArea`、`ui.Select`、`ui.Popover` 或 `ui.Collapsible`。
- 新 Phosphor 图标用随包字体的 cmap 做自动化存在性检查。全部 32 套 Space 与外观组合都在实际渲染的布景、选中胶囊和搜索框上复核墨色对比度，Ink 至少 7:1，Ink2 至少 4.5:1。
- 2× 场景集覆盖设置分类、搜索、窄窗、工作区菜单、研究历史/动作/问题/文件、alphaXiv、检查点、提案、链接 hover、查找栏与 GenUI request，作为视觉回归基线。

## Alternatives considered

- 保留各 chrome 菜单作为同步副本：入口看似方便，但持久化、选中态、外观与测试都要维护多份。
- 为搜索做独立索引和静态结果页：实现更快，但结果不能就地操作，容易与真实页面漂移。
- 扩大既有 RadiusScale/SizeScale 或改变界面密度：会破坏封闭阶梯；新尺寸只进入 Form、Settings、Editor 与 IconSizes。
