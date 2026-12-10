if (Get-Module -ListAvailable PSReadLine) {
    Import-Module PSReadLine -ErrorAction SilentlyContinue

    try { Set-PSReadLineOption -EditMode Vi -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }

    $splo = Get-Command Set-PSReadLineOption -ErrorAction SilentlyContinue
    if ($splo -and $splo.Parameters.ContainsKey('ViModeIndicator')) {
        try { Set-PSReadLineOption -ViModeIndicator Cursor -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    }

    try { Set-PSReadLineOption -BellStyle None -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    try { Set-PSReadLineOption -HistoryNoDuplicates -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    try { Set-PSReadLineOption -HistorySearchCursorMovesToEnd -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }

    $psrl = Get-Module PSReadLine
    if ($psrl -and $psrl.Version -ge [Version]'2.2.0') {
        try {
            Set-PSReadLineOption -PredictionSource HistoryAndPlugin -ErrorAction Stop
            Set-PSReadLineOption -PredictionViewStyle ListView -ErrorAction Stop
        } catch { Write-Verbose $_.Exception.Message }
    } elseif ($psrl -and $psrl.Version -ge [Version]'2.1.0') {
        try { Set-PSReadLineOption -PredictionSource History -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    }

    $script:RosePineSelectionColor = "$([char]0x1b)[38;2;246;193;119m"

    try {
        Set-PSReadLineOption -Colors @{
            Command            = '#c4a7e7'
            Parameter          = '#9ccfd8'
            String             = '#f6c177'
            Operator           = '#ebbcba'
            Variable           = '#e0def4'
            Number             = '#eb6f92'
            Type               = '#9ccfd8'
            Comment            = '#6e6a86'
            Keyword            = '#c4a7e7'
            Error              = '#eb6f92'
            ContinuationPrompt = '#6e6a86'
            Default            = '#e0def4'
        }
    } catch { Write-Verbose $_.Exception.Message }

    try { Set-PSReadLineOption -Colors @{ Selection = $script:RosePineSelectionColor } -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }

    if ($psrl -and $psrl.Version -ge [Version]'2.1.0') {
        try { Set-PSReadLineOption -Colors @{ InlinePrediction = '#908caa' } -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    }
    if ($psrl -and $psrl.Version -ge [Version]'2.2.0') {
        try {
            Set-PSReadLineOption -Colors @{
                ListPrediction         = '#ebbcba'
                ListPredictionSelected = '#f6c177'
            } -ErrorAction Stop
        } catch { Write-Verbose $_.Exception.Message }
    }

    $skh = Get-Command Set-PSReadLineKeyHandler -ErrorAction SilentlyContinue
    if ($skh -and $skh.Parameters.ContainsKey('ViMode')) {
        try {
            Set-PSReadLineKeyHandler -Key Tab       -Function MenuComplete          -ViMode Insert  -ErrorAction Stop
            Set-PSReadLineKeyHandler -Key UpArrow   -Function HistorySearchBackward  -ViMode Insert  -ErrorAction Stop
            Set-PSReadLineKeyHandler -Key UpArrow   -Function HistorySearchBackward  -ViMode Command -ErrorAction Stop
            Set-PSReadLineKeyHandler -Key DownArrow -Function HistorySearchForward   -ViMode Insert  -ErrorAction Stop
            Set-PSReadLineKeyHandler -Key DownArrow -Function HistorySearchForward   -ViMode Command -ErrorAction Stop
        } catch { Write-Verbose $_.Exception.Message }
    } else {
        try { Set-PSReadLineKeyHandler -Key Tab       -Function MenuComplete         -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
        try { Set-PSReadLineKeyHandler -Key UpArrow   -Function HistorySearchBackward -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
        try { Set-PSReadLineKeyHandler -Key DownArrow -Function HistorySearchForward  -ErrorAction Stop } catch { Write-Verbose $_.Exception.Message }
    }


}

if ($PSStyle) {
    try { $PSStyle.FileInfo.Directory = $PSStyle.Foreground.FromRgb(0xf6c177) } catch { Write-Verbose $_.Exception.Message }
}
