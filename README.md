# Mark Go Go

[English](README.en.md) · [致谢与许可](ACKNOWLEDGMENTS.md)

**一个原生的 Markdown 编辑器，用 Go 写成，建在 [MyGo](https://github.com/egoist/mygo) 上。** 它让你本机的 AI Agent 把一篇文档整理成能逐项核对出处的阅读视图。

[下载](#安装) · [GenUI 怎么工作](#genui把一篇文档变成可核对的阅读视图) · [从源码运行](#从源码运行) · [更新日志](CHANGELOG.md)

![Mark Go Go：一篇 Markdown 文档的 GenUI 阅读视图，由摘要卡、表格和图表组成](docs/images/readme/hero-genui.png)

<sub>macOS 实际界面。</sub>

## 为什么有这个项目

Markdown 无处不在：笔记、文档，还有 Agent 写出来的计划和报告。写它的工具很多，读一篇长文档却还是从头滚到尾。

生成式界面（Generative UI）给了另一种读法。[OpenUI](https://github.com/thesysdev/openui) 定义了一种让模型直接输出界面的语言，一篇长文可以变成卡片、表格和图表。它的官方运行时都在浏览器里；Mark Go Go 用 Go 实现了 OpenUI Lang 1.0，并用 MyGo 原生渲染，不嵌 WebView。

研究、阅读和写作因此可以待在同一个窗口：文档在中间，阅读视图和 [Feynman](https://feynman.is) 研究面板在旁边，原文始终是磁盘上那份普通的 `.md` 文件。

## 建在什么之上

- **[MyGo](https://github.com/egoist/mygo)**：窗口与控件的基础。整个界面由 Go 直接绘制，没有 Electron、WebView 或 Node.js。
- **[OpenUI Lang 1.0](https://github.com/thesysdev/openui) 与 [A2UI 1.0](https://github.com/google/A2UI)**：GenUI 视图的语言和文件信封。解析、求值和渲染在这里用 Go 重新实现，并通过上游的 1.0 一致性用例。
- **[Feynman](https://feynman.is)、[Pi](https://github.com/earendil-works/pi)、[Codex](https://github.com/openai/codex)、Antigravity**：都是你本机安装的 CLI。应用不内置模型，也不保存第三方凭证。

界面风格、字体、图标与其余参考见 [致谢与许可](ACKNOWLEDGMENTS.md)。

## GenUI：把一篇文档变成可核对的阅读视图

1. 在文档中央从 **Preview** 切到 **GenUI**，点 **Generate**。
2. 应用把这一篇文档交给你选的本机 Agent。每次生成在独立的临时目录里进行，Agent 只拿到这一篇。
3. Agent 用 OpenUI Lang 写出卡片、表格和图表，视图逐张出现。
4. 结果通过格式校验后才保存，存成文档旁的 `.<文件名>.genui.json`。Markdown 原文一个字节都不改。
5. 原文改动后，依据已变的卡片会标成过时，可以只重新生成这些卡片，也可以退回上一版视图。

![GenUI 卡片的出处：点击出处预览依据的原文摘录，再打开 Markdown 跳回原文](docs/images/readme/genui-source.png)

- **只读。** AI 整理文档，不替你改文档。关掉 GenUI，文档回到 Preview，已保存的视图留在磁盘上。
- **有出处。** 每张卡片指回它依据的章节。悬停或聚焦卡片会显示出处按钮，点击出处可预览原文摘录，再打开 Markdown 跳回原文。
- **不绑定厂商。** Codex、Pi、Antigravity 或任何 ACP Agent 都可以做后端，四种地位相同。
- **格式公开。** 视图是一个普通 JSON 文件，[格式有文档](docs/genui/view-format.md)。其他 Agent 也可以用 `markgogo genui write` 写入视图。

实现上，OpenUI Lang 的语法解析、表达式求值、五十个组件的目录和原生渲染都是 Go 代码：[语言模块](internal/openuilang/) · [组件目录](internal/genuikit/) · [原生阅读器](internal/nativegenui/)。为什么这样做，见 [ADR 0011](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0011-openui-lang-statements-in-a2ui.md) 与 [ADR 0018](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0018-genui-backends-and-orchestrator.md)；四种后端的安装与登录见 [GenUI 后端](docs/genui/backends.md)。

## 其余的部分

### 编辑器

在渲染后的 **Preview** 里直接修改，或按 `⌘E` 切到 **Markdown** 源码。两种视图共用一份文本和一条撤销历史。保存只改写你编辑过的块，其余内容的原始字节保持不变。

Preview 支持标题章节折叠、数学公式、Mermaid 图表、脚注，以及可拖动调宽的表格。批注以 `<!-- note: … -->` 注释写在原文里，在任何 Markdown 工具里都还能看到。

### 研究面板（Feynman，默认关闭）

在文档旁的第二张纸页上与本机安装的 Feynman 对话：检索文献、审阅、写作、核对引用。对话跟着文件夹工作区走，切换文档不中断。

Feynman 对正文的修改都以提案出现，你逐条比较、接受或拒绝，接受后可以一步撤销。应用沿用你在命令行里已有的 Feynman 配置，会话也与命令行共享。配置细节见 [Feynman 插件](docs/feynman.md)。

![研究面板与提案审阅：Feynman 的修改提案显示在文档里，等待接受或拒绝](docs/images/readme/feynman-review.png)

### Git 检查点（默认关闭）

为单篇文档保存本地快照，与当前内容比较，或恢复到旧版本。在 Git 仓库里，快照是独立的本地引用，不影响你的分支和暂存区。

### 外部 Agent（默认关闭）

打开本机通道后，你在终端里运行的 Codex、Pi 等 Agent 可以用 `markgogo` 命令读取当前工作区、提交修改提案、新建文档或写入阅读视图。修改提案要你接受才写入原文。通道是用户数据目录里的一个 Unix socket，不开网络端口，不用 Token。命令与协议见 [外部 Agent 与 markgogo](docs/external-agents.md)。

### 工作区与十六境

一个窗口可以打开多个文件夹工作区，打开的文档在侧栏竖排列出，`⌘K` 命令栏搜索文档、文件、标题和命令。每个工作区可以选一个 Space，共十六境，取自中国传统五行色，各带浅色和深色两套，用来区分不同的文件夹。

![Settings / Appearance：十六境画廊](docs/images/readme/appearance-spaces.png)

| 快捷键 | 操作 |
|---|---|
| `⌘K` / `⌘T` | 命令栏 |
| `⌘E` | 切换 Preview 与 Markdown 源码 |
| `⌘0` / `⌥⌘0` | 收起或显示左侧栏 / 右侧研究面板 |
| `⌘,` | 设置 |
| `Ctrl+Tab` | 在最近的文档之间往返 |

## 安装

从 [Releases](https://github.com/Bayern99/mark-go-go/releases) 下载 `mark-go-go-<版本>-arm64.dmg`，把应用拖进“应用程序”文件夹。

安装包是临时签名（ad hoc），没有经过 Apple 公证。首次打开时 macOS 会阻止启动，到“系统设置 → 隐私与安全性”里点“仍要打开”。

打开一个放 Markdown 的文件夹就可以开始。GenUI 默认开启，但需要你本机装好并登录至少一个 Agent CLI，见 [GenUI 后端](docs/genui/backends.md)。

## 开始之前要知道的

- **平台**：只发布 macOS（Apple 芯片）安装包。CI 在 Linux 上运行全部自动化测试，但 Linux 没有在真机上验证过；不支持 Windows。
- **AI**：应用不提供模型、账户或订阅。AI 功能调用你自己安装和登录的 CLI，用量与数据处理遵循各提供商的条款。
- **你的文档去哪里**：应用不会自行把文档发给任何服务。只有在你启用 GenUI、Feynman 或外部通道并主动使用时，文档内容才交给你配置的本机 Agent。Markdown 里引用的远程图片会通过 HTTPS 下载显示。
- **没有的东西**：云同步、多人协作、账户系统。
- **验证**：每次提交在 CI 上运行格式检查、`mygo vet` 和全部包的 `-race` 测试。macOS 真机上的历史验收记录见 [docs/acceptance.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/acceptance.md)。

## 从源码运行

需要 [go.mod](go.mod) 指定的 Go 版本，不需要 Node.js。

```sh
go tool mygo dev      # 本地运行
go tool mygo build    # 构建当前平台的安装包
scripts/verify.sh     # 与 CI 相同的检查：gofmt、仓库不变量与注释棘轮、mygo vet，以及全部包的测试（-race，个别测试按 CI 不开 race）
```

## 文档

- [DESIGN.md](DESIGN.md)：界面信息呈现原则。
- [docs/genui/view-format.md](docs/genui/view-format.md) · [docs/genui/backends.md](docs/genui/backends.md)：阅读视图的格式与后端。
- [docs/external-agents.md](docs/external-agents.md) · [docs/feynman.md](docs/feynman.md)：外部 Agent 与 Feynman 插件。
- [CHANGELOG.md](CHANGELOG.md) · [LICENSE](LICENSE)
