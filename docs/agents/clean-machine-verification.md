# 本地验证与干净机器验证

维护者的这台 Mac 装齐了 Feynman、Pi、Codex、Antigravity、Pandoc 等外部依赖（见 [GLOSSARY](../../GLOSSARY.md) 的“外部依赖”）。首装、缺依赖、Setup 卡片、就绪状态这类行为在这台机器上看不到真实结果，在这里实测既费时间也证明不了什么。验证因此分三处做。

## 分工

| 在哪里 | 做什么 | 不做什么 |
|---|---|---|
| 本机（实现 Agent） | `gofmt`、`go vet`、改动包的定向测试（`go test ./<包> -run <相关测试>`，需要时加 `-race`），以及能用夹具在 `ui.Tester` 里证明的行为。改动涉及外部依赖查找的包时，再用空 HOME 与最小 PATH 跑一次这些包的测试（见下文），防止测试依赖本机装了什么 | 不跑不带参数的 `scripts/verify.sh`、全量 `go test ./...` 或全量 race；不在本机做首装、缺依赖的实机验证 |
| GitHub CI | 全量 race 分片、Windows 交叉编译、注释棘轮（`scripts/verify.sh checks` 与 `race <group>`） | |
| Devin 云电脑 | 没有装过外部依赖的干净环境里，构建指定提交并按工单验收项实测、截图；macOS 之外也可以用它的 Windows 环境运行应用实测 | 不改代码、不推分支、不关 issue、不改标签 |

测试不能依赖本机装了哪些外部依赖：需要“已安装”或“未安装”的测试要自己注入就绪状态或在临时目录里放可执行文件。用下面的命令模拟没有任何外部依赖的环境（CI 的 Linux runner 就是这样）：

```sh
env GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" GOPATH="$(go env GOPATH)" \
  HOME="$(mktemp -d)" PATH="$(dirname "$(command -v go)"):/usr/bin:/bin" \
  go test ./<改动的包> -count=1
```

工单的验收项如果依赖“本机没有某个外部依赖”或“首次启动、没有应用数据”，就属于干净机器验证。实现 Agent 在 PR 合并后（或维护者指定的提交上）按下面的模板写好提示词交给维护者，维护者复制给 Devin。一组相关工单可以合成一次验证，减少云电脑的启动次数。

## Devin 能做到的范围

Devin 云电脑没有 computer use，不要求全量实测。正式构建（`go tool mygo build -skip-notarize`）不带 `mygo-automation`，只能用 macOS 系统 Accessibility 读界面、按按钮。能做的就做，做不到的记 BLOCKED 并写明原因。

- 按名称查找控件时同时限定角色：设置行的分组与行内的文本框常常同名，只按名称会命中外层分组。
- 需要往文本框输入或读取完整可访问树的验收项，可以另外按 [原生 Automation](native-automation.md) 的手动检查方式，用同一提交的 e2e 测试副本（`GOFLAGS=-tags=e2e` 与 `MYGO_AUTOMATION`）完成，并在报告里注明用的是哪个构建。首装与缺依赖的结论仍以正式构建为准。
- 截图只截应用窗口，不截整个屏幕。
- Windows 环境同样没有 computer use。键盘与菜单类验收可以用系统自带的输入注入（如 PowerShell 调用 `SendInput`）和 UI Automation 读取界面；做不到的项记 BLOCKED，CI 上的自动化测试仍是 Windows 行为的基础保证。

## Devin 提示词模板

把尖括号里的内容换成具体值。验收项逐条照抄工单里需要干净机器的那几条，不要改写成更宽的说法。照抄前对照相关 ADR 与工单：验收步骤不能要求规格不允许出现的界面，例如在已被 Setup 卡片代替的输入框里打字。

```text
你在 Devin 云电脑上为 Mark Go Go（GitHub: Bayern99/mark-go-go）做干净机器验证。只验证和报告，不改代码、不推分支、不关 issue、不改标签。不要安装或使用 Claude Code。

## 构建
- 提交：<完整 SHA>（对应 PR / 工单：<#编号列表>）
- 环境：macOS（记录系统版本与芯片架构）。用 go.mod 指定的 Go 版本，从该提交的干净检出运行 `go tool mygo build -skip-notarize`，使用 build/ 下产出的应用。
- 每个场景开始前，用全新的空目录作为应用数据目录：`MARKGOGO_USER_DATA=<新的空目录>` 启动应用二进制，确保是首次启动。

## 外部依赖的前提
- 开始前确认以下命令都不在 PATH，也不在 ~/.local/bin、~/.local/share/fnm/aliases/default/bin、~/.nvm/versions/node/*/bin、~/.volta/bin、~/.bun/bin、/opt/homebrew/bin、/usr/local/bin、/usr/bin、/bin：<feynman、pi、codex-acp、codex、agy、pandoc 中本次相关的命令>。逐个记录 `command -v` 与目录检查的结果。
- 某个场景要求“已安装”时：<写明安装方式，例如按 docs/feynman.md 的安装指南安装；或者在 ~/.local/bin 放一个可执行的占位脚本，只用来验证路径检测>。占位脚本得到的结果要在报告里标明“占位”。
- 需要登录或账号的步骤不要输入任何凭证，记为 BLOCKED 并写明卡在哪一步。

## 验收项
<逐条列出，每条写清楚操作步骤和期望结果，例如：
1. 启用 Feynman、打开一个工作区，进入 Settings / Plugins / Feynman。期望：页首只有一张 Setup 卡片，写明 Feynman CLI 未安装并列出找过的目录；任何分区都不出现 “open Feynman settings”。
2. ……>

## 证据
- 每条验收项至少一张应用窗口截图，文件名以验收项编号开头，同名保存 macOS Accessibility 树（JSONL）。用 e2e 测试副本完成的项改存 `go tool mygo-automation snapshot --full`，并注明构建。
- 按名称查找控件时同时限定角色。做不到的项记 BLOCKED 并写明卡在哪里，不要绕过界面直接改应用数据。
- 记录每一步的实际时间，用来核对界面上的时间戳。

## 报告
- 在 <工单 issue 编号> 下各发一条评论：首行写构建 SHA、系统版本、芯片架构和外部依赖检查结果；然后用表格逐条列出验收项，结果只用 PASS / FAIL / BLOCKED，附截图文件名和一句说明。
- 每个 FAIL 或验证中发现的新问题，单独开一个 issue：标题写成要修的行为，标签 bug、needs-triage、validation；正文写复现步骤、实际结果、期望结果、证据，并链接相关工单与 #291。同一原因的问题合成一个 issue。
- 最后在 <汇总 issue，例如 #291> 下发一条汇总评论：本次覆盖的工单、PASS / FAIL / BLOCKED 数量、新开的 issue 编号。
```
