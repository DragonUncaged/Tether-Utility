# tlu-win-setup.ps1 — Windows side of the "Whole computer" mode, as a template.
#
# The vendor's public TLU-Windows-Setup.cmd (see research/win.cmd) does the same
# things from a .cmd file: self-elevate, point the uplink's DNS at the tunnel
# address 172.19.0.2, disable the IPv6 binding, and register a SYSTEM scheduled
# task named "TLU network restore" that puts everything back after a crash.
#
# This template is PowerShell for readability. TODO(agent): 
#   - produce the real file from the Go helper (netguard_windows.go) rather
#     than shipping it;
#   - replace the adapter NAME with the uplink InterfaceIndex found with
#     Find-NetRoute -RemoteIPAddress <phone>;
#   - hash-pin sing-box and verify before running it (see win.cmd).
param(
    [Parameter(Mandatory = $true)][string]$Uplink,   # e.g. "Wi-Fi"
    [string]$TunDNS = "172.19.0.2",
    [string]$StateDir = "$env:LOCALAPPDATA\TLU"
)

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $StateDir | Out-Null

# 1. Remember what we are about to change (the restore file).
$adapter = Get-NetAdapter -Name $Uplink
$idx = $adapter.ifIndex
$old = (Get-DnsClientServerAddress -InterfaceIndex $idx -AddressFamily IPv4).ServerAddresses
$v6 = (Get-NetAdapterBinding -Name $Uplink -ComponentID ms_tcpip6).Enabled
@{
    interface   = $Uplink
    ifIndex     = $idx
    dnsServers  = @($old)
    ipv6Enabled = [bool]$v6
    tunName     = "tun"
} | ConvertTo-Json | Set-Content -Encoding UTF8 "$StateDir\network-restore.txt"

# 2. Apply: DNS -> tun, IPv6 off, flush.
Set-DnsClientServerAddress -InterfaceIndex $idx -ServerAddresses $TunDNS
Disable-NetAdapterBinding -Name $Uplink -ComponentID ms_tcpip6
Clear-DnsClientCache

# 3. Crash recovery: a SYSTEM task at startup/logon that calls the restore path.
$action = New-ScheduledTaskAction -Execute "powershell.exe" `
    -Argument "-NoProfile -ExecutionPolicy Bypass -File `"$StateDir\tlu-restore.ps1`""
$trigger1 = New-ScheduledTaskTrigger -AtStartup
$trigger2 = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -UserId "SYSTEM" -LogonType ServiceAccount -RunLevel Highest
Register-ScheduledTask -TaskName "TLU network restore" -Action $action `
    -Trigger $trigger1, $trigger2 -Principal $principal -Force | Out-Null

Write-Host "TLU: DNS -> $TunDNS on '$Uplink' (ifIndex $idx); restore task registered."
Write-Host "TODO(agent): write $StateDir\tlu-restore.ps1 (or point the task at)"
Write-Host "             'tlu-desktop restore-network' — the Go implementation."
