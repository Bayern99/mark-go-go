import io
import json
import plistlib
import signal
import subprocess
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock, call, patch

import native


class TraceTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.app = self.folder / "app.jsonl"
        self.ui = self.folder / "ui.jsonl"
        self.end = dict(ok=True, actualModel="m", actualModelConfirmed=True,
                        actualThoughtLevel="medium", thoughtLevelApplied=True,
                        thoughtLevelConfirmed=True, viewWritten=True)

    def write(self, path, event, ms=0, **fields):
        with path.open("a") as out:
            out.write(json.dumps(dict(runId=self.folder.name, event=event,
                                      elapsedMs=ms, **fields)) + "\n")

    def status(self, omit=None, verdict="ok", prompt=True, updates=None, **changes):
        self.app.write_text("")
        self.ui.write_text("")
        for key in ("request", "answer", "commit"):
            if key != omit:
                self.write(self.ui, key, verdict=verdict)
        if prompt:
            self.write(self.app, "acp.sent", 500, data=dict(line=dict(method="session/prompt")))
        if updates is None:
            updates = [(501, "agent_thought_chunk")]
        for ms, kind in updates:
            line = dict(method="session/update", params=dict(update=dict(sessionUpdate=kind)))
            self.write(self.app, "acp.received", ms, data=dict(line=line))
        self.write(self.app, "run.end", data=dict(self.end, **changes))
        return native.result(self.folder, "m")["status"]

    def test_confirmations(self):
        self.assertEqual(self.status(), "recorded")
        for key, value in self.end.items():
            with self.subTest(key=key):
                self.assertEqual(self.status(**{key: False if value is True else "other"}), "failed")
        for key in ("request", "answer", "commit"):
            with self.subTest(key=key):
                self.assertEqual(self.status(omit=key), "failed")
        for verdict in ("closed", None):
            self.assertEqual(self.status(verdict=verdict), "failed")

    def test_commit_after_end(self):
        self.assertIsNone(native.result(self.folder, "m"))
        self.assertEqual(self.status(omit="commit"), "failed")
        row = dict(runId=self.folder.name, event="commit", elapsedMs=100, verdict="ok")
        with self.ui.open("a") as out:
            out.write(json.dumps(row))
            out.flush()
            self.assertEqual(native.result(self.folder, "m")["status"], "failed")
            out.write("\n")
        self.assertEqual(native.result(self.folder, "m")["status"], "recorded")
        self.ui.write_text('{"runId":"foreign","event":"answer","elapsedMs":42}\n')
        with self.assertRaises(ValueError):
            native.result(self.folder, "m")

    def test_activity(self):
        self.assertEqual(self.status(prompt=False), "blocked")
        noise = [(499, "agent_message_chunk"), (500, "config_option_update"),
                 (510, "available_commands_update"), (511, "user_message_chunk")]
        self.assertEqual(self.status(updates=noise), "blocked")
        self.assertEqual(self.status(updates=noise + [(30500, "tool_call")]), "recorded")
        self.assertEqual(self.status(updates=noise + [(30501, "tool_call")]), "blocked")
        idle = dict(kind="timeout", message="Generation may be waiting for macOS folder access.")
        self.assertEqual(self.status(failure=idle, ok=False), "blocked")
        slow = dict(kind="timeout", message="Generation timed out after 5 minutes.")
        self.assertEqual(self.status(failure=slow, ok=False), "failed")
        quota = dict(message="Quota reached")
        self.assertEqual(self.status(ok=False, failure=quota), "failed")
        self.assertEqual(self.status(ok=False, failure=quota, updates=[], viewWritten=False), "quota")

    def test_default_plan(self):
        with patch("sys.argv", ["native.py"]), patch("native.subprocess.Popen") as launch, \
                redirect_stdout(io.StringIO()) as output:
            native.main()
            launch.assert_not_called()
        jobs = json.loads(output.getvalue())
        self.assertEqual(len({job["runId"] for job in jobs}), 24)
        self.assertEqual({job["strategy"] for job in jobs}, {"full"})
        for task in ("A1", "A2", "B1", "B2", "C1", "C2"):
            pair = [job for job in jobs if job["testId"] == task]
            self.assertEqual([job["condition"] for job in pair], list("ONNO"))
            self.assertEqual(len({job["request"] for job in pair}), 1)

    def bundle(self, name, identifier):
        root = self.folder / (name + ".app") / "Contents"
        exe = root / "MacOS" / name
        exe.parent.mkdir(parents=True, exist_ok=True)
        exe.touch()
        info = dict(CFBundleName=name, CFBundleIdentifier=identifier, CFBundleExecutable=name)
        (root / "Info.plist").write_bytes(plistlib.dumps(info))
        return exe

    def test_isolation(self):
        prefix = "dev.markgogo.readbench."
        old = self.bundle("ReadBench-old", prefix + "old")
        new = self.bundle("ReadBench-new", prefix + "new")
        out = self.folder / "output"
        native.validate(SimpleNamespace(old=old, new=new, out=out))
        alias = self.folder / "alias"
        alias.symlink_to(native.HERE, target_is_directory=True)
        for exe, dest in [(new, alias / "results"), (old, out),
                          (self.bundle("ReadBench-other", prefix + "old"), out),
                          (self.bundle("ReadBench-prod", "dev.markgogo.editor"), out),
                          (self.bundle("Mark Go Go", prefix + "prod"), out)]:
            with self.subTest(exe=exe, dest=dest), self.assertRaises(ValueError):
                native.validate(SimpleNamespace(old=old, new=exe, out=dest))
        with self.assertRaises(ValueError):
            native.private_bundle(Path("/Applications/Mark Go Go.app/Contents/MacOS/Mark Go Go"))
        new.parent.parent.joinpath("Info.plist").unlink()
        with self.assertRaises(FileNotFoundError):
            native.private_bundle(new)

    def test_abort(self):
        jobs = list(native.plan())[:4]
        for index, status in [(0, "blocked"), (1, "blocked"), (2, "quota"), (2, "blocked")]:
            args = SimpleNamespace(out=self.folder / (status + str(index)))
            reports = [dict(status="recorded") for _ in jobs]
            reports[index]["status"] = status
            with patch("native.trial", side_effect=reports) as trial, redirect_stdout(io.StringIO()):
                if index == 2 and status == "blocked":
                    native.run_batch(args, jobs)
                    self.assertEqual(trial.call_count, 4)
                    continue
                with self.assertRaises(SystemExit):
                    native.run_batch(args, jobs)
                self.assertEqual(trial.call_count, index + 1)
                self.assertEqual(json.loads((args.out / "abort.json").read_text()),
                                 dict(run=jobs[index]["runId"], error=status))

    @patch("native.os.killpg")
    def test_cleanup(self, kill):
        app = Mock(pid=42, returncode=None)
        app.wait.side_effect = [subprocess.TimeoutExpired("app", 10), 0, 0, 0]
        auto = Mock(side_effect=subprocess.CalledProcessError(1, "close"))
        self.ui.write_bytes(b"abc")
        native.cleanup(app, auto, self.ui, b"abc")
        self.assertEqual(kill.call_args_list, [call(42, signal.SIGTERM), call(42, signal.SIGKILL)])
        self.assertEqual(app.wait.call_count, 2)
        with self.assertRaisesRegex(ValueError, "source changed"):
            native.cleanup(app, auto, self.ui, b"other")

    @patch("native.os.killpg")
    @patch("native.subprocess.Popen")
    @patch("native.subprocess.check_output")
    @patch("native.result", return_value={"status": "recorded"})
    def test_trial_private_session(self, result, auto, launch, kill):
        args = SimpleNamespace(out=self.folder, old="old", new="new", auto="auto", model="m")
        job = next(native.plan())
        root = args.out / job["runId"]
        launch.return_value.poll.return_value = None

        def respond(cmd, **kwargs):
            if cmd[1] in ("screenshot", "close"):
                raise subprocess.TimeoutExpired(cmd, 10)
            return f"{root / 'source.md'} key=GenUI key=request"

        auto.side_effect = respond
        with patch("sys.stderr", io.StringIO()), patch("native.shutil.which", return_value="agy"):
            self.assertEqual(native.trial(args, job), result.return_value)
        options = launch.call_args.kwargs
        self.assertTrue(options["start_new_session"])
        self.assertEqual(options["env"]["MARKGOGO_USER_DATA"], str(root / "data"))
        self.assertTrue((root / "runs" / job["runId"] / "final-snapshot.txt").exists())

    def test_cli_rejects_production_before_batch(self):
        old = self.bundle("ReadBench-old", "dev.markgogo.editor")
        new = self.bundle("ReadBench-new", "dev.markgogo.readbench.new")
        for exe in (old, new):
            exe.chmod(0o700)
        argv = ["native.py", "--live", "--old", str(old), "--new", str(new),
                "--auto", str(new), "--out", str(self.folder / "out"), "--model", "m"]
        with patch("sys.argv", argv), patch("native.shutil.which", return_value="agy"), \
                patch("native.run_batch") as batch, patch("sys.stderr", io.StringIO()) as errors:
            with self.assertRaises(SystemExit):
                native.main()
            batch.assert_not_called()
            self.assertIn("invalid ReadBench bundle identity", errors.getvalue())
