@echo off
setlocal
reg delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "DualSenseBatteryWidget" /f >nul 2>&1
taskkill /IM DualSenseBatteryWidget.exe /F >nul 2>&1
echo DualSense Battery Widget auto-start has been disabled and any running background watcher was stopped.
timeout /t 3 >nul
