# Starts Farm Manager by itself each time you log in to Windows, with no window, so the phone app
# syncs whenever it can reach this computer: at home over Wi-Fi, and anywhere over Tailscale.
#   .\scripts\autostart.ps1           set it up (again) and start it now
#   .\scripts\autostart.ps1 -Remove   stop it and take it off
# The protections are unchanged (docs/PHONE-APP.md): TLS with the pinned certificate, a secret token
# per paired phone, and only home network and Tailscale addresses answered.
param([switch] $Remove)
$ErrorActionPreference = 'Stop'
$name = 'Farm Manager - server and phone link'
$root = Split-Path $PSScriptRoot -Parent

function Stop-FarmManager {
    Get-CimInstance Win32_Process -Filter "Name='farm-manager.exe'" |
        Where-Object { $_.ExecutablePath -eq (Join-Path $root 'farm-manager.exe') } |
        ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
}

if ($Remove) {
    if (Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue) {
        Unregister-ScheduledTask -TaskName $name -Confirm:$false
    }
    Stop-FarmManager
    Write-Host 'Farm Manager will no longer start at login, and is stopped.'
    return
}

$action = New-ScheduledTaskAction -Execute 'powershell.exe' -WorkingDirectory $root `
    -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$root\scripts\run.ps1`""
$trigger = New-ScheduledTaskTrigger -AtLogOn -User "$env:USERDOMAIN\$env:USERNAME"
# Runs as you, only while you are logged in, with no time limit; tried again if it stops by itself.
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries `
    -DontStopIfGoingOnBatteries -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew
$principal = New-ScheduledTaskPrincipal -UserId "$env:USERDOMAIN\$env:USERNAME" -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskName $name -Action $action -Trigger $trigger -Settings $settings -Principal $principal `
    -Description 'Farm Manager web app and phone link, so the phone app syncs by itself. See docs/PHONE-APP.md.' -Force | Out-Null

Stop-FarmManager # a copy started by hand would hold the ports
Start-ScheduledTask -TaskName $name
Write-Host "Set up: Farm Manager starts at every login. Started now. To take it off: .\scripts\autostart.ps1 -Remove"
