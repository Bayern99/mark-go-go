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
- **`scripts/verify.sh`**：哪些测试跳过 race、哪些单独以非 race 运行、nativeui 如何分片，只在这个脚本里定义；CI 的 checks 与 race job 只调用 `verify.sh checks` 和 `verify.sh race <group>`，`verify_matrix_test.go` 保证 CI 矩阵与脚本的分组一致。不带参数时本地一次跑完全部 race 测试；macOS 上 nativeui 的反馈测试会真实运行，耗时远超 CI 的 Linux 分片，因此本地超时放宽到 90 分钟。
- **`internal/nativeui/feedback_main_thread_test.go`**：使用真实反馈窗口的测试只在 `mygo.RunOnMain` 或 `waitForFeedback` 的条件里读写 `Window` 状态；静态扫描从调用 `feedbackApp` 的测试出发，跟进同包测试 helper，发现测试线程上的读取即失败。
- **`internal/appversion/appversion.go`**：GUI、MCP server 和 markgogo CLI 共同报告同一个 appversion；构建可用 ldflags 覆盖版本。
- **`internal/fsutil/fsutil.go`**：Finder 启动的应用 PATH 不包含 shell 初始化，因此启动外部 CLI 时必须检查稳定的用户 bin 目录；fnm 的默认 alias 是稳定路径，per-shell multishell 目录不用。
- **`internal/hostterm/terminal.go`**：hostterm 在用户自己的系统终端中运行命令，不携带应用私有 profile 或环境；让用户能手工运行同一条命令。
- **`scripts/genplates/main.go`**：genplates 只用 Go 标准库处理锁定的 Wu Xing 源图，避免资产管线依赖系统图片 codec；裁剪保留完整宽度和中央垂直光口，得到精确 16:9。
- **`internal/nativeai/settings.go`**：External Agents 设置页如实显示本地 socket 的监听状态和最近一次真实调用；Open Recent 是应用自己的 submenu，MyGo 只刷新 role-based submenu。
- **`cmd/portrait-gallery/main.go`**：`portrait-gallery` 是独立的实时组件矩阵二进制，刻意不并入 Mark Go Go 应用二进制。
- **`internal/fsutil/fsutil_test.go`**：Finder 启动的进程没有 shell 初始化后的 PATH；测试按这种环境构造，迫使应用检查 Node version manager 与 package manager 的稳定安装位置。
- **`internal/nativeai/settings.go`**：home 下的长路径在设置行中用 `~` 缩写，保持 library 路径可读。
- **`main.go`**：markgogo CLI 与应用解析同一个 user data folder；覆盖该目录时必须同时移动应用数据位置。
- **`main.go`**：Open Recent 中同名文件逐级加入父文件夹直到可区分；无法靠文件夹区分时保留完整路径。
- **`main.go`**：Portrait 窗口尚未注册时，菜单命令回落到 front window，使 Open 仍能工作。
- **`scripts/genplates/main.go`**：downsampling 时 Catmull-Rom kernel 必须加宽并使用 edge-replicated normalized weights，以避免缩图 aliasing。
- **`internal/nativefeynman/scenes_test.go`**：验收 scene 必须绘制生产 surface，并用只有该 surface 拥有的 witness control 证明；welcome cache 预热只为导出确定性，Pass 2 acceptance set 不得缩小。
