# Mark Go Go

[English](README.en.md) · [致谢与许可](ACKNOWLEDGMENTS.md)

Mark Go Go 是一个用 Go 写的原生 Markdown 编辑器，建在 [MyGo](https://github.com/egoist/mygo) 上。它调用本机 AI Agent，把一篇 Markdown 文档整理成能逐项核对出处的 GenUI 阅读视图。

[下载](#安装) · [GenUI 怎么工作](#把一篇文档变成-genui-阅读视图) · [从源码运行](#从源码运行) · [更新日志](CHANGELOG.md)

![Mark Go Go 的 GenUI 阅读视图，包含摘要卡、表格和图表](docs/images/readme/hero-genui.png)

<sub>这是 macOS 上的实际界面。</sub>

## 为什么有这个项目

写 Markdown 的工具很多，但读一篇长报告或计划时，还是只能从头滚到尾。

生成式界面提供了另一种读法。[OpenUI](https://github.com/thesysdev/openui) 定义了一种让模型输出卡片、表格和图表的语言，它的官方运行时和组件库都在浏览器里运行。Mark Go Go 用 Go 重写了 OpenUI Lang 1.0 运行时和全部 50 个组件，由 MyGo 原生渲染，不嵌 WebView。

研究、阅读和写作可以在同一个窗口里完成。文档在中间，阅读视图和 [Feynman](https://feynman.is) 研究面板开在旁边。磁盘上的文档还是那份普通的 `.md` 文件。

## 建在什么之上

- **[MyGo](https://github.com/egoist/mygo)。** Go 负责绘制整个界面，不依赖 Electron、WebView 或 Node.js。
- **[OpenUI Lang 1.0](https://github.com/thesysdev/openui) 与 [A2UI 1.0](https://github.com/google/A2UI)。** 这两套规范定义阅读视图的语言和外层 JSON 格式。Mark Go Go 用 Go 重写了语法解析器、表达式求值器和全部 50 个 OpenUI 组件，涵盖卡片、表格、图表、SVG 和表单控件，支持命名可选参数、模板复用、`@Where` 条件筛选与 `@Submit` 表单规则校验，并通过上游 1.0 一致性用例。
- **[Feynman](https://feynman.is)、[Pi](https://github.com/earendil-works/pi)、[Codex](https://github.com/openai/codex) 和 Antigravity。** 这些都是本机安装的 CLI。应用不内置模型，也不保存第三方凭证。

界面参考、字体和图标列在 [致谢与许可](ACKNOWLEDGMENTS.md)。

## 把一篇文档变成 GenUI 阅读视图

1. 在文档中央从 Edit 或 Read 切到 GenUI，点 Generate。
2. 应用只把这一篇文档传给选定的本机 Agent。每次生成都在独立的临时目录里执行。
3. Agent 用 OpenUI Lang 写出卡片、表格和图表，阅读视图逐张显示出来。
4. 应用先做确定性本地整理并通过硬门禁校验后，把结果存成文档旁的 `.<文件名>.genui.json`。Markdown 原文一个字节都不改。
5. 文档改动后，依据已变章节的卡片会标为过期，可一键 Refresh 刷新，也可用 Adjust… 只改选中的语句块或退回上一版阅读视图。

![GenUI 卡片的出处预览，以及跳回 Markdown 原文的按钮](docs/images/readme/genui-source.png)

- **只读。** Agent 只整理文档，不改写文档。关掉 GenUI 后，界面回到 Edit，已保存的阅读视图留在磁盘上。
- **可核对出处。** 每张卡片都指回它依据的章节。悬停或聚焦卡片会显示出处按钮。点击出处按钮可预览原文摘录，再点 Open in Markdown 跳回对应章节；出处还支持原句或表格单元格锚点，公式浮层里的派生数字可直接跳回原表对应单元格。
- **不绑定厂商。** Codex、Pi、Antigravity 或任何 ACP Agent 都可以作为后端，四者支持程度相同。
- **开放文件格式。** 阅读视图是一个普通 JSON 文件，格式见 [视图格式文档](docs/genui/view-format.md)。其他 Agent 也可以用 `markgogo genui write` 写入阅读视图。

这套 Go 实现分在三个包里：[语言模块](internal/openuilang/)、[组件目录](internal/genuikit/)、[原生阅读器](internal/nativegenui/)。设计取舍见 [ADR 0011](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0011-openui-lang-statements-in-a2ui.md) 和 [ADR 0018](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0018-genui-backends-and-orchestrator.md)。四种后端的安装与登录见 [GenUI 后端](docs/genui/backends.md)。

## 其余的部分

### 编辑器

文档顶部的视图切换提供 `Read`、`Edit`、`Source` 和 `GenUI`。Read 隐藏插入光标并锁定编辑以防误触，保留划选跟读、复制、链接跳转与章节折叠；在 Edit 里直接修改渲染后的文档，或按 `⌘E` 在 Edit 与 Source（Markdown 原文）之间切换。三个视图共用一份文本和一条撤销历史。保存只改写编辑过的块，文件其余部分的原始字节保持不变。

在 Read 或 Edit 中按 `⌘⇧F`（或点文档栏上的专注按钮）可切换 Focus Mode，淡化周围文字；专注范围可在 Settings → Editor → Focus scope 中选 Paragraph 或 Sentence。

![Read 阅读视图开启 Focus Mode，柔化周围段落并聚焦当前阅读段落](docs/images/readme/focus-reading.png)

Edit 与 Read 视图支持标题章节折叠、数学公式、Mermaid 图表、脚注，以及可拖动调宽的表格。编辑器把批注写成 `<!-- note: ... -->` HTML 注释存在 Markdown 原文里，其他 Markdown 编辑器也能读取。

### 研究面板

此面板默认关闭。它在文档旁边打开，用来调用本机安装的 Feynman CLI 进行文献检索、审阅、写作和核对引用。对话按工作区保存，切换文档时保持打开。

Feynman 提出的每处修改都以提案出现，可逐条比较、接受或拒绝。接受后可以一步撤销。应用沿用现有的 Feynman CLI 配置，并共享命令行会话。配置细节见 [Feynman 配置说明](docs/feynman.md)。

![文档旁的研究面板，展示 Feynman 提出的待审阅修改提案](docs/images/readme/feynman-review.png)

### Git 检查点

此功能默认关闭。可为单篇文档保存本地快照、与当前文本比较，或恢复到旧版本。在 Git 仓库里，应用把快照存成独立的本地引用，不改动分支和暂存区。

### 外部 Agent

此功能默认关闭。打开本机通道后，终端里的 Codex、Pi 等 Agent 可以运行 `markgogo` 命令读取当前工作区、提交修改提案、新建文档或写入阅读视图。修改提案只有经确认接受后才会写入 Markdown 原文。本机通道使用用户数据目录里的 Unix socket，不开网络端口，不用 Token。命令与协议见 [外部 Agent 与 markgogo](docs/external-agents.md)。

### 工作区与十六境

一个窗口可以打开多个文件夹工作区。侧栏竖排列出已打开的文档，`⌘K` 命令栏搜索文档、文件、标题和命令。

每个工作区可以选用十六境中的一个 Space，配色取自中国传统五行色。每个 Space 都有浅色和深色两套配色，方便区分不同工作区。

![设置中 Appearance 页面的十六境画廊](docs/images/readme/appearance-spaces.png)

| 快捷键 | 操作 |
|---|---|
| `⌘K` 或 `⌘T` | 打开命令栏 |
| `⌘E` | 切换 Edit 与 Source（Markdown 原文） |
| `⌘⇧F` | 在 Read 或 Edit 中切换 Focus Mode |
| `⌘0` | 收起或显示左侧栏 |
| `⌥⌘0` | 收起或显示右侧研究面板 |
| `⌘,` | 打开设置 |
| `Ctrl+Tab` | 在最近的文档之间切换 |

## 安装

1. 从 [Releases](https://github.com/Bayern99/mark-go-go/releases) 下载 `mark-go-go-<版本>-arm64.dmg`，把应用拖进「应用程序」。
2. 安装包使用固定自签名证书签名、未经 Apple 公证，每个新下载的版本首次打开时会被 macOS 拦住。打开「系统设置」→「隐私与安全性」，点「仍要打开」。不要点「移到废纸篓」。每个新下载的版本都要做一次。保持 Gatekeeper 开启。
3. 在本机安装并登录至少一个 Agent CLI，然后在设置里选择后端。已安装的后端可能会被预选；请再点一次该后端卡片，把它保存为你的选择。见 [GenUI 后端](docs/genui/backends.md)。
4. 这时 macOS 会询问是否允许访问「文稿」和「下载」。请选「允许」。Agent CLI 启动时会读取它们登记在这些文件夹里的项目配置。Mark Go Go 不会自行扫描或读取你在「文稿」和「下载」中的其他文件（只读写你主动打开的工作区和文档）。用同一证书签名的版本升级后，macOS 会沿用已有授权。从旧的 ad-hoc 版本首次升级、更换证书，或 Agent 访问「桌面」等其他受保护文件夹时，仍可能再次询问。
5. 如果点了「不允许」：打开「系统设置」→「隐私与安全性」→「文件与文件夹」→ Mark Go Go，重新打开访问。也可以在「完全磁盘访问」里加入 Mark Go Go，一次覆盖所有位置。若生成 90 秒没有任何输出，应用会提前报错并提示这一点。

打开一个放 Markdown 文件的文件夹就可以开始。GenUI 默认开启。签名说明见 [macOS 签名](docs/macos-signing.md)。

## 开始之前要知道的

- **仅发布 Apple 芯片的 macOS 安装包。** CI 在 Linux 上运行全仓测试，并在 macOS 上验证原生窗口和平台相关功能。我们尚未在 Linux 真机上验证应用。应用不支持 Windows。
- **自带本机 AI CLI。** 应用不提供模型、账户或订阅。AI 功能调用本机自行安装和登录的 CLI，用量与数据处理遵循各提供商的条款。
- **文档默认留在本地。** 应用不会自行把文档发给任何服务。只有主动启用并调用 GenUI、研究面板或本机通道时，文档内容才会传给配置的本机 Agent。应用会通过 HTTPS 下载 Markdown 中引用的远程图片以供显示。
- **不包含云端功能。** Mark Go Go 没有云同步、多人协作和账户系统。
- **自动化验证。** 每次提交在 CI 上运行格式检查、`mygo vet` 和全部包的 `-race` 测试。macOS 真机上的历史验收记录见 [docs/acceptance.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/acceptance.md)。

## 从源码运行

需要 [go.mod](go.mod) 指定的 Go 版本，不需要 Node.js。

```sh
go tool mygo dev      # 本地运行
go tool mygo build    # 构建当前平台的安装包
MARKGOGO_SIGN_IDENTITY="Mark Go Go Local Signing" go tool mygo build
scripts/verify.sh fast ./...  # 日常检查，运行格式检查、go vet 和快速测试
scripts/verify.sh     # 检查格式和依赖，运行仓库测试、go vet、Staticcheck、mygo vet、构建及全量竞态测试
```

自己构建默认是 ad-hoc 签名，每次重新构建都会被重新询问文件夹权限。想避免这一点，先运行一次 `scripts/setup-signing.sh`，再设置 `MARKGOGO_SIGN_IDENTITY`。从 Terminal 直接运行可执行文件时，授权按 Terminal 计算，不按 Mark Go Go 计算。

## 文档

- [DESIGN.md](DESIGN.md) 说明界面信息呈现原则。
- [docs/macos-signing.md](docs/macos-signing.md) 说明本地自签名证书与发布构建。
- [docs/genui/view-format.md](docs/genui/view-format.md) 和 [docs/genui/backends.md](docs/genui/backends.md) 说明阅读视图的格式与后端。
- [docs/external-agents.md](docs/external-agents.md) 和 [docs/feynman.md](docs/feynman.md) 说明外部 Agent 与研究面板。
- [CHANGELOG.md](CHANGELOG.md) 和 [LICENSE](LICENSE) 包含更新日志与许可协议。
