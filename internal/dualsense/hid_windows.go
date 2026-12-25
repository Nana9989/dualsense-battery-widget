//go:build windows

package dualsense

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	modSetupAPI = syscall.NewLazyDLL("setupapi.dll")
	modHID      = syscall.NewLazyDLL("hid.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procSetupDiGetClassDevsW             = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")

	procHidDGetHidGuid       = modHID.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes    = modHID.NewProc("HidD_GetAttributes")
	procHidDGetFeature       = modHID.NewProc("HidD_GetFeature")
	procHidDGetPreparsedData = modHID.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData = modHID.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps          = modHID.NewProc("HidP_GetCaps")
	procHidDFlushQueue       = modHID.NewProc("HidD_FlushQueue")

	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procGetOverlappedResult = modKernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = modKernel32.NewProc("CancelIoEx")
)

const (
	digcfPresent         = 0x00000002
	digcfDeviceInterface = 0x00000010

	fileFlagOverlapped = 0x40000000

	hidpStatusSuccess = 0x00110000

	usagePageGenericDesktop = 0x0001
	usageGamepad            = 0x0005

	readTimeoutMS = 1500
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type spDeviceInterfaceData struct {
	CbSize             uint32
	InterfaceClassGuid guid
	Flags              uint32
	Reserved           uintptr
}

type hiddAttributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
	_             uint16
}

type hidpCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

type deviceMeta struct {
	boardRev string
	fwVer    string
}

// Poller queries Windows HID devices for connected DualSense controllers.
type Poller struct {
	mu    sync.Mutex
	cache map[string]deviceMeta
}

// NewPoller creates a new Windows HID DualSense poller.
func NewPoller() *Poller {
	return &Poller{
		cache: make(map[string]deviceMeta),
	}
}

// Poll scans for a connected DualSense controller (preferring USB if both USB and BT appear,
// otherwise Bluetooth) and returns its live battery & charging telemetry.
func (p *Poller) Poll() ControllerState {
	paths := enumerateHIDPaths()
	if len(paths) == 0 {
		return ControllerState{Connected: false, ProductName: "DualSense"}
	}

	var btCandidate *ControllerState
	for _, devPath := range paths {
		state, ok := p.probeDevice(devPath)
		if !ok {
			continue
		}
		if state.Transport == TransportUSB {
			return state
		}
		if btCandidate == nil {
			s := state
			btCandidate = &s
		}
	}

	if btCandidate != nil {
		return *btCandidate
	}
	return ControllerState{Connected: false, ProductName: "DualSense"}
}

func (p *Poller) probeDevice(devPath string) (ControllerState, bool) {
	// Quick pre-filter on Windows HID path string to avoid opening unrelated devices.
	lower := strings.ToLower(devPath)
	if !strings.Contains(lower, "054c") {
		return ControllerState{}, false
	}

	handle, err := openHIDHandle(devPath)
	if err != nil {
		return ControllerState{}, false
	}
	defer syscall.CloseHandle(handle)

	var attrs hiddAttributes
	attrs.Size = uint32(unsafe.Sizeof(attrs))
	r, _, _ := procHidDGetAttributes.Call(uintptr(handle), uintptr(unsafe.Pointer(&attrs)))
	if r == 0 {
		return ControllerState{}, false
	}
	if attrs.VendorID != VendorIDSony || !IsSupportedPID(attrs.ProductID) {
		return ControllerState{}, false
	}

	caps, ok := getHIDCaps(handle)
	if !ok {
		return ControllerState{}, false
	}
	// Ensure we talk to the gamepad collection, not audio/vendor sub-interfaces.
	if caps.UsagePage != usagePageGenericDesktop || caps.Usage != usageGamepad {
		return ControllerState{}, false
	}

	transport := detectTransport(lower, caps.InputReportByteLength)
	state := ControllerState{
		Connected:   true,
		ProductName: ProductNameForPID(attrs.ProductID),
		Transport:   transport,
	}

	// Read or reuse cached hardware revision (BDM-010, etc.) and firmware version.
	meta, haveMeta := p.getCachedMeta(devPath)
	if !haveMeta {
		if featBuf, ok := readFeatureReport(handle, FeatureReportFirmwareInfo, int(caps.FeatureReportByteLength), FirmwareInfoFeatureLen); ok {
			rev, fw, parsed := ParseFirmwareInfo(featBuf)
			if parsed {
				meta = deviceMeta{boardRev: rev, fwVer: fw}
				p.setCachedMeta(devPath, meta)
			}
		}
		// On Bluetooth, requesting Calibration Feature Report 0x05 switches the DualSense
		// from short 0x01 mode to full 78-byte 0x31 mode containing battery status.
		if transport == TransportBluetooth {
			_, _ = readFeatureReport(handle, FeatureReportCalibration, int(caps.FeatureReportByteLength), CalibrationFeatureLen)
		}
	}
	state.BoardRevision = meta.boardRev
	state.FirmwareVersion = meta.fwVer

	reportLen := int(caps.InputReportByteLength)
	if reportLen < USBInputReportLen {
		reportLen = USBInputReportLen
	}
	buf := make([]byte, reportLen)

	// Flush stale buffered reports before sampling so we get a fresh live packet.
	procHidDFlushQueue.Call(uintptr(handle))

	btWakeTriggered := false
	for attempt := 0; attempt < 4; attempt++ {
		n, err := readHIDOverlapped(handle, buf, readTimeoutMS)
		if err != nil {
			state.ErrorMessage = fmt.Sprintf("read timeout: %v", err)
			return state, true
		}

		pct, lvl, chargeState, parsedTransport, parseErr := ParseInputReport(buf[:n], transport, true)
		if parseErr == nil {
			state.BatteryPercent = pct
			state.RawLevel = lvl
			state.ChargeState = chargeState
			state.Transport = parsedTransport
			state.ErrorMessage = ""
			return state, true
		}

		if parseErr == ErrShortBTReport && !btWakeTriggered {
			btWakeTriggered = true
			// Force DualSense Bluetooth into extended 0x31 input report mode.
			_, _ = readFeatureReport(handle, FeatureReportCalibration, int(caps.FeatureReportByteLength), CalibrationFeatureLen)
			_, _ = readFeatureReport(handle, FeatureReportFirmwareInfo, int(caps.FeatureReportByteLength), FirmwareInfoFeatureLen)
			procHidDFlushQueue.Call(uintptr(handle))
			continue
		}

		if parseErr == ErrCRCMismatch {
			// Retry once on transient BT radio corruption.
			continue
		}

		state.ErrorMessage = parseErr.Error()
		break
	}

	return state, true
}

func (p *Poller) getCachedMeta(path string) (deviceMeta, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m, ok := p.cache[path]
	return m, ok
}

func (p *Poller) setCachedMeta(path string, meta deviceMeta) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.cache) > 16 {
		p.cache = make(map[string]deviceMeta)
	}
	p.cache[path] = meta
}

func detectTransport(lowerPath string, inputReportLen uint16) Transport {
	if strings.Contains(lowerPath, "bthenum") ||
		strings.Contains(lowerPath, "00001124-0000-1000-8000-00805f9b34fb") ||
		inputReportLen >= BTInputReportLen {
		return TransportBluetooth
	}
	return TransportUSB
}

func openHIDHandle(devPath string) (syscall.Handle, error) {
	pathPtr, err := syscall.UTF16PtrFromString(devPath)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	share := uint32(syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE)

	// Prefer shared Read+Write so we coexist cleanly with Steam, DS4Windows, and games.
	h, err := syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		share,
		nil,
		syscall.OPEN_EXISTING,
		fileFlagOverlapped,
		0,
	)
	if err == nil && h != syscall.InvalidHandle {
		return h, nil
	}

	// Fallback to Read-Only if another process restricted write access.
	h, err = syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ,
		share,
		nil,
		syscall.OPEN_EXISTING,
		fileFlagOverlapped,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return syscall.InvalidHandle, err
	}
	return h, nil
}

func getHIDCaps(handle syscall.Handle) (hidpCaps, bool) {
	var preparsed uintptr
	r, _, _ := procHidDGetPreparsedData.Call(uintptr(handle), uintptr(unsafe.Pointer(&preparsed)))
	if r == 0 || preparsed == 0 {
		return hidpCaps{}, false
	}
	defer procHidDFreePreparsedData.Call(preparsed)

	var caps hidpCaps
	status, _, _ := procHidPGetCaps.Call(preparsed, uintptr(unsafe.Pointer(&caps)))
	if uint32(status) != hidpStatusSuccess {
		return hidpCaps{}, false
	}
	return caps, true
}

func readFeatureReport(handle syscall.Handle, reportID byte, capsFeatLen, exactLen int) ([]byte, bool) {
	tryLengths := make([]int, 0, 2)
	if capsFeatLen >= exactLen {
		tryLengths = append(tryLengths, capsFeatLen)
	}
	if exactLen > 0 && exactLen != capsFeatLen {
		tryLengths = append(tryLengths, exactLen)
	}
	if len(tryLengths) == 0 {
		tryLengths = append(tryLengths, 64)
	}

	for _, length := range tryLengths {
		buf := make([]byte, length)
		buf[0] = reportID
		r, _, _ := procHidDGetFeature.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
		)
		if r != 0 {
			return buf, true
		}
	}
	return nil, false
}

func readHIDOverlapped(handle syscall.Handle, buf []byte, timeoutMS uint32) (int, error) {
	ev, _, callErr := procCreateEventW.Call(0, 1, 0, 0) // manual-reset, non-signaled
	if ev == 0 {
		return 0, callErr
	}
	defer syscall.CloseHandle(syscall.Handle(ev))

	var ov syscall.Overlapped
	ov.HEvent = syscall.Handle(ev)

	var bytesRead uint32
	err := syscall.ReadFile(handle, buf, &bytesRead, &ov)
	if err == nil {
		return int(bytesRead), nil
	}
	if err != syscall.ERROR_IO_PENDING {
		return 0, err
	}

	waitRes, err := syscall.WaitForSingleObject(ov.HEvent, timeoutMS)
	if err != nil {
		procCancelIoEx.Call(uintptr(handle), uintptr(unsafe.Pointer(&ov)))
		procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&bytesRead)), 1)
		return 0, err
	}
	if waitRes != syscall.WAIT_OBJECT_0 {
		procCancelIoEx.Call(uintptr(handle), uintptr(unsafe.Pointer(&ov)))
		procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&bytesRead)), 1)
		return 0, fmt.Errorf("HID read timed out")
	}

	r, _, callErr := procGetOverlappedResult.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&ov)),
		uintptr(unsafe.Pointer(&bytesRead)),
		0,
	)
	if r == 0 {
		return 0, callErr
	}
	return int(bytesRead), nil
}

func enumerateHIDPaths() []string {
	var hidGUID guid
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	devInfo, _, _ := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGUID)),
		0,
		0,
		uintptr(digcfPresent|digcfDeviceInterface),
	)
	if devInfo == 0 || devInfo == ^uintptr(0) {
		return nil
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var paths []string
	var ifData spDeviceInterfaceData
	ifData.CbSize = uint32(unsafe.Sizeof(ifData))

	// SP_DEVICE_INTERFACE_DETAIL_DATA_W cbSize is 8 on 64-bit Windows, 6 on 32-bit Windows.
	detailCbSize := uint32(6)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		detailCbSize = 8
	}

	for idx := uint32(0); ; idx++ {
		ok, _, _ := procSetupDiEnumDeviceInterfaces.Call(
			devInfo,
			0,
			uintptr(unsafe.Pointer(&hidGUID)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifData)),
		)
		if ok == 0 {
			break
		}

		var requiredSize uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			0,
			0,
			uintptr(unsafe.Pointer(&requiredSize)),
			0,
		)
		if requiredSize <= 4 {
			continue
		}

		buf := make([]byte, requiredSize)
		*(*uint32)(unsafe.Pointer(&buf[0])) = detailCbSize

		ok, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(requiredSize),
			0,
			0,
		)
		if ok == 0 {
			continue
		}

		// UTF-16 DevicePath starts immediately at offset 4.
		u16Len := (int(requiredSize) - 4) / 2
		u16Slice := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), u16Len)
		path := syscall.UTF16ToString(u16Slice)
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// WatchPSButton passively reads shared read-only HID input reports from a connected
// DualSense controller and invokes onTap whenever the user performs a clean short tap
// on the PS button (ignoring long holds and chords).
//
// Uses GENERIC_READ + FILE_SHARE_READ|FILE_SHARE_WRITE only — never hooks games,
// never injects input, and never installs drivers.
func WatchPSButton(stopCh <-chan struct{}, enabled func() bool, onTap func()) {
	var detector PSButtonTapDetector

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		if !enabled() {
			detector.Reset()
			select {
			case <-stopCh:
				return
			case <-time.After(750 * time.Millisecond):
				continue
			}
		}

		devPath, transport, reportLen, ok := findDualSenseGamepad()
		if !ok {
			detector.Reset()
			select {
			case <-stopCh:
				return
			case <-time.After(1200 * time.Millisecond):
				continue
			}
		}

		handle, err := openHIDReadOnly(devPath)
		if err != nil {
			select {
			case <-stopCh:
				return
			case <-time.After(1000 * time.Millisecond):
				continue
			}
		}

		if reportLen < USBInputReportLen {
			reportLen = USBInputReportLen
		}
		buf := make([]byte, reportLen)
		procHidDFlushQueue.Call(uintptr(handle))
		detector.Reset()

		// Stream input packets with a short overlapped timeout so toggle/shutdown is responsive.
		consecutiveTimeouts := 0
		for {
			select {
			case <-stopCh:
				syscall.CloseHandle(handle)
				return
			default:
			}
			if !enabled() {
				break
			}

			n, rerr := readHIDOverlapped(handle, buf, 450)
			if rerr != nil {
				if strings.Contains(rerr.Error(), "timed out") {
					consecutiveTimeouts++
					if consecutiveTimeouts >= 6 {
						break
					}
					continue
				}
				break
			}
			consecutiveTimeouts = 0

			ps, other, parsed := ParsePSButton(buf[:n], transport)
			if !parsed {
				continue
			}
			if detector.Update(ps, other, time.Now()) {
				onTap()
			}
		}

		syscall.CloseHandle(handle)
		detector.Reset()
	}
}

func findDualSenseGamepad() (devPath string, transport Transport, reportLen int, ok bool) {
	paths := enumerateHIDPaths()
	var btPath string
	var btReportLen int

	for _, p := range paths {
		lower := strings.ToLower(p)
		if !strings.Contains(lower, "054c") {
			continue
		}
		h, err := openHIDReadOnly(p)
		if err != nil {
			continue
		}
		var attrs hiddAttributes
		attrs.Size = uint32(unsafe.Sizeof(attrs))
		r, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs)))
		if r == 0 || attrs.VendorID != VendorIDSony || !IsSupportedPID(attrs.ProductID) {
			syscall.CloseHandle(h)
			continue
		}
		caps, capsOK := getHIDCaps(h)
		syscall.CloseHandle(h)
		if !capsOK || caps.UsagePage != usagePageGenericDesktop || caps.Usage != usageGamepad {
			continue
		}
		tr := detectTransport(lower, caps.InputReportByteLength)
		if tr == TransportUSB {
			return p, TransportUSB, int(caps.InputReportByteLength), true
		}
		if btPath == "" {
			btPath = p
			btReportLen = int(caps.InputReportByteLength)
		}
	}

	if btPath != "" {
		return btPath, TransportBluetooth, btReportLen, true
	}
	return "", TransportUnknown, 0, false
}

func openHIDReadOnly(devPath string) (syscall.Handle, error) {
	pathPtr, err := syscall.UTF16PtrFromString(devPath)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	h, err := syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ,
		uint32(syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE),
		nil,
		syscall.OPEN_EXISTING,
		fileFlagOverlapped,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return syscall.InvalidHandle, err
	}
	return h, nil
}
