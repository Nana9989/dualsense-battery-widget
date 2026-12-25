package dualsense

import (
	"fmt"
	"math"
	"time"
)

const (
	// Sony DualSense BDM-010 stock battery (LIP1708): 3.65V nominal * 1560 mAh = 5.694 Wh (~5.7 Wh).
	DualSenseNominalVoltage  = 3.65
	DualSenseBatteryMah      = 1560
	DualSenseEdgeBatteryMah  = 1050

	// Typical PC USB-C charging baseline for DualSense LIP1708 (~2h 40m full 0-100% cycle):
	// ~38%/hr in Constant-Current phase -> ~2.16 W into cell, ~2.55 W USB-C input at ~85% charger IC efficiency.
	baselineRatePctPerHour = 38.0
	chargerEfficiency      = 0.85

	// Li-ion Constant-Voltage (CV) taper factor above 80% state-of-charge.
	cvTaperThresholdPct = 80.0
	cvTaperSpeedFactor  = 0.72

	// Physical sanity bounds for DualSense USB-C charging.
	minRatePctPerHour = 6.0   // ~0.4 W trickle
	maxRatePctPerHour = 115.0 // ~7.7 W max DualSense 5V/1.5A input
)

// ChargeTracker observes DualSense battery state over time and calculates
// real-time charging rate (%/hr), wattage (W), and estimated time-to-full.
//
// Because Sony's DualSense HID protocol only exposes 10%-step battery buckets
// (0..10) without raw voltage/current telemetry, ChargeTracker:
//  1. Provides an immediate LIP1708 (1560 mAh / 5.7 Wh) baseline estimate the
//     moment charging begins (marked Measured=false).
//  2. Adjusts dynamically if the controller stays in one bucket longer than
//     expected on a slower USB port.
//  3. Switches to live measured charging rate & wattage (Measured=true) once
//     actual upward bucket transitions are observed, avoiding partial-bucket
//     bias on the very first transition.
type ChargeTracker struct {
	customMah int

	charging          bool
	sessionStart      time.Time
	sessionStartLevel uint8

	lastLevel          uint8
	lastLevelChangeAt  time.Time
	hasFirstTransition bool
	firstTransTime     time.Time
	firstTransLevel    uint8

	measuredRatePctPerHr float64
	hasMeasuredRate      bool
}

// NewChargeTracker creates a ChargeTracker. Pass customMah <= 0 to auto-select
// 1560 mAh (LIP1708) for DualSense or 1050 mAh for DualSense Edge.
func NewChargeTracker(customMah int) *ChargeTracker {
	return &ChargeTracker{customMah: customMah}
}

// BatteryWhFor returns the nominal battery capacity in Watt-hours for the controller.
func (t *ChargeTracker) BatteryWhFor(productName string) float64 {
	mah := t.customMah
	if mah <= 0 {
		if productName == "DualSense Edge" {
			mah = DualSenseEdgeBatteryMah
		} else {
			mah = DualSenseBatteryMah
		}
	}
	return (float64(mah) * DualSenseNominalVoltage) / 1000.0
}

// Update ingests a newly polled ControllerState at timestamp now and returns
// the state enriched with ChargingMetrics.
func (t *ChargeTracker) Update(st ControllerState, now time.Time) ControllerState {
	wh := t.BatteryWhFor(st.ProductName)

	if !st.Connected || st.ChargeState != ChargeCharging {
		t.reset()
		st.Charging = ChargingMetrics{
			Active:    false,
			BatteryWh: wh,
		}
		return st
	}

	if !t.charging {
		t.charging = true
		t.sessionStart = now
		t.sessionStartLevel = st.RawLevel
		t.lastLevel = st.RawLevel
		t.lastLevelChangeAt = now
		t.hasFirstTransition = false
		t.hasMeasuredRate = false
		t.measuredRatePctPerHr = 0
	}

	// Track upward level transitions while charging.
	if st.RawLevel > t.lastLevel {
		if !t.hasFirstTransition {
			// Record anchor at the exact moment we cross a 10% bucket boundary.
			t.hasFirstTransition = true
			t.firstTransTime = now
			t.firstTransLevel = st.RawLevel

			// If the first transition took a realistic full-step duration (12..45 min),
			// gently blend it with the baseline so users on slow/fast ports see refinement early.
			elapsed := now.Sub(t.sessionStart)
			deltaPct := float64(st.RawLevel-t.sessionStartLevel) * 10.0
			if elapsed >= 12*time.Minute && elapsed <= 55*time.Minute && deltaPct > 0 {
				obsRate := clampRate(deltaPct / elapsed.Hours())
				t.measuredRatePctPerHr = 0.5*baselineRatePctPerHour + 0.5*obsRate
				t.hasMeasuredRate = true
			}
		} else {
			// Two or more boundary crossings give an exact full-bucket measurement!
			elapsed := now.Sub(t.firstTransTime)
			deltaPct := float64(st.RawLevel-t.firstTransLevel) * 10.0
			if elapsed >= 2*time.Minute && deltaPct > 0 {
				// Adjust observed rate back to equivalent CC rate if we crossed inside CV taper (>80%).
				rawRate := deltaPct / elapsed.Hours()
				if st.RawLevel >= 9 {
					rawRate = rawRate / cvTaperSpeedFactor
				}
				t.measuredRatePctPerHr = clampRate(rawRate)
				t.hasMeasuredRate = true
			}
		}
		t.lastLevel = st.RawLevel
		t.lastLevelChangeAt = now
	} else if st.RawLevel < t.lastLevel {
		// Rare transient dip (e.g. heavy rumble while on low-current USB); reset measurement anchor.
		t.lastLevel = st.RawLevel
		t.lastLevelChangeAt = now
		t.hasFirstTransition = false
		t.hasMeasuredRate = false
	}

	// Determine effective CC-phase charging rate (%/hr).
	ccRate := baselineRatePctPerHour
	measured := false
	if t.hasMeasuredRate {
		ccRate = t.measuredRatePctPerHr
		measured = true
	}

	// Dynamic stall adjustment: if the controller stays in one 10% bucket longer
	// than expected for the current rate, taper the estimate downward smoothly.
	dwell := now.Sub(t.lastLevelChangeAt)
	expectedStepHours := 10.0 / effectiveRateAtPercent(ccRate, float64(st.BatteryPercent))
	if dwell.Hours() > expectedStepHours*1.15 && dwell > 10*time.Minute {
		impliedRate := clampRate(10.0 / dwell.Hours())
		if float64(st.BatteryPercent) >= cvTaperThresholdPct {
			impliedRate = clampRate(impliedRate / cvTaperSpeedFactor)
		}
		if impliedRate < ccRate {
			ccRate = impliedRate
		}
	}

	// Current instantaneous rate (accounts for CV taper above 80%) and USB-C input wattage.
	curRate := clampRate(effectiveRateAtPercent(ccRate, float64(st.BatteryPercent)))
	cellWatts := (curRate / 100.0) * wh
	usbWatts := cellWatts / chargerEfficiency

	eta := estimateTimeToFull(float64(st.BatteryPercent), ccRate)

	st.Charging = ChargingMetrics{
		Active:         true,
		Measured:       measured,
		RatePctPerHour: curRate,
		Watts:          usbWatts,
		TimeToFull:     eta,
		SessionElapsed: now.Sub(t.sessionStart),
		BatteryWh:      wh,
	}
	return st
}

func (t *ChargeTracker) reset() {
	t.charging = false
	t.hasFirstTransition = false
	t.hasMeasuredRate = false
	t.measuredRatePctPerHr = 0
}

func effectiveRateAtPercent(ccRate, pct float64) float64 {
	if pct >= cvTaperThresholdPct {
		return ccRate * cvTaperSpeedFactor
	}
	return ccRate
}

// estimateTimeToFull computes remaining charge duration using a two-stage Li-ion CC/CV model.
func estimateTimeToFull(currentPct, ccRatePctPerHr float64) time.Duration {
	if currentPct >= 100 || ccRatePctPerHr <= 0 {
		return 0
	}
	if currentPct < 0 {
		currentPct = 0
	}

	var hours float64
	if currentPct < cvTaperThresholdPct {
		ccRem := cvTaperThresholdPct - currentPct
		cvRem := 100.0 - cvTaperThresholdPct
		hours = (ccRem / ccRatePctPerHr) + (cvRem / (ccRatePctPerHr * cvTaperSpeedFactor))
	} else {
		cvRem := 100.0 - currentPct
		hours = cvRem / (ccRatePctPerHr * cvTaperSpeedFactor)
	}
	mins := math.Round(hours * 60.0)
	if mins < 1 {
		mins = 1
	}
	return time.Duration(mins) * time.Minute
}

func clampRate(r float64) float64 {
	if r < minRatePctPerHour {
		return minRatePctPerHour
	}
	if r > maxRatePctPerHour {
		return maxRatePctPerHour
	}
	return r
}

// FormatDurationShort formats an ETA compactly (e.g., "1h 25m", "42m", "<1m").
func FormatDurationShort(d time.Duration) string {
	if d <= 0 {
		return "Full"
	}
	totalMin := int(math.Round(d.Minutes()))
	if totalMin < 1 {
		return "<1m"
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}

// FormatWatts formats charging wattage with a "~" prefix while still using baseline estimates.
func (m ChargingMetrics) FormatWatts() string {
	prefix := "~"
	if m.Measured {
		prefix = ""
	}
	return fmt.Sprintf("%s%.1fW", prefix, m.Watts)
}

// FormatRate formats charging speed in %/h.
func (m ChargingMetrics) FormatRate() string {
	prefix := "~"
	if m.Measured {
		prefix = "+"
	}
	return fmt.Sprintf("%s%.0f%%/h", prefix, math.Round(m.RatePctPerHour))
}

// FormatETA formats the remaining time until full charge.
func (m ChargingMetrics) FormatETA() string {
	if m.TimeToFull <= 0 {
		return "Full"
	}
	prefix := "~"
	if m.Measured {
		prefix = ""
	}
	return prefix + FormatDurationShort(m.TimeToFull)
}
