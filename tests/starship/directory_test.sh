#!/usr/bin/env bash
set -uo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
TOML="$REPO_ROOT/starship/starship.toml"

grep -qE '^truncation_length[[:space:]]*=[[:space:]]*0([[:space:]]|$)' "$TOML" \
    || { echo "FAIL: starship.toml truncation_length is not 0 (path would be truncated)"; exit 1; }
grep -qE '^truncate_to_repo[[:space:]]*=[[:space:]]*false([[:space:]]|$)' "$TOML" \
    || { echo "FAIL: starship.toml is missing truncate_to_repo = false (collapses to repo root)"; exit 1; }

if ! command -v starship >/dev/null 2>&1; then
    echo "skipped dynamic render: starship not installed (static checks passed)"
    exit 0
fi

base="$(mktemp -d)"
trap 'rm -rf "$base"' EXIT
deep="$base/lvl1/lvl2/lvl3/lvl4"
mkdir -p "$deep"
out=$(cd "$deep" && STARSHIP_CONFIG="$TOML" starship module directory 2>&1)
if ! grep -q "lvl1/lvl2/lvl3/lvl4" <<<"$out"; then
    echo "FAIL: directory module truncated a 4-deep path (expected the full path)"
    echo "got: $out"
    exit 1
fi

for name in Documents Downloads Music Pictures; do
    if grep -qE "^${name}[[:space:]]*=[[:space:]]*\"[[:space:]]*\"" "$TOML"; then
        echo "FAIL: [directory.substitutions] $name is blank/whitespace-only (lost its glyph)"
        exit 1
    fi
    grep -qE "^${name}[[:space:]]*=[[:space:]]*\"[^\"]+ ${name}\"" "$TOML" \
        || { echo "FAIL: $name substitution is not 'icon + name' (expected a glyph then '$name')"; exit 1; }
done

echo "OK"
