# Mark Go Go

以代码、测试和配置确认当前行为。

- 本地验证：改动后运行 `scripts/verify.sh fast ./<改动包>`（检查格式、仓库不变量与注释棘轮、`go vet` 和改动包测试）；全量 `-race` 交给 GitHub CI。
- 环境约束：本机不启动 VM/容器（Docker/Colima/Lima/QEMU）；不做 Windows 测试；Issues 用 `gh` 操作 `Bayern99/mark-go-go`。
