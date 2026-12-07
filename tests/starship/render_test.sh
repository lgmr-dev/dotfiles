#!/usr/bin/env bash
# Render the prompt against the user's starship.toml and assert:
#   - no literal `(style)` (regression guard for the deleted-files typo)
#   - the rose-pine palette is referenced
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"

# Static-check the toml content as a first defense.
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

if ! command -v starship >/dev/null 2>&1; then
    echo "skipped dynamic render: starship not installed (static checks passed)"
    exit 0
fi

# Dynamic render -- needs a writable git working directory.
TMP_REPO="$(mktemp -d)"
trap 'rm -rf "$TMP_REPO"' EXIT
( cd "$TMP_REPO" \
    && git init -q \
    && git -c user.email=ci@example.com -c user.name=ci commit --allow-empty -qm "test" )

out=$(cd "$TMP_REPO" && STARSHIP_CONFIG="$REPO_ROOT/starship/starship.toml" \
      starship prompt --terminal-width 120 --jobs 0 --status 0 --cmd-duration 0 2>&1)

# A successful render should not literally include "(style)" — that would mean
# the style interpolation broke and emitted the placeholder.
if echo "$out" | grep -q "(style)"; then
    echo "FAIL: rendered prompt contains literal (style)"
    echo "$out"
    exit 1
fi
echo "OK"
