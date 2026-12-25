param(
    [switch]$GameBarOnly
)

$ErrorActionPreference = "Stop"

# Auto-elevate to Administrator (required for TrustedPeople cert + CheckNetIsolation).
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    $argsList = "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`""
    if ($GameBarOnly) { $argsList += " -GameBarOnly" }
    Start-Process powershell.exe -Verb RunAs -ArgumentList $argsList
    exit 0
}

$root = Split-Path -Parent $PSCommandPath
$pkgDir = Join-Path $root "GameBarPackage"
$cerPath = Get-ChildItem -Path $pkgDir -Filter "*.cer" | Select-Object -First 1
$msixPath = Get-ChildItem -Path $pkgDir -Include "*.msix", "*.appx", "*.msixbundle", "*.appxbundle" -Recurse |
    Where-Object { $_.FullName -notmatch "\\Dependencies\\" } |
    Select-Object -First 1

if (-not $cerPath -or -not $msixPath) {
    Write-Host "ERROR: Could not find the Game Bar package (.msix) or certificate (.cer) in $pkgDir" -ForegroundColor Red
    Read-Host "Press Enter to close"
    exit 1
}

Write-Host "=== Installing DualSense Battery Xbox Game Bar Widget ===" -ForegroundColor Cyan

# 1. Trust the self-signed package certificate.
Write-Host "[1/5] Trusting signing certificate ($($cerPath.Name))..."
Import-Certificate -FilePath $cerPath.FullName -CertStoreLocation "Cert:\LocalMachine\TrustedPeople" | Out-Null

# 2. Install bundled framework dependencies (if present).
$depsDir = Join-Path $pkgDir "Dependencies\x64"
if (Test-Path $depsDir) {
    $deps = Get-ChildItem -Path $depsDir -Include "*.appx", "*.msix" -Recurse
    foreach ($dep in $deps) {
        Write-Host "[2/5] Installing dependency: $($dep.Name)..."
        try {
            Add-AppxPackage -Path $dep.FullName -ErrorAction SilentlyContinue
        } catch {}
    }
}

# 3. Install the Xbox Game Bar Widget MSIX package.
Write-Host "[3/5] Installing Xbox Game Bar widget ($($msixPath.Name))..."
Add-AppxPackage -Path $msixPath.FullName -ForceApplicationShutdown

# 4. Grant localhost loopback access so the UWP Game Bar widget can read 127.0.0.1:47391/status.
Write-Host "[4/5] Enabling loopback telemetry bridge..."
$pkg = Get-AppxPackage -Name "Nana9989.DualSenseBatteryGameBar" | Select-Object -First 1
if ($pkg) {
    & CheckNetIsolation.exe LoopbackExempt -a "-n=$($pkg.PackageFamilyName)" | Out-Null
    Write-Host "      PackageFamilyName: $($pkg.PackageFamilyName)" -ForegroundColor DarkGray
}

# 5. Restart Xbox Game Bar so it discovers the newly registered widget immediately.
Write-Host "[5/5] Refreshing Xbox Game Bar catalog & starting DualSense helper..."
Get-Process -Name "GameBar", "GameBarFTServer" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

$exePath = Join-Path $root "DualSenseBatteryWidget.exe"
if (Test-Path $exePath) {
    $runFlags = if ($GameBarOnly) { "--background --headless" } else { "--background" }
    reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "DualSenseBatteryWidget" /t REG_SZ /d "`"$exePath`" $runFlags" /f | Out-Null
    Get-Process -Name "DualSenseBatteryWidget" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Process -FilePath $exePath -ArgumentList $runFlags
}

Write-Host ""
Write-Host "Installed! Press Win+G to open Xbox Game Bar -> Widget Menu -> DualSense Battery, then click the Pin icon to keep it visible over games!" -ForegroundColor Green
Write-Host ""
Read-Host "Press Enter to close"
