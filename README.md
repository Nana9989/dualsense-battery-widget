# DualSense Battery Desktop Widget (Windows 10 / 11)

A lightweight, zero-dependency native Windows desktop widget that displays live battery percentage, charging status, connection mode (**Bluetooth** or **USB-C**), and hardware board revision (**BDM-010** through **BDM-060**) for your PlayStation 5 DualSense controller.

## Highlights

- **Single standalone executable (`DualSenseBatteryWidget.exe`, ~2.3 MB)** — no Python, no .NET runtime, no external DLLs.
- **Full BDM-010 DualSense support over both Bluetooth & USB-C**:
  - Automatically requests Feature Report `0x05` on Bluetooth to switch the controller from short report `0x01` to extended report `0x31` (78 bytes with CRC-32 verification).
  - Reads Feature Report `0x20` to detect and display your controller board revision (`BDM-010`).
  - Opens HID handles with `FILE_SHARE_READ | FILE_SHARE_WRITE` and flushes stale queued reports before each poll, so it coexists cleanly with Steam, DS4Windows, and games without locking the controller.
- **Sleek PS5-inspired desktop widget**:
  - Borderless, translucent rounded dark-glass card with dynamic DualSense lightbar glow and segmented battery bar.
  - **Standard Card** & **Compact Pill** modes (double-click the widget to toggle).
  - **Drag anywhere** on the desktop — remembers position, opacity, compact mode, and always-on-top state in `%APPDATA%\DualSenseBatteryWidget\config.json`.
  - **Per-Monitor DPI aware** for crisp text and vector graphics on 100%–200% displays.
- **Automatic Connect & Disconnect Detection (ON by default)**:
  - Subscribes to native Windows HID Plug-and-Play (`WM_DEVICECHANGE`) events for instant detection when your DualSense connects via Bluetooth or USB-C.
  - **Automatically appears** on your desktop (without stealing game focus) when your DualSense connects, and **automatically closes/hides** from your desktop when your DualSense disconnects (debounced so switching USB-C ↔ Bluetooth doesn't flicker).
  - Includes an optional **Fully Exit Process on Disconnect** toggle (`--exit-on-disconnect`) if you want the process itself to terminate on disconnect.
- **System Tray companion & alerts**:
  - Dynamic color-coded tray icon with live hover tooltip (percentage, wattage, rate, and ETA).
  - Right-click context menu on either the widget or tray icon (Show/Hide, Compact Mode, Always on Top, Opacity, Auto-Show/Close, Exit on Disconnect, Start with Windows, Low Battery Alerts, Reset Position, Refresh Now, Exit).
  - Native Windows tray balloon alert when battery drops to `<= 15%`.

## Xbox Game Bar (`Win+G`) Overlay Widget & PS Button Shortcut

Want to see your DualSense BDM-010 battery percentage, wattage, charge rate, and time-to-full **pinned directly on top of fullscreen games** — and open Game Bar with the **PS button** instead of Steam?

1. Download **`DualSenseGameBarWidget-Windows.zip`** from the latest GitHub Release and extract it anywhere on your PC.
2. Double-click **`Install-GameBar-Widget.bat`** (approves UAC once to trust the sideload certificate, install the `.msix` Game Bar widget, enable the localhost telemetry bridge, and register `DualSenseBatteryWidget.exe`).
3. Press **`Win+G`** to open Xbox Game Bar → open **Widget Menu** → select **DualSense Battery** → click the **Pin** icon!
4. **PS Button → Xbox Game Bar (Anti-Cheat Safe)**:
   - Enabled by default (toggleable anytime from the tray menu: **PS Button Opens Xbox Game Bar**, plus **Open Xbox Game Bar Now (Test)** to verify with one click).
   - Uses passive read-only HID (USB `0x01`, Bluetooth `0x31`, and Bluetooth short `0x01`) + Windows' official UWP AppUserModelID launcher (`explorer.exe shell:AppsFolder\Microsoft.XboxGamingOverlay_8wekyb3d8bbwe!App`, with `ms-gamebar:` fallback) — **zero `SendInput` keystroke injection, zero DLL/process hooks, zero kernel drivers** (no ViGEmBus/HidHide).
   - Fires only on a clean short tap (< 800 ms, no button chords), so holding PS to power off Bluetooth won't trigger it.
   - To stop Steam from also opening on PS button press, open **Steam → Settings → Controller** and turn **OFF** *"Guide Button Focuses Steam"*.
   - Prefer **Game Bar only** (without the separate desktop card)? Run `Install-GameBar-Widget.ps1 -GameBarOnly` (or launch `DualSenseBatteryWidget.exe --background --headless`).
   - To uninstall the Game Bar widget anytime, double-click **`Uninstall-GameBar-Widget.bat`**.

## Running Desktop Widget Only (No Installer Required)

1. Copy the `dist/` folder (or `DualSenseBatteryWidget.exe` + `Enable-AutoDetect-On-Startup.bat`) anywhere on your Windows PC.
2. **Recommended (Auto-Run at Windows Logon)**: Double-click **`Enable-AutoDetect-On-Startup.bat`** once. It registers `DualSenseBatteryWidget.exe --background` for Windows startup and starts it silently in the background. From then on, the widget opens automatically whenever your DualSense connects and closes automatically when it disconnects.
   - Or simply double-click `DualSenseBatteryWidget.exe` directly and enable **"Start with Windows (Auto-Detect)"** from the tray icon's right-click menu.
3. To undo startup registration anytime, run **`Disable-AutoDetect-On-Startup.bat`** or uncheck **"Start with Windows (Auto-Detect)"** in the tray menu.

### Optional CLI flags

```powershell
# Start silently in background auto-detect mode (used by Windows startup)
.\DualSenseBatteryWidget.exe --background

# Run only the tray + Xbox Game Bar telemetry bridge (no separate desktop card)
.\DualSenseBatteryWidget.exe --background --headless

# Terminate the process completely when the controller disconnects
.\DualSenseBatteryWidget.exe --exit-on-disconnect

# Preview the widget without a controller connected
.\DualSenseBatteryWidget.exe --demo --demo-level 65 --demo-charging
```

## Building from Source

Requires Go 1.24+ (zero external modules):

```bash
# Run unit tests
go test ./...

# Cross-compile standalone Windows x64 GUI executable from Linux/macOS/Windows
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w -H=windowsgui" -o dist/DualSenseBatteryWidget.exe ./cmd/widget
```

## Notes on DualSense Battery & Charging Telemetry

- **Battery Granularity**: Per Sony's official DualSense HID specification (`hid-playstation.c`), the controller hardware reports battery level in a 4-bit field (`0..10`, representing 10% buckets from 0–9% up to 100%) plus a 4-bit charging state nibble (`Discharging`, `Charging`, `Full`, or fault states). Following Sony's Linux driver convention, active buckets map to `min(level * 10 + 5, 100)` (`5%, 15%, ..., 95%, 100%`), and `Full` reports `100%`.
- **Charging Rate (`%/h`), Wattage (`W`), and Time to Full**: The DualSense HID protocol does not expose raw voltage or current sensors directly. Instead, the widget models your BDM-010's stock **LIP1708 (`1560 mAh / 3.65V = 5.7 Wh`)** battery (or `1050 mAh` for DualSense Edge, customizable via `battery_capacity_mah` in `%APPDATA%\DualSenseBatteryWidget\config.json`):
  1. Immediately upon plugging in USB-C, it displays a **baseline estimate** (`Charging - Est.`, prefixed with `~`) using a two-stage Li-ion CC/CV taper curve above 80%.
  2. If your USB port charges slower than baseline, the estimate smoothly adapts as dwell time increases.
  3. Once actual upward 10% level transitions are observed during the session, it switches to **live measured rate & wattage** (`Charging - Live`) calculated directly from observed transition timing.
