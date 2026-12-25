# GenUI 后端

AI 相关的设置分在两处，作用不同：

- **Settings / Plugins / GenUI**：选择哪个 Agent 为当前文档生成阅读视图。Agent 只收到这篇文档，产出的视图经应用校验后才保存。
- **Settings / External Agents**：让你在终端里运行的 Agent 读写整个工作区。见 [外部 Agent 与 markgogo](../external-agents.md)。

三个插件都在 **Settings / Plugins** 或命令栏里单独开关。GenUI 默认开启，Feynman 和 Git 默认关闭。关闭 GenUI 后，文档回到 Preview，已保存的视图不会删除。

可选四种后端，没有默认指定的厂商。首次使用以及窗口重新获得焦点时按 `codex-acp`、`pi`、`agy` 的顺序轻探测已安装的命令；Codex 必须同时找到 `codex-acp` 与 `codex`。这一步只解析路径，不启动进程；找不到时显示 **Not set up**，不选择后端或模型，用户明确选择后不再被自动探测替换。**Check again** 也只重新解析路径；**Test & Refresh** 只读取命令版本和模型列表，不会发送文档内容。模型和思考等级直接在 **Settings / Plugins / GenUI** 中选择，命令和参数在 **Advanced** 中修改。

后端未设置、未安装、需登录、版本过旧或无法运行时，**Settings / Plugins / GenUI** 页首显示可关闭的分步 Setup 卡片（开始引导后，直到当前文档生成第一个阅读视图前都保留）：选择后端、按安装说明与自检命令安装、点击 **Load models**、按需登录，最后点击 **Generate reading view**。已安装的后端排在前面并预选；**Open guide** 打开对应文档。只有点击 **Load models**（或 **Test & Refresh**）才启动后端读取模型，只有点击 **Generate reading view** 才把当前文档交给后端。文档的 GenUI 视图与 GenUI 面板只显示当前步骤和 **Set up GenUI…** 紧凑卡片，跳到设置页继续；已有阅读视图保持显示，只有生成操作被紧凑卡片代替。

| 后端 | 安装 | 登录 | 说明 |
|---|---|---|---|
| Codex | `codex-acp`，它会调用底层的 `codex`。可用 `CODEX_PATH` 指定 `codex` 的路径，用 `codex-acp --version` 自检 | `codex login`，或在设置页点 **Sign in in Terminal** | 通过 ACP 连接，模型和思考等级以会话声明的选项为准 |
| Pi | 安装 `pi`，确保终端里能运行它，用 `pi --version` 自检 | 在引导卡片填写 provider，复制或在终端运行 `pi auth login <provider>`；模型与 provider 都为空时也会显示这个命令 | 直接连接 `pi --mode rpc`，不经过 ACP。每次生成启动一个新进程，并加载应用自带的守卫扩展，把读取限制在本次生成的临时目录、写入限制在该目录的 `out.json`。守卫未确认加载时不会生成 |
| Antigravity | 安装提供 `agy` 命令的 Antigravity CLI | `agy acp --login` | 通过 ACP 连接 |
| Custom ACP | 任何通过标准输入输出使用 ACP 协议的 Agent | 使用该 Agent 自己的登录命令 | 在 **Advanced** 中填写命令和参数 |

在 macOS 上，第一次选定后端时，系统可能询问是否允许访问「文稿」和「下载」。请选「允许」。已安装的后端可能会被预选；请再点一次该后端卡片。Agent CLI 启动时会读取它们登记在这些文件夹里的项目配置。应用不会自行扫描或读取你在「文稿」和「下载」中的其他文件（只读写你主动打开的工作区和文档）。点错了或需要恢复的步骤见 [README 的安装说明](../../README.md#安装)。

每次生成都在独立的临时目录中进行，结果通过格式校验后才会替换现有视图。视图格式见 [view-format.md](view-format.md)。
