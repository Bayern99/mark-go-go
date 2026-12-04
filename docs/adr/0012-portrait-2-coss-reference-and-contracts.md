# ADR 0012 · Portrait 2.0 的基准来源与五类自动化契约

Status: accepted (amends ADR 0010's single WebUI baseline)

> Note: 分支 `t3/arc-inspired-editor-redesign` 上的 [ADR 0013](0013-arc-experiment-scenery-page-command-bar.md) 是一次未合并的实验：五类契约照旧，锁定的取值、色调别名与圆角阶梯按该 ADR 更新，并新增来源 `arc@adr-0013`。

Portrait 的设计变量不再只以退役 WebUI 为唯一基准。每个导出变量登记三种来源之一，并由五类自动化测试守护；WebUI 来源的变量仍锁定 c6504af，新增的组件语义参考 coss ui，Portrait 自行推导的变量以不变量约束。整体仍是纯 Go 与 MyGo Native UI，[internal/portrait](../../internal/portrait/) 仍是设计变量的唯一来源。 PRD 见 #169。

## 设计变量来源

| 来源标记 | 含义 |
|---|---|
| `webui@c6504af` | 退役 WebUI 固定提交 [c6504af 的 web/src](https://github.com/Bayern99/mark-go-go/tree/c6504af20b2129486bc05ee4db314f8e5fb555d2/web/src) 中的 Portrait 浅色变量，取值照旧。 |
| `coss@b2336c4` | [cosscom/ui@b2336c45f2b7355c42678ce786b6f14d62b819be](https://github.com/cosscom/ui/tree/b2336c45f2b7355c42678ce786b6f14d62b819be)（MIT）。只吸收组件语义、状态模型与尺寸档位，不引入 React、Tailwind 或 WebView，不拷贝源码。 |
| `portrait-derived` | 由上两类变量按固定规则推导，或为 Portrait 自定的值；必须满足 C3 与 C5。 |

## 五类自动化契约

新设计变量加入 Portrait 模块时必须登记来源并通过以下测试，它们取代原来单一的 WebUI 对照表。

- **C1 来源登记** `TestEveryTokenDeclaresProvenance`：反射遍历 `Palette`、`Tones`、`Radii`、`Sizes`、`TypeScale` 的全部导出字段，任一字段未登记上表三种来源之一即失败。
- **C2 取值锁定** `TestTokensMatchTheirSource`：`webui@c6504af` 变量与 c6504af 的取值比较；`coss@b2336c4` 与 `portrait-derived` 变量与来源表中的锁定值比较。
- **C3 WCAG AA 实算** `TestTonesMeetWCAGAA`：半透明色先合成到所在底面再计算对比度。正文：`Tone.Ink` 对 Paper 与 Wash、`OnSolid` 对 `Solid` ≥ 4.5；非文字：`Border`、`Ring` 对 Paper ≥ 3.0；`Solid` 的 rest、hover、press 三态都须达标。
- **C4 封闭阶梯** `TestScalesAreClosed`：
  - 控件尺寸只有 `Sizes{Compact: 22, Regular: 28, Large: 32}`。
  - 圆角只有 `Radii{XS: 4, S: 6, M: 8, L: 12, XL: 14, Pill: 999}`，外加唯一的嵌套奇数对 `Track: 9 / Segment: 7`。现存的面板 13 归入 XL 14，零散的 7、9 归入 M 8，5 归入 S 6。
  - 反射检查所有 `TypeStyle` 与 `Reader` 的字号 ≥ 12；`Reader.Tick` 由 11 调为 12。
  - 字号表保持封闭，只新增别名 `Type.Heading = Type.Reading.In(FontDisplay)`，不新增 18/24 档。
- **C5 派生不变量** `TestDerivedTokenInvariants`：`Tones.Success == Tones.Accent`；`Soft`、`Wash` 由 `Solid` 加固定 alpha 推导；`Segment == Track - 2`；`Frame` 外圆角 == 内圆角 + 4；`ModalScrim.A <= 0.16`；`Info` 与 `Accent` 的色相差 ≥ 30°。

## 存量字面量与 Visual Gallery

- [守护测试](../../internal/portrait/contract_test.go) 对原生包中的 `Radius`、`Height` 等数字字面量使用按文件、按取值计数的双向 ratchet allowlist：allowlist 由守护正则生成，新增字面量失败，删掉字面量而未同步下调 allowlist 也失败，计数只降不升。
- 视觉验收由 Portrait Visual Gallery 承担：每个组件一个文件，CI 只跑结构与关系型像素断言（例如 Frame 放在非 Paper 底面时失败），不提交 golden PNG；本地预览与 PNG 导出用独立命令，不进入产品二进制。

## Tone 色彩

每个 `Tone` 有 `Solid`、`Ink`、`Soft`、`Wash`、`Border`、`Ring` 六槽，共五态：

| Tone | 取值 | 用途 |
|---|---|---|
| `Neutral` | `Ink #1d1d1f`、`Ink2 #48484d` 与 `Fill` | 默认文字与中性控件。 |
| `Accent` | Teal `#2f6f62`；`Success` 是它的别名 | 强调与成功。`Reader.Success` 只留给 GenUI。 |
| `Info` | 钢蓝 Solid `#2b6cb0`、Ink `#1e4e8c` | 只用于 Alert 与 Toast，不用于链接。 |
| `Warning` | Solid 与 Ink 都是深琥珀 `Warn #9a4d12` | 警告。 |
| `Danger` | 砖红 `#a83a3a`（白字对比度 6.30） | 破坏性操作与错误。 |

- 分类色 `Tags.*` 不进入 Phase 1，且与 `Reader.Charts` 解耦。
- 窄文档标签页的状态用 6px Tone 圆点与 Tooltip 表达，完整状态保留在无障碍标签中，避免挤占文件名；面板头部、列表等宽空间使用带文字的 Tone Badge。

## 材质与交互

- 共用文字按钮为 `ActionPrimary` 与 `ActionSecondary`。破坏性确认用 `Danger`，其他破坏性动作使用次按钮并以危险色标记文字。`Quiet` 用于纯图标，`Link` 用于行内文字。
- 容器沿用 0.5px 阴影 hairline。`Card` 复用 `Materials.Sheet`，可放在 Glass 底面上（例如停靠的 Feynman 面板）；`Frame` 使用一张有内边距的 `Materials.Card`。
- 不可逆操作 Clear API key、Remove MCP server、Delete conversation 弹出 `Confirm`：基于 `DialogBase`，默认聚焦 Cancel，按钮右对齐为 Cancel（Raised）与确认（Danger）；Esc 或点击背景等同 Cancel；`Return *ui.Handle` 归还焦点；遮罩 `ModalScrim = RGBA(29, 29, 31, 0.12)`，不模糊。Delete note 不弹确认，由编辑器 Undo 撤销。
- 右键菜单保留 macOS 原生 `SystemMenus`。

## 包归属

- `internal/portrait/`：零领域依赖、零 IO 与 goroutine、零跨帧语义状态（只用调用方传入的 `*bool`、`*string` 与 `ui.Local`、`AnimateTo`）。设计变量、按钮、`InputFrame`、Alert、Badge、`Card`、`Frame`、`Confirm` 等外观组件放这里。
- `internal/nativekit/`：被两个及以上原生包复用的有状态组件，自动受 [守护测试](../../internal/portrait/contract_test.go) 约束。
- `internal/uitest/`：`ui.Tester` 可访问树与节点边界的共用断言（同一行、左缘对齐、同一屏重名操作、窗口控件不推整列），只被测试导入。
- `internal/native<feature>/`：只有一个原生包使用的有状态组件，留在该包。

**Considered Options**
- 继续以 WebUI 为唯一基准：WebUI 没有 Alert、Badge、Confirm、多尺寸按钮等组件，新组件无处取值，只能在各包里写私有字面量。
- 照搬 coss ui 的取值与 Tailwind 色板：其语义与状态模型完整，但色彩与 Portrait 的墨色、材质不同系；只取语义与档位，色值由 Portrait 推导并以 C3、C5 约束。
- 通过 WebView 或 React 渲染 coss ui 组件：与原生界面方向相反（见 ADR 0010、ADR 0011）。
- 只靠人工视觉评审：来源、对比度和阶梯无法持续保证，改为可反射的自动化契约加关系型像素断言。

## 代码层决定

- **`internal/portrait/appearance.go`**：Use 让每个 token 跟随 Space 的明暗外观；窗口构建时调用它，保证同一帧内绘制的内容都使用当前 Space。
- **`internal/portrait/portraitgallery/gallery.go`**：Portrait gallery 固定状态和列顺序，注册组件携带结构契约并验证全部 cell 轴；headless renderer 才使用 drive，实时预览不能抢夺检查者的焦点。
- **`internal/portrait/button.go`**：组件行为保持明确边界：loading 按钮暴露进度并禁用，长决策列表滚动而动作行常驻，Bare 去掉字段边框以便组合容器拥有边缘，空 select 显示提示而不是空白轨道。
- **`internal/portrait/settings.go`**：设置矩阵按 harmony、yang、yin 和 generating cycle 排列，列数有上限；IconScale 是原生界面唯一 glyph 尺寸 scale。
- **`internal/portrait/tone.go`**：neutral notice 不宣告语义边界，用 hairline 保持安静；语义 tone 保留满足 3:1 对比的边界。
- **`internal/portrait/checkbox.go`**：工具栏与卡片中的 compact checkbox/radio 使用 13/18 标签，与旁边按钮和卡片标题对齐；对话框与阅读表面的标准控件保留 14/22 标签。
- **`internal/portrait/checkbox.go`**：`CheckboxFace` 集中拥有 checkbox 的几何与颜色，Settings、GenUI 与 Markdown Preview 只提供交互状态，保证同一 organ 像素一致。
- **`internal/portrait/code.go`**：`CodeTheme` 是文档与 chat 共用的语法和编辑器 chrome palette，防止两个 Markdown renderer 的 accent、diagnostic 与 diff 颜色漂移。
- **`internal/portrait/code.go`**：深色 field 中当前 find match 需要更强的 tint，才能在视觉上与其他 matches 分开。
- **`internal/portrait/controls.go`**：hover 或 focus 才出现的二级动作使用同一 eased reveal；ReduceMotion 立即显示，hover 不可用的环境通过 `RevealFor` 保持可见。
- **`internal/portrait/controls.go`**：`SegmentKey` 使 tab 身份独立于可见标题与 accessible label，文案变化不能改变选择身份。
- **`internal/portrait/controls.go`**：`RowCapsule` 表示列表自身的选择，`RowWash` 只回显别处作出的选择，两者不能互换。
- **`internal/portrait/dialog.go`**：Confirm 的 Cancel、Escape 与 backdrop click 都只解散不确认；确认路径先关闭再调用 `OnConfirm`，所有关闭路径都把焦点还给 `spec.Return`。
- **`internal/portrait/dialog.go`**：Confirm、Decision、Prompt 与 Move 共用按钮 organ；destructive tone 使用 Danger 填充，其他 tone 使用 Accent。
- **`internal/portrait/dialog_shell.go`**：叠在另一个 modal 上的 dialog 需要分离感，但不能叠加第二层全强度 backdrop blur 与 scrim。
- **`internal/portrait/portrait.go`**：Important alert 固定使用 GitHub violet，不从 Space 派生；否则 accent 与 danger 接近的 Space 会把 Important 画得类似 Note 或 Caution。
- **`internal/portrait/reader_controls.go`**：`Segmented` 在 MyGo keyboard 与 radio-group 行为上叠加 Portrait track 和 selected capsule；`SegmentedWithSpec` 只允许读者按内容 theme 调整密度，不改变同一 accessible control 与 motion。
- **`internal/portrait/reader_controls.go`**：date field 使用与 text field 相同的边框权重，避免一个表单混入不同权重。
- **`internal/portrait/settings_controls.go`**：工具或步骤的结果用 status badge 表达，不用标题旁边的绿色文字。
- **`internal/portrait/settings_controls.go`**：`IconColumn` 让列表中每行文字从同一个 x 开始，不论该行是否显示 icon 或 check mark。
- **`internal/portrait/skeleton.go`**：`Shimmer` 是 GenUI 旧名，兼容名称保留为 `Skeleton` 的 alias。
- **`internal/portrait/skeleton.go`**：ReduceMotion 下 skeleton 保持静态 base fill，不调度动画帧。
- **`internal/portrait/switch.go`**：switch thumb 正常跟随 `Motion.Switch`；ReduceMotion 直接放到终点，不播放移动。
- **`internal/portrait/toast.go`**：toast 复用 ID 时更新可见 toast，而不是堆叠第二条；`ToastViewportBase` 拥有最新三条上限、timeout、focus pause 与 Escape dismissal。
- **`internal/portrait/tone_test.go`**：hairline tone 不表达语义边界，形状由 wash 承载，因此边框 token 是 calm line 而不是需要 3:1 对比的语义边界。
- **`internal/nativereview/checkpoints.go`**：checkpoint list 的 inset 让行 focus ring 留在 scroll viewport 内。
- **`internal/nativeui/dialog_dark_test.go`**：每个 modal dialog 都绘制共享的 paper sheet material，Confirm、Decision 与 Prompt 不再保留较亮的 pop surface。
- **`internal/nativeui/toast_test.go`**：success toast 只能来自显式完成通知；生成状态消失或空 selection 的 copy command 都不能捏造成功提示。
- **`internal/portrait/alert_test.go`**：alert title 与 body 都使用 UI style，层级由 title 的 weight 表达，不靠更小 size 制造反差。
- **`internal/portrait/decision.go`**：Decision 本身不写盘也不丢弃内容，所有磁盘行为属于 callbacks；调用方提供的值是已提交编辑，不按仍在输入的 keystroke 处理。
- **`internal/portrait/decision.go`**：Prompt 预选择文件名 stem 时保留扩展名不选，让用户继续输入时不会先替换扩展名。
- **`internal/portrait/form.go`**：field、menu、popover 与 dialog 的 control height 只能来自封闭的 Sizes ladder。
- **`internal/portrait/frame.go`**：Card 是带 hairline edge 的 opaque sheet，在 Paper、Chrome 与 Glass surface 上都安全。
- **`internal/portrait/provenance_test.go`**：token provenance 固定为 Space 拥有 accent、page 与 element colour，ink 使用共享 Wu Xing defaults；Sizes 来自 coss 三个桌面 control tier 并调成 22/28/32，Display、Title 与 Reading 保持 WebUI sizes 并采用 Arc tracking。
- **`internal/portrait/review_regressions_test.go`**：trigger 稍后重新出现或被重新启用时，绝不能从 Keep 偷回 focus。
