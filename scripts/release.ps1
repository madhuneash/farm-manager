# Builds the files to attach to a GitHub release, into dist\:
#   FarmManager-<version>-setup.exe      Windows installer, for one user, no administrator rights (needs WiX 3)
#   FarmManager-<version>-windows.zip    the same app without installing: unzip, double-click "Start Farm Manager.cmd"
#   FarmShop-<version>.apk               the customers' Android app, which asks for a shop's address
#   FarmManager-<version>.apk            Android app (Android 9 or later, 64-bit)
#   SHA256SUMS.txt                       fingerprints, so a download can be checked
# The version is versionName in android\app\build.gradle.kts, so both apps share it.
#   .\scripts\release.ps1              everything
#   .\scripts\release.ps1 -NoPhone     Windows only
param([switch] $NoPhone)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root
$version = [regex]::Match((Get-Content android\app\build.gradle.kts -Raw), 'versionName\s*=\s*"([0-9.]+)"').Groups[1].Value
if (-not $version) { throw 'versionName not found in android\app\build.gradle.kts' }
Write-Host "Farm Manager $version"

function Run([string] $what, [scriptblock] $do) {
    $ErrorActionPreference = 'Continue' # a tool's warnings on its error stream must not end the script
    & $do 2>&1 | ForEach-Object { "$_" } | Write-Host
    if ($LASTEXITCODE) { throw "$what failed" }
}

$stage = Join-Path $root 'build\package'
foreach ($d in $stage, "$root\dist") { if (Test-Path $d) { Remove-Item $d -Recurse -Force } }
New-Item -ItemType Directory -Force $stage, dist | Out-Null

# ---- the Windows program: its icon and version, no console window, and no paths of this computer inside
Run 'tests' { go test ./... }
Push-Location cmd\farm-manager
try {
    Run 'icon' { go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --icon ..\..\web\static\icon-512.png --manifest gui --file-description 'Farm Manager' --product-name 'Farm Manager' --copyright 'MIT License' --original-filename 'FarmManager.exe' --file-version $version --product-version $version }
    $env:CGO_ENABLED = '0'
    Run 'build' { go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$version" -o "$stage\FarmManager.exe" . }
} finally { Remove-Item rsrc_windows_*.syso -ErrorAction SilentlyContinue; Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue; Pop-Location }
Copy-Item LICENSE "$stage\LICENSE.txt"
Copy-Item packaging\licences\THIRD-PARTY-NOTICES.txt $stage
New-Item -ItemType Directory "$stage\recogniser\models" | Out-Null
Copy-Item recogniser\*.py, recogniser\requirements.txt, recogniser\README.md "$stage\recogniser"
Copy-Item recogniser\models\*.json "$stage\recogniser\models"

# ---- unzip and run
$zip = "$stage\zip\Farm Manager"
New-Item -ItemType Directory $zip | Out-Null
Copy-Item "$stage\FarmManager.exe", "$stage\LICENSE.txt", "$stage\THIRD-PARTY-NOTICES.txt" $zip
Copy-Item "$stage\recogniser" $zip -Recurse
Set-Content "$zip\Start Farm Manager.cmd" "@start """" ""%~dp0FarmManager.exe"" -desktop" -Encoding ascii
Set-Content "$zip\Stop Farm Manager.cmd" "@""%~dp0FarmManager.exe"" -stop" -Encoding ascii
Run 'zip' { & "$env:SystemRoot\System32\tar.exe" -a -c -f "dist\FarmManager-$version-windows.zip" -C "$stage\zip" 'Farm Manager' }

# ---- the installer
$onPath = Get-Command candle.exe -ErrorAction SilentlyContinue
$wix = @($(if ($onPath) { Split-Path $onPath.Source }), "$env:LOCALAPPDATA\Programs\wix314", "${env:ProgramFiles(x86)}\WiX Toolset v3.14\bin") |
    Where-Object { $_ -and (Test-Path "$_\candle.exe") } | Select-Object -First 1
if ($wix) {
    Run 'pictures' { uv run --no-project --with pillow python packaging\pictures.py web\static\icon-512.png LICENSE $stage }
    $v = "-dVersion=$version", "-dStage=$stage"
    Run 'heat' { & "$wix\heat.exe" dir "$stage\recogniser" -nologo -cg RecogniserFiles -dr INSTALLDIR -ag -sreg -scom -var var.RecogniserSrc -out "$stage\recogniser.wxs" }
    Run 'candle' { & "$wix\candle.exe" -nologo @v "-dRecogniserSrc=$stage\recogniser" -out "$stage\" packaging\app.wxs "$stage\recogniser.wxs" }
    # ICE38, 64 and 91 are about files in a user's own folder, which is where a per-user install belongs.
    Run 'light' { & "$wix\light.exe" -nologo -sice:ICE38 -sice:ICE64 -sice:ICE91 -spdb -out "$stage\FarmManager.msi" "$stage\app.wixobj" "$stage\recogniser.wixobj" }
    Run 'candle' { & "$wix\candle.exe" -nologo -ext WixBalExtension @v -out "$stage\" packaging\setup.wxs }
    Run 'light' { & "$wix\light.exe" -nologo -ext WixBalExtension -spdb -out "dist\FarmManager-$version-setup.exe" "$stage\setup.wixobj" }
} else {
    Write-Host 'WiX 3 was not found, so no installer was made (the zip works without one). See docs/RELEASING.md.' -ForegroundColor Yellow
}

# ---- the phone app, only with a release key: one signed with a test key could never be updated from another computer
if (-not $NoPhone) {
    if (-not (Test-Path "$env:USERPROFILE\.farm-manager-signing\release.p12")) { throw 'No release key: see docs/RELEASING.md, or use -NoPhone.' }
    if (-not $env:JAVA_HOME) { $env:JAVA_HOME = "$env:ProgramFiles\Android\Android Studio\jbr" }
    Push-Location android
    try { Run 'phone build' { .\gradlew.bat --console=plain -q :app:testDebugUnitTest :shop:testDebugUnitTest :app:assembleRelease :shop:assembleRelease }; .\gradlew.bat --stop | Out-Null } finally { Pop-Location }
    Copy-Item android\app\build\outputs\apk\release\app-release.apk "dist\FarmManager-$version.apk"
    Copy-Item android\shop\build\outputs\apk\release\shop-release.apk "dist\FarmShop-$version.apk" # asks for the shop's address
}

# Plain line feeds, or sha256sum on Mac and Linux can't read it
$sums = Get-ChildItem dist -File | ForEach-Object { "{0}  {1}`n" -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name }
Set-Content "$stage\SHA256SUMS.txt" (-join $sums) -NoNewline -Encoding ascii
Move-Item "$stage\SHA256SUMS.txt" dist
Write-Host "`nReady in dist\:" -ForegroundColor Green
Get-ChildItem dist | ForEach-Object { Write-Host ('  {0,-40} {1,8:n1} MB' -f $_.Name, ($_.Length / 1MB)) }
