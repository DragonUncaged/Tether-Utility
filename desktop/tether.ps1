# Starts the Tether Utility command on Windows. Run "tether.ps1 help".
#
# This script only finds the program and passes everything on to it. It uses the
# tether-utility.exe next to it, or builds that when Go is installed.
$ErrorActionPreference = 'Stop'

$exe = Join-Path $PSScriptRoot 'tether-utility.exe'
$module = Join-Path $PSScriptRoot 'go.mod'

$outdated = -not (Test-Path -LiteralPath $exe)
if (-not $outdated -and (Test-Path -LiteralPath $module)) {
    $built = (Get-Item -LiteralPath $exe).LastWriteTimeUtc
    $newer = Get-ChildItem -LiteralPath $PSScriptRoot -Recurse -File |
        Where-Object { ($_.Extension -eq '.go' -or $_.Name -eq 'go.mod') -and $_.LastWriteTimeUtc -gt $built }
    $outdated = [bool]$newer
}

if ($outdated -and (Test-Path -LiteralPath $module) -and (Get-Command go -ErrorAction SilentlyContinue)) {
    [Console]::Error.WriteLine('Building Tether Utility...')
    Push-Location -LiteralPath $PSScriptRoot
    try {
        & go build -trimpath -o $exe ./cmd/tether-utility
        $failed = $LASTEXITCODE -ne 0
    }
    finally {
        Pop-Location
    }
    if ($failed) {
        [Console]::Error.WriteLine('The build failed. If this computer has no internet now, connect it to a network that has,')
        [Console]::Error.WriteLine('run this once, and then join the phone''s hotspot again:')
        [Console]::Error.WriteLine('  powershell -ExecutionPolicy Bypass -File .\tether.ps1 help')
        exit 1
    }
}

if (-not (Test-Path -LiteralPath $exe)) {
    [Console]::Error.WriteLine('There is no tether-utility.exe next to this script, and Go is not installed to build it.')
    [Console]::Error.WriteLine('Install Go from https://go.dev/dl/ and run this again.')
    exit 1
}

# Only connect and qr read input. The others must not wait for a pipe that stays open.
$command = if ($MyInvocation.ExpectingInput -and $args.Count -gt 0) { $args[0] }
if ($command -eq 'qr') {
    # Pairing text may hold any character of a phone's name.
    $OutputEncoding = New-Object System.Text.UTF8Encoding $false
    $input | & $exe @args
    exit $LASTEXITCODE
}

$variable = $null
if ($command -eq 'connect') {
    if ($args -match '^--?qr(=|$)') {
        $name = 'TETHER_QR'
        $text = @($input) -join "`n"
    }
    else {
        $name = 'TETHER_PASSWORD'
        $text = "$($input | Select-Object -First 1)".Trim()
    }
    if ($text -and -not (Test-Path -LiteralPath "Env:$name")) {
        $variable = "Env:$name"
        Set-Item -LiteralPath $variable -Value $text
    }
}
try {
    & $exe @args
}
finally {
    if ($variable) { Remove-Item -LiteralPath $variable }
}
exit $LASTEXITCODE
