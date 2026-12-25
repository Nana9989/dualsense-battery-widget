package ui

import (
	"testing"
	"time"

	"dualsense-battery-widget/internal/dualsense"
)

func TestRenderWidgetStates(t *testing.T) {
	states := []struct {
		name    string
		state   dualsense.ControllerState
		compact bool
	}{
		{
			name: "standard_bt_85",
			state: dualsense.ControllerState{
				Connected:      true,
				ProductName:    "DualSense",
				BoardRevision:  "BDM-010",
				Transport:      dualsense.TransportBluetooth,
				BatteryPercent: 85,
				ChargeState:    dualsense.ChargeDischarging,
			},
			compact: false,
		},
		{
			name: "standard_usb_charging",
			state: dualsense.ControllerState{
				Connected:      true,
				ProductName:    "DualSense",
				BoardRevision:  "BDM-010",
				Transport:      dualsense.TransportUSB,
				BatteryPercent: 65,
				ChargeState:    dualsense.ChargeCharging,
				Charging: dualsense.ChargingMetrics{
					Active:         true,
					Measured:       true,
					RatePctPerHour: 48.0,
					Watts:          3.2,
					TimeToFull:     52 * time.Minute,
					BatteryWh:      5.7,
				},
			},
			compact: false,
		},
		{
			name: "compact_usb_charging",
			state: dualsense.ControllerState{
				Connected:      true,
				ProductName:    "DualSense",
				BoardRevision:  "BDM-010",
				Transport:      dualsense.TransportUSB,
				BatteryPercent: 55,
				ChargeState:    dualsense.ChargeCharging,
				Charging: dualsense.ChargingMetrics{
					Active:         true,
					Measured:       false,
					RatePctPerHour: 38.0,
					Watts:          2.6,
					TimeToFull:     82 * time.Minute,
					BatteryWh:      5.7,
				},
			},
			compact: true,
		},
		{
			name: "compact_low_battery",
			state: dualsense.ControllerState{
				Connected:      true,
				ProductName:    "DualSense",
				BoardRevision:  "BDM-010",
				Transport:      dualsense.TransportBluetooth,
				BatteryPercent: 15,
				ChargeState:    dualsense.ChargeDischarging,
			},
			compact: true,
		},
		{
			name: "disconnected",
			state: dualsense.ControllerState{
				Connected:   false,
				ProductName: "DualSense",
			},
			compact: false,
		},
	}

	for _, tc := range states {
		t.Run(tc.name, func(t *testing.T) {
			img := RenderWidget(tc.state, tc.compact, 1.5, 95, nil)
			wantW, wantH := ScaledSize(tc.compact, HasChargingStrip(tc.state), 1.5)
			if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
				t.Fatalf("got %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), wantW, wantH)
			}
			// Verify non-empty rendered pixels.
			nonZero := 0
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] > 0 {
					nonZero++
				}
			}
			if nonZero == 0 {
				t.Fatalf("rendered image has no opaque pixels")
			}
		})
	}
}
