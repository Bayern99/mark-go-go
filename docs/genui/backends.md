# GenUI 后端

AI 相关的设置分在两处，作用不同：

- **Settings / Plugins / GenUI**：选择哪个 Agent 为当前文档生成阅读视图。Agent 只收到这篇文档，产出的视图经应用校验后才保存。
- **Settings / External Agents**：让你在终端里运行的 Agent 读写整个工作区。见 [外部 Agent 与 markgogo](../external-agents.md)。

三个插件都在 **Settings / Plugins** 或命令栏里单独开关。GenUI 默认开启，Feynman 和 Git 默认关闭。关闭 GenUI 后，文档回到 Preview，已保存的视图不会删除。

可选四种后端，没有默认指定的厂商。首次使用以及窗口重新获得焦点时按 `codex-acp`、`pi`、`agy` 的顺序轻探测已安装的命令；Codex 必须同时找到 `codex-acp` 与 `codex`。这一步只解析路径，不启动进程；找不到时显示 **Not set up**，不选择后端或模型，用户明确选择后不再被自动探测替换。**Check again** 也只重新解析路径；**Test & Refresh** 只读取命令版本和模型列表，不会发送文档内容。模型和思考等级直接在 **Settings / Plugins / GenUI** 中选择，命令和参数在 **Advanced** 中修改。

| 后端 | 安装 | 登录 | 说明 |
|---|---|---|---|
| Codex | `codex-acp`，它会调用底层的 `codex`。可用 `CODEX_PATH` 指定 `codex` 的路径，用 `codex-acp --version` 自检 | `codex login`，或在设置页点 **Sign in in Terminal** | 通过 ACP 连接，模型和思考等级以会话声明的选项为准 |
| Pi | 安装 `pi`，确保终端里能运行它 | 先在设置页选模型，再在终端运行 `pi auth login <provider>` | 直接连接 `pi --mode rpc`，不经过 ACP。每次生成启动一个新进程，并加载应用自带的守卫扩展，把读取限制在本次生成的临时目录、写入限制在该目录的 `out.json`。守卫未确认加载时不会生成 |
| Antigravity | 安装提供 `agy` 命令的 Antigravity CLI | `agy acp --login` | 通过 ACP 连接 |
| Custom ACP | 任何通过标准输入输出使用 ACP 协议的 Agent | 使用该 Agent 自己的登录命令 | 在 **Advanced** 中填写命令和参数 |

每次生成都在独立的临时目录中进行，结果通过格式校验后才会替换现有视图。视图格式见 [view-format.md](view-format.md)。
