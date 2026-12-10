#!/usr/bin/env bash
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"

if ! command -v pwsh >/dev/null 2>&1; then
    echo "skipped: pwsh not installed (brew install powershell)"
    exit 0
fi

fail=0
check_file() {
    local f="$1"
    # shellcheck disable=SC2016  # the $ are PowerShell vars; single quotes are deliberate
    PS1_PARSE_FILE="$f" pwsh -NoProfile -Command '
$path = $env:PS1_PARSE_FILE
$tokens = $null
$errors = $null
[System.Management.Automation.Language.Parser]::ParseFile($path, [ref]$tokens, [ref]$errors) | Out-Null
if ($errors.Count -gt 0) {
    foreach ($e in $errors) { Write-Error $e.Message }
    exit 1
}
exit 0
'
}

while IFS= read -r f; do
    if out=$(check_file "$f" 2>&1); then
        echo "ok  : $f"
    else
        echo "FAIL: $f"
        printf '%s\n' "${out//$'\n'/$'\n  '}"
        fail=1
    fi
done < <(
    find "$REPO_ROOT" -type f -name "*.ps1" -not -path "*/.git/*" -not -path "*/tests/.cache/*"
)

[[ $fail -eq 0 ]] && echo "all ps1 files parse" || exit 1
