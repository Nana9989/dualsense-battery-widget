//go:build windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"syscall"
	"unsafe"

	"dualsense-battery-widget/internal/config"
	"dualsense-battery-widget/internal/dualsense"
	"dualsense-battery-widget/internal/ui"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modHID      = syscall.NewLazyDLL("hid.dll")

	procGetModuleHandleW             = modKernel32.NewProc("GetModuleHandleW")
	procCreateMutexW                 = modKernel32.NewProc("CreateMutexW")
	procRegisterClassExW             = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW              = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW               = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow                = modUser32.NewProc("DestroyWindow")
	procPostQuitMessage              = modUser32.NewProc("PostQuitMessage")
	procPostMessageW                 = modUser32.NewProc("PostMessageW")
	procGetMessageW                  = modUser32.NewProc("GetMessageW")
	procTranslateMessage             = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW             = modUser32.NewProc("DispatchMessageW")
	procShowWindow                   = modUser32.NewProc("ShowWindow")
	procSetWindowPos                 = modUser32.NewProc("SetWindowPos")
	procGetWindowRect                = modUser32.NewProc("GetWindowRect")
	procUpdateLayeredWindow          = modUser32.NewProc("UpdateLayeredWindow")
	procGetDC                        = modUser32.NewProc("GetDC")
	procReleaseDC                    = modUser32.NewProc("ReleaseDC")
	procSetCapture                   = modUser32.NewProc("SetCapture")
	procReleaseCapture               = modUser32.NewProc("ReleaseCapture")
	procGetCursorPos                 = modUser32.NewProc("GetCursorPos")
	procLoadCursorW                  = modUser32.NewProc("LoadCursorW")
	procGetSystemMetrics             = modUser32.NewProc("GetSystemMetrics")
	procSystemParametersInfoW        = modUser32.NewProc("SystemParametersInfoW")
	procCreatePopupMenu              = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                  = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu               = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                  = modUser32.NewProc("DestroyMenu")
	procSetForegroundWindow          = modUser32.NewProc("SetForegroundWindow")
	procCreateIconIndirect           = modUser32.NewProc("CreateIconIndirect")
	procDestroyIcon                  = modUser32.NewProc("DestroyIcon")
	procSetProcessDpiAwarenessCtx    = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware           = modUser32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow              = modUser32.NewProc("GetDpiForWindow")
	procGetDpiForSystem              = modUser32.NewProc("GetDpiForSystem")
	procDrawTextW                    = modUser32.NewProc("DrawTextW")
	procRegisterDeviceNotificationW  = modUser32.NewProc("RegisterDeviceNotificationW")
	procUnregisterDeviceNotification = modUser32.NewProc("UnregisterDeviceNotification")
	procFindWindowW                  = modUser32.NewProc("FindWindowW")

	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")
	procCreateDIBSection   = modGdi32.NewProc("CreateDIBSection")
	procCreateBitmap       = modGdi32.NewProc("CreateBitmap")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procCreateFontW        = modGdi32.NewProc("CreateFontW")
	procSetBkMode          = modGdi32.NewProc("SetBkMode")
	procSetTextColor       = modGdi32.NewProc("SetTextColor")
	procGdiFlush           = modGdi32.NewProc("GdiFlush")

	procShellNotifyIconW = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW    = modShell32.NewProc("ShellExecuteW")
	procHidDGetHidGuid   = modHID.NewProc("HidD_GetHidGuid")
)

const (
	csHRedraw = 0x0002
	csVRedraw = 0x0001
	csDblClks = 0x0008

	wsPopup   = 0x80000000
	wsVisible = 0x10000000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExLayered    = 0x00080000

	swHide       = 0
	swShow       = 5
	swShowNoAct  = 4

	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	ulwAlpha      = 0x00000002
	acSrcOver     = 0x00
	acSrcAlpha    = 0x01
	dibRGBColors  = 0
	biRGB         = 0
	transparentBk = 1

	antialiasedQuality = 4
	fwRegular          = 400
	fwBold             = 700

	dtLeft       = 0x00000000
	dtCenter     = 0x00000001
	dtRight      = 0x00000002
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtNoPrefix   = 0x00000800

	idcArrow = 32512

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	spiGetWorkArea = 0x0030

	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmMouseMove     = 0x0200
	wmDeviceChange  = 0x0219
	wmDPIChanged    = 0x02E0
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1
	wmStateUpdated  = wmApp + 2

	dbtDevNodesChanged      = 0x0007
	dbtDeviceArrival        = 0x8000
	dbtDeviceRemoveComplete = 0x8004
	dbtDevTypDeviceInterface = 0x00000005
	deviceNotifyWindowHandle = 0x00000000

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifWarning = 0x00000002

	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfChecked   = 0x00000008
	mfPopup     = 0x00000010
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	cmdToggleVisible     = 1001
	cmdToggleCompact     = 1002
	cmdToggleTopmost     = 1003
	cmdToggleStartup     = 1004
	cmdToggleLowAlert    = 1005
	cmdRefreshNow        = 1006
	cmdToggleAutoShow    = 1007
	cmdToggleExitOnDisc  = 1008
	cmdTogglePSGameBar   = 1009
	cmdOpacity100        = 1010
	cmdOpacity90         = 1011
	cmdOpacity75         = 1012
	cmdOpacity60         = 1013
	cmdResetPos          = 1014
	cmdTestGameBar       = 1015
	cmdExit              = 1099

	trayIconID = 1
)

type point struct {
	X, Y int32
}

type size struct {
	CX, CY int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// gdiTextPainter renders crisp native Windows Segoe UI text onto premultiplied RGBA buffers.
type gdiTextPainter struct{}

func (gdiTextPainter) DrawText(dst *image.RGBA, x, y, w, h int, text string, style ui.TextStyle) {
	if text == "" || w <= 0 || h <= 0 {
		return
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h) // top-down DIB
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hBmp, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hBmp == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hBmp)

	oldBmp, _, _ := procSelectObject.Call(memDC, hBmp)
	defer procSelectObject.Call(memDC, oldBmp)

	buf := unsafe.Slice((*byte)(bits), w*h*4)
	clear(buf)

	weight := uintptr(fwRegular)
	if style.Bold {
		weight = fwBold
	}
	fontHeight := -int32(math.Round(style.SizePx))
	if fontHeight == 0 {
		fontHeight = -12
	}
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	hFont, _, _ := procCreateFontW.Call(
		uintptr(int64(fontHeight)),
		0, 0, 0,
		weight,
		0, 0, 0,
		1, // DEFAULT_CHARSET
		0, 0,
		antialiasedQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(memDC, hFont)
	defer procSelectObject.Call(memDC, oldFont)

	procSetBkMode.Call(memDC, transparentBk)
	procSetTextColor.Call(memDC, 0x00FFFFFF) // Pure white on black DIB -> luminance is exact glyph coverage.

	flags := uintptr(dtSingleLine | dtVCenter | dtNoPrefix)
	switch style.Align {
	case ui.AlignCenter:
		flags |= dtCenter
	case ui.AlignRight:
		flags |= dtRight
	default:
		flags |= dtLeft
	}

	rc := rect{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	textU16, _ := syscall.UTF16FromString(text)
	procDrawTextW.Call(
		memDC,
		uintptr(unsafe.Pointer(&textU16[0])),
		uintptr(len(textU16)-1),
		uintptr(unsafe.Pointer(&rc)),
		flags,
	)
	procGdiFlush.Call()

	for py := 0; py < h; py++ {
		rowOff := py * w * 4
		for px := 0; px < w; px++ {
			// In BGRX DIB, red channel is at +2; antialiased white text produces equal R=G=B coverage.
			cov := buf[rowOff+px*4+2]
			if cov == 0 {
				continue
			}
			a := uint8((uint16(style.Color.A) * uint16(cov)) / 255)
			if a > 0 {
				ui.BlendPremul(dst, x+px, y+py, color.NRGBA{
					R: style.Color.R,
					G: style.Color.G,
					B: style.Color.B,
					A: a,
				})
			}
		}
	}
}

func enableDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == (HANDLE)-4
	if procSetProcessDpiAwarenessCtx.Find() == nil {
		r, _, _ := procSetProcessDpiAwarenessCtx.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

func getWindowDPIScale(hwnd uintptr) float64 {
	var dpi uintptr = 96
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d >= 48 {
			dpi = d
		}
	} else if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d >= 48 {
			dpi = d
		}
	}
	return float64(dpi) / 96.0
}

func defaultWidgetPosition(winW, winH int) (int, int) {
	var wa rect
	r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if r != 0 {
		margin := 18
		return int(wa.Right) - winW - margin, int(wa.Bottom) - winH - margin
	}
	return 80, 80
}

func clampToVirtualDesktop(x, y, winW, winH int) (int, int) {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)

	minX := int(int32(vx))
	minY := int(int32(vy))
	maxX := minX + int(int32(vw)) - winW
	maxY := minY + int(int32(vh)) - winH

	if maxX < minX {
		maxX = minX
	}
	if maxY < minY {
		maxY = minY
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	if y < minY {
		y = minY
	}
	if y > maxY {
		y = maxY
	}
	return x, y
}

// updateLayeredSurface renders the widget image and pushes it to the Win32 layered window.
func updateLayeredSurface(hwnd uintptr, img *image.RGBA, pos *point) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h) // top-down premultiplied BGRA
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hBmp, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hBmp == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hBmp)

	dst := unsafe.Slice((*byte)(bits), w*h*4)
	src := img.Pix
	// Convert Go premultiplied RGBA -> Windows premultiplied BGRA.
	for i := 0; i < len(dst); i += 4 {
		dst[i+0] = src[i+2] // B
		dst[i+1] = src[i+1] // G
		dst[i+2] = src[i+0] // R
		dst[i+3] = src[i+3] // A
	}

	oldBmp, _, _ := procSelectObject.Call(memDC, hBmp)
	defer procSelectObject.Call(memDC, oldBmp)

	sz := size{CX: int32(w), CY: int32(h)}
	ptSrc := point{X: 0, Y: 0}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}

	var ptDstPtr uintptr
	if pos != nil {
		ptDstPtr = uintptr(unsafe.Pointer(pos))
	}

	procUpdateLayeredWindow.Call(
		hwnd,
		screenDC,
		ptDstPtr,
		uintptr(unsafe.Pointer(&sz)),
		memDC,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

// buildTrayIcon creates a crisp 32x32 Win32 HICON displaying a colored battery badge for the system tray.
func buildTrayIcon(st dualsense.ControllerState) uintptr {
	const sz = 32
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))

	fillCol := color.NRGBA{100, 116, 139, 255}
	if st.Connected {
		switch {
		case st.ChargeState.IsError() || st.BatteryPercent <= 20:
			fillCol = color.NRGBA{239, 68, 68, 255}
		case st.ChargeState == dualsense.ChargeCharging:
			fillCol = color.NRGBA{56, 189, 248, 255}
		case st.BatteryPercent <= 50:
			fillCol = color.NRGBA{245, 158, 11, 255}
		default:
			fillCol = color.NRGBA{34, 211, 153, 255}
		}
	}

	// Dark rounded icon plate.
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			dx := math.Abs(float64(x)+0.5-16.0) - 10.5
			dy := math.Abs(float64(y)+0.5-16.0) - 10.5
			d := math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - 4.5
			if d < 0.5 {
				a := uint8(math.Min(1, math.Max(0, 0.5-d)) * 245)
				ui.BlendPremul(img, x, y, color.NRGBA{16, 22, 34, a})
			}
		}
	}

	// Battery outline (x: 5..24, y: 10..22) + terminal nub (x: 25..27, y: 13..19).
	border := color.NRGBA{226, 232, 240, 255}
	for x := 5; x <= 24; x++ {
		ui.BlendPremul(img, x, 10, border)
		ui.BlendPremul(img, x, 11, border)
		ui.BlendPremul(img, x, 21, border)
		ui.BlendPremul(img, x, 22, border)
	}
	for y := 10; y <= 22; y++ {
		ui.BlendPremul(img, 5, y, border)
		ui.BlendPremul(img, 6, y, border)
		ui.BlendPremul(img, 23, y, border)
		ui.BlendPremul(img, 24, y, border)
	}
	for y := 13; y <= 19; y++ {
		ui.BlendPremul(img, 25, y, border)
		ui.BlendPremul(img, 26, y, border)
		ui.BlendPremul(img, 27, y, border)
	}

	// Battery fill inside outline (x: 8..21, y: 13..19).
	pct := st.BatteryPercent
	if !st.Connected || st.ChargeState.IsError() {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	fillW := int(math.Round(14.0 * float64(pct) / 100.0))
	if st.Connected && pct > 0 && fillW < 2 {
		fillW = 2
	}
	for y := 13; y <= 19; y++ {
		for x := 8; x < 8+fillW; x++ {
			ui.BlendPremul(img, x, y, fillCol)
		}
	}

	// Convert to Win32 HICON.
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screenDC)

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = sz
	bi.BmiHeader.BiHeight = -sz
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(screenDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hColor == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	dst := unsafe.Slice((*byte)(bits), sz*sz*4)
	for i := 0; i < len(dst); i += 4 {
		dst[i+0] = img.Pix[i+2]
		dst[i+1] = img.Pix[i+1]
		dst[i+2] = img.Pix[i+0]
		dst[i+3] = img.Pix[i+3]
	}

	hMask, _, _ := procCreateBitmap.Call(sz, sz, 1, 1, 0)
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{
		FIcon:    1,
		HbmMask:  hMask,
		HbmColor: hColor,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hIcon
}

func formatTrayTooltip(st dualsense.ControllerState) string {
	if !st.Connected {
		return "DualSense Battery — No controller connected"
	}
	name := st.ProductName
	if st.BoardRevision != "" {
		name = fmt.Sprintf("%s (%s)", name, st.BoardRevision)
	}
	if st.ChargeState.IsError() {
		return fmt.Sprintf("%s — %s (%s)", name, st.ChargeState.String(), st.Transport)
	}
	if st.Charging.Active && st.ChargeState == dualsense.ChargeCharging {
		return fmt.Sprintf("%s — %d%% · %s · %s · %s to full",
			name, st.BatteryPercent, st.Charging.FormatWatts(), st.Charging.FormatRate(), st.Charging.FormatETA())
	}
	return fmt.Sprintf("%s — %d%% · %s · %s", name, st.BatteryPercent, st.Transport, st.ChargeState.String())
}

func copyUTF16(dst []uint16, s string) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	n := len(u16)
	if n > len(dst) {
		n = len(dst) - 1
		copy(dst[:n], u16[:n])
		dst[n] = 0
		return
	}
	copy(dst[:n], u16)
}

type devBroadcastDeviceInterfaceW struct {
	DbccSize       uint32
	DbccDeviceType uint32
	DbccReserved   uint32
	DbccClassGuid  [16]byte
	DbccName       [1]uint16
}

// registerHIDDeviceNotification subscribes hwnd to Windows WM_DEVICECHANGE arrival/removal events for HID devices.
func registerHIDDeviceNotification(hwnd uintptr) uintptr {
	var hidGUID [16]byte
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID[0])))

	filter := devBroadcastDeviceInterfaceW{
		DbccSize:       uint32(unsafe.Sizeof(devBroadcastDeviceInterfaceW{})),
		DbccDeviceType: dbtDevTypDeviceInterface,
		DbccClassGuid:  hidGUID,
	}
	hDev, _, _ := procRegisterDeviceNotificationW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&filter)),
		deviceNotifyWindowHandle,
	)
	return hDev
}

func unregisterHIDDeviceNotification(hDev uintptr) {
	if hDev != 0 {
		procUnregisterDeviceNotification.Call(hDev)
	}
}

// findExistingWidgetWindow locates an already-running DualSense Battery Widget window.
func findExistingWidgetWindow() uintptr {
	cls, _ := syscall.UTF16PtrFromString(windowClassName)
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	return hwnd
}

// openXboxGameBar visibly opens Xbox Game Bar via Windows' official UWP AppUserModelID
// (the same mechanism as clicking "Game Bar" in the Start Menu), with ms-gamebar: fallback.
// Unlike SendInput(Win+G), this injects zero synthetic keyboard/mouse events and installs
// zero hooks or drivers — 100% anti-cheat safe.
func openXboxGameBar() {
	verb, _ := syscall.UTF16PtrFromString("open")
	exe, _ := syscall.UTF16PtrFromString("explorer.exe")
	arg, _ := syscall.UTF16PtrFromString(`shell:AppsFolder\Microsoft.XboxGamingOverlay_8wekyb3d8bbwe!App`)
	ret, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(exe)),
		uintptr(unsafe.Pointer(arg)),
		0,
		swShow,
	)
	if ret <= 32 {
		uri, _ := syscall.UTF16PtrFromString("ms-gamebar:")
		procShellExecuteW.Call(
			0,
			uintptr(unsafe.Pointer(verb)),
			uintptr(unsafe.Pointer(uri)),
			0,
			0,
			swShow,
		)
	}
}

func showContextMenu(hwnd uintptr, cfg config.Settings, visible bool) uint32 {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(hMenu)

	hOpacity, _, _ := procCreatePopupMenu.Call()
	if hOpacity != 0 {
		defer procDestroyMenu.Call(hOpacity)
		appendMenuItem(hOpacity, cmdOpacity100, "100%", cfg.OpacityPercent >= 95)
		appendMenuItem(hOpacity, cmdOpacity90, "90%", cfg.OpacityPercent >= 85 && cfg.OpacityPercent < 95)
		appendMenuItem(hOpacity, cmdOpacity75, "75%", cfg.OpacityPercent >= 68 && cfg.OpacityPercent < 85)
		appendMenuItem(hOpacity, cmdOpacity60, "60%", cfg.OpacityPercent < 68)
	}

	appendDisabledMenuItem(hMenu, fmt.Sprintf("DualSense Battery %s", appVersion))
	appendMenuSeparator(hMenu)

	visLabel := "Hide Widget"
	if !visible {
		visLabel = "Show Widget"
	}
	appendMenuItem(hMenu, cmdToggleVisible, visLabel, false)
	appendMenuItem(hMenu, cmdToggleCompact, "Compact Pill Mode", cfg.CompactMode)
	appendMenuItem(hMenu, cmdToggleTopmost, "Always on Top", cfg.AlwaysOnTop)
	if hOpacity != 0 {
		label, _ := syscall.UTF16PtrFromString("Opacity")
		procAppendMenuW.Call(hMenu, mfPopup, hOpacity, uintptr(unsafe.Pointer(label)))
	}
	appendMenuSeparator(hMenu)
	appendMenuItem(hMenu, cmdTogglePSGameBar, "PS Button Opens Xbox Game Bar", cfg.PSButtonOpensGameBar)
	appendMenuItem(hMenu, cmdTestGameBar, "Open Xbox Game Bar Now (Test)", false)
	appendMenuItem(hMenu, cmdToggleAutoShow, "Auto-Show on Connect / Close on Disconnect", cfg.AutoShowHide)
	appendMenuItem(hMenu, cmdToggleExitOnDisc, "Fully Exit Process on Disconnect", cfg.ExitOnDisconnect)
	appendMenuItem(hMenu, cmdToggleStartup, "Start with Windows (Auto-Detect)", isStartupEnabled())
	appendMenuItem(hMenu, cmdToggleLowAlert, "Low Battery Notification (<=15%)", cfg.LowBatteryAlert)
	appendMenuSeparator(hMenu)
	appendMenuItem(hMenu, cmdResetPos, "Reset Position", false)
	appendMenuItem(hMenu, cmdRefreshNow, "Refresh Now", false)
	appendMenuSeparator(hMenu)
	appendMenuItem(hMenu, cmdExit, "Exit", false)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	return uint32(cmd)
}

func appendDisabledMenuItem(menu uintptr, text string) {
	ptr, _ := syscall.UTF16PtrFromString(text)
	procAppendMenuW.Call(menu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(ptr)))
}

func appendMenuItem(menu uintptr, id uint32, text string, checked bool) {
	flags := uintptr(mfString)
	if checked {
		flags |= mfChecked
	}
	ptr, _ := syscall.UTF16PtrFromString(text)
	procAppendMenuW.Call(menu, flags, uintptr(id), uintptr(unsafe.Pointer(ptr)))
}

func appendMenuSeparator(menu uintptr) {
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
}
