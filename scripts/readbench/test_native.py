import json
from pathlib import Path
import tempfile
import unittest

from native import plan, result


class TraceTests(unittest.TestCase):
    def test_counterbalance(self):
        jobs = list(plan())
        self.assertEqual(len({job["runId"] for job in jobs}), 24)
        for task in ("A1", "A2", "B1", "B2", "C1", "C2"):
            pair = [job for job in jobs if job["testId"] == task]
            self.assertEqual([job["condition"] for job in pair], list("ONNO"))
            self.assertEqual(len({job["request"] for job in pair}), 1)

    def test_commit_can_follow_run_end(self):
        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp)
            end = dict(ok=True, actualModel="m", actualModelConfirmed=True,
                       actualThoughtLevel="medium", thoughtLevelApplied=True,
                       thoughtLevelConfirmed=True, viewWritten=True)
            app = folder / "app.jsonl"
            ui = folder / "ui.jsonl"
            save_end = dict(runId=folder.name, event="run.end", data=end)
            app.write_text(json.dumps(save_end) + "\n")
            with ui.open("w") as out:
                for i, key in enumerate(("request", "answer", "commit")):
                    out.write(json.dumps(dict(runId=folder.name, event=key, elapsedMs=i)))
                    out.flush()
                    self.assertEqual(result(folder, "m")["status"], "failed")
                    out.write("\n")
            self.assertEqual(result(folder, "m")["status"], "recorded")
            self.assertEqual(result(folder, "other")["status"], "failed")
            end.update(ok=False, viewWritten=False, failure="Quota reached")
            app.write_text(json.dumps(save_end) + "\n")
            self.assertEqual(result(folder, "m")["status"], "quota")
            ui.write_text('{"runId":"foreign"}\n')
            with self.assertRaises(ValueError):
                result(folder, "m")
