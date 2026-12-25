package dualsense

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestDecodeBatteryStatus(t *testing.T) {
	tests := []struct {
		name      string
		status    byte
		wantPct   int
		wantLvl   uint8
		wantState ChargeState
	}{
		{"discharging low (0 -> 5%)", 0x00, 5, 0, ChargeDischarging},
		{"discharging mid (5 -> 55%)", 0x05, 55, 5, ChargeDischarging},
		{"discharging high (9 -> 95%)", 0x09, 95, 9, ChargeDischarging},
		{"discharging max (10 -> 100%)", 0x0A, 100, 10, ChargeDischarging},
		{"charging 45%", 0x14, 45, 4, ChargeCharging},
		{"charging 100%", 0x1A, 100, 10, ChargeCharging},
		{"full reports 100% even when nibble=9", 0x29, 100, 9, ChargeFull},
		{"voltage error", 0xA0, 0, 0, ChargeAbnormalVolt},
		{"temp error", 0xB3, 0, 3, ChargeAbnormalTemp},
		{"charging error", 0xF0, 0, 0, ChargeChargingError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pct, lvl, st := DecodeBatteryStatus(tc.status)
			if pct != tc.wantPct || lvl != tc.wantLvl || st != tc.wantState {
				t.Fatalf("DecodeBatteryStatus(0x%02X) = (%d, %d, %v), want (%d, %d, %v)",
					tc.status, pct, lvl, st, tc.wantPct, tc.wantLvl, tc.wantState)
			}
		})
	}
}

func TestParseInputReportUSB(t *testing.T) {
	report := make([]byte, USBInputReportLen)
	report[0] = ReportIDInputUSB
	report[USBStatusOffset] = 0x17 // Charging, level 7 -> 75%

	pct, lvl, st, transport, err := ParseInputReport(report, TransportUSB, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pct != 75 || lvl != 7 || st != ChargeCharging || transport != TransportUSB {
		t.Fatalf("got (%d, %d, %v, %v), want (75, 7, Charging, USB)", pct, lvl, st, transport)
	}
}

func TestParseInputReportBluetoothValidCRC(t *testing.T) {
	report := make([]byte, BTInputReportLen)
	report[0] = ReportIDInputBT
	report[1] = 0x51
	report[BTStatusOffset] = 0x08 // Discharging, level 8 -> 85%

	crc := ComputeBTInputCRC32(report[:BTInputReportLen-4])
	binary.LittleEndian.PutUint32(report[BTInputReportLen-4:], crc)

	pct, lvl, st, transport, err := ParseInputReport(report, TransportBluetooth, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pct != 85 || lvl != 8 || st != ChargeDischarging || transport != TransportBluetooth {
		t.Fatalf("got (%d, %d, %v, %v), want (85, 8, Discharging, Bluetooth)", pct, lvl, st, transport)
	}
}

func TestParseInputReportBluetoothBadCRC(t *testing.T) {
	report := make([]byte, BTInputReportLen)
	report[0] = ReportIDInputBT
	report[BTStatusOffset] = 0x08
	binary.LittleEndian.PutUint32(report[BTInputReportLen-4:], 0xDEADBEEF)

	_, _, _, _, err := ParseInputReport(report, TransportBluetooth, true)
	if !errors.Is(err, ErrCRCMismatch) {
		t.Fatalf("expected ErrCRCMismatch, got %v", err)
	}
}

func TestParseInputReportBluetoothShortReportRejected(t *testing.T) {
	report := make([]byte, BTInputReportLen)
	report[0] = ReportIDInputUSB // 0x01 over Bluetooth is short mode (no battery info)

	_, _, _, _, err := ParseInputReport(report, TransportBluetooth, true)
	if !errors.Is(err, ErrShortBTReport) {
		t.Fatalf("expected ErrShortBTReport, got %v", err)
	}
}

func TestParseFirmwareInfoBDM010(t *testing.T) {
	buf := make([]byte, FirmwareInfoFeatureLen)
	buf[0] = FeatureReportFirmwareInfo
	// BDM-010 has byte 1 of hw_version == 0x03 (e.g. 0x00000313)
	binary.LittleEndian.PutUint32(buf[24:28], 0x00000313)
	binary.LittleEndian.PutUint32(buf[28:32], 0x00000520)

	rev, fw, ok := ParseFirmwareInfo(buf)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if rev != "BDM-010" {
		t.Fatalf("got board revision %q, want BDM-010", rev)
	}
	if fw != "0x00000520" {
		t.Fatalf("got fw %q, want 0x00000520", fw)
	}
}
