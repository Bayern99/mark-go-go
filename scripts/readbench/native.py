import argparse
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import signal
import sys
from contextlib import suppress
import subprocess
import time

HERE = Path(__file__).resolve().parent


def plan():
    requests = json.loads((HERE / "requests.json").read_text())
    for rep, order in enumerate(("ON", "NO"), 1):
        for task in ("A1", "A2", "B1", "B2", "C1", "C2"):
            for condition in order:
                yield dict(runId=f"{task}-r{rep}-{condition}", testId=task,
                           condition=condition, request=requests[task], strategy="full")


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def records(path, run):
    if path.exists():
        with path.open("rb") as stream:
            for line in stream:
                if line.endswith(b"\n"):
                    row = json.loads(line)
                    if row["runId"] != run:
                        raise ValueError("foreign trace")
                    yield row


def private_bundle(exe):
    exe = exe.resolve()
    contents = exe.parent.parent
    if (str(exe).lower().startswith("/applications/") or exe.parent.name != "MacOS"
            or contents.name != "Contents" or contents.parent.suffix != ".app"):
        raise ValueError("expected a private app outside Applications")
    with (contents / "Info.plist").open("rb") as stream:
        info = plistlib.load(stream)
    identifier = info.get("CFBundleIdentifier", "")
    if (not re.fullmatch(r"dev[.]markgogo[.]readbench[.][a-z0-9-]+", identifier)
            or not info.get("CFBundleName", "").startswith("ReadBench-")
            or info.get("CFBundleExecutable") != exe.name):
        raise ValueError("invalid ReadBench bundle identity")
    return identifier


def validate(args):
    args.out = args.out.resolve()
    if args.out.is_relative_to(HERE.parents[1]) or any(
            (p / ".git").exists() for p in args.out.parents):
        raise ValueError("output must be outside the repository")
    args.old, args.new = args.old.resolve(), args.new.resolve()
    if args.old.samefile(args.new) or private_bundle(args.old) == private_bundle(args.new):
        raise ValueError("supply two distinct private builds")


def result(folder, model):
    times = {}
    verdict = None
    for row in records(folder / "ui.jsonl", folder.name):
        if row["event"] == "commit" and "commit" not in times:
            verdict = row.get("verdict")
        times.setdefault(row["event"], row["elapsedMs"])
    prompt = None
    active = False
    for row in records(folder / "app.jsonl", folder.name):
        if row["event"] == "run.end":
            end = row["data"]
            break
        if row["event"] not in ("acp.sent", "acp.received"):
            continue
        line = row["data"].get("line")
        if not isinstance(line, dict):
            continue
        if row["event"] == "acp.sent" and line.get("method") == "session/prompt":
            prompt = row["elapsedMs"]
        if (row["event"] == "acp.received" and line.get("method") == "session/update"
                and prompt is not None and 0 <= row["elapsedMs"] - prompt <= 30000):
            kind = line.get("params", {}).get("update", {}).get("sessionUpdate")
            if kind in ("agent_thought_chunk", "agent_message_chunk", "tool_call",
                        "tool_call_update", "plan", "usage_update"):
                active = True
    else:
        return None
    failure = end.get("failure") or {}
    if not end.get("viewWritten") and "quota reached" in str(failure).lower():
        return dict(status="quota", events=times, end=end)
    idle = failure.get("kind") == "timeout" and failure.get("message") in (
        "Generation may be waiting for macOS folder access.",
        "Generation stopped because the agent stayed silent.",
    )
    if not active or idle:
        return dict(status="blocked", events=times, end=end)
    confirmed = (end.get("actualModel") == model and end.get("actualModelConfirmed")
                 and end.get("actualThoughtLevel") == "medium"
                 and end.get("thoughtLevelApplied") and end.get("thoughtLevelConfirmed"))
    complete = (end.get("ok") and end.get("viewWritten") and confirmed
                and verdict == "ok" and {"request", "answer"} <= times.keys())
    return dict(status="recorded" if complete else "failed", events=times, end=end)


def capture(auto, folder, name):
    for command in (("screenshot", str(folder / (name + ".png"))), ("snapshot", "--full")):
        try:
            output = auto(*command)
            if command[0] == "snapshot":
                (folder / (name + "-snapshot.txt")).write_text(output)
        except (OSError, subprocess.SubprocessError) as exc:
            print(name, command[0], exc, file=sys.stderr)


def cleanup(app, auto, source, original):
    try:
        with suppress(OSError, subprocess.SubprocessError):
            auto("close")
        with suppress(ProcessLookupError):
            os.killpg(app.pid, signal.SIGTERM)
        with suppress(subprocess.TimeoutExpired):
            app.wait(timeout=10)
        with suppress(ProcessLookupError):
            os.killpg(app.pid, signal.SIGKILL)
        if app.returncode is None:
            app.wait(timeout=10)
    finally:
        if source.read_bytes() != original:
            raise ValueError("source changed")


def trial(args, item):
    run = item["runId"]
    root = args.out / run
    root.mkdir()
    folder = root / "runs" / run
    folder.mkdir(parents=True)
    save(root / "active.json", item)
    source = root / "source.md"
    original = (HERE / (item["testId"][0] + ".md")).read_bytes()
    source.write_bytes(original)
    data = root / "data"
    data.mkdir()
    backend = dict(command=shutil.which("agy"), args=["acp"], models=[])
    save(data / "settings.json", dict(schemaVersion=2, genui=dict(
        backend="antigravity", backends=dict(antigravity=backend))))
    sock = str(root / "app.sock")
    if len(os.fsencode(sock)) >= 104:
        raise ValueError("use a shorter output path")
    session = f"bench-{os.getpid()}-{run}"

    def auto(*cmd):
        return subprocess.check_output([args.auto, *cmd, "--session", session],
                                       stderr=subprocess.STDOUT, timeout=10, text=True)

    def wait_for(key):
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline and app.poll() is None:
            try:
                if key == "GenUI":
                    auto("open", "--socket", sock)
                view = auto("snapshot", "--full")
                if str(source) in view and f"key={key}" in view:
                    return
            except subprocess.CalledProcessError:
                pass
            time.sleep(0.15)
        raise TimeoutError(key)

    exe = args.old if item["condition"] == "O" else args.new
    env = dict(os.environ, MARKGOGO_USER_DATA=str(data), MYGO_AUTOMATION=sock,
               MARKGOGO_READBENCH_DIR=str(root))
    with (root / "app.log").open("w") as log:
        app = subprocess.Popen([exe, source], env=env, cwd=root, start_new_session=True,
                               stdout=log, stderr=log)
    try:
        wait_for("GenUI")
        auto("press", "key=GenUI")
        wait_for("request")
        auto("fill", "key=request", item["request"], "--settle", "--timeout", "2s")
        auto("press", "key=Generate")
        deadline = time.monotonic() + 420
        ended = None
        captured = False
        while time.monotonic() < deadline and app.poll() is None:
            if not captured and any(row["event"] == "answer"
                                    for row in records(folder / "ui.jsonl", run)):
                capture(auto, folder, "answer")
                captured = True
            report = result(folder, args.model)
            if report:
                ended = ended or time.monotonic()
                if report["status"] != "failed" or time.monotonic() - ended > 5:
                    save(folder / "result.json", report)
                    capture(auto, folder, "final")
                    return report
            time.sleep(0.25)
        raise TimeoutError("process exited or missing run.end")
    finally:
        cleanup(app, auto, source, original)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--live", action="store_true")
    for name in ("old", "new", "auto", "out"):
        parser.add_argument("--" + name, type=Path)
    parser.add_argument("--model")
    args = parser.parse_args()
    jobs = list(plan())
    if not args.live:
        print(json.dumps(jobs, ensure_ascii=False, indent=2))
        return
    if not (args.out and args.model and shutil.which("agy") and
            all(p and p.is_absolute() and p.is_file() and os.access(p, os.X_OK)
                for p in (args.old, args.new, args.auto))):
        parser.error("need agy, --model, --out and absolute --old --new --auto executables")
    try:
        validate(args)
    except (ValueError, OSError, plistlib.InvalidFileException) as exc:
        parser.error(str(exc))
    os.umask(0o077)
    run_batch(args, jobs)


def run_batch(args, jobs):
    args.out.mkdir()
    save(args.out / "plan.json", jobs)
    for index, job in enumerate(jobs):
        try:
            report = trial(args, job)
        except Exception as exc:
            save(args.out / "abort.json", dict(run=job["runId"], error=str(exc)))
            raise
        print(job["runId"], report["status"], flush=True)
        status = report["status"]
        if status == "quota" or (index < 2 and status == "blocked"):
            save(args.out / "abort.json", dict(run=job["runId"], error=status))
            raise SystemExit(status + ", batch stopped")


if __name__ == "__main__":
    main()
