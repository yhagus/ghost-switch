& {
    $ErrorActionPreference = 'Stop'
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    switch ($cpu) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "Unsupported architecture $cpu" }
    }
    $base = $env:GHOST_SWITCH_RELEASE_URL
    if (!$base) { $base = 'https://github.com/yhagus/ghost-switch/releases/download/@VERSION@' }
    $asset = "ghost-switch-windows-$arch.exe"
    $bin = Join-Path $env:USERPROFILE '.local\bin'
    $target = Join-Path $bin 'ghost-switch.exe'
    $stage = Join-Path $bin ([Guid]::NewGuid().ToString())
    [IO.Directory]::CreateDirectory($stage) | Out-Null
    try {
        foreach ($file in 'checksums.txt', $asset) {
            curl.exe -qfsSL -o (Join-Path $stage $file) "$base/$file"
            if ($LASTEXITCODE) { throw "Download failed for $file" }
        }
        $source = Join-Path $stage $asset
        $sha = [Security.Cryptography.SHA256]::Create()
        try {
            $hash = [BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($source))).Replace('-', '')
        } finally {
            $sha.Dispose()
        }
        $manifest = Get-Content -LiteralPath (Join-Path $stage 'checksums.txt')
        if ($manifest -notcontains "$hash  $asset") { throw "Checksum mismatch for $asset" }
        if ([IO.File]::Exists($target)) {
            [IO.File]::Replace($source, $target, (Join-Path $stage 'previous.exe'))
        } else {
            [IO.File]::Move($source, $target)
        }
        Write-Host "Installed $target"
        $shortcut = Join-Path $bin 'gsw.cmd'
        $launcher = '@"%~dp0ghost-switch.exe" %*'
        if (Test-Path -LiteralPath (Join-Path $bin 'gsw.exe')) {
            Write-Warning 'Skipped shortcut because gsw.exe already exists'
        } elseif (!(Test-Path -LiteralPath $shortcut)) {
            $wrapper = Join-Path $stage 'gsw.cmd'
            [IO.File]::WriteAllText($wrapper, $launcher, [Text.Encoding]::ASCII)
            [IO.File]::Move($wrapper, $shortcut)
            Write-Host "Shortcut: $shortcut"
        } elseif ([IO.File]::ReadAllText($shortcut) -ne $launcher) {
            Write-Warning "Skipped shortcut because $shortcut already exists"
        }
    } finally {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
