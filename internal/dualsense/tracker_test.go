package dualsense

import (
	"testing"
	"time"
)

func TestChargeTrackerBaselineAndMeasured(t *testing.T) {
	tr := NewChargeTracker(0)
	t0 := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	// Start charging at 45% (raw level 4).
	st := tr.Update(ControllerState{
		Connected:      true,
		ProductName:    "DualSense",
		BoardRevision:  "BDM-010",
		Transport:      TransportUSB,
		BatteryPercent: 45,
		RawLevel:       4,
		ChargeState:    ChargeCharging,
	}, t0)

	if !st.Charging.Active {
		t.Fatalf("expected Charging.Active=true")
	}
	if st.Charging.Measured {
		t.Fatalf("expected baseline estimate (Measured=false) on initial sample")
	}
	if st.Charging.Watts < 2.0 || st.Charging.Watts > 3.5 {
		t.Fatalf("unexpected baseline wattage: %.2fW", st.Charging.Watts)
	}
	if st.Charging.TimeToFull < 70*time.Minute || st.Charging.TimeToFull > 120*time.Minute {
		t.Fatalf("unexpected baseline ETA from 45%%: %v", st.Charging.TimeToFull)
	}

	// First boundary crossing 4 -> 5 after 5 minutes (partial bucket, should NOT prematurely skew rate).
	t1 := t0.Add(5 * time.Minute)
	st = tr.Update(ControllerState{
		Connected:      true,
		ProductName:    "DualSense",
		Transport:      TransportUSB,
		BatteryPercent: 55,
		RawLevel:       5,
		ChargeState:    ChargeCharging,
	}, t1)
	if st.Charging.Measured {
		t.Fatalf("expected short first partial bucket to remain unmeasured")
	}

	// Second boundary crossing 5 -> 6 after exactly 12 minutes -> 10% in 0.2h = 50%/hr!
	t2 := t1.Add(12 * time.Minute)
	st = tr.Update(ControllerState{
		Connected:      true,
		ProductName:    "DualSense",
		Transport:      TransportUSB,
		BatteryPercent: 65,
		RawLevel:       6,
		ChargeState:    ChargeCharging,
	}, t2)

	if !st.Charging.Measured {
		t.Fatalf("expected Measured=true after full bucket transition")
	}
	if st.Charging.RatePctPerHour < 49.0 || st.Charging.RatePctPerHour > 51.0 {
		t.Fatalf("expected ~50%%/hr, got %.2f%%/hr", st.Charging.RatePctPerHour)
	}
	// 50%/hr * 5.694 Wh / 0.85 ≈ 3.35 W
	if st.Charging.Watts < 3.1 || st.Charging.Watts > 3.6 {
		t.Fatalf("expected ~3.35W, got %.2fW", st.Charging.Watts)
	}
	// Remaining from 65%: 15% CC @ 50%/h (18m) + 20% CV @ 36%/h (33.3m) ≈ 51m
	if st.Charging.TimeToFull < 48*time.Minute || st.Charging.TimeToFull > 55*time.Minute {
		t.Fatalf("expected ~51m ETA, got %v", st.Charging.TimeToFull)
	}

	// Unplugging resets session cleanly.
	st = tr.Update(ControllerState{
		Connected:      true,
		ProductName:    "DualSense",
		Transport:      TransportBluetooth,
		BatteryPercent: 65,
		RawLevel:       6,
		ChargeState:    ChargeDischarging,
	}, t2.Add(1*time.Minute))
	if st.Charging.Active {
		t.Fatalf("expected Charging.Active=false after unplugging")
	}
}

func TestChargeTrackerSlowPortTaper(t *testing.T) {
	tr := NewChargeTracker(0)
	t0 := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	st0 := tr.Update(ControllerState{
		Connected: true, ProductName: "DualSense", Transport: TransportUSB,
		BatteryPercent: 35, RawLevel: 3, ChargeState: ChargeCharging,
	}, t0)

	// Stuck in the same 10% bucket for 40 minutes on a low-power USB port -> estimate should slow down.
	stSlow := tr.Update(ControllerState{
		Connected: true, ProductName: "DualSense", Transport: TransportUSB,
		BatteryPercent: 35, RawLevel: 3, ChargeState: ChargeCharging,
	}, t0.Add(40*time.Minute))

	if stSlow.Charging.RatePctPerHour >= st0.Charging.RatePctPerHour {
		t.Fatalf("expected dwell taper to lower rate: before=%.1f after=%.1f",
			st0.Charging.RatePctPerHour, stSlow.Charging.RatePctPerHour)
	}
	if stSlow.Charging.Watts >= st0.Charging.Watts {
		t.Fatalf("expected dwell taper to lower wattage: before=%.2f after=%.2f",
			st0.Charging.Watts, stSlow.Charging.Watts)
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatDurationShort(85 * time.Minute); got != "1h 25m" {
		t.Fatalf("FormatDurationShort(85m) = %q, want 1h 25m", got)
	}
	if got := FormatDurationShort(42 * time.Minute); got != "42m" {
		t.Fatalf("FormatDurationShort(42m) = %q, want 42m", got)
	}
	if got := FormatDurationShort(0); got != "Full" {
		t.Fatalf("FormatDurationShort(0) = %q, want Full", got)
	}
}
