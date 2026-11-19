# Windows: installs the bridge for the current user and starts it at logon (no admin rights needed).
# Run from the folder holding printbridge-windows-<arch>.exe:
#   powershell -ExecutionPolicy Bypass -File install-windows.ps1
$ErrorActionPreference = "Stop"
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$src = Join-Path $PSScriptRoot "printbridge-windows-$arch.exe"
$dir = Join-Path $env:LOCALAPPDATA "ZenShopPrintBridge"
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $dir "printbridge.exe"
Copy-Item $src $exe -Force
$action = New-ScheduledTaskAction -Execute $exe
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit 0 -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName "ZenShop Print Bridge" -Action $action -Trigger $trigger -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName "ZenShop Print Bridge"
Write-Host "Installed to $exe and started. Open http://127.0.0.1:9180 to check it."
