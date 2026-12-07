#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
cd "$REPO_ROOT"

python3 - <<'PY'
import pathlib
import sys

failures = []

setup_sh = pathlib.Path("setup.sh").read_text(encoding="utf-8") + pathlib.Path("scripts/installer-bootstrap.sh").read_text(encoding="utf-8")
setup_ps1 = pathlib.Path("setup.ps1").read_text(encoding="utf-8") + pathlib.Path("scripts/installer-bootstrap.ps1").read_text(encoding="utf-8")

for banned in (
    'exec bash "$DEST/setup.sh" "$@"',
    'git clone "$REPO_URL" "$DEST"',
    "git -C \"$DEST\" pull --ff-only",
):
    if banned in setup_sh:
        failures.append(f"setup.sh still contains clone/reinvoke compatibility: {banned}")

for banned in (
    "& (Join-Path $dest 'setup.ps1') @PSBoundParameters",
    "git clone $RepoUrl $dest",
    "git -C $dest pull --ff-only",
):
    if banned in setup_ps1:
        failures.append(f"setup.ps1 still contains clone/reinvoke compatibility: {banned}")

if failures:
    for failure in failures:
        print(f"FAIL: {failure}")
    sys.exit(1)

print("OK: setup entrypoints are local-clone only")
PY
