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
POOL = re.compile(r"mac (?:lane|wave) .+")
PULL_REQUEST_LIMIT = datetime.timedelta(minutes=20)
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


def pool() -> list[Job]:
    found: list[Job] = []
    page = 1
    while True:
        jobs = api(f"actions/runs/{os.environ['GITHUB_RUN_ID']}/jobs?filter=all&per_page=50&page={page}")["jobs"]
        found += [job for job in jobs if POOL.fullmatch(job["name"])]
        if len(jobs) < 50:
            return found
        page += 1


def this_attempt(jobs: list[Job]) -> list[Job]:
    return [job for job in jobs if job["run_attempt"] == int(os.environ["GITHUB_RUN_ATTEMPT"])]


def step(job: Job, name: str) -> dict[str, Any]:
    return next((item for item in job.get("steps") or [] if item["name"] == name), {})


def failed_steps(job: Job) -> list[str]:
    return [item["name"] for item in job.get("steps") or [] if item.get("conclusion") == "failure"]


def proven(jobs: list[Job]) -> set[str]:
    return {suite for suite in SUITES for job in jobs if step(job, f"Mac suite: {suite}").get("conclusion") == "success"}


def faults(jobs: list[Job]) -> list[str]:
    found = []
    for job in this_attempt(jobs):
        failed = failed_steps(job)
        ended = job["status"] == "completed" and job.get("runner_id") and job["conclusion"] != "success"
        if failed or ended:
            found.append(f"{job['name']}: {', '.join(failed) or job['conclusion']}")
    return found


def failed_before(jobs: list[Job], missing: list[str]) -> list[str]:
    names = {name for suite in missing for name in (f"Mac suite: {suite}", f"Mac suite: {suite} preparation")}
    return [f"{job['name']}, attempt {job['run_attempt']}: {name}"
            for job in jobs for name in failed_steps(job) if name in names]


def claim(job: Job, suite: str, lane: str) -> str:
    run = step(job, f"Mac suite: {suite}")
    taking = step(job, f"take {suite}").get("status")
    if run.get("status") == "completed":
        return "open" if run.get("conclusion") in ("skipped", "cancelled") else "held"
    if job["status"] != "in_progress":
        return "open"
    if run.get("status") == "in_progress":
        return "held"
    if taking == "completed" or (taking == "in_progress" and job["name"] < lane):
        return "undecided"
    return "open"


def verdict(selected: list[str], jobs: list[Job], pull_request: bool, late: bool, idle: bool) -> tuple[str, list[str]]:
    broken = faults(jobs)
    if broken:
        return "failed", broken
    done = proven(jobs)
    missing = [suite for suite in selected if suite not in done]
    if not missing:
        return "proven", []
    lanes = [job["status"] for job in this_attempt(jobs) if job["conclusion"] != "skipped"]
    owed = pull_request and lanes and "in_progress" not in lanes and (late or set(lanes) == {"completed"})
    if not owed and not idle:
        return "wait", missing
    broken = failed_before(jobs, missing)
    if broken:
        return "failed", broken
    return ("owed" if owed else "unproven"), missing


def now() -> datetime.datetime:
    return datetime.datetime.now(datetime.timezone.utc)


def deadline() -> datetime.datetime:
    if os.environ["GITHUB_EVENT_NAME"] != "pull_request":
        return datetime.datetime.max.replace(tzinfo=datetime.timezone.utc)
    started = api(f"actions/runs/{os.environ['GITHUB_RUN_ID']}")["run_started_at"]
    return datetime.datetime.fromisoformat(started.replace("Z", "+00:00")) + PULL_REQUEST_LIMIT


def plan(areas: list[str], event: str) -> list[str]:
    return [suite for suite, needed in SUITES.items()
            if set(needed) & set(areas) or (not needed and event in ("schedule", "workflow_dispatch"))]


def take(suite: str) -> bool:
    lane = os.environ["LANE"]
    if suite not in json.loads(os.environ["SUITES"]) or now() > deadline() or suite in proven(pool()):
        return False
    while True:
        time.sleep(6)
        jobs = pool()
        claims = {claim(job, suite, lane) for job in this_attempt(jobs) if job["name"] != lane}
        if suite in proven(jobs) or "held" in claims:
            return False
        if "undecided" not in claims:
            return True


def open_suites(selected: list[str]) -> list[str]:
    jobs = pool()
    done = proven(jobs)
    return [] if faults(jobs) else [suite for suite in selected if suite not in done]


def gate(selected: list[str]) -> int:
    limit = deadline()
    active = now()
    while True:
        jobs = pool()
        if any(job["status"] != "completed" for job in this_attempt(jobs)):
            active = now()
        result, names = verdict(selected, jobs, os.environ["GITHUB_EVENT_NAME"] == "pull_request", now() > limit,
                                now() - active > WAVE_GAP)
        if result != "wait":
            break
        time.sleep(30)
    text = {"proven": "Each selected Mac suite passed.",
            "failed": "A Mac suite failed: ",
            "owed": "No Mac ran these suites in time. The run on main must still prove: ",
            "unproven": "No Mac ran these suites: "}[result] + ", ".join(names)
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
        print("open=" + json.dumps(open_suites(json.loads(os.environ["SUITES"]))))
    elif command == "gate":
        return gate(json.loads(os.environ["SUITES"]))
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
