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


def output(*command: str, cwd: str | None = None) -> list[str]:
    return subprocess.run(command, cwd=cwd, check=True, stdout=subprocess.PIPE, text=True, encoding="utf-8").stdout.splitlines()


def run(binary: str, folder: str, deadline: float, output_wait: float, tests: list[str]) -> tuple[int, bytes, float]:
    started = time.monotonic()
    names = "|".join(map(re.escape, tests))
    nanoseconds = int((deadline - started) * 1e9)
    if nanoseconds <= 0:
        return 1, f"the time limit ended before these tests: {names}\n".encode(), 0
    process = subprocess.Popen([binary, "-test.paniconexit0", "-test.v", "-test.count=1", f"-test.timeout={nanoseconds}ns",
                                f"-test.run=^({names})$"], cwd=folder, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, bufsize=0)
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
        log.write(f"killed, because these tests ignored the time limit: {names}\n".encode())
    if not output_ended.wait(output_wait):
        status = 1
        log.write(f"the output did not end {output_wait:.0f} s after these tests: {names}\n".encode())
    return status, log.getvalue(), time.monotonic() - started


def main() -> int:
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    pattern, timeout, *flags = sys.argv[1:]
    processors = os.cpu_count() or 1
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as temporary:
        packages = [line.split("\t") for line in output("go", "list", *flags, "-f", PACKAGES, "./...") if line]
        subprocess.run(["go", "test", *flags, "-c", "-o", temporary + os.sep, "./..."], check=True)
        limit = float(timeout.removesuffix("m")) * 60
        deadline = time.monotonic() + limit
        groups = []
        for path, folder in packages:
            binary, = map(str, pathlib.Path(temporary).glob(f"{path.rpartition('/')[2]}.test*"))
            tests = output(binary, f"-test.list={pattern}", cwd=folder)
            count = processors * GROUPS_PER_PROCESSOR
            groups += [(binary, folder, deadline, max(limit / 10, 5), group) for start in range(count) if (group := tests[start::count])]
        if not groups:
            sys.exit(f"no test matches {pattern}")
        failed = 0
        with ThreadPoolExecutor(processors) as pool:
            running = {pool.submit(run, *group): group for group in groups}
            for number, finished in enumerate(as_completed(running), 1):
                status, log, seconds = finished.result()
                sys.stdout.buffer.write(log)
                sys.stdout.buffer.flush()
                print(f"group {number}/{len(groups)}: {len(running[finished][-1])} tests, exit {status}, {seconds:.0f} s", flush=True)
                failed |= status != 0
        return int(failed)


if __name__ == "__main__":
    sys.exit(main())
