if (-not "$env:FZF_DEFAULT_OPTS".Contains($script:RosePineFzfColors)) {
    $env:FZF_DEFAULT_OPTS = ($script:RosePineFzfColors + ' ' + $env:FZF_DEFAULT_OPTS).TrimEnd()
}

if ((Test-Path -LiteralPath $script:DotfilesPSFzfPath -PathType Leaf) -and (Get-Command fzf -ErrorAction SilentlyContinue)) {
    try {
        Import-Module PSReadLine -Global -ErrorAction Stop
        Import-Module $script:DotfilesPSFzfPath -Global -ErrorAction Stop
        Set-PsFzfOption -PSReadlineChordProvider 'Ctrl+t' `
            -PSReadlineChordReverseHistory 'Ctrl+r' `
            -PSReadlineChordSetLocation 'Alt+c' -ErrorAction Stop
    } catch { Write-Verbose $_.Exception.Message }
}

