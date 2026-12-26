# 原生 ReadBench 初始生成对照

本目录替代旧 WebView 驱动。只用公开的 #377 附录 A–C，问题与文档分开。Python 3.9+ 默认只打印计划，无需安装应用或登录。第一轮每题旧版先，第二轮新版先。每个条件每题两次。

```sh
python3 scripts/readbench/native.py
python3 -B -m unittest discover -s scripts/readbench
```

## 准备两份可追溯构建

仅在获准消耗生成额度、独占 Mac 屏幕且已完成 agy 登录和文件夹授权时实跑。先检查没有其他 AGY 会话占用配额。固定后端默认模型，记录两个提交、Go、macOS 和 agy 版本以及窗口尺寸、主题。选择除待测变量外相同的两个提交。仅适用于 #392 之后默认 medium 的两个版本，actualThoughtLevel 必须为 medium，不适用于 high 与 medium 对照。下例的 OLD 和 NEW 为两个不同的本地提交 SHA，在仓库根目录运行。

```sh
set -eu
: "${OLD:?}" "${NEW:?}"
work=$(mktemp -d /tmp/readbench.XXXXXX)
go build -o "$work/auto" github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
for rev in "$OLD" "$NEW"; do
  mkdir "$work/$rev"
  git archive "$rev" | tar -xf - -C "$work/$rev"
  python3 - "$work/$rev/mygo.json" <<'PYTHON'
import json, sys, uuid
from pathlib import Path
path = Path(sys.argv[1])
cfg = json.loads(path.read_text())
tag = uuid.uuid4().hex[:12]
cfg.update(name="ReadBench-" + tag, slug="readbench-" + tag,
           identifier="dev.markgogo.readbench." + tag)
path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2) + "\n")
PYTHON
  (cd "$work/$rev" && GOFLAGS=-tags=e2e,readbench go tool mygo build -debug -skip-dmg -skip-notarize)
done
exe() { find "$work/$1/build" -path '*/Contents/MacOS/*' -type f -perm -111 -print -quit; }
```

## 实跑与判读

下一条命令会启动应用并请求最多 24 次真实生成。MODEL 只用于核验回包，不改后端。使用仓库外短、尚不存在的输出目录，保留全部计划与原始分母。不要把日志、截图或用户数据提交到仓库。

```sh
python3 scripts/readbench/native.py --live --old "$(exe "$OLD")" --new "$(exe "$NEW")" \
  --auto "$work/auto" --model "${MODEL:?}" --out "$work/results"
```

启动前核对两个私有包的 Info.plist，要求不同的 dev.markgogo.readbench.* 标识与 ReadBench- 名称，拒绝 Applications 内的构建。每次由 shell 环境直接启动专用进程，独立用户目录、文档副本和 socket。两组均冷启动，避免跨题残留。与 #401 复用窗口的历史批次分开统计，不能合并中位数。代码通过 active.json 选择 full，留空思考级别以验证默认 medium。逐次确认文档路径，填入问题，仅按一次 Generate。运行期间不要切换窗口或修改文档。

每次在 results/运行号/runs/运行号/ 保存 app.jsonl、ui.jsonl、结果、截图与辅助功能快照。按 ui.jsonl 的 elapsedMs 计算 request 到首次 file、chunk、answer、action、commit 的差值。缺失留空，截图只表示观察时的画面。recorded 仅表示模型与思考级别确认、写入成功且有答案和 verdict 为 ok 的提交事件。另查正确性、出处、降级、控件和状态保留。failed 保留在分母。配额耗尽、源文改动、驱动超时或其他驱动错误停止整批，未发起的行单列，不重试覆盖。原始追踪可能含本机路径和代理消息，只分享脱敏汇总。

真人试读使用另外封存的未见材料，不能用本目录的六题代替。

未发出 prompt、发出后 30 秒内没有模型活动（配置和命令列表更新不计）、ACP 静默超时均记为 blocked。头两次任一次 blocked 或任意一次 quota 即停止并写 abort.json。截图或快照失败会记录警告，继续保留追踪。只在通过内容复核的样本中计算首次答案中位数，注明有效数与总分母。严重错引、未知当零、状态丢失、误写原文逐例列出。
