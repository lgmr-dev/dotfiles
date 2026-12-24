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


def lane(number, status="completed", conclusion="success", runner=7, attempt=1, ran=None, **steps):
    return {"name": f"mac lane {number}", "status": status, "conclusion": conclusion, "runner_id": runner, "run_attempt": attempt,
            "steps": [{"name": name.replace("suite_", "Mac suite: ").replace("take_", "take "),
                       "started_at": f"2026-01-01T0{ran or attempt}:0{order}:00Z",
                       "completed_at": f"2026-01-01T0{ran or attempt}:0{order + 1}:00Z",
                       "status": value if value in ("in_progress", "pending") else "completed",
                       "conclusion": None if value in ("in_progress", "pending") else value} for order, (name, value) in enumerate(steps.items())]}


DROPPED = dict(status="completed", conclusion="cancelled", runner=0)
QUEUED = dict(status="queued", conclusion=None, runner=0)
RUNNING = dict(status="in_progress", conclusion=None)
SKIPPED_WAVE = {"name": "mac lane ${{ matrix.lane }} wave 2", "status": "completed", "conclusion": "skipped", "runner_id": 0,
                "run_attempt": 1, "steps": []}


class MacPoolTest(unittest.TestCase):
    def call(self, command, reads, *arguments, event="pull_request", suites=("engine", "brew"), minutes=5, name="mac lane 2", attempt=1):
        clock = [START + datetime.timedelta(minutes=minutes)]
        reads = reads if reads and isinstance(reads[0], list) else [reads]
        polls = iter(reads)
        self.printed = []

        def api(path):
            if path.endswith("/1"):
                return {"run_started_at": "2026-01-01T00:00:00Z"}
            return {"jobs": next(polls, reads[-1])}

        def sleep(seconds):
            clock[0] += datetime.timedelta(seconds=seconds)

        with tempfile.TemporaryDirectory() as temporary:
            environment = {"GITHUB_RUN_ID": "1", "GITHUB_RUN_ATTEMPT": str(attempt), "GITHUB_EVENT_NAME": event,
                           "SUITES": json.dumps(suites), "LANE": name, "GITHUB_STEP_SUMMARY": str(Path(temporary) / "summary")}
            with mock.patch.dict(os.environ, environment), mock.patch.object(mac_pool, "api", api), \
                    mock.patch.object(mac_pool.time, "sleep", sleep), mock.patch.object(mac_pool, "now", lambda: clock[0]), \
                    mock.patch.object(mac_pool.sys, "argv", ["mac-pool.py", command, *arguments]), \
                    mock.patch("builtins.print", self.printed.append):
                return mac_pool.main()

    def gate(self, reads, event="pull_request", **options):
        return self.call("gate", reads, event=event, **options)

    def take(self, reads, suite="engine", **options):
        self.call("take", reads, suite, **options)
        return self.printed == ["run=true"]

    def test_the_gate_passes_when_one_lane_proves_every_suite(self):
        jobs = [lane(1, **DROPPED), lane(2, suite_engine="success", suite_brew="success"), SKIPPED_WAVE]
        for event in ("pull_request", "push"):
            self.assertEqual(self.gate(jobs, event), 0)

    def test_the_gate_uses_the_proof_of_an_earlier_attempt(self):
        jobs = [lane(1, suite_brew="success"), lane(1, attempt=2, suite_engine="success")]
        self.assertEqual(self.gate(jobs, "push", attempt=2), 0)

    def test_a_mac_fault_is_red_on_every_event(self):
        for jobs in ([lane(1, conclusion="failure", suite_engine="failure", suite_brew="success")],
                     [lane(1, **RUNNING, suite_engine="failure")],
                     [lane(1, conclusion="cancelled", suite_engine="cancelled", suite_brew="success")]):
            for event in ("pull_request", "push"):
                self.assertEqual(self.gate(jobs, event, minutes=60), 1)

    def test_only_a_pull_request_can_owe_a_suite_that_got_no_mac(self):
        dropped = [lane(number, **DROPPED) for number in range(1, 6)]
        self.assertEqual(self.gate(dropped), 0)
        self.assertEqual(self.gate(dropped, "push"), 1)
        self.assertEqual(self.gate(dropped, "workflow_dispatch"), 1)

    def test_a_pull_request_does_not_wait_longer_than_the_limit_for_a_mac(self):
        self.assertEqual(self.gate([lane(1, **QUEUED)]), 0)

    def test_a_pull_request_waits_for_a_suite_that_a_mac_runs(self):
        running = [lane(1, **QUEUED), lane(2, **RUNNING, suite_engine="in_progress")]
        failed = [lane(1, **QUEUED), lane(2, conclusion="failure", suite_engine="failure")]
        self.assertEqual(self.gate([running, running, failed], minutes=60), 1)

    def test_the_gate_waits_until_the_evidence_of_a_proven_suite_is_uploaded(self):
        steps = dict(suite_engine="success", suite_brew="success")
        self.assertEqual(self.gate([[lane(1, **RUNNING, **steps, upload="in_progress")],
                                    [lane(1, conclusion="failure", **steps, upload="failure")]]), 1)

    def test_a_rerun_without_a_mac_does_not_hide_an_earlier_fault(self):
        for broken in (lane(1, conclusion="failure", suite_engine="failure", suite_brew="success"),
                       lane(1, conclusion="failure", **{"suite_engine preparation": "failure"}, suite_brew="success"),
                       lane(1, conclusion="failure", take_engine="failure", suite_brew="success"),
                       lane(1, conclusion="cancelled", suite_engine="cancelled", suite_brew="success"),
                       lane(1, conclusion="failure", setup="failure")):
            with self.subTest(broken=broken):
                self.assertEqual(self.gate([broken, lane(1, **DROPPED, attempt=2)], attempt=2), 1)
                self.assertEqual(self.gate([[broken, lane(1, **QUEUED, attempt=2)],
                                            [broken, lane(1, attempt=2, suite_engine="success", suite_brew="success")]], attempt=2), 0)

    def test_a_rerun_repeats_a_suite_that_passed_on_one_mac_and_failed_on_another(self):
        passed = {"suite_brew": "success", "suite_engine preparation": "success", "suite_engine": "success"}
        for broken in ({"suite_engine preparation": "failure"}, dict(take_engine="success", suite_engine="failure"),
                       dict(take_engine="success", suite_engine="cancelled")):
            with self.subTest(broken=broken):
                first = [lane(1, conclusion="failure", **broken), lane(2, **passed), lane(2, attempt=2, ran=1, **passed)]
                self.assertTrue(self.take([*first, lane(1, **RUNNING, attempt=2)], name="mac lane 1", attempt=2))
                self.assertEqual(self.gate([*first, lane(1, **DROPPED, attempt=2)], "push", attempt=2), 1)
                self.assertEqual(self.gate([*first, lane(1, attempt=2, suite_engine="success")], "push", attempt=2), 0)

    def test_a_rerun_that_repairs_a_suite_can_owe_another_suite(self):
        broken = lane(1, conclusion="failure", suite_engine="failure")
        self.assertEqual(self.gate([broken, lane(1, attempt=2, suite_engine="success")], attempt=2), 0)

    def test_a_run_without_mac_lanes_owes_nothing_and_fails(self):
        self.assertEqual(self.gate([SKIPPED_WAVE]), 1)

    def test_a_new_wave_gets_only_the_open_suites_of_a_run_without_a_failure(self):
        for jobs, expected in (([lane(1, **DROPPED), lane(2, suite_engine="success")], 'open=["brew"]'),
                               ([lane(1, **DROPPED), lane(2, conclusion="failure", suite_engine="failure")], "open=[]")):
            self.call("open", jobs, event="push")
            self.assertEqual(self.printed, [expected])

    def test_one_lane_takes_an_open_suite(self):
        own = lane(2, **RUNNING, take_engine="in_progress")
        for other, expected in (
            (lane(1, **DROPPED), True),
            (lane(3, **RUNNING, take_engine="in_progress"), True),
            (lane(3, **RUNNING, take_engine="success", suite_engine="in_progress"), False),
            (lane(3, **RUNNING, take_engine="success", suite_engine="skipped"), True),
            (lane(3, **RUNNING, take_engine="success", **{"suite_engine preparation": "in_progress"}, suite_engine="pending"), False),
            (lane(3, **RUNNING, take_engine="success", **{"suite_engine preparation": "failure"}, suite_engine="skipped"), False),
            (lane(3, suite_engine="success"), False),
            (lane(3, conclusion="failure", suite_engine="failure"), False),
            (lane(3, conclusion="cancelled", take_engine="success", suite_engine="cancelled"), True),
        ):
            with self.subTest(other=other):
                self.assertEqual(self.take([other, own]), expected)

    def test_a_lane_waits_until_the_other_lane_has_decided(self):
        own = lane(2, **RUNNING, take_engine="in_progress")
        for undecided in (lane(1, **RUNNING, take_engine="in_progress"),
                          lane(3, **RUNNING, take_engine="success", suite_engine="pending")):
            for outcome, expected in (("in_progress", False), ("skipped", True)):
                decided = {**undecided, "steps": lane(1, take_engine="success", suite_engine=outcome)["steps"]}
                self.assertEqual(self.take([[undecided, own], [undecided, own], [decided, own]]), expected)

    def test_a_lane_takes_no_unselected_or_late_suite(self):
        self.assertFalse(self.take([], "neovim"))
        self.assertFalse(self.take([], minutes=21))
        self.assertFalse(self.take([], minutes=19.95))
        self.assertTrue(self.take([], minutes=21, event="push"))

    def test_a_lane_takes_no_suite_that_a_green_gate_would_ignore(self):
        for conclusion, expected in (("success", False), ("failure", True)):
            gate = {"name": "installer gate", "status": "completed", "conclusion": conclusion, "run_attempt": 2}
            self.assertEqual(self.take([gate], attempt=2), expected)

    def test_main_owes_each_suite_since_its_last_successful_gate(self):
        runs = [{"id": 4, "head_sha": "d", "event": "push"}, {"id": 3, "head_sha": "c", "event": "pull_request"},
                {"id": 2, "head_sha": "b", "event": "push"}, {"id": 1, "head_sha": "a", "event": "schedule"}]

        def api(path):
            if "workflows" in path:
                return {"workflow_runs": runs}
            return {"jobs": [{"name": "mac lane 1", "conclusion": "cancelled"},
                             {"name": "installer gate", "conclusion": "failure" if "/4/" in path else "success"}]}

        with mock.patch.object(mac_pool, "api", api), \
                mock.patch.object(mac_pool.subprocess, "run", return_value=mock.Mock(stdout="d\nc\nb\na\n")):
            self.assertEqual(mac_pool.last_proven(), "b")

    def test_the_workflow_offers_every_suite_to_a_lane(self):
        workflow = (ROOT / ".github/workflows/installer-engine.yml").read_text(encoding="utf-8")
        for pattern in (r"- name: 'Mac suite: ([a-z-]+)'", r"- name: take ([a-z-]+)", r"mac-pool\.py take ([a-z-]+)"):
            self.assertEqual(re.findall(pattern, workflow), list(mac_pool.SUITES))


if __name__ == "__main__":
    unittest.main()
