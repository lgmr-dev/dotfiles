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
from typing import Any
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


def run_jobs() -> list[Job]:
    found: list[Job] = []
    page = 1
    while True:
        jobs = api(f"actions/runs/{os.environ['GITHUB_RUN_ID']}/jobs?filter=all&per_page=50&page={page}")["jobs"]
        found += jobs
        if len(jobs) < 50:
            return found
        page += 1


def pool() -> list[Job]:
    return [job for job in run_jobs() if POOL.fullmatch(job["name"])]


def this_attempt(jobs: list[Job]) -> list[Job]:
    return [job for job in jobs if job["run_attempt"] == int(os.environ["GITHUB_RUN_ATTEMPT"])]


def step(job: Job, name: str) -> dict[str, Any]:
    return next((item for item in job.get("steps") or [] if item["name"] == name), {})


def proven(jobs: list[Job]) -> set[str]:
    done = set()
    for suite in SUITES:
        last_pass_start = last_fault_end = ""
        for job in jobs:
            parts = [part for name in (f"Mac suite: {suite} preparation", f"Mac suite: {suite}") if (part := step(job, name))]
            for part in parts:
                if part["conclusion"] in ("failure", "cancelled"):
                    last_fault_end = max(last_fault_end, part["completed_at"])
            if step(job, f"Mac suite: {suite}").get("conclusion") == "success":
                last_pass_start = max(last_pass_start, parts[0]["started_at"])
        if last_pass_start > last_fault_end:
            done.add(suite)
    return done


def fault(job: Job) -> str:
    failed = [item["name"] for item in job.get("steps") or [] if item.get("conclusion") == "failure"]
    ended = job["status"] == "completed" and job.get("runner_id") and job["conclusion"] != "success"
    return f"{job['name']}: {', '.join(failed) or job['conclusion']}" if failed or ended else ""


def faults(jobs: list[Job]) -> list[str]:
    return [fault(job) for job in this_attempt(jobs) if fault(job)]


def earlier_faults(jobs: list[Job]) -> list[str]:
    done = proven(jobs)
    found = []
    for job in jobs:
        broken = {suite for suite in SUITES for name in (f"take {suite}", f"Mac suite: {suite} preparation", f"Mac suite: {suite}")
                  if step(job, name).get("conclusion") in ("failure", "cancelled")}
        if fault(job) and (not broken or broken - done):
            found.append(f"attempt {job['run_attempt']}, {fault(job)}")
    return found


def claim(job: Job, suite: str, lane: str) -> str:
    running = job["status"] == "in_progress"
    run = step(job, f"Mac suite: {suite}")
    for item in (step(job, f"Mac suite: {suite} preparation"), run):
        if item.get("conclusion") == "failure" or (running and item.get("status") == "in_progress"):
            return "held"
    if not running or run.get("status") == "completed":
        return "open"
    taking = step(job, f"take {suite}").get("status")
    if taking == "completed" or (taking == "in_progress" and job["name"] < lane):
        return "undecided"
    return "open"


def verdict(selected: list[str], jobs: list[Job], pull_request: bool, late: bool, idle: bool) -> tuple[str, list[str]]:
    broken = faults(jobs)
    if broken:
        return "failed", broken
    done = proven(jobs)
    missing = [suite for suite in selected if suite not in done]
    lanes = [job["status"] for job in this_attempt(jobs) if job["conclusion"] != "skipped"]
    if "in_progress" in lanes:
        return "wait", missing
    if not missing:
        return "proven", []
    owed = pull_request and lanes and (late or set(lanes) == {"completed"})
    if not owed and not idle:
        return "wait", missing
    broken = earlier_faults(jobs)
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
    if suite not in json.loads(os.environ["SUITES"]):
        return False
    limit = deadline()
    if now() > limit:
        return False
    jobs = run_jobs()
    decided = any(job["name"] == "installer gate" and job["conclusion"] == "success" for job in this_attempt(jobs))
    if decided or suite in proven(jobs):
        return False
    while True:
        time.sleep(6)
        jobs = pool()
        claims = {claim(job, suite, lane) for job in this_attempt(jobs) if job["name"] != lane}
        if now() > limit or suite in proven(jobs) or "held" in claims:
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


def last_proven() -> str:
    commits = subprocess.run(["git", "rev-list", "--first-parent", f"--max-count={HISTORY}", "HEAD"], check=True,
                             capture_output=True, text=True).stdout.split()
    runs = api("actions/workflows/installer-engine.yml/runs?branch=main&status=completed&per_page=100")["workflow_runs"]
    for commit in commits:
        for run in runs:
            if run["head_sha"] == commit and run["event"] != "pull_request":
                jobs = api(f"actions/runs/{run['id']}/jobs?per_page=100")["jobs"]
                if any(job["name"] == "installer gate" and job["conclusion"] == "success" for job in jobs):
                    return commit
    return ""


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
        print(last_proven())
    else:
        sys.exit("usage: mac-pool.py plan <areas> | take <suite> | open | gate | last-proven")
    return 0


if __name__ == "__main__":
    sys.exit(main())
