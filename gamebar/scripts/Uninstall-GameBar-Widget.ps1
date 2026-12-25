$ErrorActionPreference = "SilentlyContinue"

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Start-Process powershell.exe -Verb RunAs -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`""
    exit 0
}

Write-Host "=== Uninstalling DualSense Battery Xbox Game Bar Widget ===" -ForegroundColor Yellow

$pkg = Get-AppxPackage -Name "Nana9989.DualSenseBatteryGameBar" | Select-Object -First 1
if ($pkg) {
    & CheckNetIsolation.exe LoopbackExempt -d "-n=$($pkg.PackageFamilyName)" | Out-Null
    Remove-AppxPackage -Package $pkg.PackageFullName
    Write-Host "Removed Xbox Game Bar package." -ForegroundColor Green
} else {
    Write-Host "Xbox Game Bar package is not installed."
}

Get-Process -Name "GameBar", "GameBarFTServer" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Read-Host "Press Enter to close"
