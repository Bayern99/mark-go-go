# ADR 0024 · macOS 与 Windows 不再内嵌 IBM Plex Sans SC

Status: accepted (#274)

## Context

14 份随包字体共 26.75 MiB，其中三份 IBM Plex Sans SC（Regular / Medium / SemiBold）就占 24.13 MiB。DMG 用 ULMO（LZMA）压缩后，这三份字体仍约 12 MiB，占 30.3 MiB 下载量的四成；安装后主程序 50.40 MiB 里有 24.33 MiB 是中文字形。字体栈原本是 `Inter, IBM Plex Sans SC`：英文走 Inter，Inter 没有的汉字落到 Plex SC，因此中文字体是下载与安装体积的最大单项。

打包 Plex SC 在 ADR 中没有记录过决定，`60351be` 把它移进 Portrait 时的理由是 Linux CI 缺字体、结果不确定，并不是设计选择。macOS 与 Windows 本身带完整的中文字体：macOS 是苹方 PingFang SC，Windows 是微软雅黑 Microsoft YaHei UI。

MyGo 按家族列表逐项解析：#274 的对照调研确认 Core Text 会取列表里第一个可用家族，把其余存在的家族放进 `kCTFontCascadeListAttribute`，排在系统级联之前，找不到的名字被跳过；DirectWrite 取第一个应用或系统已有的家族作正文，把后面存在的家族加进自定义 `IDWriteFontFallback`，再接系统 fallback。所以列表顺序在两个平台上都生效。

## Decision

- **按平台打包。** 三份 IBM Plex Sans SC 与它的 OFL 许可证移到 `internal/portrait/hanfonts/`，只有 Linux 构建注册（`registerHanFonts`）。macOS 与 Windows 的生产二进制不含这三份字体的任何字节。
- **字体栈写成 Plex SC（仅 Linux）→ 苹方 → 微软雅黑。** `FontSans`、`FontDisplay`、`FontMono` 都以 `IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI` 结尾，即 `Inter, IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI`。三个后果：macOS 用苹方，即使用户装了 Office 带来的微软雅黑也不会改变顺序；Windows 无论界面语言都用微软雅黑，避免英文界面回退到 Yu Gothic UI 显示日文字形；Linux 仍用内嵌的 Plex SC，不依赖系统是否装了中文字体。
- **HTML 导出沿用同一顺序。** `--font-sans` 与 `--font-display` 在 `'IBM Plex Sans SC'` 之后补 `'PingFang SC','Microsoft YaHei UI'`。导出页面不内嵌字体，读的就是这一串。
- **GenUI 阅读器不再按字符挑家族。** 原 `nativegenui` 的 `typeface` 在文本含汉字时整段改用 Plex SC，绕过了字体栈；macOS 与 Windows 上这会直接落到系统 fallback，正是本 ADR 要避免的 Yu Gothic UI 风险。现在统一用 `portrait.FontSans`，拉丁与汉字都由栈决定。
- **测试与样张自备中文字体。** 需要逐字形对照的测试从仓库里的字体文件注册 Plex SC（`internal/portrait/hanfonts` 的测试辅助），在任何平台上都得到同一组字形；`internal/portrait` 自己的测试不注册，用来验证按平台注册的行为。
- **不引入可变字体、子集或运行时解压。** 这些方案都要么保留 12 MiB 下载，要么只覆盖界面固定文案；编辑器要显示用户任意文字，不能按文案裁剪。

## Consequences

- `go tool mygo build -skip-notarize`（macOS arm64）的主程序从 52,790,976 字节降到 27,428,224 字节，即 −25,362,752 字节（−24.19 MiB），同样链接 Portrait 的随包 CLI 从 37,964 KiB 降到 13,052 KiB，`.app` 合计从 96,508 KiB 降到 46,828 KiB；DMG 从 48,897,536 字节降到 20,763,136 字节，即 −28,134,400 字节（−26.83 MiB）。同一份主程序的 `xz -9e` 从 20,762,360 降到 8,152,512 字节，即 −12,609,848 字节（−12.02 MiB），与三份字体自身的 `xz -9e` 12,586,776 字节相符，说明下载量的下降就是这三份字体。
- 中外观感随系统变化：macOS 是苹方，Windows 是微软雅黑，Linux 仍是 Plex SC。11-30 的样张对照里两者都是现代黑体，缩略图几乎一样；近看苹方略宽、字腔更开，Plex SC 更几何。拉丁字、等宽代码、图标和 Libertinus Sans 封面不受影响。
- 汉字字重从固定的 400 / 500 / 600 三档变成系统字体自己的档位；macOS 与 Windows 的系统字体都有这三档之外的字重，不再需要逐档内嵌。
- Linux 包继续带 24.13 MiB 中文字体；没有中文字体的 Linux 系统不会显示方框，这是保留内嵌的原因。
- 用户自己安装了 IBM Plex Sans SC 时，它仍然排在苹方与微软雅黑之前。这是 CSS 式行为，与改动前一致。
- 导出的 HTML/PDF 与原生界面的中文字形取决于打开它的机器，不再取决于导出的机器。

## 代码层决定

- **`internal/portrait/hanfonts/hanfonts.go`**：字体文件与 OFL 许可证放在独立目录，`Files` 用 `//go:embed *.ttf *.txt` 整体嵌入字体与 OFL 许可证，`Register()` 以 `IBM Plex Sans SC` 家族名注册全部字重。Linux 之外的构建只要不导入这个包，字体就不会进入二进制。
- **`internal/portrait/fonts_han_linux.go` / `fonts_han_other.go`**：`registerHanFonts` 在 Linux 调用 `hanfonts.Register()`，其余平台是空实现；`RegisterFonts` 注册完 `fonts/` 里的拉丁、等宽与图标字体后调用它。
- **`internal/portrait/portrait.go`**：`FontHan` 固定 `IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI` 这一顺序，`FontSans`、`FontDisplay`、`FontMono` 以它结尾，`TestFontStacksMatchTheirLockedValues` 继续锁定完整字符串。
- **`internal/portrait/fonts_han_linux_test.go`**：Linux 断言 `RegisterFonts` 注册了 `hanfonts.Family`。
- **`internal/portrait/fonts_han_other_test.go`**：Linux 之外的构建断言 `RegisterFonts` 没有注册 `hanfonts.Family`。
- **`internal/portrait/fonts_darwin_test.go`**：不注册测试辅助，所以测的是生产级联：Inter 之后的 `IBM Plex Sans SC` 被跳过，`PingFang SC` 进入 cascade；测试在未安装 Plex SC 的 macOS 上比较 `FontSans` 与 `PingFang SC` 的“写”字形墨迹。
- **`internal/nativeeditor/main_test.go`、`internal/nativereview/main_test.go`、`internal/nativeui/main_test.go`、`internal/nativegenui/main_test.go`、`internal/nativefeynman/main_test.go`、`internal/portrait/portraitgallery/gallery_test.go`、`internal/export/pandoc/preprocess_test.go`**：注册完 Portrait 字体后再用测试辅助注册 Plex SC，使界面测试、场景截图与导出样张在任何平台上都使用同一组中文字形。
- **`internal/export/theme/theme.go`**：`--font-sans` 与 `--font-display` 补上 `'PingFang SC','Microsoft YaHei UI'`，`--font-mono` 保持 `'IBM Plex Mono'` 加系统等宽栈。

## 验证

- 生产参数（`-trimpath -tags mygo_nodownload,mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1"`）编译 `GOOS=darwin`、`GOOS=windows`、`GOOS=linux` 的主程序，`grep -c IBMPlexSansSC` 与 `strings -a | grep -c IBMPlexSansSC` 对前两者都是 0，Linux 是 6。
- 本机 macOS 用不注册测试辅助的路径导出中英文样张，汉字为苹方；与注册 Plex SC 的同图相比只有 1.47% 像素不同，纯拉丁文稿为 0。
- Windows 交叉编译与 CI 的 `windows-latest` 通过。实机的中文字形与英文界面语言下的“直 / 骨 / 边”对照交给 Devin 云电脑。
