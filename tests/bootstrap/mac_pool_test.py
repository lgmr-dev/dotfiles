import datetime
import importlib.util
import json
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("mac_pool", ROOT / "scripts/mac-pool.py")
mac_pool = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(mac_pool)
START = datetime.datetime(2026, 1, 1, tzinfo=datetime.timezone.utc)


def lane(number, status="completed", conclusion="success", runner=7, **steps):
    return {"name": f"mac lane {number}", "status": status, "conclusion": conclusion, "runner_id": runner, "steps": [
        {"name": name.replace("suite_", "Mac suite: ").replace("take_", "take "),
         "status": value if value in ("in_progress", "pending") else "completed",
         "conclusion": None if value in ("in_progress", "pending") else value} for name, value in steps.items()]}


DROPPED = dict(status="completed", conclusion="cancelled", runner=0)


class MacPoolTest(unittest.TestCase):
    def call(self, command, latest, *arguments, every=None, event="pull_request", suites=("engine", "brew"), minutes=5, name="mac lane 2"):
        clock = [START + datetime.timedelta(minutes=minutes)]

        def api(path):
            if path.endswith("/1"):
                return {"run_started_at": "2026-01-01T00:00:00Z"}
            return {"jobs": every if "filter=all" in path and every is not None else latest}

        def sleep(seconds):
            clock[0] += datetime.timedelta(seconds=seconds)

        with tempfile.TemporaryDirectory() as temporary:
            environment = {"GITHUB_RUN_ID": "1", "GITHUB_EVENT_NAME": event, "SUITES": json.dumps(suites), "LANE": name,
                           "GITHUB_STEP_SUMMARY": str(Path(temporary) / "summary")}
            with mock.patch.dict(os.environ, environment), mock.patch.object(mac_pool, "api", api), \
                    mock.patch.object(mac_pool.time, "sleep", sleep), mock.patch.object(mac_pool, "now", lambda: clock[0]), \
                    mock.patch("builtins.print"):
                return getattr(mac_pool, command)(*arguments)

    def gate(self, latest, event="pull_request", **options):
        return self.call("gate", latest, ["engine", "brew"], event == "pull_request", event=event, **options)

    def test_the_gate_passes_when_one_lane_proves_every_suite(self):
        jobs = [lane(1, **DROPPED), lane(2, suite_engine="success", suite_brew="success")]
        for event in ("pull_request", "push"):
            self.assertEqual(self.gate(jobs, event), 0)

    def test_the_gate_uses_the_proof_of_an_earlier_attempt(self):
        earlier = lane(1, suite_brew="success")
        self.assertEqual(self.gate([lane(1, suite_engine="success")], "push", every=[earlier, lane(1, suite_engine="success")]), 0)

    def test_a_mac_fault_is_red_on_every_event(self):
        for jobs in ([lane(1, conclusion="failure", suite_engine="failure", suite_brew="success")],
                     [lane(1, status="in_progress", conclusion=None, suite_engine="failure")],
                     [lane(1, conclusion="cancelled", suite_engine="cancelled", suite_brew="success")]):
            for event in ("pull_request", "push"):
                self.assertEqual(self.gate(jobs, event, minutes=60), 1)

    def test_only_a_pull_request_can_owe_a_suite_that_got_no_mac(self):
        dropped = [lane(number, **DROPPED) for number in range(1, 6)]
        self.assertEqual(self.gate(dropped), 0)
        self.assertEqual(self.gate(dropped, "push"), 1)
        self.assertEqual(self.gate(dropped, "workflow_dispatch"), 1)

    def test_a_pull_request_does_not_wait_longer_than_the_limit(self):
        self.assertEqual(self.gate([lane(1, status="queued", conclusion=None, runner=0)]), 0)

    def test_a_run_without_mac_lanes_owes_nothing_and_fails(self):
        self.assertEqual(self.gate([]), 1)

    def test_one_lane_takes_an_open_suite(self):
        running = dict(status="in_progress", conclusion=None)
        for other, expected in (
            (lane(1, **DROPPED), True),
            (lane(1, **running, take_engine="in_progress"), False),
            (lane(3, **running, take_engine="in_progress"), True),
            (lane(3, **running, take_engine="success", suite_engine="pending"), False),
            (lane(3, **running, take_engine="success", suite_engine="in_progress"), False),
            (lane(3, **running, take_engine="success", suite_engine="skipped"), True),
            (lane(3, suite_engine="success"), False),
            (lane(3, conclusion="failure", suite_engine="failure"), False),
            (lane(3, conclusion="cancelled", take_engine="success", suite_engine="cancelled"), True),
        ):
            with self.subTest(other=other):
                self.assertEqual(self.call("take", [other, lane(2, **running, take_engine="in_progress")], "engine"), expected)

    def test_a_lane_takes_no_unselected_or_late_suite(self):
        self.assertFalse(self.call("take", [], "neovim"))
        self.assertFalse(self.call("take", [], "engine", minutes=26))
        self.assertTrue(self.call("take", [], "engine", minutes=26, event="push"))

    def test_the_workflow_offers_every_suite_to_a_lane(self):
        workflow = (ROOT / ".github/workflows/installer-engine.yml").read_text(encoding="utf-8")
        for pattern in (r"- name: 'Mac suite: ([a-z-]+)'", r"- name: take ([a-z-]+)", r"mac-pool\.py take ([a-z-]+)"):
            self.assertEqual(re.findall(pattern, workflow), list(mac_pool.SUITES))


if __name__ == "__main__":
    unittest.main()
