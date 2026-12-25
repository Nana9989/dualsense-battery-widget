@echo off
setlocal
set "EXE_PATH=%~dp0DualSenseBatteryWidget.exe"
if not exist "%EXE_PATH%" (
  echo Could not find DualSenseBatteryWidget.exe in "%~dp0"
  pause
  exit /b 1
)

reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "DualSenseBatteryWidget" /t REG_SZ /d "\"%EXE_PATH%\" --background" /f >nul
if errorlevel 1 (
  echo Failed to register Windows auto-start.
  pause
  exit /b 1
)

taskkill /F /IM DualSenseBatteryWidget.exe >nul 2>&1
timeout /t 1 /nobreak >nul
start "" "%EXE_PATH%" --background
echo DualSense Battery Widget auto-detect is now enabled on Windows startup and running in the background.
echo The widget will automatically open when your DualSense connects and close when it disconnects.
timeout /t 4 >nul
