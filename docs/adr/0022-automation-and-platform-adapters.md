# ADR 0022 · 自动化、宿主平台适配与本地脚本

Status: accepted

## Context

持续集成、打包脚本、原生自动化脚本与若干小型平台适配没有独立的架构 ADR。相关约束过去散落在 workflow、脚本与 Go 文件注释里。

## Decision

自动化入口必须同时保持拉取请求快速反馈、主分支完整验证与跨平台编译约束。脚本不得依赖容器或本机额外安装；平台差异由小型适配层集中承载。

## Consequences

代码层约束集中到本文件的 `代码层决定` 一节，源码中不再依赖注释保存这些约束。

## 代码层决定

- **`.github/workflows/ci.yml`**：文档-only pull request 不启动 runner；当前没有 required check，因为路径过滤后的 required workflow 会保持 pending 并阻塞合并。main 上每个提交始终运行完整套件且不被后续提交取消。对比测试把 Light 与 Dark 分到独立机器，并各编译一次 nativeui race binary。
- **`internal/appversion/appversion.go`**：GUI、MCP server 和 markgogo CLI 共同报告同一个 appversion；构建可用 ldflags 覆盖版本。
- **`internal/fsutil/fsutil.go`**：Finder 启动的应用 PATH 不包含 shell 初始化，因此启动外部 CLI 时必须检查稳定的用户 bin 目录；fnm 的默认 alias 是稳定路径，per-shell multishell 目录不用。
- **`internal/hostterm/terminal.go`**：hostterm 在用户自己的系统终端中运行命令，不携带应用私有 profile 或环境；让用户能手工运行同一条命令。
- **`scripts/genplates/main.go`**：genplates 只用 Go 标准库处理锁定的 Wu Xing 源图，避免资产管线依赖系统图片 codec；裁剪保留完整宽度和中央垂直光口，得到精确 16:9。
- **`internal/nativeai/settings.go`**：External Agents 设置页如实显示本地 socket 的监听状态和最近一次真实调用；Open Recent 是应用自己的 submenu，MyGo 只刷新 role-based submenu。
