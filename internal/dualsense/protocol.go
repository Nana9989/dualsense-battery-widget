package dualsense

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"time"
)

const (
	// Sony Interactive Entertainment USB/Bluetooth Vendor ID.
	VendorIDSony uint16 = 0x054C

	// Product IDs for PlayStation 5 DualSense controllers.
	ProductIDDualSense     uint16 = 0x0CE6 // Standard DualSense (BDM-010 through BDM-060)
	ProductIDDualSenseEdge uint16 = 0x0DF2 // DualSense Edge

	// HID Report IDs.
	ReportIDInputUSB          byte = 0x01
	ReportIDInputBT           byte = 0x31
	FeatureReportCalibration  byte = 0x05
	FeatureReportPairingInfo  byte = 0x09
	FeatureReportFirmwareInfo byte = 0x20

	// Standard report lengths (including leading Report ID byte).
	USBInputReportLen      = 64
	BTInputReportLen       = 78
	BTShortInputReportLen  = 10
	CalibrationFeatureLen  = 41
	FirmwareInfoFeatureLen = 64

	// Byte offsets of the battery status byte within full reports (including Report ID at index 0).
	// Matches Linux kernel drivers/hid/hid-playstation.c (struct dualsense_input_report.status = offset 52).
	USBStatusOffset = 1 + 52 // 53
	BTStatusOffset  = 2 + 52 // 54

	// Byte offsets of buttons[0..2] within reports:
	//   USB 0x01:      bytes 8, 9, 10 (buttons[2]: bit 0=PS, bit 1=Touchpad, bit 2=Mic Mute, bits 3..7=vendor)
	//   BT 0x31:       bytes 9, 10, 11 (same layout as USB shifted by +1 BT header byte)
	//   BT short 0x01: bytes 5, 6, 7  (buttons[2]: bit 0=PS, bit 1=Touchpad, bits 2..7=vendor)
	USBButtons0Offset     = 1 + 7 // 8  (buttons[0])
	BTButtons0Offset      = 2 + 7 // 9  (buttons[0])
	BTShortButtons0Offset = 5     // 5  (buttons[0] in 10-byte BT short report 0x01)
	PSButtonMask          = 0x01  // buttons[2] bit 0
	b2OtherButtonsFull    = 0x06  // Touchpad click (0x02) | Mic Mute (0x04); ignores vendor bits 3..7
	b2OtherButtonsShortBT = 0x02  // Touchpad click (0x02); ignores vendor bits 2..7

	// CRC-32 seed byte for DualSense Bluetooth input reports.
	BTInputCRCSeed byte = 0xA1
)

// Transport identifies how the DualSense is connected to the PC.
type Transport string

const (
	TransportUnknown   Transport = "Unknown"
	TransportUSB       Transport = "USB"
	TransportBluetooth Transport = "Bluetooth"
)

// ChargeState represents the battery charging status nibble reported by the controller.
type ChargeState uint8

const (
	ChargeDischarging    ChargeState = 0x0
	ChargeCharging       ChargeState = 0x1
	ChargeFull           ChargeState = 0x2
	ChargeAbnormalVolt   ChargeState = 0xA
	ChargeAbnormalTemp   ChargeState = 0xB
	ChargeChargingError  ChargeState = 0xF
	ChargeUnknown        ChargeState = 0xFF
)

// String returns a concise human-readable label for the charging state.
func (c ChargeState) String() string {
	switch c {
	case ChargeDischarging:
		return "On Battery"
	case ChargeCharging:
		return "Charging"
	case ChargeFull:
		return "Fully Charged"
	case ChargeAbnormalVolt:
		return "Voltage Error"
	case ChargeAbnormalTemp:
		return "Temp Error"
	case ChargeChargingError:
		return "Charge Error"
	default:
		return "Unknown"
	}
}

// IsError reports whether the controller reported an abnormal battery/charging fault.
func (c ChargeState) IsError() bool {
	return c == ChargeAbnormalVolt || c == ChargeAbnormalTemp || c == ChargeChargingError
}

// ChargingMetrics holds estimated or measured charging speed, power draw, and time-to-full.
type ChargingMetrics struct {
	Active         bool          // True while the controller is actively charging
	Measured       bool          // True once derived from observed battery level transitions (false = LIP1708 baseline estimate)
	RatePctPerHour float64       // Charging speed in % per hour (e.g. 38.0 -> "+38%/h")
	Watts          float64       // Estimated/measured USB charging power in Watts (e.g. 2.6 W)
	TimeToFull     time.Duration // Estimated duration until 100% full
	SessionElapsed time.Duration // Time elapsed since current charging session began
	BatteryWh      float64       // Assumed battery energy capacity in Wh (5.7 Wh for BDM-010 LIP1708)
}

// ControllerState holds the latest decoded telemetry from a DualSense controller.
type ControllerState struct {
	Connected       bool
	ProductName     string          // e.g. "DualSense" or "DualSense Edge"
	BoardRevision   string          // e.g. "BDM-010", "BDM-020", etc. (empty if unavailable)
	FirmwareVersion string          // e.g. "0x00000520"
	Transport       Transport       // USB or Bluetooth
	BatteryPercent  int             // 0..100
	RawLevel        uint8           // 0..10 raw 4-bit battery level reported by controller
	ChargeState     ChargeState     // Discharging / Charging / Full / Error
	Charging        ChargingMetrics // Populated while actively charging
	ErrorMessage    string          // Non-empty if a transient read warning occurred
}

var (
	ErrReportTooShort = errors.New("dualsense: HID input report too short")
	ErrShortBTReport  = errors.New("dualsense: received short Bluetooth report 0x01; extended mode 0x31 required")
	ErrUnknownReport  = errors.New("dualsense: unsupported HID report ID")
	ErrCRCMismatch    = errors.New("dualsense: Bluetooth input report CRC-32 mismatch")
)

// IsSupportedPID reports whether pid belongs to a supported DualSense controller.
func IsSupportedPID(pid uint16) bool {
	return pid == ProductIDDualSense || pid == ProductIDDualSenseEdge
}

// ProductNameForPID returns the friendly controller name for a Sony PID.
func ProductNameForPID(pid uint16) string {
	switch pid {
	case ProductIDDualSenseEdge:
		return "DualSense Edge"
	default:
		return "DualSense"
	}
}

// DecodeBatteryStatus decodes the single DualSense status byte into percentage (0..100),
// raw 4-bit level (0..10), and ChargeState.
//
// Per Sony's official Linux hid-playstation.c driver:
//   - Lower nibble (bits 0..3): battery capacity steps 0..10 (0 = 0-9%, 1 = 10-19%, ..., 10 = 100%).
//   - Upper nibble (bits 4..7): charging status (0x0 discharging, 0x1 charging, 0x2 full, 0xA/0xB/0xF errors).
func DecodeBatteryStatus(statusByte byte) (percent int, rawLevel uint8, state ChargeState) {
	rawLevel = statusByte & 0x0F
	rawCharge := (statusByte >> 4) & 0x0F

	switch rawCharge {
	case 0x0:
		state = ChargeDischarging
		percent = minInt(int(rawLevel)*10+5, 100)
	case 0x1:
		state = ChargeCharging
		percent = minInt(int(rawLevel)*10+5, 100)
	case 0x2:
		state = ChargeFull
		percent = 100
	case 0xA:
		state = ChargeAbnormalVolt
		percent = 0
	case 0xB:
		state = ChargeAbnormalTemp
		percent = 0
	case 0xF:
		state = ChargeChargingError
		percent = 0
	default:
		state = ChargeUnknown
		percent = 0
	}
	return percent, rawLevel, state
}

// ComputeBTInputCRC32 calculates the IEEE CRC-32 used by DualSense Bluetooth input report 0x31.
// The CRC covers the seed byte 0xA1 followed by data[0:74].
func ComputeBTInputCRC32(report []byte) uint32 {
	h := crc32.NewIEEE()
	_, _ = h.Write([]byte{BTInputCRCSeed})
	_, _ = h.Write(report)
	return h.Sum32()
}

// ParseInputReport decodes a DualSense USB (0x01) or Bluetooth (0x31) HID input report.
// If validateCRC is true on Bluetooth 0x31 reports and the last 4 bytes are non-zero,
// the CRC-32 checksum is verified.
func ParseInputReport(report []byte, transportHint Transport, validateCRC bool) (percent int, rawLevel uint8, state ChargeState, transport Transport, err error) {
	if len(report) == 0 {
		return 0, 0, ChargeUnknown, transportHint, ErrReportTooShort
	}

	reportID := report[0]
	switch reportID {
	case ReportIDInputUSB:
		if transportHint == TransportBluetooth {
			// On Bluetooth, report 0x01 is the 10-byte basic report (even when Windows pads
			// ReadFile buffers to 78 bytes). It does not contain battery telemetry.
			return 0, 0, ChargeUnknown, TransportBluetooth, ErrShortBTReport
		}
		if len(report) < USBInputReportLen {
			return 0, 0, ChargeUnknown, TransportUSB, ErrReportTooShort
		}
		pct, lvl, st := DecodeBatteryStatus(report[USBStatusOffset])
		return pct, lvl, st, TransportUSB, nil

	case ReportIDInputBT:
		if len(report) < BTInputReportLen {
			return 0, 0, ChargeUnknown, TransportBluetooth, ErrReportTooShort
		}
		if validateCRC {
			reportedCRC := binary.LittleEndian.Uint32(report[BTInputReportLen-4 : BTInputReportLen])
			// Some virtual HID layers zero-fill the trailing CRC; only enforce when populated.
			if reportedCRC != 0 {
				expectedCRC := ComputeBTInputCRC32(report[:BTInputReportLen-4])
				if reportedCRC != expectedCRC {
					return 0, 0, ChargeUnknown, TransportBluetooth, ErrCRCMismatch
				}
			}
		}
		pct, lvl, st := DecodeBatteryStatus(report[BTStatusOffset])
		return pct, lvl, st, TransportBluetooth, nil

	default:
		return 0, 0, ChargeUnknown, transportHint, fmt.Errorf("%w: 0x%02X", ErrUnknownReport, reportID)
	}
}

// ParseFirmwareInfo extracts the DualSense board revision (e.g. "BDM-010") and firmware version
// from Feature Report 0x20 (64 bytes).
//
// Layout per hid-playstation.c:
//   - buf[0]     = 0x20 (report ID)
//   - buf[24:28] = hw_version (little-endian uint32)
//   - buf[28:32] = fw_version (little-endian uint32)
//
// The hardware board generation lives in byte 1 of hw_version ((hw_version >> 8) & 0xFF):
//   - 0x03 -> BDM-010
//   - 0x04 -> BDM-020
//   - 0x05 -> BDM-030
//   - 0x06 -> BDM-040
//   - 0x07 -> BDM-050
//   - 0x08 -> BDM-060
func ParseFirmwareInfo(buf []byte) (boardRev string, fwVersion string, ok bool) {
	if len(buf) < 32 || buf[0] != FeatureReportFirmwareInfo {
		return "", "", false
	}
	hwVer := binary.LittleEndian.Uint32(buf[24:28])
	fwVer := binary.LittleEndian.Uint32(buf[28:32])

	boardGen := (hwVer >> 8) & 0xFF
	switch boardGen {
	case 0x03:
		boardRev = "BDM-010"
	case 0x04:
		boardRev = "BDM-020"
	case 0x05:
		boardRev = "BDM-030"
	case 0x06:
		boardRev = "BDM-040"
	case 0x07:
		boardRev = "BDM-050"
	case 0x08:
		boardRev = "BDM-060"
	default:
		boardRev = ""
	}

	if fwVer != 0 {
		fwVersion = fmt.Sprintf("0x%08X", fwVer)
	}
	return boardRev, fwVersion, hwVer != 0 || fwVer != 0
}

// ParsePSButton extracts whether the PS (Home) button is pressed and whether any
// other controller button (face buttons, shoulders, triggers, Create/Options, L3/R3,
// touchpad click, mic mute) is held concurrently from a USB 0x01, BT 0x31, or BT short 0x01 report.
func ParsePSButton(report []byte, transportHint Transport) (psPressed bool, otherPressed bool, ok bool) {
	if len(report) == 0 {
		return false, false, false
	}

	var b0Off int
	var b2OtherMask byte
	switch report[0] {
	case ReportIDInputUSB:
		if transportHint == TransportBluetooth {
			if len(report) < BTShortButtons0Offset+3 {
				return false, false, false
			}
			b0Off = BTShortButtons0Offset
			b2OtherMask = b2OtherButtonsShortBT
		} else {
			if len(report) < USBButtons0Offset+3 {
				return false, false, false
			}
			b0Off = USBButtons0Offset
			b2OtherMask = b2OtherButtonsFull
		}
	case ReportIDInputBT:
		if len(report) < BTButtons0Offset+3 {
			return false, false, false
		}
		b0Off = BTButtons0Offset
		b2OtherMask = b2OtherButtonsFull
	default:
		return false, false, false
	}

	b0 := report[b0Off]
	b1 := report[b0Off+1]
	b2 := report[b0Off+2]

	psPressed = (b2 & PSButtonMask) != 0
	// Ignore D-pad hat bits (low nibble of b0) and vendor/counter bits in upper b2.
	otherPressed = (b0&0xF0) != 0 || b1 != 0 || (b2&b2OtherMask) != 0
	return psPressed, otherPressed, true
}

// PSButtonTapDetector detects a clean short tap of the PS button (5ms..800ms)
// while ignoring long holds (e.g. powering off Bluetooth) and button chords (e.g. PS+Create).
type PSButtonTapDetector struct {
	pressed     bool
	chorded     bool
	pressedAt   time.Time
	lastFiredAt time.Time
}

const (
	psTapMinDuration = 5 * time.Millisecond
	psTapMaxDuration = 800 * time.Millisecond
	psTapCooldown    = 1000 * time.Millisecond
)

// Update processes a single HID input sample and returns true on the rising edge of a clean short tap release.
func (d *PSButtonTapDetector) Update(psPressed, otherPressed bool, now time.Time) bool {
	if psPressed {
		if !d.pressed {
			d.pressed = true
			d.pressedAt = now
			d.chorded = otherPressed
		} else if otherPressed {
			d.chorded = true
		}
		return false
	}

	if !d.pressed {
		return false
	}

	// Released!
	held := now.Sub(d.pressedAt)
	wasChorded := d.chorded
	d.pressed = false
	d.chorded = false

	if wasChorded || held < psTapMinDuration || held > psTapMaxDuration {
		return false
	}
	if !d.lastFiredAt.IsZero() && now.Sub(d.lastFiredAt) < psTapCooldown {
		return false
	}
	d.lastFiredAt = now
	return true
}

// Reset clears any in-progress button state (e.g. on controller disconnect).
func (d *PSButtonTapDetector) Reset() {
	d.pressed = false
	d.chorded = false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
