$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or -not $IsWindows) {
    throw 'Windows host preparation requires a disposable GitHub-hosted runner'
}
$disk = Split-Path -Qualifier $env:RUNNER_TEMP
fsutil 8dot3name set $disk 0
if ($LASTEXITCODE -ne 0) { throw "Short file names are not available on $disk" }
$default = (Get-Item -LiteralPath $env:TEMP).FullName
$directory = $disk + (Split-Path -NoQualifier $default)
$temporary = $disk + (Split-Path -NoQualifier $env:TEMP)
New-Item -ItemType Directory -Force -Path $directory | Out-Null
if ((Get-Item -LiteralPath $temporary).FullName -ne $directory) { throw "$temporary is not the short name of $directory" }
"TEMP=$temporary", "TMP=$temporary", "GOCACHE=$env:RUNNER_TEMP\go-build", "GOMODCACHE=$env:RUNNER_TEMP\go-mod" |
    Add-Content -LiteralPath $env:GITHUB_ENV
Write-Output "Test host: temporary files moved from $env:TEMP to $temporary"
