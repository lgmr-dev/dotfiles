#!/usr/bin/env python3
"""Run the matching Go tests of every package below the current folder, one process for each processor.

usage: go-test-shards.py <test pattern> <minutes for all tests>m [build flag...]
"""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor, as_completed
import io
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time

GROUPS_PER_PROCESSOR = 8
PACKAGES = "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}\t{{.Dir}}{{end}}"


def run(binary: str, folder: str, deadline: float, output_wait: float, selection: str) -> tuple[int, bytes, float]:
    started = time.monotonic()
    nanoseconds = int((deadline - started) * 1e9)
    if nanoseconds <= 0:
        return 1, f"the time limit ended before {selection}\n".encode(), 0
    process = subprocess.Popen([binary, "-test.paniconexit0", "-test.v", "-test.count=1", f"-test.timeout={nanoseconds}ns",
                                selection], cwd=folder, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, bufsize=0)
    log, output_ended = io.BytesIO(), threading.Event()

    def copy_output() -> None:
        shutil.copyfileobj(process.stdout, log)
        output_ended.set()

    threading.Thread(target=copy_output, daemon=True).start()
    try:
        status = process.wait(deadline + max(output_wait, 60) - time.monotonic())
    except subprocess.TimeoutExpired:
        process.kill()
        status = process.wait() or 1
        log.write(f"killed, because this process ignored the time limit: {selection}\n".encode())
    if not output_ended.wait(output_wait):
        status = 1
        log.write(f"the output did not end {output_wait:.0f} s after {selection}\n".encode())
    return status, log.getvalue(), time.monotonic() - started


def main() -> int:
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    pattern, timeout, *flags = sys.argv[1:]
    processors = os.cpu_count() or 1
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as temporary:
        listed = subprocess.run(["go", "list", *flags, "-f", PACKAGES, "./..."], check=True, stdout=subprocess.PIPE, encoding="utf-8").stdout
        packages = [line.split("\t") for line in listed.splitlines() if line]
        subprocess.run(["go", "test", *flags, "-c", "-o", temporary + os.sep, "./..."], check=True)
        limit = float(timeout.removesuffix("m")) * 60
        deadline, output_wait = time.monotonic() + limit, max(limit / 10, 5)
        groups = []
        for path, folder in packages:
            binary, = map(str, pathlib.Path(temporary).glob(f"{path.rpartition('/')[2]}.test*"))
            status, log, _ = run(binary, folder, deadline, output_wait, f"-test.list={pattern}")
            tests = log.decode("utf-8", "replace").splitlines()
            if status:
                sys.exit(f"{path} did not list its tests, exit {status}:\n" + "\n".join(tests))
            count = processors * GROUPS_PER_PROCESSOR
            groups += [(binary, folder, deadline, output_wait, group) for start in range(count) if (group := tests[start::count])]
        if not groups:
            sys.exit(f"no test matches {pattern}")
        failed = 0
        with ThreadPoolExecutor(processors) as pool:
            running = {pool.submit(run, *process, f"-test.run=^({'|'.join(map(re.escape, tests))})$"): tests for *process, tests in groups}
            for number, finished in enumerate(as_completed(running), 1):
                status, log, seconds = finished.result()
                if missing := [test for test in running[finished] if f"=== RUN   {test}\n".encode() not in log]:
                    status = status or 1
                    log += f"these listed tests did not start: {missing}\n".encode()
                sys.stdout.buffer.write(log)
                sys.stdout.buffer.flush()
                print(f"group {number}/{len(groups)}: {len(running[finished])} tests, exit {status}, {seconds:.0f} s", flush=True)
                failed |= status != 0
        return int(failed)


if __name__ == "__main__":
    sys.exit(main())
