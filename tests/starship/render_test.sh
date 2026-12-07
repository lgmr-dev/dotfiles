#!/usr/bin/env bash
# Check that the user's starship.toml shows the username, which tmux does not.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"

if ! grep -F "\$username\\" "$REPO_ROOT/starship/starship.toml" >/dev/null; then
    echo "FAIL: starship format must show username; tmux intentionally does not duplicate it"
    exit 1
fi
if ! awk '
    /^\[username\]$/ { in_user = 1; next }
    /^\[/ { in_user = 0 }
    in_user && /^disabled = false$/ { enabled = 1 }
    in_user && /^show_always = true$/ { show_always = 1 }
    END { exit(enabled && show_always ? 0 : 1) }
' "$REPO_ROOT/starship/starship.toml"; then
    echo "FAIL: starship username module must stay enabled and always visible"
    exit 1
fi

echo "OK"
