# Feynman 插件

[Feynman](https://feynman.is) 是 Companion 开发的开源（MIT）研究代理 CLI，基于 Pi 代理运行时和 alphaXiv 构建。Mark Go Go 通过 `feynman --mode rpc` 连接你已安装的 Feynman（[安装指南](https://feynman.is/docs/getting-started/setup)）。

窗口宽度在 1180 点以上时，它显示为文档旁可调宽的第二张纸页，较窄时显示为抽屉。

- **Chat**：用 **Actions** 按钮或输入 `/` 调用工作流与命令，可以选择模型和思考级别、附加论文或图片、查看工具调用与引用。
- **Files**：打开 Feynman 生成的报告和草稿。
- **alphaXiv**：管理论文上下文。
- **Review**：比较并接受或拒绝对 Markdown 的修改提案，接受后可以一步撤销。

同一工作区内切换文档时，对话和未发送的草稿都会保留。

## 配置

Feynman 启动前，应用把 `~/.feynman` 中已有的凭据、模型、记忆、MCP 配置、技能、提示、扩展、包和会话链接到应用自己的配置目录，不覆盖其中已有的私有文件。链接后，会话和全局 MCP 的修改与命令行版的 Feynman 共享。项目信任列表由应用单独保存，默认拒绝，只批准应用管理的工作目录。Windows 上这一步使用符号链接，需要开启开发者模式或具备创建符号链接的权限，失败时不会改用复制。
