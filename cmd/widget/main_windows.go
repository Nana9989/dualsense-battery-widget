//go:build windows

package main

import (
	"flag"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"dualsense-battery-widget/internal/config"
	"dualsense-battery-widget/internal/dualsense"
	"dualsense-battery-widget/internal/telemetry"
	"dualsense-battery-widget/internal/ui"
)

const (
	appVersion        = "v1.2.1"
	windowClassName   = "DualSenseBatteryWidgetClass"
	windowTitle       = "DualSense Battery Widget"
	pollInterval      = 2500 * time.Millisecond
	lowBatteryThresh  = 15
	lowBatteryResetAt = 25

	// Consecutive disconnected polls required before hiding/closing the widget
	// so switching smoothly between USB-C and Bluetooth does not flicker.
	disconnectConfirmPolls = 2
)

type widgetApp struct {
	hwnd             uintptr
	devNotify        uintptr
	dpiScale         float64
	cfg              config.Settings
	visible          bool
	trayAdded        bool
	trayIcon         uintptr
	lowAlertSent     bool
	initialPollDone  bool
	everConnected    bool
	prevConnected    bool
	lastWinW         int
	lastWinH         int
	telemetrySrv     *telemetry.Server

	// Drag tracking state (UI thread only).
	dragging    bool
	dragStartPt point
	dragStartRC rect

	// Thread-safe controller state shared with background HID poller.
	mu      sync.Mutex
	state   dualsense.ControllerState
	refresh chan struct{}
	stopCh  chan struct{}

	// CLI flags.
	backgroundMode   bool
	headlessMode     bool
	demoMode         bool
	demoLevel        int
	demoCharging     bool
	exitOnDisconnect bool
}

var app *widgetApp

func main() {
	runtime.LockOSThread()

	backgroundMode := flag.Bool("background", false, "start silently in background auto-detect mode (used at Windows logon)")
	headlessMode := flag.Bool("headless", false, "run only the tray + Xbox Game Bar telemetry bridge without showing the desktop card")
	exitOnDisc := flag.Bool("exit-on-disconnect", false, "exit the process completely when the controller disconnects")
	demoMode := flag.Bool("demo", false, "run with simulated DualSense BDM-010 battery telemetry")
	demoLevel := flag.Int("demo-level", 85, "simulated battery percentage when --demo is set")
	demoCharging := flag.Bool("demo-charging", false, "simulated charging state when --demo is set")
	startCompact := flag.Bool("compact", false, "start in compact pill mode")
	flag.Parse()

	// Prevent duplicate widget instances.
	// If launched interactively (double-clicked without --background) while an older instance is
	// already running, cleanly ask the previous instance to exit and take over so upgrades apply immediately.
	mutexName, _ := syscall.UTF16PtrFromString(`Local\DualSenseBatteryWidget_SingleInstance`)
	hMutex, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	if hMutex != 0 && err == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		if *backgroundMode {
			syscall.CloseHandle(syscall.Handle(hMutex))
			return
		}
		syscall.CloseHandle(syscall.Handle(hMutex))
		if existing := findExistingWidgetWindow(); existing != 0 {
			procPostMessageW.Call(existing, wmCommand, cmdExit, 0)
		}
		hMutex = 0
		for i := 0; i < 15; i++ {
			time.Sleep(100 * time.Millisecond)
			h, _, e := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
			if h != 0 && e != syscall.Errno(183) {
				hMutex = h
				break
			}
			if h != 0 {
				syscall.CloseHandle(syscall.Handle(h))
			}
		}
		if hMutex == 0 {
			return
		}
	}
	if hMutex != 0 {
		defer syscall.CloseHandle(syscall.Handle(hMutex))
	}

	enableDPIAwareness()

	cfg := config.Load()
	if *startCompact {
		cfg.CompactMode = true
	}
	if *exitOnDisc {
		cfg.ExitOnDisconnect = true
	}

	startVisible := !*headlessMode && (*demoMode || !cfg.AutoShowHide)

	// Start loopback JSON server for the Xbox Game Bar (Win+G) widget.
	telSrv, _ := telemetry.Start(telemetry.DefaultAddr)

	app = &widgetApp{
		cfg:              cfg,
		visible:          startVisible,
		state:            dualsense.ControllerState{Connected: false, ProductName: "DualSense"},
		refresh:          make(chan struct{}, 1),
		stopCh:           make(chan struct{}),
		telemetrySrv:     telSrv,
		backgroundMode:   *backgroundMode,
		headlessMode:     *headlessMode,
		demoMode:         *demoMode,
		demoLevel:        *demoLevel,
		demoCharging:     *demoCharging,
		exitOnDisconnect: cfg.ExitOnDisconnect,
	}

	if err := app.createWindow(startVisible); err != nil {
		telSrv.Close()
		return
	}

	// Subscribe to Windows HID plug-and-play arrival/removal notifications for instant detection.
	app.devNotify = registerHIDDeviceNotification(app.hwnd)
	app.addTrayIcon()
	if startVisible {
		app.repaint(true)
	}

	go app.pollLoop()
	if !app.demoMode {
		go dualsense.WatchPSButton(app.stopCh, app.isPSButtonGameBarEnabled, openXboxGameBar)
	}

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	close(app.stopCh)
	app.telemetrySrv.Close()
	unregisterHIDDeviceNotification(app.devNotify)
	app.removeTrayIcon()
}

func (a *widgetApp) createWindow(initiallyVisible bool) error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName, _ := syscall.UTF16PtrFromString(windowClassName)
	titlePtr, _ := syscall.UTF16PtrFromString(windowTitle)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw | csDblClks,
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HCursor:       cursor,
		LpszClassName: clsName,
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return err
	}

	a.dpiScale = getWindowDPIScale(0)
	winW, winH := ui.ScaledSize(a.cfg.CompactMode, false, a.dpiScale)

	var x, y int
	if a.cfg.HasPosition {
		x, y = clampToVirtualDesktop(a.cfg.PosX, a.cfg.PosY, winW, winH)
	} else {
		x, y = defaultWidgetPosition(winW, winH)
	}

	exStyle := uintptr(wsExLayered | wsExToolWindow)
	if a.cfg.AlwaysOnTop {
		exStyle |= wsExTopmost
	}
	style := uintptr(wsPopup)
	if initiallyVisible {
		style |= wsVisible
	}

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(titlePtr)),
		style,
		uintptr(int32(x)),
		uintptr(int32(y)),
		uintptr(int32(winW)),
		uintptr(int32(winH)),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return err
	}
	a.hwnd = hwnd
	a.dpiScale = getWindowDPIScale(hwnd)
	return nil
}

func (a *widgetApp) triggerRefresh() {
	select {
	case a.refresh <- struct{}{}:
	default:
	}
}

func (a *widgetApp) pollLoop() {
	poller := dualsense.NewPoller()
	tracker := dualsense.NewChargeTracker(a.cfg.BatteryCapacityMah)

	disconnectStreak := 0
	firstPoll := true

	pollOnce := func() {
		now := time.Now()
		var next dualsense.ControllerState
		if a.demoMode {
			st := dualsense.ChargeDischarging
			tr := dualsense.TransportBluetooth
			if a.demoCharging {
				st = dualsense.ChargeCharging
				tr = dualsense.TransportUSB
			}
			lvl := a.demoLevel
			if lvl < 0 {
				lvl = 0
			}
			if lvl > 100 {
				lvl = 100
			}
			rawLvl := uint8(lvl / 10)
			if rawLvl > 10 {
				rawLvl = 10
			}
			next = dualsense.ControllerState{
				Connected:      true,
				ProductName:    "DualSense",
				BoardRevision:  "BDM-010",
				Transport:      tr,
				BatteryPercent: lvl,
				RawLevel:       rawLvl,
				ChargeState:    st,
			}
		} else {
			next = poller.Poll()
		}

		// Debounce disconnects so switching between USB-C and Bluetooth doesn't flicker.
		a.mu.Lock()
		wasConnected := a.state.Connected
		a.mu.Unlock()

		if next.Connected {
			disconnectStreak = 0
		} else if wasConnected && !firstPoll {
			disconnectStreak++
			if disconnectStreak < disconnectConfirmPolls {
				return
			}
		}

		next = tracker.Update(next, now)
		a.telemetrySrv.Update(next)

		a.mu.Lock()
		changed := firstPoll || stateVisuallyChanged(a.state, next)
		a.state = next
		a.mu.Unlock()
		firstPoll = false

		if changed && a.hwnd != 0 {
			procPostMessageW.Call(a.hwnd, wmStateUpdated, 0, 0)
		}
	}

	// Poll immediately on launch, then every 2.5 seconds (and instantly on WM_DEVICECHANGE).
	pollOnce()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-a.stopCh:
			return
		case <-a.refresh:
			pollOnce()
		case <-ticker.C:
			pollOnce()
		}
	}
}

func stateVisuallyChanged(prev, next dualsense.ControllerState) bool {
	if prev.Connected != next.Connected ||
		prev.ProductName != next.ProductName ||
		prev.BoardRevision != next.BoardRevision ||
		prev.Transport != next.Transport ||
		prev.BatteryPercent != next.BatteryPercent ||
		prev.ChargeState != next.ChargeState ||
		prev.ErrorMessage != next.ErrorMessage ||
		prev.Charging.Active != next.Charging.Active ||
		prev.Charging.Measured != next.Charging.Measured {
		return true
	}
	if next.Charging.Active {
		if prev.Charging.FormatWatts() != next.Charging.FormatWatts() ||
			prev.Charging.FormatRate() != next.Charging.FormatRate() ||
			prev.Charging.FormatETA() != next.Charging.FormatETA() {
			return true
		}
	}
	return false
}

func (a *widgetApp) currentState() dualsense.ControllerState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

func (a *widgetApp) repaint(moveResize bool) {
	if a.hwnd == 0 {
		return
	}
	st := a.currentState()
	img := ui.RenderWidget(st, a.cfg.CompactMode, a.dpiScale, a.cfg.OpacityPercent, gdiTextPainter{})
	newW, newH := img.Bounds().Dx(), img.Bounds().Dy()
	sizeChanged := newW != a.lastWinW || newH != a.lastWinH
	a.lastWinW = newW
	a.lastWinH = newH

	var posPtr *point
	if moveResize || sizeChanged {
		var rc rect
		procGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)))
		cx, cy := clampToVirtualDesktop(int(rc.Left), int(rc.Top), newW, newH)
		p := point{X: int32(cx), Y: int32(cy)}
		posPtr = &p
	}
	updateLayeredSurface(a.hwnd, img, posPtr)
}

func (a *widgetApp) addTrayIcon() {
	st := a.currentState()
	icon := buildTrayIcon(st)
	a.trayIcon = icon

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.hwnd
	nid.UID = trayIconID
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = icon
	copyUTF16(nid.SzTip[:], formatTrayTooltip(st))

	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	a.trayAdded = r != 0
}

func (a *widgetApp) updateTrayIcon(balloonTitle, balloonBody string, balloonFlags uint32) {
	if !a.trayAdded {
		return
	}
	st := a.currentState()
	newIcon := buildTrayIcon(st)

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.hwnd
	nid.UID = trayIconID
	nid.UFlags = nifIcon | nifTip
	nid.HIcon = newIcon
	copyUTF16(nid.SzTip[:], formatTrayTooltip(st))

	if balloonTitle != "" && balloonBody != "" {
		nid.UFlags |= nifInfo
		nid.DwInfoFlags = balloonFlags
		copyUTF16(nid.SzInfoTitle[:], balloonTitle)
		copyUTF16(nid.SzInfo[:], balloonBody)
	}

	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))

	if a.trayIcon != 0 && a.trayIcon != newIcon {
		procDestroyIcon.Call(a.trayIcon)
	}
	a.trayIcon = newIcon
}

func (a *widgetApp) removeTrayIcon() {
	if a.trayAdded {
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = a.hwnd
		nid.UID = trayIconID
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		a.trayAdded = false
	}
	if a.trayIcon != 0 {
		procDestroyIcon.Call(a.trayIcon)
		a.trayIcon = 0
	}
}

func (a *widgetApp) applyTopmost() {
	insertAfter := hwndNoTopmost
	if a.cfg.AlwaysOnTop {
		insertAfter = hwndTopmost
	}
	procSetWindowPos.Call(a.hwnd, insertAfter, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (a *widgetApp) setVisible(vis bool) {
	a.visible = vis
	if vis {
		// Render fresh surface before showing so there is no stale frame flicker.
		a.repaint(true)
		procShowWindow.Call(a.hwnd, swShowNoAct)
		a.applyTopmost()
	} else {
		procShowWindow.Call(a.hwnd, swHide)
	}
}

func (a *widgetApp) savePositionFromWindow() {
	var rc rect
	if r, _, _ := procGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc))); r != 0 {
		a.cfg.PosX = int(rc.Left)
		a.cfg.PosY = int(rc.Top)
		a.cfg.HasPosition = true
		_ = config.Save(a.cfg)
	}
}

func (a *widgetApp) isPSButtonGameBarEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.PSButtonOpensGameBar
}

func (a *widgetApp) handleMenuCommand(cmd uint32) {
	switch cmd {
	case cmdToggleVisible:
		a.setVisible(!a.visible)

	case cmdToggleCompact:
		a.cfg.CompactMode = !a.cfg.CompactMode
		_ = config.Save(a.cfg)
		if a.visible {
			a.repaint(true)
		}

	case cmdToggleTopmost:
		a.cfg.AlwaysOnTop = !a.cfg.AlwaysOnTop
		_ = config.Save(a.cfg)
		a.applyTopmost()

	case cmdTogglePSGameBar:
		a.mu.Lock()
		a.cfg.PSButtonOpensGameBar = !a.cfg.PSButtonOpensGameBar
		cfgCopy := a.cfg
		a.mu.Unlock()
		_ = config.Save(cfgCopy)

	case cmdTestGameBar:
		go openXboxGameBar()

	case cmdToggleAutoShow:
		a.cfg.AutoShowHide = !a.cfg.AutoShowHide
		_ = config.Save(a.cfg)
		st := a.currentState()
		if a.cfg.AutoShowHide {
			a.setVisible(st.Connected)
		} else {
			a.setVisible(true)
		}

	case cmdToggleExitOnDisc:
		a.cfg.ExitOnDisconnect = !a.cfg.ExitOnDisconnect
		a.exitOnDisconnect = a.cfg.ExitOnDisconnect
		_ = config.Save(a.cfg)

	case cmdToggleLowAlert:
		a.cfg.LowBatteryAlert = !a.cfg.LowBatteryAlert
		_ = config.Save(a.cfg)

	case cmdToggleStartup:
		_ = setStartupEnabled(!isStartupEnabled())

	case cmdOpacity100:
		a.cfg.OpacityPercent = 100
		_ = config.Save(a.cfg)
		if a.visible {
			a.repaint(false)
		}
	case cmdOpacity90:
		a.cfg.OpacityPercent = 90
		_ = config.Save(a.cfg)
		if a.visible {
			a.repaint(false)
		}
	case cmdOpacity75:
		a.cfg.OpacityPercent = 75
		_ = config.Save(a.cfg)
		if a.visible {
			a.repaint(false)
		}
	case cmdOpacity60:
		a.cfg.OpacityPercent = 60
		_ = config.Save(a.cfg)
		if a.visible {
			a.repaint(false)
		}

	case cmdResetPos:
		winW, winH := ui.ScaledSize(a.cfg.CompactMode, ui.HasChargingStrip(a.currentState()), a.dpiScale)
		x, y := defaultWidgetPosition(winW, winH)
		procSetWindowPos.Call(a.hwnd, 0, uintptr(int32(x)), uintptr(int32(y)), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
		a.savePositionFromWindow()

	case cmdRefreshNow:
		a.triggerRefresh()

	case cmdExit:
		procDestroyWindow.Call(a.hwnd)
	}
}

func wndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmDeviceChange:
		// Instant HID arrival/removal trigger from Windows Plug-and-Play!
		if wParam == dbtDeviceArrival || wParam == dbtDeviceRemoveComplete || wParam == dbtDevNodesChanged {
			app.triggerRefresh()
			// Bluetooth HID interfaces sometimes finish initializing ~600ms after arrival.
			if wParam == dbtDeviceArrival {
				go func() {
					time.Sleep(650 * time.Millisecond)
					app.triggerRefresh()
				}()
			}
		}
		return 1

	case wmStateUpdated:
		st := app.currentState()
		firstSync := !app.initialPollDone
		app.initialPollDone = true

		wasConnected := app.prevConnected
		app.prevConnected = st.Connected
		if st.Connected {
			app.everConnected = true
		}

		var balloonTitle, balloonBody string
		var balloonFlags uint32

		// Auto-show on connect / auto-close on disconnect lifecycle.
		if !app.demoMode && !app.headlessMode {
			if st.Connected {
				if app.cfg.AutoShowHide && !app.visible {
					app.setVisible(true)
				}
			} else {
				if wasConnected && app.cfg.ExitOnDisconnect && app.everConnected {
					// Fully terminate the app after controller disconnects.
					procDestroyWindow.Call(hwnd)
					return 0
				}
				if app.cfg.AutoShowHide && app.visible {
					app.setVisible(false)
				}
				if firstSync && app.cfg.AutoShowHide && !app.backgroundMode {
					balloonTitle = "DualSense Auto-Detect Ready"
					balloonBody = "Running quietly in the tray. The widget will open automatically when your DualSense connects and close when it disconnects."
					balloonFlags = niifInfo
				}
			}
		}

		// Low-battery alert check.
		if st.Connected && st.ChargeState == dualsense.ChargeDischarging && st.BatteryPercent <= lowBatteryThresh {
			if app.cfg.LowBatteryAlert && !app.lowAlertSent {
				app.lowAlertSent = true
				rev := ""
				if st.BoardRevision != "" {
					rev = " (" + st.BoardRevision + ")"
				}
				balloonTitle = "DualSense Battery Low"
				balloonBody = fmt.Sprintf("Your DualSense%s battery is at %d%%. Connect USB-C to charge.", rev, st.BatteryPercent)
				balloonFlags = niifWarning
			}
		} else if !st.Connected || st.ChargeState == dualsense.ChargeCharging || st.BatteryPercent >= lowBatteryResetAt {
			app.lowAlertSent = false
		}

		if app.visible {
			app.repaint(false)
		}
		app.updateTrayIcon(balloonTitle, balloonBody, balloonFlags)
		return 0

	case wmDPIChanged:
		newDPI := uint16(wParam & 0xFFFF)
		if newDPI >= 48 {
			app.dpiScale = float64(newDPI) / 96.0
			if app.visible {
				app.repaint(true)
			}
		}
		return 0

	case wmLButtonDown:
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&app.dragStartRC)))
		app.dragStartPt = pt
		app.dragging = true
		procSetCapture.Call(hwnd)
		return 0

	case wmMouseMove:
		if app.dragging {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			dx := pt.X - app.dragStartPt.X
			dy := pt.Y - app.dragStartPt.Y
			newX := int(app.dragStartRC.Left + dx)
			newY := int(app.dragStartRC.Top + dy)
			procSetWindowPos.Call(hwnd, 0, uintptr(int32(newX)), uintptr(int32(newY)), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
		}
		return 0

	case wmLButtonUp:
		if app.dragging {
			app.dragging = false
			procReleaseCapture.Call()
			var rc rect
			procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			w := int(rc.Right - rc.Left)
			h := int(rc.Bottom - rc.Top)
			cx, cy := clampToVirtualDesktop(int(rc.Left), int(rc.Top), w, h)
			if cx != int(rc.Left) || cy != int(rc.Top) {
				procSetWindowPos.Call(hwnd, 0, uintptr(int32(cx)), uintptr(int32(cy)), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
			}
			app.savePositionFromWindow()
		}
		return 0

	case wmLButtonDblClk:
		// Double-click toggles between Standard Card and Compact Pill mode.
		app.dragging = false
		procReleaseCapture.Call()
		app.handleMenuCommand(cmdToggleCompact)
		return 0

	case wmRButtonUp:
		cmd := showContextMenu(hwnd, app.cfg, app.visible)
		if cmd != 0 {
			app.handleMenuCommand(cmd)
		}
		return 0

	case wmTrayCallback:
		event := uint32(lParam & 0xFFFF)
		switch event {
		case wmLButtonUp, wmLButtonDblClk:
			app.setVisible(!app.visible)
		case wmRButtonUp:
			cmd := showContextMenu(hwnd, app.cfg, app.visible)
			if cmd != 0 {
				app.handleMenuCommand(cmd)
			}
		}
		return 0

	case wmCommand:
		app.handleMenuCommand(uint32(wParam & 0xFFFF))
		return 0

	case wmDestroy:
		unregisterHIDDeviceNotification(app.devNotify)
		app.devNotify = 0
		app.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}
