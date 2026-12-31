# Stand-ins for the Windows networking cmdlets that winguard.go uses, for the
# tests. PowerShell prefers functions to cmdlets and programs of the same name.
# The adapters are in the JSON file that FAKE_ADAPTERS names. As with the real
# cmdlets, -Name takes a pattern.

function Read-Fake {
    # Windows PowerShell 5.1 passes on an array from ConvertFrom-Json in one piece.
    $all = Get-Content -Raw -Encoding UTF8 -LiteralPath $env:FAKE_ADAPTERS | ConvertFrom-Json
    foreach ($a in $all) { $a }
}

function Edit-Fake([scriptblock]$Match, [scriptblock]$Change) {
    $all = @(Read-Fake)
    $hit = @($all | Where-Object $Match)
    if (-not $hit) { throw 'the stand-in found no such adapter' }
    if ($env:FAKE_STUCK) { return }
    $hit | ForEach-Object $Change
    [IO.File]::WriteAllText($env:FAKE_ADAPTERS, (ConvertTo-Json -InputObject $all))
}

function Get-NetAdapter {
    param([switch]$IncludeHidden)
    if (-not $IncludeHidden) { throw 'a disconnected adapter may be hidden' }
    Read-Fake | ForEach-Object {
        [pscustomobject]@{ Name = $_.Name; InterfaceGuid = $_.GUID; ifIndex = $_.Index }
    }
}

function Get-ItemProperty {
    param([Parameter(Mandatory)][string]$Path)
    $folder = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\'
    if (-not $Path.StartsWith($folder)) { throw "unexpected registry path $Path" }
    $guid = $Path.Substring($folder.Length)
    Read-Fake | Where-Object { $_.GUID -eq $guid } | ForEach-Object { [pscustomobject]@{ NameServer = $_.DNS } }
}

function Get-NetAdapterBinding {
    param([Parameter(Mandatory)][string]$Name, [Parameter(Mandatory)][ValidateSet('ms_tcpip6')][string]$ComponentID)
    Read-Fake | Where-Object { $_.Name -like $Name } | ForEach-Object {
        [pscustomobject]@{ Name = $_.Name; ComponentID = $ComponentID; Enabled = $_.IPv6 }
    }
}

function Enable-NetAdapterBinding {
    param([Parameter(Mandatory)][string]$Name, [Parameter(Mandatory)][ValidateSet('ms_tcpip6')][string]$ComponentID)
    Edit-Fake { $_.Name -like $Name } { $_.IPv6 = $true }
}

function Disable-NetAdapterBinding {
    param([Parameter(Mandatory)][string]$Name, [Parameter(Mandatory)][ValidateSet('ms_tcpip6')][string]$ComponentID)
    Edit-Fake { $_.Name -like $Name } { $_.IPv6 = $false }
}

function Set-DnsClientServerAddress {
    param([Parameter(Mandatory)][int]$InterfaceIndex, [Parameter(Mandatory)][ipaddress[]]$ServerAddresses)
    Edit-Fake { $_.Index -eq $InterfaceIndex } { $_.DNS = $ServerAddresses -join ',' }
}

function Clear-DnsClientCache { }

function netsh {
    if ("$args" -notmatch '^interface ipv4 set dnsservers name=(\d+) source=dhcp$') { throw "unexpected: netsh $args" }
    $index = [int]$Matches[1]
    Edit-Fake { $_.Index -eq $index } { $_.DNS = '' }
    $global:LASTEXITCODE = 0
}
