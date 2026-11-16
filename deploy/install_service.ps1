<#
  Generic interactive-session installer for windows-mcp-gfn.
  No credentials are embedded. Run as Administrator on the TARGET machine.
#>
param(
    [Parameter(Mandatory=$true)][string]$ExePath,
    [Parameter(Mandatory=$true)][string]$WindowsUser,
    [Parameter(Mandatory=$true)][string]$Token,
    [int]$Port = 8090,
    [string]$BindHost = '0.0.0.0',
    [string]$TaskName = 'WindowsMCP-GFN',
    [string]$LogDir = 'C:\ProgramData\WindowsMCP',
    [string]$AllowSubnet = '192.168.0.0/24'
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path $ExePath)) { throw "ExePath not found: $ExePath" }

$workDir = Split-Path -Parent $ExePath
New-Item -ItemType Directory -Force -Path $LogDir | Out-Null
$logFile = Join-Path $LogDir 'server.log'
$argLine = ('-transport http -host {0} -port {1} -token {2} -log-file "{3}"' `
            -f $BindHost, $Port, $Token, $logFile)

$action    = New-ScheduledTaskAction -Execute $ExePath -Argument $argLine -WorkingDirectory $workDir
$principal = New-ScheduledTaskPrincipal -UserId $WindowsUser -LogonType Interactive -RunLevel Highest
$trigger   = New-ScheduledTaskTrigger -AtLogOn -User $WindowsUser
$settings  = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries `
             -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
$task      = New-ScheduledTask -Action $action -Principal $principal -Trigger $trigger -Settings $settings

Register-ScheduledTask -TaskName $TaskName -InputObject $task -Force | Out-Null
Start-ScheduledTask -TaskName $TaskName

$ruleName = 'WindowsMCP-GFN-' + $Port
if (-not (Get-NetFirewallRule -Name $ruleName -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name $ruleName -DisplayName ('Windows MCP Go GFN (' + $Port + ')') `
        -Direction Inbound -Protocol TCP -LocalPort $Port -Action Allow -Profile Any `
        -RemoteAddress @($AllowSubnet, '100.64.0.0/10') | Out-Null
}

Write-Host ('Installed and started task: ' + $TaskName)
Write-Host ('Endpoint: http://<target-ip>:' + $Port + '/mcp')
Write-Host 'NOTE: check Windows Defender for auto-generated Inbound BLOCK rules for this exe.'
