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
        [Console]::Error.WriteLine('The build failed. The first build needs an internet connection.')
        exit 1
    }
}

if (-not (Test-Path -LiteralPath $exe)) {
    [Console]::Error.WriteLine('There is no tether-utility.exe next to this script, and Go is not installed to build it.')
    [Console]::Error.WriteLine('Install Go from https://go.dev/dl/ and run this again.')
    exit 1
}

# Only these two read input. The others must not wait for a pipe that stays open.
if ($MyInvocation.ExpectingInput -and $args.Count -gt 0 -and $args[0] -in 'connect', 'qr') {
    # Pairing text may hold any character of a phone's name.
    $OutputEncoding = New-Object System.Text.UTF8Encoding $false
    $input | & $exe @args
}
else {
    & $exe @args
}
exit $LASTEXITCODE
