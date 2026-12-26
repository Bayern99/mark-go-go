# 发版规则与流程

## 版本规则（日期版本 CalVer）

- 格式 `YY.MMDD.R`，tag 前加 `v`，即 `vYY.MMDD.R`（例如 `26.1226.1`）。`YY` 是两位年份，`MMDD` 固定四位（月份保留前导零，例如 `27.0105.1`），`R` 是当天第几次正式发布，从 `1` 开始且不带前导零。
- 日期按维护者所在时区 `America/Los_Angeles` 的发布当天计算，不按 UTC 或构建机器的本地时区。
- 只有发版 PR 修改版本号；日常开发、内部构建和合并普通 PR 都不改版本号。**当天第二次发布用 `R+1`**（例如 `26.1226.1` 之后当天再发 `26.1226.2`）。**若发版 PR 合并时已按 `America/Los_Angeles` 时间过午夜**，版本号和 CHANGELOG 日期必须改成发布当天的新日期（MMDD 与分支名、PR 标题、CHANGELOG、tag 同步更新；新日期第一次发布时 `R` 从 `1` 重新开始）。
- 不再区分 rc、beta 和正式版：每次发布都是正式版，GitHub Release 不勾 prerelease。版本号只记录发布时间，更新了什么写在 `CHANGELOG.md`。
- 版本号必须同时改且保持一致：`mygo.json` 的 `version` 与 `internal/appversion/appversion.go` 的 `Version`。根包测试 `TestAppVersionMatchesTheShippedVersion` 与 `TestAppVersionIsCalendarVersion` 会锁住一致性与 CalVer 格式（含 MMDD 真实日期）。内置 CLI `markgogo` 随 app 打包并共用 `appversion.Version`。
- `CFBundleShortVersionString` 与 `CFBundleVersion` 由打包工具直接取 `mygo.json` 的 `version`，三段整数满足 macOS 版本号要求且数值大于旧的 `0.8.0`。
- 独立兼容性版本不要随发版修改：`internal/ipc` 的 IPC 协议版本（如 `ModernProtocolVersion`）和 `internal/genui/generationvalidation.go` 的 GenUI 目录版本 `"0.8"`。

## 发版步骤

### 0. 一次性前提：固定签名证书

仓库必须已配置 GitHub Actions secret `MARKGOGO_SIGN_P12`（必要时加 `MARKGOGO_SIGN_P12_PASSWORD`），否则 tag push 触发的构建会直接失败。证书用 `scripts/setup-signing.sh` 生成一次，之后所有版本沿用同一张；换证书会让已安装的用户重新授权文件夹访问。步骤见 `docs/macos-signing.md`。

### 1. 发版 PR

1. 从最新 `origin/main` 拉发版分支，按上面的规则确定 `YY.MMDD.R`（日期取 `TZ=America/Los_Angeles date`）。
2. 修改 `mygo.json` 的 `version` 与 `internal/appversion/appversion.go` 的 `Version`。
3. 更新 `CHANGELOG.md`：把自上一个 tag 以来的用户可见改动写进 `## [YY.MMDD.R] - YYYY-MM-DD`（日期为 `YYYY-MM-DD` 对应 `YY.MMDD.R` 的 `MMDD`），上方保留一个空的 `## [Unreleased]`。条目沿用「新增 / 改进 / 修复 / 工程」等中英双语小标题，每条一句中文加一句英文并带 PR 号；纯测试加固和内部重构合并进「工程」。发版 PR 自身无需再列进本版正文。
4. 本地运行 `scripts/verify.sh fast .` 和 `go test -count=1 . ./cmd/markgogo ./internal/appversion ./internal/diagnostics`，提 PR 并等 CI 全绿后由维护者合并。

### 2. 在合并提交上打 tag

发版 PR 合并进 `main` 后，维护者（或经维护者确认的编排者）在**该合并提交**上打 tag 并推送：

```sh
git fetch origin
git tag -a vYY.MMDD.R <合并提交SHA> -m "Mark Go Go vYY.MMDD.R"
git push origin vYY.MMDD.R
```

打 tag 前先核对 `git show <合并提交SHA>:mygo.json` 的 `version` 等于去掉 `v` 的 tag 名。普通 agent 未经维护者明确要求不得自行打 tag 或发布。

### 3. tag 触发 GitHub Actions 构建

推送 `v*` tag 会触发 `.github/workflows/release.yml`（`macos-15` runner）：

1. 构建：`GOFLAGS=-tags=mygo_nodownload,mygo_noinspector go tool mygo build -skip-notarize`（跳过 Apple 公证；`mygo.json` 的 `signCommand` 调用 `scripts/sign-macos` 签名 app 与内置 CLI）。
2. 签名证书要求：
   - **tag push 必须配置 GitHub Actions secret `MARKGOGO_SIGN_P12`**（base64 编码的 PKCS#12 固定自签名证书，见 `docs/macos-signing.md` 与 `scripts/setup-signing.sh`），否则 workflow 直接失败。原因是 ad-hoc 签名会改变 designated requirement，导致 macOS 每次升级都重新询问文件夹权限。
   - 可选 secret：`MARKGOGO_SIGN_P12_PASSWORD`（PKCS#12 密码）与 `MARKGOGO_SIGN_IDENTITY`（证书名或 SHA-1，未设时默认 `Mark Go Go Local Signing`）。
   - workflow 把证书导入临时 keychain 并加入用户搜索列表，结束后删除临时 keychain 和 PKCS#12 文件并恢复原搜索列表。
   - 只有手动 `workflow_dispatch` 在缺 `MARKGOGO_SIGN_P12` 时才允许退回 ad-hoc 签名并打印警告，同时设 `MARKGOGO_ALLOW_ADHOC=1` 跳过发布检查里的非 ad-hoc 校验；这种包不作为正式发布版分发。
3. 核对候选包：workflow 要求 `build/darwin-arm64/` 下恰好 1 个 DMG（文件名 `<slug>-<version>-<arch>.dmg`，即 `mark-go-go-YY.MMDD.R-arm64.dmg`），运行 `scripts/release-check.sh` 检查。
4. 上传 artifact：通过后将 DMG 上传为名为 `mark-go-go-macos` 的 workflow artifact。**该 workflow 不创建 GitHub Release。**

### 4. 用 `scripts/release-check.sh` 核对 DMG

发布前在 macOS 上核对 CI 产出的 DMG（下载 `mark-go-go-macos` artifact 解压，或从 tag 对应提交 `git archive` 干净导出后按同样参数在本机复建核对）。脚本**只检查，不构建、不重签名、不公证**；正式核对不要设 `MARKGOGO_ALLOW_ADHOC=1`：

```sh
scripts/release-check.sh /path/to/mark-go-go-YY.MMDD.R-arm64.dmg
```

脚本实际执行并打印的检查：

- 只允许在 macOS（Darwin）运行；参数必须是存在的 `.dmg` 或 `.app` 路径，否则报错退出。
- DMG：先 `hdiutil verify` 校验映像，再只读挂载到临时目录（退出时自动卸载并清理），要求根目录有 `Applications` 软链接且恰好包含 1 个 `.app`。
- 应用包：`codesign --verify --strict --deep` 严格验签通过；除非显式设 `MARKGOGO_ALLOW_ADHOC=1`，否则用 `codesign -dv --verbose=2` 拒绝 `Signature=adhoc` 或 `flags=0x2(adhoc)` 的 ad-hoc 包；存在可读 `Contents/Info.plist`；`Contents/MacOS` 下的可执行文件是 Mach-O 且 `lipo -archs` 仅为 `arm64`；包内不含 `.html`、`.css`、`.js`、`.mjs`、`.wasm` 文件。
- 全部通过后打印 DMG 的精确字节数（`stat -f %z`）和 SHA-256（`shasum -a 256`），最后输出 `PASS`。把这两个值记进 GitHub Release 正文。
- 脚本之外还要手动核对：`Info.plist` 的 `CFBundleShortVersionString` 与 `CFBundleVersion` 都是 `YY.MMDD.R`，内置 `Contents/Resources/markgogo` 验签通过且执行 `markgogo --version` 输出的 JSON `version` 一致。

### 5. 创建 GitHub Release

从下载或核对过的 DMG 创建**正式** Release（不要加 `--prerelease`），标题 `Mark Go Go vYY.MMDD.R`：

```sh
gh release create vYY.MMDD.R /path/to/mark-go-go-YY.MMDD.R-arm64.dmg \
  -R Bayern99/mark-go-go \
  --title "Mark Go Go vYY.MMDD.R" \
  --notes-file "$NOTES_FILE"
```

正文格式参考 `gh release view v0.8.0-rc.1 -R Bayern99/mark-go-go`，包含以下部分（发正式版时去掉「Release Candidate」字样，并按固定证书签名的实际情况写安装说明）：

- `## 更新内容`：一段本版概述 + 5–10 条要点（格式 `- **主题（#PR号）**：中文说明`）+ 指向 tag 上 `CHANGELOG.md` 的完整记录链接。末尾另起一行写 `**Full Changelog**: https://github.com/Bayern99/mark-go-go/compare/v<上一版本>...vYY.MMDD.R`。
- `## 安装`：
  - 写明 `mark-go-go-YY.MMDD.R-arm64.dmg` 适用于 Apple 芯片（arm64）Mac。
  - 说明包用固定自签名证书签名、未经 Apple 公证，首次打开会被 Gatekeeper 拦截，请在「系统设置 → 隐私与安全性」点「仍要打开」（参考 https://support.apple.com/zh-cn/102445）；固定证书下之后升级不会反复询问文件夹权限。
  - 写 `大小：<字节数> 字节。SHA-256：` 加三反引号包裹的哈希值。
  - 写构建来源与核对结果：构建自提交短 SHA（对应 tag 的合并提交）、干净导出、PATH 中无 Node 与 npm、`GOFLAGS=-tags=mygo_nodownload,mygo_noinspector`、`go tool mygo build -skip-notarize`；`scripts/release-check.sh` 通过（DMG 校验、只读挂载、`Applications` 快捷方式、严格验签、非 ad-hoc、Info.plist、arm64 单架构、无 web 资源）；版本号 `YY.MMDD.R`；内置 `markgogo` 验签与 `--version` 一致；发版 PR 的 CI 通过情况。
- `## 已知问题`：如实列出本次已知限制（例如只发布 macOS Apple Silicon 安装包，Windows 与 Linux 不发布；底层 MyGo 版本限制或本次未修复问题），没有则写无已知阻塞问题。
