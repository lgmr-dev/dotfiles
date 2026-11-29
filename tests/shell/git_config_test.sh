#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
CONFIG="$REPO_ROOT/git/config"

if git config --file "$CONFIG" --get-regexp '^(user\.|pull\.ff$)' >/dev/null; then
    echo "FAIL: Git defaults must not set personal identity or an ff-only pull policy" >&2
    exit 1
fi

echo "Git defaults without identity or ff-only pull OK"
