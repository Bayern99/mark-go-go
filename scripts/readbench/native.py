import argparse
import json
import os
from pathlib import Path
import shutil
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


def result(folder, model):
    times = {}
    for row in records(folder / "ui.jsonl", folder.name):
        times.setdefault(row["event"], row["elapsedMs"])
    end = next((r["data"] for r in records(folder / "app.jsonl", folder.name)
                if r["event"] == "run.end"), None)
    if end is None:
        return None
    if not end.get("viewWritten") and "quota reached" in str(end.get("failure")).lower():
        return dict(status="quota", events=times, end=end)
    confirmed = (end.get("actualModel") == model and end.get("actualModelConfirmed")
                 and end.get("actualThoughtLevel") == "medium"
                 and end.get("thoughtLevelApplied") and end.get("thoughtLevelConfirmed"))
    complete = end.get("ok") and end.get("viewWritten") and confirmed and {"request", "answer", "commit"} <= times.keys()
    return dict(status="recorded" if complete else "failed", events=times, end=end)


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
        app = subprocess.Popen([exe, source], env=env, cwd=root, stdout=log, stderr=log)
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
                auto("screenshot", str(folder / "answer.png"))
                captured = True
            report = result(folder, args.model)
            if report:
                ended = ended or time.monotonic()
                if report["status"] != "failed" or time.monotonic() - ended > 5:
                    save(folder / "result.json", report)
                    auto("screenshot", str(folder / "final.png"))
                    return report
            time.sleep(0.25)
        raise TimeoutError("process exited or missing run.end")
    finally:
        try:
            auto("close")
        finally:
            if app.poll() is None:
                app.terminate()
                app.wait(timeout=10)
            if source.read_bytes() != original:
                raise ValueError("source changed")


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
    if args.old.samefile(args.new):
        parser.error("supply two distinct builds")
    os.umask(0o077)
    args.out = args.out.resolve()
    args.out.mkdir()
    save(args.out / "plan.json", jobs)
    for job in jobs:
        try:
            report = trial(args, job)
        except Exception as exc:
            save(args.out / "abort.json", dict(run=job["runId"], error=str(exc)))
            raise
        print(job["runId"], report["status"], flush=True)
        if report["status"] == "quota":
            raise SystemExit("quota reached, batch stopped")


if __name__ == "__main__":
    main()
