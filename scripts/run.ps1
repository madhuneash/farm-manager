# Runs Farm Manager on this computer: the web app at http://127.0.0.1:8080 and the phone link on
# port 8445 (home network and Tailscale addresses only). Settings come from data\settings.env, one
# NAME=value per line (see docs/PHONE-APP.md); data\ is never published. Keys go in .env in this folder
# (see .env.example), which git ignores; the server reads it itself.
#   .\scripts\run.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root
$settings = Join-Path $root 'data\settings.env'
if (Test-Path $settings) {
    foreach ($line in Get-Content $settings) {
        if ($line -match '^\s*([A-Z_][A-Z0-9_]*)\s*=\s*(.*?)\s*$') {
            [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], 'Process')
        }
    }
}
if (-not $env:FARM_DB) { $env:FARM_DB = 'data\farm.db' }
# The web app answers only this computer; phones use the phone link (port 8445), which has its own guards.
if (-not $env:FARM_ADDR) { $env:FARM_ADDR = '127.0.0.1:8080' }
$exe = Join-Path $root 'farm-manager.exe'
if (-not (Test-Path $exe)) { throw "farm-manager.exe not found: build it with  go build -o farm-manager.exe ./cmd/farm-manager" }
$log = Join-Path $root 'data\server.log'
# Under 'Stop', Windows PowerShell ends the server at the first warning it writes to its error stream.
$ErrorActionPreference = 'Continue'
& $exe -addr $env:FARM_ADDR -db $env:FARM_DB *>> $log
