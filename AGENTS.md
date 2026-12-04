# Mark Go Go

以代码、测试和配置确认当前行为。用命名、结构和测试表达意图。代码注释保留工具指令和许可证。
注释棘轮测试强制执行该规则，`.devin/skills/delete-comment` 是清理流程。

- 术语与决策：[GLOSSARY.md](GLOSSARY.md) · [相关 ADR](docs/adr/)。
- Issues：用 `gh` 操作 `Bayern99/mark-go-go`。分诊见 [triage-labels.md](docs/agents/triage-labels.md)。
- 界面改动：涉及布局、排版、组件或交互时读 [DESIGN.md](DESIGN.md)。其中「信息呈现原则」只在维护者明确要求时修改，`TestDesignPrinciplesLocked` 锁定全文；功能、菜单层级或组件重构不顺带改动它。
- 原生窗口、菜单或恢复验证：[原生 Automation](docs/agents/native-automation.md)。
- 不接入 Claude Code：外部 Harness、提示词、`SKILL.md`、文档与验收都不包含 Claude Code。
- 本地验证：改动后运行 `scripts/verify.sh fast ./<改动包>`（检查格式、仓库不变量与注释棘轮、`go vet` 和改动包测试）；全量 `-race` 交给 GitHub CI。
- 验证分工：本机已装齐外部依赖，只做基本验证（格式、vet、改动包的定向测试）；全量测试交给 GitHub CI，首装与缺依赖的实机验证交给 Devin 云电脑。见 [本地验证与干净机器验证](docs/agents/clean-machine-verification.md)。
- 本机不启动虚拟机或容器：不运行 Docker、Colima、Lima、QEMU 等，也不为此安装任何软件。需要 Linux 上的验证时，只用 GitHub 的云端 CI。
- 不做 Windows 测试：Windows 不是目标平台，不跑 Windows CI、不做 Windows 交叉编译检查、不做 Windows 实机验证，Windows 相关问题不阻塞任何合并或发版。
