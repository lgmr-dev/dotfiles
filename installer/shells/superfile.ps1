function global:spf {
    $lastDirectory = spf.exe path-list --lastdir-file
    spf.exe @args
    if ($lastDirectory -and (Test-Path -LiteralPath $lastDirectory -PathType Leaf)) {
        $text = [IO.File]::ReadAllText($lastDirectory)
        Remove-Item -LiteralPath $lastDirectory -Force
        if ($text.Length -ge 5 -and $text.StartsWith("cd '") -and $text.EndsWith("'")) {
            $folder = $text.Substring(4, $text.Length - 5).Replace("'\''", "'")
            if (Test-Path -LiteralPath $folder -PathType Container) {
                Set-Location -LiteralPath $folder
            }
        }
    }
}
