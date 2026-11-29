# ADR 0011 · A2UI 信封内使用 OpenUI Lang 语句

Status: accepted

版本 3 视图文件保留 A2UI 信封、`sources` 和局部更新，`components` 的每一项改为一条 OpenUI Lang 1.0 语句。组件目录由少量语义块改为布局、文本等原语，模型自己排版。解析、求值和渲染全部用 Go 和 MyGo Native UI 完成，版本 2 文件继续可读。格式见 [视图格式](../genui/view-format.md)；实现见 [语言模块](../../internal/openuilang/) 和 [原生阅读器](../../internal/nativegenui/)。

- 语言固定为 1.0。上游一致性用例拷入仓库作为测试，来源见 [SOURCE.md](../../internal/openuilang/testdata/SOURCE.md)。升级语言版本时替换用例并修到通过。
- [组件目录](../../internal/genuikit/catalog.json) 以 Open Intelligent UI 的组件签名为起点，之后由本仓库维护。属性只在末尾追加，已保存的视图因此保持可读。
- 来源归属用 `Source(sources, children)` 包裹组件表达。来源匹配规则不变。哈希仍是章节原文（不含读者批注）的 fnv1a32；一直到文档末尾的章节按“以一个换行结尾”计算（文档用 CRLF 时是 CRLF），文件末尾有多少空白都不改变哈希。新写入的哈希都按这条规则计算。已保存的哈希等于当前章节按旧规则（末尾空白原样计入）算出的值时，同样视为未变，升级前保存的视图因此不会显示“Source changed”。 [哈希计算](../../internal/genui/sectiontext.go) · [共享用例](../../internal/testdata/markdown/section-vectors.json)
- 图标取自应用已打包的 Phosphor 字体（MIT，[许可证](../../internal/portrait/fonts/LICENSE-Phosphor.txt)），[名称表](../../internal/genuikit/icons.tsv) 由字体的连字表导出，并补了常见 lucide 名称的对应。
- `Image` 只显示原文引用的本地图片文件，生成和阅读都不联网取图。
- 文件记录 `language`，`catalogId` 带目录版本。

**Considered Options**
- 留在 A2UI 的 JSON 组件：没有表达式和状态语法，原语目录下输出冗长。
- 用 WebView 内嵌上游 React 渲染器：与原生界面方向相反。
- 依赖上游 `@openuidev/a2ui`：该包为实验性的 TypeScript 实现，这里只沿用“components 里放语句”的约定。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- GenUI 设置页通过接缝访问工作区服务，测试使用假实现，不启动 agent 或终端；面板的 backend 摘要是只读状态，设置页才是编辑器。
- 窗口重新聚焦只重新探测登录状态，让 Terminal 中完成的登录显现出来；模型目录不会因为聚焦而自动打开会话，只有 Test & Refresh 明确刷新模型。
- reasoning effort 只在当前模型声明该选项并提供所请求级别时写入；没有级别的模型不显示选择。
- 一次新运行的截止逻辑不能清掉更新的运行；source preview 只由明确点击打开，指针移动和键盘焦点都不拥有它，只有固定弹层里的按钮才会切换到 Markdown。
- 附件位置只修正能在 MyGo 窗口钳制后保留下来的基准位置，避免窄窗口上重复应用左缩进。

### 迁移原文

- **internal/nativegenui/panel.go:64**：Seams for the settings page: production points them at the workspace service, tests at fakes that never start an agent or a terminal.
- **internal/nativegenui/panel.go:140**：viewFor is the document's view, opened and watched on first use. It reports nil while GenUI is off, so a document never reaches the reader then.
- **internal/nativegenui/panel.go:449**：MyGo clamps an overflowing attachment to the window before applying Left. Correct only a base position that survives that clamp, or the same left inset would be applied twice on narrow screens.
- **internal/nativegenui/panel.go:471**：backendSummary is the panel's read-only line: which backend makes the view and which model it will ask for. The settings page is the only editor.
- **internal/nativegenui/panel_settings_test.go:10**：TestGenUISettingsSaveErrorSurvivesSettingsSearch covers a save from inside Settings search: the page draws only the rows the query matched, and the error the save saved has to show above them.
- **internal/nativegenui/reading_test.go:392**：Let the first run reach its old deadline. It must not clear the new run.
- **internal/nativegenui/settings.go:260**：effortLevels are the levels the current model offers. An ACP agent declares the option only for models that have one, so a model without levels shows no choice at all.
- **internal/nativegenui/settings_actions.go:128**：probeOnFocus re-tests a backend the user already tested, so a sign-in finished in Terminal shows up when the window comes back. It never opens a session for models: that stays behind Test & Refresh.
- **internal/nativegenui/settings_actions.go:139**：testConnection probes a backend, and refreshes its models when asked. The window's OnFocus only probes, so returning to the window never opens a model session on its own.
- **internal/nativegenui/settings_page_test.go:419**：syncedUI hands work started off the UI thread back to the test's thread, so a test never touches panel state while the test frame is drawing.
- **internal/nativegenui/settings_page_test.go:458**：TestAFocusRecheckKeepsTheModelsAndOnlyRetestsTheLogin covers the window's OnFocus refresh: a sign-in finished in Terminal shows up, but coming back to the window never opens a model session on its own.
- **internal/nativegenui/source_preview.go:41**：drawSourcePreview draws only the preview explicitly opened by a source click. Pointer motion and keyboard focus never own or dismiss this state.
- **internal/nativegenui/source_preview.go:113**：openSourceInMarkdown is deliberately separate from opening the preview: only the explicit button in the pinned popover changes the document view.
