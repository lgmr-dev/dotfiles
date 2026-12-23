#!/usr/bin/env python3
"""Share the Mac test suites of one workflow run between the Mac lanes that get a runner.

A suite is proven when GitHub reports the step "Mac suite: <suite>" as a success.
"""

from __future__ import annotations

import datetime
import json
import os
import pathlib
import re
import subprocess
import sys
import time
from typing import Any, Callable
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[1]
SUITES: dict[str, list[str]] = json.loads((ROOT / ".github/mac-suites.json").read_text(encoding="utf-8"))
LANE = re.compile(r"mac lane \d+(?: wave \d+)?")
PULL_REQUEST_LIMIT = datetime.timedelta(minutes=25)
WAVE_GAP = datetime.timedelta(minutes=4)
HISTORY = 50

Job = dict[str, Any]


def api(path: str) -> Any:
    request = urllib.request.Request(
        f"{os.environ['GITHUB_API_URL']}/repos/{os.environ['GITHUB_REPOSITORY']}/{path}",
        headers={"Authorization": f"Bearer {os.environ['GH_TOKEN']}", "Accept": "application/vnd.github+json"})
    for attempt in range(5):
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                return json.load(response)
        except OSError:
            if attempt == 4:
                raise
            time.sleep(5 * (attempt + 1))


def lanes(which: str) -> list[Job]:
    found: list[Job] = []
    page = 1
    while True:
        jobs = api(f"actions/runs/{os.environ['GITHUB_RUN_ID']}/jobs?filter={which}&per_page=100&page={page}")["jobs"]
        found += [job for job in jobs if LANE.fullmatch(job["name"])]
        if len(jobs) < 100:
            return found
        page += 1


def step(job: Job, name: str) -> dict[str, Any]:
    return next((item for item in job.get("steps") or [] if item["name"] == name), {})


def proven(jobs: list[Job]) -> set[str]:
    return {suite for suite in SUITES for job in jobs if step(job, f"Mac suite: {suite}").get("conclusion") == "success"}


def faults(jobs: list[Job]) -> list[str]:
    found = []
    for job in jobs:
        failed = [item["name"] for item in job.get("steps") or [] if item.get("conclusion") == "failure"]
        ended = job["status"] == "completed" and job.get("runner_id") and job["conclusion"] != "success"
        if failed or ended:
            found.append(f"{job['name']}: {', '.join(failed) or job['conclusion']}")
    return found


def holds(job: Job, suite: str) -> bool:
    run = step(job, f"Mac suite: {suite}")
    if run.get("status") == "completed":
        return run.get("conclusion") not in ("skipped", "cancelled")
    return job["status"] == "in_progress" and (
        run.get("status") == "in_progress" or step(job, f"take {suite}").get("status") == "completed")


def may_take(suite: str, lane: str, jobs: list[Job]) -> bool:
    for job in jobs:
        if job["name"] == lane:
            continue
        if holds(job, suite):
            return False
        if job["status"] == "in_progress" and job["name"] < lane and step(job, f"take {suite}").get("status") == "in_progress":
            return False
    return True


def verdict(selected: list[str], latest: list[Job], every: list[Job], pull_request: bool, late: bool,
            idle: bool) -> tuple[str, list[str]]:
    broken = faults(latest)
    if broken:
        return "failed", broken
    missing = [suite for suite in selected if suite not in proven(every)]
    if not missing:
        return "proven", []
    if pull_request and latest and (late or idle):
        return "owed", missing
    if idle:
        return "unproven", missing
    return "wait", missing


def late(now: datetime.datetime) -> bool:
    started = datetime.datetime.fromisoformat(
        api(f"actions/runs/{os.environ['GITHUB_RUN_ID']}")["run_started_at"].replace("Z", "+00:00"))
    return now - started > PULL_REQUEST_LIMIT


def now() -> datetime.datetime:
    return datetime.datetime.now(datetime.timezone.utc)


def plan(areas: list[str], event: str) -> list[str]:
    return [suite for suite, needed in SUITES.items()
            if set(needed) & set(areas) or (not needed and event in ("schedule", "workflow_dispatch"))]


def take(suite: str) -> bool:
    pull_request = os.environ["GITHUB_EVENT_NAME"] == "pull_request"
    if suite not in json.loads(os.environ["SUITES"]) or (pull_request and late(now())):
        return False
    time.sleep(6)
    return suite not in proven(lanes("all")) and may_take(suite, os.environ["LANE"], lanes("latest"))


def gate(selected: list[str], pull_request: bool) -> int:
    active = now()
    while True:
        latest = lanes("latest")
        if any(job["status"] != "completed" for job in latest):
            active = now()
        result, names = verdict(selected, latest, lanes("all"), pull_request, late(now()), now() - active > WAVE_GAP)
        if result != "wait":
            break
        time.sleep(20)
    text = {"proven": "Each selected Mac suite passed.",
            "failed": "A Mac suite failed: ",
            "owed": "GitHub supplied no Mac in time. The run on main must still prove: ",
            "unproven": "GitHub supplied no Mac. Not proven: "}[result] + ", ".join(names)
    level = {"proven": "notice", "owed": "warning"}.get(result, "error")
    print(f"::{level} title=Mac suites::{text}")
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as summary:
        summary.write(f"### Mac suites: {result}\n\n{text}\n")
    return 0 if result in ("proven", "owed") else 1


def last_proven(commits: list[str], checks: Callable[[str], list[dict[str, Any]]]) -> str | None:
    for commit in commits:
        if any(check["conclusion"] == "success" and check["app"]["slug"] == "github-actions" for check in checks(commit)):
            return commit
    return None


def main() -> int:
    command, arguments = sys.argv[1], sys.argv[2:]
    if command == "plan":
        print(json.dumps(plan(json.loads(arguments[0]), os.environ["GITHUB_EVENT_NAME"])))
    elif command == "take":
        print(f"run={str(take(arguments[0])).lower()}")
    elif command == "open":
        done = proven(lanes("all"))
        print("open=" + json.dumps([suite for suite in json.loads(os.environ["SUITES"]) if suite not in done]))
    elif command == "gate":
        return gate(json.loads(os.environ["SUITES"]), os.environ["GITHUB_EVENT_NAME"] == "pull_request")
    elif command == "last-proven":
        commits = subprocess.run(["git", "rev-list", "--first-parent", f"--max-count={HISTORY}", "HEAD"], check=True,
                                 capture_output=True, text=True).stdout.split()
        print(last_proven(commits, lambda commit: api(
            f"commits/{commit}/check-runs?check_name=installer%20gate&filter=latest")["check_runs"]) or "")
    else:
        sys.exit("usage: mac-pool.py plan <areas> | take <suite> | open | gate | last-proven")
    return 0


if __name__ == "__main__":
    sys.exit(main())
