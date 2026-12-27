[CmdletBinding()]
param([string]$Version = '')
$ErrorActionPreference = 'Stop'
if (-not $Version) {
    $Version = 'v' + (Get-Content -LiteralPath (Join-Path $PSScriptRoot '..\skill\lchuang-image-api\VERSION') -Raw).Trim()
}
if ($Version -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$') { throw 'Invalid release version.' }
$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($cpu) { 'AMD64' { 'amd64' }; 'ARM64' { 'arm64' }; default { throw 'Only x64 and ARM64 Windows are supported.' } }
$name = "lchuang-image-api-$Version-windows-$arch.zip"
$base = "https://github.com/naisiliang/lchuang-image-api/releases/download/$Version"
$work = Join-Path ([IO.Path]::GetTempPath()) ('lchuang-download-' + [Guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($work) | Out-Null
try {
    Write-Host "Release: $base/$name"
    Write-Host 'Downloads only the public release package and checksum. No API credentials are sent.'
    $zip = Join-Path $work $name
    $sum = Join-Path $work ($name + '.sha256')
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$name.sha256" -OutFile $sum -TimeoutSec 60
    $line = (Get-Content -LiteralPath $sum -Raw).Trim()
    if ($line -notmatch ('^([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($name) + '$')) { throw 'Invalid checksum manifest.' }
    $expected = $Matches[1]
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $zip -TimeoutSec 300
    $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    if ($actual -ine $expected) { throw 'SHA256 mismatch. Installer will not run.' }
    Write-Host "SHA256: $actual (matched published manifest)"
    $stage = Join-Path $work 'package'
    Expand-Archive -LiteralPath $zip -DestinationPath $stage
    if ((Read-Host 'Run verified release installer? Type YES') -cne 'YES') { throw 'Installation cancelled.' }
    & (Join-Path $stage 'install.ps1')
} finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
