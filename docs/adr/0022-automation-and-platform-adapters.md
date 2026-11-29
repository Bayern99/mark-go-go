# ADR 0022 · 自动化、宿主平台适配与本地脚本

Status: accepted

## Context

持续集成、打包脚本、原生自动化脚本与若干小型平台适配没有独立的架构 ADR。相关约束过去散落在 workflow、脚本与 Go 文件注释里。

## Decision

自动化入口必须同时保持拉取请求快速反馈、主分支完整验证与跨平台编译约束。脚本不得依赖容器或本机额外安装；平台差异由小型适配层集中承载。

## Consequences

代码层约束集中到本文件的 `代码层决定` 一节，源码中不再依赖注释保存这些约束。

## 代码层决定

以下摘要按主题归纳迁入条目，原文约束保留在“迁移原文”中，便于追溯到删除前的代码位置。

- 文档-only pull request 不启动 runner；当前没有 required check，因为路径过滤后的 required workflow 会保持 pending 并阻塞合并。main 上每个提交始终运行完整套件且不被后续提交取消。对比测试把 Light 与 Dark 分到独立机器，并各编译一次 nativeui race binary。
- GUI、MCP server 和 markgogo CLI 共同报告同一个 appversion；构建可用 ldflags 覆盖版本。
- Finder 启动的应用 PATH 不包含 shell 初始化，因此启动外部 CLI 时必须检查稳定的用户 bin 目录；fnm 的默认 alias 是稳定路径，per-shell multishell 目录不用。
- hostterm 在用户自己的系统终端中运行命令，不携带应用私有 profile 或环境；让用户能手工运行同一条命令。
- genplates 只用 Go 标准库处理锁定的 Wu Xing 源图，避免资产管线依赖系统图片 codec；裁剪保留完整宽度和中央垂直光口，得到精确 16:9。
- External Agents 设置页如实显示本地 socket 的监听状态和最近一次真实调用；Open Recent 是应用自己的 submenu，MyGo 只刷新 role-based submenu。

### 迁移原文

- **.github/workflows/ci.yml:5**：Documentation-only pull requests start no runner. No job here is a required check: a path-filtered required workflow stays pending and blocks the merge. Require a check only after moving this filter into the jobs, so a skipped job still reports success.
- **.github/workflows/ci.yml:22**：Every commit on main runs the whole suite, documentation included, and is never cancelled by a newer one.
- **.github/workflows/ci.yml:73**：Contrast rasterizes every Space × Light/Dark; it dominated one round-robin shard. Run Light and Dark on their own machines, and compile the nativeui race binary once per job.
- **internal/appversion/appversion.go:1**：Package appversion reports the version of the Mark Go Go build that is running. The GUI, the MCP servers and the markgogo CLI all answer with it.
- **internal/appversion/appversion.go:5**：Version is the application version, which mygo.json also carries. A build may stamp another one with -ldflags "-X .../appversion.Version=v1.2.3".
- **internal/fsutil/fsutil.go:153**：StableUserBinDirsFor lists where a user's CLI tools live when the app was started from Finder: its PATH holds no shell initialization, so the Node version manager directories have to be named here. fnm's default alias is a stable path; the fnm_multishells directories are per-shell and never used.
- **internal/fsutil/fsutil_test.go:174**：TestStableUserBinDirsFindToolsWithoutShellInitialization covers a Finder launch: the process PATH has no shell additions, so the app has to look in the places Node version managers and package managers install the CLIs it starts.
- **internal/hostterm/export_test.go:8**：SetCreateTempForTest makes the macOS script land in a test's folder.
- **internal/hostterm/export_test.go:15**：OpenForTest runs Open for another platform with an injected environment.
- **internal/hostterm/terminal.go:1**：Package hostterm opens a command in the user's own terminal. It carries no profile and no environment of its own: the login an app asks for is the login the user already uses.
- **internal/hostterm/terminal.go:42**：Open starts commandLine in the system Terminal. commandLine is a single line the user can also run by hand; the error says so when no terminal is found.
- **internal/nativeai/settings.go:65**：Channel reports this app's local socket the way the page shows it.
- **internal/nativeai/settings.go:67**：Listening reports whether the app answers on its socket now.
- **internal/nativeai/settings.go:69**：LastCall reports the most recent request the socket answered: the client that sent it and when. ok is false when nothing has called yet.
- **internal/nativeai/settings.go:296**：socket is what the page says about the local channel now.
- **internal/nativeai/settings_page_test.go:18**：testPanel is a page whose installer, socket and settings live in the test: the store's own rules are the store's tests, and this one is about the page.
- **main.go:144**：menuRecents is the recent-document list the current menu was built from, so a workspace change rebuilds the app's own Open Recent submenu only when MyGo has a new list: MyGo refreshes role-based submenus, and this one keeps its errors inside the Portrait window.
- **scripts/genplates/main.go:1**：Command genplates normalizes the locked Wu Xing source plates and creates the full-size and thumbnail JPEG resources. It uses only the Go standard library so the asset pipeline does not depend on installed image codecs.
- **scripts/genplates/main.go:110**：Preserve the full width and the central vertical light opening: removing 80 pixels from each edge leaves exactly 16:9.
