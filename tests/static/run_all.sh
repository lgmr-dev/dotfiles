#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
logs="$(mktemp -d)"
trap 'rm -rf "$logs"' EXIT
tests=()
pids=()
for t in "$SCRIPT_DIR"/*.sh; do
    [[ "${t##*/}" == "run_all.sh" ]] && continue
    bash "$t" > "$logs/${t##*/}" 2>&1 &
    tests+=("${t##*/}")
    pids+=("$!")
done
FAIL=0
for i in "${!tests[@]}"; do
    if ! wait "${pids[$i]}"; then FAIL=1; echo "FAIL: ${tests[$i]}"; fi
    echo "--- ${tests[$i]} ---"
    cat "$logs/${tests[$i]}"
done
exit "$FAIL"
