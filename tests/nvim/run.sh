#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"

if ! command -v nvim >/dev/null 2>&1; then
    echo "skipped: nvim not installed"
    exit 0
fi

cd "$REPO_ROOT"
isolated="$(mktemp -d "${TMPDIR:-/tmp}/dotfiles-nvim-spec.XXXXXX")"
trap 'rm -rf "$isolated"' EXIT
export XDG_DATA_HOME="$isolated/data" XDG_STATE_HOME="$isolated/state" XDG_CACHE_HOME="$isolated/cache"
nvim --headless \
    -u tests/nvim/minimal_init.lua \
    -c "PlenaryBustedDirectory tests/nvim/spec { minimal_init = 'tests/nvim/minimal_init.lua', sequential = true, timeout = 180000 }"
