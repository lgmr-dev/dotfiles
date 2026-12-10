BeforeAll {
    $script:RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..' '..')).Path
    $env:TMUX_ROSEPINE_SOURCE_ONLY = '1'
    . (Join-Path $script:RepoRoot 'tmux/rose-pine.ps1')

    $script:CapLeft = [char]::ConvertFromUtf32(0xE0B6)
    $script:CapRight = [char]::ConvertFromUtf32(0xE0B4)
}

AfterAll {
    Remove-Item Env:\TMUX_ROSEPINE_SOURCE_ONLY -ErrorAction SilentlyContinue
}

Describe 'rose-pine renderer' {
    $variants = @(
        @{ Variant = 'main'; Gold = '#f6c177'; Foam = '#9ccfd8'; Muted = '#6e6a86'; Rose = '#ebbcba'; Subtle = '#908caa'; Love = '#eb6f92' }
        @{ Variant = 'moon'; Gold = '#f6c177'; Foam = '#9ccfd8'; Muted = '#6e6a86'; Rose = '#ea9a97'; Subtle = '#908caa'; Love = '#eb6f92' }
        @{ Variant = 'dawn'; Gold = '#ea9d34'; Foam = '#56949f'; Muted = '#9893a5'; Rose = '#d7827e'; Subtle = '#797593'; Love = '#b4637a' }
    )

    It "paints the <Variant> palette on the flat pill bar" -ForEach $variants {
        $cmds = Get-TmuxRosePineCommand -Variant $Variant
        $opt = @{}
        foreach ($c in $cmds) { $opt[$c.Argv[2]] = $c.Argv[3] }

        $opt['status-style'] | Should -Be "fg=$Subtle,bg=default"
        $opt['window-status-current-format'] | Should -Match ([regex]::Escape("bg=$Gold"))
        $opt['window-status-current-format'] | Should -Match ([regex]::Escape($script:CapLeft))
        $opt['window-status-current-format'] | Should -Match ([regex]::Escape($script:CapRight))
        $opt['window-status-current-format'] | Should -Match ([regex]::Escape("bg=default"))
        $opt['window-status-format'] | Should -Match ([regex]::Escape("bg=$Muted"))
        $opt['window-status-format'] | Should -Match ([regex]::Escape("bg=default"))
        $opt['window-status-current-format'] | Should -Match ([regex]::Escape('#{?window_zoomed_flag,'))
        $opt['window-status-format'] | Should -Not -Match ([regex]::Escape('window_zoomed_flag'))
        $opt['window-status-separator'] | Should -Be ' '
        $opt['status-left'] | Should -Match ([regex]::Escape("#{?client_prefix,$Love,$Foam}"))
        $opt['status-left'] | Should -Match ([regex]::Escape("bg=default"))
        $opt['status-left'] | Should -Match '#S'
        $opt['status-left'] | Should -Not -Match '#W'
        $opt['status-right'] | Should -Match ([regex]::Escape('#{b:pane_current_path}'))
        $opt['status-right'] | Should -Match ([regex]::Escape($Rose))
        $opt['status-right'] | Should -Match ([regex]::Escape("bg=default"))
        $opt['status-right'] | Should -Match ' $'
        $opt['status-right'] | Should -Not -Match ([regex]::Escape('#{user}'))
        $opt['status-right'] | Should -Not -Match ([regex]::Escape('#{host_short}'))
        $opt['status-right'] | Should -Not -Match '%a %d %b %H:%M'
        ($cmds | Where-Object { $_.Argv[2] -eq 'status-position' }).Argv[3] | Should -Be 'top'
    }

    It "emits a startup-safe generated config for <Variant>" -ForEach $variants {
        $lines = Get-TmuxRosePineConfigLine -Variant $Variant
        $joined = $lines -join "`n"

        $joined | Should -Not -Match ([regex]::Escape('#{user}'))
        $joined | Should -Not -Match ([regex]::Escape('#{host_short}'))
        $joined | Should -Not -Match '%a %d %b %H:%M'
        $joined | Should -Not -Match ([regex]::Escape('#{p2:}'))
        $joined | Should -Not -Match '#\('
        $joined | Should -Not -Match '(?m)^run'
        $joined | Should -Not -Match '(?m)^set-hook'
    }

    It "keeps the active generated <Variant> config committed and fresh" -ForEach $variants {
        $expected = (Get-TmuxRosePineConfigLine -Variant $Variant) -join "`n"
        $expected = "$expected`n"
        $actualPath = Join-Path $script:RepoRoot "tmux/rose-pine.$Variant.conf"
        (Test-Path -LiteralPath $actualPath) | Should -BeTrue
        (Get-Content -Raw -LiteralPath $actualPath) | Should -Be $expected
    }

    It "defaults to the main palette for an unknown variant" {
        $cmds = Get-TmuxRosePineCommand -Variant 'bogus'
        $opt = @{}
        foreach ($c in $cmds) { $opt[$c.Argv[2]] = $c.Argv[3] }
        $opt['status-style'] | Should -Be 'fg=#908caa,bg=default'
    }
}
