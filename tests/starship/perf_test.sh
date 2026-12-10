#!/usr/bin/env bash
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"

if ! command -v starship >/dev/null 2>&1; then
    echo "skipped: starship not installed"
    exit 0
fi
if ! command -v hyperfine >/dev/null 2>&1; then
    echo "skipped: hyperfine not installed (brew install hyperfine)"
    exit 0
fi

budget_ms=80
if [[ "${CI:-}" == "true" ]]; then budget_ms=150; fi

TMP_REPO="$(mktemp -d)"
trap 'rm -rf "$TMP_REPO"' EXIT
( cd "$TMP_REPO" \
    && git init -q \
    && git -c user.email=ci@example.com -c user.name=ci commit --allow-empty -qm "test" \
    && touch foo )

JSON_OUT="$TMP_REPO/hyperfine.json"
(
    cd "$TMP_REPO"
    STARSHIP_CONFIG="$REPO_ROOT/starship/starship.toml" \
        hyperfine --warmup 3 --runs 20 --export-json "$JSON_OUT" \
        "starship prompt --jobs 0 --status 0 --cmd-duration 0" >/dev/null
)

python3 "$REPO_ROOT/tests/starship/check_perf.py" "$JSON_OUT" "$budget_ms"
