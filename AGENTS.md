# Mark Go Go

以代码、测试和配置确认当前行为。

- 本地验证：改动后运行 `scripts/verify.sh fast ./<改动包>`（检查格式、仓库不变量与注释棘轮、`go vet` 和改动包测试）；全量 `-race` 交给 GitHub CI。
- 环境约束：本机不启动 VM/容器（Docker/Colima/Lima/QEMU）；不做 Windows 测试；Issues 用 `gh` 操作 `Bayern99/mark-go-go`，分诊见 [triage-labels.md](docs/agents/triage-labels.md)。
- 领域与协作约定：术语见 [GLOSSARY.md](GLOSSARY.md)，领域文档布局见 [domain.md](docs/agents/domain.md)，子任务、依赖与 PR 边界见 [issue-tracker.md](docs/agents/issue-tracker.md)。
- 界面改动：先读 [DESIGN.md](DESIGN.md) 的「信息呈现原则」，只在维护者明确要求时修改它。
- 原生窗口、菜单或恢复验证：`scripts/native-automation-smoke.sh`（原生 smoke）、`scripts/native-feynman-qa.sh`（Feynman 窄窗）、`scripts/release-check.sh`（发布候选包）。
- 发版流程与日期版本号（CalVer）规则：见 [releasing.md](docs/agents/releasing.md)。
