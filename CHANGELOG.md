# Changelog / 更新日志

All notable changes to **Mark Go Go** are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/), and versions now use [Calendar Versioning](https://calver.org/) (`YY.MMDD.R`) instead of Semantic Versioning; 0.8.0-rc.1 and earlier releases followed Semantic Versioning 2.0.0.

本项目所有重要变更均记录在此文件中。格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.0.0/)，版本号改用 [日期版本](https://calver.org/)（CalVer，`YY.MMDD.R`）而不再遵守语义化版本；`0.8.0-rc.1` 及以前的版本遵循语义化版本 2.0.0。

---

## [Unreleased]

## [27.0102.1] - 2027-01-02

本版新增基于 Ed25519 签名校验与二进制增量补丁的应用内更新（手动确认下载与退出原子替换重启，启动异常自动回滚），无需每次发版后手动下载 DMG。 This release adds Ed25519-signed in-app delta updates with manual download confirmation, atomic replace-on-quit relaunch, and automatic rollback on startup failure.

### 新增 · Added

- **应用内签名更新（#451）**：启动后在后台静默检查 GitHub Release 上的签名更新清单（可在 `Settings → Updates` 关闭自动检查），发现新版时仅做轻量提示而不自动下载；在 `Settings → Updates`、`Mark Go Go → Check for Updates…` 应用菜单或 `⌘K` 命令栏中可查看版本更新说明、手动确认下载（优先走 `bsdiff` 增量补丁，失败自动回退整包 `.tar.gz`），并在退出时原子替换应用包重启，若新版首屏启动前异常退出则自动回滚至上一版本。 Adds signed in-app updates that quietly check GitHub Releases after launch without auto-downloading, letting you review release notes and trigger delta-first downloads and atomic restart-to-update from `Settings → Updates`, the `Mark Go Go → Check for Updates…` menu item, or the `⌘K` Command Bar, with automatic rollback if a new build fails before showing its first window.

### 工程 · Engineering

- **更新密钥与发版校验链路（#451）**：新增 `scripts/setup-updater.sh` 生成与校验独立的 Ed25519 更新签名密钥，扩展 `scripts/release-check.sh` 与 `.github/workflows/release.yml` 对 `.dmg`、热更归档 `.tar.gz` 及 `update-darwin-arm64.json` 清单（版本号、归档尺寸与 Ed25519 签名）做发版校验与产物归档。 Adds `scripts/setup-updater.sh` for Ed25519 update key setup and extends `scripts/release-check.sh` and `.github/workflows/release.yml` to validate and archive `.dmg`, signed `.tar.gz` bundles, `*.delta` patches, and `update-darwin-arm64.json`.

## [27.0101.1] - 2027-01-01

本版把文档视图升级为 `Read / Edit / Source / GenUI` 并新增专注聚光阅读模式（Focus Mode），加固 GenUI 的表单校验、命名参数、模板、`@Where` 与窄窗布局，并修复编辑/阅读视图跨段拖选抖动与长文档多表格缩放错位。 This release upgrades document views to `Read / Edit / Source / GenUI` with a Focus Spotlight reading mode, hardens GenUI with `@Submit` validation, named arguments, templates, `@Where`, and narrow-window layouts, and fixes cross-paragraph drag-selection jitter and multi-table resize alignment drift.

### 新增 · Added

- **阅读视图与专注聚光模式（#449）**：文档视图栏重构为 `Read | Edit | Source | GenUI`（兼容已有视图偏好与会话记录），新增无闪烁光标、防误触只读但保留划选跟读与复制的 `Read` 视图，以及 `⌘⇧F` 专注聚光模式（纸色半透明蒙版柔化周围内容、快速滚动自动减淡并在停滚 180 ms 后恢复，支持选区包络、点击固定、`Esc` 解除、7 pt 迟滞悬停跟随，以及 `Paragraph | Sentence` 跨软换行聚光粒度设置）。 Renames document views to `Read | Edit | Source | GenUI` with full preference and session compatibility, adding a caret-free read-only `Read` view that preserves drag-selection follow-along and copy, plus a `⌘⇧F` Focus Spotlight mode (`Paper` scrim with scroll-time lift, selection envelope, click-to-pin with `Esc` unpin, 7 pt hover hysteresis, and `Paragraph | Sentence` scope across soft wraps).
- **GenUI 表单提交校验（#445）**：新增 `@Submit(action)`，写入前先按最近一层 `Form` 的字段 `rules` 校验，任一字段无效时整组动作都不执行并显示字段错误；取消、返回、编辑、暂存和重置按钮仍用普通 `@Set`，不受影响。 GenUI adds `@Submit(action)`, which validates the nearest Form's field rules before any write and blocks the whole action on error, while cancel, back, edit, draft and reset buttons keep using plain `@Set`.
- **GenUI 命名参数、模板与 `@Where`（#445）**：语句可按名字传可选参数（如 `Title("Plan", size: "xl")`），可定义不递归的小模板复用重复块，`@Where(list, "x", condition)` 按条件筛选列表，让表格、统计和图表共用同一份派生数据。 GenUI statements accept named optional arguments, non-recursive templates for repeated blocks, and `@Where(list, "x", condition)` so tables, totals and charts can share one derived dataset.

### 改进 · Changed

- **GenUI 生成校验、本地整理与自修复（#445）**：内置生成与外部 Agent 的 MCP `write_genui_view` 在保存校验前统一先做确定性的本地整理（裸声明 `$variable` 补 `$`、纯常量 `$state` 折叠为字面量、仅锚定语法诊断的小幅分隔符与逗号修整、把明显的无保护 `Form` 提交按钮包进 `@Submit`），不做宽泛搜索式分隔符修复。语法错误、非字面量状态默认值、计算失败、非法动作或越界 `@Submit`、空根节点、缺失 `Source` 与超限错误会硬拒收；除表格单元格 `Source` 降级与轻微样式回退外的降级报告视为阻塞性诊断，内置生成中最多触发一次只带最相关诊断的单调自修复，若修复失败、超时或未严格更好则保留原本已通过硬门禁的候选。MCP `write_genui_view` 直接按硬门禁校验落盘，不触发修复轮。已保存视图照常打开不重跑门禁，局部更新（`updateComponents`）豁免未触碰语句上的既有问题。 Before saving, both built-in generation and MCP `write_genui_view` run deterministic local canonicalization (bare declared `$variable` fixes, constant `$state` folding, syntax-diagnostic-anchored minor delimiter/comma tidying without broad search repair, and wrapping obvious unguarded `Form` commit buttons in `@Submit`). Hard gates reject syntax errors, non-literal state defaults, calculation failures, malformed actions or `@Submit`, empty roots, missing `Source` entries and excess faults; degraded reports other than table-cell `Source` fallbacks and minor cosmetic style fallbacks count as blocking diagnostics and trigger at most one monotonic repair turn in built-in generation, falling back to the original valid candidate if repair fails, times out or does not improve it. MCP `write_genui_view` enforces the hard gates directly without a repair turn. Already-saved views open without re-gating, and `updateComponents` partial updates exempt pre-existing issues on untouched statements.
- **GenUI 窄窗布局（#445）**：容器子项不再超出父容器，并排的弹性列在窄窗下自动上下排列，`SegmentedControl` 放不下时换成多行等宽网格，按钮工具行自动换行；720 pt 桌面宽度下 KPI 列保持并排。 GenUI narrow layouts keep children inside their containers, stack side-by-side flex columns, wrap SegmentedControl into an even grid and wrap button rows, while KPI columns stay side by side at 720 pt.
- **GenUI 控件（#445）**：日期未选时显示未选择，滑杆读数与步长一致，动态输入框更新标签和必填标识时保留焦点与光标，表格在窄窗中可横向滚动且行内按钮可点。 GenUI controls show an unselected date as empty, keep slider readouts on step, preserve focus and caret when dynamic fields change labels, and keep wide tables scrollable with clickable row buttons.

### 修复 · Fixes

- **编辑与阅读视图跨段拖选抖动（#449）**：修复跨段间空行与 `Above`/`Below` 间距块拖选提前跳入相邻标题或段落的问题，消除空分隔行游离窄药丸与非空拖选闪烁光标，将 stand-in 块选区收敛至阅读列宽度并修复末行 `heights.lineAt` 边界，表格跨格拖选改用静默同步避免外层滚屏，范围拖选扫过标题时不再抖动折叠三角。 Fixes drag-selection jumps across blank lines and `Above`/`Below` block spacers, suppresses detached empty-line pills and mid-drag carets, constrains stand-in selection highlights to the reading column with a last-line `heights.lineAt` fix, syncs table-cell drag selections silently without outer scroll jumps, and keeps heading fold chevrons stable during range drags.
- **长文档多表格连续缩放左对齐与折行高度漂移（#449）**：Markdown 表格固定与正文阅读列左对齐，改用响应式 `ReadingWidth` 跟随停靠侧栏与研究面板后的实际容器列宽，新增 `FitWidth` 让单元格在 `ContentSize` 阶段一次测准折行高度并移除粘性 `MinHeight` 与 2 帧重排竞态，列宽变化时同步失效离屏块高度并去重同格指针移动刷新。 Keeps Markdown tables flush left with body prose using container-aware `ReadingWidth` across docked panels, measures wrapped cell heights deterministically via `FitWidth` in `ContentSize` without sticky `MinHeight` or two-frame refit races, invalidates off-screen block heights on width changes, and deduplicates same-cell pointer-move refreshes.
- **Popover 触发按钮带动作时弹层打不开（#445）**：触发按钮先执行自身动作再切换弹层；`@Submit` 校验未通过或按钮禁用时两者都不发生。 Popover trigger buttons with an action now run it and then toggle the popover; neither happens when the button is disabled or its `@Submit` validation fails.

## [26.1226.1] - 2026-12-26

从本版起改用日期版本号（YY.MMDD.R），不再区分候选版与正式版。本版重点改进 GenUI 的来源定位、局部调整与阅读排版，升级 Preview 篇首高清题图、阅读列位置、等宽数字与字体，并修复多处启动与动态样式崩溃。 Starting with this release, Mark Go Go uses calendar versions (YY.MMDD.R) and ships every release as stable with no release candidates. This release focuses on GenUI source targeting, local refine and reading layout, upgrades Preview opening artwork, reading column offset, tabular figures and fonts, and fixes several launch and dynamic-style crashes.

### 新增 · Added

- **GenUI 局部调整与原文刷新分离（#383）**：卡片入口改为 `Adjust…`，可选中要替换的语句块并写一次性指令（不覆盖整页请求或写进未发送草稿），来源已变的卡片提供一键 `Refresh`；补丁经校验与原子合并落盘，若生成期间原文相关章节又被修改则拒绝写入。 GenUI separates local refine from source refresh: Adjust… targets selected blocks with a one-off instruction that never overwrites the document prompt or unsent drafts, stale cards get a one-click Refresh, and validated patches merge atomically only if the underlying source sections did not change mid-run.
- **GenUI 预览交接保留阅读状态（#378）**：流式预览与正式提交复用同一阅读树与滚动状态，兼容的控件修改会迁移到新视图，选项失效或类型变化重置时给出就近提示；从来源跳去原文再返回 GenUI 时保留阅读位置与回跳目标。 GenUI preview handoff keeps the same reading tree and scroll state across commit, migrating compatible control edits and showing an inline notice when a control resets; jumping to Markdown and back preserves reading position and return target.
- **GenUI 来源精确摘录与锚点定位（#387、#430）**：摘录预览与 `Open in Markdown` 共用定位逻辑，按章节哈希、标题与原句定位，唯一命中时摘录围绕目标句并精确跳转，多处命中列出候选；来源还支持可选原文锚点（节内逐字摘录或从 1 计数的 `{table,row,col}` 表格单元格坐标），让同一公式里的不同操作数分别跳回各自单元格。 Source excerpts and Open in Markdown share one locator scoped by section hash, heading and quote, centering the excerpt and jumping exactly on a unique match or listing candidates on multiple matches; optional source anchors (verbatim section text or 1-based table/row/column coordinates) let separate operands jump to their own table cells.

### 改进 · Changed

- **GenUI 阅读视图随编辑器字号缩放（#429）**：已打开的阅读视图和生成预览订阅编辑器字号，以 16 pt 为基准等比缩放正文、标题、表格、图表与控件标签，并按新字号重测表格列宽和坐标轴标签密度。 GenUI reading views scale proportionally with the editor font size relative to a 16 pt baseline and reflow immediately, remeasuring table columns and chart axis labels.
- **GenUI 阅读流排版（#390）**：普通正文、单段说明与引文的来源块去框进入阅读流，单个表格、分段控件或图片不再外套卡片；表格数字列（含带单位数值、Popover 包装与缺值占位）右对齐，无框来源的悬停操作栏收在块尾。 GenUI reading flow drops frames around plain prose and quotes and removes outer cards around lone tables, segmented controls and images; numeric table columns right-align, and borderless source action bars sit in a compact footer.
- **GenUI 默认思考级别与生成提示（#392、#396、#414）**：用户未显式选择且模型支持时，ACP GenUI 默认使用 `medium` 思考级别（显式选择与模型 ID 自带 effort 优先）；提示要求第一句直接给出有出处的答案，简单查找题不加探索控件，派生数字在 Popover 内给出公式与操作数出处，Table 单元格内不放 Source。 When no effort is chosen explicitly and the model supports it, ACP GenUI defaults to medium effort (explicit settings and model-ID effort win); generation prompts ask for a sourced answer in the first sentence, omit exploration controls for simple lookups, put formulas and operand Sources inside Popovers for derived numbers, and keep Source out of Table cells.
- **核对比较只用表格（#431）**：删除比较场景里「加列即豁免重复」的规则，可核对的比较统一用表格呈现、不再与柱图重复，同时明确单元格浮层内用 `Source(...)` 引用操作数。 Verifiable comparisons now use tables only without the column-addition exemption, avoiding duplicate charts alongside tables, and prompts explicitly put operand Sources inside cell Popovers.
- **GenUI 静态 Grid 自适应列数（#402）**：List、Table 单元格、Flashcard 与 Popover 内的静态 Grid 支持 `minChildWidth` 并按容器宽度调整列数，孤立尾卡跨全宽，避免窄容器把卡片挤成窄列。 Static Grids inside List, Table cells, Flashcards and Popovers honor `minChildWidth` and adapt column count to container width, with an orphan trailing card spanning full width.
- **Preview 篇首高清题图（#405、#413）**：篇首题图改用随包高清大图（30 张 1672×941，丁火 1536×864）替代拉大的 640×360 缩略图，最多缓存 2 张、后台解码不阻塞缩略图；修复重复请求误取消在途高清解码的问题，并只在文档有合格篇首 H1 时请求高清图。 Preview opening artwork now loads bundled high-resolution plates instead of stretching 640×360 thumbnails, caches at most two decoded images off the thumbnail worker, deduplicates repeat requests without cancelling in-flight decodes, and only requests the high-resolution image when the document has an eligible opening H1.
- **Preview 阅读列随停靠左移（#427、#432）**：非内嵌 Preview 的阅读列按左右停靠宽度自适应左移，偏移取 60 pt 上限、剩余空间 20% 与左右停靠占用正差 25% 的最小值，保持 624 pt 默认阅读列宽与双侧停靠不偏移。 Non-embedded Preview shifts its reading column left according to docked sidebars by the minimum of a 60 pt cap, 20% of spare space and 25% of the positive left/right dock asymmetry, keeping the 624 pt column width and zero offset with symmetric docks.
- **Preview 标题字距与表格等宽数字（#403、#404）**：普通 Preview 的 H1/H2 字距透传到原生编辑器，塑形、测宽、换行与绘制一致生效；表格中正文确认的数值列使用等宽数字（`tnum`），金额、百分比与计数上下对齐且不改动原文或对齐设置。 Preview H1/H2 letter spacing now reaches native shaping, measurement, wrapping and painting, and table columns identified as numeric from body rows render with tabular figures (`tnum`) for aligned amounts and counts without changing source text or alignment.
- **字体补全与中文回退（#428、#433）**：补齐 IBM Plex Mono 真斜体 400 与粗体 700 并更新 OFL 许可声明，等宽文本的斜体和粗体使用真实字形；macOS 原生界面中文优先回退系统 PingFang SC，避免本机装有 IBM Plex Sans SC 时不同 Mac 显示不一致，macOS 安装包不新增中文字体。 Bundled IBM Plex Mono gains true Italic 400 and Bold 700 with updated OFL notices so monospace italic and bold use real glyphs, and native Chinese text on macOS prefers system PingFang SC so Macs with a local IBM Plex Sans SC install render identically without bundling another CJK font.
- **可变 Inter 字体兼容（#418）**：字体目录只带可变 Inter 时仍保留 `Inter Display` 注册名，避免引用 Display 字族的场景缺字。 Font registration keeps the `Inter Display` family name available when a bundle only ships variable Inter.

### 修复 · Fixes

- **Finder/Dock 启动授权与生成卡住（#393）**：发布构建可用固定自签名证书（`Mark Go Go Local Signing`）签名，首次选定后端时才请求文稿与下载访问，未选后端的首次启动不弹授权框，GenUI 设置提供完全磁盘访问入口；ACP 后端 90 秒无模型活动提前失败并保留 Retry。 Fixes Finder/Dock launches stalling on generation and re-prompting for folders: release builds can use a stable local signing identity, folder access is requested only after a backend is first chosen, Settings links to Full Disk Access, and ACP generation fails early with Retry after 90 s without model activity.
- **启动与动态样式崩溃（#420、#423）**：修复 Research 停靠恢复工作区切换主题、来源卡片悬停、弹窗宽度与编辑器反馈等场景在窗口作用域外重算动态样式引发的 panic，并加入 AST 守护检查。 Fixes startup and runtime panics caused by recomputing dynamic styles outside a window scope (docked Research restore with theme changes, source card hover, dialog widths and editor copy feedback), guarded by a new AST check.
- **篇首题图每帧重绘与外部编辑被吞（#410）**：只读几何、版本与选区查询不再触发编辑器重新布局和持续请求绘制，修复外部 `Buffer.Edit`/`Reload`/`Apply` 被版本去重吞掉更新的问题；题图绘制改用视口短路粗筛，避免折叠长 H1 滚动时误裁底部渐隐带，表格组合输入的光标同步也更稳定。 Read-only geometry, version and selection queries no longer trigger relayout or continuous frame requests, external buffer edits and reloads are no longer swallowed by version deduplication, opening artwork uses viewport bounds culling without cropping its bottom fade under deep folds, and table composition cursor sync is fixed.
- **窄窗断点与多行表格列宽（#412、#415）**：窗口跨过 640 pt 窄窗断点时及时刷新编辑区顶边距；含 `<br>` 换行的表格单元格按最宽一行估算最小列宽。 Crossing the 640 pt narrow-window breakpoint now refreshes editor top margins, and table cells with `<br>` line breaks size their minimum column width from the widest line.
- **后台 GenUI 更新不再重建当前面板（#386、#395）**：后台文档的视图回包、生成开始与结束状态变化不再整棵重建当前阅读面板的控件树，保留输入框焦点与滚动位置；未展开分支或隐藏 Tab 中的调整目标不会被误清。 Background document view deliveries and generation start/finish transitions no longer rebuild the active GenUI panel tree or steal composer focus and scroll, and refine targets hidden in collapsed branches or unselected tabs are no longer cleared.
- **流式预览与表格单元格 Source 容错（#388、#397、#398）**：流式预览帧使用独立会话，不再在正式提交前提前改写阅读器默认值或重置已编辑控件；修复表格单元格 Popover 内的 Source 显示为未知组件的问题，而误直接写在单元格里的 Source 改为只画内容并记入降级记录，不再让整次生成失败。 Streaming preview frames build with their own session so they cannot mutate reader defaults or edits before commit; Source inside a cell Popover renders and links to its excerpt again, and a Source placed directly in a Table cell degrades to its children with a validation notice instead of failing the whole generation.
- **返回焦点与导航索引覆盖（#417、#425）**：用键盘或辅助功能从来源打开原文再返回 GenUI 时焦点回到原来源按钮（窄窗折叠时回到合并入口）；修复异步文档索引的旧文本回调在 `Flush` 后覆盖导航标题与摘要的竞态。 Returning from Markdown to GenUI via keyboard or assistive technology restores focus to the originating source button (or the collapsed fold entry on narrow windows), and stale async index callbacks can no longer overwrite navigation titles and summaries after `Flush`.

### 工程 · Engineering

- **CI 提速与任务命名（#382、#385）**：macOS job 从 6 个并发压到 1 个、总 job 从 17 个降到 9 个，改用单机多进程分片与更完整的 Go 构建缓存键，消除 macOS runner 排队取消；macOS 检查改名为 `macOS (pre-merge + race)` 以匹配实际任务。 CI cuts macOS jobs from six concurrent runners to one and total jobs from 17 to 9, using in-process sharding and fuller Go cache keys to avoid macOS runner queue cancellations, and renames the macOS check to `macOS (pre-merge + race)`.
- **评测工具与测试加固（#411、#416、#419）**：新增 `scripts/readbench` 六题交错评测驱动（默认只列计划，`--live` 才启动带独立私有身份的隔离实例并用原生自动化与 Go 追踪记录）；补上标题字距惰性测宽守护，加固查找题省略控件、表格出处 Popover 与来源刷新提示测试。 Adds `scripts/readbench`, a six-question interleaved benchmark driver that only lists plans unless `--live` is passed and then runs isolated private-identity instances via native automation and Go tracing, plus lazy letter-spacing measurement guards and tighter GenUI prompt tests.
- **显式阶段枚举重构（#440、#441、#442、#443）**：异步操作、Feynman 输入框门控、GenUI Timer 与预览跳转滚动的多布尔组合收敛为单一阶段枚举，消除非法状态组合，外部行为不变。 Replaces multi-flag booleans in AsyncOperation, Feynman composer gating, the GenUI Timer and reveal-scroll settling with explicit phase enums without changing user-visible behavior.

## [0.8.0-rc.1] - 2026-12-14

0.8.0 的第一个候选版：底层框架从 MyGo v0.11.1 升级到 v1.0.0-beta.12，原生界面改为保留式、基于信号的渲染。0.8.0 正式版等 MyGo 1.0 正式发布后再出。 The first 0.8.0 release candidate moves the vendored MyGo from v0.11.1 to v1.0.0-beta.12, so the native interface now renders as a retained, signal-based UI. The 0.8.0 stable release waits for MyGo 1.0 final.

### 底层框架 · Framework

- **MyGo v1.0.0-beta.12（#371）**：Shell、窗口、编辑器、Feynman、GenUI、审阅与 AI 面板、Portrait 组件和导出全部迁移到保留式界面；界面状态改为信号驱动，静止时不再每帧重建界面。本地补丁（文档组与工作区生命周期、菜单键盘来源、ProMotion 帧步调、编辑器精确源码与阅读列等）全部在 v1.0.0-beta.12 上重放，并保留上游自己的测试守护补丁后的代码。 Shell, windows, editor, Feynman, GenUI, review and AI panels, Portrait components and export move to the retained UI; interface state is signal-driven and idle frames no longer rebuild the view. Local MyGo patches are replayed on v1.0.0-beta.12, and upstream's own tests now run against the patched code.
- **全局状态清理（#372）**：32 套外观令牌改为按需构建；去掉进程级缓存与冻结在默认浅色外观的全局变量，GenUI、审阅面板的颜色随窗口外观与 Space 变化；导出偏好变化改为按窗口回调；菜单是否由键盘触发改为显式参数传递。 Look tokens are built on demand; process-wide caches and globals frozen to the default light look are gone, so GenUI and review colors follow the window's appearance and Space; export preference changes become a per-window callback, and keyboard menu activation is passed explicitly.

- **Shell 状态显式化（#374）**：设置面板、对话框、从 Home 进入工作区的过渡、布景淡入淡出、源码焦点与命令栏各自改为一个显式状态和一个转换函数，不再由分散的布尔值与计数信号拼出；重新挂载时释放旧的监听，挂载前投递的回调在卸载后不再执行；生产代码不再含测试专用分支。 Settings, dialogs, the Home-to-workspace transition, scenery fades, source focus and the command bar each become one explicit state with one transition function instead of scattered flags and counter signals; remounting disposes the old watches, callbacks posted before an unmount no longer run, and production code no longer carries test-only branches.

### 修复 · Fixes

- **Settings 返回按钮的提示不再遮挡窗口按钮（#375）**：用键盘打开 Settings 时，"Close settings" 提示原本盖住左上角红绿灯，0.7.0 起即存在；锚定在标题栏附近的浮层现在避开窗口按钮。 The "Close settings" tooltip no longer covers the traffic lights when Settings opens from the keyboard (present since 0.7.0); anchored layers near the title bar now avoid the window controls.
- **GenUI 深色模式（#371、#372）**：分段控件的阴影与图表、强调色在深色模式和非默认 Space 下使用对应的令牌。 GenUI segmented controls, charts and accent inks use the matching tokens in dark mode and non-default Spaces.
- **预览图片（#372）**：图片加载完成前关闭文档或窗口不再向已关闭的窗口投递，首次加载未挂载时的图片之后也会显示。 Preview images no longer post to a closed window and still appear when their first load started unmounted.

### 工程 · Engineering

- **测试提速（#373）**：日常快速检查（`scripts/verify.sh fast`）的 nativeui 从约 28 秒降到约 9 秒；`go test -race ./...` 在默认 10 分钟超时内完成；整窗像素与对比度测试移到不带 race 的 `premerge`，CI 在 Linux 与 macOS 上都运行；去掉依赖墙钟的等待。 The everyday fast check for nativeui drops from about 28 s to about 9 s, `go test -race ./...` finishes within the default timeout, whole-window pixel and contrast tests move to a non-race `premerge` job on Linux and macOS, and wall-clock waits are replaced by condition waits.
- **不再构建 Windows（#371）**：pirpc 限定 unix，移除 Pandoc 的 Windows 安装路径；应用此前已不支持 Windows。 pirpc is unix-only and the Windows Pandoc install path is removed; the app already did not support Windows.

## [0.7.0] - 2026-12-05

0.7.0 正式版，包含下方 [0.7.0-rc.2]、[0.7.0-rc.1] 与 [0.6.5-rc.1] 的全部内容；在 rc.2 之后完成拟物界面收尾、临界阻尼弹簧动效与多处渲染和交互性能优化。 The 0.7.0 stable release includes everything in 0.7.0-rc.2, 0.7.0-rc.1 and 0.6.5-rc.1 below, plus the post-rc.2 layout polish, critically damped spring motion, and rendering/interaction performance improvements.

### 界面与动效 · Interface and motion

- **Settings 导航、双侧栏与欢迎页收尾（#369）**：Settings 标题行左对齐置于独立红绿灯安全带下方，放宽导航行距与上下留白；移除侧栏图标贴纸、Files / Outline 上方横线与侧栏和编辑区之间的多余竖线；插件详情页建立三层层级并加宽二级侧栏（216 pt）避免 `Models & Providers` 截断；欢迎页右上角搜索与设置按钮对齐内容边界。 Settings gains dedicated traffic-light clearance and roomier rail rhythm, redundant sidebar dividers and icon stickers are removed, plugin detail pages gain a three-tier hierarchy with a wider 216 pt sub-rail, and the welcome toolbar aligns to the stage edge.
- **临界阻尼弹簧与零抖动交互（#369）**：控件、侧栏与单树行连续性改用临界阻尼弹簧与柔和悬停；弹层改为无缩放清晰入场与平滑淡出，修复 Feynman 弹层打开中间态发灰、按键/分段控件按压与悬停残影、胶囊遮挡文字、`RowHover` 按下白闪以及列表整层蒙版；补齐遮罩点击、键盘门控、滚动揭示与彩带边界处理。 Controls and single-tree sidebar/row continuity adopt critically damped springs and softer hover; popovers enter crisply without scaling and fade out cleanly, fixing Feynman mid-transition greying, press-hover ghosting, capsule text occlusion, row press flashes, and overlay edge cases.

### 性能与帧率 · Performance and frame pacing

- **macOS 原生帧步调与 ProMotion**：vendored MyGo 改为由 `targetTimestamp` 驱动 macOS 帧步调，启用 ProMotion `CAFrameRateRange` 与 Metal `afterMinimumDuration`，并加入场景脏区追踪以降低静止和动画帧开销。 Vendored MyGo drives macOS frame pacing from `targetTimestamp`, enables ProMotion `CAFrameRateRange` and Metal `afterMinimumDuration`, and tracks scene damage.
- **编辑器、列表与热路径减负**：Markdown 源码改为增量语法高亮并缓存 `SelectionUTF16`、去掉模糊过渡；文件树与 Feynman 模型选择器虚拟化，Feynman 设置页并行并缓存 CLI 查询与聊天 Markdown 选项；精简绘制热路径与静止帧分配，屏蔽隐藏视图的重复构建。 Incremental Markdown highlighting with cached `SelectionUTF16`, virtualized sidebar/model lists, parallelized cached Feynman settings CLI queries, view gating, and hot-path allocation cuts.

### 文档与工程 · Documentation and engineering

- **README 与 Agent Skills 整理（#368）**：中英文 README 改为更平实的说明；技能目录统一迁至 `.agents/skills`。 The Chinese and English READMEs are rewritten in plainer prose, and agent skills move under `.agents/skills`.

## [0.7.0-rc.2] - 2026-12-05

0.7.0 的第二个候选版：底层框架升级到 MyGo v0.11.1，依赖就绪状态与设置页按信息呈现原则重做。 The second 0.7.0 release candidate moves to MyGo v0.11.1 and reworks dependency readiness and the settings pages around the information principles.

### 工作区与侧栏 · Workspace and sidebar

- **可继续的 Home 页（#273、#275）**：Home 成为独立页面，有可继续的工作时 Resume 是唯一主按钮，恢复此前工作区与研究抽屉；从 Home 进入同一 Space 的工作区时，图版在底层淡出成目标布景，文档首帧即按最终位置落位。 Home becomes its own page with Resume as the single primary action, and entering a workspace from Home fades the plate into that Space's scenery.
- **打开的文件夹留在工作区（#270）**：打开没有活动文档的文件夹时显示 Files、目录名与 New Document，不再退回摄影封面。 An opened folder with no active document stays on the workspace page.
- **工作区与 Settings 各自的版面宽度（#272）**：普通设置表单最宽 880 点，Appearance 画廊最宽 720 点，与文档纸页互不影响。 Settings forms and the Appearance gallery get their own maximum widths.
- **侧栏打开文档区固定视口（#271）**：上方 Open Documents 按窗口可用高度使用固定行数滚动视口，打开、关闭、切换和指针离开 Files 都不再改变与 Files 的分界；从 Files 选择时保留滚动位置，命令栏、Ctrl+Tab 与上区键盘导航只做最小 reveal。 The open-documents list keeps a stable viewport, and only command, Control-Tab, and in-list keyboard navigation scroll a hidden tab into view.
- **侧栏打开文档 / Files 分界可调（#276）**：分界可拖动、可用键盘调整、双击复位到 #271 的默认容量，位置作为 `mgo.sidebarSplit` 应用级偏好保存；新窗口和重启沿用，已打开的其他窗口保留各自布局，窗口变矮只约束显示高度。 The open-documents / Files split is resizable, resets to the default viewport, and is remembered as an app preference.
- **Feynman 对话「回到最新」（#176）**：离开对话底部且有新内容时出现 `Jump to latest`，点击或键盘触发后回到底部并恢复跟随。 Feynman chat shows Jump to latest when new content arrives while you read above the bottom.

### 依赖就绪与设置 · Dependency readiness and settings

- **统一的依赖就绪判断（#294，[ADR 0023](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0023-zero-dependency-and-readiness.md)）**：Feynman、GenUI 后端与 Pandoc 共用可执行文件查找和就绪状态；缺少依赖时不显示无法使用的输入框，只给出下一步。 Feynman, the GenUI backends and Pandoc share executable lookup and readiness, and a missing dependency shows the next step instead of an unusable composer.
- **Setup 卡片（#296、#299、#325）**：Feynman 与 GenUI 缺依赖时，设置页页首按步骤给出安装、读取模型、登录与生成；每步是状态、标题、一行说明、同一行的操作与紧跟的结果，找过的目录与自检命令收进默认折叠的诊断。GenUI 后端改为 2×2 卡片，设置按 Backend、Connection、Generation、Advanced 分组。 Feynman and GenUI setup pages walk through install, models, sign-in and generation step by step, and GenUI backends are four cards.
- **就绪状态与反馈（#289、#295、#297、#298、#319、#320、#321、#322、#326、#337、#341）**：没有后端时 GenUI 保持未设置；Feynman 按模型列表判断就绪并在 Check again 后重连；输入被阻止时说明原因；缺 CLI 时去掉无效的 Connect、Write a request 与 Add provider；切换后端时清除上一个后端的结果；Plugins 列表的卡片显示并朗读就绪状态。 Readiness is judged from what each dependency actually reports, dead actions are removed, and plugin cards show and announce their status.
- **信息呈现原则（#323–#325）**：设置页与插件页按八条原则重排：前台只写结论和下一步，原始报错、搜索目录与自检命令收进折叠的诊断；同一屏不重复同一个操作或缺失原因；重试后结论不变时才显示时间。 Settings follow eight information principles: conclusions and next steps up front, raw errors and search paths behind collapsed diagnostics, no repeats on one screen, and a time only when a retry gives the same result.
- **Pandoc 安装提示（#351）**：缺少 Pandoc 时按平台给出安装方式并附下载页。 A missing Pandoc comes with per-platform install guidance.
- **`markgogo doctor` 与诊断复制（#304）**：命令行 `markgogo doctor [--only <依赖>]` 与 Settings / Diagnostics 的 Copy diagnostics 输出同一份就绪报告，路径中的用户目录已脱敏；报告附带最近一次崩溃日志的元数据（#355）。 `markgogo doctor` and Copy diagnostics produce the same redacted readiness report, now with crash log metadata.

### 检查点 · Checkpoints

- **差异统计与去重（#301、#302、#303）**：检查点列表显示与当前正文的增删行数，相同时写 `Same as current`；正文未变时复用最新检查点；比较相同内容时显示空状态。 Checkpoints show their difference from the current text, reuse the newest checkpoint when nothing changed, and an identical comparison shows an empty state.

### 界面与材质 · Interface and materials

- **macOS 与 Windows 改用系统中文字体（#274，[ADR 0024](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0024-system-han-fonts.md)）**：两份包不再内嵌 IBM Plex Sans SC（24.13 MiB），汉字按苹方 PingFang SC（macOS）与微软雅黑 Microsoft YaHei UI（Windows）回退，Linux 仍随包携带并使用内嵌字体；字体栈三项统一为 Plex SC → 苹方 → 微软雅黑，HTML 导出同步。同一参数下 DMG 从 48.9 MB 降到 20.8 MB。 The macOS and Windows packages drop the bundled CJK typeface and fall back to PingFang SC and Microsoft YaHei UI, keeping IBM Plex Sans SC only on Linux and shrinking the DMG from 48.9 MB to 20.8 MB.
- **按钮提示（#353）**：每个按钮的悬停提示只注册一次。 Button tooltips register once.

### 工程与可靠性 · Engineering and reliability

- **升级到 MyGo v0.11.1（#354、#355）**：整体替换 vendored 副本并重放本地补丁，文档控制器的写盘租约、取消退出恢复与改名后恢复路径对齐上游；文件监听增加轮询兜底。 The vendored MyGo moves to v0.11.1 with the local patches replayed, and file watching gains a polling fallback.
- **MyGo 补丁守护**：每个本地补丁都有编译或行为测试，整包替换时丢失补丁会让测试失败。 Every local MyGo patch is guarded by a compile or behaviour test.
- **不再测试 Windows**：去掉 Windows CI、交叉编译检查与实机验证；Windows 不是发布平台。 Windows is no longer tested or released.
- **规则改为测试与脚本**：仓库不变量、包导入边界、信息呈现原则 1、2、5、6、7 与发布前检查改为测试或脚本（`scripts/verify.sh fast`、`scripts/verify.sh scenes`、`scripts/release-check.sh`）；面向 agent 的长文档随之删除。 Repository rules, package boundaries, the information principles and the release checklist become tests and scripts, and the long agent-facing documents are removed.
- **测试稳定性（#254、#255）**：欢迎图版预取测试改用确定性同步；无窗口时 GenUI 的后台完成经绘制路径入队。 Welcome plate prefetch tests are deterministic, and GenUI background completions queue onto the draw path without a window.

## [0.7.0-rc.1] - 2026-11-30

0.7.0 的首个候选版，包含下方 [0.6.5-rc.1] 的全部内容；0.6.5 不再单独发布正式版。 The first 0.7.0 release candidate, including everything in 0.6.5-rc.1 below; 0.6.5 will not ship as a stable release.

### 五行十六境 · Wu Xing 16 Spaces

- **五行十六境与门槛摄影图版（#221–#228，[ADR 0021](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0021-wuxing-16-spaces-and-threshold-plates.md)）**：Space 由 8 个扩为 16 个，按五行 5 列矩阵排序，32 套浅深配色取自清洗后的五行 742 色表并全部通过 WCAG AA 契约；旧 8 槽的工作区按冻结映射自动迁移。Settings / Appearance 改为一屏看全的 5 列语义画廊；欢迎页最近工作区的色标按手选 Space 显示，并支持中文、拼音与阴阳极性搜索。无文档时的欢迎舞台改为「天头 + 图版 + 签条」，配 64 个离线 JPEG 摄影图版（`internal/plates` 懒加载缓存），布景与图版切换统一交叉淡入（`Motion.Scenery`），过渡中保持对比度。 Spaces grow from 8 to 16 in a five-column Wu Xing matrix with 32 WCAG AA light and dark palettes; old workspaces migrate automatically. Appearance shows all 16 at once, recent workspaces search by Chinese, pinyin, or polarity, and the empty welcome stage carries offline photographic plates with a shared scenery crossfade.
- **外观入口收拢（#234）**：侧栏底栏与欢迎页不再放 Space 与昼夜控件，外观只在 `Settings / Appearance` 与命令栏里切换。 Space and day/night controls leave the sidebar and welcome page; appearance is changed in Settings or the Command Bar.

### 界面与材质 · Interface and materials

- **Settings 改为整页（#230、#244）**：Settings 不再是模态弹窗，而是替换主窗口内容：导航坐在布景上，右侧复用文档纸页，每组一张卡片，去掉大块灰底。 Settings replaces the window content instead of opening a modal sheet: navigation on the scenery, one card per group on the document paper.
- **Settings 结构收敛（#231、#232、#233、#262）**：Feynman 与 GenUI 归入 `Settings / Plugins`，Feynman 详情页带六个二级分区，GenUI 后端改用一个 Select；AI Integration 收敛为 External Agents 的四项任务加 Advanced；只复述标题的行说明全部删除，原文保留为隐藏搜索词。 Feynman and GenUI move under Plugins, AI Integration becomes External Agents with four tasks, and descriptions that only restated a row title are gone while staying searchable.
- **半拟物材质角色（#242、#243）**：全应用只用一种卡片、一对主次按钮和两种选中胶囊；移除 `DangerOutline` 与灰底分组。欢迎页 Open Folder / New Document 改用主次按钮（#236）。 One card, one primary/secondary button pair, and two selection capsules across the app; the welcome actions use the primary and secondary buttons.
- **浅色磨砂与深色 Liquid Glass 成为默认外观（#259）**：浅色布景整体压深 6%，选中胶囊为磨砂白底加细描边与顶内高光；深色胶囊与浮层使用 MyGo 原生 Liquid Glass。减少透明度与高对比度下改为不透明回退，16 个深色 Space 在四种底色上全部通过对比度测试。 Light mode uses a frosted white selection capsule on slightly deeper scenery and dark mode uses MyGo's native Liquid Glass, with opaque fallbacks for Reduce Transparency and High Contrast.
- **多彩图标（#246）**：Settings 一级导航改用 20 pt 方形色块图标（`TileGlyph`），其余 30 个图标换成按调用方颜色着色的 Phosphor Duotone 双层矢量，未选中时不再漏出强调色。 Settings navigation gets square tile icons and 30 icons become caller-tinted Phosphor Duotone vectors.
- **侧栏单一选中胶囊（#261）**：同一文档只在 Open Documents 显示选中胶囊，Files 与筛选结果改为浅色回显（`Materials.Echo`）；只有在 Open Documents 内直接点击才滑动胶囊；在 Files 区域悬停或用键盘操作时冻结上方列表高度，点选文件不再把 Files 往下推。 The sidebar shows one selection capsule per document, echoes it quietly in Files, and no longer pushes Files down when a file opens.
- **间距与纵向节奏（#260）**：命令栏只显示整行，底部不再半切；弹出菜单行高 32、最小宽 220；Settings 顶部留白加大到 34。 The Command Bar fits whole rows, popup menus are roomier, and Settings has more top padding.

### 动效与反馈 · Motion and feedback

- **键盘触发的浮层首帧到位（#237）**：命令栏任何来源都不播开合动画；对话框与块编辑草稿由键盘打开时直接到位，指针打开时保留过渡。 Overlays opened from the keyboard appear in their final state; the Command Bar never animates open or closed.
- **保存、导出与加载反馈（#238）**：普通保存不再弹 Saved；导出失败改为 Alert；GenUI 本地加载在 300 ms 后才显示进度、至少保留 500 ms。 Plain saves are silent, export failures raise an Alert, and GenUI local loading shows progress only after 300 ms and keeps it for at least 500 ms.
- **Motion token 收口（#239）**：Hover 进入 Motion token，去掉手写曲线；GenUI 生成完成只保留光晕。 Hover timing joins the Motion tokens and GenUI completion keeps only the glow.
- **Feynman 拒绝原因（#257）**：Feynman 拒绝新请求时说明正在运行的是回复、会话更新还是切换会话。 Feynman says what is still running when it refuses a request.

### 工程与可靠性 · Engineering and reliability

- **显式状态机（#257）**：退出流程、Feynman 研究活动、GenUI 生成、欢迎图版加载、布景淡入、ACP 模型确认等改为带类型的阶段与转换方法，每个状态机都有转换表测试。 Implicit flag combinations become typed state machines with transition tests.
- **代码注释清理（#258，[ADR 0022](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0022-automation-and-platform-adapters.md)）**：决策类注释移入对应 ADR 的「代码层决定」一节，其余删除；`TestCommentRatchet` 阻止新增注释。 Decision comments move into the owning ADRs, the rest are deleted, and a ratchet test keeps them out.
- **CI 提速（#249）**：对比度测试独立分片，nativeui 竞态测试二进制只编译一次。 CI runs contrast tests on their own shards and compiles the nativeui race binary once.
- 修复设置页与反馈测试的竞态和超时，无原生窗口时窗口 Alert 改走绘制线程（#238）。 Settings and feedback test races are fixed, and window alerts queue onto the draw path when no native window exists.

## [0.6.5-rc.1] - 2026-11-27

### 界面与编辑 · Interface and editing

- **Preview 语义垂直节奏与纸面精修（#212，[ADR 0020](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0020-preview-vertical-rhythm-and-native-tables.md)）**：块间距离改由语义决定——段内折行为 `0`，紧凑列表相邻项 `6`，段落、松散列表项、代码块与表格外沿取阅读字号派生的 `ParagraphGap`（16 pt 下为 16），标题恢复“前大后小”的章节归属感；四个节奏档位与标题前后距全部随 15–18 阅读字号派生并登记在 `portrait.EditorTokens`。第 1 个结构空行保持普通可编辑空行（只压行高），第 2 个及以后仍为完整行高；源码无空行的紧凑列表与嵌套列表首项、标题前距差额改挂显式 `Above` Block，且排在标题折叠 Block 之前以免折叠三角上移；代码块底部 12 点由真实 `Below` Block 占位，上下纸色留白对称；分隔线高度随字号档位缩放，引用竖线声明宽与绘制宽统一为 3 点。 Preview gains a semantic vertical rhythm — zero within-paragraph wraps, 6 between tight list items, a size-derived paragraph gap elsewhere, front-heavy heading spacing — on the source blank lines themselves, with real blocks for the gaps no source line holds.
- **原生 Markdown 表格 P0–P2（#214、#215、#217、#218，[ADR 0020](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0020-preview-vertical-rhythm-and-native-tables.md)）**：表格四角圆角、发丝网格在左缘与正文对齐（左侧 16 点手柄槽探入页边距）、随当前五行 Space 染色的柔和表头与表头底分隔线（16 套浅深配色全部通过 WCAG AA 验算）、横向 8 / 纵向 4 内边距与统一净宽估高，横向溢出以渐隐遮罩收边；`third_party/mygo/ui/editor` 补上受控的行内左/中/右对齐补丁，GFM 列对齐（`b.Align`）首次真正渲染，绘制、光标、点击命中、选区与 IME 候选锚点共用同一行起点；列宽按文档内表格序号、列数与表头特征匹配恢复，改字重开不再丢列宽，结构编辑时显式迁移列宽数组；单元格改为 inline-only 视图以遵守 GFM 纯行内规范（`# x` / `- x` 不再被误解析为块级），支持格间 `Tab` / `⇧Tab` / 方向键导航与整行整列选区，`Backspace` 单步清空、复制输出 TSV；插行、插列、删行、删列、列对齐与末格 `Tab` 增行均以单区间最小字节替换改写原文，逐行保留原 CRLF/LF 并保证单步 Undo/Redo，配固定行/列手柄槽、悬停 `+` 插入钉与 Portrait 右键菜单。合并单元格、单元格底色、垂直对齐、多表头行与 sticky 表头明确不做。 Native Markdown tables reach P0–P2: hairline grid with four rounded corners aligned to the reading column, Wu Xing Space-tinted headers with a Space-accented bottom divider across all 16 WCAG AA palettes, real GFM column alignment through a vendored MyGo editor alignment patch, AST-order width persistence, inline-only cell fidelity with Tab/arrow navigation and selection, and minimal-byte GFM structural edits with an end-cell Tab append, handles, pins, and a context menu.
- **可折叠顶级标题的静默折叠三角（#216）**：展开态不再常驻标记，只在悬停或按下页边距命中区、`FocusVisible`、无 hover 设备或光标落在该标题行时绘制；按钮、热区、快捷键、Tab 顺序与标题布局均不变。 The fold chevron of a top-level collapsible heading now appears only when it is wanted.

### 导出与 GenUI · Export and GenUI

- **统一导出架构（[ADR 0019](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0019-export-architecture.md)）**：Markdown 与 GenUI 共用一套纯 Go 格式注册表（`internal/export`）。Markdown 可从 `File → Export ▸` 与命令栏导出 Standalone HTML、PDF，以及可选的 Pandoc DOCX、PPTX、EPUB、RTF、LaTeX；GenUI 从底部悬浮胶囊 `⋯` 导出当前视图的 HTML 与 PDF。Preferences 两个高频选项 `Include Reader Notes`、`Keep Dark Theme for PDF` 放在导出菜单底部，纸张大小与 `pandocPath` 放在 Settings / Export；缺少 Pandoc 或视图为 v1/v2 遗留时在打开保存框前即拦截。导出复用本地公式、Mermaid、代码高亮与当前五行 Space 主题，图片严格限定在文档目录内内联，不在导出进程发起外网抓取。 Markdown and GenUI export share one registry: HTML, PDF, and Pandoc DOCX/PPTX/EPUB/RTF/LaTeX, with Reader Notes and Keep Dark Theme for PDF options and a zero-dialog save path.
- **GenUI 界面状态收口（#213）**：设置卡片、底部悬浮命令胶囊与连续阅读卡片重做排版与状态；失败恢复只保留一个主入口——无旧视图时归内容区局部强调态，有旧视图时归命令胶囊，Details 弹层只展示诊断信息；按 `Failure.Kind` 分派缺 Agent、模型无效、认证失败与临时错误的恢复路径，空 `Kind` 安全回退。 GenUI settings cards, floating command pill, and continuous reading cards are polished, and a failure offers a single primary recovery action dispatched by failure kind.

### 测试与可靠性 · Tests and reliability

- **CI 与可靠性修复**：GenUI 卡片来源改为 handle 持有的所有者（`mygo vet` 通过），导出 Toast 队列移回绘制线程以消除数据竞争，PDF 菜单测试改为跨平台断言。 GenUI card owners are handle-backed for `mygo vet`, export toasts are queued on the draw thread, and the PDF menu test is cross-platform.

## [0.6.0] - 2026-11-25

### 界面与编辑 · Interface and editing

- **Arc 灵感空间架构与命令栏（[ADR 0013](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0013-arc-experiment-scenery-page-command-bar.md)）**：窗口改为彩色布景（Scenery）承载悬浮不透明纸页（Page），文档标签移至侧栏竖排，原三行顶栏收敛为纸页顶部单行；新增全局命令栏（`⌘K` / `⌘T`）统一搜索打开的文档、工作区文件、标题与全部命令；字体升级为 Inter / Inter Display / IBM Plex Mono / IBM Plex Sans SC；macOS 启用隐藏标题栏与窗口控件对齐。 Arc-inspired coloured scenery and floating paper page, vertical sidebar document tabs, single-row page bar, `⌘K`/`⌘T` Command Bar, Inter typography, and hidden macOS title bar.
- **五行八境（Wu Xing Spaces）与完整深色外观（[ADR 0014](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0014-wuxing-spaces-per-space-accent-and-dark-mode.md)）**：八个工作区 Space（Five Elements、Metal–Water、Wood–Fire、Earth、Metal、Wood、Water、Fire）各自拥有取自五行 742 色表的布景、纸页、强调色与语义色，提供完整的 System / Light / Dark 外观，16 套浅深配色全部通过 WCAG AA 对比度自动化契约校验。 Eight Wu Xing Spaces with per-Space WCAG AA accents and complete System / Light / Dark appearance.
- **统一设置中心（[ADR 0015](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0015-unified-settings-center.md)）**：新增 `⌘,` 统一设置中心，整合 General、Appearance、Editor、Shortcuts、Plugins、Diagnostics 以及 Feynman / GenUI 插件设置页，支持 `/` 实时搜索、深链直达与确认重置；侧栏与 Feynman / GenUI 面板收拢为高频入口与深链。 Unified Settings Center (`⌘,`) with live `/` search, deep links, and plugin-registered pages.
- **Portrait 2.0 升级与 65 项双轴 UI/UX 审查修复（[ADR 0012](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0012-portrait-2-coss-reference-and-contracts.md)）**：吸收 `cosscom/ui` 组件语义与状态矩阵，补齐破坏性确认弹窗、多文档关闭安全、发送失败草稿与纯附件无损互换恢复、原子提案撤销、高对比度焦点环与 1×/2× 发丝线、基于 inline AST 的 CJK 软换行复制、中文多行表格自适应行高、GenUI 卡片/横线宽度收敛，并移除侧栏文件行、文档标签与路径面包屑上遮挡视线的完整路径悬浮提示。 Portrait 2.0 component system and 65-item dual-axis UI/UX polish across data safety, contrast, typography, CJK wrapping/copy, Feynman draft recovery, and GenUI/Review surfaces.
- **侧栏点击、大纲定位与收放动效实机精修**：修复 Files 文件树鼠标按下即居中滚走导致首次点击失效的问题（仅键盘可见焦点自动滚入）；Outline 标题跳转改为顶部留白定位并等待冷开 Preview 文末表格测量收敛（残余位移 0 pt），同时提供持久化高亮、共享胶囊滑动与原生 macOS `AXSelected` / `AXSelectedRows` 语义；停靠侧栏指针收放加入 160 ms 平滑防挤压滑动并全程避让标题栏窗口控件，`⌘0` 保持单帧瞬切。 Fixed Files first-click scroll jump, added top-aligned Outline jumps with lazy EOF table convergence and native macOS `AXSelected`/`AXSelectedRows`, and animated docked sidebar pointer collapse/expand with titlebar clearance while keeping `⌘0` instant.
- 修复 Preview 标题折叠时被折叠段的残影叠在后文上、展开时后文先跳位再被遮罩盖住的问题：折叠与展开改为直接到位（#96）。 Heading folds and expansions in Preview now land at once (#96).
- **Preview 标题折叠标记（#202）**：折叠标记改为随标题字号缩放的圆角实心三角，展开朝下、收起朝右，点击行为与可访问名称不变。 The heading fold marker is now a rounded solid triangle that scales with the heading size.
- **命令栏与 Feynman Actions 的键盘行为（#175）**：`⌘K` 命令栏与 Feynman `/` Actions 共用选择移动、越界与提交逻辑；Actions 按钮打开后可直接用方向键与 Enter 选择，补全后光标停在命令末尾；Esc 按打开入口归还焦点，点击外部时焦点留在被点控件；无匹配时保持空态，Esc 后 Enter 发送原文。差异表见 [docs/command-keyboard-contract.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/command-keyboard-contract.md)。 The Command Bar and Feynman Actions share keyboard selection, return focus to where they were opened on Escape, and keep focus where the reader clicked.
- **GenUI 来源摘录预览（#177）**：悬停或键盘聚焦来源按钮时显示原文摘录（最多 600 字符），来源已改或缺失时显示状态而不显示旧内容；缺失来源可用 Tab 聚焦，窄窗内摘录可滚动；没有章节哈希的旧视图注明无法核验生成时的版本。 Hovering or focusing a GenUI source shows its excerpt, or its changed or missing state instead of stale text.

### GenUI 与 AI 集成 · GenUI and AI integration

- **GenUI 多后端与编排层拆分（[ADR 0018](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0018-genui-backends-and-orchestrator.md)）**：生成拆成协议无关的 Orchestrator 与 Runner，`Settings / GenUI` 提供 Codex、Antigravity、Custom ACP 的 2×2 后端卡片、状态点、`Test & Refresh` 与 Terminal 登录；命令与参数分开，Codex 以无参数的 `codex-acp` 启动，Antigravity 用 `agy acp`；模型与思考等级以 `configOptions` 为主路径、legacy 模型列表只在缺少 `model` 选项时兜底，选项以每次响应为准；`settings.json` 升到 `schemaVersion: 2`，v1 配置迁到 Antigravity；Finder 启动也能找到 fnm/nvm/volta/bun 安装的命令。 GenUI gains protocol-neutral orchestration with per-backend settings, Codex and Custom ACP backends, declared-option model/effort selection, `Probe`/`ListModels`, settings v2 migration, and Finder-safe executable discovery.
- **GenUI 插件开关（#192）**：`Settings / Plugins` 新增 GenUI 开关，缺省开启，仅显式关闭时生效；偏好跨窗口同步并在重启后保留。关闭后工具栏不再提供 GenUI，快捷键、已保存视图模式与窗口恢复都无法进入，正在显示 GenUI 的文档回到 `Preview`，进行中的生成被取消且视图监听解除，已保存视图仍在重新开启后读取。启用中的插件若有自己的设置页，Plugins 行显示 `Configure →` 深链。 GenUI becomes an optional plugin switch in Settings / Plugins, on by default, falling back to Preview with generation cancelled and watching stopped while off.
- **Pi 后端（#194，[ADR 0018](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0018-genui-backends-and-orchestrator.md)）**：GenUI 新增 Pi 后端，直接连接 `pi --mode rpc`，每次生成启动新进程并加载随应用分发的守卫扩展，读取限于本次生成的临时目录、写入限于其 `out.json`；守卫未确认加载时不生成。Pi 的 RPC 层与 Feynman 共用。 A Pi GenUI backend talks to `pi --mode rpc` with an app-shipped guard extension that confines reads and writes to the generation.
- **外部 Agent 通道与 `markgogo` 命令（#195，[ADR 0017](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0017-external-ipc-channel.md)）**：默认关闭的本机 Unix socket（目录 `0700`、socket `0600`，无网络端口与 Token）把工作区交给终端里的 Agent；`markgogo` 提供 `status`、`read`、`propose`、`new`、`open`、`genui`、`checkpoint`、`agent-prompt` 与 `mcp`（stdio 垫片）。通道使用 MCP `2026-07-28`，兼容 `2025-11-25` 握手。只有修改提案进入审阅队列，新建文档、写入视图与检查点立即生效。 An opt-in local socket and the `markgogo` CLI let terminal agents read the workspace and propose edits over MCP.
- **Settings / AI Integration（#196，[ADR 0016](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0016-ai-integration-faces.md)）**：设置页可安装或卸载 `markgogo` 到 `~/.local/bin`（只管理本应用创建的链接）、开关本机通道、查看最近一次外部调用，并为 Codex、Pi 与其他 Agent 提供提示词与 `SKILL.md`。 A settings page installs the CLI, toggles the channel, and gives each agent a prompt and skill.
- **随应用打包 `markgogo` 与验收修复（#203、#204）**：安装包在 `Contents/Resources/markgogo` 带有对应架构的 CLI；修复真机验收发现的问题，包括关闭设置时的崩溃、现代 MCP 请求校验、生成说明中的消息版本、首启后端探测、外部通道的工作区绑定与 socket 清理、Pi 的提供商与模型组合保存，以及带空格的命令路径迁移；外部 Agent 指引不再包含 Claude Code。 The app now bundles `markgogo`; machine-acceptance findings are fixed.

### 测试与文档 · Tests and documentation

- **测试与 CI（#205、#206）**：CI 把原生界面测试拆成四个分片并单独调度耗时最长的包，单次运行中位耗时从约 257 秒降到约 115 秒；Feynman 测试改为等待事件而不依赖墙钟期限，修复 CI 上偶发的失败。 CI wall time drops from about 257 s to about 115 s, and flaky Feynman tests now wait for events.
- **文档（#209）**：README 改为先说明产品是什么、做什么、不做什么，致谢补充所用协议与外部工具，[docs/acceptance.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/acceptance.md) 记录 0.6.0 的真机验收。 The READMEs describe the product plainly, and 0.6.0 machine acceptance is recorded.

## [0.5.0] - 2026-11-21

- 界面迁移到 MyGo 原生 UI：窗口、编辑器、文件栏、Feynman 研究栏和 GenUI 均由 Go 原生绘制，不再使用 WebView、Vite 或 Node 构建。Markdown 字节保真、工作区会话与 Feynman/Git 插件保持原有行为，并以 26 份 Markdown 语料和 Portrait 基准验证。 Mark Go Go now runs on the MyGo native UI; the WebView, Vite and Node build chain is retired.
- 修复折叠最后一个 Section 时，位于文件末尾的光标会留在隐藏原文中的问题；嵌套标题不再生成独立折叠；表格单元格转义保留原始 Markdown 字节。
- 修复 Feynman 异步会话切换完成后覆盖连接状态的问题；重置保留未发送草稿并清理分叉与研究树，切换或清空工作区根会重置提问状态。
- 修复重启后文档滚动位置被重置，以及系统拼音组字时 `Esc`、`Cmd+Enter` 提前触发笔记与提交的问题。

- Feynman 右栏支持可搜索工作流和 Skills、模型与思考级别、文件与图片附件、Markdown 回复、引用、工具过程与会话历史。研究栏可调宽，输入框保持可见。内置终端提供 Feynman 原生交互界面及管理命令。

- 桌面端新增独立启停的 Feynman 与 Git 插件。Feynman 通过 pi-acp 续接工作区研究，将 Markdown 产物带入文档标签。Git 为当前已保存文档记录本地 Checkpoint。两者均可在比较文字后通过 Markdown 编辑器应用修改并撤销。
- 左栏可切换 Workspace 文件树和当前文档 Outline。Feynman 独占工作区右栏，切换原文时保留研究会话、草稿和输入位置。Actions 可按名称选择工作流、Skills、扩展和会话操作，扩展的选择、确认与文字输入在对话中完成，Git 检查点从当前文档工具栏展开。GenUI 的模型、生成、进度和撤销集中在中央 GenUI 视图右上角的设置中。

- 多个文件夹工作区共用一个窗口和一组文档标签。`Ctrl+Tab` 在最近的文档间往返，工作区菜单可切换、打开或关闭当前工作区。重启恢复活动文档和视图模式。 Folder workspaces share one window and tab group, with recent-document switching and session restoration.
- 将渲染后可编辑的视图统一命名为 Markdown Preview，视图按钮显示为 `Preview`。已有工作区能继续恢复之前的视图模式。 The editable rendered view is now Markdown Preview, with compatibility for saved sessions.
- MyGo 与 Web 运行时升级到 v0.10.0。官方原生 Automation 在独立 QA 应用中验证保存、撤销重做和恢复，并检查应用退出码。 MyGo v0.10.0 adds an isolated native smoke test for save, undo and redo, session restoration, and exit status.

## [0.4.0] - 2026-11-17

- 预览中的普通表格可以拖拽调整列宽。支持撤销和重做，重开文档或应用后恢复已调整的列宽。列宽保存在本地，Markdown 原文保持原样。
- 宽窗口为表格提供更多空间，正文保留 624 px 的最大阅读宽度。表格的横向滚动滑块可视厚度为 4 px。
- 修复表格列边界在 macOS 上误触发单元格选区的问题，并为引用块表格保留原有内容。
- 源码和 Portrait 界面以 MIT 许可证公开。README 和致谢提供独立的中文、英文页面，安装包随附应用与第三方许可声明。

## [0.3.0] - 2026-11-14

Editor typeset and reading-control rounds on the Milkdown Crepe/ProseMirror editor, keeping the Go/WebView architecture, font system and byte-preserving Markdown model unchanged. Audit, measurements and regression evidence live in [docs/editor-typeset/](https://github.com/Bayern99/mark-go-go/tree/95596258a9100edd6664dc43f1f7554fc28d753b/docs/editor-typeset/).

### English

#### Editing reliability

- Undo and structural node recreation now restore the document's original Markdown bytes instead of reserialized output; paste, table and heading edits keep byte fidelity.
- Table caret, toolbar and table-control behaviors refined; deferred Crepe cell selections can no longer overwrite newer selections.

#### Editorial rhythm

- `text-wrap: pretty` for prose (table cells excluded), `balance` for H1–H3, and H4–H6 size/color differentiation on the heading ladder — verified zero widows on WebKit across English, Chinese, bilingual and long LLM fixtures.

#### Long-document reading control

- Section folding by heading: a restrained chevron plus `Cmd/Ctrl-Alt-←/→`; the folded range ends at the next same-or-higher-level heading; nested folds keep independent state.
- Folding is display-only: Markdown bytes, undo history and the dirty flag are untouched; folding the section containing the caret moves the caret to the heading end, and outline/search navigation expands folds covering the target.
- Whole code-block collapse to a `› code · N lines` stub via a chevron in the block's own tools row — same nodeview, no CodeMirror rebuild, no height jump.
- Cross-cell drag now creates a real `CellSelection` with `.selectedCell` highlights and proper `data-pm-slice` table slices on copy, while single clicks, intra-cell drags and row/column controls are unchanged.
- Fold state persists per document path with content-signature identity: reordered duplicate headings reattach correctly, and replaced, deleted or ambiguous sections expand rather than misfold. Verified across a full app quit and relaunch.
- The selection toolbar's top placement was kept after measuring a side-margin alternative (occlusion 18px vs ~6–10× pointer travel and insufficient real margin).

### 中文

编辑器排版与长文阅读控制三轮精修，基于 Milkdown Crepe/ProseMirror，保持 Go/WebView 架构、字体系统与字节保真的 Markdown 数据模型不变。审计、测量与回归证据见 [docs/editor-typeset/](https://github.com/Bayern99/mark-go-go/tree/95596258a9100edd6664dc43f1f7554fc28d753b/docs/editor-typeset/)。

#### 编辑可靠性

- 撤销与结构性节点重建现在恢复文档的原始 Markdown 字节，而非重新序列化结果；粘贴、表格与标题编辑保持字节保真。
- 表格光标、工具栏与表格控件细节修正；延迟的单元格选择不再覆盖新选区。

#### 排版节奏

- 正文启用 `text-wrap: pretty`（表格单元格除外），H1–H3 使用 `balance`，H4–H6 按标题阶梯区分字号与颜色——WebKit 下英文、中文、混排与长文夹具实测零孤行。

#### 长文阅读控制

- 按标题折叠章节：标题行尾折叠箭头与 `Cmd/Ctrl-Alt-←/→` 键盘操作；折叠范围截止于下一个同级或更高级标题；嵌套折叠各自独立。
- 折叠只改变显示状态：Markdown 字节、撤销历史与修改标记均不受影响；折叠含光标的章节时光标移至标题末尾；大纲/搜索定位会先展开覆盖目标的折叠。
- 代码块整段收起为 `› code · N lines` 单行占位，通过块内工具行箭头操作——复用同一 nodeview，不重建 CodeMirror、无高度跳动。
- 跨单元格拖选现在产生真实的 `CellSelection` 与 `.selectedCell` 高亮，复制产出 `data-pm-slice` 表格切片；单击、格内拖选与行列控件行为不变。
- 折叠状态按文档路径持久化，以内容签名识别章节：重排的重名标题正确对应，被替换、删除或无法确定的章节展开而非错挂。已通过完全退出再重开的真机验证。
- 选区工具栏保留顶部方案——实测侧边方案虽无遮挡但指针移动距离增加约 6–10 倍，且实际可用边距不足。

## [0.2.0] - 2026-11-11

Workspace and Portrait changes for #20. See the [acceptance log](https://github.com/Bayern99/mark-go-go/blob/95596258a9100edd6664dc43f1f7554fc28d753b/docs/acceptance.md) for automated and native results and the open acceptance items.

### English

#### Window size, diagrams and workspace text

- Workspace windows now start at 1280×820 instead of 940×720, above the three-column layout breakpoint, without requesting fullscreen or maximization.
- Preview renders Mermaid fences locally as byte-preserving special blocks. In-place Markdown editing, cancel, undo and read-only behavior use the existing editor path; invalid diagrams retain visible source and an error.
- Document tabs use bundled file/close icons, tactile active states and an explicit `+N` overflow count. The command-style document menu includes a heading, quiet search, file icons, paths and selection checks. The file tree uses real folder/file icons and parent-folder context; Model menus include model icons and a section heading. Deep rows keep bounded indentation and progressive metadata reduction.
- The sidebar yields on narrow windows, rendering at most `window width − 310px` down to a 140px floor, so the document sheet stays usable at the 480px minimum window; widening the window restores the user's sidebar width. Inside the sheet, container queries drop the docbar's save status and version chip below 380px and the path crumbs below 300px. The sidebar splitter keeps a 14px pointer/touch target inside its 6px visual slot.
- Recorded the bounded [UI component gaps and typography plan](https://github.com/Bayern99/mark-go-go/blob/95596258a9100edd6664dc43f1f7554fc28d753b/docs/design/ui-component-gaps.md), including the desktop/browser excerpt mismatch and the future GenUI Diagram contract. Added only Radix Tooltip/DropdownMenu primitives and Sonner copy feedback; no full UI suite or Catalog expansion is included.


#### GenUI generation and architecture evidence

- ACP initialization reports the client identity and checks the negotiated protocol. Generation prompts name canonical absolute input/output paths, avoiding AGY's observed interpretation of `./source.md` as `/source.md`.
- **ACP process reuse**: the app keeps at most one idle agent process under an exclusive per-run lease, with a two-minute idle timeout. Busy documents use independent transient processes, and only a process whose fresh session was closed and acknowledged returns to idle. Each run still gets its own session, working directory and source snapshots; executable/environment changes or any uncertain state discard the process without retry. Measured first sessions on three new processes were 3.16–3.51 s versus 0.25–0.70 s for fresh sessions on one warm process, and `session/close` was acknowledged in 0.18–0.20 ms.
- **Cancellation no longer waits for process exit**: an acknowledged `session/cancel` completes the run on the prompt turn's answer, with a one-second bound before a stuck process is killed. Private run directories are removed for every result; the process directory lasts until the cache closes at teardown. A tool-call scope violation still discards the process.
- **Terminology**: the generation content rule keeps the source's technical terms as written even in translation, without a dictionary or post-processing.
- Added opt-in, `readbench`-tagged native tracing of actual agent processes, ACP sessions/configuration, raw artifacts and commit results. The independent ReadBench runner records real WebView observations and source-grounded answer reviews; model benchmarks are explicit runs, separate from fast deterministic checks.
- Documented the actual UAX #31 component-id constraint in the generation format and corrected historical source-id coverage claims. ADR 0002/0003 distinguish the default ACP generator from replaceable evidence selectors and inference formats.
- Added a build-tagged, app-owned controlled GenUI experiment: real Jev component/structure decisions, Gemini content-only generation over the same ACP path, and deterministic A2UI assembly. Twelve native runs and source reviews are recorded in the local decision report (`docs/research/readbench/controlled-genui-decision.md`); production generation remains unchanged.

#### Document reliability

- Canceling a window close keeps every tab and its recovery copy, including a tab whose Delete or Don't Save button was already clicked.
- Quit waits for each window to flush its editor and for the session to be saved. If either step fails, the app stays open and offers a retry through Quit.
- The editor catches file reloads during startup. Canceling GenUI generation completes even when a descendant of the ACP agent holds its output pipes open.
- Fixed a macOS crash when AppKit validated a menu item while the WebView was focused.

#### Workspace Windows, Document Tabs and Navigation (#21, #22, #23, ADR 0005)
- **One folder, one window, several document tabs**: a workspace window hosts every opened document as a tab. `documentId` stays stable across path, tab, window, first save and Save As; `workspaceId`, `root` and `path` are separate identities.
- **One editing session per file**: reopening the same file from Finder, the File menu, the file tree or a heading search focuses the existing tab instead of creating a second unsaved copy. Directory aliases (`/tmp` vs `/private/tmp`) reuse one workspace after symlink-prefix canonicalisation.
- **Routing**: an already open document wins; otherwise the deepest open workspace whose root contains the file; otherwise a new window at the file's parent folder. First save and Save As keep the document identity and move only that tab into the destination workspace; saving onto another open document is refused.
- **Last-tab behaviour**: closing every tab keeps a folder workspace window (navigation stays usable) and closes an empty untitled window. `⌘W` closes the tab, the window close button asks every dirty document.
- **Navigation**: left-pane file tree ordered depth-first (a folder's descendants directly after it), honest scan/index status (`Indexing n of m files`), search by path, title, excerpt and heading, including unsaved changes, draggable and keyboard-resizable splitter, breadcrumb path bar, Welcome with Open Folder / New Document / recent workspaces.
- **Session restore**: `session.json` stores workspaces, tab order, active document and each tab's view mode; quit flushes every window's last editor text before the layout is written. Unsaved bytes remain MyGo recovery copies. Missing roots or files restore partially with an explicit error; closed tabs and workspaces do not come back; cancelled Agent jobs are never replayed.

#### Per-Document GenUI Jobs and Settings (#24, #27, #29)
- **One generation slot per document**: documents generate concurrently without blocking each other; settings, text, path and request are captured when a run starts, and a finishing run refuses to write if its document closed or its path changed. Switching tabs never cancels a run; closing that document does.
- **Watch ordering**: the first view snapshot is delivered before the directory watch is set up, a catch-up snapshot follows once it is running, and a watch that cannot start still reports its error. Entering GenUI shows a loading state instead of a blank centre while the view file is being read.
- **Reading state**: KeyPoints fold, ComparisonTable sort and horizontal scroll, and Tabs selection live in a per-document store, survive leaving GenUI and replacing one card, persist the saved tab only once after the first render, and never write the document.
- **One process-wide settings store**: `SetSettings` is an atomic intent patch that writes only the fields present and returns the committed value; a successful write broadcasts `settingsChanged` to every window. Idle panels in any document show the current global model without a remount, Model and Locate-agent write only their own field, and they can no longer revert the other setting or the handshake's cached model list. A run keeps the settings it captured.
- **Partial sources (#28)**: a card that lost some sources keeps `Edit in source` and `Note` on its first surviving source; only when every source is gone are they disabled.

#### Portrait Visual Language, Special Blocks and Reading Components (#25, #26, #27, #31, ADR 0006)
- **Light-only Portrait with offline fonts**: application status colours stay separate from document content semantics (Warning / Caution carry their own tokens plus text and icon). IBMPlexSans (incl. SC), Barlow Semi Condensed, IBM Plex Mono and the icon font are bundled `.woff2` files loaded without a network request; there is no appearance switch and no `prefers-color-scheme` handling this round.
- **Special blocks render and edit in place**: frontmatter becomes a key/value table, GitHub alerts a typed and icon-marked callout, footnote definitions a numbered entry with a back-reference, meta code fences a titled and highlighted block, math a source block. `Edit` opens the same in-place `.composer` paper sheet with the block's raw Markdown; save is one undoable transaction, cancel writes nothing, only the edited block's bytes change, and raw HTML / unsupported syntax stay visible as `Kept as written` without executing HTML.
- **ComparisonTable is keyboard sortable**: column headers are real buttons with `aria-sort`; sorting cycles ascending → descending → original order and never calls `host.update`.

#### Overlay Scrollbars
- **Shared native-scroll overlay**: `ScrollArea` uses OverlayScrollbars 2 for the file tree, Preview, Markdown, central GenUI, Outline, the GenUI management panel and ComparisonTable. Scroll restoration, source navigation, editor selection, table keyboard focus and the pinned GenUI footer keep their existing behavior through the real viewport.
- **Quiet visual and interaction language**: a 4px rounded thumb inside a 10px hit area uses semantic ink tokens, appears on scrolling or pointer movement, supports direct dragging and fades after 600ms without changing content geometry. Reduced Motion follows the existing global override; third-party code and menu scrollers keep native ownership with thin semantic-color scrollbars.
- **Document tabs use an overflow menu**: the tab bar lives inside the workspace main region, keeps only measured tabs inside its own bounds, always retains the active tab, and moves the rest to a searchable menu. Tabs never scroll, use an overlay scrollbar instance, or render outside the tab row.

#### Native Edit Menu (#30)
- Edit > Undo / Redo act on the captured document's real editor history (ProseMirror or CodeMirror) instead of the empty WebKit undo manager, and `SetNativeEditState` reports availability for the focused window's active document only. A focused in-place Composer textarea keeps native field undo.

#### Final correction pass
- Browser `setViewMode` no longer echoes document state, so a view-mode write cannot unlock a read-only document through a stale `readOnly`.
- A saved GenUI tab index is restored once after the first render instead of on every mutation.
- Default workspace overrides now stat the directory, so an omitted override cannot hide a missing workspace folder.
- Native path changes are checked before any write: a generating document cannot Save As, Rename or Move To; `PathChange` refuses the change and the File menu reflects it via a main-thread menu refresh; `ReservePath` claims a canonical target app-wide until the file operation ends, so two windows cannot take one file. A target the app refuses is never written and never becomes a second session; the OS Save panel's own Replace confirmation during Save As / Rename selection may appear before that rejection and is not suppressed. A failed native command is reported as `DocumentInfo.actionError` in its window.
- Last input is written once per native command (`6478ceb`): `bindFlush` is the single raw-text reader, Save-family commands deliver the captured document once, `close` and `closeWorkspace` each own their flush, and an unmounted pane delivers nothing instead of a synthesized empty buffer.

### 中文

#20 的工作区与 Portrait 更新。自动化检查、原生验证和待验收项见[验收记录](https://github.com/Bayern99/mark-go-go/blob/95596258a9100edd6664dc43f1f7554fc28d753b/docs/acceptance.md)。

#### 窗口尺寸、图表与工作区文字

- 工作区窗口默认尺寸由 940×720 调整为 1280×820，高于三栏布局断点，不请求全屏或最大化。
- Preview 本地渲染 Mermaid 围栏，沿用保真特殊块、原地 Markdown 编辑、取消、撤销和只读规则；无效图保留可见原文与错误说明。
- 文档标签使用内置文件/关闭图标、拟物活动态和明确的 `+N` 溢出计数；文档命令菜单包含标题、安静搜索、文件图标、路径与选中勾号。文件树使用真实文件夹/文件图标和父目录上下文；Model 菜单包含模型图标与分组标题。深层行保留缩进边界和逐级元信息让位。
- 窄窗口下侧栏主动让位：渲染宽度不超过 `窗口宽 − 310px`（下限 140px），保证最小窗口 480px 时正文仍可用，窗口放宽后恢复用户设定宽度。文档头栏按 sheet 容器查询逐级让位：小于 380px 收起保存状态与版本号，小于 300px 收起路径面包屑。侧栏分隔条在 6px 视觉槽内保留 14px 触控热区。
- 记录有界的 [UI 组件缺口与文字规划](https://github.com/Bayern99/mark-go-go/blob/95596258a9100edd6664dc43f1f7554fc28d753b/docs/design/ui-component-gaps.md)，包括桌面与浏览器摘要提取差异、未来 GenUI Diagram 的契约。仅引入 Radix Tooltip / DropdownMenu primitives 与 Sonner 复制反馈，不引入完整 UI 套件或扩充 Catalog。


#### GenUI 生成与架构证据

- ACP 初始化报告客户端身份并核对协商的协议版本；生成要求明确使用规范化后的绝对输入/输出路径，避免 AGY 把 `./source.md` 解释成 `/source.md`。
- **ACP 进程复用**：应用保留至多一个空闲 Agent 进程，每次运行独占租约，空闲两分钟过期；忙碌文档各自使用临时独立进程，只有新会话已关闭且关闭被确认的进程才回到空闲。每次运行仍有自己的会话、工作目录和来源快照；可执行文件或环境变化、任何不确定状态都丢弃进程且不重试。实测三个新进程的首次会话为 3.16–3.51 s，同一热进程上的全新会话为 0.25–0.70 s；`session/close` 约 0.18–0.20 ms 应答。
- **取消不再等待进程退出**：已应答的 `session/cancel` 在提示轮应答时结束本次运行，最多等 1 秒，之后有界杀死卡住的进程。私有运行目录无论结果都删除；进程目录保留到退出时关闭缓存。工具调用越界仍丢弃进程。
- **术语**：生成内容规则要求即使翻译也保留原文的技术术语，不引入词典，也不对生成结果做事后替换。
- 新增显式启用的 `readbench` 构建观测，记录真实 Agent 进程、ACP 会话及配置、原始产物和提交结果。独立 ReadBench 保存真实 WebView 行为和逐条原文审阅；完整模型基准与日常快速确定性检查分开运行。
- 新增仅在实验构建启用的应用内受控 GenUI：真实 Jev 决定组件与结构，同一 ACP/Gemini 仅填内容槽，由代码装配 A2UI。本地决策报告（`docs/research/readbench/controlled-genui-decision.md`）记录 12 次原生运行与逐条原文审阅；生产默认生成方式不变。
- 格式说明补上实际 UAX #31 组件 ID 约束，研究入口更正历史来源 ID 覆盖率的解释；ADR 0002/0003 区分默认 ACP 生成执行器、可替换证据选择与推理格式。

#### 文档可靠性

- 取消关窗时保留所有标签及其恢复副本，即使其中一份文档已经选了 Delete 或 Don't Save。
- 退出前等待每个窗口交付最新编辑并写入会话文件。失败时保留窗口，可重新选择退出。
- 编辑器在启动期间也能接收文件重载。ACP Agent 的子进程继续占用输出管道时，宿主仍能完成 GenUI 取消。
- 修复 WebView 获得焦点时，AppKit 校验菜单项导致的 macOS 崩溃。

#### 工作区窗口、文档标签与导航（#21、#22、#23，ADR 0005）
- **一个文件夹一个窗口、多个文档标签**：工作区窗口以标签承载打开的原文。`documentId` 跨路径、标签、窗口、首次保存与另存为保持稳定；`workspaceId`、`root`、`path` 各自独立。
- **同一文件只有一个编辑会话**：从 Finder、File 菜单、文件树或章节搜索结果重复打开只定位已有标签。目录别名（`/tmp` 与 `/private/tmp`）在规范化符号链接前缀后复用同一个工作区。
- **路由**：已打开的文档优先；否则进入根目录最深且包含该文件的已打开工作区；再否则在文件父目录新建窗口。首次保存与另存为保留文档身份，只把该标签迁入目标工作区；目标已是另一份打开文档时拒绝保存。
- **最后一个标签**：文件夹工作区关掉全部标签仍保留窗口（导航可用），未命名窗口则关闭。`⌘W` 关闭标签，窗口关闭按钮逐个询问脏文档。
- **导航**：左栏文件树按深度优先排列（文件夹的子孙紧跟其后）、如实显示扫描/索引进度（`Indexing n of m files`）、搜索路径、标题、摘要和章节标题，包含未保存的改动、可拖拽也可用键盘调整的分栏、面包屑路径栏、含 Open Folder / New Document / 最近工作区的 Welcome。
- **会话恢复**：`session.json` 保存工作区、标签顺序、活动文档与每个标签的视图模式；退出时先送完每个窗口的最后编辑再写布局。未保存字节仍是 MyGo 恢复副本。缺失的根或文件部分恢复并给出明确错误；已关闭的标签与工作区不复活；取消的 Agent 任务不重放。

#### 每文档 GenUI 任务与设置（#24、#27、#29）
- **每份文档一个生成槽**：不同文档可并发生成、互不阻塞；设置、文本、路径与生成要求在开始时捕获，结束时若文档已关闭或路径已变则拒绝写入。切换标签不取消运行，关闭该文档才取消。
- **监听顺序**：第一份视图快照在目录监听建立前送出，监听建立后再送一份追赶快照，监听无法启动时仍返回错误。进入 GenUI 时若视图文件尚未可读，中央显示加载状态而不是空白。
- **阅读状态**：KeyPoints 折叠、ComparisonTable 排序与横向滚动、Tabs 选中页保存在每文档的存储里，离开 GenUI 或替换其中一张卡片后仍保留；保存的选中页只在首次渲染后恢复一次；从不写文档。
- **进程级唯一设置存储**：`SetSettings` 是原子意图补丁，只写出现的字段并返回提交后的值；成功写入向每个窗口广播 `settingsChanged`。任何文档的空闲面板无需重新挂载就显示当前全局模型；Model 与 Locate agent 只写各自字段，不再回退另一个设置或握手表里的模型列表。运行中的任务保留开始时捕获的设置。
- **部分来源丢失（#28）**：只剩部分来源的卡片仍在第一个仍存在的来源上保留 `Edit in source` 与 `Note`；全部来源失效时才禁用。

#### Portrait 视觉语言、特殊块与阅读组件（#25、#26、#27、#31，ADR 0006）
- **仅浅色的 Portrait 与离线字体**：应用状态色与原文内容语义色分开（Warning / Caution 有独立 Token 并配文字与图标）。IBMPlexSans（含 SC）、Barlow Semi Condensed、IBM Plex Mono 与图标字体都是仓库内 `.woff2`，不请求网络；本轮没有外观切换，也不读取 `prefers-color-scheme`。
- **特殊块可视呈现并原地编辑**：Frontmatter 变为键值表，GitHub alert 变为带类型文字与图标的提示块，脚注定义显示编号与返回引用，带 meta 的代码块显示语言与高亮，数学块显示源码。`Edit` 在同一位置展开白纸 `.composer`，内容是该块的原始 Markdown；保存是一次可撤销的普通事务，取消不写入，只有被编辑块的字节改变；原始 HTML 与不支持的语法仍以 `Kept as written` 显示且不执行 HTML。
- **ComparisonTable 可键盘排序**：列头是真正的按钮并带 `aria-sort`；排序按升序 → 降序 → 原顺序循环，从不调用 `host.update`。

#### Overlay Scrollbars 滚动条
- **统一保留原生滚动的浮层组件**：`ScrollArea` 基于 OverlayScrollbars 2，覆盖文件树、Preview、Markdown、中央 GenUI、Outline、GenUI 管理面板与 ComparisonTable。滚动恢复、来源跳转、编辑器选择、表格键盘焦点和 GenUI 固定 footer 都通过真实 viewport 保持原行为。
- **克制的视觉与交互**：4px 圆角滑块、10px 命中区，颜色派生自语义墨色 Token；滚动或指针移动时显示，支持直接拖动，停止 600ms 后淡出，不改变内容几何尺寸。Reduced Motion 沿用全局覆盖；第三方代码与菜单滚动区保留原生所有权，使用细窄语义色滚动条。
- **文档标签改用溢出菜单**：标签带只位于工作区主区域，保留经测量后能放入自身边界内的标签，始终保留活动标签，其余进入可搜索菜单。标签不再滚动、不接入 Overlay 实例，也不会渲染到标签带之外。

#### 原生 Edit 菜单（#30）
- Edit > Undo / Redo 作用于点击时捕获文档的真实编辑器历史（ProseMirror 或 CodeMirror），而不是空的 WebKit undo manager；`SetNativeEditState` 只为聚焦窗口的活动文档报告可用性。聚焦的原地 Composer `textarea` 保留原生字段撤销。

#### 最终修正
- 浏览器端 `setViewMode` 不再回显文档状态，视图模式写入不能经旧 `readOnly` 解锁只读文档。
- 保存的 GenUI 标签页只在首次渲染后恢复一次，不再在每次变更时覆盖用户点击。
- 默认工作区覆盖会真正 stat 目录，省略覆盖时不能掩盖缺失的工作区文件夹。
- 原生路径变更在写入前检查：生成中的文档不能 Save As / Rename / Move To；`PathChange` 拒绝该变更，File 菜单经主线程菜单刷新反映状态；`ReservePath` 在全应用范围预留规范化目标直到文件操作结束，两个窗口不能取同一文件。应用拒绝的目标绝不写入，也不会产生第二个会话；OS Save 面板在 Save As / Rename 选择阶段自带的内建 Replace 确认可能先出现，且不在屏蔽范围内。失败的原生命令以 `DocumentInfo.actionError` 显示在该文档窗口。
- 每个原生命令只写回一次最后输入（`6478ceb`）：`bindFlush` 是唯一的原始文本读取器，Save 系列先交付一次捕获文档，`close` 与 `closeWorkspace` 各自负责自己的 flush，未挂载面板不交付任何内容，也不会合成空缓冲。

## [0.1.0] - 2026-11-07

### English

#### Portrait Three-Column Layout & Design Language
- **Three-Column Separation of Concerns (ADR 0004)**:
  - **Left Column**: Workspace document navigation.
  - **Center Column**: Dedicated solely to clean document content (Preview, Markdown, or GenUI view). Completely removes cluttered generation forms from the reading surface.
  - **Right Column**: Document-scoped panels housing real-time `Outline` and `GenUI Management Panel` via top segmented switcher.
- **Narrow-Window Responsive Behavior**: Windows `< 1180px` automatically collapse the right column into an overlay floating drawer (`.r-float`), automatically dismissed when clicking back into center content.
- **Portrait Tactile Design Tokens**:
  - Semantic cold-grey chrome (`--chrome`), white paper sheets (`--paper`), code backgrounds (`--code`), and ink contrast tiers (`--ink` to `--ink-4`).
  - Tactile physical shadows: `--raised-shadow`, `--row-shadow`, `--sunken-shadow`, `--sheet-shadow`, `--pop-shadow`.
  - Light Portrait styling with dedicated status colours (`--warn` exclusively for `Source changed`, `--danger` for errors and conflicts).

#### Block-Preserving Markdown Editor
- **Dual-Engine Editing**:
  - **Markdown Preview**: Modern distraction-free editing powered by Milkdown 7.23 and `CrepeBuilder`.
  - **Source Mode**: Exact plain-text editing powered by CodeMirror 6 with instant `⌘/` toggling.
- **Block-Preserving Composition Engine**:
  - Saves Markdown by recomposing individual ProseMirror block nodes. Unedited blocks retain their exact raw source bytes.
  - Guarantees zero unintentional formatting churn (preserves custom line breaks, list indentation, and trailing spaces).
  - Preserves complex syntax (YAML frontmatter, GitHub alerts, HTML comments, footnotes) verbatim using dedicated locked block wrappers.

#### Outline Navigation
- **Real-Time Heading Tree**: Extracts ATX and setext headings using a shared AST parser.
- **Bi-Directional Cursor Tracking**: Clicking an outline item navigates the editor and shifts focus; moving the editor cursor dynamically highlights the corresponding outline heading.
- **Cross-Mode Jumping**: Clicking an outline item in GenUI view mode smoothly switches back to Preview mode and scrolls to the target section.

#### Derived GenUI Reading View (A2UI 1.0)
- **Componentized AI Reader (ADR 0002)**: Renders structured, interactive reading views compiled from companion `.<name>.md.genui.json` view files following the A2UI 1.0 standard.
- **Comprehensive Component Catalog**:
  - 5 Layout Primitives: `Column`, `Row`, `Tabs`, `Card`, `Text`.
  - 5 High-Density Presentation Components: `KeyPoints`, `MetricGrid`, `ComparisonTable`, `Timeline`, `Checklist` (read-only).
- **Source Tracking & Navigation (ADR 0002)**:
  - Each component displays a source reference capsule (`From <heading>`).
  - Detects out-of-date sections (`Source changed`) via normalized `fnv1a32` hashes.
  - Clicking `Edit in source` jumps directly to the source text in Preview mode and preserves scroll position upon returning to GenUI.

#### ACP Agent Generation & ModelMenu
- **Native ACP Agent Runner (ADR 0003)**:
  - Communicates directly with external AI agents (e.g. `agy acp`) using the Agent Client Protocol (ACP).
  - Sandboxed inside an isolated temporary directory containing only a read-only copy of the source document (`source.md`) and view file (`view.json`).
  - Enforces a 5-minute timeout and automatic process tree termination upon app quit.
- **Handshake Model Caching & ModelMenu**:
  - Caches available model lists advertised in ACP `session/new` `configOptions`.
  - Upward tactile popover menu (`.sel-btn` + `.mmenu.pop`) with `Agent’s choice` and checkmarks, dismissing on outside clicks or `Escape`.
- **Partial Regeneration & Undo**:
  - Generates only components marked with `Source changed`, preserving untouched layouts and components.
  - Maintains `.<name>.md.genui.prev.json` for one-step instantaneous undo.

#### In-Place Paper Composer
- **Elimination of Modal Dialogs**:
  - Replaced all centered `<dialog>` popups with in-place paper composers (`.composer`).
  - Auto-growing textareas with `⌘↩` / `Ctrl+↩` to save and `Escape` to cancel.
  - Notes are non-destructively appended to referenced sections as `<!-- note: ... -->` comments, without triggering false-positive `Source changed` marks.

---

### 中文

#### Portrait 极简三栏工作区与设计语言
- **三栏职责分离架构（ADR 0004）**：
  - **左栏（工作区）**：仅承载工作区文档列表与筛选导航。
  - **中央栏（内容画布）**：严格专用于呈现文档内容（Preview、Markdown、GenUI 视图），彻底剔除中央阅读区顶部的生成表单与按钮。
  - **右栏（当前文档）**：承载只属于当前文档的辅助面板，顶部通过凹陷分段条切换实时大纲（`Outline`）与 `GenUI` 管理面板。
- **窄窗自适应响应式机制**：窗口宽度 `< 1180px` 时右栏自动收起，手动触发时以右侧浮层（`.r-float`）形式展开，点击正文自动收回。
- **Portrait 触觉设计语义 Token**：
  - 引入冷灰窗框（`--chrome`）、白纸卡片（`--paper`）、代码底色（`--code`）以及 `--ink` 至 `--ink-4` 层次对比。
  - 5 级微拟物物理触觉阴影：`--raised-shadow`（凸起药丸按钮）、`--row-shadow`、`--sunken-shadow`（凹陷轨道）、`--sheet-shadow`、`--pop-shadow`。
  - Portrait 浅色样式为应用状态提供独立语义色（`--warn` 仅用于“原文已改”，`--danger` 仅用于冲突与错误）。

#### 逐块保真的 Markdown 双模式编辑器
- **双引擎编辑**：
  - **Markdown 预览**：基于 Milkdown 7.23 与定制 `CrepeBuilder`，提供现代无干扰写作体验。
  - **源码模式**：基于 CodeMirror 6，支持精确字符偏移与 `⌘/` 瞬间无损切换。
- **逐块保真组装引擎（Block-Preserving Composition）**：
  - 将 Markdown 拆解为 ProseMirror 块节点，保存时仅重新序列化被编辑过的块，未改动的块保留原文件逐字节字符（包括行尾空格、空行与换行风格）。
  - 彻底解决传统 Markdown 编辑器保存时全篇排版格式变异丢失的问题。
  - 通过锁定块（Locked Blocks）机制，保真封包保护 YAML Frontmatter、GitHub Alert 引用、HTML 原始注释与脚注。

#### 大纲导航与双向光标联动
- **实时标题树**：基于共享 AST 标题解析算法准确提取 ATX 与 setext 标题。
- **双向光标同步**：点击大纲项精准移动光标并定位视图，正文移动光标时大纲项实时同步高亮。
- **跨模式一键回切**：在 GenUI 视图中点击大纲项，自动切回预览模式并定位到对应章节。

#### 派生 GenUI 阅读视图（A2UI 1.0）
- **组件化 AI 阅读界面（ADR 0002）**：渲染由隐藏伴随文件 `.<name>.md.genui.json` 存储的 A2UI 1.0 协议标准交互视图。
- **全套组件目录支持**：
  - 5 种基础布局组件：`Column`、`Row`、`Tabs`、`Card`、`Text`。
  - 5 种高级卡片组件：`KeyPoints` 要点卡片、`MetricGrid` 指标网格、`ComparisonTable` 对比表格、`Timeline` 时间线、`Checklist` 只读核对清单。
- **来源追踪与跳转定位**：
  - 每个组件底座配备来源胶囊（`From <标题>`），通过 `fnv1a32` 正文哈希实时追踪“原文已改（`Source changed`）”。
  - 点击“去原文修改（`Edit in source`）”一键切到预览并选中来源段落，改完返回自动恢复原滚动位置。

#### 外部 Agent (ACP) 生成与模型菜单
- **原生 ACP 执行器（ADR 0003）**：
  - 遵循 Agent Client Protocol (ACP) 标准调用本机外部 Agent（如 `agy acp`）。
  - 在完全隔离的独立临时目录运行，只提供原文副本与视图文件，防止误伤工作区其他文件。
  - 具备 5 分钟超时保护与应用退出时自动杀死子进程树机制。
- **握手模型缓存与 ModelMenu 向上弹出菜单**：
  - 自动捕获并持久化每次 ACP `session/new` 握手所返回的可用模型列表。
  - 26px 凸起药丸按钮结合向上展开的白纸弹出菜单（`.mmenu.pop`），支持 `Agent’s choice`、勾选高亮、外部点击与 `Escape` 关闭。
- **局部重生成与单步撤回**：
  - 仅重新生成标记为“原文已改”的组件，保持其余结构与阅读记忆不变。
  - 自动生成 `.<name>.md.genui.prev.json` 备份文件，支持随时一键撤回。

#### 原地白纸批注 Composer
- **告别居中弹窗**：
  - 移除所有居中模态 `<dialog>` 弹窗，正文批注与 GenUI 卡片批注均在目标落位处原地展开白纸输入卡片（`.composer`）。
  - 输入框高度自适应，支持 `⌘↩` / `Ctrl+↩` 快速保存与 `Esc` 取消。
  - 批注以 `<!-- note: 文字 -->` 形式无损写入原文段落末尾，且计算章节哈希时自动排除批注，绝不误触“原文已改”状态。

#### 稳定性与全量自动化测试
- **完整的自动化测试矩阵**：
  - 全量 Go 自动化测试与 race 竞争检查通过；
  - 17 个前端测试套件、189 项 Vitest 单元与集成测试全部通过；
  - 涵盖源码往返保真、大纲光标联动、三栏浮层自适应、A2UI 组件目录渲染、ACP 假 Agent 模拟生成与批注无损写入。
